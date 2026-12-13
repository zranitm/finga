package main

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"google.golang.org/protobuf/proto"

	clientv1 "finga/api/gen/client/v1"
	"finga/internal/handler/playerclient"
	"finga/pkg/retry"
	"finga/pkg/uuidv7"
	"finga/pkg/wsconn"
)

// local reports whether a server URL is on this machine: a loopback address, or a single-label name, as a Compose service on the stack's own network is.
func local(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil {
		return false
	}
	host := u.Hostname()
	if ip := net.ParseIP(host); ip != nil {
		return ip.IsLoopback()
	}
	return host == "localhost" || (host != "" && !strings.Contains(host, "."))
}

// server is the player's way in: REST for accounts and characters, the WebSocket for play.
type server struct {
	playerclient.API
}

// login is a session token, waiting out the login throttle for up to two minutes.
func (g server) login(ctx context.Context, username, password string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	var token string
	err := playerclient.Retry(ctx, retry.Backoff(5*time.Second, time.Minute), func() (err error) {
		token, err = g.Login(ctx, username, password)
		return err
	})
	return token, err
}

// listed is a character as the account's list shows it.
type listed struct {
	ID       string   `json:"id"`
	Name     string   `json:"name"`
	SkillBar []string `json:"skill_bar"` // the skill on each key, "" for none
}

// character is the account's character of that name, made if it has none.
func (g server) character(ctx context.Context, token, name string) (listed, error) {
	var list struct {
		Characters []listed `json:"characters"`
	}
	if err := g.Call(ctx, http.MethodGet, "/api/characters", token, nil, &list); err != nil {
		return listed{}, err
	}
	for _, c := range list.Characters {
		if c.Name == name {
			return c, nil
		}
	}
	var made listed
	err := g.Call(ctx, http.MethodPost, "/api/characters", token, map[string]string{"name": name}, &made)
	return made, err
}

// setSkillBar puts a skill on each key, as the skill window does.
func (g server) setSkillBar(ctx context.Context, token, id string, bar []string) error {
	return g.Call(
		ctx,
		http.MethodPut,
		"/api/characters/"+id+"/skill-bar",
		token,
		map[string][]string{"slots": bar},
		nil,
	)
}

// session is a character in the world, sending commands one at a time and waiting for each one's answer.
type session struct {
	*playerclient.Conn
}

// awaitFor is how long a command's answer, or the Welcome, may take.
const awaitFor = 10 * time.Second

// join enters the world with the character, as a client does, and returns once the Welcome came.
func (g server) join(ctx context.Context, token, characterID string) (*session, *clientv1.Welcome, error) {
	conn, err := playerclient.Dial(ctx, g.URL, playerclient.DialOptions{})
	if err != nil {
		return nil, nil, err
	}
	s := &session{conn}
	if err := conn.Hello(ctx, token, characterID); err != nil {
		s.close()
		return nil, nil, err
	}
	m, err := conn.Await(ctx, awaitFor, func(m wsconn.Message) bool { _, ok := m.Data.(*clientv1.Welcome); return ok })
	if err != nil {
		s.close()
		return nil, nil, fmt.Errorf("no Welcome: %w", err)
	}
	return s, m.Data.(*clientv1.Welcome), nil //nolint:forcetypeassert // Await matched it
}

// rateLimited is the server's RATE_LIMITED, as testdata/errors/codes.json lists it: a command over its group's rate, refused before it went anywhere.
const rateLimited = 100007

// hpFull is the world's HP_FULL, as testdata/errors/codes.json lists it: a potion refused because HP is already full.
const hpFull = 330013

// refused is a command the game turned down, with its code.
type refused struct {
	command string
	code    int32
}

func (e refused) Error() string { return fmt.Sprintf("%s refused with code %d", e.command, e.code) }

// do sends a command and waits for its Response, sending it again after a pause while the server says to slow down, as a client would: an error when it is refused, naming the code.
func (s *session) do(ctx context.Context, d proto.Message) error {
	for wait := 250 * time.Millisecond; ; wait *= 2 {
		code, err := s.try(ctx, d)
		switch {
		case err != nil:
			return err
		case code == 0:
			return nil
		case code != rateLimited || wait > 4*time.Second:
			return refused{command: fmt.Sprintf("%T", d), code: code}
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(wait):
		}
	}
}

// try sends a command once: its Response's code, 0 when it went through.
func (s *session) try(ctx context.Context, d proto.Message) (int32, error) {
	reqID := uuidv7.NewString()
	if err := s.Send(ctx, reqID, d); err != nil {
		return 0, err
	}
	m, err := s.Await(
		ctx,
		awaitFor,
		func(m wsconn.Message) bool { _, ok := m.Data.(*clientv1.Response); return ok && m.ReqID == reqID },
	)
	if err != nil {
		return 0, err
	}
	return m.Data.(*clientv1.Response).GetCode(), nil //nolint:forcetypeassert // await matched it
}

func (s *session) close() { s.Close("seeded") }
