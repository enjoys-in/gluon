// Package v4 gives each mailbox's message table a text message_remote_id.
//
// v1 declared the column as `string`, a type name SQLite does not recognise, so the column had NUMERIC
// affinity: a remote id made only of digits (a Message-ID such as <20261231123410.1234@host> once its
// punctuation is removed) was stored as an integer, or as a real once too long for 64 bits. Reading it back
// into imap.MessageID then failed ("unsupported Scan, storing driver.Value type float64"), which broke every
// update and snapshot that touched that mailbox, so expunges such as emptying the trash never reached clients.
package v4

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/ProtonMail/gluon/db"
	"github.com/ProtonMail/gluon/imap"
	"github.com/ProtonMail/gluon/internal/db_impl/sqlite3/utils"
	v1 "github.com/ProtonMail/gluon/internal/db_impl/sqlite3/v1"
)

type Migration struct{}

func (m Migration) Run(ctx context.Context, tx utils.QueryWrapper, _ imap.UIDValidityGenerator) error {
	mboxIDs, err := utils.MapQueryRows[imap.InternalMailboxID](
		ctx,
		tx,
		fmt.Sprintf("SELECT `%v` FROM %v", v1.MailboxesFieldID, v1.MailboxesTableName),
	)
	if err != nil {
		return fmt.Errorf("failed to list mailboxes: %w", err)
	}

	for _, mboxID := range mboxIDs {
		if err := rebuildMailboxMessageTable(ctx, tx, mboxID); err != nil {
			return fmt.Errorf("failed to rebuild messages table of mailbox %v: %w", mboxID, err)
		}
	}

	return nil
}

func rebuildMailboxMessageTable(ctx context.Context, tx utils.QueryWrapper, mboxID imap.InternalMailboxID) error {
	table := v1.MailboxMessageTableName(mboxID)
	old := table + "_v4"

	exists, err := utils.QueryExists(ctx, tx, "SELECT 1 FROM sqlite_master WHERE `type` = 'table' AND `name` = ? LIMIT 1", table)
	if err != nil || !exists {
		return err
	}

	// The next UID comes from the AUTOINCREMENT sequence, which can be above the highest remaining UID: keep it so
	// no UID is handed out twice.
	seq, err := utils.MapQueryRow[sql.NullInt64](ctx, tx, "SELECT `seq` FROM sqlite_sequence WHERE `name` = ?", table)
	if err != nil && !errors.Is(err, db.ErrNotFound) {
		return err
	}

	if _, err := utils.ExecQuery(ctx, tx, fmt.Sprintf("ALTER TABLE `%v` RENAME TO `%v`", table, old)); err != nil {
		return err
	}

	if _, err := utils.ExecQuery(ctx, tx, v1.CreateMailboxMessageTableQuery(mboxID)); err != nil {
		return err
	}

	// messages_v2.remote_id was always text, so it still holds the id exactly as the connector gave it; the old
	// column only stands in for a row whose message is gone.
	copyQuery := fmt.Sprintf(
		"INSERT INTO `%[1]v` (`%[3]v`, `%[4]v`, `%[5]v`, `%[6]v`, `%[7]v`) "+
			"SELECT `o`.`%[3]v`, `o`.`%[4]v`, `o`.`%[5]v`, `o`.`%[6]v`, COALESCE(`m`.`%[9]v`, CAST(`o`.`%[7]v` AS TEXT)) "+
			"FROM `%[2]v` AS `o` LEFT JOIN `%[8]v` AS `m` ON `m`.`%[10]v` = `o`.`%[6]v` ORDER BY `o`.`%[3]v`",
		table,
		old,
		v1.MailboxMessagesFieldUID,
		v1.MailboxMessagesFieldDeleted,
		v1.MailboxMessagesFieldRecent,
		v1.MailboxMessagesFieldMessageID,
		v1.MailboxMessagesFieldMessageRemoteID,
		v1.MessagesTableName,
		v1.MessagesFieldRemoteID,
		v1.MessagesFieldID,
	)

	if _, err := utils.ExecQuery(ctx, tx, copyQuery); err != nil {
		return err
	}

	if _, err := utils.ExecQuery(ctx, tx, fmt.Sprintf("DROP TABLE `%v`", old)); err != nil {
		return err
	}

	if !seq.Valid {
		return nil
	}

	if _, err := utils.ExecQuery(ctx, tx, "DELETE FROM sqlite_sequence WHERE `name` = ?", table); err != nil {
		return err
	}

	_, err = utils.ExecQuery(ctx, tx, "INSERT INTO sqlite_sequence (`name`, `seq`) VALUES (?, ?)", table, seq.Int64)

	return err
}
