package kernel

// The character module's rules.
var (
	ErrCharacterNotFound  = NewRule("character not found")
	ErrNameTaken          = NewRule("that name is taken")
	ErrBadCharacterName   = NewRule("name must be 3 to 12 letters and digits, starting with a letter")
	ErrClassUnavailable   = NewRule("that class is not available")
	ErrCharacterSlotsFull = NewRule("this account already has the most characters allowed")
	ErrBadQuest           = NewRule("bad quest")
	ErrBadSkill           = NewRule("bad skill")
	ErrBadSkillTimer      = NewRule("bad skill timer")
	ErrBadWaypoint        = NewRule("bad waypoint")
	ErrBadExplored        = NewRule("bad explored")
	ErrBadSkillBar        = NewRule("a skill bar has eight keys, each empty or an active skill")
	ErrBadCheckpoint      = NewRule("bad checkpoint")
)
