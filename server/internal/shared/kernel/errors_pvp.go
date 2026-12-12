package kernel

// The pvp module's rules, and the world's refusals in a match.
var (
	ErrPvpNotPromoted = Declare(
		550001,
		"PVP_NOT_PROMOTED",
		StatusConflict,
		"only a promoted character can fight in PvP",
	)
	ErrPvpAlreadyQueued = Declare(550002, "PVP_ALREADY_QUEUED", StatusConflict, "already in a PvP queue")
	ErrPvpNotQueued     = Declare(550003, "PVP_NOT_QUEUED", StatusConflict, "not in a PvP queue")
	ErrPvpInMatch       = Declare(550006, "PVP_IN_MATCH", StatusConflict, "not while in a match")
	ErrPvpOfferGone     = Declare(550007, "PVP_OFFER_GONE", StatusConflict, "that offer lapsed or was declined")
	ErrPvpNotInMatch    = Declare(550008, "PVP_NOT_IN_MATCH", StatusConflict, "not in a match")
	ErrMatchNotStarted  = Declare(550009, "MATCH_NOT_STARTED", StatusConflict, "the round hasn't started")
	ErrPvpUnknownMode   = Declare(550011, "PVP_UNKNOWN_MODE", StatusBadRequest, "unknown PvP mode")
	ErrPvpPartyTooBig   = Declare(
		550004,
		"PVP_PARTY_TOO_BIG",
		StatusConflict,
		"the party is larger than the mode allows",
	)
	ErrPvpPartyNotReady = Declare(
		550005,
		"PVP_PARTY_NOT_READY",
		StatusConflict,
		"a party member is offline, not promoted, in a match or queued",
	)
	ErrPvpPartyChanged = Declare(550012, "PVP_PARTY_CHANGED", StatusConflict, "the party changed while it queued")
	ErrBadPvpBuild     = Declare(
		550010,
		"BAD_PVP_BUILD",
		StatusBadRequest,
		"an arena build has eight keys, each empty or one of the class's active skills, with each trait one of its skill's",
	)
	ErrNotOnArenaBar = Declare(
		550013,
		"NOT_ON_ARENA_BAR",
		StatusConflict,
		"in a match, only the skills on the arena bar can be used",
	)
)
