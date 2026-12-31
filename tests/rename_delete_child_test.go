package tests

import (
	"testing"
)

// Deleting a child of a renamed mailbox records its subscription under the new name; the row left for the old name
// with the same remote ID made that fail.
func TestDeleteChildOfRenamedMailbox(t *testing.T) {
	runOneToOneTestWithAuth(t, defaultServerOptions(t), func(c *testConnection, s *testSession) {
		c.C(`A001 CREATE a/b`).OK(`A001`)
		c.C(`A002 SUBSCRIBE a/b`).OK(`A002`)
		c.C(`A003 RENAME a x`).OK(`A003`)
		c.C(`A004 DELETE x/b`).OK(`A004`)

		s.flush("user")

		c.C(`A005 LIST "" "x*"`).S(`* LIST (\HasNoChildren \Unmarked) "/" "x"`).OK(`A005`)
		c.C(`A006 CREATE x/b`).OK(`A006`)
		c.C(`A007 LSUB "" "x/*"`).OK(`A007`)
	})
}
