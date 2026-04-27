package repository

import (
	"context"
	"errors"
	"testing"

	"github.com/pashagolub/pgxmock/v4"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCloseDB(t *testing.T) {
	mock, err := pgxmock.NewPool()
	require.NoError(t, err)
	defer mock.Close()

	Pool = mock

	// Doesn't panic
	CloseDB()

	Pool = nil
	// Doesn't panic when nil
	CloseDB()
}

func TestEnsureSchema(t *testing.T) {
	mock, err := pgxmock.NewPool()
	require.NoError(t, err)
	defer mock.Close()
	Pool = mock

	mock.ExpectExec("CREATE TABLE IF NOT EXISTS filings").WillReturnResult(pgxmock.NewResult("CREATE", 1))

	err = EnsureSchema(context.Background())
	assert.NoError(t, err)

	err = mock.ExpectationsWereMet()
	assert.NoError(t, err)
}

func TestFilingStore_CreateFiling(t *testing.T) {
	mock, err := pgxmock.NewPool()
	require.NoError(t, err)
	defer mock.Close()
	Pool = mock

	store := NewFilingStore()

	t.Run("success", func(t *testing.T) {
		mock.ExpectExec("INSERT INTO filings").
			WithArgs("fil_123", "ct600", "12345678", "1234567890", "2025-03-31", "pending").
			WillReturnResult(pgxmock.NewResult("INSERT", 1))

		err := store.CreateFiling(context.Background(), "fil_123", "ct600", "12345678", "1234567890", "2025-03-31", "pending")
		assert.NoError(t, err)
	})

	t.Run("db error", func(t *testing.T) {
		mock.ExpectExec("INSERT INTO filings").
			WithArgs("fil_456", "accounts", "12345678", "1234567890", "2025-03-31", "pending").
			WillReturnError(errors.New("db error"))

		err := store.CreateFiling(context.Background(), "fil_456", "accounts", "12345678", "1234567890", "2025-03-31", "pending")
		assert.Error(t, err)
		assert.Equal(t, "db error", err.Error())
	})
}

func TestFilingStore_UpdateState(t *testing.T) {
	mock, err := pgxmock.NewPool()
	require.NoError(t, err)
	defer mock.Close()
	Pool = mock

	store := NewFilingStore()

	mock.ExpectExec("UPDATE filings SET status = \\$1, hmrc_status = \\$2, hmrc_correlation_id = \\$3, updated_at = CURRENT_TIMESTAMP WHERE filing_id = \\$4").
		WithArgs("submitted", "accepted", "corr_123", "fil_123").
		WillReturnResult(pgxmock.NewResult("UPDATE", 1))

	err = store.UpdateState(context.Background(), "fil_123", "submitted", "accepted", "corr_123")
	assert.NoError(t, err)
}

func TestFilingStore_GetState(t *testing.T) {
	mock, err := pgxmock.NewPool()
	require.NoError(t, err)
	defer mock.Close()
	Pool = mock

	store := NewFilingStore()

	t.Run("with correlation id", func(t *testing.T) {
		corrId := "corr_123"
		rows := pgxmock.NewRows([]string{"status", "hmrc_correlation_id"}).
			AddRow("accepted", &corrId)

		mock.ExpectQuery("SELECT status, hmrc_correlation_id FROM filings WHERE filing_id = \\$1").
			WithArgs("fil_123").
			WillReturnRows(rows)

		status, hmrcStatus, err := store.GetState(context.Background(), "fil_123")
		assert.NoError(t, err)
		assert.Equal(t, "accepted", status)
		assert.Equal(t, "corr_123", hmrcStatus)
	})

	t.Run("without correlation id", func(t *testing.T) {
		rows := pgxmock.NewRows([]string{"status", "hmrc_correlation_id"}).
			AddRow("pending", nil)

		mock.ExpectQuery("SELECT status, hmrc_correlation_id FROM filings WHERE filing_id = \\$1").
			WithArgs("fil_456").
			WillReturnRows(rows)

		status, hmrcStatus, err := store.GetState(context.Background(), "fil_456")
		assert.NoError(t, err)
		assert.Equal(t, "pending", status)
		assert.Equal(t, "", hmrcStatus)
	})
}
