package tests

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"testing"

	"github.com/ProtonMail/gluon/internal/db_impl/sqlite3/utils"
	"github.com/stretchr/testify/require"
)

var errDamagedPage = errors.New("database disk image is malformed")

// failingRowsDriver returns two rows and then fails, as SQLite does when it reaches a damaged page.
type failingRowsDriver struct{}

func (failingRowsDriver) Open(string) (driver.Conn, error) { return failingRowsConn{}, nil }

type failingRowsConn struct{}

func (failingRowsConn) Prepare(string) (driver.Stmt, error) { return failingRowsStmt{}, nil }
func (failingRowsConn) Close() error                        { return nil }
func (failingRowsConn) Begin() (driver.Tx, error)           { return nil, errors.New("no transactions") }

type failingRowsStmt struct{}

func (failingRowsStmt) Close() error                               { return nil }
func (failingRowsStmt) NumInput() int                              { return -1 }
func (failingRowsStmt) Exec([]driver.Value) (driver.Result, error) { return nil, errors.New("no exec") }
func (failingRowsStmt) Query([]driver.Value) (driver.Rows, error)  { return &failingRows{}, nil }

type failingRows struct{ n int }

func (*failingRows) Columns() []string { return []string{"id"} }
func (*failingRows) Close() error      { return nil }

func (r *failingRows) Next(dest []driver.Value) error {
	if r.n == 2 {
		return errDamagedPage
	}

	r.n++
	dest[0] = int64(r.n)

	return nil
}

var _ = func() error { sql.Register("gluon-failing-rows", failingRowsDriver{}); return nil }()

// A read that fails half-way must not pass for a complete result: LoadUser deletes every stored message that is not
// in the list of messages it reads (upstream issue #507).
func TestRowsErrorIsNotAShortResult(t *testing.T) {
	database, err := sql.Open("gluon-failing-rows", "")
	require.NoError(t, err)

	defer func() { require.NoError(t, database.Close()) }()

	qw := utils.DBWrapper{DB: database}

	ids, err := utils.MapQueryRows[int](context.Background(), qw, "SELECT id")
	require.ErrorIs(t, err, errDamagedPage)
	require.Nil(t, ids)

	var seen int

	err = utils.QueryForEachRow(context.Background(), qw, "SELECT id", func(scanner utils.RowScanner) error {
		seen++
		return nil
	})
	require.ErrorIs(t, err, errDamagedPage)
	require.Equal(t, 2, seen)

}
