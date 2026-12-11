package world

import "finga/internal/shared/kernel"

// Chat is a map-channel line, sent to everyone on the map.
type Chat struct {
	Sender     kernel.CharacterID
	SenderName string
	Text       string
}

func (Chat) event() {}
