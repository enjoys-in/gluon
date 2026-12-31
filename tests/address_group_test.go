package tests

import (
	"net/mail"
	"testing"

	"github.com/ProtonMail/gluon/rfc5322"
	"github.com/stretchr/testify/require"
)

// Every member of a group is returned, whatever whitespace follows the commas.
func TestParseAddressListGroupMembers(t *testing.T) {
	alice := &mail.Address{Address: "alice@example.com"}
	bob := &mail.Address{Address: "bob@example.com"}

	for input, want := range map[string][]*mail.Address{
		`Team:alice@example.com, bob@example.com;`:                       {alice, bob},
		`"Team":alice@example.com, "Bob" <bob@example.com>;`:             {alice, {Name: "Bob", Address: "bob@example.com"}},
		`Team: alice@example.com , , bob@example.com ;`:                  {alice, bob},
		`Team:alice@example.com,(comment) bob@example.com;, carol@x.org`: {alice, bob, {Address: "carol@x.org"}},
		`Team:alice@example.com,;`:                                       {alice},
		`"undisclosed-recipients (utajeni adresati)":;`:                  nil,
	} {
		got, err := rfc5322.ParseAddressList(input)
		require.NoError(t, err, input)

		if want == nil {
			require.Empty(t, got, input)
		} else {
			require.Equal(t, want, got, input)
		}
	}
}
