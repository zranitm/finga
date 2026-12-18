package transport

import (
	"fmt"
	"reflect"

	clientv1 "finga/api/gen/client/v1"
	model "finga/internal/model/account"
	"finga/internal/wire"
)

// Encoders turn what the application pushes to a connection into the client protocol's messages. Each module's handler registers the encoders of the pushes it owns, and the account's registers the Welcome's; the wiring calls them all before the server starts.
type Encoders struct {
	byType   map[reflect.Type]func(any) any
	welcomes *wire.Welcomes // each module's sections of the Welcome
}

// NewEncoders is an empty set of encoders, over the Welcome's sections the modules register.
func NewEncoders(welcomes *wire.Welcomes) *Encoders {
	return &Encoders{byType: map[reflect.Type]func(any) any{}, welcomes: welcomes}
}

// Encode registers f as the encoder of every push of type T; a second encoder for T is an error, so no push is encoded by whichever handler registered last.
func (e *Encoders) Encode[T any](f func(T) any) error {
	t := reflect.TypeFor[T]()
	if _, dup := e.byType[t]; dup {
		return fmt.Errorf("transport: a second encoder for the push %s", t)
	}
	e.byType[t] = func(p any) any { return f(p.(T)) }
	return nil
}

// WelcomeFields registers the part of the Welcome that is the account's own.
func (e *Encoders) WelcomeFields(fill func(w model.Welcome, out *clientv1.Welcome)) {
	e.welcomes.Fields(fill)
}

// WelcomeSection registers a module's part of the Welcome, which a Welcome without is an error.
func (e *Encoders) WelcomeSection[T any](fill func(w model.Welcome, part T, out *clientv1.Welcome)) {
	e.welcomes.Section(fill)
}

// OptionalWelcomeSection is a WelcomeSection for a part the Welcome may lack.
func (e *Encoders) OptionalWelcomeSection[T any](fill func(w model.Welcome, part T, out *clientv1.Welcome)) {
	e.welcomes.OptionalSection(fill)
}

// body is p's message, and false when no handler registered an encoder for its type.
func (e *Encoders) body(p any) (any, bool) {
	f, ok := e.byType[reflect.TypeOf(p)]
	if !ok {
		return nil, false
	}
	return f(p), true
}

// Complete reports an error if no module registered a section of the Welcome: a server whose Hello could not be answered must not start.
func (e *Encoders) Complete() error { return e.welcomes.Complete() }
