package state

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/ProtonMail/gluon/db"
	"github.com/ProtonMail/gluon/imap"
)

// EnableACLEnforcement hides the mailboxes the user does not have the "l" right on from LIST and LSUB, as if they
// did not exist (RFC 4314 section 4). Mailboxes under them are still listed.
func (state *State) EnableACLEnforcement() {
	state.aclEnforcement.Store(true)
}

// MailboxRights returns the rights the user has on the mailbox. The connector does not know Gluon's recovery
// mailbox: the user has every right on it.
func (state *State) MailboxRights(ctx context.Context, name string) (string, error) {
	mbox, err := stateDBReadResult(ctx, state, func(ctx context.Context, client db.ReadOnly) (*db.Mailbox, error) {
		return client.GetMailboxByName(ctx, name)
	})
	if errors.Is(err, db.ErrNotFound) {
		return "", ErrNoSuchMailbox
	} else if err != nil {
		return "", err
	}

	return state.rights(ctx, mbox)
}

// ParentRights returns the rights the user has on the nearest existing mailbox above the named one, or false if
// there is none.
func (state *State) ParentRights(ctx context.Context, name string) (string, bool, error) {
	superiors := listSuperiors(strings.TrimSuffix(name, state.delimiter), state.delimiter)

	for _, superior := range slices.Backward(superiors) {
		rights, err := state.MailboxRights(ctx, superior)
		if errors.Is(err, ErrNoSuchMailbox) {
			continue
		} else if err != nil {
			return "", false, err
		}

		return rights, true, nil
	}

	return "", false, nil
}

func (state *State) rights(ctx context.Context, mbox *db.Mailbox) (string, error) {
	if mbox.ID == state.user.GetRecoveryMailboxID().InternalID {
		return imap.ACLRights, nil
	}

	return state.user.GetRemote().GetMyMailboxRights(ctx, mbox.RemoteID)
}

func (state *State) listable(ctx context.Context, mbox *db.Mailbox) bool {
	if !state.aclEnforcement.Load() {
		return true
	}

	rights, err := state.rights(ctx, mbox)

	return err == nil && strings.ContainsRune(rights, 'l')
}

// WithoutImplicitSeen returns the mailbox as one that FETCH does not mark \Seen in, for a user without the "s" right.
func (m *Mailbox) WithoutImplicitSeen() *Mailbox {
	mailbox := *m
	mailbox.readOnly = true

	return &mailbox
}

type namespaceConnector interface {
	GetNamespaces(ctx context.Context) (imap.Namespaces, error)
}

// Namespaces returns the namespaces the connector gives the user. A nil list leaves the kind to the server.
func (state *State) Namespaces(ctx context.Context) (imap.Namespaces, error) {
	remote, ok := state.user.GetRemote().(namespaceConnector)
	if !ok {
		return imap.Namespaces{}, nil
	}

	return remote.GetNamespaces(ctx)
}
