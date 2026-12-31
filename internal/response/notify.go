package response

import (
	"strconv"
	"strings"
)

type itemNotificationOverflow struct{}

// ItemNotificationOverflow is the NOTIFICATIONOVERFLOW response code: the server stopped the notifications NOTIFY
// asked for (RFC 5465 section 5.8).
func ItemNotificationOverflow() *itemNotificationOverflow {
	return &itemNotificationOverflow{}
}

func (c *itemNotificationOverflow) String() string {
	return "NOTIFICATIONOVERFLOW"
}

type itemBadEvent struct {
	events []string
}

// ItemBadEvent is the BADEVENT response code, which lists the events the server supports (RFC 5465 section 3.1).
func ItemBadEvent(events ...string) *itemBadEvent {
	return &itemBadEvent{events: events}
}

func (c *itemBadEvent) String() string {
	return "BADEVENT (" + strings.Join(c.events, " ") + ")"
}

type metadataEntries struct {
	mailbox string
	entries []string
}

// MetadataEntries is the unsolicited METADATA response that names the changed entries of a mailbox, or of the server
// for the empty name (RFC 5464 section 4.4.2): * METADATA "INBOX" /shared/comment
func MetadataEntries(mailbox string, entries []string) *metadataEntries {
	return &metadataEntries{mailbox: mailbox, entries: entries}
}

func (r *metadataEntries) Send(s Session) error {
	return s.WriteResponse(r.String())
}

func (r *metadataEntries) String() string {
	names := make([]string, 0, len(r.entries))

	for _, entry := range r.entries {
		names = append(names, astring(entry))
	}

	return "* METADATA " + strconv.Quote(r.mailbox) + " " + join(names)
}
