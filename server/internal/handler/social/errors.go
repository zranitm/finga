package social

import (
	"finga/internal/handler/transport"
	"finga/internal/model/kernel"
)

// ErrorRows are the social module's failures as a client reads them: the code, name, status and message each sentinel answers.
var ErrorRows = []transport.ErrorRow{
	transport.Declare(
		kernel.ErrNotPartyLeader,
		440001,
		"NOT_PARTY_LEADER",
		transport.StatusConflict,
		"only the party leader can do that",
	),
	transport.Declare(kernel.ErrPartyFull, 440002, "PARTY_FULL", transport.StatusConflict, "the party is full"),
	transport.Declare(
		kernel.ErrAlreadyInParty,
		440003,
		"ALREADY_IN_PARTY",
		transport.StatusConflict,
		"the player accepting an invite is in a party already",
	),
	transport.Declare(
		kernel.ErrTargetInParty,
		440004,
		"TARGET_IN_PARTY",
		transport.StatusConflict,
		"the character invited is in a party already",
	),
	transport.Declare(kernel.ErrNoParty, 440005, "NO_PARTY", transport.StatusNotFound, "not in a party"),
	transport.Declare(
		kernel.ErrNotPartyMember,
		440006,
		"NOT_PARTY_MEMBER",
		transport.StatusNotFound,
		"not a member of your party",
	),
	transport.Declare(
		kernel.ErrTargetNotOnMap,
		440007,
		"TARGET_NOT_ON_MAP",
		transport.StatusNotFound,
		"that character is not on your map",
	),
	transport.Declare(kernel.ErrAlreadyInvited, 440008, "ALREADY_INVITED", transport.StatusConflict, "already invited"),
	transport.Declare(
		kernel.ErrInviteExpired,
		440009,
		"INVITE_EXPIRED",
		transport.StatusNotFound,
		"the invite has expired",
	),
	transport.Declare(
		kernel.ErrInviteSelf,
		440010,
		"INVITE_SELF",
		transport.StatusBadRequest,
		"you cannot invite yourself",
	),
	transport.Declare(kernel.ErrChatEmpty, 440011, "CHAT_EMPTY", transport.StatusBadRequest, "nothing to say"),
	transport.Declare(
		kernel.ErrChatTooLong,
		440012,
		"CHAT_TOO_LONG",
		transport.StatusBadRequest,
		"that chat line is too long",
	),
	transport.Declare(
		kernel.ErrBadChatChannel,
		440013,
		"BAD_CHAT_CHANNEL",
		transport.StatusBadRequest,
		"unknown chat channel",
	),
	transport.Declare(kernel.ErrChatNoParty, 440014, "CHAT_NO_PARTY", transport.StatusNotFound, "you have no party"),
	transport.Declare(
		kernel.ErrChatRateLimited,
		440015,
		"CHAT_RATE_LIMITED",
		transport.StatusTooManyRequests,
		"too many chat lines; slow down",
	),
}
