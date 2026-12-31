package connector

import (
	"context"
	"errors"

	"github.com/ProtonMail/gluon/imap"
)

// ErrGmailLabelsNotSupported is returned for X-GM-LABELS commands when the server is built with WithGmailExtension but
// the connector does not implement GmailLabelConnector.
var ErrGmailLabelsNotSupported = errors.New("connector does not support the Gmail X-GM-EXT-1 extension")

// GmailLabelConnector is implemented by a Connector that supports Gmail labels (X-GM-LABELS of the X-GM-EXT-1
// extension). It is only used on a server built with WithGmailExtension. Labels are names the connector defines; Gluon
// gives them to the connector decoded from modified UTF-7 and gives no meaning to any of them.
type GmailLabelConnector interface {
	// MarkMessagesWithGmailLabels adds the labels to the messages, or removes them when add is false. Removing a label
	// a message does not have is not an error. It must not move the messages out of the mailboxes they are in.
	MarkMessagesWithGmailLabels(ctx context.Context, cache IMAPStateWrite, messageIDs []imap.MessageID, labels []string, add bool) error

	// GetGmailLabels returns the labels of the message.
	// Note: this can get called from different go routines.
	GetGmailLabels(ctx context.Context, messageID imap.MessageID) ([]string, error)

	// GetGmailLabelMailboxID returns the mailbox that holds the messages with the label, or false if there is no such
	// label. SEARCH X-GM-LABELS is answered from the messages Gluon has in that mailbox.
	GetGmailLabelMailboxID(ctx context.Context, label string) (imap.MailboxID, bool)
}
