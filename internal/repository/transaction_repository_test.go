package repository

import (
	"context"
	"database/sql/driver"
	"errors"
	"strings"
	"testing"
	"time"

	"cloud.google.com/go/civil"
	"dyva-fin-be/internal/domain"

	"github.com/google/uuid"
)

func TestTransactionRepositoryGetByID(t *testing.T) {
	transactionID := uuid.New()
	projectID := int32(17)
	vendorID, createdBy := uuid.New(), uuid.New()
	categoryID, terminID := int32(7), int32(11)
	transactionDate := time.Date(2026, time.January, 2, 0, 0, 0, 0, time.UTC)
	createdAt := transactionDate.Add(time.Hour)
	updatedAt := createdAt.Add(time.Hour)
	vendorIDPtr := &vendorID

	db := newRepositoryTestDB(t, func(_ string, args []driver.NamedValue) (driver.Rows, error) {
		if len(args) != 1 || args[0].Value != transactionID.String() {
			t.Fatalf("unexpected query arguments: %+v", args)
		}
		return repositoryTestResult(
			transactionColumns,
			transactionValues(transactionID, projectID, &categoryID, vendorIDPtr, &terminID, createdBy, transactionDate, createdAt, updatedAt, "Description", stringPointer("ref-1")),
		), nil
	})

	transaction, err := NewTransactionRepository(db).GetByID(context.Background(), transactionID)
	if err != nil {
		t.Fatalf("GetByID returned an error: %v", err)
	}
	if transaction.TransactionID != transactionID || transaction.ProjectID != projectID ||
		transaction.Direction != "out" || transaction.Amount != 2500 ||
		transaction.TransactionDate != civil.DateOf(transactionDate) ||
		transaction.CategoryID == nil || *transaction.CategoryID != categoryID ||
		transaction.VendorID == nil || *transaction.VendorID != vendorID ||
		transaction.TerminID == nil || *transaction.TerminID != terminID ||
		transaction.CreatedBy != createdBy ||
		transaction.Description != "Description" ||
		transaction.Reference == nil || *transaction.Reference != "ref-1" ||
		!transaction.IsRefund || transaction.IsVoid ||
		!transaction.CreatedAt.Equal(createdAt) || !transaction.UpdatedAt.Equal(updatedAt) {
		t.Fatalf("unexpected transaction: %+v", transaction)
	}
}

func TestTransactionRepositoryGetByIDErrors(t *testing.T) {
	t.Run("not found", func(t *testing.T) {
		db := newRepositoryTestDB(t, func(string, []driver.NamedValue) (driver.Rows, error) {
			return repositoryTestResult(transactionColumns), nil
		})
		_, err := NewTransactionRepository(db).GetByID(context.Background(), uuid.New())
		if !errors.Is(err, domain.ErrNotFound) {
			t.Fatalf("expected ErrNotFound, got %v", err)
		}
	})

	t.Run("database error", func(t *testing.T) {
		dbErr := errors.New("database unavailable")
		db := newRepositoryTestDB(t, func(string, []driver.NamedValue) (driver.Rows, error) {
			return nil, dbErr
		})
		_, err := NewTransactionRepository(db).GetByID(context.Background(), uuid.New())
		if !errors.Is(err, dbErr) || !strings.Contains(err.Error(), "get transaction by id") {
			t.Fatalf("expected wrapped database error, got %v", err)
		}
	})
}

func TestTransactionRepositoryGetByProject(t *testing.T) {
	projectID := int32(17)
	limit, offset := 2, 5
	total := int64(8)
	firstID, secondID := uuid.New(), uuid.New()
	vendorID, createdBy := uuid.New(), uuid.New()
	categoryID, terminID := int32(7), int32(11)
	vendorIDPtr := &vendorID
	date := time.Date(2026, time.January, 2, 0, 0, 0, 0, time.UTC)
	now := date.Add(time.Hour)

	t.Run("maps rows and nullable fields", func(t *testing.T) {
		db := newRepositoryTestDB(t, func(query string, args []driver.NamedValue) (driver.Rows, error) {
			if strings.Contains(query, "SELECT COUNT(*)") {
				if len(args) != 1 || args[0].Value != int64(projectID) {
					t.Fatalf("unexpected count query arguments: %+v", args)
				}
				return repositoryTestResult([]string{"count"}, []driver.Value{total}), nil
			}
			if len(args) != 3 || args[0].Value != int64(projectID) ||
				args[1].Value != int64(offset) || args[2].Value != int64(limit) ||
				!strings.Contains(query, "ORDER BY transaction_date DESC") {
				t.Fatalf("unexpected query arguments: %+v", args)
			}
			secondValues := transactionValues(secondID, projectID, &categoryID, vendorIDPtr, &terminID, createdBy, date, now, now, "note", stringPointer("ref-2"))
			secondValues[13] = "2026/01/attachment.pdf"
			return repositoryTestResult(
				transactionColumns,
				transactionValues(firstID, projectID, nil, nil, nil, createdBy, date, now, now, "first", nil),
				secondValues,
			), nil
		})

		transactions, actualTotal, err := NewTransactionRepository(db).GetByProject(context.Background(), projectID, limit, offset)
		if err != nil {
			t.Fatalf("GetByProject returned an error: %v", err)
		}
		if actualTotal != int(total) {
			t.Fatalf("expected total %d, got %d", total, actualTotal)
		}
		if len(transactions) != 2 || transactions[0].TransactionID != firstID || transactions[1].TransactionID != secondID {
			t.Fatalf("unexpected transactions: %+v", transactions)
		}
		if transactions[0].Description != "first" ||
			transactions[0].CategoryID != nil || transactions[0].VendorID != nil ||
			transactions[0].TerminID != nil || transactions[0].Reference != nil {
			t.Fatalf("unexpected first transaction fields: %+v", transactions[0])
		}
		if transactions[1].Description != "note" ||
			transactions[1].CategoryID == nil || *transactions[1].CategoryID != categoryID ||
			transactions[1].VendorID == nil || *transactions[1].VendorID != vendorID ||
			transactions[1].TerminID == nil || *transactions[1].TerminID != terminID ||
			transactions[1].Reference == nil || *transactions[1].Reference != "ref-2" ||
			!transactions[1].HasFile || transactions[0].HasFile {
			t.Fatalf("expected nullable fields to be mapped: %+v", transactions[1])
		}
	})

	t.Run("returns empty list for no rows", func(t *testing.T) {
		db := newRepositoryTestDB(t, func(query string, _ []driver.NamedValue) (driver.Rows, error) {
			if strings.Contains(query, "SELECT COUNT(*)") {
				return repositoryTestResult([]string{"count"}, []driver.Value{int64(0)}), nil
			}
			return repositoryTestResult(transactionColumns), nil
		})
		transactions, actualTotal, err := NewTransactionRepository(db).GetByProject(context.Background(), projectID, limit, offset)
		if err != nil {
			t.Fatalf("GetByProject returned an error: %v", err)
		}
		if transactions == nil || len(transactions) != 0 || actualTotal != 0 {
			t.Fatalf("expected an empty non-nil list, got %#v", transactions)
		}
	})

	t.Run("wraps count query errors", func(t *testing.T) {
		dbErr := errors.New("database unavailable")
		db := newRepositoryTestDB(t, func(string, []driver.NamedValue) (driver.Rows, error) {
			return nil, dbErr
		})
		_, _, err := NewTransactionRepository(db).GetByProject(context.Background(), projectID, limit, offset)
		if !errors.Is(err, dbErr) || !strings.Contains(err.Error(), "count transactions by project") {
			t.Fatalf("expected wrapped count error, got %v", err)
		}
	})

	t.Run("wraps list query errors", func(t *testing.T) {
		dbErr := errors.New("database unavailable")
		db := newRepositoryTestDB(t, func(query string, _ []driver.NamedValue) (driver.Rows, error) {
			if strings.Contains(query, "SELECT COUNT(*)") {
				return repositoryTestResult([]string{"count"}, []driver.Value{int64(0)}), nil
			}
			return nil, dbErr
		})
		_, _, err := NewTransactionRepository(db).GetByProject(context.Background(), projectID, limit, offset)
		if !errors.Is(err, dbErr) || !strings.Contains(err.Error(), "get transaction by project") {
			t.Fatalf("expected wrapped database error, got %v", err)
		}
	})
}

func TestTransactionRepositoryCreate(t *testing.T) {
	transactionID, createdBy := uuid.New(), uuid.New()
	date := time.Date(2026, time.January, 2, 0, 0, 0, 0, time.UTC)
	now := date.Add(time.Hour)
	input := domain.CreateTransactionInput{
		ProjectID:       17,
		Direction:       "in",
		Stage:           "realized",
		TransactionDate: civil.Date{Year: 2026, Month: time.January, Day: 2},
		Description:     "Deposit",
		Amount:          2500,
		CreatedBy:       createdBy,
	}

	db := newRepositoryTestDB(t, func(query string, args []driver.NamedValue) (driver.Rows, error) {
		if !strings.Contains(query, "INSERT INTO transactions") || len(args) != 7 ||
			args[0].Value != int64(input.ProjectID) || args[1].Value != input.Direction ||
			args[2].Value != input.Amount || args[3].Value != input.Stage ||
			args[4].Value != date || args[5].Value != input.Description ||
			args[6].Value != createdBy.String() {
			t.Fatalf("unexpected create query or args: %s %+v", query, args)
		}
		values := transactionValues(transactionID, input.ProjectID, nil, nil, nil, createdBy, date, now, now, input.Description, nil)
		values[2], values[4] = input.Direction, input.Stage
		return repositoryTestResult(transactionColumns, values), nil
	})

	created, err := NewTransactionRepository(db).Create(context.Background(), input)
	if err != nil {
		t.Fatalf("Create returned an error: %v", err)
	}
	if created.TransactionID != transactionID || created.ProjectID != input.ProjectID ||
		created.Direction != input.Direction || created.Stage != input.Stage ||
		created.TransactionDate != input.TransactionDate || created.Amount != input.Amount ||
		created.Description != input.Description || created.CreatedBy != createdBy {
		t.Fatalf("unexpected created transaction: %+v", created)
	}
}

func TestTransactionRepositoryUpdate(t *testing.T) {
	transactionID, createdBy := uuid.New(), uuid.New()
	date := time.Date(2026, time.January, 2, 0, 0, 0, 0, time.UTC)
	now := date.Add(time.Hour)
	amount := int64(900)

	t.Run("preserves omitted fields", func(t *testing.T) {
		db := newRepositoryTestDB(t, func(query string, args []driver.NamedValue) (driver.Rows, error) {
			if !strings.Contains(query, "UPDATE transactions") || len(args) != 6 ||
				args[0].Value != nil || args[1].Value != nil || args[2].Value != nil ||
				args[3].Value != nil || args[4].Value != amount || args[5].Value != transactionID.String() {
				t.Fatalf("unexpected update query or args: %s %+v", query, args)
			}
			values := transactionValues(transactionID, 17, nil, nil, nil, createdBy, date, now, now, "original", nil)
			values[3] = amount
			return repositoryTestResult(transactionColumns, values), nil
		})

		updated, err := NewTransactionRepository(db).Update(context.Background(), transactionID, domain.UpdateTransactionInput{
			Amount: &amount,
		})
		if err != nil {
			t.Fatalf("Update returned an error: %v", err)
		}
		if updated.Amount != amount || updated.Description != "original" {
			t.Fatalf("unexpected updated transaction: %+v", updated)
		}
	})

	t.Run("not found", func(t *testing.T) {
		db := newRepositoryTestDB(t, func(string, []driver.NamedValue) (driver.Rows, error) {
			return repositoryTestResult(transactionColumns), nil
		})
		_, err := NewTransactionRepository(db).Update(context.Background(), transactionID, domain.UpdateTransactionInput{
			Amount: &amount,
		})
		if !errors.Is(err, domain.ErrNotFound) {
			t.Fatalf("expected ErrNotFound, got %v", err)
		}
	})
}

func TestTransactionRepositoryDelete(t *testing.T) {
	transactionID := uuid.New()
	t.Run("deletes existing transaction", func(t *testing.T) {
		db := newRepositoryTestDB(t, nil, func(query string, args []driver.NamedValue) (driver.Result, error) {
			if !strings.Contains(query, "DELETE FROM transactions") || len(args) != 1 ||
				args[0].Value != transactionID.String() {
				t.Fatalf("unexpected delete query or args: %s %+v", query, args)
			}
			return repositoryTestResultValue(1), nil
		})
		if err := NewTransactionRepository(db).Delete(context.Background(), transactionID); err != nil {
			t.Fatalf("Delete returned an error: %v", err)
		}
	})

	t.Run("not found", func(t *testing.T) {
		db := newRepositoryTestDB(t, nil, func(string, []driver.NamedValue) (driver.Result, error) {
			return repositoryTestResultValue(0), nil
		})
		if err := NewTransactionRepository(db).Delete(context.Background(), transactionID); !errors.Is(err, domain.ErrNotFound) {
			t.Fatalf("expected ErrNotFound, got %v", err)
		}
	})

	t.Run("database error", func(t *testing.T) {
		dbErr := errors.New("database unavailable")
		db := newRepositoryTestDB(t, nil, func(string, []driver.NamedValue) (driver.Result, error) {
			return nil, dbErr
		})
		if err := NewTransactionRepository(db).Delete(context.Background(), transactionID); !errors.Is(err, dbErr) {
			t.Fatalf("expected wrapped database error, got %v", err)
		}
	})
}

var transactionColumns = []string{
	"transaction_id", "project_id", "direction", "amount", "stage", "transaction_date",
	"category_id", "vendor_id", "termin_id", "description", "reference",
	"is_refund", "is_void", "file_link", "created_by", "created_at", "updated_at",
}

func transactionValues(
	transactionID uuid.UUID,
	projectID int32,
	categoryID *int32,
	vendorID *uuid.UUID,
	terminID *int32,
	createdBy uuid.UUID,
	transactionDate, createdAt, updatedAt time.Time,
	description string,
	reference *string,
) []driver.Value {
	nullableStringValue := func(value *string) driver.Value {
		if value == nil {
			return nil
		}
		return *value
	}
	nullableInt32Value := func(value *int32) driver.Value {
		if value == nil {
			return nil
		}
		return int64(*value)
	}
	nullableUUIDValue := func(value *uuid.UUID) driver.Value {
		if value == nil {
			return nil
		}
		return value.String()
	}

	return []driver.Value{
		transactionID.String(), int64(projectID), "out", int64(2500), "planned", transactionDate,
		nullableInt32Value(categoryID), nullableUUIDValue(vendorID), nullableInt32Value(terminID),
		description, nullableStringValue(reference),
		true, false, nil, createdBy.String(), createdAt, updatedAt,
	}
}

func stringPointer(value string) *string {
	return &value
}
