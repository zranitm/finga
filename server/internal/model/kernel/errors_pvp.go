package kernel

// The pvp module's rules, and the world's refusals in a match.
var (
	ErrPvpNotPromoted   = NewRule("only a promoted character can fight in pvp")
	ErrPvpAlreadyQueued = NewRule("already in a pvp queue")
	ErrPvpNotQueued     = NewRule("not in a pvp queue")
	ErrPvpInMatch       = NewRule("not while in a match")
	ErrPvpOfferGone     = NewRule("that offer lapsed or was declined")
	ErrPvpNotInMatch    = NewRule("not in a match")
	ErrMatchNotStarted  = NewRule("the round hasn't started")
	ErrPvpUnknownMode   = NewRule("unknown pvp mode")
	ErrPvpPartyTooBig   = NewRule("the party is larger than the mode allows")
	ErrPvpPartyNotReady = NewRule("a party member is offline, not promoted, in a match or queued")
	ErrPvpPartyChanged  = NewRule("the party changed while it queued")
	ErrBadPvpBuild      = NewRule(
		"an arena build has eight keys, each empty or one of the class's active skills, with each trait one of its skill's",
	)
	ErrNotOnArenaBar = NewRule("in a match, only the skills on the arena bar can be used")
)
