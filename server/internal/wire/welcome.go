package wire

import (
	"fmt"
	"reflect"

	clientv1 "finga/api/gen/client/v1"
	model "finga/internal/model/players"
)

// Welcomes are the modules' parts of the Welcome a join answers with: each module registers the section that fills the fields it owns, and the wiring builds the Welcome from them all before the server starts.
type Welcomes struct {
	fill []func(model.Welcome, *clientv1.Welcome) error
}

// NewWelcomes is an empty set of sections.
func NewWelcomes() *Welcomes { return &Welcomes{} }

// Fields registers the part of the Welcome that is the account's own, which needs no module's part.
func (ws *Welcomes) Fields(fill func(w model.Welcome, out *clientv1.Welcome)) {
	ws.fill = append(ws.fill, func(w model.Welcome, out *clientv1.Welcome) error {
		fill(w, out)
		return nil
	})
}

// Section registers a module's part of the Welcome: fill sets the fields of out that the module owns, from its part, the T the connection flows put in the Welcome. A Welcome without one is an error, and is not sent. The sections run in the order they were registered.
func (ws *Welcomes) Section[T any](fill func(w model.Welcome, part T, out *clientv1.Welcome)) {
	ws.fill = append(ws.fill, func(w model.Welcome, out *clientv1.Welcome) error {
		part, ok := w.Parts.Of[T]()
		if !ok {
			return fmt.Errorf("wire: the Welcome has no %s part", reflect.TypeFor[T]())
		}
		fill(w, part, out)
		return nil
	})
}

// OptionalSection is a Section for a part the Welcome may lack, which leaves its fields empty.
func (ws *Welcomes) OptionalSection[T any](fill func(w model.Welcome, part T, out *clientv1.Welcome)) {
	ws.fill = append(ws.fill, func(w model.Welcome, out *clientv1.Welcome) error {
		if part, ok := w.Parts.Of[T](); ok {
			fill(w, part, out)
		}
		return nil
	})
}

// Of is the Welcome message each module's section filled.
func (ws *Welcomes) Of(w model.Welcome) (*clientv1.Welcome, error) {
	out := &clientv1.Welcome{}
	for _, fill := range ws.fill {
		if err := fill(w, out); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// Complete reports an error if no module registered a section of the Welcome: a server whose Hello could not be answered must not start.
func (ws *Welcomes) Complete() error {
	if len(ws.fill) == 0 {
		return fmt.Errorf("wire: no section of the Welcome")
	}
	return nil
}
