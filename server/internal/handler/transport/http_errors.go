package transport

import (
	"encoding/json"

	"github.com/gin-gonic/gin"
)

const (
	refusalKey = "finga.refusal"
	causeKey   = "finga.internal_cause"
)

// errorsKey and statusesKey are where the REST middleware keeps the tables WriteError reads.
const (
	errorsKey   = "finga.errors"
	statusesKey = "finga.statuses"
)

// withErrors gives the request's handlers the tables that say what an error reads as, and its status.
func withErrors(t *ErrorTable, s *StatusTable) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Set(errorsKey, t)
		c.Set(statusesKey, s)
		c.Next()
	}
}

// WriteError answers err as the error table maps it; the error's text never reaches the body, only the request log.
func WriteError(c *gin.Context, err error) {
	t, _ := c.MustGet(errorsKey).(*ErrorTable)
	p := t.PublicOf(err)
	if IsInternal(p) || p == Unavailable {
		c.Set(causeKey, err)
	}
	WritePublic(c, p)
}

// okCode is the code of a request or command that ended well.
const okCode = "OK"

// codeOf is the name of what err reads as to a client, or okCode for none.
func codeOf(errs *ErrorTable, err error) string {
	if err == nil {
		return okCode
	}
	return errs.PublicOf(err).Name
}

// WritePublic sends p and notes it for the request log.
func WritePublic(c *gin.Context, p Public) {
	c.Set(refusalKey, p)
	statuses, _ := c.Get(statusesKey)
	table, _ := statuses.(*StatusTable) // the edge's own refusals have no table: they are all generic
	WriteJSON(c, table.Of(p), ErrorResponse{Code: p.Code, Message: p.Message})
}

// WriteJSON sends body as exactly application/json; Gin's renderer would add a charset.
func WriteJSON(c *gin.Context, status int, body any) {
	c.Header("Content-Type", "application/json")
	c.Status(status)
	_ = json.NewEncoder(c.Writer).Encode(body)
}

// ErrorResponse is every error body: a stable six-digit code, which the client words itself, and a message for developers.
type ErrorResponse struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}
