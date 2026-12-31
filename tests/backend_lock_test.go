package tests

import (
	"context"
	"testing"
	"time"

	"github.com/ProtonMail/gluon/connector"
	"github.com/ProtonMail/gluon/imap"
	"github.com/stretchr/testify/require"
)

type slowRenameConnector struct {
	*connector.Dummy

	entered chan struct{}
	release chan struct{}
}

func (c *slowRenameConnector) UpdateMailboxName(ctx context.Context, cache connector.IMAPStateWrite, mboxID imap.MailboxID, newName []string) error {
	close(c.entered)
	<-c.release

	return c.Dummy.UpdateMailboxName(ctx, cache, mboxID, newName)
}

type slowRenameConnectorBuilder struct {
	conn *slowRenameConnector
}

func (b *slowRenameConnectorBuilder) New(usernames []string, password []byte, period time.Duration, flags, permFlags, attrs imap.FlagSet) Connector {
	b.conn = &slowRenameConnector{
		Dummy:   connector.NewDummy(usernames, password, period, flags, permFlags, attrs),
		entered: make(chan struct{}),
		release: make(chan struct{}),
	}

	return b.conn
}

// A RENAME holds the user's database while the connector renames the mailbox. A connector that meanwhile asks the
// server about a mailbox waits for that database, and must not block every new login (upstream issue #502).
func TestSlowConnectorDoesNotBlockLogins(t *testing.T) {
	builder := &slowRenameConnectorBuilder{}

	runOneToOneTestWithAuth(t, defaultServerOptions(t, withConnectorBuilder(builder)), func(c *testConnection, s *testSession) {
		c.C(`A001 CREATE Folder`).OK(`A001`)

		renamed := make(chan struct{})

		go func() {
			defer close(renamed)
			c.C(`A002 RENAME Folder Other`).OK(`A002`)
		}()

		<-builder.conn.entered

		lookedUp := make(chan struct{})

		go func() {
			defer close(lookedUp)
			_, _ = s.server.GetUserMailboxByName(context.Background(), s.userIDs["user"], []string{"Other"})
		}()

		// Leave the lookup time to start waiting for the database.
		time.Sleep(200 * time.Millisecond)

		release := time.AfterFunc(5*time.Second, func() { close(builder.conn.release) })

		start := time.Now()

		other := s.newConnection()
		other.C(`B001 LOGIN user pass`).OK(`B001`)

		require.Less(t, time.Since(start), 3*time.Second, "the login waited for the slow connector")

		if release.Stop() {
			close(builder.conn.release)
		}

		<-renamed
		<-lookedUp

		other.C(`B002 LOGOUT`).OK(`B002`)
	})
}
