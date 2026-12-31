package session

// EnableCopyFromReadOnly lets COPY copy messages out of a mailbox selected read-only (RFC 3501 6.4.7).
func (s *Session) EnableCopyFromReadOnly() {
	s.copyFromReadOnly = true
}
