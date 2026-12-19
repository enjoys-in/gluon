package sqlite3

import (
	"context"
	"database/sql"
	"testing"

	"github.com/ProtonMail/gluon/imap"
	"github.com/ProtonMail/gluon/internal/db_impl/sqlite3/utils"
	"github.com/sirupsen/logrus"
	"github.com/stretchr/testify/require"
)

// A database written before v4 has `string` (NUMERIC affinity) message_remote_id columns, which turn digit-only
// remote ids into numbers that cannot be scanned back into imap.MessageID. v4 must bring the ids back as text,
// keep UIDs, and keep the UID sequence so no UID is reused.
func TestMigrationV4_RemoteIDsBecomeText(t *testing.T) {
	testDir := t.TempDir()
	ctx := context.Background()

	const digits = "202612311234101234567890" // too long for int64: SQLite stored it as a real
	const short = "1234567"                   // stored as an integer

	client, _, err := NewClient(testDir, "foo", false, false)
	require.NoError(t, err)

	require.NoError(t, client.wrapTx(ctx, func(ctx context.Context, tx *sql.Tx, _ *logrus.Entry) error {
		for _, m := range migrationList[:4] {
			if err := m.Run(ctx, utils.TXWrapper{TX: tx}, &imap.IncrementalUIDValidityGenerator{}); err != nil {
				return err
			}
		}

		stmts := []string{
			"INSERT INTO mailboxes_v2 (id, remote_id, name, uid_validity, subscribed) VALUES (1, 'trash', 'Trash', 1, true)",
			"CREATE TABLE `mailbox_message_1` (`uid` integer NOT NULL PRIMARY KEY AUTOINCREMENT, `deleted` bool NOT NULL DEFAULT false, " +
				"`recent` bool NOT NULL DEFAULT true, `message_id` uuid NOT NULL UNIQUE, `message_remote_id` string NOT NULL UNIQUE, " +
				"CONSTRAINT `mailbox_message_1_message_id` FOREIGN KEY (`message_id`) REFERENCES `messages_v2` (`id`) ON DELETE SET NULL)",
			"INSERT INTO messages_v2 (id, remote_id, date, size, body, body_structure, envelope) VALUES " +
				"('a', '" + digits + "', 0, 0, '', '', ''), ('b', '" + short + "', 0, 0, '', '', ''), ('c', 'uuid-like', 0, 0, '', '', ''), ('e', 'x', 0, 0, '', '', '')",
			"INSERT INTO mailbox_message_1 (uid, message_id, message_remote_id, deleted) VALUES " +
				"(3, 'a', '" + digits + "', true), (5, 'b', '" + short + "', false), (6, 'c', 'uuid-like', false), (9, 'e', 'x', false)",
			"DELETE FROM mailbox_message_1 WHERE uid = 9", // the sequence stays at 9
		}
		for _, s := range stmts {
			if _, err := tx.ExecContext(ctx, s); err != nil {
				return err
			}
		}

		var typ string
		require.NoError(t, tx.QueryRowContext(ctx, "SELECT typeof(message_remote_id) FROM mailbox_message_1 WHERE uid = 3").Scan(&typ))
		require.Equal(t, "real", typ, "the bug this migration fixes")

		return updateDBVersion(ctx, utils.TXWrapper{TX: tx}, 3)
	}))
	require.NoError(t, client.Close())

	client, _, err = NewClient(testDir, "foo", false, false)
	require.NoError(t, err)
	defer func() { require.NoError(t, client.Close()) }()
	require.NoError(t, client.Init(ctx, &imap.IncrementalUIDValidityGenerator{}))

	require.NoError(t, client.wrapTx(ctx, func(ctx context.Context, tx *sql.Tx, _ *logrus.Entry) error {
		rows, err := tx.QueryContext(ctx, "SELECT uid, deleted, message_remote_id, typeof(message_remote_id) FROM mailbox_message_1 ORDER BY uid")
		require.NoError(t, err)
		defer rows.Close()

		type row struct {
			uid     int
			deleted bool
			id      imap.MessageID
			typ     string
		}
		var got []row
		for rows.Next() {
			var r row
			require.NoError(t, rows.Scan(&r.uid, &r.deleted, &r.id, &r.typ))
			got = append(got, r)
		}
		require.Equal(t, []row{
			{3, true, digits, "text"},
			{5, false, short, "text"},
			{6, false, "uuid-like", "text"},
		}, got)

		var seq int
		require.NoError(t, tx.QueryRowContext(ctx, "SELECT seq FROM sqlite_sequence WHERE name = 'mailbox_message_1'").Scan(&seq))
		require.Equal(t, 9, seq)

		// New rows keep digit-only ids as text.
		_, err = tx.ExecContext(ctx, "INSERT INTO messages_v2 (id, remote_id, date, size, body, body_structure, envelope) VALUES ('d', '42', 0, 0, '', '', '')")
		require.NoError(t, err)
		var uid int
		require.NoError(t, tx.QueryRowContext(ctx, "INSERT INTO mailbox_message_1 (message_id, message_remote_id) VALUES ('d', ?) RETURNING uid", "42").Scan(&uid))
		require.Equal(t, 10, uid)
		var typ string
		require.NoError(t, tx.QueryRowContext(ctx, "SELECT typeof(message_remote_id) FROM mailbox_message_1 WHERE uid = 10").Scan(&typ))
		require.Equal(t, "text", typ)

		return nil
	}))
}
