package kernel

// The social module's rules.
var (
	ErrNotPartyLeader = Declare(440001, "NOT_PARTY_LEADER", StatusConflict, "only the party leader can do that")
	ErrPartyFull      = Declare(440002, "PARTY_FULL", StatusConflict, "the party is full")
	ErrAlreadyInParty = Declare(
		440003,
		"ALREADY_IN_PARTY",
		StatusConflict,
		"the player accepting an invite is in a party already",
	)
	ErrTargetInParty = Declare(
		440004,
		"TARGET_IN_PARTY",
		StatusConflict,
		"the character invited is in a party already",
	)
	ErrNoParty         = Declare(440005, "NO_PARTY", StatusNotFound, "not in a party")
	ErrNotPartyMember  = Declare(440006, "NOT_PARTY_MEMBER", StatusNotFound, "not a member of your party")
	ErrTargetNotOnMap  = Declare(440007, "TARGET_NOT_ON_MAP", StatusNotFound, "that character is not on your map")
	ErrAlreadyInvited  = Declare(440008, "ALREADY_INVITED", StatusConflict, "already invited")
	ErrInviteExpired   = Declare(440009, "INVITE_EXPIRED", StatusNotFound, "the invite has expired")
	ErrInviteSelf      = Declare(440010, "INVITE_SELF", StatusBadRequest, "you cannot invite yourself")
	ErrChatEmpty       = Declare(440011, "CHAT_EMPTY", StatusBadRequest, "nothing to say")
	ErrChatTooLong     = Declare(440012, "CHAT_TOO_LONG", StatusBadRequest, "that chat line is too long")
	ErrBadChatChannel  = Declare(440013, "BAD_CHAT_CHANNEL", StatusBadRequest, "unknown chat channel")
	ErrChatNoParty     = Declare(440014, "CHAT_NO_PARTY", StatusNotFound, "you have no party")
	ErrChatRateLimited = Declare(440015, "CHAT_RATE_LIMITED", StatusTooManyRequests, "too many chat lines; slow down")
)
