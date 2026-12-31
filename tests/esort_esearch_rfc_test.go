package tests

import (
	"fmt"
	"regexp"
	"testing"
)

// ImapTest "esort": ALL keeps the sort order and writes runs of ascending consecutive numbers as ranges.
func TestESortAllCompressesAscendingRuns(t *testing.T) {
	runOneToOneTestWithAuth(t, defaultServerOptions(t), func(c *testConnection, s *testSession) {
		createImaptestMailbox(t, s,
			imaptestMessage{"Subject: 1\r\n", "Feb 22 10:00:00 2008 +0000"},
			imaptestMessage{"Subject: 2\r\n", "Feb 22 11:00:00 2008 +0000"},
			imaptestMessage{"Subject: 3\r\n", "Feb 22 12:00:00 2008 +0000"},
			imaptestMessage{"Subject: 4\r\n", "Feb 22 13:00:00 2008 +0000"},
			imaptestMessage{"Subject: 5\r\n", "Feb 22 09:00:00 2008 +0000"},
		)

		c.C(`A001 SELECT imaptest`).OK(`A001`)
		c.C(`A002 SORT RETURN (MIN) (ARRIVAL) US-ASCII 1:5`).S(`* ESEARCH (TAG "A002") MIN 5`).OK(`A002`)
		c.C(`A003 SORT RETURN (MAX) (ARRIVAL) US-ASCII 1:5`).S(`* ESEARCH (TAG "A003") MAX 4`).OK(`A003`)
		c.C(`A004 SORT RETURN (ALL) (ARRIVAL) US-ASCII 1:5`).S(`* ESEARCH (TAG "A004") ALL 5,1:4`).OK(`A004`)
		c.C(`A005 SORT RETURN (COUNT) (ARRIVAL) US-ASCII 1:5`).S(`* ESEARCH (TAG "A005") COUNT 5`).OK(`A005`)
		c.C(`A006 SORT RETURN (ALL) (SUBJECT) US-ASCII 1:5`).S(`* ESEARCH (TAG "A006") ALL 1:5`).OK(`A006`)
		c.C(`A007 SORT RETURN (ALL) (REVERSE SUBJECT) US-ASCII 1:5`).S(`* ESEARCH (TAG "A007") ALL 5,4,3,2,1`).OK(`A007`)
		c.C(`A008 UID SORT RETURN (ALL) (SUBJECT) US-ASCII 2,4:5`).S(`* ESEARCH (TAG "A008") UID ALL 2,4:5`).OK(`A008`)
		c.C(`A009 SORT RETURN (ALL) (SUBJECT) US-ASCII SUBJECT nothing`).S(`* ESEARCH (TAG "A009")`).OK(`A009`)
	})
}

var esearchModSeqRegexp = regexp.MustCompile(`MODSEQ \((\d+)\)`)

// ImapTest "esearch-condstore": with only MIN or MAX, MODSEQ is that of the messages returned (RFC 7162 section 3.1.5).
func TestESearchModSeqOfMinAndMax(t *testing.T) {
	runOneToOneTestWithAuth(t, defaultServerOptions(t), func(c *testConnection, s *testSession) {
		for i := 1; i <= 4; i++ {
			c.doAppend("INBOX", fmt.Sprintf("Date: Fri, 22 Feb 2008 10:00:00 +0000\r\nFrom: a@b.c\r\nSubject: %v\r\n\r\nbody", i)).expect("OK")
		}

		c.C(`A000 SELECT INBOX`).OK(`A000`)
		c.doCommand(`FETCH 1 MODSEQ`)

		modSeqs := make(map[int]uint64)
		for _, seq := range []int{1, 3, 2, 4} {
			modSeqs[seq] = findModSeq(t, esearchModSeqRegexp, c.doCommand(fmt.Sprintf(`STORE %v +FLAGS (\Seen)`, seq)))
		}

		c.C(`A001 SEARCH RETURN (MIN) 1:3 MODSEQ "/flags/\\seen" all 1`).S(fmt.Sprintf(`* ESEARCH (TAG "A001") MIN 1 MODSEQ %v`, modSeqs[1])).OK(`A001`)
		c.C(`A002 SEARCH RETURN (MAX) 1:3 MODSEQ "/flags/\\seen" all 1`).S(fmt.Sprintf(`* ESEARCH (TAG "A002") MAX 3 MODSEQ %v`, modSeqs[3])).OK(`A002`)
		c.C(`A003 SEARCH RETURN () 1:3 MODSEQ "/flags/\\seen" all 1`).S(fmt.Sprintf(`* ESEARCH (TAG "A003") ALL 1:3 MODSEQ %v`, modSeqs[2])).OK(`A003`)
		c.C(`A004 SEARCH RETURN (MIN MAX) 2:3 MODSEQ "/flags/\\seen" all 1`).S(fmt.Sprintf(`* ESEARCH (TAG "A004") MIN 2 MAX 3 MODSEQ %v`, modSeqs[2])).OK(`A004`)
		c.Cf(`A005 SEARCH RETURN (ALL) 2:3 MODSEQ "/flags/\\seen" all %v`, modSeqs[3]).S(fmt.Sprintf(`* ESEARCH (TAG "A005") ALL 2:3 MODSEQ %v`, modSeqs[2])).OK(`A005`)
		c.Cf(`A006 SEARCH RETURN (ALL) 2:3 MODSEQ "/flags/\\seen" all %v`, modSeqs[2]).S(fmt.Sprintf(`* ESEARCH (TAG "A006") ALL 2 MODSEQ %v`, modSeqs[2])).OK(`A006`)
		c.Cf(`A007 SEARCH RETURN (ALL) 2:3 MODSEQ "/flags/\\seen" all %v`, modSeqs[4]).S(`* ESEARCH (TAG "A007")`).OK(`A007`)

		// MIN with COUNT reports the highest of all the messages found; UID MIN that of the lowest UID.
		c.C(`A008 SEARCH RETURN (MIN COUNT) 1:3 MODSEQ 1`).S(fmt.Sprintf(`* ESEARCH (TAG "A008") MIN 1 COUNT 3 MODSEQ %v`, modSeqs[2])).OK(`A008`)
		c.C(`A009 UID SEARCH RETURN (MIN) 1:3 MODSEQ 1`).S(fmt.Sprintf(`* ESEARCH (TAG "A009") UID MIN 1 MODSEQ %v`, modSeqs[1])).OK(`A009`)
		c.C(`A010 SEARCH RETURN (MAX) 1:3 MODSEQ 1`).S(fmt.Sprintf(`* ESEARCH (TAG "A010") MAX 3 MODSEQ %v`, modSeqs[3])).OK(`A010`)

		// Without MODSEQ in the search there is no MODSEQ in the result.
		c.C(`A011 SEARCH RETURN (MIN) 1:3`).S(`* ESEARCH (TAG "A011") MIN 1`).OK(`A011`)
		c.C(`A012 SEARCH 1:3 MODSEQ 1`).S(fmt.Sprintf(`* SEARCH 1 2 3 (MODSEQ %v)`, modSeqs[2])).OK(`A012`)
	})
}
