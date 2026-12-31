package session

import (
	"context"

	"github.com/ProtonMail/gluon/imap"
	"github.com/ProtonMail/gluon/imap/command"
	"github.com/ProtonMail/gluon/internal/response"
)

func (s *Session) handleNamespace(ctx context.Context, tag string, _ *command.Namespace, ch chan response.Response) error {
	namespaces, err := s.state.Namespaces(ctx)
	if err != nil {
		return err
	}

	personal, err := s.clientNamespaces(namespaces.Personal, s.namespaces.Personal, []imap.Namespace{{}})
	if err != nil {
		return err
	}

	otherUsers, err := s.clientNamespaces(namespaces.OtherUsers, s.namespaces.OtherUsers, nil)
	if err != nil {
		return err
	}

	shared, err := s.clientNamespaces(namespaces.Shared, s.namespaces.Shared, nil)
	if err != nil {
		return err
	}

	ch <- response.Namespaces(imap.Namespaces{Personal: personal, OtherUsers: otherUsers, Shared: shared})

	ch <- response.Ok(tag).WithMessage("NAMESPACE")

	return nil
}

// SetNamespaces sets the namespaces NAMESPACE lists for the kinds the connector leaves to the server.
func (s *Session) SetNamespaces(namespaces imap.Namespaces) {
	s.namespaces = namespaces
}

// clientNamespaces picks the user's namespaces of a kind, else the server's, else the default, and writes their
// prefixes as the client reads mailbox names.
func (s *Session) clientNamespaces(user, server, def []imap.Namespace) ([]imap.Namespace, error) {
	namespaces := user

	if namespaces == nil {
		namespaces = server
	}

	if namespaces == nil {
		namespaces = def
	}

	res := make([]imap.Namespace, 0, len(namespaces))

	for _, namespace := range namespaces {
		prefix, err := s.mailboxNameFromUTF8(namespace.Prefix)
		if err != nil {
			return nil, err
		}

		if namespace.Delimiter == "" {
			namespace.Delimiter = s.backend.GetDelimiter()
		}

		res = append(res, imap.Namespace{Prefix: prefix, Delimiter: namespace.Delimiter})
	}

	return res, nil
}
