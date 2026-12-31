package tests

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/ProtonMail/gluon/connector"
	"github.com/ProtonMail/gluon/imap"
	"github.com/stretchr/testify/require"
)

const (
	gmailRootLiteral  = "Message-ID: <root@pm.me>\r\nSubject: Plans\r\nTo: 1@pm.me\r\n\r\nroot\r\n"
	gmailReplyLiteral = "Message-ID: <reply@pm.me>\r\nIn-Reply-To: <root@pm.me>\r\nReferences: <root@pm.me>\r\nSubject: Re: Plans\r\nTo: 2@pm.me\r\n\r\nreply\r\n"
	gmailOtherLiteral = "Message-ID: <other@pm.me>\r\nSubject: Other\r\nTo: 3@pm.me\r\n\r\nother\r\n"
)

var (
	gmailRootID  = imap.GmailMessageID("msg-root")
	gmailReplyID = imap.GmailMessageID("msg-reply")
	gmailOtherID = imap.GmailMessageID("msg-other")
)

// runGmailIDsTest runs a test with the extension and a selected mailbox "Threads" holding a message, a reply to it and
// an unrelated message, with the IDs msg-root, msg-reply and msg-other.
func runGmailIDsTest(t *testing.T, tests func(c *testConnection, s *testSession), options ...serverOption) {
	runOneToOneTestWithAuth(t, defaultServerOptions(t, append([]serverOption{withGmailExtension()}, options...)...), func(c *testConnection, s *testSession) {
		createGmailIDsMailbox(s)

		c.C(`A000 SELECT Threads`).OK(`A000`)

		tests(c, s)
	})
}

func createGmailIDsMailbox(s *testSession) {
	mboxID := s.mailboxCreated("user", []string{"Threads"})

	s.messageCreatedWithID("user", "msg-root", mboxID, []byte(buildRFC5322TestLiteral(gmailRootLiteral)), time.Now())
	s.messageCreatedWithID("user", "msg-reply", mboxID, []byte(buildRFC5322TestLiteral(gmailReplyLiteral)), time.Now())
	s.messageCreatedWithID("user", "msg-other", mboxID, []byte(buildRFC5322TestLiteral(gmailOtherLiteral)), time.Now())
	s.flush("user")
}

// The dummy connector threads the reply with the message it answers, under the X-GM-MSGID of that message, as Gmail
// does. The IDs do not change from one FETCH to the next.
func TestGmailIDsFetch(t *testing.T) {
	runGmailIDsTest(t, func(c *testConnection, _ *testSession) {
		for _, tag := range []string{`A001`, `A002`} {
			c.Cf(`%v FETCH 1:* (X-GM-MSGID X-GM-THRID)`, tag).S(
				fmt.Sprintf(`* 1 FETCH (X-GM-MSGID %v X-GM-THRID %v)`, gmailRootID, gmailRootID),
				fmt.Sprintf(`* 2 FETCH (X-GM-MSGID %v X-GM-THRID %v)`, gmailReplyID, gmailRootID),
				fmt.Sprintf(`* 3 FETCH (X-GM-MSGID %v X-GM-THRID %v)`, gmailOtherID, gmailOtherID),
			).OK(tag)
		}

		c.C(`A003 UID FETCH 2 (FLAGS X-GM-THRID X-GM-LABELS X-GM-MSGID)`).
			S(fmt.Sprintf(`* 2 FETCH (FLAGS (\Recent) X-GM-THRID %v X-GM-LABELS () X-GM-MSGID %v UID 2)`, gmailRootID, gmailReplyID)).
			OK(`A003`)

		c.C(`A004 fetch 3 x-gm-msgid`).S(fmt.Sprintf(`* 3 FETCH (X-GM-MSGID %v)`, gmailOtherID)).OK(`A004`)
	})
}

// A message has the same IDs in every mailbox it is in, so they survive a COPY and a MOVE.
func TestGmailIDsSameInEveryMailbox(t *testing.T) {
	runGmailIDsTest(t, func(c *testConnection, _ *testSession) {
		c.C(`A001 CREATE Copies`).OK(`A001`)
		c.C(`A002 COPY 2:3 Copies`).OK(`A002`)
		c.C(`A003 MOVE 1 Copies`).OK(`A003`)

		c.C(`A004 SELECT Copies`).OK(`A004`)
		c.C(`A005 FETCH 1:* (X-GM-MSGID X-GM-THRID)`).S(
			fmt.Sprintf(`* 1 FETCH (X-GM-MSGID %v X-GM-THRID %v)`, gmailReplyID, gmailRootID),
			fmt.Sprintf(`* 2 FETCH (X-GM-MSGID %v X-GM-THRID %v)`, gmailOtherID, gmailOtherID),
			fmt.Sprintf(`* 3 FETCH (X-GM-MSGID %v X-GM-THRID %v)`, gmailRootID, gmailRootID),
		).OK(`A005`)

		c.Cf(`A006 SEARCH X-GM-THRID %v`, gmailRootID).S(`* SEARCH 1 3`).OK(`A006`)
	})
}

// A thread ID the connector sets is the one sent and searched.
func TestGmailIDsThreadFromConnector(t *testing.T) {
	runGmailIDsTest(t, func(c *testConnection, s *testSession) {
		dummy, ok := s.conns[s.userIDs["user"]].(*connector.Dummy)
		require.True(t, ok)

		dummy.SetGmailThreadID("msg-other", 1266894439832287888)
		dummy.SetGmailThreadID("msg-reply", 1266894439832287888)

		c.C(`A001 FETCH 1:* (X-GM-THRID)`).S(
			fmt.Sprintf(`* 1 FETCH (X-GM-THRID %v)`, gmailRootID),
			`* 2 FETCH (X-GM-THRID 1266894439832287888)`,
			`* 3 FETCH (X-GM-THRID 1266894439832287888)`,
		).OK(`A001`)

		c.C(`A002 SEARCH X-GM-THRID 1266894439832287888`).S(`* SEARCH 2 3`).OK(`A002`)
		c.Cf(`A003 SEARCH X-GM-THRID %v`, gmailRootID).S(`* SEARCH 1`).OK(`A003`)
	})
}

// Without connector.GmailThreadConnector every message is a thread of its own: its X-GM-THRID is its X-GM-MSGID.
func TestGmailIDsThreadFallback(t *testing.T) {
	runGmailIDsTest(t, func(c *testConnection, _ *testSession) {
		c.C(`A001 FETCH 1:* (X-GM-MSGID X-GM-THRID)`).S(
			fmt.Sprintf(`* 1 FETCH (X-GM-MSGID %v X-GM-THRID %v)`, gmailRootID, gmailRootID),
			fmt.Sprintf(`* 2 FETCH (X-GM-MSGID %v X-GM-THRID %v)`, gmailReplyID, gmailReplyID),
			fmt.Sprintf(`* 3 FETCH (X-GM-MSGID %v X-GM-THRID %v)`, gmailOtherID, gmailOtherID),
		).OK(`A001`)

		c.Cf(`A002 SEARCH X-GM-THRID %v`, gmailRootID).S(`* SEARCH 1`).OK(`A002`)
		c.Cf(`A003 SEARCH X-GM-THRID %v`, gmailReplyID).S(`* SEARCH 2`).OK(`A003`)
	}, withConnectorBuilder(&gmailUnawareConnectorBuilder{}))
}

// threadCountingConnector counts the calls for thread IDs, and fails them on demand.
type threadCountingConnector struct {
	*connector.Dummy

	lock  sync.Mutex
	calls [][]imap.MessageID
	err   error
}

func (c *threadCountingConnector) GetGmailThreadIDs(ctx context.Context, messageIDs []imap.MessageID) (map[imap.MessageID]uint64, error) {
	c.lock.Lock()
	c.calls = append(c.calls, messageIDs)
	err := c.err
	c.lock.Unlock()

	if err != nil {
		return nil, err
	}

	return c.Dummy.GetGmailThreadIDs(ctx, messageIDs)
}

func (c *threadCountingConnector) takeCalls() [][]imap.MessageID {
	c.lock.Lock()
	defer c.lock.Unlock()

	calls := c.calls
	c.calls = nil

	return calls
}

func (c *threadCountingConnector) setErr(err error) {
	c.lock.Lock()
	defer c.lock.Unlock()

	c.err = err
}

type threadCountingConnectorBuilder struct {
	conn *threadCountingConnector
}

func (b *threadCountingConnectorBuilder) New(usernames []string, password []byte, period time.Duration, flags, permFlags, attrs imap.FlagSet) Connector {
	b.conn = &threadCountingConnector{Dummy: connector.NewDummy(usernames, password, period, flags, permFlags, attrs)}

	return b.conn
}

// FETCH and SEARCH ask the connector once for all the messages they need, not once per message. X-GM-MSGID needs no
// call at all.
func TestGmailIDsThreadIDsBatched(t *testing.T) {
	builder := &threadCountingConnectorBuilder{}

	runGmailIDsTest(t, func(c *testConnection, _ *testSession) {
		c.C(`A001 FETCH 1:* (X-GM-MSGID)`).Sx(`^\* 1 FETCH`, `^\* 2 FETCH`, `^\* 3 FETCH`).OK(`A001`)
		require.Empty(t, builder.conn.takeCalls())

		c.C(`A002 FETCH 1:* (X-GM-THRID)`).Sx(`^\* 1 FETCH`, `^\* 2 FETCH`, `^\* 3 FETCH`).OK(`A002`)
		require.Equal(t, [][]imap.MessageID{{"msg-root", "msg-reply", "msg-other"}}, builder.conn.takeCalls())

		c.C(`A003 SEARCH NOT X-GM-THRID 1`).S(`* SEARCH 1 2 3`).OK(`A003`)
		require.Len(t, builder.conn.takeCalls(), 1)

		c.C(`A004 FETCH 2 (X-GM-THRID)`).Sx(`^\* 2 FETCH`).OK(`A004`)
		require.Equal(t, [][]imap.MessageID{{"msg-reply"}}, builder.conn.takeCalls())
	}, withConnectorBuilder(builder))
}

// A failure of the connector fails the command: NOT X-GM-THRID must not match every message, and a client must not
// take a wrong thread for the right one.
func TestGmailIDsThreadIDsFailure(t *testing.T) {
	builder := &threadCountingConnectorBuilder{}

	runGmailIDsTest(t, func(c *testConnection, _ *testSession) {
		builder.conn.setErr(errors.New("thread lookup failed"))

		c.C(`A001 FETCH 1:* (X-GM-THRID)`).Sx(`^A001 NO .*thread lookup failed`)
		c.C(`A002 SEARCH NOT X-GM-THRID 1`).Sx(`^A002 NO .*thread lookup failed`)

		c.C(`A003 FETCH 1 (X-GM-MSGID)`).S(fmt.Sprintf(`* 1 FETCH (X-GM-MSGID %v)`, gmailRootID)).OK(`A003`)
	}, withConnectorBuilder(builder))
}

func TestGmailIDsSearch(t *testing.T) {
	runGmailIDsTest(t, func(c *testConnection, _ *testSession) {
		c.Cf(`A001 SEARCH X-GM-MSGID %v`, gmailReplyID).S(`* SEARCH 2`).OK(`A001`)
		c.Cf(`A002 SEARCH X-GM-THRID %v`, gmailRootID).S(`* SEARCH 1 2`).OK(`A002`)
		c.Cf(`A003 SEARCH NOT X-GM-THRID %v`, gmailRootID).S(`* SEARCH 3`).OK(`A003`)
		c.Cf(`A004 SEARCH OR X-GM-MSGID %v X-GM-MSGID %v`, gmailRootID, gmailOtherID).S(`* SEARCH 1 3`).OK(`A004`)
		c.Cf(`A005 UID SEARCH X-GM-THRID %v X-GM-MSGID %v`, gmailRootID, gmailRootID).S(`* SEARCH 1`).OK(`A005`)

		// An ID no message has matches nothing; the X-GM-THRID of a message that has replies is its own X-GM-MSGID.
		c.C(`A006 SEARCH X-GM-MSGID 1`).S(`* SEARCH`).OK(`A006`)
		c.Cf(`A007 SEARCH X-GM-THRID %v`, gmailReplyID).S(`* SEARCH`).OK(`A007`)
		c.C(`A008 SEARCH X-GM-THRID 18446744073709551615`).S(`* SEARCH`).OK(`A008`)
	})
}

// ESEARCH, SEARCHRES, SORT and THREAD take the keys like any other.
func TestGmailIDsSearchExtensions(t *testing.T) {
	runGmailIDsTest(t, func(c *testConnection, _ *testSession) {
		c.Cf(`A001 SEARCH RETURN (MIN MAX COUNT) X-GM-THRID %v`, gmailRootID).S(`* ESEARCH (TAG "A001") MIN 1 MAX 2 COUNT 2`).OK(`A001`)
		c.Cf(`A002 UID SEARCH RETURN (ALL) NOT X-GM-MSGID %v`, gmailReplyID).S(`* ESEARCH (TAG "A002") UID ALL 1,3`).OK(`A002`)

		c.Cf(`A003 SEARCH RETURN (SAVE) X-GM-THRID %v`, gmailRootID).OK(`A003`)
		c.C(`A004 FETCH $ (X-GM-MSGID)`).S(
			fmt.Sprintf(`* 1 FETCH (X-GM-MSGID %v)`, gmailRootID),
			fmt.Sprintf(`* 2 FETCH (X-GM-MSGID %v)`, gmailReplyID),
		).OK(`A004`)

		c.Cf(`A005 SORT (REVERSE TO) UTF-8 X-GM-THRID %v`, gmailRootID).S(`* SORT 2 1`).OK(`A005`)
		c.Cf(`A006 THREAD REFERENCES UTF-8 X-GM-THRID %v`, gmailRootID).S(`* THREAD (1 2)`).OK(`A006`)
	})
}

// The connector answers the keys about the content of messages. X-GM-MSGID and X-GM-THRID stay with Gluon.
func TestGmailIDsSearchWithConnector(t *testing.T) {
	builder := &searchConnectorBuilder{}

	runOneToOneTestWithAuth(t, defaultServerOptions(t, withGmailExtension(), withConnectorBuilder(builder)), func(c *testConnection, s *testSession) {
		createGmailIDsMailbox(s)

		c.C(`A000 SELECT Threads`).OK(`A000`)

		c.Cf(`A001 SEARCH SUBJECT plans X-GM-MSGID %v`, gmailReplyID).S(`* SEARCH 2`).OK(`A001`)
		c.Cf(`A002 SEARCH SUBJECT plans NOT X-GM-THRID %v`, gmailOtherID).S(`* SEARCH 1 2`).OK(`A002`)

		for _, keys := range builder.conn.searches() {
			for _, key := range keys {
				require.NotContains(t, key.String(), "X-GM-")
			}
		}

		require.Len(t, builder.conn.searches(), 2)
	})
}

// With CONDSTORE, a FETCH of the IDs carries the UID and MODSEQ like any other FETCH, and CHANGEDSINCE asks only for
// the threads of the messages it returns.
func TestGmailIDsCondStore(t *testing.T) {
	builder := &threadCountingConnectorBuilder{}

	runGmailIDsTest(t, func(c *testConnection, _ *testSession) {
		untagged := c.doCommand(`FETCH 2 (X-GM-MSGID X-GM-THRID MODSEQ)`)
		require.Len(t, untagged, 2)
		require.Regexp(t, `^\* OK \[HIGHESTMODSEQ \d+\]`, untagged[0])
		require.Regexp(t, fmt.Sprintf(`^\* 2 FETCH \(X-GM-MSGID %v X-GM-THRID %v MODSEQ \(\d+\) UID 2\)$`, gmailReplyID, gmailRootID), untagged[1])

		modSeq := findModSeq(t, modSeqRegexp, untagged)

		c.doCommand(`STORE 3 +FLAGS.SILENT (\Flagged)`)
		builder.conn.takeCalls()

		untagged = c.doCommand(fmt.Sprintf(`FETCH 1:* (X-GM-THRID) (CHANGEDSINCE %v)`, modSeq))
		require.Len(t, untagged, 1)
		require.Regexp(t, fmt.Sprintf(`^\* 3 FETCH \(X-GM-THRID %v MODSEQ \(\d+\) UID 3\)$`, gmailOtherID), untagged[0])
		require.Equal(t, [][]imap.MessageID{{"msg-other"}}, builder.conn.takeCalls())
	}, withConnectorBuilder(builder))
}

// After ENABLE UIDONLY, the IDs are fetched with UID FETCH and the responses name messages by UID.
func TestGmailIDsUIDOnly(t *testing.T) {
	runGmailIDsTest(t, func(c *testConnection, _ *testSession) {
		c.C(`A001 ENABLE UIDONLY`).S(`* ENABLED UIDONLY`).OK(`A001`)

		c.C(`A002 FETCH 1 (X-GM-MSGID)`).Sx(`^A002 BAD \[UIDREQUIRED\]`)

		c.C(`A003 UID FETCH 2:3 (X-GM-MSGID X-GM-THRID)`).S(
			fmt.Sprintf(`* 2 UIDFETCH (X-GM-MSGID %v X-GM-THRID %v UID 2)`, gmailReplyID, gmailRootID),
			fmt.Sprintf(`* 3 UIDFETCH (X-GM-MSGID %v X-GM-THRID %v UID 3)`, gmailOtherID, gmailOtherID),
		).OK(`A003`)

		c.Cf(`A004 UID SEARCH X-GM-THRID %v`, gmailRootID).S(`* SEARCH 1 2`).OK(`A004`)
	})
}

// With MESSAGELIMIT, a FETCH of the IDs returns the newest messages up to the limit and says where it stopped.
func TestGmailIDsMessageLimit(t *testing.T) {
	runGmailIDsTest(t, func(c *testConnection, _ *testSession) {
		c.C(`A001 FETCH 1:3 (X-GM-MSGID X-GM-THRID)`).S(
			fmt.Sprintf(`* 2 FETCH (X-GM-MSGID %v X-GM-THRID %v)`, gmailReplyID, gmailRootID),
			fmt.Sprintf(`* 3 FETCH (X-GM-MSGID %v X-GM-THRID %v)`, gmailOtherID, gmailOtherID),
		).OK(`A001`, `MESSAGELIMIT 2 2`)
	}, withMessageLimit(2))
}

func TestGmailIDsInvalid(t *testing.T) {
	runGmailIDsTest(t, func(c *testConnection, _ *testSession) {
		for _, cmd := range []string{
			`FETCH 1 (X-GM-MSGIDS)`,
			`FETCH 1 (X-GM-THRID 5)`,
			`SEARCH X-GM-MSGID`,
			`SEARCH X-GM-MSGID abc`,
			`SEARCH X-GM-MSGID -5`,
			`SEARCH X-GM-THRID 18446744073709551616`,
			`SEARCH NOT X-GM-THRID`,
		} {
			c.Cf(`B001 %v`, cmd).BAD(`B001`)
		}

		c.C(`A001 FETCH 1 (X-GM-MSGID)`).S(fmt.Sprintf(`* 1 FETCH (X-GM-MSGID %v)`, gmailRootID)).OK(`A001`)
	})
}

// X-GM-RAW takes a Gmail search query, which Gluon cannot evaluate: it is BAD, a literal argument included, and the
// connection goes on.
func TestGmailIDsRawNotSupported(t *testing.T) {
	runGmailIDsTest(t, func(c *testConnection, _ *testSession) {
		c.C(`A001 SEARCH X-GM-RAW "has:attachment"`).Sx(`^A001 BAD .*X-GM-RAW is not supported`)
		c.C(`A002 UID SEARCH UNSEEN X-GM-RAW in:inbox`).Sx(`^A002 BAD .*X-GM-RAW is not supported`)

		c.C(`A003 SEARCH X-GM-RAW {14}`).Sx(`^\+`)
		c.C(`has:attachment`).Sx(`^A003 BAD .*X-GM-RAW is not supported`)

		c.C(`A004 SEARCH X-GM-RAW {14+}`)
		c.C(`has:attachment`).Sx(`^A004 BAD .*X-GM-RAW is not supported`)

		c.C(`A005 SEARCH ALL`).S(`* SEARCH 1 2 3`).OK(`A005`)
	})
}

// X-GM-MSGID and X-GM-THRID are BAD when the extension is not offered, even with a connector that keeps threads.
func TestGmailIDsRejectedWhenDisabled(t *testing.T) {
	runOneToOneTestWithAuth(t, defaultServerOptions(t), func(c *testConnection, s *testSession) {
		createGmailIDsMailbox(s)

		c.C(`A000 SELECT Threads`).OK(`A000`)

		for _, cmd := range []string{
			`FETCH 1 (X-GM-MSGID)`,
			`FETCH 1 X-GM-THRID`,
			`UID FETCH 1 (FLAGS X-GM-MSGID X-GM-THRID)`,
			`SEARCH X-GM-MSGID 1`,
			`SEARCH NOT X-GM-THRID 1`,
			`UID SEARCH RETURN (SAVE) OR SEEN (X-GM-MSGID 1)`,
			`SORT (ARRIVAL) UTF-8 X-GM-THRID 1`,
			`THREAD REFERENCES UTF-8 X-GM-MSGID 1`,
			`SEARCH X-GM-RAW "has:attachment"`,
		} {
			c.Cf(`B001 %v`, cmd).BAD(`B001`)
		}

		c.C(`A001 FETCH 1 (FLAGS)`).S(`* 1 FETCH (FLAGS (\Recent))`).OK(`A001`)
	})
}
