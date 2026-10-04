package service

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"kea-api/internal/ch/filing"
	"kea-api/internal/repository"
)

// chStatusEnvelope builds a Companies House submission status response.
func chStatusEnvelope(entries ...[2]string) string {
	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="UTF-8"?>`)
	b.WriteString(`<GovTalkMessage xmlns="http://www.govtalk.gov.uk/CM/envelope">`)
	b.WriteString(`<EnvelopeVersion>1.0</EnvelopeVersion>`)
	b.WriteString(`<Header><MessageDetails><Class>GetSubmissionStatusResponse</Class>` +
		`<Qualifier>response</Qualifier><TransactionID>1</TransactionID></MessageDetails></Header>`)
	b.WriteString(`<GovTalkDetails><Keys/></GovTalkDetails>`)
	b.WriteString(`<Body><SubmissionStatus xmlns="http://xmlgw.companieshouse.gov.uk">`)
	for _, e := range entries {
		fmt.Fprintf(&b, `<Status><SubmissionNumber>%s</SubmissionNumber><StatusCode>%s</StatusCode></Status>`, e[0], e[1])
	}
	b.WriteString(`</SubmissionStatus></Body></GovTalkMessage>`)
	return b.String()
}

// newCHPollingFixture wires a filing client to a stub gateway and a filing
// record in the memory store.
func newCHPollingFixture(t *testing.T, responses ...string) (*filing.Client, *repository.MemoryFilingStore, string) {
	t.Helper()

	store := repository.NewMemoryFilingStore()
	ctx := context.Background()
	if err := store.CreateFiling(ctx, "fil_1", "ch_accounts", "org_1", "", "01234567", "Acme Ltd",
		"", "2025-03-31", "live", string(StatePending), nil); err != nil {
		t.Fatalf("CreateFiling: %v", err)
	}

	var call int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body := chStatusEnvelope([2]string{"S00001", "PENDING"})
		if call < len(responses) {
			body = responses[call]
		}
		call++
		io.WriteString(w, body)
	}))
	t.Cleanup(srv.Close)

	client, err := filing.NewClient(filing.Config{
		PresenterID:               "PRESENTER",
		AuthenticationValue:       "AUTHENT",
		CompanyNumber:             "01234567",
		CompanyAuthenticationCode: "ABCD1234",
		GatewayURL:                srv.URL,
	}, filing.NewMemoryCounter(0, 0))
	if err != nil {
		t.Fatalf("filing.NewClient: %v", err)
	}
	return client, store, srv.URL
}

// shortenPolling makes the poll loop run fast enough for a test and restores
// the production interval afterwards.
func shortenPolling(t *testing.T) {
	t.Helper()
	prev := chPollInterval
	chPollInterval = time.Millisecond
	t.Cleanup(func() { chPollInterval = prev })
}

func TestCHPollingResolvesToAccepted(t *testing.T) {
	shortenPolling(t)
	client, store, _ := newCHPollingFixture(t,
		chStatusEnvelope([2]string{"S00001", "PENDING"}),
		chStatusEnvelope([2]string{"S00001", "ACCEPTED"}),
	)

	if err := RunCHStatusPolling(context.Background(), "fil_1", "S00001", client, store); err != nil {
		t.Fatalf("RunCHStatusPolling: %v", err)
	}

	rec, err := store.GetFiling(context.Background(), "fil_1")
	if err != nil {
		t.Fatalf("GetFiling: %v", err)
	}
	if rec.Status != string(StateAccepted) {
		t.Errorf("status = %q, want %q", rec.Status, StateAccepted)
	}
	if rec.CHStatus != "ACCEPTED" {
		t.Errorf("ch_status = %q, want ACCEPTED", rec.CHStatus)
	}
	if rec.CHSubmissionID != "S00001" {
		t.Errorf("ch_submission_id = %q, want S00001", rec.CHSubmissionID)
	}
}

func TestCHPollingResolvesToRejected(t *testing.T) {
	shortenPolling(t)
	client, store, _ := newCHPollingFixture(t, chStatusEnvelope([2]string{"S00001", "REJECTED"}))

	if err := RunCHStatusPolling(context.Background(), "fil_1", "S00001", client, store); err != nil {
		t.Fatalf("RunCHStatusPolling: %v", err)
	}

	rec, err := store.GetFiling(context.Background(), "fil_1")
	if err != nil {
		t.Fatalf("GetFiling: %v", err)
	}
	if rec.Status != string(StateRejected) {
		t.Errorf("status = %q, want %q", rec.Status, StateRejected)
	}
}

// TestCHPollingMatchesTheRightSubmission guards against resolving on another
// submission's status: the gateway may answer with the presenter's whole list.
func TestCHPollingMatchesTheRightSubmission(t *testing.T) {
	shortenPolling(t)
	// The polled submission S00001 is REJECTED, while another submission in the
	// same response is ACCEPTED and is listed first. A poller that took the
	// first entry, or simply any entry, would resolve ACCEPTED here.
	client, store, _ := newCHPollingFixture(t,
		chStatusEnvelope(
			[2]string{"S00099", "ACCEPTED"},
			[2]string{"S00001", "REJECTED"},
		),
	)

	if err := RunCHStatusPolling(context.Background(), "fil_1", "S00001", client, store); err != nil {
		t.Fatalf("RunCHStatusPolling: %v", err)
	}

	rec, err := store.GetFiling(context.Background(), "fil_1")
	if err != nil {
		t.Fatalf("GetFiling: %v", err)
	}
	// The polled submission is S00001, which ends REJECTED even though another
	// submission in the same response is ACCEPTED.
	if rec.Status != string(StateRejected) {
		t.Errorf("status = %q, want %q: resolved on the wrong submission", rec.Status, StateRejected)
	}
}

// TestCHPollingKeepsPollingWhileSubmissionNotListed covers Companies House
// registering a submission slightly after it is accepted.
func TestCHPollingKeepsPollingWhileSubmissionNotListed(t *testing.T) {
	shortenPolling(t)
	client, store, _ := newCHPollingFixture(t,
		chStatusEnvelope([2]string{"S00002", "ACCEPTED"}),
		chStatusEnvelope([2]string{"S00001", "ACCEPTED"}),
	)

	if err := RunCHStatusPolling(context.Background(), "fil_1", "S00001", client, store); err != nil {
		t.Fatalf("RunCHStatusPolling: %v", err)
	}

	rec, _ := store.GetFiling(context.Background(), "fil_1")
	if rec.Status != string(StateAccepted) {
		t.Errorf("status = %q, want ACCEPTED", rec.Status)
	}
}

// TestCHPollingSurvivesStatusReadFailure checks a transient read failure does
// not reject a filing that Companies House has already accepted.
func TestCHPollingSurvivesStatusReadFailure(t *testing.T) {
	shortenPolling(t)

	store := repository.NewMemoryFilingStore()
	if err := store.CreateFiling(context.Background(), "fil_1", "ch_accounts", "org_1", "",
		"01234567", "Acme Ltd", "", "2025-03-31", "live", string(StatePending), nil); err != nil {
		t.Fatalf("CreateFiling: %v", err)
	}

	var call int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		call++
		if call == 1 {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		io.WriteString(w, chStatusEnvelope([2]string{"S00001", "ACCEPTED"}))
	}))
	t.Cleanup(srv.Close)

	client, err := filing.NewClient(filing.Config{
		PresenterID: "PRESENTER", AuthenticationValue: "AUTHENT",
		CompanyNumber: "01234567", CompanyAuthenticationCode: "ABCD1234",
		GatewayURL: srv.URL,
	}, filing.NewMemoryCounter(0, 0))
	if err != nil {
		t.Fatalf("filing.NewClient: %v", err)
	}

	if err := RunCHStatusPolling(context.Background(), "fil_1", "S00001", client, store); err != nil {
		t.Fatalf("RunCHStatusPolling: %v", err)
	}

	rec, _ := store.GetFiling(context.Background(), "fil_1")
	if rec.Status != string(StateAccepted) {
		t.Errorf("status = %q, want ACCEPTED despite the first read failing", rec.Status)
	}
}

func TestCHPollingRespectsContextCancellation(t *testing.T) {
	shortenPolling(t)
	client, store, _ := newCHPollingFixture(t)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	if err := RunCHStatusPolling(ctx, "fil_1", "S00001", client, store); err == nil {
		t.Fatal("expected the cancelled context to stop polling")
	}
}

func TestFindCHStatus(t *testing.T) {
	statuses := []filing.SubmissionStatus{
		{SubmissionNumber: "S00001", StatusCode: "PENDING"},
		{SubmissionNumber: "S00002", StatusCode: "ACCEPTED"},
	}

	got, ok := findCHStatus(statuses, "S00002")
	if !ok || got.StatusCode != "ACCEPTED" {
		t.Errorf("findCHStatus(S00002) = %+v, %v", got, ok)
	}

	if _, ok := findCHStatus(statuses, "S00009"); ok {
		t.Error("findCHStatus should not match a submission that is not listed")
	}
}

func TestNormaliseCHStatus(t *testing.T) {
	cases := map[string]string{
		"ACCEPTED":   "ACCEPTED",
		"accepted":   "ACCEPTED",
		" Accepted ": "ACCEPTED",
		"REJECTED":   "REJECTED",
		"":           "",
	}
	for in, want := range cases {
		if got := normaliseCHStatus(in); got != want {
			t.Errorf("normaliseCHStatus(%q) = %q, want %q", in, got, want)
		}
	}
}
