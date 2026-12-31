package tests

import (
	"testing"

	"github.com/stretchr/testify/require"
)

// A group with a quoted display name made the whole address list NIL in ENVELOPE (upstream issue #482).
func TestEnvelopeQuotedGroupDisplayName(t *testing.T) {
	runOneToOneTestWithAuth(t, defaultServerOptions(t), func(c *testConnection, _ *testSession) {
		c.doAppend("INBOX", buildRFC5322TestLiteral(
			"To: \"undisclosed-recipients (utajeni adresati)\":;\r\nCc: \"Team: \\\"One\\\"\":alice@example.com, \"Bob\" <bob@example.com>;",
		)).expect("OK")

		c.C(`A001 SELECT INBOX`).OK(`A001`)

		c.C(`A002 FETCH 1 (ENVELOPE)`)
		envelope := string(c.read())
		c.OK(`A002`)

		require.Contains(t, envelope, `((NIL NIL "undisclosed-recipients (utajeni adresati)" NIL)(NIL NIL NIL NIL)) `+
			`((NIL NIL "Team: \"One\"" NIL)(NIL NIL "alice" "example.com")("Bob" NIL "bob" "example.com")(NIL NIL NIL NIL))`)
	})
}
