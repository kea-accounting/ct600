package service

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"kea-api/internal/ch"
	"kea-api/internal/repository"

	"github.com/pashagolub/pgxmock/v4"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// shrinkCHPolling makes the poll loop test-fast.
func shrinkCHPolling(t *testing.T) {
	t.Helper()
	oldInterval, oldAttempts := chPollInterval, chMaxPollAttempts
	chPollInterval, chMaxPollAttempts = time.Millisecond, 5
	t.Cleanup(func() {
		chPollInterval, chMaxPollAttempts = oldInterval, oldAttempts
	})
}

// mockCHServer serves a scripted Companies House filing API.
func mockCHServer(pollStatus string, createFails bool) *httptest.Server {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /transactions", func(w http.ResponseWriter, r *http.Request) {
		if createFails {
			w.WriteHeader(http.StatusInternalServerError)
			w.Write([]byte(`{"errors":[{"error":"internal error"}]}`))
			return
		}
		w.WriteHeader(http.StatusCreated)
		json.NewEncoder(w).Encode(map[string]string{"id": "000000-000000-000001"})
	})
	mux.HandleFunc("PUT /transactions/000000-000000-000001/accounts-filing/company/12345678/confirm", func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(map[string]string{"accounts_filing_id": "af-1"})
	})
	mux.HandleFunc("PUT /transactions/000000-000000-000001/accounts-filing/af-1", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("POST /upload", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusCreated)
		json.NewEncoder(w).Encode(map[string]string{"file_id": "file-1"})
	})
	mux.HandleFunc("PUT /transactions/000000-000000-000001", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("GET /transactions/000000-000000-000001", func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(map[string]any{
			"id":     "000000-000000-000001",
			"status": "closed",
			"filings": map[string]ch.FilingStatus{
				"/transactions/000000-000000-000001/accounts-filing/af-1": {Status: pollStatus, CompanyNumber: "12345678"},
			},
		})
	})
	return httptest.NewServer(mux)
}

func newCHClient(server *httptest.Server) *ch.SubmitClient {
	return &ch.SubmitClient{
		BaseURL:    server.URL,
		UploadURL:  server.URL + "/upload",
		APIToken:   "test-token",
		HTTPClient: server.Client(),
	}
}

func Test_Worker_CHSubmissionCycle(t *testing.T) {
	sub := CHSubmission{
		ZipPackage:    []byte("ZIPDATA"),
		CompanyNumber: "12345678",
		CompanyName:   "Test Widgets Ltd",
		PeriodStart:   "2024-04-01",
		PeriodEnd:     "2025-03-31",
	}

	t.Run("accepts when Companies House accepts the filing", func(t *testing.T) {
		shrinkCHPolling(t)
		server := mockCHServer("accepted", false)
		defer server.Close()

		mock, err := pgxmock.NewPool()
		require.NoError(t, err)
		defer mock.Close()
		repository.Pool = mock

		mock.ExpectExec("UPDATE filings").
			WithArgs(string(StateTransmitting), "submitting", "", "fil_ch_1").
			WillReturnResult(pgxmock.NewResult("UPDATE", 1))
		mock.ExpectExec("UPDATE filings").
			WithArgs(string(StatePolling), "submitted", "000000-000000-000001", "fil_ch_1").
			WillReturnResult(pgxmock.NewResult("UPDATE", 1))
		mock.ExpectExec("UPDATE filings").
			WithArgs(string(StateAccepted), "accepted", "000000-000000-000001", "fil_ch_1").
			WillReturnResult(pgxmock.NewResult("UPDATE", 1))

		err = RunCHSubmissionCycle(context.Background(), "fil_ch_1", sub, newCHClient(server), repository.NewFilingStore())
		assert.NoError(t, err)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("rejects when Companies House rejects the filing", func(t *testing.T) {
		shrinkCHPolling(t)
		server := mockCHServer("rejected", false)
		defer server.Close()

		mock, err := pgxmock.NewPool()
		require.NoError(t, err)
		defer mock.Close()
		repository.Pool = mock

		mock.ExpectExec("UPDATE filings").
			WithArgs(string(StateTransmitting), "submitting", "", "fil_ch_2").
			WillReturnResult(pgxmock.NewResult("UPDATE", 1))
		mock.ExpectExec("UPDATE filings").
			WithArgs(string(StatePolling), "submitted", "000000-000000-000001", "fil_ch_2").
			WillReturnResult(pgxmock.NewResult("UPDATE", 1))
		mock.ExpectExec("UPDATE filings").
			WithArgs(string(StateRejected), "rejected", "000000-000000-000001", "fil_ch_2").
			WillReturnResult(pgxmock.NewResult("UPDATE", 1))

		err = RunCHSubmissionCycle(context.Background(), "fil_ch_2", sub, newCHClient(server), repository.NewFilingStore())
		require.Error(t, err)
		assert.Contains(t, err.Error(), "rejected")
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("rejects when transaction creation fails", func(t *testing.T) {
		shrinkCHPolling(t)
		server := mockCHServer("accepted", true)
		defer server.Close()

		mock, err := pgxmock.NewPool()
		require.NoError(t, err)
		defer mock.Close()
		repository.Pool = mock

		mock.ExpectExec("UPDATE filings").
			WithArgs(string(StateTransmitting), "submitting", "", "fil_ch_3").
			WillReturnResult(pgxmock.NewResult("UPDATE", 1))
		mock.ExpectExec("UPDATE filings").
			WithArgs(string(StateRejected), "create_transaction_failed", "", "fil_ch_3").
			WillReturnResult(pgxmock.NewResult("UPDATE", 1))

		err = RunCHSubmissionCycle(context.Background(), "fil_ch_3", sub, newCHClient(server), repository.NewFilingStore())
		require.Error(t, err)
		assert.NoError(t, mock.ExpectationsWereMet())
	})
}
