// Package shop is a module whose methods start their calls or forget to.
package shop

import "finga/test/rules/testdata/facadecalls/calls"

// Module is the shop.
type Module struct{ calls *calls.Calls }

// Buy starts its call.
func (m *Module) Buy() { m.calls.Start("Buy") }

// Pay starts its call through a helper.
func (m *Module) Pay() { m.run("Pay") }

func (m *Module) run(name string) { m.calls.Start(name) }

// Forgot starts none.
func (m *Module) Forgot() {}

// ForgotThroughHelper calls a helper that starts none.
func (m *Module) ForgotThroughHelper() { m.quiet() }

func (m *Module) quiet() {}

// Subscribe is exempt.
func (m *Module) Subscribe() {}

func (m *Module) unexported() {}
