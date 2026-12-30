package database

import (
	"fmt"

	"github.com/ncruces/go-sqlite3"
)

// Helpers for the low-level connection that blob I/O requires, where
// database/sql's Exec and QueryRow are not available.

// ZeroBlob binds as a blob of n zero bytes, reserved for incremental writing.
type ZeroBlob int64

// Exec runs query with args bound in order.
func Exec(c *sqlite3.Conn, query string, args ...any) error {
	stmt, err := prepare(c, query, args)
	if err != nil {
		return err
	}
	defer stmt.Close()
	return stmt.Exec()
}

// QueryRow runs query with args bound in order and, if it yields a row, calls
// scan on it. found reports whether there was a row.
func QueryRow(c *sqlite3.Conn, query string, scan func(*sqlite3.Stmt), args ...any) (found bool, err error) {
	stmt, err := prepare(c, query, args)
	if err != nil {
		return false, err
	}
	defer stmt.Close()
	if !stmt.Step() {
		return false, stmt.Err()
	}
	scan(stmt)
	return true, nil
}

func prepare(c *sqlite3.Conn, query string, args []any) (*sqlite3.Stmt, error) {
	stmt, _, err := c.Prepare(query)
	if err != nil {
		return nil, err
	}
	for i, arg := range args {
		if err := bind(stmt, i+1, arg); err != nil {
			stmt.Close()
			return nil, fmt.Errorf("bind argument %d of %q: %w", i+1, query, err)
		}
	}
	return stmt, nil
}

func bind(stmt *sqlite3.Stmt, param int, arg any) error {
	switch v := arg.(type) {
	case string:
		return stmt.BindText(param, v)
	case int64:
		return stmt.BindInt64(param, v)
	case int:
		return stmt.BindInt64(param, int64(v))
	case []byte:
		return stmt.BindBlob(param, v)
	case ZeroBlob:
		return stmt.BindZeroBlob(param, int64(v))
	default:
		return fmt.Errorf("unsupported type %T", arg)
	}
}
