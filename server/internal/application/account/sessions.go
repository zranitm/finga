package account

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"finga/internal/application/account/password"
	model "finga/internal/model/account"
	"finga/internal/model/kernel"
)

// Session lifetimes, token rotation and login throttling.
const (
	idleTTL            = 7 * 24 * time.Hour  // a session ends after this long unused
	maxLifetime        = 30 * 24 * time.Hour // and never lives longer than this from login
	extendEvery        = 10 * time.Minute    // the idle expiry is pushed at most this often
	rotationGrace      = 60 * time.Second    // the token retired by a rotation works within this
	loginRatePerMinute = 5                   // per username
	loginBurst         = 5
)

const (
	tokenBytes      = 32
	usernameMin     = 3
	usernameMax     = 16
	passwordMin     = 8
	passwordMax     = 128
	loginMaxRetries = 1 // once more, when the one_active_session index catches a race

	dummySecret = "finga-dummy-password-for-timing" // hashed once; verified for unknown usernames
)

// The reasons the Notifier is given.
const (
	ReasonTokenReuse = "token reuse"
	ReasonLogout     = "logged out"
	ReasonNewLogin   = "logged in elsewhere"
)

var usernameRe = regexp.MustCompile(`^[A-Za-z0-9_]+$`)

// Register creates an account; the repository only ever sees the password hash.
func (m *Module) Register(ctx context.Context, in Credentials) (Account, error) {
	if !wellFormed(in.Username) {
		return Account{}, kernel.ErrBadUsername
	}
	if len(in.Password) < passwordMin || len(in.Password) > passwordMax {
		return Account{}, kernel.ErrBadPassword
	}
	hash, err := m.hasher.Hash(ctx, in.Password)
	if err != nil {
		return Account{}, busy(err)
	}
	a := model.NewAccount{ID: kernel.NewAccountID(), Username: in.Username, PasswordHash: hash}
	created, err := m.store.Accounts().Insert(ctx, a)
	if err != nil {
		return Account{}, err
	}
	return Account{ID: a.ID, Username: a.Username, Settings: a.Settings, CreatedAt: created}, nil
}

// wellFormed reports whether name has the shape a username is registered in.
func wellFormed(name string) bool {
	return len(name) >= usernameMin && len(name) <= usernameMax && usernameRe.MatchString(name)
}

// Login throttles per username, verifies the credentials and issues a session token. A username no registration could have made is bad credentials, with the dummy hash's time, and takes no bucket: the throttle stores a key per username for ten minutes, which a public route must not give to any string.
func (m *Module) Login(ctx context.Context, in Credentials) (string, error) {
	if !wellFormed(in.Username) {
		return "", m.unknown(ctx, in.Password)
	}
	if !m.byUser.Allow(strings.ToLower(in.Username)) {
		return "", kernel.ErrLoginRateLimited
	}
	id, err := m.verify(ctx, in.Username, in.Password)
	if err != nil {
		return "", err
	}
	return m.issue(ctx, id)
}

// verify returns the account the credentials name: an unknown username checks a dummy hash, and a match at another cost is rehashed.
func (m *Module) verify(ctx context.Context, username, pw string) (kernel.AccountID, error) {
	creds, err := m.store.FindByUsername(ctx, username)
	if err != nil {
		if errors.Is(err, kernel.ErrAccountNotFound) {
			return kernel.AccountID{}, m.unknown(ctx, pw)
		}
		return kernel.AccountID{}, err
	}
	ok, err := m.hasher.Verify(ctx, creds.PasswordHash, pw)
	if errors.Is(err, password.ErrBusy) {
		return kernel.AccountID{}, kernel.ErrBusy
	}
	if err != nil {
		return kernel.AccountID{}, fmt.Errorf("account %s: %w", creds.Account.ID, err)
	}
	if !ok {
		return kernel.AccountID{}, kernel.ErrUnauthenticated
	}
	if m.hasher.NeedsRehash(creds.PasswordHash) {
		if err := m.rehash(ctx, creds, pw); err != nil {
			return kernel.AccountID{}, err
		}
	}
	return creds.Account.ID, nil
}

// unknown is the answer for a username nobody has: the dummy hash is verified, so it takes what a known one takes, and the credentials are bad.
func (m *Module) unknown(ctx context.Context, pw string) error {
	if _, err := m.hasher.Verify(ctx, m.dummy, pw); errors.Is(err, password.ErrBusy) {
		return kernel.ErrBusy
	}
	return kernel.ErrUnauthenticated
}

// rehash stores the verified password at the configured cost; with no hash slot free, the next login does.
func (m *Module) rehash(ctx context.Context, creds model.Credentials, pw string) error {
	hash, err := m.hasher.Hash(ctx, pw)
	if errors.Is(err, password.ErrBusy) {
		return nil
	}
	if err != nil {
		return err
	}
	return m.store.Accounts().ReplaceHash(ctx, creds.Account.ID, creds.PasswordHash, hash)
}

// issue starts a session and returns its token, replacing older sessions under the account lock; a unique-index race retries once.
func (m *Module) issue(ctx context.Context, accountID kernel.AccountID) (string, error) {
	token, hash, err := newToken()
	if err != nil {
		return "", err
	}
	now := time.Now()
	session := model.Session{
		ID:        kernel.NewSessionID(),
		AccountID: accountID,
		TokenHash: hash,
		ExpiresAt: m.expiry(now, now),
	}
	for attempt := 0; ; attempt++ {
		err = m.store.InTx(ctx, func(uow UnitOfWork) error {
			if err := uow.Accounts().Lock(ctx, session.AccountID); err != nil {
				return err
			}
			if err := uow.Sessions().RevokeAll(ctx, session.AccountID, now); err != nil {
				return err
			}
			return uow.Sessions().Insert(ctx, session)
		})
		if errors.Is(err, kernel.ErrSessionRace) && attempt < loginMaxRetries {
			continue
		}
		if err != nil {
			return "", err
		}
		m.notifier.AccountRevoked(ctx, accountID, ReasonNewLogin) // the older session's connection, if any
		return token, nil
	}
}

// Validate resolves a token to its session and slides the expiry; the rotated-out token passes in the grace period.
func (m *Module) Validate(ctx context.Context, token string) (Principal, error) {
	hash := sha256.Sum256([]byte(token))
	session, err := m.store.FindActiveSession(ctx, hash[:])
	if err != nil {
		if errors.Is(err, kernel.ErrAccountNotFound) {
			return Principal{}, kernel.ErrUnauthenticated
		}
		return Principal{}, err
	}
	now := time.Now()
	if !now.Before(session.ExpiresAt) {
		return Principal{}, kernel.ErrUnauthenticated
	}
	if !bytes.Equal(session.TokenHash, hash[:]) {
		if err := m.previous(ctx, session, now); err != nil {
			return Principal{}, err
		}
	}
	if err := m.extend(ctx, session, now); err != nil {
		return Principal{}, err
	}
	return Principal{AccountID: session.AccountID, SessionID: session.ID}, nil
}

// previous lets the old token through while the grace lasts, any number of times, as a Hello retried after a lost Welcome or two calls across a reconnect's rotation both carry it; a use after the grace revokes the session.
func (m *Module) previous(ctx context.Context, session model.Session, now time.Time) error {
	if session.RotatedAt != nil && now.Before(session.RotatedAt.Add(rotationGrace)) {
		return nil
	}
	if err := m.revoke(ctx, session.ID, now, ReasonTokenReuse); err != nil {
		return err
	}
	return kernel.ErrUnauthenticated
}

// Rotate issues a session's next token; the old one stays valid within the grace period.
func (m *Module) Rotate(ctx context.Context, sessionID kernel.SessionID) (string, error) {
	token, hash, err := newToken()
	if err != nil {
		return "", err
	}
	now := time.Now()
	if err = m.store.Sessions().Rotate(ctx, sessionID, hash, now); err != nil {
		if errors.Is(err, kernel.ErrAccountNotFound) {
			return "", kernel.ErrUnauthenticated
		}
		return "", err
	}
	return token, nil
}

// Check reports whether the session is active and not expired.
func (m *Module) Check(ctx context.Context, sessionID kernel.SessionID) error {
	session, err := m.store.FindSession(ctx, sessionID)
	if err != nil {
		if errors.Is(err, kernel.ErrAccountNotFound) {
			return kernel.ErrUnauthenticated
		}
		return err
	}
	if session.RevokedAt != nil || !time.Now().Before(session.ExpiresAt) {
		return kernel.ErrUnauthenticated
	}
	return nil
}

// Revoke logs out of one session.
func (m *Module) Revoke(ctx context.Context, sessionID kernel.SessionID) error {
	return m.revoke(ctx, sessionID, time.Now(), ReasonLogout)
}

// RevokeAll logs out everywhere.
func (m *Module) RevokeAll(ctx context.Context, accountID kernel.AccountID) error {
	now := time.Now()
	if err := m.store.Sessions().RevokeAll(ctx, accountID, now); err != nil {
		return err
	}
	m.notifier.AccountRevoked(ctx, accountID, ReasonLogout)
	return nil
}

func (m *Module) revoke(ctx context.Context, id kernel.SessionID, now time.Time, reason string) error {
	if err := m.store.Sessions().Revoke(ctx, id, now); err != nil {
		return err
	}
	m.notifier.SessionRevoked(ctx, id, reason)
	return nil
}

// PruneSessions deletes at most limit sessions that ended, revoked or expired, before before; it reports how many.
func (m *Module) PruneSessions(ctx context.Context, before time.Time, limit int) (int64, error) {
	return m.store.Sessions().DeleteEnded(ctx, before, limit)
}

// expiry is the idle period from now, capped at the lifetime from creation.
func (m *Module) expiry(createdAt, now time.Time) time.Time {
	until := now.Add(idleTTL)
	if limit := createdAt.Add(maxLifetime); until.After(limit) {
		until = limit
	}
	return until
}

// extend slides the expiry, at most once every ExtendEvery.
func (m *Module) extend(ctx context.Context, session model.Session, now time.Time) error {
	lastExtended := session.ExpiresAt.Add(-idleTTL)
	if now.Sub(lastExtended) < extendEvery {
		return nil
	}
	until := m.expiry(session.CreatedAt, now)
	if !until.After(session.ExpiresAt) {
		return nil
	}
	return m.store.Sessions().Extend(ctx, session.ID, until)
}

// Settings reads an account's settings.
func (m *Module) Settings(ctx context.Context, id kernel.AccountID) (Settings, error) {
	return m.store.Settings(ctx, id)
}

// UpdateSettings saves an account's settings, if their key bindings are well formed.
func (m *Module) UpdateSettings(ctx context.Context, id kernel.AccountID, st Settings) error {
	if err := st.Check(); err != nil {
		return err
	}
	return m.store.Accounts().UpdateSettings(ctx, id, st)
}

func newToken() (token string, hash []byte, err error) {
	raw := make([]byte, tokenBytes)
	if _, err := rand.Read(raw); err != nil {
		return "", nil, fmt.Errorf("account: token: %w", err)
	}
	token = base64.RawURLEncoding.EncodeToString(raw)
	sum := sha256.Sum256([]byte(token))
	return token, sum[:], nil
}

// busy turns a hash that found no free slot into the module's error.
func busy(err error) error {
	if errors.Is(err, password.ErrBusy) {
		return kernel.ErrBusy
	}
	return err
}
