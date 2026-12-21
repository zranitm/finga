package rest_test

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"finga/internal/handler/transport/transporttest"

	"finga/internal/handler/adminapi"
	hcharacter "finga/internal/handler/character"
	"finga/internal/handler/transport/rest"
	hworld "finga/internal/handler/world"
	"finga/internal/model/kernel"
	"finga/pkg/transient"
)

// adminAnswer is one admin request's whole answer, as it goes on the wire.
func adminAnswer(m adminModules, method, path, body string) *httptest.ResponseRecorder {
	h := rest.NewAdmin(
		rest.AdminOptions{Validate: m.Validate, Log: slog.New(slog.DiscardHandler), Errors: transporttest.Errors()},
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
		"a bad body":                 {adminModules{load: rest.ErrAdminBadBody}, character, 400, json("bad_body", "bad_body")},
		"a bad body, wrapped":        {adminModules{load: fmt.Errorf("%w: %w", rest.ErrAdminBadBody, errors.New(`json: unknown field "x"`))}, character, 400, json("bad_body", `bad_body: json: unknown field "x"`)},
		"bad progress":               {adminModules{load: fmt.Errorf("%w: level 99", rest.ErrAdminBadProgress)}, character, 422, json("bad_progress", "bad_progress: level 99")},
		"a character online":         {adminModules{load: rest.ErrAdminOnline}, character, 409, json("character_online", "")},
		"unauthenticated":            {adminModules{validate: kernel.ErrUnauthenticated}, character, 401, json("unauthenticated", "")},
		"a character not found":      {adminModules{load: kernel.ErrCharacterNotFound}, character, 404, json("character_not_found", "")},
		"a bad id in the path":       {adminModules{}, "/admin/characters/not-an-id", 400, json("bad_id", "")},
		"a bad id from a module":     {adminModules{load: kernel.ErrBadID}, character, 400, json("bad_id", "")},
		"a rule":                     {adminModules{load: kernel.ErrNotEnoughGold}, character, 422, json("not_enough_gold", "")},
		"a retryable rule":           {adminModules{load: kernel.ErrBusy}, character, 503, json("busy", "")},
		"a module down":              {adminModules{load: fmt.Errorf("%w: no database", transient.ErrUnavailable)}, character, 503, json("unavailable", "")},
		"a caller gone":              {adminModules{load: context.Canceled}, character, 503, json("unavailable", "")},
		"a deadline passed":          {adminModules{load: context.DeadlineExceeded}, character, 503, json("unavailable", "")},
		"a mix: the first case wins": {adminModules{load: fmt.Errorf("%w: %w", kernel.ErrCharacterNotFound, rest.ErrAdminOnline)}, character, 409, json("character_online", "")},
		"a plain error":              {adminModules{load: errors.New("boom")}, character, 500, json("internal", "")},
	} {
		rec := adminAnswer(c.m, http.MethodGet, c.path, "")
		if rec.Code != c.status || rec.Body.String() != c.body ||
			rec.Header().Get("Content-Type") != "application/json" {
			t.Errorf(
				"%s: %d %q %q; want %d %q application/json",
				name,
				rec.Code,
				rec.Body.String(),
				rec.Header().Get("Content-Type"),
				c.status,
				c.body,
			)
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
	if wrong.Code != 405 || wrong.Body.String() != "Method Not Allowed\n" ||
		wrong.Header().Get("Allow") != "GET, HEAD" {
		t.Errorf("wrong method: %d %q Allow %q", wrong.Code, wrong.Body.String(), wrong.Header().Get("Allow"))
	}
}

// Without a valid token every path answers 401, the paths no route has and the methods a route lacks too, so the API doesn't show which paths exist.
func TestWithoutATokenEveryPathAnswersUnauthenticated(t *testing.T) {
	m := adminModules{}
	h := rest.NewAdmin(
		rest.AdminOptions{Validate: m.Validate, Log: slog.New(slog.DiscardHandler), Errors: transporttest.Errors()},
		hcharacter.AdminRoutes(hcharacter.AdminDeps{Characters: m, Items: m}),
		hworld.AdminRoutes(hworld.AdminDeps{Characters: m, World: m, Items: m}),
	)
	id := kernel.NewCharacterID().String()
	for _, c := range []struct{ method, path string }{
		{http.MethodGet, "/admin/nothing"},
		{http.MethodGet, "/"},
		{http.MethodDelete, "/admin/characters/" + id},
		{http.MethodGet, "/admin/characters/" + id + "/nothing"},
	} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(c.method, c.path, nil))
		if rec.Code != http.StatusUnauthorized || rec.Body.String() != "{\"reason\":\"unauthenticated\"}\n" {
			t.Errorf("%s %s: %d %q; want 401 unauthenticated", c.method, c.path, rec.Code, rec.Body.String())
		}
	}
}

// A body takes one JSON document: anything after it is a bad body.
func TestATrailingDocumentIsABadBody(t *testing.T) {
	waypoints := "/admin/characters/" + kernel.NewCharacterID().String() + "/waypoints"
	for _, body := range []string{`{"waypoints": []} {"waypoints": []}`, `{"waypoints": []} junk`} {
		rec := adminAnswer(adminModules{}, http.MethodPost, waypoints, body)
		if rec.Code != http.StatusBadRequest ||
			rec.Body.String() != `{"reason":"bad_body","detail":"bad_body: api: malformed request body"}`+"\n" {
			t.Errorf("%q: %d %q; want 400 bad_body", body, rec.Code, rec.Body.String())
		}
	}
	if rec := adminAnswer(
		adminModules{},
		http.MethodPost,
		waypoints,
		`{"waypoints": []}`+"\n",
	); rec.Code != http.StatusNoContent {
		t.Errorf("a document and a newline: %d %q, want 204", rec.Code, rec.Body.String())
	}
}

// The modules' admin routes are built together on one engine, which Gin refuses at startup if two collide; each answers its own path.
func TestEveryAdminRouteIsRouted(t *testing.T) {
	id := kernel.NewCharacterID().String()
	for _, r := range []struct{ method, path string }{
		{http.MethodGet, adminapi.PathCharacter}, {http.MethodGet, adminapi.PathItems}, {http.MethodPost, adminapi.PathItems},
		{http.MethodPost, adminapi.PathPieces}, {http.MethodPost, adminapi.PathGold}, {http.MethodPut, adminapi.PathProgress},
		{http.MethodPost, adminapi.PathWaypoints}, {http.MethodPut, adminapi.PathEnhance},
	} {
		rec := adminAnswer(adminModules{}, r.method, strings.ReplaceAll(r.path, "{id}", id), "not json")
		if rec.Code == http.StatusNotFound && strings.HasPrefix(rec.Body.String(), "404 page") ||
			rec.Code == http.StatusMethodNotAllowed {
			t.Errorf("%s %s is not routed: %d", r.method, r.path, rec.Code)
		}
	}
}
