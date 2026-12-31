package tests

import (
	"testing"
)

type copyFromReadOnlyOption struct{}

func (copyFromReadOnlyOption) apply(options *serverOptions) {
	options.copyFromReadOnly = true
}

// withCopyFromReadOnly lets COPY copy messages out of a mailbox selected read-only.
func withCopyFromReadOnly() serverOption {
	return copyFromReadOnlyOption{}
}

func TestCopyFromReadOnlyRefusedByDefault(t *testing.T) {
	runOneToOneTestWithAuth(t, defaultServerOptions(t), func(c *testConnection, _ *testSession) {
		c.C("A001 CREATE Archive").OK("A001")
		c.doAppend("INBOX", buildRFC5322TestLiteral("To: 1@pm.me")).expect("OK")

		c.C("A002 EXAMINE INBOX").OK("A002")
		c.C("A003 COPY 1 Archive").NO("A003")
		c.C("A004 UID COPY 1 Archive").NO("A004")
	})
}

func TestCopyFromReadOnly(t *testing.T) {
	runOneToOneTestWithAuth(t, defaultServerOptions(t, withCopyFromReadOnly()), func(c *testConnection, _ *testSession) {
		c.C("A001 CREATE Archive").OK("A001")
		c.doAppend("INBOX", buildRFC5322TestLiteral("To: 1@pm.me")).expect("OK")
		c.doAppend("INBOX", buildRFC5322TestLiteral("To: 2@pm.me")).expect("OK")

		c.C("A002 EXAMINE INBOX").OK("A002")

		c.C("A003 COPY 1 Archive").OK("A003")
		c.C("A004 UID COPY 2 Archive").OK("A004")

		c.C("A005 MOVE 1 Archive").NO("A005")
		c.C(`A006 STORE 1 +FLAGS (\Seen)`).NO("A006")

		c.C("A007 STATUS Archive (MESSAGES)").S(`* STATUS "Archive" (MESSAGES 2)`).OK("A007")
		c.C("A008 STATUS INBOX (MESSAGES)").S(`* STATUS "INBOX" (MESSAGES 2)`).OK("A008")
	})
}
