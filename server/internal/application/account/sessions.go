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
	"finga/internal/shared/kernel"
	"finga/pkg/ratelimit"
)

// RegisterInput is a sign-up.
type RegisterInput struct {
	Username string
	Password string
}

// LoginInput is a login.
type LoginInput struct {
	Username string
	Password string
}

// casesDeps are what the use cases is built over.
type casesDeps struct {
	Store    Store
	Notifier Notifier         // hears of every ended session
	Hasher   *password.Hasher // the Argon2id cost and how many hashes run at once, from the config
}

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

// cases is the account module's use cases. It implements pkg/auth.
type cases struct {
	store    Store
	notifier Notifier
	hasher   *password.Hasher
	dummy    string            // verified for unknown usernames, so they take as long
	byUser   ratelimit.Limiter // per-IP limits belong to the edge (nginx)
}

// newCases wires the use cases over deps; it fails when the hasher cannot make the dummy hash.
func newCases(deps casesDeps) (*cases, error) {
	dummy, err := deps.Hasher.Hash(context.Background(), dummySecret)
	if err != nil {
		return nil, fmt.Errorf("account: dummy hash: %w", err)
	}
	return &cases{
		store:    deps.Store,
		notifier: deps.Notifier,
		hasher:   deps.Hasher,
		dummy:    dummy,
		byUser:   ratelimit.NewBuckets(loginRatePerMinute/60.0, loginBurst),
	}, nil
}

// Register creates an account; the repository only ever sees the password hash.
func (s *cases) Register(ctx context.Context, in RegisterInput) (model.Account, error) {
	if !wellFormed(in.Username) {
		return model.Account{}, kernel.ErrBadUsername
	}
	if len(in.Password) < passwordMin || len(in.Password) > passwordMax {
		return model.Account{}, kernel.ErrBadPassword
	}
	hash, err := s.hasher.Hash(ctx, in.Password)
	if err != nil {
		return model.Account{}, busy(err)
	}
	a := model.NewAccount{ID: kernel.NewAccountID(), Username: in.Username, PasswordHash: hash}
	created, err := s.store.Accounts().Insert(ctx, a)
	if err != nil {
		return model.Account{}, err
	}
	return model.Account{ID: a.ID, Username: a.Username, Settings: a.Settings, CreatedAt: created}, nil
}

// wellFormed reports whether name has the shape a username is registered in.
func wellFormed(name string) bool {
	return len(name) >= usernameMin && len(name) <= usernameMax && usernameRe.MatchString(name)
}

// Login throttles per username, verifies the credentials and issues a session token. A username no registration could have made is bad credentials, with the dummy hash's time, and takes no bucket: the throttle stores a key per username for ten minutes, which a public route must not give to any string.
func (s *cases) Login(ctx context.Context, in LoginInput) (string, error) {
	if !wellFormed(in.Username) {
		return "", s.unknown(ctx, in.Password)
	}
	if !s.byUser.Allow(strings.ToLower(in.Username)) {
		return "", kernel.ErrLoginRateLimited
	}
	id, err := s.Verify(ctx, in.Username, in.Password)
	if err != nil {
		return "", err
	}
	return s.Issue(ctx, id)
}

// Verify returns the account the credentials name: an unknown username checks a dummy hash, and a match at another cost is rehashed.
func (s *cases) Verify(ctx context.Context, username, pw string) (kernel.AccountID, error) {
	creds, err := s.store.FindByUsername(ctx, username)
	if err != nil {
		if errors.Is(err, kernel.ErrAccountNotFound) {
			return kernel.AccountID{}, s.unknown(ctx, pw)
		}
		return kernel.AccountID{}, err
	}
	ok, err := s.hasher.Verify(ctx, creds.PasswordHash, pw)
	if errors.Is(err, password.ErrBusy) {
		return kernel.AccountID{}, kernel.ErrBusy
	}
	if err != nil {
		return kernel.AccountID{}, fmt.Errorf("account %s: %w", creds.Account.ID, err)
	}
	if !ok {
		return kernel.AccountID{}, kernel.ErrUnauthenticated
	}
	if s.hasher.NeedsRehash(creds.PasswordHash) {
		if err := s.rehash(ctx, creds, pw); err != nil {
			return kernel.AccountID{}, err
		}
	}
	return creds.Account.ID, nil
}

// unknown is the answer for a username nobody has: the dummy hash is verified, so it takes what a known one takes, and the credentials are bad.
func (s *cases) unknown(ctx context.Context, pw string) error {
	if _, err := s.hasher.Verify(ctx, s.dummy, pw); errors.Is(err, password.ErrBusy) {
		return kernel.ErrBusy
	}
	return kernel.ErrUnauthenticated
}

// rehash stores the verified password at the configured cost; with no hash slot free, the next login does.
func (s *cases) rehash(ctx context.Context, creds model.Credentials, pw string) error {
	hash, err := s.hasher.Hash(ctx, pw)
	if errors.Is(err, password.ErrBusy) {
		return nil
	}
	if err != nil {
		return err
	}
	return s.store.Accounts().ReplaceHash(ctx, creds.Account.ID, creds.PasswordHash, hash)
}

// Issue starts a session and returns its token, replacing older sessions under the account lock; a unique-index race retries once.
func (s *cases) Issue(ctx context.Context, accountID kernel.AccountID) (string, error) {
	token, hash, err := newToken()
	if err != nil {
		return "", err
	}
	now := time.Now()
	session := model.Session{
		ID:        kernel.NewSessionID(),
		AccountID: accountID,
		TokenHash: hash,
		ExpiresAt: s.expiry(now, now),
	}
	for attempt := 0; ; attempt++ {
		err = s.store.InTx(ctx, func(uow UnitOfWork) error {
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
		s.notifier.AccountRevoked(ctx, accountID, ReasonNewLogin) // the older session's connection, if any
		return token, nil
	}
}

// Validate resolves a token to its session and slides the expiry; the rotated-out token passes in the grace period.
func (s *cases) Validate(ctx context.Context, token string) (model.Principal, error) {
	hash := sha256.Sum256([]byte(token))
	session, err := s.store.FindActiveSession(ctx, hash[:])
	if err != nil {
		if errors.Is(err, kernel.ErrAccountNotFound) {
			return model.Principal{}, kernel.ErrUnauthenticated
		}
		return model.Principal{}, err
	}
	now := time.Now()
	if !now.Before(session.ExpiresAt) {
		return model.Principal{}, kernel.ErrUnauthenticated
	}
	if !bytes.Equal(session.TokenHash, hash[:]) {
		if err := s.previous(ctx, session, now); err != nil {
			return model.Principal{}, err
		}
	}
	if err := s.extend(ctx, session, now); err != nil {
		return model.Principal{}, err
	}
	return model.Principal{AccountID: session.AccountID, SessionID: session.ID}, nil
}

// previous lets the old token through while the grace lasts, any number of times, as a Hello retried after a lost Welcome or two calls across a reconnect's rotation both carry it; a use after the grace revokes the session.
func (s *cases) previous(ctx context.Context, session model.Session, now time.Time) error {
	if session.RotatedAt != nil && now.Before(session.RotatedAt.Add(rotationGrace)) {
		return nil
	}
	if err := s.revoke(ctx, session.ID, now, ReasonTokenReuse); err != nil {
		return err
	}
	return kernel.ErrUnauthenticated
}

// Rotate issues a session's next token; the old one stays valid within the grace period.
func (s *cases) Rotate(ctx context.Context, sessionID kernel.SessionID) (string, error) {
	token, hash, err := newToken()
	if err != nil {
		return "", err
	}
	now := time.Now()
	if err = s.store.Sessions().Rotate(ctx, sessionID, hash, now); err != nil {
		if errors.Is(err, kernel.ErrAccountNotFound) {
			return "", kernel.ErrUnauthenticated
		}
		return "", err
	}
	return token, nil
}

// Check reports whether the session is active and not expired.
func (s *cases) Check(ctx context.Context, sessionID kernel.SessionID) error {
	session, err := s.store.FindSession(ctx, sessionID)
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
func (s *cases) Revoke(ctx context.Context, sessionID kernel.SessionID) error {
	return s.revoke(ctx, sessionID, time.Now(), ReasonLogout)
}

// RevokeAll logs out everywhere.
func (s *cases) RevokeAll(ctx context.Context, accountID kernel.AccountID) error {
	now := time.Now()
	if err := s.store.Sessions().RevokeAll(ctx, accountID, now); err != nil {
		return err
	}
	s.notifier.AccountRevoked(ctx, accountID, ReasonLogout)
	return nil
}

func (s *cases) revoke(ctx context.Context, id kernel.SessionID, now time.Time, reason string) error {
	if err := s.store.Sessions().Revoke(ctx, id, now); err != nil {
		return err
	}
	s.notifier.SessionRevoked(ctx, id, reason)
	return nil
}

// PruneSessions deletes at most limit sessions that ended, revoked or expired, before before; it reports how many.
func (s *cases) PruneSessions(ctx context.Context, before time.Time, limit int) (int64, error) {
	return s.store.Sessions().DeleteEnded(ctx, before, limit)
}

// expiry is the idle period from now, capped at the lifetime from creation.
func (s *cases) expiry(createdAt, now time.Time) time.Time {
	until := now.Add(idleTTL)
	if limit := createdAt.Add(maxLifetime); until.After(limit) {
		until = limit
	}
	return until
}

// extend slides the expiry, at most once every ExtendEvery.
func (s *cases) extend(ctx context.Context, session model.Session, now time.Time) error {
	lastExtended := session.ExpiresAt.Add(-idleTTL)
	if now.Sub(lastExtended) < extendEvery {
		return nil
	}
	until := s.expiry(session.CreatedAt, now)
	if !until.After(session.ExpiresAt) {
		return nil
	}
	return s.store.Sessions().Extend(ctx, session.ID, until)
}

// Settings reads an account's settings.
func (s *cases) Settings(ctx context.Context, id kernel.AccountID) (model.Settings, error) {
	return s.store.Settings(ctx, id)
}

// UpdateSettings saves an account's settings, if their key bindings are well formed.
func (s *cases) UpdateSettings(ctx context.Context, id kernel.AccountID, st model.Settings) error {
	if err := st.Check(); err != nil {
		return err
	}
	return s.store.Accounts().UpdateSettings(ctx, id, st)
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
