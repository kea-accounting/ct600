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

// defaultPollInterval is used when HMRC doesn't say how long to wait, so a
// poll loop can never spin.
const defaultPollInterval = 10 * time.Second

type pollOutcome int

const (
	// outcomePending means HMRC has not produced a verdict yet.
	outcomePending pollOutcome = iota
	outcomeAccepted
	outcomeRejected
)

// classifyPollResponse decides what a poll response means. It is the only
// place a filing may be called successful, and it is deliberately strict: a
// response counts as accepted solely when HMRC reports no errors and does not
// ask to be polled again. Anything carrying GovTalk or business errors is a
// rejection even if the qualifier would otherwise read as a result.
//
// The qualifier is authoritative. It is absent only from the simplified
// fixtures some gateways send, for which the requested poll interval is the
// fallback signal: a non-zero interval means more is coming.
func classifyPollResponse(r *hmrc.GovTalkResponse) (pollOutcome, string) {
	if errs := r.Errors(); len(errs) > 0 {
		return outcomeRejected, hmrc.FormatErrors(errs)
	}

	switch r.Header.MessageDetails.Qualifier {
	case hmrc.QualifierPoll:
		return outcomePending, ""
	case hmrc.QualifierError:
		return outcomeRejected, "HMRC returned an error qualifier without reporting detail"
	case hmrc.QualifierResponse:
		return outcomeAccepted, ""
	}

	if r.EffectivePollInterval() > 0 {
		return outcomePending, ""
	}
	return outcomeAccepted, ""
}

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
		pollInterval = defaultPollInterval
	}
	log.Printf("Filing %s acknowledged by HMRC (correlationID=%s); polling %s every %s", filingID, corrID, pollURL, pollInterval)

	// 2. Polling Loop — bounded so a stuck submission can't poll forever.
	// Polling continues until HMRC gives a verdict; only the qualifier on the
	// response says whether there is one yet.
	const maxPollAttempts = 120
	for attempt := 1; attempt <= maxPollAttempts; attempt++ {
		select {
		case <-ctx.Done():
			log.Printf("Filing %s polling cancelled after %d attempt(s): %v", filingID, attempt-1, ctx.Err())
			return ctx.Err()
		case <-time.After(pollInterval):
		}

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

		// Persist every response, clean round trip or not. The poll that
		// carries HMRC's verdict is the only record of why a filing failed,
		// and it is overwritten by whatever comes after it.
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

		outcome, reason := classifyPollResponse(pollResp)
		switch outcome {
		case outcomeRejected:
			log.Printf("Filing %s REJECTED by HMRC (correlationID=%s) on poll %d/%d: %s", filingID, corrID, attempt, maxPollAttempts, reason)
			ds.UpdateState(ctx, filingID, string(StateRejected), "rejected", corrID)
			return fmt.Errorf("HMRC rejected filing %s (correlationID=%s): %s", filingID, corrID, reason)
		case outcomeAccepted:
			ds.UpdateState(ctx, filingID, string(StateAccepted), "accepted", corrID)
			log.Printf("Filing %s ACCEPTED by HMRC (correlationID=%s) after %d poll(s)", filingID, corrID, attempt)
			// Optional: Queue DELETE_REQUEST to clean up transaction engine queue
			return nil
		}

		// No verdict yet — HMRC has queued the return and wants another poll.
		log.Printf("Filing %s poll %d/%d: HMRC still processing (next pollInterval=%ds)", filingID, attempt, maxPollAttempts, pollResp.EffectivePollInterval())
		if next := pollResp.EffectivePollInterval(); next > 0 {
			pollInterval = time.Duration(next) * time.Second
		} else {
			pollInterval = defaultPollInterval
		}
	}

	// Maximum poll attempts reached without a terminal response: stop polling so
	// the background goroutine cannot run indefinitely.
	ds.UpdateState(ctx, filingID, string(StateRejected), "poll_timeout", corrID)
	log.Printf("polling exceeded %d attempts for filing %s", maxPollAttempts, filingID)
	return fmt.Errorf("polling exceeded %d attempts for filing %s", maxPollAttempts, filingID)
}
