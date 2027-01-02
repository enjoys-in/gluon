package tests

import (
	"testing"

	"github.com/ProtonMail/gluon/imap"
	"github.com/stretchr/testify/require"
)

// MailboxUpdatedOrCreated gives an existing mailbox the update's attributes: a mailbox created without a special use
// (a database made before the connector gave one) gets it, and one that loses it drops it.
func TestMailboxUpdatedOrCreatedUpdatesAttributes(t *testing.T) {
	runOneToOneTestWithAuth(t, defaultServerOptions(t), func(c *testConnection, s *testSession) {
		sent := s.mailboxCreatedWithAttributes("user", []string{"Sent"}, imap.NewFlagSet())
		other := s.mailboxCreatedWithAttributes("user", []string{"Other"}, imap.NewFlagSet(imap.AttrSent))
		s.flush("user")

		c.C(`A001 LIST (SPECIAL-USE) "" "*"`)
		c.S(`* LIST (\HasNoChildren \Sent \Unmarked) "/" "Other"`)
		c.OK(`A001`)

		update := func(id imap.MailboxID, name string, attrs imap.FlagSet) {
			require.NoError(t, s.conns[s.userIDs["user"]].MailboxUpdatedOrCreated(imap.Mailbox{
				ID:             id,
				Name:           []string{name},
				Flags:          defaultFlags,
				PermanentFlags: defaultPermanentFlags,
				Attributes:     attrs,
			}))
		}

		update(sent, "Sent", imap.NewFlagSet(imap.AttrSent))
		update(other, "Other", imap.NewFlagSet())
		s.flush("user")

		c.C(`A002 LIST (SPECIAL-USE) "" "*"`)
		c.S(`* LIST (\HasNoChildren \Sent \Unmarked) "/" "Sent"`)
		c.OK(`A002`)

		c.C(`A003 LIST "" "Other"`)
		c.S(`* LIST (\HasNoChildren \Unmarked) "/" "Other"`)
		c.OK(`A003`)

		// The same attributes again change nothing; a new mailbox is created with its attributes.
		update(sent, "Sent", imap.NewFlagSet(imap.AttrSent))
		update(imap.MailboxID("new-trash"), "Trash", imap.NewFlagSet(imap.AttrTrash))
		s.flush("user")

		c.C(`A004 LIST (SPECIAL-USE) "" "*"`)
		c.S(`* LIST (\HasNoChildren \Sent \Unmarked) "/" "Sent"`,
			`* LIST (\HasNoChildren \Trash \Unmarked) "/" "Trash"`)
		c.OK(`A004`)
	})
}
