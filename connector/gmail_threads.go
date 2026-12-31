package connector

import (
	"context"

	"github.com/ProtonMail/gluon/imap"
)

// GmailThreadConnector is implemented by a Connector that knows the Gmail threads of its messages (X-GM-THRID of the
// X-GM-EXT-1 extension). It is optional and only used on a server built with WithGmailExtension. Without it, every
// message is a thread of its own: its X-GM-THRID is its X-GM-MSGID, imap.GmailMessageID of its ID.
type GmailThreadConnector interface {
	// GetGmailThreadIDs returns the thread ID of the messages. A message missing from the map is a thread of its own.
	// Gluon asks once per command for all the messages the command needs.
	// Note: this can get called from different go routines.
	GetGmailThreadIDs(ctx context.Context, messageIDs []imap.MessageID) (map[imap.MessageID]uint64, error)
}
