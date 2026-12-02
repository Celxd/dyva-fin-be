package repository

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"io"
	"strings"
	"testing"
	"time"

	"dyva-fin-be/internal/domain"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
)

type repositoryTestQuery func(string, []driver.NamedValue) (driver.Rows, error)
type repositoryTestExec func(string, []driver.NamedValue) (driver.Result, error)

type repositoryTestConnector struct {
	query repositoryTestQuery
	exec  repositoryTestExec
}

func (c repositoryTestConnector) Connect(context.Context) (driver.Conn, error) {
	return repositoryTestConn{query: c.query, exec: c.exec}, nil
}

func (c repositoryTestConnector) Driver() driver.Driver {
	return repositoryTestDriver{query: c.query, exec: c.exec}
}

type repositoryTestDriver struct {
	query repositoryTestQuery
	exec  repositoryTestExec
}

func (d repositoryTestDriver) Open(string) (driver.Conn, error) {
	return repositoryTestConn{query: d.query, exec: d.exec}, nil
}

type repositoryTestConn struct {
	query repositoryTestQuery
	exec  repositoryTestExec
}

func (repositoryTestConn) Prepare(string) (driver.Stmt, error) {
	return nil, errors.New("prepared statements are not supported")
}

func (repositoryTestConn) Close() error {
	return nil
}

func (repositoryTestConn) Begin() (driver.Tx, error) {
	return nil, errors.New("transactions are not supported")
}

func (c repositoryTestConn) QueryContext(_ context.Context, query string, args []driver.NamedValue) (driver.Rows, error) {
	return c.query(query, args)
}

func (c repositoryTestConn) ExecContext(_ context.Context, query string, args []driver.NamedValue) (driver.Result, error) {
	if c.exec == nil {
		return nil, errors.New("exec is not supported")
	}
	return c.exec(query, args)
}

type repositoryTestResultValue int64

func (r repositoryTestResultValue) LastInsertId() (int64, error) {
	return 0, errors.New("last insert ID is not supported")
}

func (r repositoryTestResultValue) RowsAffected() (int64, error) {
	return int64(r), nil
}

type repositoryTestRows struct {
	columns []string
	values  [][]driver.Value
	index   int
}

func (r *repositoryTestRows) Columns() []string {
	return r.columns
}

func (r *repositoryTestRows) Close() error {
	return nil
}

func (r *repositoryTestRows) Next(dest []driver.Value) error {
	if r.index == len(r.values) {
		return io.EOF
	}
	copy(dest, r.values[r.index])
	r.index++
	return nil
}

func newRepositoryTestDB(t *testing.T, query repositoryTestQuery, exec ...repositoryTestExec) *sql.DB {
	t.Helper()
	var execFn repositoryTestExec
	if len(exec) > 0 {
		execFn = exec[0]
	}
	db := sql.OpenDB(repositoryTestConnector{query: query, exec: execFn})
	t.Cleanup(func() {
		if err := db.Close(); err != nil {
			t.Errorf("close test database: %v", err)
		}
	})
	return db
}

func repositoryTestResult(columns []string, values ...[]driver.Value) driver.Rows {
	return &repositoryTestRows{columns: columns, values: values}
}

func TestUserRepositoryCreate(t *testing.T) {
	userID := uuid.New()
	now := time.Date(2026, time.January, 2, 3, 4, 5, 0, time.UTC)

	t.Run("maps returned user and role", func(t *testing.T) {
		db := newRepositoryTestDB(t, func(query string, args []driver.NamedValue) (driver.Rows, error) {
			if !strings.Contains(query, "INSERT INTO users") {
				t.Fatalf("unexpected query: %s", query)
			}
			if len(args) != 4 || args[3].Value != "admin" {
				t.Fatalf("unexpected query arguments: %+v", args)
			}
			return repositoryTestResult(
				[]string{"user_id", "name", "email", "role", "created_at", "updated_at"},
				[]driver.Value{userID.String(), "Alice", "alice@example.com", "admin", now, now},
			), nil
		})

		created, err := NewUserRepository(db).Create(context.Background(), domain.User{
			Name: "Alice", Email: "alice@example.com", PasswordHash: "hash", Role: "admin",
		})
		if err != nil {
			t.Fatalf("Create returned an error: %v", err)
		}
		if created.ID != userID || created.Name != "Alice" || created.Email != "alice@example.com" || created.Role != "admin" {
			t.Fatalf("unexpected created user: %+v", created)
		}
	})

	t.Run("maps empty role to SQL null", func(t *testing.T) {
		db := newRepositoryTestDB(t, func(_ string, args []driver.NamedValue) (driver.Rows, error) {
			if args[3].Value != nil {
				t.Fatalf("expected NULL role argument, got %#v", args[3].Value)
			}
			return repositoryTestResult(
				[]string{"user_id", "name", "email", "role", "created_at", "updated_at"},
				[]driver.Value{userID.String(), "Alice", "alice@example.com", nil, now, now},
			), nil
		})

		created, err := NewUserRepository(db).Create(context.Background(), domain.User{Name: "Alice"})
		if err != nil {
			t.Fatalf("Create returned an error: %v", err)
		}
		if created.Role != "" {
			t.Fatalf("expected empty role, got %q", created.Role)
		}
	})

	t.Run("maps unique constraint errors to conflict", func(t *testing.T) {
		db := newRepositoryTestDB(t, func(string, []driver.NamedValue) (driver.Rows, error) {
			return nil, &pgconn.PgError{Code: "23505"}
		})
		_, err := NewUserRepository(db).Create(context.Background(), domain.User{})
		if !errors.Is(err, domain.ErrConflict) {
			t.Fatalf("expected ErrConflict, got %v", err)
		}
	})

	t.Run("wraps other database errors", func(t *testing.T) {
		dbErr := errors.New("database unavailable")
		db := newRepositoryTestDB(t, func(string, []driver.NamedValue) (driver.Rows, error) {
			return nil, dbErr
		})
		_, err := NewUserRepository(db).Create(context.Background(), domain.User{})
		if !errors.Is(err, dbErr) || !strings.Contains(err.Error(), "create user") {
			t.Fatalf("expected wrapped database error, got %v", err)
		}
	})
}

func TestUserRepositoryGetByID(t *testing.T) {
	userID := uuid.New()
	query := func(_ string, _ []driver.NamedValue) (driver.Rows, error) {
		return repositoryTestResult(
			[]string{"user_id", "name", "email"},
			[]driver.Value{userID.String(), "Alice", "alice@example.com"},
		), nil
	}
	user, err := NewUserRepository(newRepositoryTestDB(t, query)).GetByID(context.Background(), userID)
	if err != nil {
		t.Fatalf("GetByID returned an error: %v", err)
	}
	if user.ID != userID || user.Name != "Alice" || user.Email != "alice@example.com" {
		t.Fatalf("unexpected user: %+v", user)
	}
}

func TestUserRepositoryGetByIDErrors(t *testing.T) {
	t.Run("not found", func(t *testing.T) {
		db := newRepositoryTestDB(t, func(string, []driver.NamedValue) (driver.Rows, error) {
			return repositoryTestResult([]string{"user_id", "name", "email"}), nil
		})
		_, err := NewUserRepository(db).GetByID(context.Background(), uuid.New())
		if !errors.Is(err, domain.ErrNotFound) {
			t.Fatalf("expected ErrNotFound, got %v", err)
		}
	})

	t.Run("database error", func(t *testing.T) {
		dbErr := errors.New("database unavailable")
		db := newRepositoryTestDB(t, func(string, []driver.NamedValue) (driver.Rows, error) {
			return nil, dbErr
		})
		_, err := NewUserRepository(db).GetByID(context.Background(), uuid.New())
		if !errors.Is(err, dbErr) || !strings.Contains(err.Error(), "get user by id") {
			t.Fatalf("expected wrapped database error, got %v", err)
		}
	})
}

func TestUserRepositoryGetByEmail(t *testing.T) {
	userID := uuid.New()
	db := newRepositoryTestDB(t, func(_ string, args []driver.NamedValue) (driver.Rows, error) {
		if len(args) != 1 || args[0].Value != "alice@example.com" {
			t.Fatalf("unexpected query arguments: %+v", args)
		}
		return repositoryTestResult(
			[]string{"user_id", "name", "email", "password_hash", "role"},
			[]driver.Value{userID.String(), "Alice", "alice@example.com", "hash", "admin"},
		), nil
	})

	user, err := NewUserRepository(db).GetByEmail(context.Background(), "alice@example.com")
	if err != nil {
		t.Fatalf("GetByEmail returned an error: %v", err)
	}
	if user.ID != userID || user.Name != "Alice" || user.Email != "alice@example.com" || user.PasswordHash != "hash" || user.Role != "admin" {
		t.Fatalf("unexpected user: %+v", user)
	}
}

func TestUserRepositoryGetByEmailErrors(t *testing.T) {
	t.Run("not found", func(t *testing.T) {
		db := newRepositoryTestDB(t, func(string, []driver.NamedValue) (driver.Rows, error) {
			return repositoryTestResult([]string{"user_id", "name", "email", "password_hash", "role"}), nil
		})
		_, err := NewUserRepository(db).GetByEmail(context.Background(), "missing@example.com")
		if !errors.Is(err, domain.ErrNotFound) {
			t.Fatalf("expected ErrNotFound, got %v", err)
		}
	})

	t.Run("database error", func(t *testing.T) {
		dbErr := errors.New("database unavailable")
		db := newRepositoryTestDB(t, func(string, []driver.NamedValue) (driver.Rows, error) {
			return nil, dbErr
		})
		_, err := NewUserRepository(db).GetByEmail(context.Background(), "alice@example.com")
		if !errors.Is(err, dbErr) || !strings.Contains(err.Error(), "get user by email") {
			t.Fatalf("expected wrapped database error, got %v", err)
		}
	})
}
