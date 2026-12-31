package connector

import (
	"context"

	"github.com/ProtonMail/gluon/imap"
)

// NamespaceConnector is implemented by a connector whose users see mailboxes of other users or shared mailboxes
// (RFC 2342). The connector creates those mailboxes itself, as any other mailbox, with names under the prefixes it
// returns. Gluon asks it for every NAMESPACE command; a nil list keeps the namespaces given by gluon.WithNamespaces.
type NamespaceConnector interface {
	GetNamespaces(ctx context.Context) (imap.Namespaces, error)
}
