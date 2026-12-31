package backend

import (
	"context"

	"github.com/ProtonMail/gluon/connector"
	"github.com/ProtonMail/gluon/imap"
)

// GetNamespaces returns the namespaces the connector gives the user, or none if it does not implement
// connector.NamespaceConnector.
func (sc *stateConnectorImpl) GetNamespaces(ctx context.Context) (imap.Namespaces, error) {
	remote, ok := sc.connector.(connector.NamespaceConnector)
	if !ok {
		return imap.Namespaces{}, nil
	}

	return remote.GetNamespaces(sc.newContextWithMetadata(ctx))
}
