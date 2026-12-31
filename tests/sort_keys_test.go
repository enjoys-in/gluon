package tests

import (
	"testing"
	"time"
)

// RFC 5256 section 3: FROM sorts by the addr-mailbox (local part) of the first From address, not by the display name.
func TestSortFromUsesTheMailbox(t *testing.T) {
	runOneToOneTestWithAuth(t, defaultServerOptions(t), func(c *testConnection, s *testSession) {
		mboxID := s.mailboxCreated("user", []string{"Sorted"})

		for _, from := range []string{`"Zed" <alice@example.com>`, `"Amy" <Carol@example.com>`, `bob@example.com`} {
			s.messageCreated("user", mboxID, []byte("From: "+from+"\r\nDate: 01 Jan 2026 10:00:00 +0000\r\nSubject: s\r\n\r\nbody\r\n"), time.Now())
		}

		c.C(`A001 SELECT Sorted`).OK(`A001`)
		c.C(`A002 SORT (FROM) UTF-8 ALL`).S(`* SORT 1 3 2`).OK(`A002`)
		c.C(`A003 SORT (REVERSE FROM) UTF-8 ALL`).S(`* SORT 2 3 1`).OK(`A003`)

		// The display name is what DISPLAYFROM sorts by (RFC 5957).
		c.C(`A004 SORT (DISPLAYFROM) UTF-8 ALL`).S(`* SORT 2 3 1`).OK(`A004`)
	})
}

// RFC 5256 section 2.2: a missing or unparsable Date is replaced by the INTERNALDATE, and dates are compared in UTC.
func TestSortDateFallsBackToInternalDate(t *testing.T) {
	runOneToOneTestWithAuth(t, defaultServerOptions(t), func(c *testConnection, s *testSession) {
		mboxID := s.mailboxCreated("user", []string{"Sorted"})

		day := func(d, h int) time.Time { return time.Date(2026, 1, d, h, 0, 0, 0, time.UTC) }

		for _, m := range []struct {
			date     string
			internal time.Time
		}{
			{"Date: 02 Jan 2026 10:00:00 +0000\r\n", day(20, 0)}, // 1: Jan 2 10:00
			{"", day(1, 0)}, // 2: no Date, Jan 1
			{"Date: 03 Jan 2026 00:00:00 +0000\r\n", day(20, 0)}, // 3: Jan 3 00:00
			{"Date: garbage\r\n", day(4, 0)},                     // 4: unparsable, Jan 4
			{"Date: 02 Jan 2026 23:00:00 -0500\r\n", day(20, 0)}, // 5: Jan 3 04:00 UTC
		} {
			s.messageCreated("user", mboxID, []byte("From: a@example.com\r\n"+m.date+"Subject: s\r\n\r\nbody\r\n"), m.internal)
		}

		c.C(`A001 SELECT Sorted`).OK(`A001`)
		c.C(`A002 SORT (DATE) UTF-8 ALL`).S(`* SORT 2 1 3 5 4`).OK(`A002`)
		c.C(`A003 SORT (REVERSE DATE) UTF-8 ALL`).S(`* SORT 4 5 3 1 2`).OK(`A003`)
		c.C(`A004 SORT (ARRIVAL) UTF-8 ALL`).S(`* SORT 2 4 1 3 5`).OK(`A004`)
	})
}

// A group sorts by its name, the mailbox of its first ENVELOPE address (ImapTest sort-addresses).
func TestSortCcGroupSortsByItsName(t *testing.T) {
	runOneToOneTestWithAuth(t, defaultServerOptions(t), func(c *testConnection, s *testSession) {
		mboxID := s.mailboxCreated("user", []string{"Sorted"})

		for _, cc := range []string{`user2@domain2.org (foo bar)`, `user2: blah@domain1.org;`, `user1@domain1.org`} {
			s.messageCreated("user", mboxID, []byte("From: a@example.com\r\nCc: "+cc+"\r\nDate: 01 Jan 2026 10:00:00 +0000\r\nSubject: s\r\n\r\nbody\r\n"), time.Now())
		}

		c.C(`A001 SELECT Sorted`).OK(`A001`)
		c.C(`A002 SORT (CC) US-ASCII ALL`).S(`* SORT 3 1 2`).OK(`A002`)
		c.C(`A003 SORT (REVERSE CC) US-ASCII ALL`).S(`* SORT 1 2 3`).OK(`A003`)
	})
}
