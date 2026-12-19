package social

import (
	"net/http"

	"finga/internal/handler/transport"
	"finga/internal/model/kernel"
)

// ErrorRows are the social module's failures as a client reads them: the code, name, status and message each sentinel answers.
var ErrorRows = []transport.ErrorRow{
	transport.Declare(
		kernel.ErrNotPartyLeader,
		440001,
		"NOT_PARTY_LEADER",
		http.StatusConflict,
		"only the party leader can do that",
	),
	transport.Declare(kernel.ErrPartyFull, 440002, "PARTY_FULL", http.StatusConflict, "the party is full"),
	transport.Declare(
		kernel.ErrAlreadyInParty,
		440003,
		"ALREADY_IN_PARTY",
		http.StatusConflict,
		"the player accepting an invite is in a party already",
	),
	transport.Declare(
		kernel.ErrTargetInParty,
		440004,
		"TARGET_IN_PARTY",
		http.StatusConflict,
		"the character invited is in a party already",
	),
	transport.Declare(kernel.ErrNoParty, 440005, "NO_PARTY", http.StatusNotFound, "not in a party"),
	transport.Declare(
		kernel.ErrNotPartyMember,
		440006,
		"NOT_PARTY_MEMBER",
		http.StatusNotFound,
		"not a member of your party",
	),
	transport.Declare(
		kernel.ErrTargetNotOnMap,
		440007,
		"TARGET_NOT_ON_MAP",
		http.StatusNotFound,
		"that character is not on your map",
	),
	transport.Declare(kernel.ErrAlreadyInvited, 440008, "ALREADY_INVITED", http.StatusConflict, "already invited"),
	transport.Declare(
		kernel.ErrInviteExpired,
		440009,
		"INVITE_EXPIRED",
		http.StatusNotFound,
		"the invite has expired",
	),
	transport.Declare(
		kernel.ErrInviteSelf,
		440010,
		"INVITE_SELF",
		http.StatusBadRequest,
		"you cannot invite yourself",
	),
	transport.Declare(kernel.ErrChatEmpty, 440011, "CHAT_EMPTY", http.StatusBadRequest, "nothing to say"),
	transport.Declare(
		kernel.ErrChatTooLong,
		440012,
		"CHAT_TOO_LONG",
		http.StatusBadRequest,
		"that chat line is too long",
	),
	transport.Declare(
		kernel.ErrBadChatChannel,
		440013,
		"BAD_CHAT_CHANNEL",
		http.StatusBadRequest,
		"unknown chat channel",
	),
	transport.Declare(kernel.ErrChatNoParty, 440014, "CHAT_NO_PARTY", http.StatusNotFound, "you have no party"),
	transport.Declare(
		kernel.ErrChatRateLimited,
		440015,
		"CHAT_RATE_LIMITED",
		http.StatusTooManyRequests,
		"too many chat lines; slow down",
	),
}
