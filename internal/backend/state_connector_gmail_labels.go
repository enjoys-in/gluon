package backend

import (
	"context"

	"github.com/ProtonMail/gluon/connector"
	"github.com/ProtonMail/gluon/db"
	"github.com/ProtonMail/gluon/imap"
	"github.com/ProtonMail/gluon/internal/state"
)

func (sc *stateConnectorImpl) gmailLabelConnector() (connector.GmailLabelConnector, error) {
	glc, ok := sc.connector.(connector.GmailLabelConnector)
	if !ok {
		return nil, connector.ErrGmailLabelsNotSupported
	}

	return glc, nil
}

func (sc *stateConnectorImpl) SetGmailLabels(
	ctx context.Context,
	tx db.Transaction,
	messageIDs []imap.MessageID,
	labels []string,
	add bool,
) ([]state.Update, error) {
	glc, err := sc.gmailLabelConnector()
	if err != nil {
		return nil, err
	}

	ctx = sc.newContextWithMetadata(ctx)

	cache := sc.newDBIMAPWrite(tx)

	if err := glc.MarkMessagesWithGmailLabels(ctx, &cache, messageIDs, labels, add); err != nil {
		return nil, err
	}

	return cache.stateUpdates, nil
}

func (sc *stateConnectorImpl) GetGmailLabels(ctx context.Context, messageID imap.MessageID) ([]string, error) {
	glc, err := sc.gmailLabelConnector()
	if err != nil {
		return nil, err
	}

	return glc.GetGmailLabels(sc.newContextWithMetadata(ctx), messageID)
}

func (sc *stateConnectorImpl) GetGmailLabelMailboxID(ctx context.Context, label string) (imap.MailboxID, bool, error) {
	glc, err := sc.gmailLabelConnector()
	if err != nil {
		return "", false, err
	}

	mboxID, ok := glc.GetGmailLabelMailboxID(sc.newContextWithMetadata(ctx), label)

	return mboxID, ok, nil
}
