package social

// echo is the Push of a test: each delivery goes out as itself, so a subscriber hears the module's own types.
type echo struct{}

func (echo) PartyState(p PartyState) any { return p }
func (echo) Invited(i Invited) any       { return i }
func (echo) ChatLine(c ChatLine) any     { return c }
