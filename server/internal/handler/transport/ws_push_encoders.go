package transport

import (
	"fmt"
	"reflect"

	clientv1 "finga/api/gen/client/v1"
	model "finga/internal/model/account"
)

// Encoders turn what the application pushes to a connection into the client protocol's messages. Each module's handler registers the encoders of the pushes it owns, and the account's registers the Welcome's; the wiring calls them all before the server starts.
type Encoders struct {
	byType  map[reflect.Type]func(any) any
	welcome []func(model.Welcome, *clientv1.Welcome) error // each module's sections of the Welcome
}

// NewEncoders is an empty set of encoders.
func NewEncoders() *Encoders {
	return &Encoders{byType: map[reflect.Type]func(any) any{}}
}

// Encode registers f as the encoder of every push of type T; a second encoder for T is an error, so no push is encoded by whichever handler registered last.
func Encode[T any](e *Encoders, f func(T) any) error {
	t := reflect.TypeFor[T]()
	if _, dup := e.byType[t]; dup {
		return fmt.Errorf("transport: a second encoder for the push %s", t)
	}
	e.byType[t] = func(p any) any { return f(p.(T)) }
	return nil
}

// WelcomeFields registers the part of the Welcome that is the account's own, which needs no module's part.
func (e *Encoders) WelcomeFields(fill func(w model.Welcome, out *clientv1.Welcome)) {
	e.welcome = append(e.welcome, func(w model.Welcome, out *clientv1.Welcome) error {
		fill(w, out)
		return nil
	})
}

// WelcomeSection registers a module's part of the Welcome: fill sets the fields of out that the module owns, from its part, the T the connection flows put in the Welcome. A Welcome without one is an error, and is not sent. The sections run in the order they were registered.
func WelcomeSection[T any](e *Encoders, fill func(w model.Welcome, part T, out *clientv1.Welcome)) {
	e.welcome = append(e.welcome, func(w model.Welcome, out *clientv1.Welcome) error {
		part, ok := model.Part[T](w.Parts)
		if !ok {
			return fmt.Errorf("transport: the Welcome has no %s part", reflect.TypeFor[T]())
		}
		fill(w, part, out)
		return nil
	})
}

// OptionalWelcomeSection is a WelcomeSection for a part the Welcome may lack, which leaves its fields empty.
func OptionalWelcomeSection[T any](e *Encoders, fill func(w model.Welcome, part T, out *clientv1.Welcome)) {
	e.welcome = append(e.welcome, func(w model.Welcome, out *clientv1.Welcome) error {
		if part, ok := model.Part[T](w.Parts); ok {
			fill(w, part, out)
		}
		return nil
	})
}

// welcomeOf is the Welcome message each module's section filled.
func (e *Encoders) welcomeOf(w model.Welcome) (*clientv1.Welcome, error) {
	out := &clientv1.Welcome{}
	for _, fill := range e.welcome {
		if err := fill(w, out); err != nil {
			return nil, err
		}
	}
	return out, nil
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
func (e *Encoders) Complete() error {
	if len(e.welcome) == 0 {
		return fmt.Errorf("transport: no section of the Welcome")
	}
	return nil
}
