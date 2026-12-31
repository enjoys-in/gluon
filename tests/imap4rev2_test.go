package tests

import (
	"testing"

	"github.com/ProtonMail/gluon/imap"
	"github.com/ProtonMail/gluon/internal/unleash"
	"github.com/stretchr/testify/require"
)

func TestIMAP4rev2Enable(t *testing.T) {
	runOneToOneTestWithAuth(t, defaultServerOptions(t), func(c *testConnection, _ *testSession) {
		c.C(`A001 CAPABILITY`).Sx(`^\* CAPABILITY .*IMAP4rev1 IMAP4rev2 `).OK(`A001`)

		c.C(`A002 ENABLE IMAP4rev2`).S(`* ENABLED IMAP4rev2`).OK(`A002`)
		c.C(`A003 ENABLE imap4rev2 UTF8=ACCEPT`).S(`* ENABLED UTF8=ACCEPT`).OK(`A003`)
		c.C(`A004 ENABLE IMAP4rev2`).S(`* ENABLED`).OK(`A004`)

		// ENABLE does not change the capabilities (RFC 9051 section 6.3.1).
		c.C(`A005 CAPABILITY`).Sx(`^\* CAPABILITY .*IMAP4rev1 IMAP4rev2 `).OK(`A005`)
	})
}

func TestIMAP4rev2Select(t *testing.T) {
	runOneToOneTestWithAuth(t, defaultServerOptions(t, withUIDValidityGenerator(imap.NewFixedUIDValidityGenerator(imap.UID(1)))), func(c *testConnection, _ *testSession) {
		c.C(`A001 CREATE Archive`).OK(`A001`)

		c.doAppend(`INBOX`, buildRFC5322TestLiteral(`To: 1@pm.me`), `\Seen`).expect("OK")
		c.doAppend(`INBOX`, buildRFC5322TestLiteral(`To: 2@pm.me`)).expect("OK")

		c.C(`A002 ENABLE IMAP4rev2`).S(`* ENABLED IMAP4rev2`).OK(`A002`)

		// No RECENT and no UNSEEN, and a LIST response for the mailbox.
		c.C(`A003 SELECT INBOX`)
		c.S(`* FLAGS (\Deleted \Flagged \Seen)`,
			`* 2 EXISTS`,
			`* OK [PERMANENTFLAGS (\Deleted \Flagged \Seen)] Flags permitted`,
			`* OK [UIDNEXT 3] Predicted next UID`,
			`* OK [UIDVALIDITY 1] UIDs valid`,
			`* OK [MAILBOXID (0)] Mailbox ID`,
			`* LIST (\HasNoChildren \Subscribed \Unmarked) "/" "INBOX"`)
		c.S(`A003 OK [READ-WRITE] SELECT`)

		// Switching to another mailbox closes the previous one.
		c.C(`A004 EXAMINE Archive`)
		c.S(`* OK [CLOSED] Previous mailbox closed`,
			`* FLAGS (\Deleted \Flagged \Seen)`,
			`* 0 EXISTS`,
			`* OK [PERMANENTFLAGS (\Deleted \Flagged \Seen)] Flags permitted`,
			`* OK [UIDNEXT 1] Predicted next UID`,
			`* OK [UIDVALIDITY 1] UIDs valid`)
		c.Sx(`^\* OK \[MAILBOXID \([\w-]+\)\] Mailbox ID`)
		c.S(`* LIST (\HasNoChildren \Subscribed \Unmarked) "/" "Archive"`)
		c.S(`A004 OK [READ-ONLY] EXAMINE`)

		c.C(`A005 SELECT inbox`)
		c.Sxe(`^\* LIST \(.*\) "/" "INBOX"`)
		c.OK(`A005`)
	})
}

func TestIMAP4rev2SelectClosedWithoutCondStore(t *testing.T) {
	flags := map[string]bool{unleash.CapabilityKillSwitchMap["CONDSTORE"]: true}

	runOneToOneTestWithAuth(t, defaultServerOptions(t, withFeatureFlagProvider(unleash.NewMockFeatureFlagValueProvider(flags))), func(c *testConnection, _ *testSession) {
		c.C(`A001 SELECT INBOX`).OK(`A001`)
		c.C(`A002 SELECT INBOX`)
		require.NotContains(t, c.readUntilTagLines(`A002`), `* OK [CLOSED] Previous mailbox closed`)

		c.C(`A003 ENABLE IMAP4rev2`).S(`* ENABLED IMAP4rev2`).OK(`A003`)
		c.C(`A004 SELECT INBOX`)
		require.Contains(t, c.readUntilTagLines(`A004`), `* OK [CLOSED] Previous mailbox closed`)
	})
}

func TestIMAP4rev2NoRecent(t *testing.T) {
	runManyToOneTestWithAuth(t, defaultServerOptions(t), []int{1, 2, 3}, func(c map[int]*testConnection, _ *testSession) {
		c[1].doAppend(`INBOX`, buildRFC5322TestLiteral(`To: 1@pm.me`)).expect("OK")

		c[1].C(`A001 ENABLE IMAP4rev2`).S(`* ENABLED IMAP4rev2`).OK(`A001`)
		c[1].C(`A002 SELECT INBOX`)
		lines := c[1].readUntilTagLines(`A002`)
		require.NotContains(t, lines, `* 1 RECENT`)
		require.NotContains(t, lines, `* 0 RECENT`)

		c[1].C(`A003 FETCH 1 (FLAGS)`).S(`* 1 FETCH (FLAGS ())`).OK(`A003`)

		// A new message: EXISTS without RECENT, and its flags without \Recent.
		c[2].doAppend(`INBOX`, buildRFC5322TestLiteral(`To: 2@pm.me`)).expect("OK")
		c[1].C(`A004 NOOP`)
		require.Equal(t, []string{`* 2 EXISTS`}, c[1].readUntilTagLines(`A004`))
		c[1].C(`A005 FETCH 2 (FLAGS)`).S(`* 2 FETCH (FLAGS ())`).OK(`A005`)
		c[1].C(`A006 STATUS INBOX (RECENT)`).Sx(`^\* STATUS "INBOX" \(RECENT \d+\)`).OK(`A006`)

		// Unsolicited FETCH responses carry the UID.
		c[2].C(`B001 SELECT INBOX`).OK(`B001`)
		c[2].C(`B002 STORE 1 +FLAGS (\Flagged)`).S(`* 1 FETCH (FLAGS (\Flagged))`).OK(`B002`)
		c[1].C(`A007 NOOP`)
		require.Equal(t, []string{`* 1 FETCH (FLAGS (\Flagged) UID 1)`}, c[1].readUntilTagLines(`A007`))

		// A session without IMAP4rev2 still gets RECENT and \Recent.
		c[3].doAppend(`INBOX`, buildRFC5322TestLiteral(`To: 3@pm.me`)).expect("OK")
		c[3].C(`C001 SELECT INBOX`)
		require.Contains(t, c[3].readUntilTagLines(`C001`), `* 1 RECENT`)
		c[3].C(`C002 FETCH 3 (FLAGS)`).S(`* 3 FETCH (FLAGS (\Recent))`).OK(`C002`)
	})
}

func TestIMAP4rev2SearchAnswersESearch(t *testing.T) {
	runOneToOneTestWithAuth(t, defaultServerOptions(t), func(c *testConnection, _ *testSession) {
		for range 3 {
			c.doAppend(`INBOX`, buildRFC5322TestLiteral(`To: 1@pm.me`)).expect("OK")
		}

		c.C(`A001 ENABLE IMAP4rev2`).S(`* ENABLED IMAP4rev2`).OK(`A001`)
		c.C(`A002 SELECT INBOX`).OK(`A002`)

		c.C(`A003 SEARCH ALL`).S(`* ESEARCH (TAG "A003") ALL 1:3`).OK(`A003`)
		c.C(`A004 UID SEARCH 2:3`).S(`* ESEARCH (TAG "A004") UID ALL 2:3`).OK(`A004`)
		c.C(`A005 SEARCH DELETED`).S(`* ESEARCH (TAG "A005")`).OK(`A005`)
		c.C(`A006 SEARCH RETURN () ALL`).S(`* ESEARCH (TAG "A006") ALL 1:3`).OK(`A006`)
		c.C(`A007 SEARCH RETURN (COUNT) ALL`).S(`* ESEARCH (TAG "A007") COUNT 3`).OK(`A007`)
		c.C(`A008 SEARCH CHARSET UTF-8 TO "1@pm.me"`).S(`* ESEARCH (TAG "A008") ALL 1:3`).OK(`A008`)

		// SAVE on its own still sends nothing.
		c.C(`A009 SEARCH RETURN (SAVE) 2`).OK(`A009`)
		c.C(`A010 SEARCH $`).S(`* ESEARCH (TAG "A010") ALL 2`).OK(`A010`)

		// The keys IMAP4rev2 dropped are still accepted.
		c.C(`A011 SEARCH OLD`).S(`* ESEARCH (TAG "A011")`).OK(`A011`)
		c.C(`A012 SEARCH RECENT`).S(`* ESEARCH (TAG "A012") ALL 1:3`).OK(`A012`)
		c.C(`A013 SEARCH NEW`).S(`* ESEARCH (TAG "A013") ALL 1:3`).OK(`A013`)
	})
}

func TestIMAP4rev2StatusDeleted(t *testing.T) {
	runOneToOneTestWithAuth(t, defaultServerOptions(t), func(c *testConnection, _ *testSession) {
		c.C(`A001 CREATE Archive`).OK(`A001`)

		for range 3 {
			c.doAppend(`Archive`, buildRFC5322TestLiteral(`To: 1@pm.me`)).expect("OK")
		}

		c.doAppend(`Archive`, buildRFC5322TestLiteral(`To: 1@pm.me`), `\Deleted`).expect("OK")
		c.doAppend(`Archive`, buildRFC5322TestLiteral(`To: 1@pm.me`), `\Deleted`, `\Seen`).expect("OK")

		c.C(`A002 ENABLE IMAP4rev2`).S(`* ENABLED IMAP4rev2`).OK(`A002`)

		c.C(`A003 STATUS Archive (MESSAGES DELETED UNSEEN)`).S(`* STATUS "Archive" (MESSAGES 5 DELETED 2 UNSEEN 4)`).OK(`A003`)

		c.C(`A004 LIST "" "Archive" RETURN (STATUS (DELETED))`)
		c.S(`* LIST (\HasNoChildren \Marked) "/" "Archive"`, `* STATUS "Archive" (DELETED 2)`)
		c.OK(`A004`)

		// The selected mailbox is counted from what the session knows.
		c.C(`A005 SELECT Archive`).OK(`A005`)
		c.C(`A006 STORE 1 +FLAGS (\Deleted)`).OK(`A006`)
		c.C(`A007 STATUS Archive (DELETED)`).S(`* STATUS "Archive" (DELETED 3)`).OK(`A007`)
	})
}

// STATUS DELETED does not need IMAP4rev2 to be enabled.
func TestStatusDeletedWithoutIMAP4rev2(t *testing.T) {
	runOneToOneTestWithAuth(t, defaultServerOptions(t), func(c *testConnection, _ *testSession) {
		c.doAppend(`INBOX`, buildRFC5322TestLiteral(`To: 1@pm.me`), `\Deleted`).expect("OK")
		c.doAppend(`INBOX`, buildRFC5322TestLiteral(`To: 1@pm.me`)).expect("OK")

		c.C(`A001 STATUS INBOX (MESSAGES RECENT DELETED)`).S(`* STATUS "INBOX" (MESSAGES 2 RECENT 2 DELETED 1)`).OK(`A001`)
	})
}

func TestIMAP4rev2MailboxNamesAreUTF8(t *testing.T) {
	runManyToOneTestWithAuth(t, defaultServerOptions(t), []int{1, 2}, func(c map[int]*testConnection, _ *testSession) {
		c[1].C(`A001 ENABLE IMAP4rev2`).S(`* ENABLED IMAP4rev2`).OK(`A001`)

		c[1].C(`A002 CREATE "Größe"`).OK(`A002`)
		c[1].C(`A003 LIST "" "G*"`).S(`* LIST (\HasNoChildren \Unmarked) "/" "Größe"`).OK(`A003`)
		c[1].C(`A004 SELECT "Größe"`).Sxe(`^\* LIST \(.*\) "/" "Größe"`).OK(`A004`)

		// An ampersand is a plain character.
		c[1].C(`A005 CREATE "R&D"`).OK(`A005`)
		c[1].C(`A006 LIST "" "R*"`).S(`* LIST (\HasNoChildren \Unmarked) "/" "R&D"`).OK(`A006`)

		// A name that is not in Normalization Form C cannot be created.
		c[1].C("A007 CREATE \"Gro\u0308sse\"").NO(`A007`, `CANNOT`)
		c[1].C("A008 RENAME \"Größe\" \"Gro\u0308sse\"").NO(`A008`, `CANNOT`)

		// A session without IMAP4rev2 still reads and writes modified UTF-7.
		c[2].C(`B001 LIST "" "G*"`).S(`* LIST (\HasNoChildren \Unmarked) "/" "Gr&APYA3w-e"`).OK(`B001`)
		c[2].C(`B002 LIST "" "R*"`).S(`* LIST (\HasNoChildren \Unmarked) "/" "R&-D"`).OK(`B002`)

		// A name such a session created stays usable.
		c[2].C(`B003 CREATE "Gro&Awg-sse"`).OK(`B003`)
		c[1].C("A009 SELECT \"Gro\u0308sse\"").OK(`A009`)
	})
}

func TestIMAP4rev2ResponseCodes(t *testing.T) {
	runManyToOneTestWithAuth(t, defaultServerOptions(t), []int{1, 2}, func(c map[int]*testConnection, _ *testSession) {
		c[1].C(`A001 ENABLE IMAP4rev2`).S(`* ENABLED IMAP4rev2`).OK(`A001`)
		c[1].C(`A002 CREATE Archive`).OK(`A002`)

		c[1].C(`A003 CREATE Archive`).NO(`A003`, `ALREADYEXISTS`)
		c[1].C(`A004 CREATE INBOX`).NO(`A004`, `ALREADYEXISTS`)
		c[1].C(`A005 RENAME Archive INBOX`).NO(`A005`)
		c[1].C(`A006 SELECT Missing`).NO(`A006`, `NONEXISTENT`)
		c[1].C(`A007 DELETE Missing`).NO(`A007`, `NONEXISTENT`)
		c[1].C(`A008 STATUS Missing (MESSAGES)`).NO(`A008`, `NONEXISTENT`)
		c[1].C(`A009 DELETE INBOX`).NO(`A009`, `CANNOT`)
		c[1].C(`A010 CREATE /Archive`).NO(`A010`, `CANNOT`)
		c[1].C(`A011 SELECT INBOX`).OK(`A011`)
		c[1].C(`A012 COPY 1:* Missing`).NO(`A012`, `TRYCREATE`)

		// A session without IMAP4rev2 gets the same answers without the codes.
		c[2].C(`B001 CREATE Archive`).Sx(`^B001 NO [^\[]`)
		c[2].C(`B002 SELECT Missing`).Sx(`^B002 NO [^\[]`)
		c[2].C(`B003 DELETE INBOX`).Sx(`^B003 NO [^\[]`)
	})
}

func TestIMAP4rev2List(t *testing.T) {
	runOneToOneTestWithAuth(t, defaultServerOptions(t), func(c *testConnection, _ *testSession) {
		c.C(`A001 ENABLE IMAP4rev2`).S(`* ENABLED IMAP4rev2`).OK(`A001`)
		c.C(`A002 CREATE Fruit/Peach`).OK(`A002`)
		c.C(`A003 SUBSCRIBE Fruit/Peach`).OK(`A003`)
		c.C(`A004 DELETE Fruit/Peach`).OK(`A004`)

		c.C(`A005 LIST (SUBSCRIBED) "" "Fruit/*"`).S(`* LIST (\HasNoChildren \NonExistent \Subscribed) "/" "Fruit/Peach"`).OK(`A005`)
		c.C(`A006 LIST "" "Fruit" RETURN (SUBSCRIBED CHILDREN)`).S(`* LIST (\HasNoChildren \Subscribed \Unmarked) "/" "Fruit"`).OK(`A006`)

		// LSUB is deprecated but still accepted.
		c.C(`A007 LSUB "" "Fruit/*"`).S(`* LSUB (\Noselect) "/" "Fruit/Peach"`).OK(`A007`)
	})
}

func TestIMAP4rev2DeprecatedCommandsStillWork(t *testing.T) {
	runOneToOneTestWithAuth(t, defaultServerOptions(t), func(c *testConnection, _ *testSession) {
		c.doAppend(`INBOX`, buildRFC5322TestLiteral("Subject: rev2\r\n\r\nbody")).expect("OK")

		c.C(`A001 ENABLE IMAP4rev2`).S(`* ENABLED IMAP4rev2`).OK(`A001`)
		c.C(`A002 SELECT INBOX`).OK(`A002`)
		c.C(`A003 CHECK`).OK(`A003`)
		c.C(`A004 FETCH 1 (RFC822.SIZE RFC822.HEADER)`).Sxe(`^\* 1 FETCH \(RFC822\.SIZE \d+ RFC822\.HEADER \{\d+\}`).OK(`A004`)
		c.C(`A005 FETCH 1 (BINARY.SIZE[1] BINARY.PEEK[1])`).Sxe(`^\* 1 FETCH \(BINARY\.SIZE\[1\] \d+ BINARY\[1\] `).OK(`A005`)
	})
}

func TestIMAP4rev2NotEnabledIsUnchanged(t *testing.T) {
	runOneToOneTestWithAuth(t, defaultServerOptions(t), func(c *testConnection, _ *testSession) {
		c.doAppend(`INBOX`, buildRFC5322TestLiteral(`To: 1@pm.me`)).expect("OK")

		c.C(`A001 SELECT INBOX`)
		lines := c.readUntilTagLines(`A001`)
		require.Contains(t, lines, `* 1 RECENT`)
		require.Contains(t, lines, `* OK [UNSEEN 1] Unseen messages`)

		for _, line := range lines {
			require.NotRegexp(t, `^\* LIST `, line)
		}

		c.C(`A002 SEARCH ALL`).S(`* SEARCH 1`).OK(`A002`)
		c.C(`A003 FETCH 1 (FLAGS)`).S(`* 1 FETCH (FLAGS (\Recent))`).OK(`A003`)
		c.C(`A004 CREATE "Gr&APYA3w-e"`).OK(`A004`)
		c.C(`A005 LIST "" "G*"`).S(`* LIST (\HasNoChildren \Unmarked) "/" "Gr&APYA3w-e"`).OK(`A005`)
		c.C(`A006 CREATE Archive`).OK(`A006`)
		c.C(`A007 CREATE Archive`).Sx(`^A007 NO [^\[]`)
	})
}

func TestIMAP4rev2EndsWithUnauthenticate(t *testing.T) {
	runOneToOneTestWithAuth(t, defaultServerOptions(t), func(c *testConnection, s *testSession) {
		c.doAppend(`INBOX`, buildRFC5322TestLiteral(`To: 1@pm.me`)).expect("OK")

		c.C(`A001 ENABLE IMAP4rev2`).S(`* ENABLED IMAP4rev2`).OK(`A001`)
		c.C(`A002 UNAUTHENTICATE`).OK(`A002`)
		c.Login(s.options.defaultUsername(), s.options.defaultPassword())
		c.C(`A003 SELECT INBOX`).OK(`A003`)
		c.C(`A004 SEARCH ALL`).S(`* SEARCH 1`).OK(`A004`)
	})
}
