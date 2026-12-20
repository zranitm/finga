// Package client is the Go game client, how a test player reaches the game: the account side over REST, the world over the
// WebSocket, as the browser client does, and the frames read back into whole views (Expander). The bot, the testers and the end-to-end tests each wrap it.
package client

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/cenkalti/backoff/v5"
)

// Password is the one the test players' accounts are made with.
const Password = "correct horse"

// API is the account side of a server: its REST calls, JSON in and out.
type API struct {
	URL  string       // the server's origin, http://host:port
	HTTP *http.Client // nil is http.DefaultClient
}

// Refused is a call the server answered with an error status.
type Refused struct {
	Call   string // the method and path
	Status int
	Body   []byte
}

func (e *Refused) Error() string {
	return fmt.Sprintf("%s: %d %s", e.Call, e.Status, bytes.TrimSpace(e.Body))
}

// Call is one REST call: body, if set, is sent as JSON, token, if set, as the bearer, and a success answer is read into out, if set.
func (a API) Call(ctx context.Context, method, path, token string, body, out any) error {
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			return err
		}
	}
	req, err := http.NewRequestWithContext(ctx, method, a.URL+path, &buf)
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	client := a.HTTP
	if client == nil {
		client = http.DefaultClient
	}
	res, err := client.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(res.Body)
	if err != nil {
		return err
	}
	if res.StatusCode >= http.StatusMultipleChoices {
		return &Refused{Call: method + " " + path, Status: res.StatusCode, Body: raw}
	}
	if out != nil {
		return json.Unmarshal(raw, out)
	}
	return nil
}

// SignUp makes the account, or finds it taken: true when this call made it.
func (a API) SignUp(ctx context.Context, username, password string) (bool, error) {
	err := a.Call(
		ctx,
		http.MethodPost,
		"/api/accounts",
		"",
		map[string]string{"username": username, "password": password},
		nil,
	)
	if r, ok := errors.AsType[*Refused](err); ok && r.Status == http.StatusConflict {
		return false, nil
	}
	return err == nil, err
}

// Login is a session token for the account.
func (a API) Login(ctx context.Context, username, password string) (string, error) {
	var out struct {
		Token string `json:"token"`
	}
	err := a.Call(
		ctx,
		http.MethodPost,
		"/api/sessions",
		"",
		map[string]string{"username": username, "password": password},
		&out,
	)
	return out.Token, err
}

// Busy is whether err is a refusal worth trying again: 429, a call over its rate or past the login throttle, or 503.
func Busy(err error) bool {
	r, ok := errors.AsType[*Refused](err)
	return ok && (r.Status == http.StatusTooManyRequests || r.Status == http.StatusServiceUnavailable)
}

// Retry runs call until it is not refused as busy, waiting as wait says between the tries, or until ctx ends, when the
// last refusal is the error.
func Retry(ctx context.Context, wait *backoff.ExponentialBackOff, call func() error) error {
	wait.Reset()
	for {
		err := call()
		if !Busy(err) {
			return err
		}
		t := time.NewTimer(wait.NextBackOff())
		select {
		case <-ctx.Done():
			t.Stop()
			return err
		case <-t.C:
		}
	}
}
