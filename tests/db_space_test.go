package tests

import (
	"context"
	"database/sql"
	"fmt"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ProtonMail/gluon/imap"
	"github.com/ProtonMail/gluon/internal/db_impl/sqlite3"
	"github.com/stretchr/testify/require"
)

func pragmaInt(t *testing.T, path, pragma string) int {
	database, err := sql.Open("sqlite3", "file:"+url.PathEscape(path)+"?mode=ro")
	require.NoError(t, err)

	defer func() { require.NoError(t, database.Close()) }()

	var value int

	query := "PRAGMA " + pragma
	if strings.HasPrefix(pragma, "SELECT") {
		query = pragma
	}

	require.NoError(t, database.QueryRow(query).Scan(&value))

	return value
}

// A new database gives the pages of deleted messages back to the disk instead of keeping them free inside the file
// (upstream issue #453).
func TestDeletedMessagesShrinkTheDatabase(t *testing.T) {
	runOneToOneTestWithAuth(t, defaultServerOptions(t), func(c *testConnection, s *testSession) {
		path := s.userDBPaths[s.userIDs["user"]]

		require.Equal(t, 2, pragmaInt(t, path, "auto_vacuum"), "a new database uses incremental auto_vacuum")

		mboxID := s.mailboxCreated("user", []string{"Archive"})
		subject := strings.Repeat("long subject ", 300)

		messageIDs := s.batchMessageCreated("user", mboxID, 200, func(i int) ([]byte, []string) {
			return []byte(buildRFC5322TestLiteral(fmt.Sprintf("To: %v@pm.me\r\nSubject: %v %v", i, subject, i))), nil
		})
		s.flush("user")

		full := pragmaInt(t, path, "page_count")

		for _, messageID := range messageIDs {
			s.messageDeleted("user", messageID)
		}
		s.flush("user")

		c.C(`A001 STATUS Archive (MESSAGES)`).S(`* STATUS "Archive" (MESSAGES 0)`).OK(`A001`)

		// Deleted messages leave the database when the sessions that could still show them end.
		c.C(`A002 LOGOUT`).OK(`A002`)

		require.Eventually(t, func() bool {
			return pragmaInt(t, path, "SELECT COUNT(*) FROM messages_v2") == 0
		}, 10*time.Second, 50*time.Millisecond)

		require.Less(t, pragmaInt(t, path, "page_count"), full/2, "the database did not shrink from %v pages", full)
		require.Zero(t, pragmaInt(t, path, "freelist_count"))
	})
}

// A database made before auto_vacuum was set is rebuilt with Vacuum(), and left as it is without it.
func TestVacuumConvertsAnOldDatabase(t *testing.T) {
	for _, vacuum := range []bool{false, true} {
		t.Run(fmt.Sprintf("vacuum=%v", vacuum), func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, "old.db")

			old, err := sql.Open("sqlite3", "file:"+url.PathEscape(path)+"?_auto_vacuum=none")
			require.NoError(t, err)
			_, err = old.Exec("CREATE TABLE filler (v text)")
			require.NoError(t, err)
			require.NoError(t, old.Close())

			require.Equal(t, 0, pragmaInt(t, path, "auto_vacuum"))

			var options []sqlite3.Option
			if vacuum {
				options = append(options, sqlite3.Vacuum())
			}

			client, _, err := sqlite3.NewBuilder(options...).New(dir, "old")
			require.NoError(t, err)
			require.NoError(t, client.Init(context.Background(), imap.DefaultEpochUIDValidityGenerator()))
			require.NoError(t, client.Close())

			want := 0
			if vacuum {
				want = 2
			}

			require.Equal(t, want, pragmaInt(t, path, "auto_vacuum"))
		})
	}
}
