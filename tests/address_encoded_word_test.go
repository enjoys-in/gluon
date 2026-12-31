package tests

import (
	"fmt"
	"testing"

	"github.com/ProtonMail/gluon/rfc5322"
	"github.com/stretchr/testify/require"
)

// An encoded word in a charset that cannot be decoded is kept as written instead of failing the whole header.
func TestAddressWithUndecodableEncodedWord(t *testing.T) {
	addresses, err := rfc5322.ParseAddressList(`=?x-unknown-charset?Q?Bob?= <bob@example.com>, alice@example.com`)
	require.NoError(t, err)
	require.Len(t, addresses, 2)
	require.Equal(t, "=?x-unknown-charset?Q?Bob?=", addresses[0].Name)
	require.Equal(t, "bob@example.com", addresses[0].Address)

	addresses, err = rfc5322.ParseAddressList(`=?utf-8?Q?J=C3=B6rg?= <jorg@example.com>`)
	require.NoError(t, err)
	require.Equal(t, "Jörg", addresses[0].Name)

	runOneToOneTestWithAuth(t, defaultServerOptions(t), func(c *testConnection, _ *testSession) {
		literal := "From: =?x-unknown-charset?Q?Bob?= <bob@example.com>\r\nDate: 01 Jan 2026 10:00:00 +0000\r\nSubject: s\r\n\r\nbody\r\n"

		c.C(fmt.Sprintf("A001 APPEND INBOX {%d+}\r\n%s", len(literal), literal)).OK(`A001`)
	})
}
