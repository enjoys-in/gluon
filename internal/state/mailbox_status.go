package state

import (
	"context"
	"errors"
	"slices"

	"github.com/ProtonMail/gluon/db"
	"github.com/ProtonMail/gluon/imap"
	"github.com/ProtonMail/gluon/imap/command"
)

type MailboxStatus struct {
	Messages int
	Recent   int
	Unseen   int
	Deleted  int
	// DeletedStorage is in units of 1024 octets, like the STORAGE quota resource (RFC 9208).
	DeletedStorage int
	UIDNext        imap.UID
	UIDValidity    imap.UID
	Size           int
	MailboxID      string

	HighestModSeq imap.ModSeq
}

// MailboxStatus counts with queries instead of loading the mailbox's messages. It returns false for the selected
// mailbox, whose status has to match what the session has already been told.
func (state *State) MailboxStatus(ctx context.Context, name string, attributes []command.StatusAttribute) (MailboxStatus, bool, error) {
	type result struct {
		status MailboxStatus
		ok     bool
	}

	res, err := stateDBReadResult(ctx, state, func(ctx context.Context, client db.ReadOnly) (result, error) {
		mbox, err := client.GetMailboxByName(ctx, name)
		if err != nil {
			return result{}, err
		}

		if state.snap != nil && state.snap.mboxID.InternalID == mbox.ID {
			return result{}, nil
		}

		status := MailboxStatus{UIDValidity: mbox.UIDValidity, MailboxID: mailboxObjectID(db.NewMailboxIDPair(mbox))}

		for _, attribute := range attributes {
			switch attribute {
			case command.StatusAttributeMessages:
				status.Messages, err = client.GetMailboxMessageCount(ctx, mbox.ID)

			case command.StatusAttributeRecent:
				status.Recent, err = client.GetMailboxRecentCount(ctx, mbox.ID)

			case command.StatusAttributeUnseen:
				status.Unseen, err = client.GetMailboxUnseenCount(ctx, mbox.ID)

			case command.StatusAttributeDeleted:
				status.Deleted, err = client.GetMailboxDeletedCount(ctx, mbox.ID)

			case command.StatusAttributeDeletedStorage:
				status.DeletedStorage, err = deletedStorage(ctx, client, mbox.ID)

			case command.StatusAttributeUIDNext:
				status.UIDNext, err = client.GetMailboxUID(ctx, mbox.ID)

			case command.StatusAttributeSize:
				status.Size, err = client.GetMailboxSize(ctx, mbox.ID)

			case command.StatusAttributeHighestModSeq:
				status.HighestModSeq, err = client.GetMailboxHighestModSeq(ctx, mbox.ID)

			case command.StatusAttributeUIDValidity:
			}

			if err != nil {
				return result{}, err
			}
		}

		return result{status: status, ok: true}, nil
	})
	if errors.Is(err, db.ErrNotFound) {
		return MailboxStatus{}, false, ErrNoSuchMailbox
	}

	return res.status, res.ok, err
}

// Status reports the mailbox as the session sees it.
func (m *Mailbox) Status(ctx context.Context, attributes []command.StatusAttribute) (MailboxStatus, error) {
	uidNext, err := m.UIDNext(ctx)
	if err != nil {
		return MailboxStatus{}, err
	}

	status := MailboxStatus{
		Messages:    m.Count(),
		Recent:      m.GetMessagesWithFlagCount(imap.FlagRecent),
		Unseen:      m.GetMessagesWithoutFlagCount(imap.FlagSeen),
		Deleted:     m.GetMessagesWithFlagCount(imap.FlagDeleted),
		UIDNext:     uidNext,
		UIDValidity: m.UIDValidity(),
		MailboxID:   m.ObjectID(),
	}

	if slices.Contains(attributes, command.StatusAttributeSize) {
		if status.Size, err = stateDBReadResult(ctx, m.state, func(ctx context.Context, client db.ReadOnly) (int, error) {
			return client.GetMailboxSize(ctx, m.snap.mboxID.InternalID)
		}); err != nil {
			return MailboxStatus{}, err
		}
	}

	if slices.Contains(attributes, command.StatusAttributeDeletedStorage) {
		deleted := m.snap.getMessagesWithFlag(imap.FlagDeleted)

		if status.DeletedStorage, err = stateDBReadResult(ctx, m.state, func(ctx context.Context, client db.ReadOnly) (int, error) {
			size := 0

			for _, msg := range deleted {
				_, n, err := client.GetMessageDateAndSize(ctx, msg.ID.InternalID)
				if db.IsErrNotFound(err) {
					continue
				} else if err != nil {
					return 0, err
				}

				size += n
			}

			return (size + 1023) / 1024, nil
		}); err != nil {
			return MailboxStatus{}, err
		}
	}

	if slices.Contains(attributes, command.StatusAttributeHighestModSeq) {
		if status.HighestModSeq, err = m.HighestModSeq(ctx); err != nil {
			return MailboxStatus{}, err
		}
	}

	return status, nil
}

func deletedStorage(ctx context.Context, client db.ReadOnly, mboxID imap.InternalMailboxID) (int, error) {
	size, err := client.GetMailboxDeletedSize(ctx, mboxID)
	if err != nil {
		return 0, err
	}

	return (size + 1023) / 1024, nil
}
