package transport

import (
	"log/slog"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"finga/internal/application/account"
	"finga/internal/model/kernel"

	"finga/pkg/observability/metrics"
	"finga/pkg/panics"
	"finga/pkg/ratelimit"

	"github.com/gin-gonic/gin"
	"go.opentelemetry.io/contrib/instrumentation/github.com/gin-gonic/gin/otelgin"
	"go.opentelemetry.io/otel/metric/noop"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"
)

const principalKey = "finga.principal"

// serverName is the server its spans name.
const serverName = "server"

const (
	bearerScheme   = "bearer"
	corsMaxAge     = 600 // seconds a preflight answer may be cached
	corsMethods    = "GET, POST, PUT, DELETE, OPTIONS"
	corsHeaders    = "Authorization, Content-Type"
	headerOrigin   = "Origin"
	headerVary     = "Vary"
	headerAllowOrg = "Access-Control-Allow-Origin"
	headerReqID    = "X-Request-ID"
)

// PrincipalOf is the account and login session the request's bearer token resolved to.
func PrincipalOf(c *gin.Context) account.Principal {
	v, _ := c.Get(principalKey)
	p, _ := v.(account.Principal)
	return p
}

// traced starts each request's trace as a root, since a caller's trace context is not to be trusted.
func traced(tp trace.TracerProvider) gin.HandlerFunc {
	return otelgin.Middleware(serverName,
		otelgin.WithTracerProvider(tp),
		otelgin.WithPropagators(propagation.NewCompositeTextMapPropagator()),
		otelgin.WithMeterProvider(noop.NewMeterProvider()), // the metrics are Prometheus's
	)
}

// RequestObserver hears each REST request's route, the code it ended with and its time.
type RequestObserver interface {
	Request(route, code string, took time.Duration)
}

// measured names the route on the context the handlers run under, and counts and times each request by the code it was answered with.
func measured(obs RequestObserver) gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		route := "unmatched"
		if path := c.FullPath(); path != "" {
			route = c.Request.Method + " " + path
		}
		c.Request = c.Request.WithContext(metrics.WithOperation(c.Request.Context(), route))
		defer func() { obs.Request(route, requestCode(c), time.Since(start)) }()
		c.Next()
	}
}

// requestCode is the refusal a request was answered with, or okCode.
func requestCode(c *gin.Context) string {
	if v, ok := c.Get(refusalKey); ok {
		if p, ok := v.(Public); ok {
			return p.Name
		}
	}
	return okCode
}

// HTTPEntryPoint reports whether a root span of this name starts a trace that is kept: any /api route's.
func HTTPEntryPoint(span string) bool {
	_, path, ok := strings.Cut(span, " ")
	return ok && strings.HasPrefix(path, "/api/")
}

// requireAuth resolves the bearer token; any bad token is 401 unauthenticated.
func requireAuth(sessions Sessions, errs *ErrorTable) gin.HandlerFunc {
	return func(c *gin.Context) {
		scheme, token, ok := strings.Cut(c.GetHeader("Authorization"), " ")
		token = strings.TrimSpace(token)
		if !ok || !strings.EqualFold(scheme, bearerScheme) || token == "" {
			c.Header("WWW-Authenticate", "Bearer")
			WritePublic(c, errs.PublicOf(kernel.ErrUnauthenticated))
			c.Abort()
			return
		}
		p, err := sessions.Validate(c.Request.Context(), token)
		if err != nil {
			if errs.PublicOf(err) == errs.PublicOf(kernel.ErrUnauthenticated) {
				c.Header("WWW-Authenticate", "Bearer")
			}
			WriteError(c, err)
			c.Abort()
			return
		}
		c.Set(principalKey, p)
		c.Next()
	}
}

// limitAccount answers 429 rate_limited to an account past its REST bucket, keyed by the principal requireAuth set.
func limitAccount(limit ratelimit.Limiter) gin.HandlerFunc {
	return func(c *gin.Context) {
		if !limit.Allow(PrincipalOf(c).AccountID.String()) {
			WritePublic(c, RateLimited)
			c.Abort()
			return
		}
		c.Next()
	}
}

// cors answers allowed origins and refuses other preflights; with none allowed, same-origin only.
func cors(origins []string) gin.HandlerFunc {
	return func(c *gin.Context) {
		origin := c.GetHeader(headerOrigin)
		allowed := origin != "" && slices.Contains(origins, origin)
		if allowed {
			c.Header(headerAllowOrg, origin)
			c.Header("Access-Control-Expose-Headers", headerReqID)
			c.Writer.Header().Add(headerVary, headerOrigin)
		}
		if c.Request.Method == http.MethodOptions && c.GetHeader("Access-Control-Request-Method") != "" {
			if !allowed {
				c.AbortWithStatus(http.StatusForbidden)
				return
			}
			c.Header("Access-Control-Allow-Methods", corsMethods)
			c.Header("Access-Control-Allow-Headers", corsHeaders)
			c.Header("Access-Control-Max-Age", strconv.Itoa(corsMaxAge))
			c.AbortWithStatus(http.StatusNoContent)
			return
		}
		c.Next()
	}
}

// requestLog logs each request without headers or bodies (no tokens or passwords) and recovers its panics as 500.
func requestLog(log *slog.Logger, rec *panics.Recorder) gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		c.Header(headerReqID, trace.SpanContextFromContext(c.Request.Context()).TraceID().String())
		defer func() {
			r := c.Request
			p := recover()
			aborted := p == http.ErrAbortHandler //nolint:errorlint // net/http compares the sentinel itself
			if p != nil && !aborted {
				if !c.Writer.Written() {
					WritePublic(c, Internal)
				}
				c.Abort()
				rec.Record(r.Context(), panics.FlowHTTP, panics.Of(p), "method", r.Method, "path", r.URL.Path)
			}
			args := []any{
				"method",
				r.Method,
				"path",
				r.URL.Path,
				"status",
				c.Writer.Status(),
				"duration_ms",
				float64(time.Since(start).Microseconds()) / 1000,
			}
			level := slog.LevelInfo
			if v, ok := c.Get(refusalKey); ok {
				if p, ok := v.(Public); ok {
					args = append(args, "code", p.Code, "refusal", p.Name)
				}
			}
			if v, ok := c.Get(causeKey); ok {
				if err, ok := v.(error); ok {
					args = append(args, "err", err.Error())
					level = slog.LevelError
					if c.Writer.Status() == http.StatusServiceUnavailable {
						level = slog.LevelWarn // a module down or busy, not a bug
					}
				}
			}
			if aborted {
				args = append(args, "aborted", true)
			}
			log.Log(r.Context(), level, "request", args...)
			if aborted {
				panic(p)
			}
		}()
		c.Next()
	}
}
