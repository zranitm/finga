package pvp

import (
	"net/http"

	"finga/internal/handler/transport"
	"finga/internal/model/kernel"
)

// ErrorRows are the pvp module's failures as a client reads them: the code, name, status and message each sentinel answers.
var ErrorRows = []transport.ErrorRow{
	transport.Declare(
		kernel.ErrPvpNotPromoted,
		550001,
		"PVP_NOT_PROMOTED",
		http.StatusConflict,
		"only a promoted character can fight in PvP",
	),
	transport.Declare(
		kernel.ErrPvpAlreadyQueued,
		550002,
		"PVP_ALREADY_QUEUED",
		http.StatusConflict,
		"already in a PvP queue",
	),
	transport.Declare(kernel.ErrPvpNotQueued, 550003, "PVP_NOT_QUEUED", http.StatusConflict, "not in a PvP queue"),
	transport.Declare(kernel.ErrPvpInMatch, 550006, "PVP_IN_MATCH", http.StatusConflict, "not while in a match"),
	transport.Declare(
		kernel.ErrPvpOfferGone,
		550007,
		"PVP_OFFER_GONE",
		http.StatusConflict,
		"that offer lapsed or was declined",
	),
	transport.Declare(kernel.ErrPvpNotInMatch, 550008, "PVP_NOT_IN_MATCH", http.StatusConflict, "not in a match"),
	transport.Declare(
		kernel.ErrMatchNotStarted,
		550009,
		"MATCH_NOT_STARTED",
		http.StatusConflict,
		"the round hasn't started",
	),
	transport.Declare(
		kernel.ErrPvpUnknownMode,
		550011,
		"PVP_UNKNOWN_MODE",
		http.StatusBadRequest,
		"unknown PvP mode",
	),
	transport.Declare(
		kernel.ErrPvpPartyTooBig,
		550004,
		"PVP_PARTY_TOO_BIG",
		http.StatusConflict,
		"the party is larger than the mode allows",
	),
	transport.Declare(
		kernel.ErrPvpPartyNotReady,
		550005,
		"PVP_PARTY_NOT_READY",
		http.StatusConflict,
		"a party member is offline, not promoted, in a match or queued",
	),
	transport.Declare(
		kernel.ErrPvpPartyChanged,
		550012,
		"PVP_PARTY_CHANGED",
		http.StatusConflict,
		"the party changed while it queued",
	),
	transport.Declare(
		kernel.ErrBadPvpBuild,
		550010,
		"BAD_PVP_BUILD",
		http.StatusBadRequest,
		"an arena build has eight keys, each empty or one of the class's active skills, with each trait one of its skill's",
	),
	transport.Declare(
		kernel.ErrNotOnArenaBar,
		550013,
		"NOT_ON_ARENA_BAR",
		http.StatusConflict,
		"in a match, only the skills on the arena bar can be used",
	),
}
