// Package transport: the REST surface the module handlers add their routes to.
package transport

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"os"
	"slices"
	"time"

	"finga/internal/application/account"
	"finga/internal/model/kernel"

	"finga/pkg/panics"
	"finga/pkg/ratelimit"

	"github.com/gin-gonic/gin"
	"github.com/gin-gonic/gin/binding"
	"github.com/go-playground/validator/v10"
	"go.opentelemetry.io/otel/trace"
)

const (
	maxBodyBytes    = 64 << 10         // the largest legitimate body holds a 128-character password
	bodyReadTimeout = 10 * time.Second // from the end of the headers, which the server's own timeout covers
)

// Sessions resolves a bearer token to its login session; unknown, expired and revoked tokens fail alike.
type Sessions interface {
	Validate(ctx context.Context, token string) (account.Principal, error)
}

// RESTOptions are the use cases and settings the REST surface is built from.
type RESTOptions struct {
	// Origins are browser origins allowed besides the page's own.
	Origins []string
	Logger  *slog.Logger
	// Panics records a panic in a request.
	Panics *panics.Recorder
	// Traces starts each request's trace.
	Traces trace.TracerProvider
	// Errors says what an error reads as to a client.
	Errors *ErrorTable
	// Observer hears each request's code and time.
	Observer RESTObserver
	Sessions Sessions
	// Limit holds each account's REST calls to its bucket, keyed by account ID.
	Limit ratelimit.Limiter
}

// REST is the /api route groups a module handler adds its routes to: Public needs no login, Authed needs a session and counts against the account's bucket.
type REST struct {
	Public *gin.RouterGroup
	Authed *gin.RouterGroup
}

// RESTRoutes adds a module's routes to the REST groups.
type RESTRoutes func(REST)

// Mount serves what players reach on e: the REST API under /api, each module's routes added, and the WebSocket ws at GET /ws. Unrouted paths also pass the log and CORS, so any preflight is answered. The probes and /metrics are on the ops listener.
func Mount(e *gin.Engine, d RESTOptions, ws http.Handler, modules ...RESTRoutes) {
	trace, measure := traced(d.Traces), measured(d.Observer)
	edge := func(last gin.HandlerFunc) []gin.HandlerFunc {
		return []gin.HandlerFunc{trace, measure, requestLog(d.Logger, d.Panics), cors(d.Origins), last}
	}

	rest := e.Group(
		"/api",
		trace,
		measure,
		withErrors(d.Errors),
		requestLog(d.Logger, d.Panics),
		cors(d.Origins),
	)
	authed := rest.Group("", requireAuth(d.Sessions, d.Errors), limitAccount(d.Limit))
	for _, add := range modules {
		add(REST{Public: rest, Authed: authed})
	}
	e.GET("/ws", gin.WrapH(ws))

	e.NoRoute(edge(func(c *gin.Context) { WritePublic(c, NoSuchEndpoint) })...)
	e.NoMethod(edge(func(c *gin.Context) { WritePublic(c, MethodNotAllowed) })...)
}

var errMalformed = errors.New("api: malformed request body")

// Decode reads one JSON document into v within bodyReadTimeout, refusing trailing data and unknown fields.
func Decode(c *gin.Context, v any) error {
	// net/http lifts the deadline when the body ends; a recorder in tests has no connection to set it on.
	_ = http.NewResponseController(c.Writer).SetReadDeadline(time.Now().Add(bodyReadTimeout))
	err := decodeJSON(c, v, maxBodyBytes)
	if err == nil {
		return nil
	}
	writeBindError(c, err)
	return err
}

// CharacterParam is the character the path's :id names. Whose it is the module decides with the caller's account,
// answering another's CHARACTER_NOT_FOUND as it answers none. A malformed id is answered here and ok is false.
func CharacterParam(c *gin.Context) (id kernel.CharacterID, ok bool) {
	id, err := parseCharacterParam(c)
	if err != nil {
		WriteError(c, err)
		return id, false
	}
	return id, true
}

func parseCharacterParam(c *gin.Context) (kernel.CharacterID, error) {
	return kernel.ParseCharacterID(c.Param("id"))
}

// DecodeQuery reads the query string into v, which names what a request must carry with a `binding:"required"` tag; a field left out is MissingField.
func DecodeQuery(c *gin.Context, v any) error {
	err := c.ShouldBindQuery(v)
	if err != nil {
		writeBindError(c, err)
	}
	return err
}

// writeBindError answers a request that could not be read: too large, too slow, a required field left out, or malformed.
func writeBindError(c *gin.Context, err error) {
	_, tooLarge := errors.AsType[*http.MaxBytesError](err)
	switch {
	case tooLarge:
		WritePublic(c, BodyTooLarge)
	case errors.Is(err, os.ErrDeadlineExceeded):
		WritePublic(c, BodyTimeout)
	case onlyRequired(err):
		WritePublic(c, MissingField)
	default:
		WritePublic(c, MalformedBody)
	}
}

// onlyRequired reports whether err is the validator's, and every field it names is a required one left out.
func onlyRequired(err error) bool {
	invalid, ok := errors.AsType[validator.ValidationErrors](err)
	return ok && len(invalid) > 0 &&
		!slices.ContainsFunc(invalid, func(f validator.FieldError) bool { return f.Tag() != "required" })
}

// decodeJSON reads one JSON document of at most limit bytes into v, refusing trailing data and unknown fields, then checks v's `binding` tags as Gin's own binding does; it answers nothing.
func decodeJSON(c *gin.Context, v any, limit int64) error {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, limit)
	dec := json.NewDecoder(c.Request.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return err
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return errMalformed
	}
	return binding.Validator.ValidateStruct(v)
}
