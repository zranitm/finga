// Package item is the item module's facade: inventories, and every change to them, each under an idempotency key; its types and kernel errors are the module's contract.
package item

import (
	"errors"
	"log/slog"
	"math/rand/v2"
	"sync"

	"finga/internal/model/gamedata"
)

// Module is the item module: the use cases over its store, its game data and the dice of the forge; every call to it goes through these methods.
type Module struct {
	store   Store
	content Content
	log     *slog.Logger
	dice    Dice
	push    Push
	browse  func() browsable // what a browse may name, from the game data
}

// Ports are what the module is given from outside.
type Ports struct {
	Dice Dice // the forge's random source, which the wiring chooses
	Push Push // how what a command changed reaches the character
}

// New builds the module.
func New(log *slog.Logger, data *gamedata.Data, store Store, ports Ports) (*Module, error) {
	if ports.Dice == nil {
		return nil, errors.New("item: the module needs a random source for the forge")
	}
	return newModule(store, data, log, ports.Dice, ports.Push), nil
}

// newModule is the module over its store and content.
func newModule(store Store, content Content, log *slog.Logger, dice Dice, push Push) *Module {
	m := &Module{store: store, content: content, log: log, dice: dice, push: push}
	m.browse = sync.OnceValue(m.browsable)
	return m
}

// Dice is the module's random source: a whole number from 0 up to n, not including it.
type Dice interface{ IntN(n int) int }

type systemDice struct{}

// IntN draws from the process's random source, which the runtime seeds from the system's.
func (systemDice) IntN(n int) int { return rand.IntN(n) }

// SystemDice is the production random source.
func SystemDice() Dice { return systemDice{} }
