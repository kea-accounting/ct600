package service

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"kea-api/internal/hmrc"
	"kea-api/internal/repository"

	"github.com/pashagolub/pgxmock/v4"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func Test_Worker_PollingCycle(t *testing.T) {
	t.Run("transitions to rejected on submit error", func(t *testing.T) {
		mockServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
			w.Write([]byte(`<GovTalkMessage><GovTalkDetails><GovTalkErrors><Error><Number>1046</Number><Text>Auth failed</Text></Error></GovTalkErrors></GovTalkDetails></GovTalkMessage>`))
		}))
		defer mockServer.Close()

		mock, err := pgxmock.NewPool()
		require.NoError(t, err)
		defer mock.Close()
		repository.Pool = mock

		mock.ExpectExec("UPDATE filings").
			WithArgs(string(StateTransmitting), "", "", "fil_123").
			WillReturnResult(pgxmock.NewResult("UPDATE", 1))

		mock.ExpectExec("UPDATE filings SET hmrc_response = \\$1").
			WithArgs(pgxmock.AnyArg(), "fil_123").
			WillReturnResult(pgxmock.NewResult("UPDATE", 1))

		mock.ExpectExec("UPDATE filings").
			WithArgs(string(StateRejected), "rejected", "", "fil_123").
			WillReturnResult(pgxmock.NewResult("UPDATE", 1))

		client := hmrc.NewClient(mockServer.URL)
		store := repository.NewFilingStore()

		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()

		err = RunPollingCycle(ctx, "fil_123", []byte("<xml></xml>"), client, store)
		assert.Error(t, err)
		assert.Contains(t, err.Error(), "HMRC Error 1046")

		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("transitions to rejected on submit http error", func(t *testing.T) {
		mockServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusInternalServerError)
			w.Write([]byte(`Internal Server Error`))
		}))
		defer mockServer.Close()

		mock, err := pgxmock.NewPool()
		require.NoError(t, err)
		defer mock.Close()
		repository.Pool = mock

		mock.ExpectExec("UPDATE filings").
			WithArgs(string(StateTransmitting), "", "", "fil_500").
			WillReturnResult(pgxmock.NewResult("UPDATE", 1))

		mock.ExpectExec("UPDATE filings SET hmrc_response = \\$1").
			WithArgs(pgxmock.AnyArg(), "fil_500").
			WillReturnResult(pgxmock.NewResult("UPDATE", 1))

		mock.ExpectExec("UPDATE filings").
			WithArgs(string(StateRejected), "rejected", "", "fil_500").
			WillReturnResult(pgxmock.NewResult("UPDATE", 1))

		client := hmrc.NewClient(mockServer.URL)
		store := repository.NewFilingStore()

		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()

		err = RunPollingCycle(ctx, "fil_500", []byte("<xml></xml>"), client, store)
		assert.Error(t, err)
		assert.Contains(t, err.Error(), "HMRC gateway returned HTTP 500")

		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("transitions to rejected on poll error", func(t *testing.T) {
		callCount := 0
		mockServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			callCount++
			if callCount == 1 {
				w.WriteHeader(http.StatusOK)
				w.Write([]byte(`<GovTalkMessage><Header><MessageDetails><CorrelationID>corr_123</CorrelationID><PollInterval>1</PollInterval></MessageDetails></Header></GovTalkMessage>`))
			} else {
				w.WriteHeader(http.StatusOK)
				w.Write([]byte(`<GovTalkMessage><GovTalkDetails><GovTalkErrors><Error><Number>5001</Number><Text>Server error</Text></Error></GovTalkErrors></GovTalkDetails></GovTalkMessage>`))
			}
		}))
		defer mockServer.Close()

		mock, err := pgxmock.NewPool()
		require.NoError(t, err)
		defer mock.Close()
		repository.Pool = mock

		mock.ExpectExec("UPDATE filings").
			WithArgs(string(StateTransmitting), "", "", "fil_123").
			WillReturnResult(pgxmock.NewResult("UPDATE", 1))

		mock.ExpectExec("UPDATE filings").
			WithArgs(string(StatePolling), "processing", "corr_123", "fil_123").
			WillReturnResult(pgxmock.NewResult("UPDATE", 1))

		mock.ExpectExec("UPDATE filings").
			WithArgs(string(StateRejected), "error", "corr_123", "fil_123").
			WillReturnResult(pgxmock.NewResult("UPDATE", 1))

		client := hmrc.NewClient(mockServer.URL)
		store := repository.NewFilingStore()

		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()

		err = RunPollingCycle(ctx, "fil_123", []byte("<GovTalkMessage><Header><MessageDetails><Class>HMRC-CT-CT600</Class></MessageDetails></Header></GovTalkMessage>"), client, store)
		assert.Error(t, err)
		assert.Contains(t, err.Error(), "HMRC Error 5001")

		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("transitions to accepted when poll interval becomes zero", func(t *testing.T) {
		callCount := 0
		mockServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			callCount++
			if callCount == 1 {
				w.WriteHeader(http.StatusOK)
				w.Write([]byte(`<GovTalkMessage><Header><MessageDetails><CorrelationID>corr_456</CorrelationID><PollInterval>1</PollInterval></MessageDetails></Header></GovTalkMessage>`))
			} else {
				w.WriteHeader(http.StatusOK)
				w.Write([]byte(`<GovTalkMessage><Header><MessageDetails><CorrelationID>corr_456</CorrelationID><PollInterval>0</PollInterval></MessageDetails></Header></GovTalkMessage>`))
			}
		}))
		defer mockServer.Close()

		mock, err := pgxmock.NewPool()
		require.NoError(t, err)
		defer mock.Close()
		repository.Pool = mock

		mock.ExpectExec("UPDATE filings").
			WithArgs(string(StateTransmitting), "", "", "fil_456").
			WillReturnResult(pgxmock.NewResult("UPDATE", 1))

		mock.ExpectExec("UPDATE filings").
			WithArgs(string(StatePolling), "processing", "corr_456", "fil_456").
			WillReturnResult(pgxmock.NewResult("UPDATE", 1))

		mock.ExpectExec("UPDATE filings").
			WithArgs(string(StateAccepted), "accepted", "corr_456", "fil_456").
			WillReturnResult(pgxmock.NewResult("UPDATE", 1))

		client := hmrc.NewClient(mockServer.URL)
		store := repository.NewFilingStore()

		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()

		err = RunPollingCycle(ctx, "fil_456", []byte("<GovTalkMessage><Header><MessageDetails><Class>HMRC-CT-CT600</Class></MessageDetails></Header></GovTalkMessage>"), client, store)
		assert.NoError(t, err)

		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("uses default 10s poll interval when response has zero interval initially", func(t *testing.T) {
		callCount := 0
		mockServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			callCount++
			if callCount == 1 {
				w.WriteHeader(http.StatusOK)
				w.Write([]byte(`<GovTalkMessage><Header><MessageDetails><CorrelationID>corr_789</CorrelationID><PollInterval>0</PollInterval></MessageDetails></Header></GovTalkMessage>`))
			} else {
				w.WriteHeader(http.StatusOK)
				w.Write([]byte(`<GovTalkMessage><Header><MessageDetails><CorrelationID>corr_789</CorrelationID><PollInterval>0</PollInterval></MessageDetails></Header></GovTalkMessage>`))
			}
		}))
		defer mockServer.Close()

		mock, err := pgxmock.NewPool()
		require.NoError(t, err)
		defer mock.Close()
		repository.Pool = mock

		mock.ExpectExec("UPDATE filings").
			WithArgs(string(StateTransmitting), "", "", "fil_789").
			WillReturnResult(pgxmock.NewResult("UPDATE", 1))

		mock.ExpectExec("UPDATE filings").
			WithArgs(string(StatePolling), "processing", "corr_789", "fil_789").
			WillReturnResult(pgxmock.NewResult("UPDATE", 1))

		mock.ExpectExec("UPDATE filings").
			WithArgs(string(StateAccepted), "accepted", "corr_789", "fil_789").
			WillReturnResult(pgxmock.NewResult("UPDATE", 1))

		client := hmrc.NewClient(mockServer.URL)
		store := repository.NewFilingStore()

		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()

		err = RunPollingCycle(ctx, "fil_789", []byte("<GovTalkMessage><Header><MessageDetails><Class>HMRC-CT-CT600</Class></MessageDetails></Header></GovTalkMessage>"), client, store)
		assert.NoError(t, err)

		assert.NoError(t, mock.ExpectationsWereMet())
	})
}

func Test_Worker_PollsResponseEndPoint(t *testing.T) {
	t.Run("sends poll requests to the ResponseEndPoint the ack specified, not the submission URL", func(t *testing.T) {
		var pollHits int
		pollServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			pollHits++
			// A real poll request must be a GovTalk envelope with Qualifier=poll,
			// not the placeholder this endpoint is guarding against regressing to.
			body := make([]byte, r.ContentLength)
			r.Body.Read(body)
			if !bytes.Contains(body, []byte("<Qualifier>poll</Qualifier>")) {
				t.Errorf("poll request body missing Qualifier=poll: %s", body)
			}
			w.WriteHeader(http.StatusOK)
			w.Write([]byte(`<GovTalkMessage><Header><MessageDetails><CorrelationID>corr_ep</CorrelationID></MessageDetails></Header></GovTalkMessage>`))
		}))
		defer pollServer.Close()

		submitServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
			w.Write([]byte(`<GovTalkMessage><Header><MessageDetails><CorrelationID>corr_ep</CorrelationID><ResponseEndPoint PollInterval="1">` + pollServer.URL + `</ResponseEndPoint></MessageDetails></Header></GovTalkMessage>`))
		}))
		defer submitServer.Close()

		mock, err := pgxmock.NewPool()
		require.NoError(t, err)
		defer mock.Close()
		repository.Pool = mock

		mock.ExpectExec("UPDATE filings").
			WithArgs(string(StateTransmitting), "", "", "fil_ep").
			WillReturnResult(pgxmock.NewResult("UPDATE", 1))
		mock.ExpectExec("UPDATE filings").
			WithArgs(string(StatePolling), "processing", "corr_ep", "fil_ep").
			WillReturnResult(pgxmock.NewResult("UPDATE", 1))
		mock.ExpectExec("UPDATE filings").
			WithArgs(string(StateAccepted), "accepted", "corr_ep", "fil_ep").
			WillReturnResult(pgxmock.NewResult("UPDATE", 1))

		client := hmrc.NewClient(submitServer.URL)
		store := repository.NewFilingStore()

		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()

		err = RunPollingCycle(ctx, "fil_ep", []byte("<GovTalkMessage><Header><MessageDetails><Class>HMRC-CT-CT600</Class></MessageDetails></Header></GovTalkMessage>"), client, store)
		assert.NoError(t, err)
		assert.Equal(t, 1, pollHits)

		assert.NoError(t, mock.ExpectationsWereMet())
	})
}

func Test_Worker_GracefulShutdown(t *testing.T) {
	t.Run("cancels polling when context is cancelled", func(t *testing.T) {
		mockServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
			w.Write([]byte(`<GovTalkMessage><Header><MessageDetails><CorrelationID>corr_cancel</CorrelationID><PollInterval>30</PollInterval></MessageDetails></Header></GovTalkMessage>`))
		}))
		defer mockServer.Close()

		mock, err := pgxmock.NewPool()
		require.NoError(t, err)
		defer mock.Close()
		repository.Pool = mock

		mock.ExpectExec("UPDATE filings").
			WithArgs(string(StateTransmitting), "", "", "fil_cancel").
			WillReturnResult(pgxmock.NewResult("UPDATE", 1))

		mock.ExpectExec("UPDATE filings").
			WithArgs(string(StatePolling), "processing", "corr_cancel", "fil_cancel").
			WillReturnResult(pgxmock.NewResult("UPDATE", 1))

		client := hmrc.NewClient(mockServer.URL)
		store := repository.NewFilingStore()

		ctx, cancel := context.WithCancel(context.Background())

		done := make(chan error, 1)
		go func() {
			done <- RunPollingCycle(ctx, "fil_cancel", []byte("<xml></xml>"), client, store)
		}()

		time.Sleep(100 * time.Millisecond)
		cancel()

		select {
		case err := <-done:
			assert.Error(t, err)
			assert.Equal(t, context.Canceled, err)
		case <-time.After(5 * time.Second):
			t.Fatal("worker did not shut down after context cancellation")
		}

		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("returns context deadline exceeded on timeout", func(t *testing.T) {
		mockServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
			w.Write([]byte(`<GovTalkMessage><Header><MessageDetails><CorrelationID>corr_timeout</CorrelationID><PollInterval>30</PollInterval></MessageDetails></Header></GovTalkMessage>`))
		}))
		defer mockServer.Close()

		mock, err := pgxmock.NewPool()
		require.NoError(t, err)
		defer mock.Close()
		repository.Pool = mock

		mock.ExpectExec("UPDATE filings").
			WithArgs(string(StateTransmitting), "", "", "fil_timeout").
			WillReturnResult(pgxmock.NewResult("UPDATE", 1))

		mock.ExpectExec("UPDATE filings").
			WithArgs(string(StatePolling), "processing", "corr_timeout", "fil_timeout").
			WillReturnResult(pgxmock.NewResult("UPDATE", 1))

		client := hmrc.NewClient(mockServer.URL)
		store := repository.NewFilingStore()

		ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
		defer cancel()

		err = RunPollingCycle(ctx, "fil_timeout", []byte("<xml></xml>"), client, store)
		assert.Error(t, err)
		assert.Equal(t, context.DeadlineExceeded, err)

		assert.NoError(t, mock.ExpectationsWereMet())
	})
}
