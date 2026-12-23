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

// The connector learns which RemoveMessagesFromMailbox and AddMessagesToMailbox calls only re-add a message (a
// deduped APPEND, a COPY into a mailbox that has the message), so it can tell them from an EXPUNGE or a new copy.
func TestConnectorToldOfReAddedMessages(t *testing.T) {
	builder := &reAddRecordingConnectorBuilder{}

	runOneToOneTestWithAuth(t, defaultServerOptions(t, withConnectorBuilder(builder)), func(c *testConnection, s *testSession) {
		conn := builder.conn

		c.C(`A001 SELECT INBOX`).OK(`A001`)

		// The first APPEND creates the message; nothing is re-added.
		c.doAppend(`INBOX`, buildRFC5322TestLiteral(`To: 1@pm.me`)).expect(`OK`)
		require.Empty(t, conn.calls())

		// The connector returns the same ID again: gluon removes the message and adds it back.
		c.doAppend(`INBOX`, buildRFC5322TestLiteral(`To: 1@pm.me`)).expect(`OK`)
		require.Equal(t, []reAddCall{
			{op: "remove", ids: []imap.MessageID{conn.created.ID}, reAdded: []imap.MessageID{conn.created.ID}},
			{op: "add", ids: []imap.MessageID{conn.created.ID}, reAdded: []imap.MessageID{conn.created.ID}},
		}, conn.calls())

		// A COPY into the mailbox that holds the message does the same.
		c.C(`A002 COPY 1 INBOX`).OK(`A002`)
		require.Equal(t, []reAddCall{
			{op: "remove", ids: []imap.MessageID{conn.created.ID}, reAdded: []imap.MessageID{conn.created.ID}},
			{op: "add", ids: []imap.MessageID{conn.created.ID}, reAdded: []imap.MessageID{conn.created.ID}},
		}, conn.calls())

		// An EXPUNGE is a remove of its own.
		c.C(`A003 STORE 1 +FLAGS (\Deleted)`).OK(`A003`)
		c.C(`A004 EXPUNGE`).OK(`A004`)
		require.Equal(t, []reAddCall{
			{op: "remove", ids: []imap.MessageID{conn.created.ID}},
		}, conn.calls())
	})
}

type reAddCall struct {
	op      string
	ids     []imap.MessageID
	reAdded []imap.MessageID
}

// reAddRecordingConnector returns the remote ID of its first message for every APPEND, as a connector that dedupes
// does, and records what its remove and add calls are told about re-added messages.
type reAddRecordingConnector struct {
	*connector.Dummy

	lock     sync.Mutex
	created  imap.Message
	literal  []byte
	recorded []reAddCall
}

func (r *reAddRecordingConnector) CreateMessage(
	ctx context.Context,
	cache connector.IMAPStateWrite,
	mboxID imap.MailboxID,
	literal []byte,
	flags imap.FlagSet,
	date time.Time,
) (imap.Message, []byte, error) {
	r.lock.Lock()
	defer r.lock.Unlock()

	if r.created.ID == "" {
		msg, l, err := r.Dummy.CreateMessage(ctx, cache, mboxID, literal, flags, date)
		if err != nil {
			return imap.Message{}, nil, err
		}

		r.created, r.literal = msg, l
	}

	return r.created, r.literal, nil
}

func (r *reAddRecordingConnector) AddMessagesToMailbox(
	ctx context.Context,
	cache connector.IMAPStateWrite,
	ids []imap.MessageID,
	mboxID imap.MailboxID,
) error {
	r.record("add", ctx, ids)

	return r.Dummy.AddMessagesToMailbox(ctx, cache, ids, mboxID)
}

func (r *reAddRecordingConnector) RemoveMessagesFromMailbox(
	ctx context.Context,
	cache connector.IMAPStateWrite,
	ids []imap.MessageID,
	mboxID imap.MailboxID,
) error {
	r.record("remove", ctx, ids)

	return r.Dummy.RemoveMessagesFromMailbox(ctx, cache, ids, mboxID)
}

func (r *reAddRecordingConnector) record(op string, ctx context.Context, ids []imap.MessageID) {
	r.lock.Lock()
	defer r.lock.Unlock()

	r.recorded = append(r.recorded, reAddCall{op: op, ids: ids, reAdded: connector.ReAddedMessages(ctx)})
}

// calls returns the calls recorded since the last call to calls.
func (r *reAddRecordingConnector) calls() []reAddCall {
	r.lock.Lock()
	defer r.lock.Unlock()

	calls := r.recorded
	r.recorded = nil

	return calls
}

type reAddRecordingConnectorBuilder struct {
	conn *reAddRecordingConnector
}

func (b *reAddRecordingConnectorBuilder) New(usernames []string, password []byte, period time.Duration, flags, permFlags, attrs imap.FlagSet) Connector {
	b.conn = &reAddRecordingConnector{Dummy: connector.NewDummy(usernames, password, period, flags, permFlags, attrs)}

	return b.conn
}
