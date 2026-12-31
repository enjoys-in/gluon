package tests

import (
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/ProtonMail/gluon/connector"
	"github.com/ProtonMail/gluon/imap"
	"github.com/stretchr/testify/require"
)

// The tests in this file follow the Dovecot ImapTest scripts search-header, search-addresses, atoms, copy, subscribe
// and listext.

func TestImapTestSearchHeaderEmptyStringMatchesMessagesWithTheField(t *testing.T) {
	builders := map[string]connectorBuilder{
		"gluon":     &dummyConnectorBuilder{},
		"connector": &searchConnectorBuilder{},
	}

	for name, builder := range builders {
		t.Run(name, func(t *testing.T) {
			runOneToOneTestWithAuth(t, defaultServerOptions(t, withConnectorBuilder(builder)), func(c *testConnection, _ *testSession) {
				c.doAppend(`INBOX`, buildRFC5322TestLiteral("Subject: hello beautiful world\r\n\r\nbody\r\n")).expect("OK")
				c.doAppend(`INBOX`, buildRFC5322TestLiteral("X-Extra: hello beautiful header\r\nX-Extra: another one\r\n\r\nbody\r\n")).expect("OK")
				c.C(`A001 SELECT INBOX`).OK(`A001`)

				c.C(`A002 SEARCH HEADER Subject ""`).S(`* SEARCH 1`).OK(`A002`)
				c.C(`A003 SEARCH NOT HEADER Subject ""`).S(`* SEARCH 2`).OK(`A003`)
				c.C(`A004 SEARCH HEADER X-Extra ""`).S(`* SEARCH 2`).OK(`A004`)
				c.C(`A005 SEARCH NOT HEADER X-Extra ""`).S(`* SEARCH 1`).OK(`A005`)
				c.C(`A006 SEARCH HEADER X-Extra "eautiful head"`).S(`* SEARCH 2`).OK(`A006`)
				c.C(`A007 SEARCH HEADER X-Extra another`).S(`* SEARCH 2`).OK(`A007`)
				c.C(`A008 SEARCH HEADER X-Missing ""`).S(`* SEARCH`).OK(`A008`)
			})
		})
	}
}

func TestImapTestSearchAddressIgnoresComments(t *testing.T) {
	builders := map[string]connectorBuilder{
		"gluon":     &dummyConnectorBuilder{},
		"connector": &searchConnectorBuilder{},
	}

	for name, builder := range builders {
		t.Run(name, func(t *testing.T) {
			runOneToOneTestWithAuth(t, defaultServerOptions(t, withConnectorBuilder(builder)), func(c *testConnection, _ *testSession) {
				c.doAppend(`INBOX`, buildRFC5322TestLiteral("From: <user-from (comment)@ (comment) domain.org>\r\nTo: <user-to@domain.org>\r\n\r\nbody\r\n")).expect("OK")
				c.doAppend(`INBOX`, buildRFC5322TestLiteral("From: user-from@domain.org (RealFrom)\r\nTo: groupname: groupuser1@domain.org;\r\n\r\nbody\r\n")).expect("OK")
				c.C(`A001 SELECT INBOX`).OK(`A001`)

				c.C(`A002 SEARCH FROM user-from@domain.org`).S(`* SEARCH 1 2`).OK(`A002`)
				c.C(`A003 SEARCH FROM realfrom`).S(`* SEARCH 2`).OK(`A003`)
				c.C(`A004 SEARCH TO groupuser1`).S(`* SEARCH 2`).OK(`A004`)
				c.C(`A005 SEARCH FROM other@domain.org`).S(`* SEARCH`).OK(`A005`)
				c.C(`A006 SEARCH NOT FROM user-from@domain.org`).S(`* SEARCH`).OK(`A006`)
			})
		})
	}
}

func TestImapTestAtomsAllowOpenBracket(t *testing.T) {
	runOneToOneTestWithAuth(t, defaultServerOptions(t), func(c *testConnection, _ *testSession) {
		c.C(`A001 SELECT foo[`).NO(`A001`)
		c.C("A002 SELECT !#$&'+,-.0123456789:;<=>?@^_`|[}").NO(`A002`)
		c.C("A003 LIST \"\" !#$&'+,-.0123456789:;<=>?@^_`|[}%*").OK(`A003`)
		c.C(`A004 LIST "" ~foo`).OK(`A004`)

		c.C(`A005 CREATE foo[bar]`).OK(`A005`)
		c.C(`A006 LIST "" foo[%`).S(`* LIST (\HasNoChildren \Unmarked) "/" "foo[bar]"`).OK(`A006`)
		c.C(`A007 SELECT foo[bar]`).OK(`A007`)

		// "{" is an atom-special: it only starts a literal.
		c.C(`A008 SELECT foo{`).BAD(`A008`)
		c.C(`A009 SELECT foo(`).BAD(`A009`)
	})
}

func TestImapTestCopyGivesRecentToTheSessionThatSeesTheCopies(t *testing.T) {
	runManyToOneTestWithAuth(t, defaultServerOptions(t), []int{1, 2}, func(c map[int]*testConnection, _ *testSession) {
		c[1].C(`A001 CREATE dest`).OK(`A001`)

		for i := 0; i < 4; i++ {
			c[1].doAppend(`INBOX`, buildRFC5322TestLiteral("To: 1@pm.me\r\n\r\nbody\r\n")).expect("OK")
		}

		c[1].C(`A002 SELECT INBOX`).OK(`A002`)
		c[2].C(`B001 SELECT dest`).OK(`B001`)

		c[1].C(`A003 STORE 1 FLAGS (\Seen)`).OK(`A003`)
		c[1].C(`A004 COPY 1:2 dest`).OK(`A004`)

		c[2].C(`B002 NOOP`).S(`* 2 EXISTS`, `* 2 RECENT`).OK(`B002`)
		c[2].C(`B003 FETCH 1:2 (FLAGS)`).S(
			`* 1 FETCH (FLAGS (\Recent \Seen))`,
			`* 2 FETCH (FLAGS (\Recent))`,
		).OK(`B003`)

		c[1].C(`A005 MOVE 3 dest`).OK(`A005`)
		c[2].C(`B004 NOOP`).S(`* 3 EXISTS`, `* 3 RECENT`).OK(`B004`)

		// A copy into the selected mailbox is recent in the session that made it. Gluon re-adds the message, so the
		// copy replaces the original.
		c[1].C(`A006 COPY 1 INBOX`).OK(`A006`)
		c[1].C(`A007 NOOP`).S(`* 1 EXPUNGE`, `* 3 EXISTS`).OK(`A007`)
		c[1].C(`A008 FETCH 3 (FLAGS)`).S(`* 3 FETCH (FLAGS (\Recent \Seen))`).OK(`A008`)
	})
}

func TestImapTestNewKeywordsAreAnnouncedInFlags(t *testing.T) {
	runManyToOneTestWithAuth(t, defaultServerOptions(t), []int{1, 2}, func(c map[int]*testConnection, _ *testSession) {
		c[1].C(`A001 CREATE dest`).OK(`A001`)
		c[1].doAppend(`INBOX`, buildRFC5322TestLiteral("To: 1@pm.me\r\n\r\nbody\r\n")).expect("OK")
		c[1].doAppend(`INBOX`, buildRFC5322TestLiteral("To: 2@pm.me\r\n\r\nbody\r\n")).expect("OK")

		c[1].C(`A002 SELECT INBOX`).S(
			`* FLAGS (\Deleted \Flagged \Seen)`,
			`* 2 EXISTS`,
			`* 2 RECENT`,
		).OK(`A002`)
		c[2].C(`B001 SELECT dest`).OK(`B001`)

		// The FLAGS response comes before the FETCH response that shows the new keyword. PERMANENTFLAGS does not allow
		// new keywords, so it is not repeated.
		c[1].C(`A003 STORE 1 +FLAGS ($Keyword1)`)
		requireLines(t, c[1].readUntilTagLines(`A003`),
			`* FLAGS ($Keyword1 \Deleted \Flagged \Seen)`,
			`* 1 FETCH (FLAGS ($Keyword1 \Recent))`,
		)

		// A keyword that was already announced is not announced again.
		c[1].C(`A004 STORE 2 +FLAGS ($Keyword1)`)
		requireLines(t, c[1].readUntilTagLines(`A004`), `* 2 FETCH (FLAGS ($Keyword1 \Recent))`)

		// The copies bring the keyword into the other session.
		c[1].C(`A005 COPY 1 dest`).OK(`A005`)
		c[2].C(`B002 NOOP`)
		requireLines(t, c[2].readUntilTagLines(`B002`),
			`* FLAGS ($Keyword1 \Deleted \Flagged \Seen)`,
			`* 1 EXISTS`,
			`* 1 RECENT`,
		)

		// A session that selects the mailbox gets the keywords of its messages in FLAGS.
		c[1].C(`A006 SELECT dest`).S(
			`* OK [CLOSED] Previous mailbox closed`,
			`* FLAGS ($Keyword1 \Deleted \Flagged \Seen)`,
			`* 1 EXISTS`,
			`* 0 RECENT`,
		).OK(`A006`)
	})
}

type wildcardPermanentFlagsConnectorBuilder struct{}

func (wildcardPermanentFlagsConnectorBuilder) New(usernames []string, password []byte, period time.Duration, flags, permFlags, attrs imap.FlagSet) Connector {
	return connector.NewDummy(usernames, password, period, flags, permFlags.Add(`\*`), attrs)
}

func TestImapTestNewKeywordsAreAnnouncedInPermanentFlags(t *testing.T) {
	runOneToOneTestWithAuth(t, defaultServerOptions(t, withConnectorBuilder(wildcardPermanentFlagsConnectorBuilder{})), func(c *testConnection, _ *testSession) {
		c.doAppend(`INBOX`, buildRFC5322TestLiteral("To: 1@pm.me\r\n\r\nbody\r\n"), `$Old`).expect("OK")

		c.C(`A001 SELECT INBOX`)
		requireLines(t, c.readUntilTagLines(`A001`),
			`* FLAGS ($Old \Deleted \Flagged \Seen)`,
			`* OK [PERMANENTFLAGS ($Old \* \Deleted \Flagged \Seen)] Flags permitted`,
		)

		c.C(`A002 STORE 1 +FLAGS ($New)`)
		requireLines(t, c.readUntilTagLines(`A002`),
			`* FLAGS ($New $Old \Deleted \Flagged \Seen)`,
			`* OK [PERMANENTFLAGS ($New $Old \* \Deleted \Flagged \Seen)] Flags permitted`,
			`* 1 FETCH (FLAGS ($New $Old \Recent))`,
		)
	})
}

func TestImapTestLsubReturnsUnsubscribedSuperiorAsNoselect(t *testing.T) {
	runOneToOneTestWithAuth(t, defaultServerOptions(t), func(c *testConnection, _ *testSession) {
		c.C(`A001 CREATE a/b/c`).OK(`A001`)
		c.C(`A002 CREATE a/d`).OK(`A002`)
		c.C(`A003 UNSUBSCRIBE a`).OK(`A003`)
		c.C(`A004 UNSUBSCRIBE a/b`).OK(`A004`)
		c.C(`A005 UNSUBSCRIBE a/d`).OK(`A005`)

		c.C(`A006 LSUB "" a/%`).S(`* LSUB (\Noselect) "/" "a/b"`).OK(`A006`)
		c.C(`A007 LSUB "" a/*`).S(`* LSUB (\Unmarked) "/" "a/b/c"`).OK(`A007`)

		c.C(`A008 UNSUBSCRIBE a/b/c`).OK(`A008`)
		c.C(`A009 LSUB "" a/%`).OK(`A009`)
	})
}

func TestImapTestRecursiveMatchChildInfoNeedsAChildOutsideThePattern(t *testing.T) {
	runOneToOneTestWithAuth(t, defaultServerOptions(t), func(c *testConnection, _ *testSession) {
		c.C(`A001 CREATE m/test7/test7`).OK(`A001`)
		c.C(`A002 CREATE m/test8/test8`).OK(`A002`)
		c.C(`A003 CREATE m/test8/test9`).OK(`A003`)

		for _, name := range []string{"m", "m/test7", "m/test8"} {
			c.Cf(`A004 UNSUBSCRIBE %v`, name).OK(`A004`)
		}

		// m/test7/test7 matches the pattern itself, so m/test7 is not returned.
		c.C(`A005 LIST (SUBSCRIBED RECURSIVEMATCH) "" m*test7`).S(
			`* LIST (\HasNoChildren \Subscribed \Unmarked) "/" "m/test7/test7"`,
		).OK(`A005`)

		// m/test8/test9 does not match the pattern, so m/test8 is returned with CHILDINFO.
		c.C(`A006 LIST (SUBSCRIBED RECURSIVEMATCH) "" m*test8`).S(
			`* LIST (\HasChildren \Unmarked) "/" "m/test8" ("CHILDINFO" ("SUBSCRIBED"))`,
			`* LIST (\HasNoChildren \Subscribed \Unmarked) "/" "m/test8/test8"`,
		).OK(`A006`)

		c.C(`A007 LIST (SUBSCRIBED RECURSIVEMATCH) "" (m/test8 m/test8/test8 m/test8/test9)`).S(
			`* LIST (\HasNoChildren \Subscribed \Unmarked) "/" "m/test8/test8"`,
			`* LIST (\HasNoChildren \Subscribed \Unmarked) "/" "m/test8/test9"`,
		).OK(`A007`)
	})
}

var okWithoutText = regexp.MustCompile(`^\* OK \[[^\]]*\]\r?\n?$`)

func TestImapTestUntaggedOKHasText(t *testing.T) {
	runOneToOneTestWithAuth(t, defaultServerOptions(t), func(c *testConnection, _ *testSession) {
		c.C(`A001 CREATE dest`).OK(`A001`)
		c.doAppend(`INBOX`, buildRFC5322TestLiteral("To: 1@pm.me\r\n\r\nbody\r\n")).expect("OK")
		c.doAppend(`INBOX`, buildRFC5322TestLiteral("To: 2@pm.me\r\n\r\nbody\r\n"), `\Seen`).expect("OK")

		c.C(`A002 EXAMINE INBOX`)
		examine := c.readUntilTagLines(`A002`)
		require.Contains(t, examine, `* OK [UNSEEN 1] Unseen messages`)
		require.Contains(t, examine, `* OK [UIDNEXT 3] Predicted next UID`)
		requireNoBareOK(t, examine)

		c.C(`A003 SELECT INBOX`).OK(`A003`)
		c.C(`A004 MOVE 1 dest`)
		move := c.readUntilTagLines(`A004`)
		require.Regexp(t, `^\* OK \[COPYUID \d+ 1 1\] \S`, move[0])
		requireNoBareOK(t, move)
	})
}

func TestImapTestDummyDropsUpdatesOfADeletedMailbox(t *testing.T) {
	runOneToOneTestWithAuth(t, defaultServerOptions(t), func(c *testConnection, s *testSession) {
		c.C(`A001 CREATE box`).OK(`A001`)
		c.doAppend(`box`, buildRFC5322TestLiteral("To: 1@pm.me\r\n\r\nbody\r\n")).expect("OK")
		c.C(`A002 RENAME box box2`).OK(`A002`)
		c.C(`A003 DELETE box2`).OK(`A003`)
		c.C(`A004 CREATE box2`).OK(`A004`)
		c.doAppend(`box2`, buildRFC5322TestLiteral("To: 2@pm.me\r\n\r\nbody\r\n")).expect("OK")
		c.C(`A005 CREATE box3`).OK(`A005`)
		c.C(`A006 DELETE box3`).OK(`A006`)
		c.C(`A007 CREATE box3`).OK(`A007`)

		// Before, the replayed MailboxCreated of the deleted mailbox clashed with the new one of the same name and the
		// dummy connector panicked.
		s.flush("user")

		c.C(`A008 LIST "" box*`).S(
			`* LIST (\HasNoChildren \Marked) "/" "box2"`,
			`* LIST (\HasNoChildren \Unmarked) "/" "box3"`,
		).OK(`A008`)
		c.C(`A009 STATUS box2 (MESSAGES)`).S(`* STATUS "box2" (MESSAGES 1)`).OK(`A009`)
	})
}

// readUntilTagLines returns the untagged responses of the command without line endings, requiring a tagged OK.
func (s *testConnection) readUntilTagLines(tag string) []string {
	s.tb.Helper()

	untagged, tagged := s.readUntilTag(tag)
	require.Contains(s.tb, tagged, tag+" OK")

	lines := make([]string, 0, len(untagged))
	for _, line := range untagged {
		lines = append(lines, strings.TrimRight(line, "\r\n"))
	}

	return lines
}

// requireLines requires that the lines contain the wanted ones in the given order.
func requireLines(t *testing.T, lines []string, want ...string) {
	t.Helper()

	last := -1

	for _, line := range want {
		idx := slices.Index(lines, line)
		require.Greater(t, idx, last, "want %q after the previous lines in %q", line, lines)

		last = idx
	}
}

func requireNoBareOK(t *testing.T, lines []string) {
	t.Helper()

	for _, line := range lines {
		require.False(t, okWithoutText.MatchString(line), "untagged OK without text: %q", line)
	}
}
