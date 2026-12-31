package tests

import (
	"fmt"
	"testing"
)

type disableAppendValidationOption struct{}

func (disableAppendValidationOption) apply(options *serverOptions) {
	options.disableAppendValidation = true
}

const oldMailWithoutDate = "From: a@example.com, b@example.com\r\nSubject: old\r\n\r\nreceived long ago\r\n"

// A message whose header fields fail the RFC 5322 checks is refused with NO, not BAD (RFC 3501 section 6.3.11).
func TestAppendInvalidMessageIsNo(t *testing.T) {
	runOneToOneTestWithAuth(t, defaultServerOptions(t), func(c *testConnection, _ *testSession) {
		c.C(fmt.Sprintf("A001 APPEND INBOX {%d+}\r\n%s", len(oldMailWithoutDate), oldMailWithoutDate))
		c.Sx(`^A001 NO .*Date`)

		c.C(`A002 STATUS INBOX (MESSAGES)`).S(`* STATUS "INBOX" (MESSAGES 0)`).OK(`A002`)
	})
}

// With WithDisableAppendValidation old mail without Date and Sender is stored (upstream issue #386).
func TestAppendValidationCanBeDisabled(t *testing.T) {
	runOneToOneTestWithAuth(t, defaultServerOptions(t, disableAppendValidationOption{}), func(c *testConnection, _ *testSession) {
		c.C(fmt.Sprintf("A001 APPEND INBOX {%d+}\r\n%s", len(oldMailWithoutDate), oldMailWithoutDate))
		c.Sx(`^A001 OK \[APPENDUID \d+ 1\]`)

		c.C(`A002 SELECT INBOX`).OK(`A002`)
		c.C(`A003 FETCH 1 (ENVELOPE)`)
		c.Sx(`^\* 1 FETCH \(ENVELOPE \(NIL "old" \(\(NIL NIL "a" "example.com"\)\(NIL NIL "b" "example.com"\)\)`)
		c.OK(`A003`)
	})
}
