package tests

import (
	"testing"
	"time"

	"github.com/ProtonMail/gluon/imap"
)

// imaptestMessage is a message of a Dovecot ImapTest mbox: its header, and the date of its "From " line, which is
// the internal date.
type imaptestMessage struct {
	header   string
	internal string
}

func imaptestDate(tb testing.TB, value string) time.Time {
	tb.Helper()

	if value == "" {
		return time.Date(2008, 2, 22, 23, 0, 0, 0, time.FixedZone("", 2*60*60))
	}

	date, err := time.Parse("Jan 2 15:04:05 2006 -0700", value)
	if err != nil {
		tb.Fatal(err)
	}

	return date
}

func createImaptestMessages(tb testing.TB, s *testSession, mboxID imap.MailboxID, messages ...imaptestMessage) {
	tb.Helper()

	for i, m := range messages {
		s.messageCreated("user", mboxID, []byte(m.header+"\r\nbody"+string(rune('1'+i%9))+"\r\n"), imaptestDate(tb, m.internal))
	}
}

func createImaptestMailbox(tb testing.TB, s *testSession, messages ...imaptestMessage) imap.MailboxID {
	tb.Helper()

	mboxID := s.mailboxCreated("user", []string{"imaptest"})
	createImaptestMessages(tb, s, mboxID, messages...)

	return mboxID
}

// ImapTest "thread": a message keeps no parent from the References of an earlier message when its own References
// would make a loop.
func TestThreadReferencesBreaksTheParentOfAReferencedMessage(t *testing.T) {
	runOneToOneTestWithAuth(t, defaultServerOptions(t), func(c *testConnection, s *testSession) {
		createImaptestMailbox(t, s,
			imaptestMessage{"Message-ID: <a@b>\r\n", "Feb 22 17:06:23 2008 +0000"},
			imaptestMessage{"Message-Id: <b@b>\r\nReferences: <a@b> <c@b>\r\n", "Feb 22 15:06:23 2008 +0000"},
			imaptestMessage{"Message-Id: <c@b>\r\nReferences: <b@b>\r\n", "Feb 22 16:06:25 2008 +0000"},
		)

		c.C(`A001 SELECT imaptest`).OK(`A001`)
		c.C(`A002 THREAD REFERENCES US-ASCII ALL`).S(`* THREAD (3 2)(1)`).OK(`A002`)
		c.C(`A003 UID THREAD REFERENCES US-ASCII ALL`).S(`* THREAD (3 2)(1)`).OK(`A003`)

		c.C(`A004 STORE 1 +FLAGS.SILENT (\Deleted)`).OK(`A004`)
		c.C(`A005 EXPUNGE`).S(`* 1 EXPUNGE`).OK(`A005`)
		c.C(`A006 THREAD REFERENCES US-ASCII ALL`).S(`* THREAD (2 1)`).OK(`A006`)
	})
}

// ImapTest "thread2" and "thread3": a message whose Message-ID was seen before is threaded as if it had none.
func TestThreadReferencesKeepsMessagesWithADuplicateMessageID(t *testing.T) {
	runOneToOneTestWithAuth(t, defaultServerOptions(t), func(c *testConnection, s *testSession) {
		createImaptestMailbox(t, s,
			imaptestMessage{"Message-Id: <a@b>\r\n", "Feb 22 15:06:23 2008 +0000"},
			imaptestMessage{"Message-Id: <a@b>\r\n", "Feb 22 15:06:23 2008 +0000"},
		)

		c.C(`A001 SELECT imaptest`).OK(`A001`)
		c.C(`A002 THREAD REFERENCES US-ASCII ALL`).S(`* THREAD (1)(2)`).OK(`A002`)
		c.C(`A003 THREAD REFERENCES US-ASCII SUBJECT nothing`).S(`* THREAD`).OK(`A003`)
		c.C(`A004 THREAD UNKNOWN US-ASCII ALL`).BAD(`A004`)
		c.C(`A005 THREAD REFERENCES US-ASCII`).BAD(`A005`)
		c.C(`A006 THREAD REFERENCES NO-SUCH-CHARSET ALL`).NO(`A006`)
	})

	runOneToOneTestWithAuth(t, defaultServerOptions(t), func(c *testConnection, s *testSession) {
		createImaptestMailbox(t, s,
			imaptestMessage{"Message-Id: <a@b>\r\nSubject: foo\r\n", "Feb 22 15:06:23 2008 +0000"},
			imaptestMessage{"Message-Id: <a@b>\r\nSubject: Re: foo\r\n", "Feb 22 15:06:24 2008 +0000"},
		)

		c.C(`A001 SELECT imaptest`).OK(`A001`)
		c.C(`A002 THREAD REFERENCES US-ASCII ALL`).S(`* THREAD (1 2)`).OK(`A002`)
	})
}

// ImapTest "thread4" and "thread6": a dummy root with one child is replaced by it, one with more children is kept.
func TestThreadReferencesDummyRoots(t *testing.T) {
	runOneToOneTestWithAuth(t, defaultServerOptions(t), func(c *testConnection, s *testSession) {
		createImaptestMailbox(t, s,
			imaptestMessage{"Message-Id: <a@b>\r\nSubject: foo\r\n", "Feb 22 15:06:23 2008 +0000"},
			imaptestMessage{"Message-Id: <b@b>\r\nReferences: <c@b>\r\nSubject: Re: foo\r\n", "Feb 22 15:06:24 2008 +0000"},
		)

		c.C(`A001 SELECT imaptest`).OK(`A001`)
		c.C(`A002 THREAD REFERENCES US-ASCII ALL`).S(`* THREAD (1 2)`).OK(`A002`)
	})

	runOneToOneTestWithAuth(t, defaultServerOptions(t), func(c *testConnection, s *testSession) {
		createImaptestMailbox(t, s,
			imaptestMessage{"References: <a@b>\r\n", "Feb 22 15:06:23 2008 +0000"},
			imaptestMessage{"References: <a@b>\r\n", "Feb 22 15:06:24 2008 +0000"},
		)

		c.C(`A001 SELECT imaptest`).OK(`A001`)
		c.C(`A002 THREAD REFERENCES US-ASCII ALL`).S(`* THREAD ((1)(2))`).OK(`A002`)
	})
}

// ImapTest "thread5": In-Reply-To is used when there is no References header; siblings are sorted by date, then by
// sequence number.
func TestThreadReferencesInReplyTo(t *testing.T) {
	runOneToOneTestWithAuth(t, defaultServerOptions(t), func(c *testConnection, s *testSession) {
		mboxID := createImaptestMailbox(t, s,
			imaptestMessage{"Message-ID: <1@b>\r\n", "Feb 22 17:06:23 2008 +0000"},
			imaptestMessage{"Message-Id: <2@b>\r\nIn-Reply-To: <1@b>\r\n", "Feb 22 15:06:23 2008 +0000"},
			imaptestMessage{"Message-Id: <3@b>\r\nIn-Reply-To: <1@b>\r\n", "Feb 22 15:06:23 2008 +0000"},
			imaptestMessage{"Message-Id: <4@b>\r\nIn-Reply-To: <2@b>\r\n", "Feb 22 15:06:23 2008 +0000"},
		)

		c.C(`A001 SELECT imaptest`).OK(`A001`)
		c.C(`A002 THREAD REFERENCES US-ASCII ALL`).S(`* THREAD (1 (2 4)(3))`).OK(`A002`)

		c.C(`A003 STORE 1,2 +FLAGS.SILENT (\Deleted)`).OK(`A003`)
		c.C(`A004 EXPUNGE`).S(`* 1 EXPUNGE`, `* 1 EXPUNGE`).OK(`A004`)
		c.C(`A005 THREAD REFERENCES US-ASCII ALL`).S(`* THREAD (1)(2)`).OK(`A005`)

		createImaptestMessages(t, s, mboxID, imaptestMessage{"Message-Id: <5@b>\r\nIn-Reply-To: <2@b>\r\n", "Feb 22 15:06:23 2008 +0000"})

		c.doNoopUntilUpdate()
		c.C(`A007 THREAD REFERENCES US-ASCII ALL`).S(`* THREAD (1)((2)(3))`).OK(`A007`)
	})
}

// ImapTest "thread7" and "thread8": a duplicate Message-ID still links to its references.
func TestThreadReferencesDuplicateMessageIDAfterExpunge(t *testing.T) {
	runOneToOneTestWithAuth(t, defaultServerOptions(t), func(c *testConnection, s *testSession) {
		createImaptestMailbox(t, s,
			imaptestMessage{"Message-Id: <a@b>\r\n", "Feb 22 15:06:23 2008 +0000"},
			imaptestMessage{"Message-Id: <b@b>\r\nReferences: <a@b>\r\n", "Feb 22 15:06:23 2008 +0000"},
			imaptestMessage{"Message-Id: <c@b>\r\nReferences: <b@b>\r\n", "Feb 22 15:06:23 2008 +0000"},
			imaptestMessage{"Message-Id: <b@b>\r\nReferences: <a@b>\r\n", "Feb 22 15:06:23 2008 +0000"},
		)

		c.C(`A001 SELECT imaptest`).OK(`A001`)
		c.C(`A002 THREAD REFERENCES US-ASCII ALL`).S(`* THREAD (1 (2 3)(4))`).OK(`A002`)

		c.C(`A003 STORE 2 +FLAGS.SILENT (\Deleted)`).OK(`A003`)
		c.C(`A004 EXPUNGE`).S(`* 2 EXPUNGE`).OK(`A004`)
		c.C(`A005 THREAD REFERENCES US-ASCII ALL`).S(`* THREAD (1 3 2)`).OK(`A005`)
	})

	runOneToOneTestWithAuth(t, defaultServerOptions(t), func(c *testConnection, s *testSession) {
		mboxID := createImaptestMailbox(t, s,
			imaptestMessage{"Message-Id: <a@b>\r\n", "Feb 22 15:06:23 2008 +0000"},
			imaptestMessage{"Message-Id: <b@b>\r\nReferences: <a@b>\r\n", "Feb 22 15:06:23 2008 +0000"},
		)

		c.C(`A001 SELECT imaptest`).OK(`A001`)
		c.C(`A002 THREAD REFERENCES US-ASCII ALL`).S(`* THREAD (1 2)`).OK(`A002`)

		c.C(`A003 STORE 2 +FLAGS.SILENT (\Deleted)`).OK(`A003`)
		c.C(`A004 EXPUNGE`).S(`* 2 EXPUNGE`).OK(`A004`)
		c.C(`A005 THREAD REFERENCES US-ASCII ALL`).S(`* THREAD (1)`).OK(`A005`)

		createImaptestMessages(t, s, mboxID, imaptestMessage{"Message-Id: <b@b>\r\nReferences: <a@b>\r\n", "Feb 22 15:06:23 2008 +0000"})

		c.doNoopUntilUpdate()
		c.C(`A007 THREAD REFERENCES US-ASCII ALL`).S(`* THREAD (1 2)`).OK(`A007`)
	})
}

// RFC 5256 section 3 step 5: threads whose roots have the same base subject are merged; a reply goes below the
// original, two originals get a dummy parent.
func TestThreadReferencesMergesBySubject(t *testing.T) {
	runOneToOneTestWithAuth(t, defaultServerOptions(t), func(c *testConnection, s *testSession) {
		createImaptestMailbox(t, s,
			imaptestMessage{"Message-Id: <1@b>\r\nSubject: Re: topic\r\nDate: Fri, 22 Feb 2008 10:00:00 +0000\r\n", ""},
			imaptestMessage{"Message-Id: <2@b>\r\nSubject: topic\r\nDate: Fri, 22 Feb 2008 11:00:00 +0000\r\n", ""},
			imaptestMessage{"Message-Id: <3@b>\r\nSubject: other\r\nDate: Fri, 22 Feb 2008 09:00:00 +0000\r\n", ""},
			imaptestMessage{"Message-Id: <4@b>\r\nSubject: other\r\nDate: Fri, 22 Feb 2008 12:00:00 +0000\r\n", ""},
			imaptestMessage{"Message-Id: <5@b>\r\nSubject: =?utf-8?q?Fwd:_other?=\r\nDate: Fri, 22 Feb 2008 13:00:00 +0000\r\n", ""},
			imaptestMessage{"Message-Id: <6@b>\r\nSubject: \r\nDate: Fri, 22 Feb 2008 08:00:00 +0000\r\n", ""},
			imaptestMessage{"Message-Id: <7@b>\r\nDate: Fri, 22 Feb 2008 08:30:00 +0000\r\n", ""},
		)

		c.C(`A001 SELECT imaptest`).OK(`A001`)
		c.C(`A002 THREAD REFERENCES US-ASCII ALL`).S(`* THREAD (6)(7)((3)(4)(5))(2 1)`).OK(`A002`)
	})
}

var imaptestSubjects = []imaptestMessage{
	{"Subject: a\r\n", ""},
	{"Subject: C\r\n", ""},
	{"Subject: b\r\n", ""},
	{"Subject: _\r\n", ""},
	{"Subject: [foo] Fwd: [bar] Re: fw: b (fWd)  (fwd)\r\n", ""},
	{"Subject: b (a)\r\n", ""},
	{"Subject: Re: [FWD: c]\r\n", ""},
	{"Subject: [xyz]\r\n", ""},
	{"", ""},
	{"Subject: =?iso-8859-1?q?_?=\r\n", ""},
	{"Subject: Re: =?utf-8?q?b?=\r\n\r\nxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxx\r\n", ""},
	{"Subject: =?iso-8859-1?q?RE:_C?=\r\n\r\n" + imaptestFiller(2), ""},
	{"Subject: =?us-ascii?b?UmU6IGM=?=\r\n\r\nThe subject is 'Re: c'.\r\n" + imaptestFiller(3), ""},
	{"Subject: Ad: Re: Ad: Re: Ad: x\r\n", ""},
	{"Subject: re: [fwd: [fwd: re: [fwd: babylon]]]\r\n", ""},
}

func imaptestFiller(lines int) string {
	var filler string

	for range lines {
		filler += "xxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxx\r\n"
	}

	return filler
}

// ImapTest "thread-orderedsubject".
func TestThreadOrderedSubjectGroupsByBaseSubject(t *testing.T) {
	runOneToOneTestWithAuth(t, defaultServerOptions(t), func(c *testConnection, s *testSession) {
		createImaptestMailbox(t, s, imaptestSubjects...)

		c.C(`A001 SELECT imaptest`).OK(`A001`)
		c.C(`A002 THREAD ORDEREDSUBJECT US-ASCII ALL`).S(`* THREAD (1)(2 (7)(12)(13))(3 (5)(11))(4)(6)(8)(9 10)(14)(15)`).OK(`A002`)
	})
}

// ImapTest "thread-orderedsubject2": threads and the messages in them are sorted by sent date, which is the internal
// date when there is no Date header.
func TestThreadOrderedSubjectSortsBySentDate(t *testing.T) {
	runOneToOneTestWithAuth(t, defaultServerOptions(t), func(c *testConnection, s *testSession) {
		createImaptestMailbox(t, s,
			imaptestMessage{"Subject: a\r\nDate: Fri, 22 Feb 2008 22:00:10 +0200\r\n", "Feb 22 23:00:01 2008 +0200"},
			imaptestMessage{"Date: Fri, 22 Feb 2008 22:00:09 +0200\r\nSubject: b\r\n", "Feb 22 23:00:02 2008 +0200"},
			imaptestMessage{"Date: Fri, 22 Feb 2008 22:00:08 +0200\r\nSubject: a\r\n", "Feb 22 23:00:03 2008 +0200"},
			imaptestMessage{"Date: Fri, 22 Feb 2008 22:00:07 +0200\r\nSubject: b\r\n", "Feb 22 23:00:04 2008 +0200"},
			imaptestMessage{"Subject: a\r\n", "Feb 22 22:00:30 2008 +0200"},
			imaptestMessage{"Subject: b\r\n", "Feb 22 22:00:29 2008 +0200"},
			imaptestMessage{"Subject: a\r\n", "Feb 22 22:00:28 2008 +0200"},
			imaptestMessage{"Subject: b\r\n", "Feb 22 22:00:27 2008 +0200"},
		)

		c.C(`A001 SELECT imaptest`).OK(`A001`)
		c.C(`A002 THREAD ORDEREDSUBJECT US-ASCII ALL`).S(`* THREAD (4 (2)(8)(6))(3 (1)(7)(5))`).OK(`A002`)
		c.C(`A003 UID THREAD ORDEREDSUBJECT US-ASCII ALL`).S(`* THREAD (4 (2)(8)(6))(3 (1)(7)(5))`).OK(`A003`)
		c.C(`A004 THREAD ORDEREDSUBJECT US-ASCII SUBJECT b`).S(`* THREAD (4 (2)(8)(6))`).OK(`A004`)
	})
}
