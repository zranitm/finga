package kernel

// The social module's rules.
var (
	ErrNotPartyLeader  = NewRule("only the party leader can do that")
	ErrPartyFull       = NewRule("the party is full")
	ErrAlreadyInParty  = NewRule("the player accepting an invite is in a party already")
	ErrTargetInParty   = NewRule("the character invited is in a party already")
	ErrNoParty         = NewRule("not in a party")
	ErrNotPartyMember  = NewRule("not a member of your party")
	ErrTargetNotOnMap  = NewRule("that character is not on your map")
	ErrAlreadyInvited  = NewRule("already invited")
	ErrInviteExpired   = NewRule("the invite has expired")
	ErrInviteSelf      = NewRule("you cannot invite yourself")
	ErrChatEmpty       = NewRule("nothing to say")
	ErrChatTooLong     = NewRule("that chat line is too long")
	ErrBadChatChannel  = NewRule("unknown chat channel")
	ErrChatNoParty     = NewRule("you have no party")
	ErrChatRateLimited = NewRule("too many chat lines; slow down")
)
