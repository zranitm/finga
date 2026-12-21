package rest_test

import (
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"finga/internal/handler/transport/transporttest"

	"github.com/gin-gonic/gin"
	"go.opentelemetry.io/otel/trace/noop"

	"finga/internal/handler/transport/rest"
	"finga/pkg/panics"
)

// named answers with its own name, so a test sees which handler a path reached.
func named(name string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(name)) })
}

// restAPI is one REST route that answers "api".
func restAPI(r rest.REST) { r.Public.POST("/accounts", gin.WrapH(named("api"))) }

func TestMount(t *testing.T) {
	log := slog.New(slog.DiscardHandler)
	tests := []struct {
		name     string
		method   string
		path     string
		wantCode int
		wantBody string // a substring of the body
	}{
		{name: "rest_under_api", method: "POST", path: "/api/accounts", wantCode: http.StatusOK, wantBody: "api"},
		{name: "ws_at_ws", method: "GET", path: "/ws", wantCode: http.StatusOK, wantBody: "ws"},
		{name: "ws_is_get_only", method: "POST", path: "/ws", wantCode: http.StatusMethodNotAllowed},
		{name: "no_metrics", method: "GET", path: "/metrics", wantCode: http.StatusNotFound},
		{name: "no_healthz", method: "GET", path: "/healthz", wantCode: http.StatusNotFound},
		{name: "no_readyz", method: "GET", path: "/readyz", wantCode: http.StatusNotFound},
		{name: "unknown_path", method: "GET", path: "/nope", wantCode: http.StatusNotFound},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := rest.NewEngine()
			opts := rest.Options{
				Logger:   log,
				Panics:   panics.NewRecorder(log, nil),
				Traces:   noop.NewTracerProvider(),
				Errors:   transporttest.Errors(),
				Statuses: statuses(),
				Observer: &fakeRequests{},
			}
			rest.Mount(e, opts, named("ws"), restAPI)
			rec := httptest.NewRecorder()
			e.ServeHTTP(rec, httptest.NewRequest(tt.method, tt.path, nil))
			if rec.Code != tt.wantCode {
				t.Fatalf(
					"%s %s: status %d, want %d (body %q)",
					tt.method,
					tt.path,
					rec.Code,
					tt.wantCode,
					rec.Body.String(),
				)
			}
			if !strings.Contains(rec.Body.String(), tt.wantBody) {
				t.Errorf("%s %s: body %q, want it to contain %q", tt.method, tt.path, rec.Body.String(), tt.wantBody)
			}
		})
	}
}
