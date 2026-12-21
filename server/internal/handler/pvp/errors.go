package pvp

import (
	"finga/internal/handler/transport"
	"finga/internal/model/kernel"
)

// ErrorRows are the pvp module's failures as a client reads them: the code, name and message each sentinel answers.
var ErrorRows = []transport.ErrorRow{
	transport.Declare(
		kernel.ErrPvpNotPromoted,
		550001,
		"PVP_NOT_PROMOTED",
		"only a promoted character can fight in PvP",
	),
	transport.Declare(kernel.ErrPvpAlreadyQueued, 550002, "PVP_ALREADY_QUEUED", "already in a PvP queue"),
	transport.Declare(kernel.ErrPvpNotQueued, 550003, "PVP_NOT_QUEUED", "not in a PvP queue"),
	transport.Declare(kernel.ErrPvpInMatch, 550006, "PVP_IN_MATCH", "not while in a match"),
	transport.Declare(kernel.ErrPvpOfferGone, 550007, "PVP_OFFER_GONE", "that offer lapsed or was declined"),
	transport.Declare(kernel.ErrPvpNotInMatch, 550008, "PVP_NOT_IN_MATCH", "not in a match"),
	transport.Declare(kernel.ErrMatchNotStarted, 550009, "MATCH_NOT_STARTED", "the round hasn't started"),
	transport.Declare(kernel.ErrPvpUnknownMode, 550011, "PVP_UNKNOWN_MODE", "unknown PvP mode"),
	transport.Declare(
		kernel.ErrPvpPartyTooBig,
		550004,
		"PVP_PARTY_TOO_BIG",
		"the party is larger than the mode allows",
	),
	transport.Declare(
		kernel.ErrPvpPartyNotReady,
		550005,
		"PVP_PARTY_NOT_READY",
		"a party member is offline, not promoted, in a match or queued",
	),
	transport.Declare(kernel.ErrPvpPartyChanged, 550012, "PVP_PARTY_CHANGED", "the party changed while it queued"),
	transport.Declare(
		kernel.ErrBadPvpBuild,
		550010,
		"BAD_PVP_BUILD",
		"an arena build has eight keys, each empty or one of the class's active skills, with each trait one of its skill's",
	),
	transport.Declare(
		kernel.ErrNotOnArenaBar,
		550013,
		"NOT_ON_ARENA_BAR",
		"in a match, only the skills on the arena bar can be used",
	),
}
