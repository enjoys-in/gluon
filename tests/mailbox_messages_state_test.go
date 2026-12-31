package tests

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/ProtonMail/gluon/connector"
	"github.com/ProtonMail/gluon/imap"
	"github.com/stretchr/testify/require"
)

// The connector can list the messages gluon holds in a mailbox, with their flags, to find what gluon missed.
func TestConnectorReadsMailboxMessages(t *testing.T) {
	builder := &stateKeepingConnectorBuilder{}

	runOneToOneTestWithAuth(t, defaultServerOptions(t, withConnectorBuilder(builder)), func(c *testConnection, s *testSession) {
		mboxID := s.mailboxCreated("user", []string{"Box"})
		first := s.messageCreated("user", mboxID, []byte(buildRFC5322TestLiteral("To: 1@pm.me")), time.Now(), imap.FlagSeen)
		second := s.messageCreated("user", mboxID, []byte(buildRFC5322TestLiteral("To: 2@pm.me")), time.Now())
		s.flush("user")

		c.C(`A001 SELECT Box`).OK(`A001`)
		c.C(`A002 STORE 2 +FLAGS (\Deleted custom-tag)`).OK(`A002`)

		messages := builder.conn.mailboxMessages(t, mboxID)
		require.Len(t, messages, 2)

		byID := make(map[imap.MessageID]connector.MailboxMessage, len(messages))
		for _, m := range messages {
			byID[m.ID] = m
		}

		require.True(t, byID[first].Flags.Contains(imap.FlagSeen), byID[first].Flags.ToSlice())
		require.False(t, byID[first].Deleted)

		require.True(t, byID[second].Flags.Contains("custom-tag"), byID[second].Flags.ToSlice())
		require.True(t, byID[second].Deleted)

		// \Recent and \Deleted are not among the flags.
		for _, m := range messages {
			require.False(t, m.Flags.ContainsAny(imap.FlagRecent, imap.FlagDeleted), m.Flags.ToSlice())
		}

		// An unknown mailbox is an error the connector can tell apart.
		_, err := connector.IMAPStateReadType(context.Background(), builder.conn.state(), func(ctx context.Context, r connector.IMAPStateRead) ([]connector.MailboxMessage, error) {
			return r.GetMailboxMessages(ctx, "no-such-mailbox")
		})
		require.ErrorIs(t, err, connector.ErrNoSuchMailbox)

		// gluon's recovery mailbox is listed among the mailboxes under its own ID.
		mailboxes, err := connector.IMAPStateReadType(context.Background(), builder.conn.state(), func(ctx context.Context, r connector.IMAPStateRead) ([]imap.MailboxNoAttrib, error) {
			return r.GetMailboxesWithoutAttrib(ctx)
		})
		require.NoError(t, err)
		require.Contains(t, mailboxIDsOf(mailboxes), connector.RecoveryMailboxID)
	})
}

func mailboxIDsOf(mailboxes []imap.MailboxNoAttrib) []imap.MailboxID {
	ids := make([]imap.MailboxID, 0, len(mailboxes))
	for _, m := range mailboxes {
		ids = append(ids, m.ID)
	}

	return ids
}

// stateKeepingConnector keeps the IMAPState gluon hands to Init.
type stateKeepingConnector struct {
	*connector.Dummy

	lock  sync.Mutex
	cache connector.IMAPState
}

func (k *stateKeepingConnector) Init(ctx context.Context, cache connector.IMAPState) error {
	k.lock.Lock()
	k.cache = cache
	k.lock.Unlock()

	return k.Dummy.Init(ctx, cache)
}

func (k *stateKeepingConnector) state() connector.IMAPState {
	k.lock.Lock()
	defer k.lock.Unlock()

	return k.cache
}

func (k *stateKeepingConnector) mailboxMessages(t *testing.T, mboxID imap.MailboxID) []connector.MailboxMessage {
	messages, err := connector.IMAPStateReadType(context.Background(), k.state(), func(ctx context.Context, r connector.IMAPStateRead) ([]connector.MailboxMessage, error) {
		return r.GetMailboxMessages(ctx, mboxID)
	})
	require.NoError(t, err)

	return messages
}

type stateKeepingConnectorBuilder struct {
	conn *stateKeepingConnector
}

func (b *stateKeepingConnectorBuilder) New(usernames []string, password []byte, period time.Duration, flags, permFlags, attrs imap.FlagSet) Connector {
	b.conn = &stateKeepingConnector{Dummy: connector.NewDummy(usernames, password, period, flags, permFlags, attrs)}

	return b.conn
}
