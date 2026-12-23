package connector

import (
	"context"
	"slices"

	"github.com/ProtonMail/gluon/imap"
)

// ReAddedMessages returns the messages gluon is only re-adding to a mailbox in the operation ctx belongs to, if any.
//
// Gluon removes a message from a mailbox and adds it back when it is added to a mailbox that already holds it: an
// APPEND for which the connector returned the ID of a message gluon already knows (a deduped message), or a COPY or
// MOVE into a mailbox that has the message. It also adds a deduped message to the APPEND's mailbox without removing
// it first when that mailbox does not hold it. RemoveMessagesFromMailbox and AddMessagesToMailbox get these messages
// in their context: the messages end up in the mailbox, so a connector must not treat the remove as an EXPUNGE or the
// add as a new copy.
func ReAddedMessages(ctx context.Context) []imap.MessageID {
	ids, _ := ctx.Value(reAddedMessagesContextKey).([]imap.MessageID)

	return ids
}

// IsReAddedMessage reports whether ReAddedMessages(ctx) contains id.
func IsReAddedMessage(ctx context.Context, id imap.MessageID) bool {
	return slices.Contains(ReAddedMessages(ctx), id)
}

// NewContextWithReAddedMessages returns a context whose ReAddedMessages are those of ctx and ids, each once.
func NewContextWithReAddedMessages(ctx context.Context, ids ...imap.MessageID) context.Context {
	reAdded := ReAddedMessages(ctx)
	merged := slices.Clone(reAdded)

	for _, id := range ids {
		if !slices.Contains(merged, id) {
			merged = append(merged, id)
		}
	}

	if len(merged) == len(reAdded) {
		return ctx
	}

	return context.WithValue(ctx, reAddedMessagesContextKey, merged)
}

type reAddedMessagesContextType struct{}

var reAddedMessagesContextKey reAddedMessagesContextType
