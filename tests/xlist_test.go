package tests

import (
	"testing"
)

type xlistOption struct{}

func (xlistOption) apply(options *serverOptions) {
	options.xlist = true
}

// withXList offers Gmail's XLIST command.
func withXList() serverOption {
	return xlistOption{}
}

func TestXListNotOfferedByDefault(t *testing.T) {
	runOneToOneTestWithAuth(t, defaultServerOptions(t), func(c *testConnection, _ *testSession) {
		c.C("A001 CAPABILITY").Sx(`^\* CAPABILITY `).OK("A001")
		c.C(`A002 XLIST "" "*"`).BAD("A002")
	})
}

func TestXList(t *testing.T) {
	runOneToOneTestWithAuth(t, defaultServerOptions(t, withXList()), func(c *testConnection, _ *testSession) {
		c.C("A001 CAPABILITY").Sx(` XLIST`).OK("A001")

		c.C(`A002 CREATE Spam (USE (\Junk))`).OK("A002")
		c.C(`A003 CREATE Everything (USE (\All))`).OK("A003")
		c.C(`A004 CREATE Starred (USE (\Flagged))`).OK("A004")
		c.C(`A005 CREATE Sent (USE (\Sent))`).OK("A005")
		c.C(`A006 CREATE Work`).OK("A006")

		c.C(`A007 XLIST "" "*"`)
		c.S(
			`* XLIST (\HasNoChildren \Inbox \Unmarked) "/" "INBOX"`,
			`* XLIST (\HasNoChildren \Spam \Unmarked) "/" "Spam"`,
			`* XLIST (\AllMail \HasNoChildren \Unmarked) "/" "Everything"`,
			`* XLIST (\HasNoChildren \Starred \Unmarked) "/" "Starred"`,
			`* XLIST (\HasNoChildren \Sent \Unmarked) "/" "Sent"`,
			`* XLIST (\HasNoChildren \Unmarked) "/" "Work"`,
		)
		c.OK("A007")

		c.C(`A008 XLIST "" "Sp%"`).S(`* XLIST (\HasNoChildren \Spam \Unmarked) "/" "Spam"`).OK("A008")

		c.C(`A009 LIST "" "Spam"`).S(`* LIST (\HasNoChildren \Junk \Unmarked) "/" "Spam"`).OK("A009")
	})
}
