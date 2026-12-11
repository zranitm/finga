package kernel

// The character module's rules.
var (
	ErrCharacterNotFound  = Declare(120001, "CHARACTER_NOT_FOUND", StatusNotFound, "character not found")
	ErrNameTaken          = Declare(120002, "NAME_TAKEN", StatusConflict, "that name is taken")
	ErrBadCharacterName   = Declare(120003, "BAD_CHARACTER_NAME", StatusBadRequest, "name must be 3 to 12 letters and digits, starting with a letter")
	ErrClassUnavailable   = Declare(120004, "CLASS_UNAVAILABLE", StatusBadRequest, "that class is not available")
	ErrCharacterSlotsFull = Declare(120005, "CHARACTER_SLOTS_FULL", StatusConflict, "this account already has the most characters allowed")
	ErrBadQuest           = NewRule("bad_quest", Internal)
	ErrBadSkill           = NewRule("bad_skill", Internal)
	ErrBadSkillTimer      = NewRule("bad_skill_timer", Internal)
	ErrBadWaypoint        = NewRule("bad_waypoint", Internal)
	ErrBadExplored        = NewRule("bad_explored", Internal)
	ErrBadSkillBar        = Declare(120007, "BAD_SKILL_BAR", StatusBadRequest, "a skill bar has eight keys, each empty or an active skill")
	ErrBadCheckpoint      = NewRule("bad_checkpoint", Internal)
)
