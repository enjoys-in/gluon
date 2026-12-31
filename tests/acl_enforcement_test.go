package tests

import (
	"testing"
	"time"

	"github.com/ProtonMail/gluon/imap"
)

type aclEnforcementOption struct{}

func (aclEnforcementOption) apply(options *serverOptions) {
	options.aclEnforcement = true
}

// The rights the user's real server gives: reading a shared mailbox, managing it, and a whole-mailbox share.
const (
	readRights   = "lrs"
	manageRights = "lrswipte"
	shareRights  = "lrswipte" + "kx"
)

// sharedMailbox creates a mailbox the user has the given rights on, with one message in it.
func sharedMailbox(s *testSession, name []string, rights string) imap.MailboxID {
	mboxID := s.mailboxCreated("user", name)
	s.messageCreated("user", mboxID, []byte(buildRFC5322TestLiteral("To: shared@pm.me")), time.Now())
	dummyConnector(s, "user").SetMyMailboxRights(mboxID, rights)

	return mboxID
}

func runACLTest(t *testing.T, tests func(*testConnection, *testSession)) {
	runOneToOneTestWithAuth(t, defaultServerOptions(t, aclEnforcementOption{}), tests)
}

func TestACLEnforcementIsOptIn(t *testing.T) {
	runOneToOneTestWithAuth(t, defaultServerOptions(t), func(c *testConnection, s *testSession) {
		sharedMailbox(s, []string{"Shared"}, "")

		c.C(`A001 LIST "" "Shared"`).S(`* LIST (\HasNoChildren \Marked) "/" "Shared"`).OK("A001")
		c.C(`A002 SELECT Shared`).OK("A002", "READ-WRITE")
		c.C(`A003 STORE 1 +FLAGS (\Deleted)`).OK("A003")
		c.C(`A004 EXPUNGE`).S(`* 1 EXPUNGE`).OK("A004")
	})
}

func TestACLEnforcementOwnMailboxes(t *testing.T) {
	runACLTest(t, func(c *testConnection, _ *testSession) {
		c.C(`A001 CREATE Work/Reports`).OK("A001")
		c.C(`A002 LIST "" "*"`)
		c.S(
			`* LIST (\HasNoChildren \Unmarked) "/" "INBOX"`,
			`* LIST (\HasChildren \Unmarked) "/" "Work"`,
			`* LIST (\HasNoChildren \Unmarked) "/" "Work/Reports"`,
		)
		c.OK("A002")

		c.C(`A003 SELECT INBOX`)
		c.Sxe(`\* OK \[PERMANENTFLAGS \(.*\\Deleted .*\\Seen.*\)\]`)
		c.OK("A003", "READ-WRITE")

		c.C(`A004 RENAME Work/Reports Work/Archive`).OK("A004")
		c.C(`A005 DELETE Work/Archive`).OK("A005")
		c.C(`A006 GETACL Work`).Sxe(`\* ACL "Work"`).OK("A006")
	})
}

func TestACLEnforcementList(t *testing.T) {
	runACLTest(t, func(c *testConnection, s *testSession) {
		sharedMailbox(s, []string{"Shared"}, readRights)
		sharedMailbox(s, []string{"Shared", "Hidden"}, "r")
		sharedMailbox(s, []string{"Shared", "Hidden", "Visible"}, readRights)
		sharedMailbox(s, []string{"Shared", "Secret"}, "")

		// A mailbox the user may not list does not exist for LIST: a listed mailbox under it shows it as \Noselect.
		c.C(`A001 LIST "" "Shared*"`)
		c.S(
			`* LIST (\HasChildren \Marked) "/" "Shared"`,
			`* LIST (\HasChildren \Noselect) "/" "Shared/Hidden"`,
			`* LIST (\HasNoChildren \Marked) "/" "Shared/Hidden/Visible"`,
		)
		c.OK("A001")

		c.C(`A002 LIST "" "Shared/%"`)
		c.S(`* LIST (\HasChildren \Noselect) "/" "Shared/Hidden"`)
		c.OK("A002")

		c.C(`A003 LIST "" "Shared/Secret"`).OK("A003")

		c.C(`A004 LSUB "" "Shared*"`)
		c.S(
			`* LSUB (\Marked) "/" "Shared"`,
			`* LSUB (\Marked) "/" "Shared/Hidden/Visible"`,
		)
		c.OK("A004")

		c.C(`A005 LIST "" "Shared*" RETURN (CHILDREN STATUS (MESSAGES))`)
		c.S(
			`* LIST (\HasChildren \Marked) "/" "Shared"`,
			`* STATUS "Shared" (MESSAGES 1)`,
			`* LIST (\HasChildren \Noselect) "/" "Shared/Hidden"`,
			`* LIST (\HasNoChildren \Marked) "/" "Shared/Hidden/Visible"`,
			`* STATUS "Shared/Hidden/Visible" (MESSAGES 1)`,
		)
		c.OK("A005")
	})
}

func TestACLEnforcementListStatusNeedsRead(t *testing.T) {
	runACLTest(t, func(c *testConnection, s *testSession) {
		sharedMailbox(s, []string{"Shared"}, "l")

		c.C(`A001 LIST "" "Shared" RETURN (STATUS (MESSAGES))`)
		c.S(`* LIST (\HasNoChildren \Marked) "/" "Shared"`)
		c.OK("A001")
	})
}

func TestACLEnforcementSelect(t *testing.T) {
	runACLTest(t, func(c *testConnection, s *testSession) {
		sharedMailbox(s, []string{"NoRead"}, "l")
		sharedMailbox(s, []string{"ReadOnly"}, "lr")
		sharedMailbox(s, []string{"Read"}, readRights)
		sharedMailbox(s, []string{"Manage"}, manageRights)

		c.C(`A001 SELECT NoRead`).NO("A001", "NOPERM")
		c.C(`A002 EXAMINE NoRead`).NO("A002", "NOPERM")
		c.C(`A003 STATUS NoRead (MESSAGES)`).NO("A003", "NOPERM")
		c.C(`A004 SELECT Missing`).S(`A004 NO no such mailbox`)

		c.C(`A005 SELECT ReadOnly`)
		c.Sxe(`\* OK \[PERMANENTFLAGS \(\)\]`)
		c.OK("A005", "READ-ONLY")

		c.C(`A006 SELECT Read`)
		c.Sxe(`\* OK \[PERMANENTFLAGS \(\\Seen\)\]`)
		c.OK("A006", "READ-WRITE")

		c.C(`A007 EXAMINE Read`)
		c.Sxe(`\* OK \[PERMANENTFLAGS \(\\Seen\)\]`)
		c.OK("A007", "READ-ONLY")

		c.C(`A008 SELECT Manage`)
		c.Sxe(`\* OK \[PERMANENTFLAGS \(.*\\Deleted .*\\Seen.*\)\]`)
		c.OK("A008", "READ-WRITE")

		c.C(`A009 STATUS Read (MESSAGES)`).S(`* STATUS "Read" (MESSAGES 1)`).OK("A009")
	})
}

func TestACLEnforcementStore(t *testing.T) {
	runACLTest(t, func(c *testConnection, s *testSession) {
		sharedMailbox(s, []string{"Read"}, readRights)

		c.C(`A001 SELECT Read`).OK("A001")

		c.C(`A002 STORE 1 +FLAGS (\Flagged)`).NO("A002", "NOPERM")
		c.C(`A003 STORE 1 +FLAGS (\Deleted)`).NO("A003", "NOPERM")
		c.C(`A004 STORE 1 FLAGS (\Seen)`).NO("A004", "NOPERM")

		// The flags the user may change are changed, the others dropped.
		c.C(`A005 STORE 1 +FLAGS (\Seen \Flagged)`).S(`* 1 FETCH (FLAGS (\Recent \Seen))`).OK("A005")
		c.C(`A006 UID STORE 1 -FLAGS (\Seen $Label)`).S(`* 1 FETCH (FLAGS (\Recent) UID 1)`).OK("A006")
		c.C(`A007 UID STORE 1 +FLAGS ($Label)`).NO("A007", "NOPERM")
	})
}

func TestACLEnforcementStoreManage(t *testing.T) {
	runACLTest(t, func(c *testConnection, s *testSession) {
		sharedMailbox(s, []string{"Manage"}, manageRights)

		c.C(`A001 SELECT Manage`).OK("A001")
		c.C(`A002 STORE 1 FLAGS (\Seen \Flagged)`).S(`* 1 FETCH (FLAGS (\Flagged \Recent \Seen))`).OK("A002")
		c.C(`A003 STORE 1 +FLAGS (\Deleted)`).S(`* 1 FETCH (FLAGS (\Deleted \Flagged \Recent \Seen))`).OK("A003")
		c.C(`A004 EXPUNGE`).S(`* 1 EXPUNGE`).OK("A004")
	})
}

func TestACLEnforcementStoreWithCondStore(t *testing.T) {
	runACLTest(t, func(c *testConnection, s *testSession) {
		sharedMailbox(s, []string{"Read"}, readRights)

		c.C(`A001 SELECT Read (CONDSTORE)`).OK("A001")
		c.C(`A002 UID STORE 1 (UNCHANGEDSINCE 1000) +FLAGS (\Seen \Flagged)`)
		c.Sx(`^\* 1 FETCH \(FLAGS \(\\Recent \\Seen\) UID 1 MODSEQ \(\d+\)\)`)
		c.OK("A002")
	})
}

func TestACLEnforcementExpunge(t *testing.T) {
	runACLTest(t, func(c *testConnection, s *testSession) {
		sharedMailbox(s, []string{"NoExpunge"}, "lrswit")

		c.C(`A001 SELECT NoExpunge`).OK("A001")
		c.C(`A002 STORE 1 +FLAGS.SILENT (\Deleted)`).OK("A002")
		c.C(`A003 EXPUNGE`).NO("A003", "NOPERM")
		c.C(`A004 UID EXPUNGE 1`).NO("A004", "NOPERM")

		// CLOSE without the "e" right closes the mailbox and keeps the messages.
		c.C(`A005 CLOSE`).OK("A005")
		c.C(`A006 STATUS NoExpunge (MESSAGES)`).S(`* STATUS "NoExpunge" (MESSAGES 1)`).OK("A006")
	})
}

func TestACLEnforcementCloseExpunges(t *testing.T) {
	runACLTest(t, func(c *testConnection, s *testSession) {
		sharedMailbox(s, []string{"Manage"}, manageRights)

		c.C(`A001 SELECT Manage`).OK("A001")
		c.C(`A002 STORE 1 +FLAGS.SILENT (\Deleted)`).OK("A002")
		c.C(`A003 CLOSE`).OK("A003")
		c.C(`A004 STATUS Manage (MESSAGES)`).S(`* STATUS "Manage" (MESSAGES 0)`).OK("A004")
	})
}

func TestACLEnforcementFetchWithoutSeenRight(t *testing.T) {
	runACLTest(t, func(c *testConnection, s *testSession) {
		sharedMailbox(s, []string{"NoSeen"}, "lrw")
		sharedMailbox(s, []string{"Read"}, readRights)

		c.C(`A001 SELECT NoSeen`).OK("A001", "READ-WRITE")
		c.C(`A002 FETCH 1 BODY[HEADER.FIELDS (TO)]`).Sxe(`\* 1 FETCH \(BODY\[HEADER.FIELDS \(TO\)\]`).OK("A002")
		c.C(`A003 FETCH 1 FLAGS`).S(`* 1 FETCH (FLAGS (\Recent))`).OK("A003")

		c.C(`A004 SELECT Read`).OK("A004")
		c.C(`A005 FETCH 1 BODY[HEADER.FIELDS (TO)]`).Sxe(`\* 1 FETCH \(BODY\[HEADER.FIELDS \(TO\)\]`).OK("A005")
		c.C(`A006 FETCH 1 FLAGS`).S(`* 1 FETCH (FLAGS (\Recent \Seen))`).OK("A006")
	})
}

func TestACLEnforcementAppend(t *testing.T) {
	runACLTest(t, func(c *testConnection, s *testSession) {
		sharedMailbox(s, []string{"Read"}, readRights)
		sharedMailbox(s, []string{"Insert"}, "lri")
		sharedMailbox(s, []string{"Manage"}, manageRights)

		literal := buildRFC5322TestLiteral("To: append@pm.me")

		c.Cb(multiAppend("A001", "Read", `(\Seen) |`+literal)).NO("A001", "NOPERM")
		c.Cb(multiAppend("A002", "Read", literal, literal)).NO("A002", "NOPERM")
		c.Cb(multiAppend("A003", "Missing", literal)).NO("A003", "TRYCREATE")

		// The flags the user may not set are dropped.
		c.Cb(multiAppend("A004", "Insert", `(\Seen \Flagged) |`+literal)).OK("A004")
		c.Cb(multiAppend("A005", "Insert", `(\Seen) |`+literal, `(\Deleted) |`+literal)).OK("A005")
		c.C(`A006 SELECT Insert`).OK("A006")
		c.C(`A007 FETCH 2:4 FLAGS`)
		c.S(
			`* 2 FETCH (FLAGS (\Recent))`,
			`* 3 FETCH (FLAGS (\Recent))`,
			`* 4 FETCH (FLAGS (\Recent))`,
		)
		c.OK("A007")

		c.Cb(multiAppend("A008", "Manage", `(\Seen \Flagged) |`+literal)).OK("A008")
		c.C(`A009 SELECT Manage`).OK("A009")
		c.C(`A010 FETCH 2 FLAGS`).S(`* 2 FETCH (FLAGS (\Flagged \Recent \Seen))`).OK("A010")
	})
}

func TestACLEnforcementCopyAndMove(t *testing.T) {
	runACLTest(t, func(c *testConnection, s *testSession) {
		sharedMailbox(s, []string{"Read"}, readRights)
		sharedMailbox(s, []string{"Manage"}, manageRights)
		sharedMailbox(s, []string{"Insert"}, "lri")

		c.C(`A001 SELECT Read`).OK("A001")
		c.C(`A002 COPY 1 Manage`).OK("A002")
		c.C(`A003 COPY 1 Read`).NO("A003", "NOPERM")
		c.C(`A004 UID COPY 1 Read`).NO("A004", "NOPERM")
		c.C(`A005 COPY 1 Missing`).NO("A005", "TRYCREATE")

		// MOVE also needs the "t" and "e" rights on the source.
		c.C(`A006 MOVE 1 Manage`).NO("A006", "NOPERM")
		c.C(`A007 UID MOVE 1 Manage`).NO("A007", "NOPERM")

		c.C(`A008 SELECT Manage`).OK("A008")
		c.C(`A009 MOVE 1 Read`).NO("A009", "NOPERM")
		c.C(`A010 MOVE 1 Insert`).Sxe(`\* 1 EXPUNGE`).OK("A010")
		c.C(`A011 STATUS Insert (MESSAGES)`).S(`* STATUS "Insert" (MESSAGES 2)`).OK("A011")
	})
}

func TestACLEnforcementCreate(t *testing.T) {
	runACLTest(t, func(c *testConnection, s *testSession) {
		sharedMailbox(s, []string{"Shared"}, readRights)
		sharedMailbox(s, []string{"Shared", "Support"}, shareRights)

		c.C(`A001 CREATE Shared/New`).NO("A001", "NOPERM")
		c.C(`A002 CREATE Shared/Support/Tickets`).OK("A002")

		// The nearest existing mailbox above the new one decides.
		c.C(`A003 CREATE Shared/Support/2026/January`).OK("A003")
		c.C(`A004 CREATE Shared/Other/Deep`).NO("A004", "NOPERM")

		// The top of the hierarchy belongs to the user.
		c.C(`A005 CREATE Personal`).OK("A005")
	})
}

func TestACLEnforcementDelete(t *testing.T) {
	runACLTest(t, func(c *testConnection, s *testSession) {
		sharedMailbox(s, []string{"Manage"}, manageRights)
		sharedMailbox(s, []string{"Share"}, shareRights)

		c.C(`A001 DELETE Manage`).NO("A001", "NOPERM")
		c.C(`A002 DELETE Share`).OK("A002")
		c.C(`A003 DELETE Missing`).S(`A003 NO no such mailbox`)
	})
}

func TestACLEnforcementRename(t *testing.T) {
	runACLTest(t, func(c *testConnection, s *testSession) {
		sharedMailbox(s, []string{"Shared"}, readRights)
		sharedMailbox(s, []string{"Shared", "Support"}, shareRights)
		sharedMailbox(s, []string{"Shared", "Sales"}, manageRights)

		// RENAME needs "x" on the mailbox and "k" on the new parent.
		c.C(`A001 RENAME Shared/Sales Shared/Support/Sales`).NO("A001", "NOPERM")
		c.C(`A002 RENAME Shared/Support Shared/Help`).NO("A002", "NOPERM")
		c.C(`A003 RENAME Shared/Support Support`).OK("A003")
		c.C(`A004 LIST "" "Support"`).S(`* LIST (\HasNoChildren \Marked) "/" "Support"`).OK("A004")
	})
}

func TestACLEnforcementACLCommands(t *testing.T) {
	runACLTest(t, func(c *testConnection, s *testSession) {
		sharedMailbox(s, []string{"Read"}, readRights)
		sharedMailbox(s, []string{"Admin"}, "lra")
		sharedMailbox(s, []string{"Unlisted"}, "r")
		sharedMailbox(s, []string{"Nothing"}, "")

		c.C(`A001 MYRIGHTS Read`).S(`* MYRIGHTS "Read" lrs`).OK("A001")
		c.C(`A002 GETACL Read`).NO("A002", "NOPERM")
		c.C(`A003 SETACL Read fred lr`).NO("A003", "NOPERM")
		c.C(`A004 DELETEACL Read fred`).NO("A004", "NOPERM")
		c.C(`A005 LISTRIGHTS Read fred`).NO("A005", "NOPERM")

		c.C(`A006 SETACL Admin fred lr`).OK("A006")
		c.C(`A007 GETACL Admin`).Sxe(`\* ACL "Admin" .* fred lr`).OK("A007")

		// A user who may not list a mailbox learns nothing about it (RFC 4314 section 6).
		c.C(`A008 GETACL Unlisted`).S(`A008 NO no such mailbox`)
		c.C(`A009 MYRIGHTS Unlisted`).S(`* MYRIGHTS "Unlisted" r`).OK("A009")
		c.C(`A010 MYRIGHTS Nothing`).S(`A010 NO no such mailbox`)
	})
}

func TestACLEnforcementMultiAppendAndUIDOnly(t *testing.T) {
	runACLTest(t, func(c *testConnection, s *testSession) {
		sharedMailbox(s, []string{"Insert"}, "lrsi")

		literal := buildRFC5322TestLiteral("To: append@pm.me")

		c.Cb(multiAppend("A001", "Insert", `(\Seen) |`+literal, `(\Flagged) |`+literal)).Sx(`^A001 OK \[APPENDUID \d+ 2:3\] APPEND`)

		c.C(`A002 ENABLE UIDONLY`).S(`* ENABLED UIDONLY`).OK("A002")
		c.C(`A003 SELECT Insert`).OK("A003")
		c.C(`A004 UID STORE 1:3 +FLAGS (\Flagged)`).NO("A004", "NOPERM")
		c.C(`A005 UID FETCH 2:3 FLAGS`)
		c.S(
			`* 2 UIDFETCH (FLAGS (\Recent \Seen) UID 2)`,
			`* 3 UIDFETCH (FLAGS (\Recent) UID 3)`,
		)
		c.OK("A005")
	})
}

// A Gmail label is changed like a keyword: it needs "w", also for a label named like a system flag.
func TestACLEnforcementGmailLabels(t *testing.T) {
	runOneToOneTestWithAuth(t, defaultServerOptions(t, aclEnforcementOption{}, withGmailExtension()), func(c *testConnection, s *testSession) {
		sharedMailbox(s, []string{"Read"}, readRights)
		sharedMailbox(s, []string{"Manage"}, manageRights)

		c.C(`A001 SELECT Read`).OK("A001")
		c.C(`A002 STORE 1 +X-GM-LABELS ("Paperless")`).NO("A002", "NOPERM")
		c.C(`A003 STORE 1 X-GM-LABELS ("\\Seen")`).NO("A003", "NOPERM")
		c.C(`A004 FETCH 1 (X-GM-LABELS)`).S(`* 1 FETCH (X-GM-LABELS ())`).OK("A004")

		c.C(`A005 SELECT Manage`).OK("A005")
		c.C(`A006 STORE 1 +X-GM-LABELS ("Paperless")`).OK("A006")
		c.C(`A007 FETCH 1 (X-GM-LABELS)`).S(`* 1 FETCH (X-GM-LABELS ("Paperless"))`).OK("A007")
	})
}
