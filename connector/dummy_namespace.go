package connector

import (
	"context"

	"github.com/ProtonMail/gluon/imap"
)

// GetNamespaces returns the namespaces set with SetNamespaces. Until then every kind is left to the server.
func (conn *Dummy) GetNamespaces(_ context.Context) (imap.Namespaces, error) {
	conn.state.lock.RLock()
	defer conn.state.lock.RUnlock()

	return conn.state.namespaces, nil
}

// SetNamespaces sets the namespaces the connector gives its user.
func (conn *Dummy) SetNamespaces(namespaces imap.Namespaces) {
	conn.state.lock.Lock()
	defer conn.state.lock.Unlock()

	conn.state.namespaces = namespaces
}

var _ NamespaceConnector = (*Dummy)(nil)
