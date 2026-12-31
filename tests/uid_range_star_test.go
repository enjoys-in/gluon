package tests

import (
	"testing"
)

// RFC 3501 section 6.4.8: a UID range N:* always includes the last message, even if N is higher than any UID.
func TestUIDRangeStarPastTheEnd(t *testing.T) {
	runOneToOneTestWithAuth(t, defaultServerOptions(t), func(c *testConnection, _ *testSession) {
		for i := 0; i < 3; i++ {
			c.doAppend("INBOX", buildRFC5322TestLiteral("To: 1@pm.me")).expect("OK")
		}

		c.C(`A001 SELECT INBOX`).OK(`A001`)

		c.C(`A002 UID FETCH 100:* (UID)`).S(`* 3 FETCH (UID 3)`).OK(`A002`)
		c.C(`A003 UID FETCH *:100 (UID)`).S(`* 3 FETCH (UID 3)`).OK(`A003`)
		c.C(`A004 UID SEARCH UID 100:*`).S(`* SEARCH 3`).OK(`A004`)
		c.C(`A005 UID FETCH 2:* (UID)`).S(`* 2 FETCH (UID 2)`, `* 3 FETCH (UID 3)`).OK(`A005`)

		// A UID past the end without * still matches nothing.
		c.C(`A006 UID FETCH 100:200 (UID)`).OK(`A006`)
		c.C(`A007 UID SEARCH UID 100`).S(`* SEARCH`).OK(`A007`)
	})
}
