package tests

import (
	"testing"
	"time"
)

type notifyLimitOption struct {
	limit int
}

func (opt notifyLimitOption) apply(options *serverOptions) {
	options.notifyLimit = opt.limit
}

// notifyStatus matches the STATUS response NOTIFY sends for a mailbox, whatever its UIDVALIDITY.
func notifyStatus(name, messages, uidNext, unseen string) string {
	return `^\* STATUS "` + name + `" \(MESSAGES ` + messages + ` UIDNEXT ` + uidNext + ` UIDVALIDITY \d+ UNSEEN ` + unseen + `\)\r\n`
}

func TestNotifyCapability(t *testing.T) {
	runOneToOneTestWithAuth(t, defaultServerOptions(t), func(c *testConnection, _ *testSession) {
		c.C(`A001 CAPABILITY`)
		c.Sxe(`^\* CAPABILITY .* NAMESPACE NOTIFY OBJECTID `)
		c.OK(`A001`)
	})
}

func TestNotifyStatusOfOtherMailboxes(t *testing.T) {
	runManyToOneTestWithAuth(t, defaultServerOptions(t), []int{1, 2}, func(c map[int]*testConnection, _ *testSession) {
		c[1].C(`A001 CREATE Work`).OK(`A001`)
		c[1].C(`A002 CREATE Lists/Dev`).OK(`A002`)

		c[1].C(`A003 NOTIFY SET STATUS (PERSONAL (MessageNew MessageExpunge))`)
		c[1].Sx(
			notifyStatus("INBOX", "0", "1", "0"),
			notifyStatus("Lists", "0", "1", "0"),
			notifyStatus("Lists/Dev", "0", "1", "0"),
			notifyStatus("Work", "0", "1", "0"),
		)
		c[1].S(`A003 OK NOTIFY`)

		// Changes of another session arrive between commands, one STATUS per mailbox.
		c[2].doAppend(`Work`, buildRFC5322TestLiteral(`To: 1@pm.me`)).expect("OK")
		c[1].Sx(notifyStatus("Work", "1", "2", "1"))

		c[2].C(`B001 SELECT Work`).OK(`B001`)
		c[2].C(`B002 COPY 1 INBOX`).OK(`B002`)
		c[1].Sx(notifyStatus("INBOX", "1", "2", "1"))

		// FlagChange was not asked for.
		c[2].C(`B003 STORE 1 +FLAGS (\Seen)`).OK(`B003`)
		c[1].C(`A004 NOOP`).Sx(`^A004 OK`)

		c[2].C(`B004 STORE 1 +FLAGS (\Deleted)`).OK(`B004`)
		c[2].C(`B005 EXPUNGE`).OK(`B005`)
		c[1].Sx(notifyStatus("Work", "0", "2", "0"))

		// The client's own changes are not reported.
		c[1].doAppend(`Work`, buildRFC5322TestLiteral(`To: 2@pm.me`), `\Seen`).expect("OK")
		c[1].C(`A006 NOOP`).Sx(`^A006 OK`)

		c[1].C(`A007 NOTIFY NONE`).S(`A007 OK NOTIFY`)
		c[2].doAppend(`Work`, buildRFC5322TestLiteral(`To: 3@pm.me`)).expect("OK")
		c[1].C(`A008 NOOP`).Sx(`^A008 OK`)
	})
}

func TestNotifyFlagChangeAndSubtree(t *testing.T) {
	runManyToOneTestWithAuth(t, defaultServerOptions(t), []int{1, 2}, func(c map[int]*testConnection, s *testSession) {
		devID := s.mailboxCreated("user", []string{"Lists", "Dev"})
		workID := s.mailboxCreated("user", []string{"Work"})

		c[1].C(`A001 NOTIFY SET (SUBTREE Lists (MessageNew MessageExpunge FlagChange))`).S(`A001 OK NOTIFY`)

		// Changes from the connector.
		messageID := s.messageCreated("user", devID, []byte(buildRFC5322TestLiteral("To: 1@pm.me")), time.Now())
		c[1].Sx(notifyStatus("Lists/Dev", "1", "2", "1"))

		s.messageSeen("user", messageID, true)
		c[1].Sx(notifyStatus("Lists/Dev", "1", "2", "0"))

		// A mailbox outside the subtree.
		s.messageCreated("user", workID, []byte(buildRFC5322TestLiteral("To: 2@pm.me")), time.Now())
		c[1].C(`A002 NOOP`).Sx(`^A002 OK`)

		// A STORE of another session in a mailbox with the message.
		c[2].C(`B001 SELECT Lists/Dev`).OK(`B001`)
		c[2].C(`B002 STORE 1 -FLAGS (\Seen)`).OK(`B002`)
		c[1].Sx(notifyStatus("Lists/Dev", "1", "2", "1"))

		s.messageDeleted("user", messageID)
		c[1].Sx(notifyStatus("Lists/Dev", "0", "2", "0"))
	})
}

func TestNotifySelectedBetweenCommands(t *testing.T) {
	runManyToOneTestWithAuth(t, defaultServerOptions(t), []int{1, 2}, func(c map[int]*testConnection, _ *testSession) {
		c[1].C(`A001 SELECT INBOX`).OK(`A001`)
		c[1].C(`A002 NOTIFY SET (SELECTED (MessageNew (UID FLAGS) MessageExpunge FlagChange))`).S(`A002 OK NOTIFY`)

		c[2].doAppend(`INBOX`, buildRFC5322TestLiteral(`To: 1@pm.me`)).expect("OK")
		c[1].S(`* 1 EXISTS`, `* 1 RECENT`)
		c[1].S(`* 1 FETCH (UID 1 FLAGS (\Recent))`)

		c[2].C(`B001 SELECT INBOX`).OK(`B001`)
		c[2].C(`B002 STORE 1 +FLAGS (\Flagged)`).OK(`B002`)
		c[1].S(`* 1 FETCH (FLAGS (\Flagged \Recent) UID 1)`)

		c[2].C(`B003 STORE 1 +FLAGS (\Deleted)`).OK(`B003`)
		c[1].S(`* 1 FETCH (FLAGS (\Deleted \Flagged \Recent) UID 1)`)

		c[2].C(`B004 EXPUNGE`).OK(`B004`)
		c[1].S(`* 1 EXPUNGE`)

		// The client's own APPEND gets no FETCH.
		own := c[1].doAppend(`INBOX`, buildRFC5322TestLiteral(`To: 2@pm.me`))
		c[1].S(`* 1 EXISTS`, `* 1 RECENT`)
		own.expect("OK")
		c[1].C(`A004 NOOP`).Sx(`^A004 OK`)
	})
}

func TestNotifySelectedWithoutFlagChange(t *testing.T) {
	runManyToOneTestWithAuth(t, defaultServerOptions(t), []int{1, 2}, func(c map[int]*testConnection, _ *testSession) {
		c[2].doAppend(`INBOX`, buildRFC5322TestLiteral(`To: 1@pm.me`)).expect("OK")

		c[1].C(`A001 SELECT INBOX`).OK(`A001`)
		c[1].C(`A002 NOTIFY SET (SELECTED (MessageNew MessageExpunge))`).S(`A002 OK NOTIFY`)

		c[2].C(`B001 SELECT INBOX`).OK(`B001`)
		c[2].C(`B002 STORE 1 +FLAGS (\Flagged)`).OK(`B002`)
		c[2].doAppend(`INBOX`, buildRFC5322TestLiteral(`To: 2@pm.me`)).expect("OK")

		// The new message is announced right away, the flag change at the end of the next command.
		c[1].S(`* 2 EXISTS`, `* 1 RECENT`)
		c[1].C(`A003 NOOP`).S(`* 1 FETCH (FLAGS (\Flagged \Recent) UID 1)`).Sx(`^A003 OK`)
	})
}

func TestNotifySelectedDelayed(t *testing.T) {
	runManyToOneTestWithAuth(t, defaultServerOptions(t), []int{1, 2}, func(c map[int]*testConnection, _ *testSession) {
		c[2].doAppend(`INBOX`, buildRFC5322TestLiteral(`To: 1@pm.me`)).expect("OK")

		c[1].C(`A001 SELECT INBOX`).OK(`A001`)
		c[1].C(`A002 NOTIFY SET (SELECTED-DELAYED (MessageNew MessageExpunge))`).S(`A002 OK NOTIFY`)

		c[2].C(`B001 SELECT INBOX`).OK(`B001`)
		c[2].C(`B002 STORE 1 +FLAGS (\Deleted)`).OK(`B002`)
		c[2].C(`B003 EXPUNGE`).OK(`B003`)
		c[2].doAppend(`INBOX`, buildRFC5322TestLiteral(`To: 2@pm.me`)).expect("OK")

		// The new message comes right away, the expunge waits for a command that may send it.
		c[1].S(`* 2 EXISTS`, `* 1 RECENT`)
		c[1].C(`A003 FETCH 1 (UID)`).S(`* 1 FETCH (UID 1)`, `* 1 FETCH (FLAGS (\Deleted \Recent) UID 1)`).Sx(`^A003 OK`)
		c[1].C(`A004 NOOP`).S(`* 1 EXPUNGE`).Sx(`^A004 OK`)
	})
}

func TestNotifyDuringIdle(t *testing.T) {
	runManyToOneTestWithAuth(t, defaultServerOptions(t), []int{1, 2}, func(c map[int]*testConnection, _ *testSession) {
		c[1].C(`A001 CREATE Work`).OK(`A001`)
		c[1].C(`A002 SELECT INBOX`).OK(`A002`)
		c[1].C(`A003 NOTIFY SET (SELECTED (MessageNew (UID) MessageExpunge)) (MAILBOXES Work (MessageNew MessageExpunge))`).S(`A003 OK NOTIFY`)

		c[1].C(`A004 IDLE`).S(`+ Ready`)

		c[2].doAppend(`Work`, buildRFC5322TestLiteral(`To: 1@pm.me`)).expect("OK")
		c[1].Sx(notifyStatus("Work", "1", "2", "1"))

		c[2].doAppend(`INBOX`, buildRFC5322TestLiteral(`To: 2@pm.me`)).expect("OK")
		c[1].S(`* 1 EXISTS`, `* 1 RECENT`, `* 1 FETCH (UID 1)`)

		c[1].C(`DONE`).OK(`A004`)
	})
}

func TestNotifyIdleWithoutSelected(t *testing.T) {
	runManyToOneTestWithAuth(t, defaultServerOptions(t), []int{1, 2}, func(c map[int]*testConnection, _ *testSession) {
		c[1].C(`A001 SELECT INBOX`).OK(`A001`)
		c[1].C(`A002 NOTIFY SET (MAILBOXES Work (MessageNew MessageExpunge))`).S(`A002 OK NOTIFY`)

		c[1].C(`A003 IDLE`).S(`+ Ready`)
		c[2].doAppend(`INBOX`, buildRFC5322TestLiteral(`To: 1@pm.me`)).expect("OK")
		c[2].C(`B001 CREATE Work`).OK(`B001`)
		c[2].doAppend(`Work`, buildRFC5322TestLiteral(`To: 2@pm.me`)).expect("OK")

		// IDLE sends only what NOTIFY asks for: not the new message of the selected mailbox.
		c[1].Sx(notifyStatus("Work", "1", "2", "1"))
		c[1].C(`DONE`).Sx(`^A003 OK`)
		c[1].C(`A004 NOOP`).S(`* 1 EXISTS`, `* 1 RECENT`).Sx(`^A004 OK`)
	})
}

func TestNotifyMailboxEvents(t *testing.T) {
	runManyToOneTestWithAuth(t, defaultServerOptions(t), []int{1, 2}, func(c map[int]*testConnection, s *testSession) {
		c[1].C(`A001 NOTIFY SET (PERSONAL (MailboxName SubscriptionChange))`).S(`A001 OK NOTIFY`)

		c[2].C(`B001 CREATE Foo`).OK(`B001`)
		c[1].S(`* LIST (\HasNoChildren \Subscribed \Unmarked) "/" "Foo"`)

		c[2].C(`B002 RENAME Foo Bar`).OK(`B002`)
		c[1].S(`* LIST (\HasNoChildren \Subscribed \Unmarked) "/" "Bar" ("OLDNAME" ("Foo"))`)

		c[2].C(`B003 UNSUBSCRIBE Bar`).OK(`B003`)
		c[1].S(`* LIST (\HasNoChildren \Unmarked) "/" "Bar"`)

		c[2].C(`B004 SUBSCRIBE Bar`).OK(`B004`)
		c[1].S(`* LIST (\HasNoChildren \Subscribed \Unmarked) "/" "Bar"`)

		c[2].C(`B005 CREATE Bar/Sub`).OK(`B005`)
		c[1].S(
			`* LIST (\HasNoChildren \Subscribed \Unmarked) "/" "Bar/Sub"`,
			`* LIST (\HasChildren \Subscribed \Unmarked) "/" "Bar"`,
		)

		c[2].C(`B006 DELETE Bar/Sub`).OK(`B006`)
		c[1].S(
			`* LIST (\NonExistent) "/" "Bar/Sub"`,
			`* LIST (\HasNoChildren \Subscribed \Unmarked) "/" "Bar"`,
		)

		// Changes from the connector.
		mboxID := s.mailboxCreated("user", []string{"Remote"})
		c[1].Sx(`^\* LIST \(.*\) "/" "Remote"\r\n`)

		s.mailboxRenamed("user", mboxID, []string{"Renamed"})
		c[1].Sx(`^\* LIST \(.*\) "/" "Renamed" \("OLDNAME" \("Remote"\)\)\r\n`)

		s.mailboxSubscribed("user", mboxID, false)
		c[1].S(`* LIST (\HasNoChildren \Unmarked) "/" "Renamed"`)

		s.mailboxDeleted("user", mboxID)
		c[1].S(`* LIST (\NonExistent) "/" "Renamed"`)

		// The client's own changes are not reported.
		c[1].C(`A002 CREATE Mine`).Sx(`^A002 OK`)
		c[1].C(`A003 RENAME Mine Ours`).Sx(`^A003 OK`)
		c[1].C(`A004 NOOP`).Sx(`^A004 OK`)

		// Mailboxes created after NOTIFY SET are watched for message events as well.
		c[1].C(`A005 NOTIFY SET (MAILBOXES Late (MessageNew MessageExpunge MailboxName))`).S(`A005 OK NOTIFY`)
		c[2].C(`B007 CREATE Late`).OK(`B007`)
		c[1].Sx(`^\* LIST \(.*\) "/" "Late"\r\n`)
		c[2].doAppend(`Late`, buildRFC5322TestLiteral(`To: 1@pm.me`)).expect("OK")
		c[1].Sx(notifyStatus("Late", "1", "2", "1"))
	})
}

func TestNotifyMailboxNameUTF8(t *testing.T) {
	runManyToOneTestWithAuth(t, defaultServerOptions(t), []int{1, 2, 3}, func(c map[int]*testConnection, _ *testSession) {
		c[1].C(`A001 ENABLE UTF8=ACCEPT`).S(`* ENABLED UTF8=ACCEPT`).OK(`A001`)
		c[1].C(`A002 NOTIFY SET (SUBSCRIBED (SubscriptionChange)) (MAILBOXES "日本語" (MailboxName))`).S(`A002 OK NOTIFY`)
		c[3].C(`C001 NOTIFY SET (MAILBOXES "&ZeVnLIqe-" (MailboxName))`).S(`C001 OK NOTIFY`)

		c[2].C(`B001 CREATE &ZeVnLIqe-`).OK(`B001`)
		c[1].Sx(`^\* LIST \(.*\) "/" "日本語"\r\n`)
		c[3].Sx(`^\* LIST \(.*\) "/" "&ZeVnLIqe-"\r\n`)
	})
}

func TestNotifyMetadata(t *testing.T) {
	runManyToOneTestWithAuth(t, defaultServerOptions(t), []int{1, 2}, func(c map[int]*testConnection, _ *testSession) {
		c[1].C(`A001 NOTIFY SET (MAILBOXES INBOX (MailboxMetadataChange ServerMetadataChange))`).S(`A001 OK NOTIFY`)

		c[2].C(`B001 SETMETADATA INBOX (/private/comment "My comment")`).OK(`B001`)
		c[1].S(`* METADATA "INBOX" /private/comment`)

		c[2].C(`B002 SETMETADATA "" (/shared/admin "mailto:admin@example.com")`).OK(`B002`)
		c[1].S(`* METADATA "" /shared/admin`)

		c[2].C(`B003 CREATE Other`).OK(`B003`)
		c[2].C(`B004 SETMETADATA Other (/private/comment "x")`).OK(`B004`)
		c[1].C(`A002 NOOP`).Sx(`^A002 OK`)

		// The client's own change is not reported.
		c[1].C(`A003 SETMETADATA INBOX (/private/comment NIL)`).Sx(`^A003 OK`)
		c[1].C(`A004 NOOP`).Sx(`^A004 OK`)
	})
}

func TestNotifyCondStoreQResync(t *testing.T) {
	runManyToOneTestWithAuth(t, defaultServerOptions(t), []int{1, 2}, func(c map[int]*testConnection, _ *testSession) {
		c[2].C(`B001 CREATE Work`).OK(`B001`)
		c[2].doAppend(`INBOX`, buildRFC5322TestLiteral(`To: 1@pm.me`)).expect("OK")
		c[2].doAppend(`INBOX`, buildRFC5322TestLiteral(`To: 2@pm.me`)).expect("OK")

		c[1].C(`A001 ENABLE QRESYNC`).S(`* ENABLED QRESYNC`).OK(`A001`)
		c[1].C(`A002 SELECT INBOX`).OK(`A002`)
		c[1].C(`A003 NOTIFY SET STATUS (SELECTED (MessageNew MessageExpunge FlagChange)) (MAILBOXES Work (MessageNew MessageExpunge FlagChange))`)
		c[1].Sx(`^\* STATUS "Work" \(MESSAGES 0 UIDNEXT 1 UIDVALIDITY \d+ UNSEEN 0 HIGHESTMODSEQ \d+\)\r\n`)
		c[1].S(`A003 OK NOTIFY`)

		c[2].C(`B002 SELECT INBOX`).OK(`B002`)
		c[2].C(`B003 STORE 1 +FLAGS (\Flagged)`).OK(`B003`)
		c[1].Sx(`^\* 1 FETCH \(FLAGS \(\\Flagged \\Recent\) UID 1 MODSEQ \(\d+\)\)\r\n`)

		c[2].C(`B004 STORE 1 +FLAGS (\Deleted)`).OK(`B004`)
		c[1].Sx(`^\* 1 FETCH \(FLAGS \(\\Deleted \\Flagged \\Recent\) UID 1 MODSEQ \(\d+\)\)\r\n`)
		c[2].C(`B005 EXPUNGE`).OK(`B005`)
		c[1].S(`* VANISHED 1`)

		c[2].C(`B006 COPY 1 Work`).OK(`B006`)
		c[1].Sx(`^\* STATUS "Work" \(MESSAGES 1 UIDNEXT 2 UIDVALIDITY \d+ UNSEEN 1 HIGHESTMODSEQ \d+\)\r\n`)

		c[2].C(`B007 SELECT Work`).OK(`B007`)
		c[2].C(`B008 STORE 1 +FLAGS (\Seen)`).OK(`B008`)

		// The message is in both mailboxes: a FETCH for the selected one, a STATUS for the other.
		c[1].Sx(
			`^\* 1 FETCH \(FLAGS \(\\Recent \\Seen\) UID 2 MODSEQ \(\d+\)\)\r\n`,
			`^\* STATUS "Work" \(MESSAGES 1 UIDNEXT 2 UIDVALIDITY \d+ UNSEEN 0 HIGHESTMODSEQ \d+\)\r\n`,
		)
	})
}

func TestNotifySetStatusHighestModSeq(t *testing.T) {
	runOneToOneTestWithAuth(t, defaultServerOptions(t), func(c *testConnection, _ *testSession) {
		c.C(`A001 CREATE Work`).OK(`A001`)
		c.doAppend(`Work`, buildRFC5322TestLiteral(`To: 1@pm.me`)).expect("OK")

		// With FlagChange, the server offers CONDSTORE: HIGHESTMODSEQ even though the client did not enable it.
		c.C(`A002 NOTIFY SET STATUS (MAILBOXES Work (MessageNew MessageExpunge FlagChange))`)
		c.Sx(`^\* STATUS "Work" \(MESSAGES 1 UIDNEXT 2 UIDVALIDITY \d+ UNSEEN 1 HIGHESTMODSEQ \d+\)\r\n`)
		c.S(`A002 OK NOTIFY`)

		c.C(`A003 NOTIFY SET STATUS (MAILBOXES Work (MessageNew MessageExpunge))`)
		c.Sx(notifyStatus("Work", "1", "2", "1"))
		c.S(`A003 OK NOTIFY`)
	})
}

func TestNotifyUIDOnly(t *testing.T) {
	runManyToOneTestWithAuth(t, defaultServerOptions(t), []int{1, 2}, func(c map[int]*testConnection, _ *testSession) {
		c[1].C(`A001 ENABLE UIDONLY`).S(`* ENABLED UIDONLY`).OK(`A001`)
		c[1].C(`A002 SELECT INBOX`).OK(`A002`)
		c[1].C(`A003 NOTIFY SET (SELECTED (MessageNew (FLAGS) MessageExpunge))`).S(`A003 OK NOTIFY`)

		c[2].doAppend(`INBOX`, buildRFC5322TestLiteral(`To: 1@pm.me`)).expect("OK")
		c[1].S(`* 1 EXISTS`, `* 1 RECENT`)
		c[1].S(`* 1 UIDFETCH (FLAGS (\Recent) UID 1)`)

		c[2].C(`B001 SELECT INBOX`).OK(`B001`)
		c[2].C(`B002 STORE 1 +FLAGS (\Deleted)`).OK(`B002`)
		c[2].C(`B003 EXPUNGE`).OK(`B003`)
		c[1].S(`* VANISHED 1`)
	})
}

func TestNotifyACLEnforcement(t *testing.T) {
	runManyToOneTestWithAuth(t, defaultServerOptions(t, aclEnforcementOption{}), []int{1, 2}, func(c map[int]*testConnection, s *testSession) {
		readable := sharedMailbox(s, []string{"Readable"}, readRights)
		sharedMailbox(s, []string{"ListOnly"}, "l")
		hidden := sharedMailbox(s, []string{"Hidden"}, "")

		c[1].C(`A001 NOTIFY SET STATUS (MAILBOXES (Readable ListOnly Hidden) (MessageNew MessageExpunge))`)
		c[1].S(`* LIST (\NoAccess) "/" "ListOnly"`)
		c[1].Sx(notifyStatus("Readable", "1", "2", "1"))
		c[1].S(`A001 OK NOTIFY`)

		s.messageCreated("user", hidden, []byte(buildRFC5322TestLiteral("To: 1@pm.me")), time.Now())
		c[1].C(`A002 NOOP`).Sx(`^A002 OK`)

		s.messageCreated("user", readable, []byte(buildRFC5322TestLiteral("To: 2@pm.me")), time.Now())
		c[1].Sx(notifyStatus("Readable", "2", "3", "2"))

		// Access lost after NOTIFY SET stops the notifications.
		dummyConnector(s, "user").SetMyMailboxRights(readable, "l")
		s.messageCreated("user", readable, []byte(buildRFC5322TestLiteral("To: 3@pm.me")), time.Now())
		c[1].C(`A003 NOOP`).Sx(`^A003 OK`)
	})
}

func TestNotifyOverflow(t *testing.T) {
	runManyToOneTestWithAuth(t, defaultServerOptions(t, notifyLimitOption{limit: 2}), []int{1, 2}, func(c map[int]*testConnection, _ *testSession) {
		c[1].C(`A001 NOTIFY SET (PERSONAL (MailboxName))`).S(`A001 OK NOTIFY`)

		c[2].C(`B001 CREATE a/b/c`).OK(`B001`)
		c[1].S(`* OK [NOTIFICATIONOVERFLOW] NOTIFY is off, too many changes`)

		// NOTIFY is off, as after NOTIFY NONE.
		c[2].C(`B002 CREATE d`).OK(`B002`)
		c[1].C(`A002 NOOP`).Sx(`^A002 OK`)
	})
}

func TestNotifyErrors(t *testing.T) {
	runOneToOneTestWithAuth(t, defaultServerOptions(t), func(c *testConnection, _ *testSession) {
		badEvent := `BADEVENT (MessageNew MessageExpunge FlagChange MailboxName SubscriptionChange MailboxMetadataChange ServerMetadataChange)`

		c.C(`A001 NOTIFY SET (SELECTED (MessageNew MessageExpunge AnnotationChange))`).NO(`A001`, badEvent)
		c.C(`A002 NOTIFY SET (PERSONAL (MailboxName Unknown))`).NO(`A002`, badEvent)

		// MessageNew and MessageExpunge go together, FlagChange needs both.
		c.C(`A003 NOTIFY SET (PERSONAL (MessageNew))`).BAD(`A003`)
		c.C(`A004 NOTIFY SET (PERSONAL (MessageExpunge FlagChange))`).BAD(`A004`)
		c.C(`A005 NOTIFY SET (PERSONAL (FlagChange))`).BAD(`A005`)

		// Only one of SELECTED and SELECTED-DELAYED, and only with message events.
		c.C(`A006 NOTIFY SET (SELECTED (MessageNew MessageExpunge)) (SELECTED-DELAYED (MessageNew MessageExpunge))`).BAD(`A006`)
		c.C(`A007 NOTIFY SET (SELECTED (MessageNew MessageExpunge)) (SELECTED NONE)`).BAD(`A007`)
		c.C(`A008 NOTIFY SET (SELECTED (MailboxName))`).BAD(`A008`)

		// Fetch attributes only with SELECTED.
		c.C(`A009 NOTIFY SET (PERSONAL (MessageNew (UID) MessageExpunge))`).BAD(`A009`)

		// Syntax errors.
		c.C(`A010 NOTIFY`).BAD(`A010`)
		c.C(`A011 NOTIFY SET`).BAD(`A011`)
		c.C(`A012 NOTIFY BOGUS`).BAD(`A012`)
		c.C(`A013 NOTIFY SET (UNKNOWN (MailboxName))`).BAD(`A013`)
		c.C(`A014 NOTIFY SET (SUBTREE (MailboxName))`).BAD(`A014`)
		c.C(`A015 NOTIFY SET (PERSONAL MailboxName)`).BAD(`A015`)
		c.C(`A016 NOTIFY SET STATUS`).BAD(`A016`)

		// Valid forms.
		c.C(`A017 NOTIFY SET (SELECTED NONE) (personal (mailboxname)) (Subtree (INBOX Foo) NONE)`).OK(`A017`)
		c.C(`A018 NOTIFY SET (inboxes (MessageNew MessageExpunge)) (subscribed (SubscriptionChange))`).OK(`A018`)
		c.C(`A019 NOTIFY NONE`).OK(`A019`)
	})
}

func TestNotifyNotAuthenticated(t *testing.T) {
	runOneToOneTest(t, defaultServerOptions(t), func(c *testConnection, _ *testSession) {
		c.C(`A001 NOTIFY NONE`).NO(`A001`)
	})
}
