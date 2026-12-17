package character

import (
	"finga/internal/handler/transport"
	"finga/internal/model/kernel"
)

// ErrorRows are the character module's failures as a client reads them: the code, name, status and message each sentinel answers.
var ErrorRows = []transport.ErrorRow{
	transport.Declare(kernel.ErrUnknownClass, 120006, "UNKNOWN_CLASS", transport.StatusBadRequest, "unknown class"),
	transport.Declare(
		kernel.ErrCharacterNotFound,
		120001,
		"CHARACTER_NOT_FOUND",
		transport.StatusNotFound,
		"character not found",
	),
	transport.Declare(kernel.ErrNameTaken, 120002, "NAME_TAKEN", transport.StatusConflict, "that name is taken"),
	transport.Declare(
		kernel.ErrBadCharacterName,
		120003,
		"BAD_CHARACTER_NAME",
		transport.StatusBadRequest,
		"name must be 3 to 12 letters and digits, starting with a letter",
	),
	transport.Declare(
		kernel.ErrClassUnavailable,
		120004,
		"CLASS_UNAVAILABLE",
		transport.StatusBadRequest,
		"that class is not available",
	),
	transport.Declare(
		kernel.ErrCharacterSlotsFull,
		120005,
		"CHARACTER_SLOTS_FULL",
		transport.StatusConflict,
		"this account already has the most characters allowed",
	),
	transport.Reuse(kernel.ErrBadQuest, "bad_quest", transport.Internal),
	transport.Reuse(kernel.ErrBadSkill, "bad_skill", transport.Internal),
	transport.Reuse(kernel.ErrBadSkillTimer, "bad_skill_timer", transport.Internal),
	transport.Reuse(kernel.ErrBadWaypoint, "bad_waypoint", transport.Internal),
	transport.Reuse(kernel.ErrBadExplored, "bad_explored", transport.Internal),
	transport.Declare(
		kernel.ErrBadSkillBar,
		120007,
		"BAD_SKILL_BAR",
		transport.StatusBadRequest,
		"a skill bar has eight keys, each empty or an active skill",
	),
	transport.Reuse(kernel.ErrBadCheckpoint, "bad_checkpoint", transport.Internal),
}
