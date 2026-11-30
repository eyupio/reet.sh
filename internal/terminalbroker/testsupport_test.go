package terminalbroker

// reattachJoined reports how many callers wait on a session's in-flight
// reattach with that trust besides the one running it.
func (b *Broker) reattachJoined(uid int64, session string, trust bool) int {
	b.mu.Lock()
	defer b.mu.Unlock()
	if c := b.reattaching[reattachKey{chatKey{uid, session}, trust}]; c != nil {
		return c.joined
	}
	return 0
}
