package kernel

import "finga/internal/shared/facade"

// CallRules are what a module's calls need of the game to count and trace them: the reason of the rule an error breaks, and the error a panic becomes. The wiring gives them to facade.New.
var CallRules = facade.Rules{ReasonOf: ReasonOf, Internal: ErrInternal}
