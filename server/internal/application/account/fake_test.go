package account_test

import (
	"bytes"
	"context"
	"strings"
	"sync"
	"time"

	application "finga/internal/application/account"
	model "finga/internal/model/account"
	"finga/internal/model/kernel"
)

// fakeStore is an in-memory Store; the one-active-session index is only tested on real Postgres.
type fakeStore struct {
	mu       sync.Mutex
	accounts map[kernel.AccountID]model.Credentials
	sessions []model.Session
	// what reached the repository, for assertions
	insertedTokenHashes [][]byte
	txCount             int
	aloneCount          int   // writes run outside a transaction
	failWrites          error // returned by InTx and every direct write when set
}

func newFakeStore() *fakeStore {
	return &fakeStore{accounts: map[kernel.AccountID]model.Credentials{}}
}

func (s *fakeStore) InTx(_ context.Context, fn func(tx application.Tx) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.txCount++
	if s.failWrites != nil {
		return s.failWrites
	}
	return fn(fakeWrites{s})
}

// The writes the store runs alone each take the lock a transaction would.
func (s *fakeStore) InsertAccount(ctx context.Context, a model.NewAccount) (created time.Time, err error) {
	err = s.direct(func() (err error) { created, err = fakeWrites{s}.InsertAccount(ctx, a); return })
	return
}

func (s *fakeStore) LockAccount(ctx context.Context, id kernel.AccountID) error {
	return s.direct(func() error { return fakeWrites{s}.LockAccount(ctx, id) })
}

func (s *fakeStore) UpdateSettings(ctx context.Context, id kernel.AccountID, st model.Settings) error {
	return s.direct(func() error { return fakeWrites{s}.UpdateSettings(ctx, id, st) })
}

func (s *fakeStore) ReplacePasswordHash(ctx context.Context, id kernel.AccountID, old, hash string) error {
	return s.direct(func() error { return fakeWrites{s}.ReplacePasswordHash(ctx, id, old, hash) })
}

func (s *fakeStore) InsertSession(ctx context.Context, se model.Session) error {
	return s.direct(func() error { return fakeWrites{s}.InsertSession(ctx, se) })
}

func (s *fakeStore) RevokeSessions(ctx context.Context, id kernel.AccountID, at time.Time) error {
	return s.direct(func() error { return fakeWrites{s}.RevokeSessions(ctx, id, at) })
}

func (s *fakeStore) RevokeSession(ctx context.Context, id kernel.SessionID, at time.Time) error {
	return s.direct(func() error { return fakeWrites{s}.RevokeSession(ctx, id, at) })
}

func (s *fakeStore) RotateSession(ctx context.Context, id kernel.SessionID, hash []byte, at time.Time) error {
	return s.direct(func() error { return fakeWrites{s}.RotateSession(ctx, id, hash, at) })
}

func (s *fakeStore) ExtendSession(ctx context.Context, id kernel.SessionID, until time.Time) error {
	return s.direct(func() error { return fakeWrites{s}.ExtendSession(ctx, id, until) })
}

func (s *fakeStore) DeleteEndedSessions(ctx context.Context, before time.Time, limit int) (n int64, err error) {
	err = s.direct(func() (err error) { n, err = fakeWrites{s}.DeleteEndedSessions(ctx, before, limit); return })
	return
}

// direct runs one write under the lock, failing as a down database does.
func (s *fakeStore) direct(write func() error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.aloneCount++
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
	return model.Credentials{}, kernel.ErrAccountNotFound
}

func (s *fakeStore) FindActiveSession(_ context.Context, tokenHash []byte) (model.Session, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, se := range s.sessions {
		if (bytes.Equal(se.TokenHash, tokenHash) || bytes.Equal(se.PreviousTokenHash, tokenHash)) &&
			se.RevokedAt == nil {
			return se, nil
		}
	}
	return model.Session{}, kernel.ErrAccountNotFound
}

func (s *fakeStore) Settings(_ context.Context, id kernel.AccountID) (model.Settings, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	a, ok := s.accounts[id]
	if !ok {
		return model.Settings{}, kernel.ErrAccountNotFound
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

// fakeWrites is every write, run under the lock the caller holds.
type fakeWrites struct{ s *fakeStore }

// InsertAccount stamps created_at, as the database does.
func (r fakeWrites) InsertAccount(_ context.Context, a model.NewAccount) (time.Time, error) {
	for _, existing := range r.s.accounts {
		if strings.EqualFold(existing.Account.Username, a.Username) {
			return time.Time{}, kernel.ErrUsernameTaken
		}
	}
	created := time.Now()
	r.s.accounts[a.ID] = model.Credentials{
		Account:      model.Account{ID: a.ID, Username: a.Username, Settings: a.Settings, CreatedAt: created},
		PasswordHash: a.PasswordHash,
	}
	return created, nil
}

func (r fakeWrites) LockAccount(_ context.Context, id kernel.AccountID) error {
	if _, ok := r.s.accounts[id]; !ok {
		return kernel.ErrAccountNotFound
	}
	return nil
}

func (r fakeWrites) UpdateSettings(_ context.Context, id kernel.AccountID, st model.Settings) error {
	a, ok := r.s.accounts[id]
	if !ok {
		return kernel.ErrAccountNotFound
	}
	a.Account.Settings = st
	r.s.accounts[id] = a
	return nil
}

// ReplacePasswordHash swaps the hash only while it is still old, as the query does.
func (r fakeWrites) ReplacePasswordHash(_ context.Context, id kernel.AccountID, old, hash string) error {
	if a, ok := r.s.accounts[id]; ok && a.PasswordHash == old {
		a.PasswordHash = hash
		r.s.accounts[id] = a
	}
	return nil
}

// InsertSession stamps created_at, as the database does.
func (r fakeWrites) InsertSession(_ context.Context, se model.Session) error {
	se.CreatedAt = time.Now()
	r.s.sessions = append(r.s.sessions, se)
	r.s.insertedTokenHashes = append(r.s.insertedTokenHashes, se.TokenHash)
	return nil
}

func (r fakeWrites) RevokeSessions(_ context.Context, id kernel.AccountID, at time.Time) error {
	for i := range r.s.sessions {
		if r.s.sessions[i].AccountID == id && r.s.sessions[i].RevokedAt == nil {
			t := at
			r.s.sessions[i].RevokedAt = &t
		}
	}
	return nil
}

func (r fakeWrites) RevokeSession(_ context.Context, id kernel.SessionID, at time.Time) error {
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
	return model.Session{}, kernel.ErrAccountNotFound
}

func (r fakeWrites) RotateSession(_ context.Context, id kernel.SessionID, newHash []byte, at time.Time) error {
	for i := range r.s.sessions {
		if r.s.sessions[i].ID == id && r.s.sessions[i].RevokedAt == nil {
			t := at
			r.s.sessions[i].PreviousTokenHash = r.s.sessions[i].TokenHash
			r.s.sessions[i].TokenHash = newHash
			r.s.sessions[i].RotatedAt = &t
			return nil
		}
	}
	return kernel.ErrAccountNotFound
}

// DeleteEndedSessions is a query; its rule is tested on real Postgres.
func (r fakeWrites) DeleteEndedSessions(context.Context, time.Time, int) (int64, error) {
	return 0, nil
}

func (r fakeWrites) ExtendSession(_ context.Context, id kernel.SessionID, until time.Time) error {
	for i := range r.s.sessions {
		if r.s.sessions[i].ID == id {
			r.s.sessions[i].ExpiresAt = until
		}
	}
	return nil
}
