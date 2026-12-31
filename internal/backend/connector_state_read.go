package backend

import (
	"context"
	"strings"

	"github.com/ProtonMail/gluon/connector"
	"github.com/ProtonMail/gluon/db"
	"github.com/ProtonMail/gluon/imap"
	"github.com/bradenaw/juniper/xslices"
)

type DBIMAPStateRead struct {
	rd        db.ReadOnly
	delimiter string
}

func (d *DBIMAPStateRead) GetSettings(ctx context.Context) (string, bool, error) {
	return d.rd.GetConnectorSettings(ctx)
}

func (d *DBIMAPStateRead) GetMailboxCount(ctx context.Context) (int, error) {
	return d.rd.GetMailboxCount(ctx)
}

func (d *DBIMAPStateRead) GetMailboxesWithoutAttrib(ctx context.Context) ([]imap.MailboxNoAttrib, error) {
	mboxes, err := d.rd.GetAllMailboxesNameAndRemoteID(ctx)
	if err != nil {
		return nil, err
	}

	return xslices.Map(mboxes, func(m db.MailboxNameAndRemoteID) imap.MailboxNoAttrib {
		return imap.MailboxNoAttrib{
			ID:   m.RemoteID,
			Name: strings.Split(m.Name, d.delimiter),
		}
	}), nil
}

func (d *DBIMAPStateRead) GetMailboxMessages(ctx context.Context, mboxID imap.MailboxID) ([]connector.MailboxMessage, error) {
	internalID, err := d.rd.GetMailboxIDFromRemoteID(ctx, mboxID)
	if err != nil {
		if db.IsErrNotFound(err) {
			return nil, connector.ErrNoSuchMailbox
		}

		return nil, err
	}

	messages, err := d.rd.GetMailboxMessageForNewSnapshot(ctx, internalID)
	if err != nil {
		return nil, err
	}

	return xslices.Map(messages, func(m db.SnapshotMessageResult) connector.MailboxMessage {
		return connector.MailboxMessage{
			ID:      m.RemoteID,
			Flags:   m.GetFlagSet().Remove(imap.FlagRecent, imap.FlagDeleted),
			Deleted: m.Deleted,
		}
	}), nil
}
