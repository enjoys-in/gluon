package state

// EnableIMAP4rev2 enables IMAP4rev2 (RFC 9051) for this state. It returns true if it was not enabled before.
func (state *State) EnableIMAP4rev2() bool {
	return state.imap4rev2.CompareAndSwap(false, true)
}

// IMAP4rev2Enabled reports whether IMAP4rev2 was enabled for this state.
func (state *State) IMAP4rev2Enabled() bool {
	return state.imap4rev2.Load()
}
