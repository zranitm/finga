package account_test

import (
	"bytes"
	"context"
	"strings"
	"sync"
	"time"

	application "finga/internal/application/account"
	model "finga/internal/model/account"
	"finga/internal/shared/kernel"
)

// fakeStore is an in-memory Store; the one-active-session index is only tested on real Postgres.
type fakeStore struct {
	mu       sync.Mutex
	accounts map[kernel.AccountID]model.Credentials
	sessions []model.Session
	// what reached the repository, for assertions
	insertedTokenHashes [][]byte
	txCount             int
	failWrites          error // returned by InTx and every direct write when set
}

func newFakeStore() *fakeStore {
	return &fakeStore{accounts: map[kernel.AccountID]model.Credentials{}}
}

func (s *fakeStore) InTx(_ context.Context, fn func(uow application.UnitOfWork) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.txCount++
	if s.failWrites != nil {
		return s.failWrites
	}
	return fn(fakeUOW{s: s})
}

// Accounts and Sessions are the direct writes: each takes the lock a transaction would.
func (s *fakeStore) Accounts() application.AccountWrites { return directAccounts{s} }
func (s *fakeStore) Sessions() application.SessionWrites { return directSessions{s} }

type directAccounts struct{ s *fakeStore }

func (d directAccounts) Insert(ctx context.Context, a model.NewAccount) (created time.Time, err error) {
	err = d.s.direct(func() (err error) { created, err = fakeAccounts(d).Insert(ctx, a); return })
	return
}

func (d directAccounts) UpdateSettings(ctx context.Context, id kernel.AccountID, st model.Settings) error {
	return d.s.direct(func() error { return fakeAccounts(d).UpdateSettings(ctx, id, st) })
}

func (d directAccounts) ReplaceHash(ctx context.Context, id kernel.AccountID, old, hash string) error {
	return d.s.direct(func() error { return fakeAccounts(d).ReplaceHash(ctx, id, old, hash) })
}

type directSessions struct{ s *fakeStore }

func (d directSessions) RevokeAll(ctx context.Context, id kernel.AccountID, at time.Time) error {
	return d.s.direct(func() error { return fakeSessions(d).RevokeAll(ctx, id, at) })
}

func (d directSessions) Revoke(ctx context.Context, id kernel.SessionID, at time.Time) error {
	return d.s.direct(func() error { return fakeSessions(d).Revoke(ctx, id, at) })
}

func (d directSessions) Rotate(ctx context.Context, id kernel.SessionID, hash []byte, at time.Time) error {
	return d.s.direct(func() error { return fakeSessions(d).Rotate(ctx, id, hash, at) })
}

func (d directSessions) Extend(ctx context.Context, id kernel.SessionID, until time.Time) error {
	return d.s.direct(func() error { return fakeSessions(d).Extend(ctx, id, until) })
}

func (d directSessions) DeleteEnded(ctx context.Context, before time.Time, limit int) (n int64, err error) {
	err = d.s.direct(func() (err error) { n, err = fakeSessions(d).DeleteEnded(ctx, before, limit); return })
	return
}

// direct runs one write under the lock, failing as a down database does.
func (s *fakeStore) direct(write func() error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.failWrites != nil {
		return s.failWrites
	}
	return write()
}

func (s *fakeStore) FindByUsername(_ context.Context, username string) (model.Credentials, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, c := range s.accounts {
		if strings.EqualFold(c.Account.Username, username) {
			return c, nil
		}
	}
	return model.Credentials{}, model.ErrNotFound
}

func (s *fakeStore) FindActiveSession(_ context.Context, tokenHash []byte) (model.Session, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, se := range s.sessions {
		if (bytes.Equal(se.TokenHash, tokenHash) || bytes.Equal(se.PreviousTokenHash, tokenHash)) && se.RevokedAt == nil {
			return se, nil
		}
	}
	return model.Session{}, model.ErrNotFound
}

func (s *fakeStore) Settings(_ context.Context, id kernel.AccountID) (model.Settings, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	a, ok := s.accounts[id]
	if !ok {
		return model.Settings{}, model.ErrNotFound
	}
	return a.Account.Settings, nil
}

func (s *fakeStore) activeSessions(id kernel.AccountID) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	n := 0
	for _, se := range s.sessions {
		if se.AccountID == id && se.RevokedAt == nil {
			n++
		}
	}
	return n
}

type fakeUOW struct{ s *fakeStore }

func (u fakeUOW) Accounts() application.Repository        { return fakeAccounts(u) }
func (u fakeUOW) Sessions() application.SessionRepository { return fakeSessions(u) }

type fakeAccounts struct{ s *fakeStore }

// Insert stamps created_at, as the database does.
func (r fakeAccounts) Insert(_ context.Context, a model.NewAccount) (time.Time, error) {
	for _, existing := range r.s.accounts {
		if strings.EqualFold(existing.Account.Username, a.Username) {
			return time.Time{}, model.ErrUsernameTaken
		}
	}
	created := time.Now()
	r.s.accounts[a.ID] = model.Credentials{Account: model.Account{ID: a.ID, Username: a.Username, Settings: a.Settings, CreatedAt: created}, PasswordHash: a.PasswordHash}
	return created, nil
}

func (r fakeAccounts) Lock(_ context.Context, id kernel.AccountID) error {
	if _, ok := r.s.accounts[id]; !ok {
		return model.ErrNotFound
	}
	return nil
}

func (r fakeAccounts) UpdateSettings(_ context.Context, id kernel.AccountID, st model.Settings) error {
	a, ok := r.s.accounts[id]
	if !ok {
		return model.ErrNotFound
	}
	a.Account.Settings = st
	r.s.accounts[id] = a
	return nil
}

// ReplaceHash swaps the hash only while it is still old, as the query does.
func (r fakeAccounts) ReplaceHash(_ context.Context, id kernel.AccountID, old, hash string) error {
	if a, ok := r.s.accounts[id]; ok && a.PasswordHash == old {
		a.PasswordHash = hash
		r.s.accounts[id] = a
	}
	return nil
}

type fakeSessions struct{ s *fakeStore }

// Insert stamps created_at, as the database does.
func (r fakeSessions) Insert(_ context.Context, se model.Session) error {
	se.CreatedAt = time.Now()
	r.s.sessions = append(r.s.sessions, se)
	r.s.insertedTokenHashes = append(r.s.insertedTokenHashes, se.TokenHash)
	return nil
}

func (r fakeSessions) RevokeAll(_ context.Context, id kernel.AccountID, at time.Time) error {
	for i := range r.s.sessions {
		if r.s.sessions[i].AccountID == id && r.s.sessions[i].RevokedAt == nil {
			t := at
			r.s.sessions[i].RevokedAt = &t
		}
	}
	return nil
}

func (r fakeSessions) Revoke(_ context.Context, id kernel.SessionID, at time.Time) error {
	for i := range r.s.sessions {
		if r.s.sessions[i].ID == id && r.s.sessions[i].RevokedAt == nil {
			t := at
			r.s.sessions[i].RevokedAt = &t
		}
	}
	return nil
}

func (s *fakeStore) FindSession(_ context.Context, id kernel.SessionID) (model.Session, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, se := range s.sessions {
		if se.ID == id {
			return se, nil
		}
	}
	return model.Session{}, model.ErrNotFound
}

func (r fakeSessions) Rotate(_ context.Context, id kernel.SessionID, newHash []byte, at time.Time) error {
	for i := range r.s.sessions {
		if r.s.sessions[i].ID == id && r.s.sessions[i].RevokedAt == nil {
			t := at
			r.s.sessions[i].PreviousTokenHash = r.s.sessions[i].TokenHash
			r.s.sessions[i].TokenHash = newHash
			r.s.sessions[i].RotatedAt = &t
			return nil
		}
	}
	return model.ErrNotFound
}

func (r fakeSessions) Lock(_ context.Context, id kernel.SessionID) (model.Session, error) {
	for _, s := range r.s.sessions {
		if s.ID == id {
			return s, nil
		}
	}
	return model.Session{}, model.ErrNotFound
}

func (r fakeSessions) ConsumePrevious(_ context.Context, id kernel.SessionID) error {
	for i := range r.s.sessions {
		if r.s.sessions[i].ID == id {
			r.s.sessions[i].RotatedAt = nil
		}
	}
	return nil
}

// DeleteEnded is a query; its rule is tested on real Postgres.
func (r fakeSessions) DeleteEnded(context.Context, time.Time, int) (int64, error) { return 0, nil }

func (r fakeSessions) Extend(_ context.Context, id kernel.SessionID, until time.Time) error {
	for i := range r.s.sessions {
		if r.s.sessions[i].ID == id {
			r.s.sessions[i].ExpiresAt = until
		}
	}
	return nil
}
