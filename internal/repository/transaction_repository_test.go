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
	transactionID, projectID := uuid.New(), uuid.New()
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
		transaction.Description == nil || *transaction.Description != "Description" ||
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
	projectID := uuid.New()
	firstID, secondID := uuid.New(), uuid.New()
	vendorID, createdBy := uuid.New(), uuid.New()
	categoryID, terminID := int32(7), int32(11)
	vendorIDPtr := &vendorID
	date := time.Date(2026, time.January, 2, 0, 0, 0, 0, time.UTC)
	now := date.Add(time.Hour)

	t.Run("maps rows and nullable fields", func(t *testing.T) {
		db := newRepositoryTestDB(t, func(_ string, args []driver.NamedValue) (driver.Rows, error) {
			if len(args) != 1 || args[0].Value != projectID.String() {
				t.Fatalf("unexpected query arguments: %+v", args)
			}
			return repositoryTestResult(
				transactionColumns,
				transactionValues(firstID, projectID, nil, nil, nil, createdBy, date, now, now, "first", nil),
				transactionValues(secondID, projectID, &categoryID, vendorIDPtr, &terminID, createdBy, date, now, now, "note", stringPointer("ref-2")),
			), nil
		})

		transactions, err := NewTransactionRepository(db).GetByProject(context.Background(), projectID)
		if err != nil {
			t.Fatalf("GetByProject returned an error: %v", err)
		}
		if len(transactions) != 2 || transactions[0].TransactionID != firstID || transactions[1].TransactionID != secondID {
			t.Fatalf("unexpected transactions: %+v", transactions)
		}
		if transactions[0].Description == nil || *transactions[0].Description != "first" ||
			transactions[0].CategoryID != nil || transactions[0].VendorID != nil ||
			transactions[0].TerminID != nil || transactions[0].Reference != nil {
			t.Fatalf("expected nullable fields to remain nil: %+v", transactions[0])
		}
		if transactions[1].Description == nil || *transactions[1].Description != "note" ||
			transactions[1].CategoryID == nil || *transactions[1].CategoryID != categoryID ||
			transactions[1].VendorID == nil || *transactions[1].VendorID != vendorID ||
			transactions[1].TerminID == nil || *transactions[1].TerminID != terminID ||
			transactions[1].Reference == nil || *transactions[1].Reference != "ref-2" {
			t.Fatalf("expected nullable fields to be mapped: %+v", transactions[1])
		}
	})

	t.Run("returns empty list for no rows", func(t *testing.T) {
		db := newRepositoryTestDB(t, func(string, []driver.NamedValue) (driver.Rows, error) {
			return repositoryTestResult(transactionColumns), nil
		})
		transactions, err := NewTransactionRepository(db).GetByProject(context.Background(), projectID)
		if err != nil {
			t.Fatalf("GetByProject returned an error: %v", err)
		}
		if transactions == nil || len(transactions) != 0 {
			t.Fatalf("expected an empty non-nil list, got %#v", transactions)
		}
	})

	t.Run("wraps database errors", func(t *testing.T) {
		dbErr := errors.New("database unavailable")
		db := newRepositoryTestDB(t, func(string, []driver.NamedValue) (driver.Rows, error) {
			return nil, dbErr
		})
		_, err := NewTransactionRepository(db).GetByProject(context.Background(), projectID)
		if !errors.Is(err, dbErr) || !strings.Contains(err.Error(), "get transaction by project") {
			t.Fatalf("expected wrapped database error, got %v", err)
		}
	})
}

var transactionColumns = []string{
	"transaction_id", "project_id", "direction", "amount", "stage", "transaction_date",
	"category_id", "vendor_id", "termin_id", "description", "reference",
	"is_refund", "is_void", "created_by", "created_at", "updated_at",
}

func transactionValues(
	transactionID, projectID uuid.UUID,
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
		transactionID.String(), projectID.String(), "out", int64(2500), "planned", transactionDate,
		nullableInt32Value(categoryID), nullableUUIDValue(vendorID), nullableInt32Value(terminID),
		description, nullableStringValue(reference),
		true, false, createdBy.String(), createdAt, updatedAt,
	}
}

func stringPointer(value string) *string {
	return &value
}
