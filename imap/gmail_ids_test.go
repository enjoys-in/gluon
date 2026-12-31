package imap

import (
	"testing"

	"github.com/stretchr/testify/require"
)

// The X-GM-MSGID of a message must not change between versions: the values are fixed, the first two being the FNV-1a
// test vectors.
func TestGmailMessageID(t *testing.T) {
	require.Equal(t, uint64(14695981039346656037), GmailMessageID(""))
	require.Equal(t, uint64(12638187200555641996), GmailMessageID("a"))
	require.Equal(t, uint64(4820506563221474685), GmailMessageID("msg-root"))
	require.NotEqual(t, GmailMessageID("msg-root"), GmailMessageID("msg-reply"))
}
