package tests

import (
	"fmt"
	"testing"
	"time"
)

// ENVELOPE address lists follow RFC 3501 section 7.4.2, checked against the Dovecot ImapTest fetch-envelope script.
func TestFetchEnvelopeAddressForms(t *testing.T) {
	const date = "Date: Thu, 15 Feb 2007 01:02:03 +0200\r\n"

	messages := []struct {
		header   string
		envelope string
	}{
		{
			header: date + "From: user@domain (Real Name)\r\nTo: group: g1@d1.org, g2@d2.org;, group2: g3@d3.org;\r\nCc: group:;, group2: (foo) ;\r\n",
			envelope: `("Thu, 15 Feb 2007 01:02:03 +0200" NIL (("Real Name" NIL "user" "domain")) (("Real Name" NIL "user" "domain")) (("Real Name" NIL "user" "domain")) ` +
				`((NIL NIL "group" NIL)(NIL NIL "g1" "d1.org")(NIL NIL "g2" "d2.org")(NIL NIL NIL NIL)(NIL NIL "group2" NIL)(NIL NIL "g3" "d3.org")(NIL NIL NIL NIL)) ` +
				`((NIL NIL "group" NIL)(NIL NIL NIL NIL)(NIL NIL "group2" NIL)(NIL NIL NIL NIL)) NIL NIL NIL)`,
		},
		{
			header:   date + "From: user@domain (Real Name)\r\nSender: \r\nReply-To: \r\n",
			envelope: `("Thu, 15 Feb 2007 01:02:03 +0200" NIL (("Real Name" NIL "user" "domain")) (("Real Name" NIL "user" "domain")) (("Real Name" NIL "user" "domain")) NIL NIL NIL NIL NIL)`,
		},
		{
			header:   date + "From: <@route:user@domain>\r\n",
			envelope: `("Thu, 15 Feb 2007 01:02:03 +0200" NIL ((NIL "@route" "user" "domain")) ((NIL "@route" "user" "domain")) ((NIL "@route" "user" "domain")) NIL NIL NIL NIL NIL)`,
		},
		{
			header:   date + "From: Name <user@domain> (not the name)\r\nSender: user@domain\r\nTo: a@x.org, b@x.org\r\n",
			envelope: `("Thu, 15 Feb 2007 01:02:03 +0200" NIL (("Name" NIL "user" "domain")) ((NIL NIL "user" "domain")) (("Name" NIL "user" "domain")) ((NIL NIL "a" "x.org")(NIL NIL "b" "x.org")) NIL NIL NIL NIL)`,
		},
	}

	runOneToOneTestWithAuth(t, defaultServerOptions(t), func(c *testConnection, s *testSession) {
		mailboxID := s.mailboxCreated("user", []string{"mbox1"})

		for _, message := range messages {
			s.messageCreated("user", mailboxID, []byte(message.header+"\r\nbody"), time.Now())
		}

		s.flush("user")

		c.C(`A001 SELECT mbox1`).OK(`A001`)

		for i, message := range messages {
			c.C(fmt.Sprintf(`A002 FETCH %d (ENVELOPE)`, i+1))
			c.S(fmt.Sprintf(`* %d FETCH (ENVELOPE %s)`, i+1, message.envelope))
			c.OK(`A002`)
		}
	})
}
