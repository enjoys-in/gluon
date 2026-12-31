package imap

import "hash/fnv"

// GmailMessageID is the X-GM-MSGID of the message (X-GM-EXT-1): the 64-bit FNV-1a hash of its remote ID. It is the
// same in every mailbox the message is in and does not change as long as the remote ID does not.
func GmailMessageID(id MessageID) uint64 {
	h := fnv.New64a()
	_, _ = h.Write([]byte(id))

	return h.Sum64()
}
