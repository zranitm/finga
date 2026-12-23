package hub

// ErrClosed is errClosed, for the tests of what a break reports.
var ErrClosed = errClosed

// Len is how many subscriptions the hub holds.
func (h *Hub[T]) Len() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.subs)
}
