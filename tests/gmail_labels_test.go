package tests

import (
	"context"
	"errors"
	"fmt"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ProtonMail/gluon/connector"
	"github.com/ProtonMail/gluon/db"
	"github.com/ProtonMail/gluon/imap"
	"github.com/ProtonMail/gluon/imap/command"
	"github.com/ProtonMail/gluon/internal/db_impl"
	"github.com/stretchr/testify/require"
)

type gmailExtensionOption struct{}

func (gmailExtensionOption) apply(options *serverOptions) {
	options.gmailExtension = true
}

// withGmailExtension offers the Gmail X-GM-EXT-1 extension (X-GM-LABELS).
func withGmailExtension() serverOption {
	return gmailExtensionOption{}
}

// runGmailLabelsTest runs a test with the extension and the given messages appended to a selected mailbox.
func runGmailLabelsTest(t *testing.T, messages int, tests func(c *testConnection, s *testSession), options ...serverOption) {
	runOneToOneTestWithAuth(t, defaultServerOptions(t, append([]serverOption{withGmailExtension()}, options...)...), func(c *testConnection, s *testSession) {
		c.C("A000 CREATE saved-messages").OK("A000")

		for i := 1; i <= messages; i++ {
			c.doAppend(`saved-messages`, buildRFC5322TestLiteral(fmt.Sprintf("To: %v@pm.me", i))).expect("OK")
		}

		c.C(`A001 SELECT saved-messages`).OK(`A001`)

		tests(c, s)
	})
}

func TestCapabilityGmailExtension(t *testing.T) {
	runOneToOneTest(t, defaultServerOptions(t, withGmailExtension()), func(c *testConnection, _ *testSession) {
		// Python's imaplib only reads the capabilities before login.
		c.C("A001 Capability")
		c.S(`* CAPABILITY AUTH=PLAIN ID IDLE IMAP4rev1 IMAP4rev2 LITERAL+ SASL-IR STARTTLS X-GM-EXT-1`)
		c.S("A001 OK CAPABILITY")

		c.C(`A002 login "user" "pass"`)
		c.S(`A002 OK [CAPABILITY ACL AUTH=PLAIN BINARY CHILDREN CONDSTORE CREATE-SPECIAL-USE ENABLE ESEARCH ESORT ID IDLE IMAP4rev1 IMAP4rev2 LIST-EXTENDED LIST-STATUS LITERAL+ METADATA MOVE MULTIAPPEND NAMESPACE NOTIFY OBJECTID PREVIEW QRESYNC QUOTA QUOTA=RES-STORAGE QUOTASET RIGHTS=texk SASL-IR SEARCHRES SORT SORT=DISPLAY SPECIAL-USE STARTTLS STATUS=SIZE THREAD=ORDEREDSUBJECT THREAD=REFERENCES UIDBATCHES UIDONLY UIDPLUS UNAUTHENTICATE UNSELECT UTF8=ACCEPT WITHIN X-GM-EXT-1] Logged in`)

		c.C("A003 Capability")
		c.S(`* CAPABILITY ACL AUTH=PLAIN BINARY CHILDREN CONDSTORE CREATE-SPECIAL-USE ENABLE ESEARCH ESORT ID IDLE IMAP4rev1 IMAP4rev2 LIST-EXTENDED LIST-STATUS LITERAL+ METADATA MOVE MULTIAPPEND NAMESPACE NOTIFY OBJECTID PREVIEW QRESYNC QUOTA QUOTA=RES-STORAGE QUOTASET RIGHTS=texk SASL-IR SEARCHRES SORT SORT=DISPLAY SPECIAL-USE STARTTLS STATUS=SIZE THREAD=ORDEREDSUBJECT THREAD=REFERENCES UIDBATCHES UIDONLY UIDPLUS UNAUTHENTICATE UNSELECT UTF8=ACCEPT WITHIN X-GM-EXT-1`)
		c.S("A003 OK CAPABILITY")
	})
}

func TestGmailLabelsStoreFetchRoundTrip(t *testing.T) {
	runGmailLabelsTest(t, 1, func(c *testConnection, _ *testSession) {
		c.C(`A002 FETCH 1 (X-GM-LABELS)`).S(`* 1 FETCH (X-GM-LABELS ())`).OK(`A002`)

		// Unlike STORE FLAGS, STORE X-GM-LABELS answers with the tagged OK only.
		c.C(`A003 STORE 1 +X-GM-LABELS ("Paperless" "Invoices")`).Sx(`^A003 OK`)

		c.C(`A004 FETCH 1 (X-GM-LABELS)`).S(`* 1 FETCH (X-GM-LABELS ("Invoices" "Paperless"))`).OK(`A004`)

		c.C(`A005 STORE 1 -X-GM-LABELS ("Invoices")`).OK(`A005`)
		c.C(`A006 FETCH 1 X-GM-LABELS`).S(`* 1 FETCH (X-GM-LABELS ("Paperless"))`).OK(`A006`)

		// Removing a label the message does not have changes nothing.
		c.C(`A007 STORE 1 -X-GM-LABELS ("Paperless" "Unknown")`).OK(`A007`)
		c.C(`A008 FETCH 1 (X-GM-LABELS)`).S(`* 1 FETCH (X-GM-LABELS ())`).OK(`A008`)
	})
}

// Python's imaplib, as used by Paperless-NGX, sends a single label without parentheses.
func TestGmailLabelsBareLabelForm(t *testing.T) {
	runGmailLabelsTest(t, 1, func(c *testConnection, _ *testSession) {
		c.C(`A002 STORE 1 +X-GM-LABELS Paperless`).OK(`A002`)
		c.C(`A003 FETCH 1 (X-GM-LABELS)`).S(`* 1 FETCH (X-GM-LABELS ("Paperless"))`).OK(`A003`)
	})
}

func TestGmailLabelsWithSpaces(t *testing.T) {
	runGmailLabelsTest(t, 1, func(c *testConnection, _ *testSession) {
		c.C(`A002 STORE 1 +X-GM-LABELS ("Label With Spaces")`).OK(`A002`)
		c.C(`A003 FETCH 1 (X-GM-LABELS)`).S(`* 1 FETCH (X-GM-LABELS ("Label With Spaces"))`).OK(`A003`)
	})
}

func TestGmailLabelsMultipleMessages(t *testing.T) {
	runGmailLabelsTest(t, 3, func(c *testConnection, _ *testSession) {
		c.C(`A002 STORE 1:3 +X-GM-LABELS ("Paperless")`).OK(`A002`)

		c.C(`A003 FETCH 1:3 (FLAGS X-GM-LABELS)`).S(
			`* 1 FETCH (FLAGS (\Recent) X-GM-LABELS ("Paperless"))`,
			`* 2 FETCH (FLAGS (\Recent) X-GM-LABELS ("Paperless"))`,
			`* 3 FETCH (FLAGS (\Recent) X-GM-LABELS ("Paperless"))`,
		).OK(`A003`)
	})
}

// Without + or -, STORE X-GM-LABELS replaces the labels, as STORE FLAGS replaces the flags.
func TestGmailLabelsStoreReplace(t *testing.T) {
	runGmailLabelsTest(t, 2, func(c *testConnection, _ *testSession) {
		c.C(`A002 STORE 1 +X-GM-LABELS ("Invoices" "Paperless")`).OK(`A002`)

		c.C(`A003 STORE 1:2 X-GM-LABELS ("Paperless" "Archive")`).OK(`A003`)
		c.C(`A004 FETCH 1:2 (X-GM-LABELS)`).S(
			`* 1 FETCH (X-GM-LABELS ("Archive" "Paperless"))`,
			`* 2 FETCH (X-GM-LABELS ("Archive" "Paperless"))`,
		).OK(`A004`)

		// An empty list takes every label away, only from the addressed message.
		c.C(`A005 STORE 1 X-GM-LABELS ()`).OK(`A005`)
		c.C(`A006 FETCH 1:2 (X-GM-LABELS)`).S(
			`* 1 FETCH (X-GM-LABELS ())`,
			`* 2 FETCH (X-GM-LABELS ("Archive" "Paperless"))`,
		).OK(`A006`)
	})
}

// SEARCH X-GM-LABELS is answered from the mailbox the connector keeps for the label, which reaches Gluon as an
// update: the test flushes the updates before searching.
func TestGmailLabelsSearchRoundTrip(t *testing.T) {
	runGmailLabelsTest(t, 2, func(c *testConnection, s *testSession) {
		c.C(`A002 SEARCH X-GM-LABELS "Paperless"`).S(`* SEARCH`).OK(`A002`)
		c.C(`A003 SEARCH NOT X-GM-LABELS "Paperless"`).S(`* SEARCH 1 2`).OK(`A003`)

		c.C(`A004 STORE 1 +X-GM-LABELS ("Paperless")`).OK(`A004`)
		s.flush("user")

		c.C(`A005 SEARCH X-GM-LABELS "Paperless"`).S(`* SEARCH 1`).OK(`A005`)

		// How Paperless-NGX finds the messages it has not handled yet.
		c.C(`A006 SEARCH NOT X-GM-LABELS "Paperless"`).S(`* SEARCH 2`).OK(`A006`)
		c.C(`A007 UID SEARCH OR X-GM-LABELS Paperless 2`).S(`* SEARCH 1 2`).OK(`A007`)

		// The labelled message is still in its mailbox.
		c.C(`A008 STATUS saved-messages (MESSAGES)`).S(`* STATUS "saved-messages" (MESSAGES 2)`).OK(`A008`)
	})
}

// SORT and THREAD take the same search keys.
func TestGmailLabelsSortAndThread(t *testing.T) {
	runGmailLabelsTest(t, 3, func(c *testConnection, s *testSession) {
		c.C(`A002 STORE 2:3 +X-GM-LABELS (Work)`).OK(`A002`)
		s.flush("user")

		c.C(`A003 SORT (ARRIVAL) UTF-8 X-GM-LABELS Work`).S(`* SORT 2 3`).OK(`A003`)
		c.C(`A004 THREAD ORDEREDSUBJECT UTF-8 NOT X-GM-LABELS Work`).S(`* THREAD (1)`).OK(`A004`)
	})
}

// Labels travel in modified UTF-7, like mailbox names. A label that is not valid modified UTF-7, like "R&D" from a
// client that does not encode labels, is taken as it is.
func TestGmailLabelsModifiedUTF7(t *testing.T) {
	runGmailLabelsTest(t, 2, func(c *testConnection, s *testSession) {
		c.C(`A002 STORE 1 +X-GM-LABELS ("B&APw-ro" "R&D")`).OK(`A002`)
		s.flush("user")

		// The dummy connector keeps each label in a mailbox of the same name: it got the decoded names.
		c.C(`A003 LIST "" "B*"`).Sx(`^\* LIST \(.*\) "/" "B&APw-ro"\r\n`).OK(`A003`)

		c.C(`A004 FETCH 1 (X-GM-LABELS)`).S(`* 1 FETCH (X-GM-LABELS ("B&APw-ro" "R&-D"))`).OK(`A004`)
		c.C(`A005 SEARCH X-GM-LABELS "B&APw-ro"`).S(`* SEARCH 1`).OK(`A005`)

		// Nested keys are decoded as well, and both spellings of "R&D" match.
		c.C(`A006 SEARCH OR (NOT X-GM-LABELS "B&APw-ro") (X-GM-LABELS "R&-D" X-GM-LABELS "R&D")`).S(`* SEARCH 1 2`).OK(`A006`)

		c.C(`A007 STORE 1 -X-GM-LABELS ("B&APw-ro" "R&-D")`).OK(`A007`)
		c.C(`A008 FETCH 1 (X-GM-LABELS)`).S(`* 1 FETCH (X-GM-LABELS ())`).OK(`A008`)
	})
}

// Once the client has enabled UTF8=ACCEPT, labels are UTF-8 both ways, like mailbox names (RFC 6855).
func TestGmailLabelsUTF8Accept(t *testing.T) {
	runGmailLabelsTest(t, 1, func(c *testConnection, s *testSession) {
		c.C(`A002 ENABLE UTF8=ACCEPT`).S(`* ENABLED UTF8=ACCEPT`).OK(`A002`)

		c.C(`A003 STORE 1 +X-GM-LABELS ("Büro" "B&APw-ro")`).OK(`A003`)
		c.C(`A004 FETCH 1 (X-GM-LABELS)`).S(`* 1 FETCH (X-GM-LABELS ("B&APw-ro" "Büro"))`).OK(`A004`)

		s.flush("user")

		c.C(`A005 SEARCH X-GM-LABELS "Büro"`).S(`* SEARCH 1`).OK(`A005`)
		c.C(`A006 SEARCH X-GM-LABELS "B&-APw-ro"`).S(`* SEARCH`).OK(`A006`)
	})
}

// With CONDSTORE, a FETCH of X-GM-LABELS carries the UID and MODSEQ like any other FETCH. The labels are kept by the
// connector, not by Gluon, so changing them leaves the mod-sequence of the message as it was.
func TestGmailLabelsCondStoreFetch(t *testing.T) {
	runGmailLabelsTest(t, 2, func(c *testConnection, s *testSession) {
		c.C(`A002 STORE 1 +X-GM-LABELS (Paperless)`).OK(`A002`)

		untagged := c.doCommand(`FETCH 1 (X-GM-LABELS MODSEQ)`)
		require.Len(t, untagged, 2)
		require.Regexp(t, `^\* OK \[HIGHESTMODSEQ \d+\]`, untagged[0])
		require.Regexp(t, `^\* 1 FETCH \(X-GM-LABELS \("Paperless"\) MODSEQ \(\d+\) UID 1\)$`, untagged[1])

		modSeq := findModSeq(t, modSeqRegexp, untagged)

		c.doCommand(`STORE 1 +X-GM-LABELS (Work)`)
		s.flush("user")

		untagged = c.doCommand(`FETCH 1 (MODSEQ X-GM-LABELS)`)
		require.Equal(t, []string{fmt.Sprintf(`* 1 FETCH (MODSEQ (%v) X-GM-LABELS ("Paperless" "Work") UID 1)`, modSeq)}, untagged)

		// CHANGEDSINCE picks the messages whose flags changed, not those whose labels did.
		c.doCommand(`STORE 2 +FLAGS.SILENT (\Flagged)`)

		untagged = c.doCommand(fmt.Sprintf(`FETCH 1:2 (X-GM-LABELS) (CHANGEDSINCE %v)`, modSeq))
		require.Len(t, untagged, 1)
		require.Regexp(t, `^\* 2 FETCH \(X-GM-LABELS \(\) MODSEQ \(\d+\) UID 2\)$`, untagged[0])

		c.C(`A003 FETCH 1 (X-GM-LABELS) (CHANGEDSINCE x)`).BAD(`A003`)
	})
}

// STORE X-GM-LABELS honours UNCHANGEDSINCE: a message whose mod-sequence is higher is left alone and reported in
// MODIFIED. The messages that passed get a FETCH with their mod-sequence, which the label change leaves as it was.
func TestGmailLabelsCondStoreUnchangedSince(t *testing.T) {
	runGmailLabelsTest(t, 2, func(c *testConnection, _ *testSession) {
		highest := c.doSelectCondStore(`saved-messages`)

		c.doCommand(`STORE 2 +FLAGS.SILENT (\Flagged)`)

		c.C(fmt.Sprintf(`A002 STORE 1:2 (UNCHANGEDSINCE %v) +X-GM-LABELS (Work)`, highest))
		untagged, tagged := c.readUntilTag(`A002`)
		require.Len(t, untagged, 2)
		require.Regexp(t, `^\* 1 FETCH \(UID 1 MODSEQ \(\d+\)\)$`, untagged[0])
		require.Regexp(t, `^\* 2 FETCH \(UID 2 MODSEQ \(\d+\)\)$`, untagged[1])
		require.Regexp(t, `^A002 OK \[MODIFIED 2\]`, tagged)

		c.C(`A003 FETCH 1:2 (X-GM-LABELS)`).S(
			`* 1 FETCH (X-GM-LABELS ("Work") UID 1)`,
			`* 2 FETCH (X-GM-LABELS () UID 2)`,
		).OK(`A003`)

		// A STORE with UNCHANGEDSINCE 0 changes nothing.
		c.C(`A004 UID STORE 1 (UNCHANGEDSINCE 0) -X-GM-LABELS (Work)`)
		_, tagged = c.readUntilTag(`A004`)
		require.Regexp(t, `^A004 OK \[MODIFIED 1\]`, tagged)

		c.C(`A005 FETCH 1 (X-GM-LABELS)`).S(`* 1 FETCH (X-GM-LABELS ("Work") UID 1)`).OK(`A005`)
	})
}

// After ENABLE UIDONLY, X-GM-LABELS works in the UID commands and the FETCH responses name messages by UID.
func TestGmailLabelsUIDOnly(t *testing.T) {
	runGmailLabelsTest(t, 2, func(c *testConnection, s *testSession) {
		c.C(`A002 ENABLE UIDONLY`).S(`* ENABLED UIDONLY`).OK(`A002`)

		c.C(`A003 STORE 1 +X-GM-LABELS (Work)`).Sx(`^A003 BAD \[UIDREQUIRED\]`)
		c.C(`A004 FETCH 1 (X-GM-LABELS)`).Sx(`^A004 BAD \[UIDREQUIRED\]`)

		c.C(`A005 UID STORE 2 +X-GM-LABELS (Work)`).OK(`A005`)
		c.C(`A006 UID FETCH 1:2 (X-GM-LABELS)`).S(
			`* 1 UIDFETCH (X-GM-LABELS () UID 1)`,
			`* 2 UIDFETCH (X-GM-LABELS ("Work") UID 2)`,
		).OK(`A006`)

		s.flush("user")

		c.C(`A007 UID SEARCH X-GM-LABELS Work`).S(`* SEARCH 2`).OK(`A007`)
	})
}

// ESEARCH and SEARCHRES work with X-GM-LABELS like with any other key.
func TestGmailLabelsESearchAndSearchRes(t *testing.T) {
	runGmailLabelsTest(t, 3, func(c *testConnection, s *testSession) {
		c.C(`A002 STORE 1 +X-GM-LABELS (Work)`).OK(`A002`)
		c.C(`A003 STORE 3 +X-GM-LABELS (Work)`).OK(`A003`)
		s.flush("user")

		c.C(`A004 SEARCH RETURN (MIN MAX COUNT) X-GM-LABELS Work`).S(`* ESEARCH (TAG "A004") MIN 1 MAX 3 COUNT 2`).OK(`A004`)
		c.C(`A005 UID SEARCH RETURN (ALL) NOT X-GM-LABELS Work`).S(`* ESEARCH (TAG "A005") UID ALL 2`).OK(`A005`)

		c.C(`A006 SEARCH RETURN (SAVE) X-GM-LABELS Work`).OK(`A006`)
		c.C(`A007 FETCH $ (X-GM-LABELS)`).S(
			`* 1 FETCH (X-GM-LABELS ("Work"))`,
			`* 3 FETCH (X-GM-LABELS ("Work"))`,
		).OK(`A007`)

		c.C(`A008 STORE $ -X-GM-LABELS (Work)`).OK(`A008`)
		s.flush("user")

		c.C(`A009 SEARCH RETURN (COUNT) X-GM-LABELS Work`).S(`* ESEARCH (TAG "A009") COUNT 0`).OK(`A009`)
		c.C(`A010 SEARCH RETURN (COUNT) X-GM-LABEL Work`).BAD(`A010`)
	})
}

// With MESSAGELIMIT, STORE X-GM-LABELS changes the newest messages up to the limit and says where it stopped.
func TestGmailLabelsMessageLimit(t *testing.T) {
	runGmailLabelsTest(t, 3, func(c *testConnection, _ *testSession) {
		c.C(`A002 STORE 1:3 +X-GM-LABELS (Work)`).OK(`A002`, `MESSAGELIMIT 2 2`)

		c.C(`A003 FETCH 1 (X-GM-LABELS)`).S(`* 1 FETCH (X-GM-LABELS ())`)
		c.Sx(`^A003 OK [^\[]`)

		c.C(`A004 FETCH 1:3 (X-GM-LABELS)`).S(
			`* 2 FETCH (X-GM-LABELS ("Work"))`,
			`* 3 FETCH (X-GM-LABELS ("Work"))`,
		).OK(`A004`, `MESSAGELIMIT 2 2`)
	}, withMessageLimit(2))
}

// The connector answers the keys about the content of messages. X-GM-LABELS stays with Gluon, even nested.
func TestGmailLabelsSearchWithConnector(t *testing.T) {
	builder := &searchConnectorBuilder{}

	runOneToOneTestWithAuth(t, defaultServerOptions(t, withGmailExtension(), withConnectorBuilder(builder)), func(c *testConnection, s *testSession) {
		createSearchMessages(c, s)

		c.C(`A001 STORE 1:2 +X-GM-LABELS (Work)`).OK(`A001`)
		s.flush("user")

		c.C(`A002 SEARCH SUBJECT invoice X-GM-LABELS Work`).S(`* SEARCH 1`).OK(`A002`)
		c.C(`A003 SEARCH OR SUBJECT april X-GM-LABELS Work`).S(`* SEARCH 1 2 3`).OK(`A003`)
		c.C(`A004 SEARCH NOT X-GM-LABELS Work`).S(`* SEARCH 3`).OK(`A004`)

		require.Equal(t, [][]command.SearchKey{{&command.SearchKeySubject{Value: "invoice"}}}, builder.conn.searches())
	})
}

// The X-GM-LABELS commands are BAD when the extension is not offered, even with a connector that keeps labels.
func TestGmailLabelsRejectedWhenDisabled(t *testing.T) {
	runOneToOneTestWithAuth(t, defaultServerOptions(t), func(c *testConnection, _ *testSession) {
		c.C("A000 CREATE saved-messages").OK("A000")
		c.doAppend(`saved-messages`, buildRFC5322TestLiteral(`To: 1@pm.me`)).expect("OK")
		c.C(`A001 SELECT saved-messages`).OK(`A001`)

		for _, cmd := range []string{
			`STORE 1 +X-GM-LABELS ("Paperless")`,
			`STORE 1 (UNCHANGEDSINCE 1) X-GM-LABELS ()`,
			`FETCH 1 (X-GM-LABELS)`,
			`UID FETCH 1 (FLAGS X-GM-LABELS)`,
			`SEARCH X-GM-LABELS "Paperless"`,
			`SEARCH NOT X-GM-LABELS "Paperless"`,
			`SEARCH RETURN (SAVE) OR SEEN (X-GM-LABELS Paperless)`,
			`SORT (ARRIVAL) UTF-8 X-GM-LABELS Paperless`,
			`THREAD REFERENCES UTF-8 X-GM-LABELS Paperless`,
		} {
			c.Cf(`B001 %v`, cmd).BAD(`B001`)
		}

		c.C(`A002 FETCH 1 (FLAGS)`).S(`* 1 FETCH (FLAGS (\Recent))`).OK(`A002`)
	})
}

// gmailUnawareConnector does not implement connector.GmailLabelConnector: embedding the tests' Connector interface
// only promotes its methods.
type gmailUnawareConnector struct {
	Connector
}

type gmailUnawareConnectorBuilder struct{}

func (*gmailUnawareConnectorBuilder) New(usernames []string, password []byte, period time.Duration, flags, permFlags, attrs imap.FlagSet) Connector {
	return &gmailUnawareConnector{Connector: connector.NewDummy(usernames, password, period, flags, permFlags, attrs)}
}

// A server that offers the extension with a connector that does not keep labels fails the commands instead of
// answering with no labels, which NOT X-GM-LABELS would turn into every message.
func TestGmailLabelsConnectorWithoutSupport(t *testing.T) {
	runGmailLabelsTest(t, 1, func(c *testConnection, _ *testSession) {
		for _, cmd := range []string{
			`STORE 1 +X-GM-LABELS ("Paperless")`,
			`STORE 1 X-GM-LABELS ()`,
			`FETCH 1 (X-GM-LABELS)`,
			`SEARCH X-GM-LABELS "Paperless"`,
			`SEARCH NOT X-GM-LABELS "Paperless"`,
		} {
			c.Cf(`B001 %v`, cmd).Sx(`^B001 NO .*` + connector.ErrGmailLabelsNotSupported.Error())
		}
	}, withConnectorBuilder(&gmailUnawareConnectorBuilder{}))
}

// failingLookupDB makes the database lookup behind SEARCH X-GM-LABELS fail on demand.
type failingLookupDB struct {
	db.ClientInterface

	lookupErr atomic.Pointer[error]
}

func (f *failingLookupDB) New(path string, userID string) (db.Client, bool, error) {
	client, isNew, err := f.ClientInterface.New(path, userID)
	if err != nil {
		return nil, false, err
	}

	return &failingLookupClient{Client: client, parent: f}, isNew, nil
}

type failingLookupClient struct {
	db.Client

	parent *failingLookupDB
}

func (c *failingLookupClient) Read(ctx context.Context, op func(context.Context, db.ReadOnly) error) error {
	return c.Client.Read(ctx, func(ctx context.Context, read db.ReadOnly) error {
		return op(ctx, &failingLookupReadOnly{ReadOnly: read, parent: c.parent})
	})
}

type failingLookupReadOnly struct {
	db.ReadOnly

	parent *failingLookupDB
}

func (r *failingLookupReadOnly) GetMailboxIDFromRemoteID(ctx context.Context, mboxID imap.MailboxID) (imap.InternalMailboxID, error) {
	if err := r.parent.lookupErr.Load(); err != nil {
		return 0, *err
	}

	return r.ReadOnly.GetMailboxIDFromRemoteID(ctx, mboxID)
}

// A database failure fails the SEARCH. Taking it for no match would turn NOT X-GM-LABELS into every message.
func TestGmailLabelsSearchDatabaseFailure(t *testing.T) {
	database := &failingLookupDB{ClientInterface: db_impl.NewSQLiteDB()}

	runGmailLabelsTest(t, 1, func(c *testConnection, s *testSession) {
		c.C(`A002 STORE 1 +X-GM-LABELS ("Paperless")`).OK(`A002`)
		s.flush("user")

		lookupErr := errors.New("simulated database failure")
		database.lookupErr.Store(&lookupErr)

		c.C(`A003 SEARCH X-GM-LABELS "Paperless"`).NO(`A003`)
		c.C(`A004 SEARCH NOT X-GM-LABELS "Paperless"`).NO(`A004`)

		// A label whose mailbox has not reached Gluon yet is no failure: no message here has it.
		database.lookupErr.Store(&db.ErrNotFound)

		c.C(`A005 SEARCH X-GM-LABELS "Paperless"`).S(`* SEARCH`).OK(`A005`)

		database.lookupErr.Store(nil)

		c.C(`A006 SEARCH NOT X-GM-LABELS "Paperless"`).S(`* SEARCH`).OK(`A006`)
	}, withDatabase(database))
}
