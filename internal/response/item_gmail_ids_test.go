package response

import (
	"math"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestItemGmailIDs(t *testing.T) {
	assert.Equal(t, "X-GM-MSGID 1278455344230334865", ItemGmailMsgID(1278455344230334865).String())
	assert.Equal(t, "X-GM-THRID 1266894439832287888", ItemGmailThrID(1266894439832287888).String())
}

// The IDs are unsigned 64-bit numbers, sent in full and unquoted.
func TestItemGmailIDsRange(t *testing.T) {
	assert.Equal(t, "X-GM-MSGID 18446744073709551615", ItemGmailMsgID(math.MaxUint64).String())
	assert.Equal(t, "X-GM-THRID 0", ItemGmailThrID(0).String())
}

func TestItemGmailIDsInFetch(t *testing.T) {
	fetch := Fetch(1).WithItems(ItemGmailMsgID(5), ItemGmailThrID(6))

	assert.Equal(t, "* 1 FETCH (X-GM-MSGID 5 X-GM-THRID 6)", fetch.String())
}
