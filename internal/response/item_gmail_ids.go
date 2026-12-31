package response

import "strconv"

type itemGmailID struct {
	name string
	id   uint64
}

// ItemGmailMsgID is the X-GM-MSGID fetch item (X-GM-EXT-1).
func ItemGmailMsgID(id uint64) *itemGmailID {
	return &itemGmailID{name: "X-GM-MSGID", id: id}
}

// ItemGmailThrID is the X-GM-THRID fetch item (X-GM-EXT-1).
func ItemGmailThrID(id uint64) *itemGmailID {
	return &itemGmailID{name: "X-GM-THRID", id: id}
}

func (c *itemGmailID) String() string {
	return c.name + " " + strconv.FormatUint(c.id, 10)
}
