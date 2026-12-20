// Package wsconn is a WebSocket session layer with origin checks, pings and a bounded send queue.
package wsconn

import "errors"

// Message is one decoded frame.
type Message struct {
	Type    string
	Seq     uint32
	ReqID   string
	Tick    uint64
	Data    any    // the message itself, as the codec's types
	Written func() // run on the writer once the frame is written, never if it isn't: it must not block
}

// Deferred is a message made when the connection's writer reaches it, on the writer's goroutine, in the order of the messages around it: Resolve gives the message, a proto message or a Spliced one, or false to skip it, which it has logged.
type Deferred interface {
	Resolve() (data any, ok bool)
}

// Codec encodes and decodes frames.
type Codec interface {
	Encode(Message) ([]byte, error)
	Decode([]byte) (Message, error)
	// Binary reports whether frames are binary, else text.
	Binary() bool
}

// The codec's errors.
var (
	ErrUnknownType = errors.New("wsconn: unknown message type")
	ErrMalformed   = errors.New("wsconn: malformed message")
)
