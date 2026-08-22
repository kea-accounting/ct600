package repository

import (
	"context"
	"errors"
	"testing"
	"time"

	"kea-api/internal/models"

	"github.com/jackc/pgx/v5"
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

	for range schemaStatements {
		mock.ExpectExec(".*").WillReturnResult(pgxmock.NewResult("OK", 1))
	}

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
			WithArgs("fil_123", "ct600", "org_1", "cmp_1", "12345678", "Acme Ltd", "1234567890", "2025-03-31", "sandbox", "PENDING").
			WillReturnResult(pgxmock.NewResult("INSERT", 1))

		err := store.CreateFiling(context.Background(), "fil_123", "ct600", "org_1", "cmp_1", "12345678", "Acme Ltd", "1234567890", "2025-03-31", "sandbox", "PENDING")
		assert.NoError(t, err)
	})

	t.Run("db error", func(t *testing.T) {
		mock.ExpectExec("INSERT INTO filings").
			WithArgs("fil_456", "accounts", "org_1", "cmp_1", "12345678", "Acme Ltd", "1234567890", "2025-03-31", "live", "PENDING").
			WillReturnError(errors.New("db error"))

		err := store.CreateFiling(context.Background(), "fil_456", "accounts", "org_1", "cmp_1", "12345678", "Acme Ltd", "1234567890", "2025-03-31", "live", "PENDING")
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

		status, corrID, err := store.GetState(context.Background(), "fil_123")
		assert.NoError(t, err)
		assert.Equal(t, "accepted", status)
		assert.Equal(t, "corr_123", corrID)
	})

	t.Run("without correlation id", func(t *testing.T) {
		rows := pgxmock.NewRows([]string{"status", "hmrc_correlation_id"}).
			AddRow("pending", nil)

		mock.ExpectQuery("SELECT status, hmrc_correlation_id FROM filings WHERE filing_id = \\$1").
			WithArgs("fil_456").
			WillReturnRows(rows)

		status, corrID, err := store.GetState(context.Background(), "fil_456")
		assert.NoError(t, err)
		assert.Equal(t, "pending", status)
		assert.Equal(t, "", corrID)
	})
}

var filingCols = []string{
	"filing_id", "type", "org_id", "company_id", "company_number", "company_name",
	"utr", "period_end", "environment", "status", "hmrc_status", "hmrc_correlation_id",
	"ch_status", "ch_submission_number", "created_at", "updated_at",
}

func TestFilingStore_GetFiling(t *testing.T) {
	mock, err := pgxmock.NewPool()
	require.NoError(t, err)
	defer mock.Close()
	Pool = mock

	store := NewFilingStore()

	t.Run("found", func(t *testing.T) {
		created := time.Now()
		periodEnd := "2025-03-31"
		hmrcStatus := "processing"
		corrID := "corr_9"
		rows := pgxmock.NewRows(filingCols).
			AddRow("fil_123", "ct600", "org_1", "cmp_1", "12345678", "Acme Ltd",
				"1234567890", &periodEnd, "sandbox", "POLLING", &hmrcStatus, &corrID,
				nil, nil, created, created)

		mock.ExpectQuery("SELECT .* FROM filings WHERE filing_id = \\$1").
			WithArgs("fil_123").
			WillReturnRows(rows)

		f, err := store.GetFiling(context.Background(), "fil_123")
		require.NoError(t, err)
		assert.Equal(t, "fil_123", f.FilingID)
		assert.Equal(t, "org_1", f.OrgID)
		assert.Equal(t, "sandbox", f.Environment)
		assert.Equal(t, "corr_9", f.HMRCCorrelationID)
	})

	t.Run("not found", func(t *testing.T) {
		mock.ExpectQuery("SELECT .* FROM filings WHERE filing_id = \\$1").
			WithArgs("fil_missing").
			WillReturnError(pgx.ErrNoRows)

		_, err := store.GetFiling(context.Background(), "fil_missing")
		assert.ErrorIs(t, err, pgx.ErrNoRows)
	})
}

func TestFilingStore_ListFilings(t *testing.T) {
	mock, err := pgxmock.NewPool()
	require.NoError(t, err)
	defer mock.Close()
	Pool = mock

	store := NewFilingStore()

	created := time.Now()
	periodEnd1 := "2025-03-31"
	periodEnd2 := "2024-03-31"
	hmrcStatus2 := "failed"
	rows := pgxmock.NewRows(filingCols).
		AddRow("fil_1", "ct600", "org_1", "cmp_1", "12345678", "Acme Ltd", "1234567890", &periodEnd1, "sandbox", "ACCEPTED", nil, nil, nil, nil, created, created).
		AddRow("fil_2", "ct600", "org_1", "cmp_1", "12345678", "Acme Ltd", "1234567890", &periodEnd2, "live", "REJECTED", &hmrcStatus2, nil, nil, nil, created, created)

	mock.ExpectQuery("SELECT .* FROM filings WHERE org_id = \\$1").
		WithArgs("org_1").
		WillReturnRows(rows)

	filings, err := store.ListFilings(context.Background(), "org_1")
	require.NoError(t, err)
	require.Len(t, filings, 2)
	assert.Equal(t, "ACCEPTED", filings[0].Status)
	assert.Equal(t, "live", filings[1].Environment)
}

func TestCompanyStore(t *testing.T) {
	mock, err := pgxmock.NewPool()
	require.NoError(t, err)
	defer mock.Close()
	Pool = mock

	store := NewCompanyStore()
	addr := &models.Address{Line1: "1 High St", City: "London", PostalCode: "EC1A 1AA"}

	t.Run("create", func(t *testing.T) {
		mock.ExpectExec("INSERT INTO companies").
			WithArgs("cmp_1", "org_1", "12345678", "Acme Ltd", "1234567890", pgxmock.AnyArg(), "62012").
			WillReturnResult(pgxmock.NewResult("INSERT", 1))

		err := store.CreateCompany(context.Background(), &CompanyRecord{
			ID: "cmp_1", OrgID: "org_1", CompanyNumber: "12345678", CompanyName: "Acme Ltd",
			UTR: "1234567890", Address: addr, PrincipalActivities: "62012",
		})
		assert.NoError(t, err)
	})

	t.Run("get by number", func(t *testing.T) {
		created := time.Now()
		rows := pgxmock.NewRows([]string{"id", "org_id", "company_number", "company_name", "utr", "address", "principal_activities", "created_at"}).
			AddRow("cmp_1", "org_1", "12345678", "Acme Ltd", "1234567890", []byte(`{"line1":"1 High St","city":"London","postal_code":"EC1A 1AA"}`), "62012", created)

		mock.ExpectQuery("SELECT .* FROM companies WHERE org_id = \\$1 AND company_number = \\$2").
			WithArgs("org_1", "12345678").
			WillReturnRows(rows)

		c, err := store.GetCompanyByNumber(context.Background(), "org_1", "12345678")
		require.NoError(t, err)
		assert.Equal(t, "Acme Ltd", c.CompanyName)
		require.NotNil(t, c.Address)
		assert.Equal(t, "1 High St", c.Address.Line1)
	})

	t.Run("list", func(t *testing.T) {
		created := time.Now()
		rows := pgxmock.NewRows([]string{"id", "org_id", "company_number", "company_name", "utr", "address", "principal_activities", "created_at"}).
			AddRow("cmp_1", "org_1", "12345678", "Acme Ltd", "", nil, "", created)

		mock.ExpectQuery("SELECT .* FROM companies WHERE org_id = \\$1").
			WithArgs("org_1").
			WillReturnRows(rows)

		companies, err := store.ListCompanies(context.Background(), "org_1")
		require.NoError(t, err)
		require.Len(t, companies, 1)
	})

	t.Run("delete missing returns ErrNoRows", func(t *testing.T) {
		mock.ExpectExec("DELETE FROM companies").
			WithArgs("cmp_missing", "org_1").
			WillReturnResult(pgxmock.NewResult("DELETE", 0))

		err := store.DeleteCompany(context.Background(), "org_1", "cmp_missing")
		assert.ErrorIs(t, err, pgx.ErrNoRows)
	})
}
