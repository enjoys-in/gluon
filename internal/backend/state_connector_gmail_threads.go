package backend

import (
	"context"

	"github.com/ProtonMail/gluon/connector"
	"github.com/ProtonMail/gluon/imap"
)

func (sc *stateConnectorImpl) GetGmailThreadIDs(ctx context.Context, messageIDs []imap.MessageID) (map[imap.MessageID]uint64, error) {
	gtc, ok := sc.connector.(connector.GmailThreadConnector)
	if !ok {
		return nil, nil
	}

	return gtc.GetGmailThreadIDs(sc.newContextWithMetadata(ctx), messageIDs)
}
