package transport_test

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	hcharacter "finga/internal/handler/character"
	"finga/internal/handler/transport"
	hworld "finga/internal/handler/world"
	"finga/internal/shared/kernel"
	"finga/pkg/transient"
)

// adminAnswer is one admin request's whole answer, as it goes on the wire.
func adminAnswer(m adminModules, method, path, body string) *httptest.ResponseRecorder {
	h := transport.NewAdmin(transport.AdminOptions{Validate: m.Validate, Log: slog.New(slog.DiscardHandler)},
		hcharacter.AdminRoutes(hcharacter.AdminDeps{Characters: m, Items: m}),
		hworld.AdminRoutes(hworld.AdminDeps{Characters: m, World: m, Items: m}),
	)
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer token")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

// Every error class the admin API answers has its status and its body, byte for byte: the status switch's order decides a wrapped mix.
func TestEveryAdminFailureAnswersItsStatusAndBody(t *testing.T) {
	character := "/admin/characters/" + kernel.NewCharacterID().String()
	json := func(reason, detail string) string {
		if detail == "" {
			return fmt.Sprintf("{\"reason\":%q}\n", reason)
		}
		return fmt.Sprintf("{\"reason\":%q,\"detail\":%q}\n", reason, detail)
	}
	for name, c := range map[string]struct {
		m      adminModules
		path   string
		status int
		body   string
	}{
		"a bad body":                 {adminModules{load: transport.ErrAdminBadBody}, character, 400, json("bad_body", "bad_body")},
		"a bad body, wrapped":        {adminModules{load: fmt.Errorf("%w: %w", transport.ErrAdminBadBody, errors.New(`json: unknown field "x"`))}, character, 400, json("bad_body", `bad_body: json: unknown field "x"`)},
		"bad progress":               {adminModules{load: fmt.Errorf("%w: level 99", transport.ErrAdminBadProgress)}, character, 422, json("bad_progress", "bad_progress: level 99")},
		"a character online":         {adminModules{load: transport.ErrAdminOnline}, character, 409, json("character_online", "")},
		"unauthenticated":            {adminModules{validate: kernel.ErrUnauthenticated}, character, 401, json("unauthenticated", "")},
		"a character not found":      {adminModules{load: kernel.ErrCharacterNotFound}, character, 404, json("character_not_found", "")},
		"a bad id in the path":       {adminModules{}, "/admin/characters/not-an-id", 400, json("bad_id", "")},
		"a bad id from a module":     {adminModules{load: kernel.ErrBadID}, character, 400, json("bad_id", "")},
		"a rule":                     {adminModules{load: kernel.ErrNotEnoughGold}, character, 422, json("not_enough_gold", "")},
		"a retryable rule":           {adminModules{load: kernel.ErrBusy}, character, 503, json("busy", "")},
		"a module down":              {adminModules{load: fmt.Errorf("%w: no database", transient.ErrUnavailable)}, character, 503, json("unavailable", "")},
		"a caller gone":              {adminModules{load: context.Canceled}, character, 503, json("unavailable", "")},
		"a deadline passed":          {adminModules{load: context.DeadlineExceeded}, character, 503, json("unavailable", "")},
		"a mix: the first case wins": {adminModules{load: fmt.Errorf("%w: %w", kernel.ErrCharacterNotFound, transport.ErrAdminOnline)}, character, 409, json("character_online", "")},
		"a plain error":              {adminModules{load: errors.New("boom")}, character, 500, json("internal", "")},
	} {
		rec := adminAnswer(c.m, http.MethodGet, c.path, "")
		if rec.Code != c.status || rec.Body.String() != c.body || rec.Header().Get("Content-Type") != "application/json" {
			t.Errorf("%s: %d %q %q; want %d %q application/json", name, rec.Code, rec.Body.String(), rec.Header().Get("Content-Type"), c.status, c.body)
		}
	}
}

// A path no route has is 404, and a known path with another method is 405 with its Allow header, in the plain text a ServeMux gives.
func TestAnUnknownAdminPathAndMethodAnswerPlainText(t *testing.T) {
	id := kernel.NewCharacterID().String()
	notFound := adminAnswer(adminModules{}, http.MethodGet, "/admin/nothing", "")
	if notFound.Code != 404 || notFound.Body.String() != "404 page not found\n" {
		t.Errorf("unknown path: %d %q", notFound.Code, notFound.Body.String())
	}
	wrong := adminAnswer(adminModules{}, http.MethodDelete, "/admin/characters/"+id, "")
	if wrong.Code != 405 || wrong.Body.String() != "Method Not Allowed\n" || wrong.Header().Get("Allow") != "GET, HEAD" {
		t.Errorf("wrong method: %d %q Allow %q", wrong.Code, wrong.Body.String(), wrong.Header().Get("Allow"))
	}
}
