package service
import (
    "context"
    "encoding/json"
    "fmt"
    "log"
    "net/http"
    "time"

    "kea-api/internal/hmrc"
    "kea-api/internal/repository"
)

// pollSem bounds how many filings may poll the HMRC gateway concurrently,
// protecting this process and HMRC quota from a runaway submission flood.
var pollSem = make(chan struct{}, 64)

type WorkerState string

const (
	StateDraft        WorkerState = "DRAFT"
	StatePending      WorkerState = "PENDING"
	StateTransmitting WorkerState = "TRANSMITTING"
	StatePolling      WorkerState = "POLLING"
	StateAccepted     WorkerState = "ACCEPTED"
	StateRejected     WorkerState = "REJECTED"
)

// RunPollingCycle starts the background async DSP state machine logic.
// An optional extraHeaders set (HMRC fraud-prevention Gov-Client-* headers)
// is forwarded on the initial submission.
func RunPollingCycle(ctx context.Context, filingID string, payload []byte, client *hmrc.Client, ds repository.FilingRepository, extraHeaders ...http.Header) error {
	// Bound how many poll cycles run at once (each leaks an outbound poller).
	pollSem <- struct{}{}
	defer func() { <-pollSem }()

	// 1. Enter Transmitting State
	ds.UpdateState(ctx, filingID, string(StateTransmitting), "", "")

	var headers http.Header
	if len(extraHeaders) > 0 {
		headers = extraHeaders[0]
	}

	// Post the payload to the Gateway
	resp, err := client.SubmitWithHeaders(payload, headers)
	if err != nil {
		var respToSave *hmrc.GovTalkResponse
		if resp != nil {
			respToSave = resp
		} else {
			respToSave = &hmrc.GovTalkResponse{}
			respToSave.GovTalkDetails.GovTalkErrors.Error = []hmrc.GovTalkError{
				{
					Number:  "FATAL",
					Type:    "fatal",
					Message: err.Error(),
				},
			}
		}
		if respJSON, mErr := json.Marshal(respToSave); mErr == nil {
			_ = ds.SaveResponse(ctx, filingID, respJSON)
		}
		ds.UpdateState(ctx, filingID, string(StateRejected), "rejected", "")
		log.Printf("Filing %s REJECTED on submission: %v", filingID, err)
		return err
	}

	// Read initial properties
	corrID := resp.Header.MessageDetails.CorrelationID
	ds.UpdateState(ctx, filingID, string(StatePolling), "processing", corrID)

	// HMRC's acknowledgement can hand back a ResponseEndPoint distinct from
	// the submission URL; subsequent polls must target that URL instead of
	// re-posting to the original endpoint.
	pollURL := resp.PollURL()
	if pollURL == "" {
		pollURL = client.BaseURL
	}

	pollInterval := time.Duration(resp.EffectivePollInterval()) * time.Second
	if pollInterval == 0 {
		pollInterval = 10 * time.Second
	}
	log.Printf("Filing %s acknowledged by HMRC (correlationID=%s); polling %s every %s", filingID, corrID, pollURL, pollInterval)

	// 2. Polling Loop — bounded so a stuck submission can't poll forever.
	const maxPollAttempts = 120
	for attempt := 1; attempt <= maxPollAttempts; attempt++ {
		select {
		case <-ctx.Done():
			log.Printf("Filing %s polling cancelled after %d attempt(s): %v", filingID, attempt-1, ctx.Err())
			return ctx.Err()
		case <-time.After(pollInterval):
			// Poll the HMRC endpoint again using a proper GovTalk poll
			// envelope, mirroring the Class/GatewayTest/credentials of the
			// original submission.
			pollPayload, buildErr := BuildPollMessage(payload, corrID)
			if buildErr != nil {
				log.Printf("Filing %s REJECTED: could not build poll request %d/%d: %v", filingID, attempt, maxPollAttempts, buildErr)
				ds.UpdateState(ctx, filingID, string(StateRejected), "error", corrID)
				return buildErr
			}
			pollResp, pollErr := client.SubmitToWithHeaders(pollURL, pollPayload, headers)

			if pollResp != nil {
				if respJSON, err := json.Marshal(pollResp); err == nil {
					_ = ds.SaveResponse(ctx, filingID, respJSON)
				}
			}

			if pollErr != nil {
				// Stop polling on terminal error
				log.Printf("Filing %s REJECTED: poll %d/%d failed: %v", filingID, attempt, maxPollAttempts, pollErr)
				ds.UpdateState(ctx, filingID, string(StateRejected), "error", corrID)
				return pollErr
			}

			// The gateway may rotate the endpoint again on subsequent polls.
			if next := pollResp.PollURL(); next != "" {
				pollURL = next
			}
            ds.UpdateState(ctx, filingID, string(StateAccepted), "accepted", corrID)
            log.Printf("Filing %s ACCEPTED by HMRC (correlationID=%s) after %d poll(s)", filingID, corrID, attempt)
            // Optional: Queue DELETE_REQUEST to clean up transaction engine queue
            return nil

			// Keep waiting
			log.Printf("Filing %s poll %d/%d: HMRC still processing (next pollInterval=%ds)", filingID, attempt, maxPollAttempts, pollResp.EffectivePollInterval())
			pollInterval = time.Duration(pollResp.EffectivePollInterval()) * time.Second
		}
	}

	// Maximum poll attempts reached without a terminal response: stop polling so
	// the background goroutine cannot run indefinitely.
	ds.UpdateState(ctx, filingID, string(StateRejected), "poll_timeout", corrID)
	log.Printf("polling exceeded %d attempts for filing %s", maxPollAttempts, filingID)
	return fmt.Errorf("polling exceeded %d attempts for filing %s", maxPollAttempts, filingID)
}
