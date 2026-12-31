package tests

import (
	"fmt"
	"testing"
)

const rfc822InnerMessage = "From: sub@domain.org\r\n" +
	"Date: Sun, 12 Aug 2012 12:34:56 +0300\r\n" +
	"Subject: submsg\r\n" +
	"\r\n" +
	"Hello world\r\n"

const rfc822OuterHeader = "From: user@domain.org\r\n" +
	"Date: Sat, 24 Mar 2007 23:00:00 +0200\r\n" +
	"Mime-Version: 1.0\r\n" +
	"Content-Type: message/rfc822\r\n" +
	"\r\n"

const rfc822MiddleHeader = "From: user2@domain.org\r\n" +
	"Date: Fri, 23 Mar 2007 11:22:33 +0200\r\n" +
	"Mime-Version: 1.0\r\n" +
	"Content-Type: message/rfc822\r\n" +
	"\r\n"

const rfc822DigestHeader = "From: sub@domain.org\r\n" +
	"Date: Sun, 12 Aug 2012 12:34:56 +0300\r\n" +
	"Subject: submsg\r\n" +
	"Content-Type: multipart/digest; boundary=\"foo\"\r\n" +
	"\r\n"

const rfc822DigestBody = "prologue\r\n" +
	"\r\n" +
	"--foo \r\n" +
	"\r\n" +
	"From: m1@example.com\r\n" +
	"Subject: m1\r\n" +
	"\r\n" +
	"m1 body\r\n" +
	"\r\n" +
	"--foo \r\n" +
	"X-Mime: m2 header\r\n" +
	"\r\n" +
	"From: m2@example.com\r\n" +
	"Subject: m2\r\n" +
	"\r\n" +
	"m2 body\r\n" +
	"\r\n" +
	"--foo--\r\n" +
	"\r\n" +
	"epilogue\r\n"

func expectBodySection(c *testConnection, tag, section, want string) {
	c.C(fmt.Sprintf("%v FETCH 1 (BODY.PEEK[%v])", tag, section))
	c.S(fmt.Sprintf("* 1 FETCH (BODY[%v] {%v}\r\n%v)", section, len(want), want))
	c.OK(tag)
}

// RFC 3501 section 6.4.5: the body of a message whose type is message/rfc822 is part 1, and the parts of a
// message/rfc822 part are the parts of the message it holds.
func TestFetchTopLevelMessageRFC822Parts(t *testing.T) {
	runOneToOneTestWithAuth(t, defaultServerOptions(t), func(c *testConnection, _ *testSession) {
		c.doAppend("INBOX", rfc822OuterHeader+rfc822InnerMessage).expect("OK")
		c.C(`A000 SELECT INBOX`).OK(`A000`)

		expectBodySection(c, "A001", "TEXT", rfc822InnerMessage)
		expectBodySection(c, "A002", "1", rfc822InnerMessage)
		expectBodySection(c, "A003", "1.1", "Hello world\r\n")
		expectBodySection(c, "A004", "1.HEADER", "From: sub@domain.org\r\nDate: Sun, 12 Aug 2012 12:34:56 +0300\r\nSubject: submsg\r\n\r\n")
		expectBodySection(c, "A005", "1.HEADER.FIELDS (FROM SUBJECT X-FOO)", "From: sub@domain.org\r\nSubject: submsg\r\n\r\n")
		expectBodySection(c, "A006", "1.HEADER.FIELDS.NOT (FROM SUBJECT X-FOO)", "Date: Sun, 12 Aug 2012 12:34:56 +0300\r\n\r\n")
		expectBodySection(c, "A007", "1.TEXT", "Hello world\r\n")

		c.C(`A008 FETCH 1 (BODY.PEEK[1.2])`).NO(`A008`)
		c.C(`A009 FETCH 1 (BODY.PEEK[2])`).NO(`A009`)
		c.C(`A010 FETCH 1 (BODY.PEEK[1.1.1])`).NO(`A010`)
	})
}

func TestFetchNestedMessageRFC822Parts(t *testing.T) {
	runOneToOneTestWithAuth(t, defaultServerOptions(t), func(c *testConnection, _ *testSession) {
		c.doAppend("INBOX", rfc822OuterHeader+rfc822MiddleHeader+rfc822InnerMessage).expect("OK")
		c.C(`A000 SELECT INBOX`).OK(`A000`)

		expectBodySection(c, "A001", "TEXT", rfc822MiddleHeader+rfc822InnerMessage)
		expectBodySection(c, "A002", "1", rfc822MiddleHeader+rfc822InnerMessage)
		expectBodySection(c, "A003", "1.1", rfc822InnerMessage)
		expectBodySection(c, "A004", "1.HEADER", rfc822MiddleHeader)
		expectBodySection(c, "A005", "1.TEXT", rfc822InnerMessage)
		expectBodySection(c, "A006", "1.1.1", "Hello world\r\n")
		expectBodySection(c, "A007", "1.1.HEADER", "From: sub@domain.org\r\nDate: Sun, 12 Aug 2012 12:34:56 +0300\r\nSubject: submsg\r\n\r\n")
		expectBodySection(c, "A008", "1.1.TEXT", "Hello world\r\n")

		c.C(`A009 FETCH 1 (BODY.PEEK[1.2])`).NO(`A009`)
		c.C(`A010 FETCH 1 (BODY.PEEK[1.1.2])`).NO(`A010`)
	})
}

// RFC 2046 section 5.1.5: a part of a multipart/digest without a Content-Type is a message/rfc822.
func TestFetchMessageRFC822HoldingDigest(t *testing.T) {
	runOneToOneTestWithAuth(t, defaultServerOptions(t), func(c *testConnection, _ *testSession) {
		c.doAppend("INBOX", rfc822OuterHeader+rfc822DigestHeader+rfc822DigestBody).expect("OK")
		c.C(`A000 SELECT INBOX`).OK(`A000`)

		m1 := "From: m1@example.com\r\nSubject: m1\r\n\r\nm1 body\r\n"
		m2 := "From: m2@example.com\r\nSubject: m2\r\n\r\nm2 body\r\n"

		expectBodySection(c, "A001", "TEXT", rfc822DigestHeader+rfc822DigestBody)
		expectBodySection(c, "A002", "1", rfc822DigestHeader+rfc822DigestBody)
		expectBodySection(c, "A003", "1.HEADER", rfc822DigestHeader)
		expectBodySection(c, "A004", "1.TEXT", rfc822DigestBody)
		expectBodySection(c, "A005", "1.1", m1)
		expectBodySection(c, "A006", "1.1.MIME", "\r\n")
		expectBodySection(c, "A007", "1.1.HEADER", "From: m1@example.com\r\nSubject: m1\r\n\r\n")
		expectBodySection(c, "A008", "1.1.TEXT", "m1 body\r\n")
		expectBodySection(c, "A009", "1.2", m2)
		expectBodySection(c, "A010", "1.2.MIME", "X-Mime: m2 header\r\n\r\n")
		expectBodySection(c, "A011", "1.2.HEADER", "From: m2@example.com\r\nSubject: m2\r\n\r\n")
		expectBodySection(c, "A012", "1.2.TEXT", "m2 body\r\n")

		c.C(`A013 FETCH 1 (BODY.PEEK[1.3])`).NO(`A013`)

		c.C(`A014 FETCH 1 (BODYSTRUCTURE)`)
		c.S(`* 1 FETCH (BODYSTRUCTURE ("message" "rfc822" NIL NIL NIL "7BIT" 296 ` +
			`("Sun, 12 Aug 2012 12:34:56 +0300" "submsg" ((NIL NIL "sub" "domain.org")) ((NIL NIL "sub" "domain.org")) ((NIL NIL "sub" "domain.org")) NIL NIL NIL NIL NIL) ` +
			`(("message" "rfc822" NIL NIL NIL "7BIT" 46 (NIL "m1" ((NIL NIL "m1" "example.com")) ((NIL NIL "m1" "example.com")) ((NIL NIL "m1" "example.com")) NIL NIL NIL NIL NIL) ("text" "plain" NIL NIL NIL "7BIT" 9 1 NIL NIL NIL NIL) 4 NIL NIL NIL NIL)` +
			`("message" "rfc822" NIL NIL NIL "7BIT" 46 (NIL "m2" ((NIL NIL "m2" "example.com")) ((NIL NIL "m2" "example.com")) ((NIL NIL "m2" "example.com")) NIL NIL NIL NIL NIL) ("text" "plain" NIL NIL NIL "7BIT" 9 1 NIL NIL NIL NIL) 4 NIL NIL NIL NIL) ` +
			`"digest" ("boundary" "foo") NIL NIL NIL) 25 NIL NIL NIL NIL))`)
		c.OK(`A014`)
	})
}

const binaryBase64TestMessage = "From: user@domain.org\r\n" +
	"Date: Sat, 24 Mar 2007 23:00:00 +0200\r\n" +
	"Mime-Version: 1.0\r\n" +
	"Content-Type: multipart/mixed; boundary=\"foo\r\n bar\"\r\n" +
	"\r\n" +
	"Root MIME prologue\r\n" +
	"\r\n" +
	"--foo bar\r\n" +
	"Content-Type: text/x-myown; charset=us-ascii\r\n" +
	"Content-Transfer-Encoding: base64\r\n" +
	"\r\n" +
	"\r\n" +
	"aGVs\r\n" +
	"bG8gd29y\r\n" +
	"bGQ=\r\n" +
	"\r\n" +
	"--foo bar\r\n" +
	"Content-Type: text/x-myown; charset=us-ascii\r\n" +
	"Content-Transfer-Encoding: base64\r\n" +
	"\r\n" +
	"  aGVs    \r\n" +
	" bG8g  \r\n" +
	"   d29y  \t \r\n" +
	"    bGQ= \r\n" +
	"\r\n" +
	"\r\n" +
	"--foo bar\r\n" +
	"Content-Type: text/x-myown; charset=us-ascii\r\n" +
	"Content-Transfer-Encoding: base64\r\n" +
	"\r\n" +
	"aGVsbG8g\r\n" +
	"dG8geW91IHRv\r\n" +
	"bw==\r\n" +
	"\r\n" +
	"--foo bar\r\n" +
	"Content-Type: text/x-myown; charset=us-ascii\r\n" +
	"Content-Transfer-Encoding: base64\r\n" +
	"\r\n" +
	"aGVsbG8gdG8gZXZlcnlvbmUh\r\n" +
	"--foo bar\r\n" +
	"Content-Type: text/x-myown; charset=us-ascii\r\n" +
	"Content-Transfer-Encoding: Base64\r\n" +
	"\r\n" +
	"YWJj ZGVm\r\n" +
	"Zw\r\n" +
	"--foo bar\r\n" +
	"Content-Type: text/x-myown; charset=us-ascii\r\n" +
	"Content-Transfer-Encoding: base64\r\n" +
	"\r\n" +
	"aGk=\r\n" +
	"IGlnbm9yZWQ=\r\n" +
	"--foo bar--\r\n" +
	"Root MIME epilogue\r\n"

// RFC 2045 section 6.8: characters outside the base64 alphabet, such as spaces around the lines, are ignored, and
// the data ends at the first "=".
func TestBinaryFetchLenientBase64(t *testing.T) {
	runOneToOneTestWithAuth(t, defaultServerOptions(t), func(c *testConnection, _ *testSession) {
		c.doAppend("INBOX", binaryBase64TestMessage).expect("OK")
		c.C(`A000 SELECT INBOX`).OK(`A000`)

		c.C(`A001 FETCH 1 (BINARY.PEEK[1] BINARY.PEEK[2] BINARY.PEEK[3] BINARY.PEEK[4])`)
		c.S("* 1 FETCH (BINARY[1] {11}\r\nhello world BINARY[2] {11}\r\nhello world BINARY[3] {16}\r\nhello to you too BINARY[4] {18}\r\nhello to everyone!)")
		c.OK(`A001`)

		c.C(`A002 FETCH 1 (BINARY.SIZE[1] BINARY.SIZE[2] BINARY.SIZE[3] BINARY.SIZE[4])`)
		c.S(`* 1 FETCH (BINARY.SIZE[1] 11 BINARY.SIZE[2] 11 BINARY.SIZE[3] 16 BINARY.SIZE[4] 18)`)
		c.OK(`A002`)

		c.C(`A003 FETCH 1 (BINARY.SIZE[2] BINARY.PEEK[2]<2.5>)`)
		c.S("* 1 FETCH (BINARY.SIZE[2] 11 BINARY[2]<2> {5}\r\nllo w)")
		c.OK(`A003`)

		// The padding may be missing.
		c.C(`A004 FETCH 1 (BINARY.SIZE[5] BINARY.PEEK[5])`).S("* 1 FETCH (BINARY.SIZE[5] 7 BINARY[5] {7}\r\nabcdefg)").OK(`A004`)

		c.C(`A005 FETCH 1 (BINARY.SIZE[6] BINARY.PEEK[6])`).S("* 1 FETCH (BINARY.SIZE[6] 2 BINARY[6] {2}\r\nhi)").OK(`A005`)

		// The encoded body is not changed.
		c.C(`A006 FETCH 1 (BODY.PEEK[2])`).S("* 1 FETCH (BODY[2] {47}\r\n  aGVs    \r\n bG8g  \r\n   d29y  \t \r\n    bGQ= \r\n\r\n)").OK(`A006`)

		c.C(`A007 FETCH 1 (BINARY.PEEK[7])`).NO(`A007`)
	})
}
