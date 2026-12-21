package rest

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"strings"

	"finga/internal/handler/transport"

	"github.com/gin-gonic/gin"

	"finga/internal/handler/adminapi"
	"finga/internal/model/kernel"
	"finga/pkg/transient"
)

// adminMaxBody bounds an admin request's body; the largest, a character's progress, is a few kilobytes.
const adminMaxBody = 64 << 10

// The failures only the admin API has, answered with their reason; adminFailures holds each one's status.
var (
	ErrAdminBadBody     = errors.New("bad_body")         // a body that isn't the path's JSON
	ErrAdminBadProgress = errors.New("bad_progress")     // progress the game data doesn't allow
	ErrAdminOnline      = errors.New("character_online") // the world holds the character, and would overwrite the write
)

// AdminOptions are what the admin API checks every request with: Validate resolves a session's bearer token to its account.
type AdminOptions struct {
	Validate func(ctx context.Context, token string) (kernel.AccountID, error)
	Log      *slog.Logger
	// Errors says what an error reads as: the reason of a rule the caller broke.
	Errors *transport.ErrorTable
}

// Admin is the private admin API (internal/handler/adminapi): its own Gin engine, every route behind a bearer token, each module's handler adding its own.
type Admin struct {
	engine *gin.Engine
	opts   AdminOptions
}

// AdminRoutes adds a module's admin routes to an Admin.
type AdminRoutes func(*Admin)

const adminAccountKey = "finga.admin_account"

// NewAdmin is the admin API over the routes the modules' handlers add; the wiring builds it only where the admin switch is on.
func NewAdmin(opts AdminOptions, routes ...AdminRoutes) *Admin {
	a := &Admin{engine: NewEngine(), opts: opts}
	// The bearer check is a global middleware, so it runs before routing: without a valid token every path, known or not, answers 401.
	a.engine.Use(a.bearer)
	a.engine.NoRoute(func(c *gin.Context) { http.NotFound(c.Writer, c.Request) })
	a.engine.NoMethod(func(c *gin.Context) {
		allowed := strings.Split(c.Writer.Header().Get("Allow"), ", ")
		slices.Sort(allowed)
		c.Header("Allow", strings.Join(allowed, ", "))
		http.Error(c.Writer, http.StatusText(http.StatusMethodNotAllowed), http.StatusMethodNotAllowed)
	})
	for _, add := range routes {
		add(a)
	}
	return a
}

// ServeHTTP serves the admin API.
func (a *Admin) ServeHTTP(w http.ResponseWriter, r *http.Request) { a.engine.ServeHTTP(w, r) }

// Handle adds a route, an adminapi path with its method, behind the bearer check: a request without a valid token never reaches h, and the account its token names is AdminAccount's. A GET route answers HEAD too.
func (a *Admin) Handle(method, path string, h gin.HandlerFunc) {
	path = strings.ReplaceAll(path, "{id}", ":id") // adminapi names the id as Go's patterns do; Gin as a parameter
	a.engine.Handle(method, path, h)
	if method == http.MethodGet {
		a.engine.Handle(http.MethodHead, path, h)
	}
}

func (a *Admin) bearer(c *gin.Context) {
	token, ok := strings.CutPrefix(c.GetHeader("Authorization"), "Bearer ")
	if !ok {
		a.Fail(c, kernel.ErrUnauthenticated)
		return
	}
	account, err := a.opts.Validate(c.Request.Context(), token)
	if err != nil {
		a.Fail(c, err)
		return
	}
	c.Set(adminAccountKey, account)
}

// AdminAccount is the account the request's bearer token named; it is set on every route Handle adds.
func AdminAccount(c *gin.Context) kernel.AccountID {
	id, _ := c.Get(adminAccountKey)
	account, _ := id.(kernel.AccountID)
	return account
}

// AdminOwned is the character the path names as its account's, the bearer token's, loaded by load; any other is not found.
func AdminOwned[L any](
	c *gin.Context,
	load func(ctx context.Context, id kernel.CharacterID, account kernel.AccountID) (L, error),
) (kernel.CharacterID, kernel.AccountID, L, error) {
	var (
		none      L
		noAccount kernel.AccountID
	)
	id, err := parseCharacterParam(c)
	if err != nil {
		return id, noAccount, none, err
	}
	account := AdminAccount(c)
	loaded, err := load(c.Request.Context(), id, account)
	return id, account, loaded, err
}

// Fail answers err with its status and reason: a rule the caller broke, or internal, logged. It ends the request.
func (a *Admin) Fail(c *gin.Context, err error) {
	defer c.Abort()
	status, reason, detail := adminStatus(a.opts.Errors, err)
	if status == http.StatusInternalServerError {
		a.opts.Log.ErrorContext(
			c.Request.Context(),
			"admin call failed",
			"method",
			c.Request.Method,
			"path",
			c.Request.URL.Path,
			"err",
			err,
		)
	}
	WriteJSON(c, status, adminapi.Error{Reason: reason, Detail: detail})
}

// adminStatus is the status, reason and detail an admin failure answers: the first adminFailures row err matches, then a rule the caller broke, a module down, and anything else is internal.
func adminStatus(errs *transport.ErrorTable, err error) (status int, reason, detail string) {
	kernelReason, ok := errs.ReasonOf(err)
	for _, f := range adminFailures {
		if errors.Is(err, f.err) {
			reason = kernelReason
			if f.own {
				reason = f.err.Error()
			}
			if f.detail {
				detail = err.Error()
			}
			return f.status, reason, detail
		}
	}
	switch {
	case kernel.IsRule(err):
		return http.StatusUnprocessableEntity, kernelReason, ""
	case errors.Is(err, transient.ErrUnavailable),
		errors.Is(err, context.Canceled),
		errors.Is(err, context.DeadlineExceeded):
		if !ok {
			kernelReason = "unavailable"
		}
		return http.StatusServiceUnavailable, kernelReason, ""
	}
	return http.StatusInternalServerError, "internal", ""
}

// AdminDecode reads one JSON document into v, refusing a field the path doesn't take and anything after the document.
func AdminDecode(c *gin.Context, v any) error {
	if err := decodeJSON(c, v, adminMaxBody); err != nil {
		return fmt.Errorf("%w: %w", ErrAdminBadBody, err)
	}
	return nil
}
