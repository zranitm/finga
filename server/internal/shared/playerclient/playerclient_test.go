package playerclient_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/coder/websocket"

	clientv1 "finga/api/gen/client/v1"
	"finga/internal/shared/playerclient"
	"finga/internal/shared/protocol"
	"finga/pkg/retry"
	"finga/pkg/wsconn"
)

func TestSignUpFindsATakenAccountAndLoginGivesAToken(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var in map[string]string
		_ = json.NewDecoder(r.Body).Decode(&in)
		switch {
		case r.URL.Path == "/api/accounts" && in["username"] == "taken":
			w.WriteHeader(http.StatusConflict)
		case r.URL.Path == "/api/accounts":
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`{"id":"a"}`))
		case r.URL.Path == "/api/sessions":
			_, _ = w.Write([]byte(`{"token":"tok-` + in["username"] + `"}`))
		}
	}))
	defer srv.Close()
	api := playerclient.API{URL: srv.URL}
	if made, err := api.SignUp(t.Context(), "new", playerclient.Password); !made || err != nil {
		t.Errorf("a new account: made %v, %v", made, err)
	}
	if made, err := api.SignUp(t.Context(), "taken", playerclient.Password); made || err != nil {
		t.Errorf("a taken one: made %v, %v", made, err)
	}
	if token, err := api.Login(t.Context(), "ann", playerclient.Password); token != "tok-ann" || err != nil {
		t.Errorf("login %q, %v", token, err)
	}
}

func TestACallSendsItsTokenAndBodyAndNamesARefusal(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer tok" {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"code":1}`))
			return
		}
		_, _ = w.Write([]byte(`{"name":"Ayla"}`))
	}))
	defer srv.Close()
	api := playerclient.API{URL: srv.URL}
	var out struct{ Name string }
	if err := api.Call(t.Context(), http.MethodGet, "/api/x", "tok", nil, &out); err != nil || out.Name != "Ayla" {
		t.Errorf("with its token: %+v, %v", out, err)
	}
	err := api.Call(t.Context(), http.MethodGet, "/api/x", "", nil, nil)
	r, ok := errors.AsType[*playerclient.Refused](err)
	if !ok || r.Status != http.StatusUnauthorized || r.Call != "GET /api/x" {
		t.Errorf("without it: %v", err)
	}
}

func TestRetryWaitsOutABusyServerAndStopsAtTheContext(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if calls.Add(1) < 3 {
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		_, _ = w.Write([]byte(`{}`))
	}))
	defer srv.Close()
	api := playerclient.API{URL: srv.URL}
	call := func() error { return api.Call(t.Context(), http.MethodGet, "/x", "", nil, nil) }
	if err := playerclient.Retry(t.Context(), retry.Backoff(time.Millisecond, 5*time.Millisecond), call); err != nil {
		t.Fatalf("two busy answers then ok: %v", err)
	}
	if calls.Load() != 3 {
		t.Errorf("%d calls, want 3", calls.Load())
	}
	// a 404 is not busy: no retry
	calls.Store(0)
	missing := httptest.NewServer(http.NotFoundHandler())
	defer missing.Close()
	gone := playerclient.API{URL: missing.URL}
	err := playerclient.Retry(t.Context(), retry.Backoff(time.Millisecond, time.Millisecond), func() error {
		calls.Add(1)
		return gone.Call(t.Context(), http.MethodGet, "/x", "", nil, nil)
	})
	if err == nil || calls.Load() != 1 {
		t.Errorf("a 404: %d calls, %v; want one, refused", calls.Load(), err)
	}
	// busy for good: ends with the context, and says the refusal
	always := httptest.NewServer(
		http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusServiceUnavailable) }),
	)
	defer always.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()
	busy := playerclient.API{URL: always.URL}
	err = playerclient.Retry(ctx, retry.Backoff(time.Millisecond, 5*time.Millisecond), func() error {
		return busy.Call(context.Background(), http.MethodGet, "/x", "", nil, nil)
	})
	if !playerclient.Busy(err) {
		t.Errorf("a server busy for good ended with %v, want its last refusal", err)
	}
}

// A server that answers a Hello with a Welcome, and echoes the origin it saw.
func welcomeServer(t *testing.T, origin *atomic.Value) *httptest.Server {
	t.Helper()
	server := protocol.ServerCodec(wsconn.Binary)
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin.Store(r.Header.Get("Origin"))
		c, err := websocket.Accept(w, r, &websocket.AcceptOptions{
			Subprotocols: []string{protocol.SubprotocolProto}, InsecureSkipVerify: true,
		})
		if err != nil {
			return
		}
		defer func() { _ = c.CloseNow() }()
		_, data, err := c.Read(r.Context())
		if err != nil {
			return
		}
		hello, err := server.Decode(data)
		if err != nil {
			return
		}
		h, _ := hello.Data.(*clientv1.Hello)
		for _, m := range []wsconn.Message{
			{Data: &clientv1.Pong{}}, // before the Welcome, to be passed over
			{Data: &clientv1.Welcome{Token: "rotated-" + h.GetToken(), MapId: h.GetCharacterId()}},
		} {
			out, err := server.Encode(m)
			if err != nil {
				return
			}
			_ = c.Write(r.Context(), websocket.MessageBinary, out)
		}
		<-r.Context().Done()
	}))
}

func TestAConnectionSaysHelloAndAwaitsTheWelcome(t *testing.T) {
	var origin atomic.Value
	srv := welcomeServer(t, &origin)
	defer srv.Close()
	conn, err := playerclient.Dial(t.Context(), srv.URL, playerclient.DialOptions{Origin: "http://page.test"})
	if err != nil {
		t.Fatal(err)
	}
	defer conn.CloseNow()
	if err := conn.Hello(t.Context(), "tok", "c-1"); err != nil {
		t.Fatal(err)
	}
	m, err := conn.Await(
		t.Context(),
		5*time.Second,
		func(m wsconn.Message) bool { _, ok := m.Data.(*clientv1.Welcome); return ok },
	)
	if err != nil {
		t.Fatal(err)
	}
	if w := m.Data.(*clientv1.Welcome); w.GetToken() != "rotated-tok" ||
		w.GetMapId() != "c-1" { //nolint:forcetypeassert // matched
		t.Errorf("welcome %+v", w)
	}
	if got := origin.Load(); got != "http://page.test" {
		t.Errorf("the server saw the origin %v", got)
	}
}

func TestAwaitEndsWithTheConnectionAndWithItsTimeout(t *testing.T) {
	var origin atomic.Value
	srv := welcomeServer(t, &origin)
	defer srv.Close()
	conn, err := playerclient.Dial(t.Context(), srv.URL, playerclient.DialOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := conn.Await(t.Context(), 30*time.Millisecond, func(wsconn.Message) bool { return false }); err == nil {
		t.Error("a message that never came was awaited without a timeout")
	}
	conn.CloseNow()
	select {
	case <-conn.Done:
	case <-time.After(5 * time.Second):
		t.Fatal("the reader did not end with the connection")
	}
	start := time.Now()
	if _, err := conn.Await(
		t.Context(),
		30*time.Second,
		func(wsconn.Message) bool { return false },
	); err == nil ||
		time.Since(start) > 5*time.Second {
		t.Errorf("a closed connection was awaited for %v: %v", time.Since(start), err)
	}
}

func TestAReaderThatBlocksLetsGoWhenToldAndOneThatDropsNeverHolds(t *testing.T) {
	var origin atomic.Value
	srv := welcomeServer(t, &origin) // answers a Hello with two messages
	defer srv.Close()
	tests := []struct {
		name  string
		block bool
	}{{"a blocking reader, its buffer full", true}, {"a dropping one, its buffer full", false}}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			quit := make(chan struct{})
			conn, err := playerclient.Dial(
				t.Context(),
				srv.URL,
				playerclient.DialOptions{Buffer: 1, Block: tt.block, Quit: quit},
			)
			if err != nil {
				t.Fatal(err)
			}
			if err := conn.Hello(t.Context(), "tok", "c-1"); err != nil {
				t.Fatal(err)
			}
			time.Sleep(50 * time.Millisecond) // both messages came; one is held, the reader at the second or past it
			select {
			case <-conn.Done:
				t.Fatal("the reader ended before it was told to")
			default:
			}
			if tt.block {
				close(quit) // the bot hung up: its reader may stop though nobody reads
			} else {
				conn.CloseNow()
			}
			select {
			case <-conn.Done:
			case <-time.After(5 * time.Second):
				t.Fatal("the reader never ended")
			}
		})
	}
}

func TestAFrameThatWontDecodeIsToldAndSkipped(t *testing.T) {
	server := protocol.ServerCodec(wsconn.Binary)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := websocket.Accept(w, r, &websocket.AcceptOptions{Subprotocols: []string{protocol.SubprotocolProto}})
		if err != nil {
			return
		}
		defer func() { _ = c.CloseNow() }()
		good, _ := server.Encode(wsconn.Message{Data: &clientv1.Pong{}})
		_ = c.Write(r.Context(), websocket.MessageBinary, []byte{0xff, 0xff, 0xff, 0xff, 0xff})
		_ = c.Write(r.Context(), websocket.MessageBinary, good)
		<-r.Context().Done()
	}))
	defer srv.Close()
	bad := make(chan error, 4)
	conn, err := playerclient.Dial(
		t.Context(),
		srv.URL,
		playerclient.DialOptions{OnBadFrame: func(err error) { bad <- err }},
	)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.CloseNow()
	if _, err := conn.Await(
		t.Context(),
		5*time.Second,
		func(m wsconn.Message) bool { return m.Type == "Pong" },
	); err != nil {
		t.Fatalf("the good frame after the bad one: %v", err)
	}
	select {
	case <-bad:
	default:
		t.Error("the bad frame was skipped without a word")
	}
}
