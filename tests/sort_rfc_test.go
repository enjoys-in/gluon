package tests

import (
	"testing"
)

// ImapTest "sort-subject": SORT SUBJECT compares the base subjects of RFC 5256 section 2.1.
func TestSortSubjectUsesTheBaseSubject(t *testing.T) {
	runOneToOneTestWithAuth(t, defaultServerOptions(t), func(c *testConnection, s *testSession) {
		createImaptestMailbox(t, s, imaptestSubjects...)

		c.C(`A001 SELECT imaptest`).OK(`A001`)
		c.C(`A002 SORT (SUBJECT) US-ASCII ALL`).S(`* SORT 9 10 1 14 3 5 11 6 15 2 7 12 13 8 4`).OK(`A002`)
		c.C(`A003 SORT (REVERSE SUBJECT) US-ASCII ALL`).S(`* SORT 4 8 2 7 12 13 15 6 3 5 11 14 1 9 10`).OK(`A003`)
		c.C(`A004 SORT (SUBJECT REVERSE SIZE) US-ASCII ALL`).S(`* SORT 10 9 1 14 11 5 3 6 15 13 12 7 2 8 4`).OK(`A004`)
		c.C(`A005 SORT (SUBJECT) US-ASCII 2:4`).S(`* SORT 3 2 4`).OK(`A005`)
		c.C(`A006 SORT (SUBJECT) US-ASCII SUBJECT nothing`).S(`* SORT`).OK(`A006`)
		c.C(`A007 SORT (SUBJECT) US-ASCII`).BAD(`A007`)
		c.C(`A008 SORT () US-ASCII ALL`).BAD(`A008`)
		c.C(`A009 SORT (SUBJECTS) US-ASCII ALL`).BAD(`A009`)
	})
}

// RFC 5256 section 2.1 compares with i;unicode-casemap: titlecase, then decomposed, so "É" sorts like "E".
func TestSortSubjectUsesUnicodeCasemap(t *testing.T) {
	runOneToOneTestWithAuth(t, defaultServerOptions(t), func(c *testConnection, s *testSession) {
		createImaptestMailbox(t, s,
			imaptestMessage{"Subject: =?utf-8?q?=C3=89clair?=\r\n", ""},
			imaptestMessage{"Subject: Fig\r\n", ""},
			imaptestMessage{"Subject: eclair\r\n", ""},
		)

		c.C(`A001 SELECT imaptest`).OK(`A001`)
		c.C(`A002 SORT (SUBJECT) UTF-8 ALL`).S(`* SORT 3 1 2`).OK(`A002`)
	})
}

var imaptestDisplayAddresses = []string{
	"foo bar <a@b.c>",
	"b@c.d",
	"d",
	"=?iso-8859-1?q?foo_aar?= <e@f.g>",
	"=?iso-8859-1?q?foo_car?= <f@g.h>",
	"a: xx@xx.org, yy@yy.org;",
	"z: aa@aa.org, bb@bb.org;",
	"empty:;",
}

// ImapTest "sort-display-from": the decoded display name, else the address.
func TestSortDisplayFromRFC5957(t *testing.T) {
	runOneToOneTestWithAuth(t, defaultServerOptions(t), func(c *testConnection, s *testSession) {
		var messages []imaptestMessage

		for _, from := range imaptestDisplayAddresses[:5] {
			messages = append(messages, imaptestMessage{"From: " + from + "\r\n", ""})
		}

		createImaptestMailbox(t, s, messages...)

		c.C(`A001 SELECT imaptest`).OK(`A001`)
		c.C(`A002 SORT (DISPLAYFROM) US-ASCII ALL`).S(`* SORT 2 3 4 1 5`).OK(`A002`)
		c.C(`A003 SORT (REVERSE DISPLAYFROM) US-ASCII ALL`).S(`* SORT 5 1 4 3 2`).OK(`A003`)
	})
}

// ImapTest "sort-display-to": a group sorts by its name.
func TestSortDisplayToRFC5957(t *testing.T) {
	runOneToOneTestWithAuth(t, defaultServerOptions(t), func(c *testConnection, s *testSession) {
		var messages []imaptestMessage

		for _, to := range imaptestDisplayAddresses {
			messages = append(messages, imaptestMessage{"To: " + to + "\r\n", ""})
		}

		createImaptestMailbox(t, s, messages...)

		c.C(`A001 SELECT imaptest`).OK(`A001`)
		c.C(`A002 SORT (DISPLAYTO) US-ASCII ALL`).S(`* SORT 6 2 3 8 4 1 5 7`).OK(`A002`)
		c.C(`A003 SORT (REVERSE DISPLAYTO) US-ASCII ALL`).S(`* SORT 7 5 1 4 8 3 2 6`).OK(`A003`)
	})
}

// A comment after an address without a display name is its name, as in its ENVELOPE.
func TestSortDisplayFromUsesTheCommentName(t *testing.T) {
	runOneToOneTestWithAuth(t, defaultServerOptions(t), func(c *testConnection, s *testSession) {
		createImaptestMailbox(t, s,
			imaptestMessage{"From: zed@example.com (Bob)\r\n", ""},
			imaptestMessage{"From: \"Carl\" <aaa@example.com>\r\n", ""},
			imaptestMessage{"From: \"\" <alice@example.com>\r\n", ""},
		)

		c.C(`A001 SELECT imaptest`).OK(`A001`)
		c.C(`A002 SORT (DISPLAYFROM) US-ASCII ALL`).S(`* SORT 3 1 2`).OK(`A002`)
	})
}
