package service

import (
	"bytes"
	"context"
	"encoding/xml"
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

// A poll acknowledgement is not an outcome. These guard the rule that a
// filing only reaches ACCEPTED when HMRC reports the final response — an
// acknowledgement that happens to arrive first says nothing about the return.
func Test_Worker_PollsUntilHMRCGivesAVerdict(t *testing.T) {
	const submission = `<GovTalkMessage><Header><MessageDetails><Class>HMRC-CT-CT600</Class></MessageDetails></Header></GovTalkMessage>`

	t.Run("keeps polling through acknowledgements and accepts only on the response qualifier", func(t *testing.T) {
		var polls int
		mockServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			polls++
			w.WriteHeader(http.StatusOK)
			if polls < 3 {
				// HMRC has queued the return and wants another poll.
				w.Write([]byte(`<GovTalkMessage><Header><MessageDetails><CorrelationID>corr_ack</CorrelationID><Qualifier>poll</Qualifier><PollInterval>1</PollInterval></MessageDetails></Header><Body><IRenvelope/></Body></GovTalkMessage>`))
				return
			}
			w.Write([]byte(`<GovTalkMessage><Header><MessageDetails><CorrelationID>corr_ack</CorrelationID><Qualifier>response</Qualifier></MessageDetails></Header><Body><IRenvelope/></Body></GovTalkMessage>`))
		}))
		defer mockServer.Close()

		mock, err := pgxmock.NewPool()
		require.NoError(t, err)
		defer mock.Close()
		repository.Pool = mock

		mock.ExpectExec("UPDATE filings").
			WithArgs(string(StateTransmitting), "", "", "fil_ack").
			WillReturnResult(pgxmock.NewResult("UPDATE", 1))
		mock.ExpectExec("UPDATE filings").
			WithArgs(string(StatePolling), "processing", "corr_ack", "fil_ack").
			WillReturnResult(pgxmock.NewResult("UPDATE", 1))
		mock.ExpectExec("UPDATE filings").
			WithArgs(string(StateAccepted), "accepted", "corr_ack", "fil_ack").
			WillReturnResult(pgxmock.NewResult("UPDATE", 1))

		client := hmrc.NewClient(mockServer.URL)
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()

		err = RunPollingCycle(ctx, "fil_ack", []byte(submission), client, repository.NewFilingStore())
		assert.NoError(t, err)
		// Two acknowledgements had to be seen through before the result.
		assert.Equal(t, 3, polls)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("rejects on an error qualifier even when HMRC reports no detail", func(t *testing.T) {
		calls := 0
		mockServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			calls++
			w.WriteHeader(http.StatusOK)
			if calls == 1 {
				w.Write([]byte(`<GovTalkMessage><Header><MessageDetails><CorrelationID>corr_q</CorrelationID><PollInterval>1</PollInterval></MessageDetails></Header></GovTalkMessage>`))
				return
			}
			w.Write([]byte(`<GovTalkMessage><Header><MessageDetails><CorrelationID>corr_q</CorrelationID><Qualifier>error</Qualifier></MessageDetails></Header></GovTalkMessage>`))
		}))
		defer mockServer.Close()

		mock, err := pgxmock.NewPool()
		require.NoError(t, err)
		defer mock.Close()
		repository.Pool = mock

		mock.ExpectExec("UPDATE filings").
			WithArgs(string(StateTransmitting), "", "", "fil_q").
			WillReturnResult(pgxmock.NewResult("UPDATE", 1))
		mock.ExpectExec("UPDATE filings").
			WithArgs(string(StatePolling), "processing", "corr_q", "fil_q").
			WillReturnResult(pgxmock.NewResult("UPDATE", 1))
		mock.ExpectExec("UPDATE filings").
			WithArgs(string(StateRejected), "rejected", "corr_q", "fil_q").
			WillReturnResult(pgxmock.NewResult("UPDATE", 1))

		client := hmrc.NewClient(mockServer.URL)
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()

		err = RunPollingCycle(ctx, "fil_q", []byte(submission), client, repository.NewFilingStore())
		assert.Error(t, err)
		assert.Equal(t, 2, calls)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("rejects a submission HMRC answered with business errors", func(t *testing.T) {
		calls := 0
		mockServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			calls++
			w.WriteHeader(http.StatusOK)
			if calls == 1 {
				w.Write([]byte(`<GovTalkMessage><Header><MessageDetails><CorrelationID>corr_b</CorrelationID><PollInterval>1</PollInterval></MessageDetails></Header></GovTalkMessage>`))
				return
			}
			// Qualifier "response" would otherwise read as success, but the
			// body rejects the return.
			w.Write([]byte(`<GovTalkMessage><Header><MessageDetails><CorrelationID>corr_b</CorrelationID><Qualifier>response</Qualifier></MessageDetails></Header>` +
				`<Body><ErrorResponse xmlns="http://www.govtalk.gov.uk/CM/errorresponse"><Error><Number>9234</Number><Type>business</Type>` +
				`<Text>Box 440 must equal Box 430 minus Box 435</Text></Error></ErrorResponse></Body></GovTalkMessage>`))
		}))
		defer mockServer.Close()

		mock, err := pgxmock.NewPool()
		require.NoError(t, err)
		defer mock.Close()
		repository.Pool = mock

		mock.ExpectExec("UPDATE filings").
			WithArgs(string(StateTransmitting), "", "", "fil_b").
			WillReturnResult(pgxmock.NewResult("UPDATE", 1))
		mock.ExpectExec("UPDATE filings").
			WithArgs(string(StatePolling), "processing", "corr_b", "fil_b").
			WillReturnResult(pgxmock.NewResult("UPDATE", 1))
		// A rejected return must never be recorded as accepted.
		mock.ExpectExec("UPDATE filings").
			WithArgs(string(StateRejected), "error", "corr_b", "fil_b").
			WillReturnResult(pgxmock.NewResult("UPDATE", 1))

		client := hmrc.NewClient(mockServer.URL)
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()

		err = RunPollingCycle(ctx, "fil_b", []byte(submission), client, repository.NewFilingStore())
		assert.Error(t, err)
		assert.Contains(t, err.Error(), "9234")
		assert.Equal(t, 2, calls)
		assert.NoError(t, mock.ExpectationsWereMet())
	})
}

func Test_ClassifyPollResponse(t *testing.T) {
	ack := `<GovTalkMessage><Header><MessageDetails><Qualifier>poll</Qualifier><ResponseEndPoint PollInterval="10">https://example.test/poll</ResponseEndPoint></MessageDetails></Header></GovTalkMessage>`
	result := `<GovTalkMessage><Header><MessageDetails><Qualifier>response</Qualifier></MessageDetails></Header><Body><IRenvelope/></Body></GovTalkMessage>`
	badBox := `<GovTalkMessage><Header><MessageDetails><Qualifier>response</Qualifier></MessageDetails></Header>` +
		`<Body><ErrorResponse><Error><Number>9234</Number><Type>business</Type><Text>Box 440 must equal Box 430 minus Box 435</Text></Error></ErrorResponse></Body></GovTalkMessage>`

	cases := []struct {
		name     string
		document string
		want     pollOutcome
	}{
		{"acknowledgement is not an outcome", ack, outcomePending},
		{"result qualifier is a success", result, outcomeAccepted},
		{"business errors beat the result qualifier", badBox, outcomeRejected},
		{"error qualifier with no detail is a rejection", `<GovTalkMessage><Header><MessageDetails><Qualifier>error</Qualifier></MessageDetails></Header></GovTalkMessage>`, outcomeRejected},
		{"no qualifier but a pending interval keeps polling", `<GovTalkMessage><Header><MessageDetails><PollInterval>10</PollInterval></MessageDetails></Header></GovTalkMessage>`, outcomePending},
		{"no qualifier and no pending interval is a result", `<GovTalkMessage><Header><MessageDetails/></Header></GovTalkMessage>`, outcomeAccepted},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var parsed hmrc.GovTalkResponse
			require.NoError(t, xml.Unmarshal([]byte(tc.document), &parsed))

			got, _ := classifyPollResponse(&parsed)
			assert.Equal(t, tc.want, got)
		})
	}
}
