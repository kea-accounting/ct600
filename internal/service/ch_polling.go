package service

import (
	"context"
	"fmt"
	"log"
	"strings"
	"time"

	"kea-api/internal/ch/filing"
	"kea-api/internal/repository"
)

// Companies House submission status codes. The gateway reports the status of a
// submission with an upper-case code; anything not recognised here is treated
// as still in progress rather than as a terminal state.
const (
	chStatusAccepted = "ACCEPTED"
	chStatusRejected = "REJECTED"
)

// chPollInterval is how often the submission status is re-read. It is a
// variable so tests can shorten it. Companies House
// processes accounts asynchronously and does not publish a poll interval, so
// this is a conservative fixed cadence rather than a gateway-supplied one.
var chPollInterval = 15 * time.Second

// chMaxPollAttempts bounds the poll loop: at the default interval this is
// about an hour of waiting before a submission is given up on.
const chMaxPollAttempts = 240

// RunCHStatusPolling resolves a Companies House submission's fate in the
// background.
//
// It is started after the submission itself has succeeded, because only then is
// there a submission number to ask about. Unlike the HMRC poller this does not
// transmit anything, so there is no resubmission risk on failure: if the status
// cannot be determined the filing is left in a non-terminal state and the
// caller can resolve it later with GetSubmissionStatus.
func RunCHStatusPolling(ctx context.Context, filingID, submissionID string, client *filing.Client, ds repository.FilingRepository) error {
	pollSem <- struct{}{}
	defer func() { <-pollSem }()

	if err := ds.UpdateCHState(ctx, filingID, string(StatePolling), "submitted", submissionID); err != nil {
		return fmt.Errorf("ch polling: record polling state: %w", err)
	}

	for attempt := 0; attempt < chMaxPollAttempts; attempt++ {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(chPollInterval):
		}

		statuses, err := client.GetSubmissionStatus(ctx, submissionID)
		if err != nil {
			// A status read failure says nothing about the submission itself:
			// it was already accepted by the gateway. Leave the filing in
			// POLLING rather than rejecting it on a transient read failure.
			log.Printf("ch: filing %s submission %s: status read failed (attempt %d): %v",
				filingID, submissionID, attempt+1, err)
			continue
		}

		status, ok := findCHStatus(statuses, submissionID)
		if !ok {
			// The submission is not listed yet. Companies House can take a
			// moment to register a submission it has just accepted.
			continue
		}

		switch normaliseCHStatus(status.StatusCode) {
		case chStatusAccepted:
			if err := ds.UpdateCHState(ctx, filingID, string(StateAccepted), chStatusAccepted, submissionID); err != nil {
				return fmt.Errorf("ch polling: record accepted: %w", err)
			}
			log.Printf("ch: filing %s submission %s accepted", filingID, submissionID)
			return nil

		case chStatusRejected:
			if err := ds.UpdateCHState(ctx, filingID, string(StateRejected), chStatusRejected, submissionID); err != nil {
				return fmt.Errorf("ch polling: record rejected: %w", err)
			}
			log.Printf("ch: filing %s submission %s rejected", filingID, submissionID)
			return nil
		}
	}

	return fmt.Errorf("ch polling exceeded %d attempts for filing %s", chMaxPollAttempts, filingID)
}

// findCHStatus picks the entry for the submission being polled. The gateway is
// asked for one submission number, but it may answer with the presenter's
// whole list, so match on the number rather than trusting the position.
func findCHStatus(statuses []filing.SubmissionStatus, submissionID string) (filing.SubmissionStatus, bool) {
	for _, s := range statuses {
		if s.SubmissionNumber == submissionID {
			return s, true
		}
	}
	if len(statuses) == 1 && statuses[0].SubmissionNumber == "" {
		return statuses[0], true
	}
	return filing.SubmissionStatus{}, false
}

// normaliseCHStatus folds the gateway's status code to the comparison form, so
// "Accepted", "accepted" and "ACCEPTED" are one state.
func normaliseCHStatus(code string) string {
	return strings.ToUpper(strings.TrimSpace(code))
}
