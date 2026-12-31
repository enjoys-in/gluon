package backend

import (
	"context"

	"github.com/ProtonMail/gluon/db"
	"github.com/ProtonMail/gluon/imap"
	"github.com/ProtonMail/gluon/internal/state"
)

// applyMailboxSubscribed applies a MailboxSubscribed update.
func (user *user) applyMailboxSubscribed(ctx context.Context, update *imap.MailboxSubscribed) error {
	return user.db.Write(ctx, func(ctx context.Context, tx db.Transaction) error {
		mbox, err := tx.GetMailboxByRemoteID(ctx, update.MailboxID)
		if db.IsErrNotFound(err) {
			return nil
		} else if err != nil {
			return err
		}

		if mbox.Subscribed != update.Subscribed {
			user.queueStateUpdateAfterCommit(tx, state.NoStateID, state.NewNotifyMailboxSubscriptionStateUpdate(mbox.Name))
		}

		return tx.SetMailboxSubscribed(ctx, mbox.ID, update.Subscribed)
	})
}
