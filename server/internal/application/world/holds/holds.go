// Package holds keeps which items a character has offered in an open trade, which they may not use, move, equip, discard, sell or list until it ends.
package holds

import (
	"slices"
	"sync"

	"finga/internal/shared/kernel"
)

// Holds is every open trade's offered items by character; it is read from any goroutine, and written by the map a trade runs on.
type Holds struct {
	mu sync.RWMutex
	by map[kernel.CharacterID][]kernel.ItemID
}

// New is an empty set of holds.
func New() *Holds { return &Holds{by: map[kernel.CharacterID][]kernel.ItemID{}} }

// Set makes ids the items who holds, none clearing them.
func (h *Holds) Set(who kernel.CharacterID, ids []kernel.ItemID) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if len(ids) == 0 {
		delete(h.by, who)
		return
	}
	h.by[who] = slices.Clone(ids)
}

// Clear releases everything who holds.
func (h *Holds) Clear(who kernel.CharacterID) { h.Set(who, nil) }

// Holding reports whether who holds anything: an open trade of theirs, here or on another map, is offering items, as a swap still in the item module's hands is.
func (h *Holds) Holding(who kernel.CharacterID) bool {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return len(h.by[who]) > 0
}

// Any reports whether who holds any of ids.
func (h *Holds) Any(who kernel.CharacterID, ids ...kernel.ItemID) bool {
	h.mu.RLock()
	defer h.mu.RUnlock()
	held := h.by[who]
	return slices.ContainsFunc(ids, func(id kernel.ItemID) bool { return slices.Contains(held, id) })
}
