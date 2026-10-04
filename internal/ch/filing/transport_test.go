package filing

import (
	"context"
	"crypto/x509"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// TestTLSFailureIsClassifiedSeparately proves a certificate trust failure is
// reported as TLS rather than as a transient network error. httptest's TLS
// server uses a self-signed certificate, so the default client rejects it with
// a genuine x509 error.
func TestTLSFailureIsClassifiedSeparately(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	t.Cleanup(srv.Close)

	c, err := NewClient(testConfig(), NewMemoryCounter(0, 0), WithGatewayURL(srv.URL))
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}

	_, err = c.GetCompanyData(context.Background(), "2016-05-13")
	trErr, ok := err.(*TransportError)
	if !ok {
		t.Fatalf("error type = %T, want *TransportError", err)
	}
	if trErr.Kind != TransportTLS {
		t.Errorf("Kind = %q, want %q (underlying: %v)", trErr.Kind, TransportTLS, trErr.Err)
	}
	if trErr.Unwrap() == nil {
		t.Error("Unwrap should expose the underlying cause")
	}
}

// TestConnectionFailureIsNetworkError checks the ordinary connection failure is
// not mistaken for a certificate problem, so it is still treated as retryable.
func TestConnectionFailureIsNetworkError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	url := srv.URL
	srv.Close() // nothing is listening now

	c, err := NewClient(testConfig(), NewMemoryCounter(0, 0), WithGatewayURL(url))
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}

	_, err = c.GetCompanyData(context.Background(), "2016-05-13")
	trErr, ok := err.(*TransportError)
	if !ok {
		t.Fatalf("error type = %T, want *TransportError", err)
	}
	if trErr.Kind != TransportNetwork {
		t.Errorf("Kind = %q, want %q (underlying: %v)", trErr.Kind, TransportNetwork, trErr.Err)
	}
}

func TestTransportErrorMessage(t *testing.T) {
	cases := []struct {
		name string
		err  *TransportError
		want []string
	}{
		{
			name: "with operation and status",
			err:  &TransportError{Kind: TransportStatus, Op: "SubmitAccounts", StatusCode: 503},
			want: []string{"SubmitAccounts", "status", "HTTP 503"},
		},
		{
			name: "with cause",
			err:  &TransportError{Kind: TransportNetwork, Op: "SubmitAccounts", Err: errors.New("boom")},
			want: []string{"SubmitAccounts", "network", "boom"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := tc.err.Error()
			for _, want := range tc.want {
				if !strings.Contains(got, want) {
					t.Errorf("Error() = %q, want it to contain %q", got, want)
				}
			}
		})
	}
}

// TestCustomHTTPClientIsUsed checks the transport hook actually takes effect, so
// a caller can impose its own timeout or proxy policy.
func TestCustomHTTPClientIsUsed(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(envelope(`<Body/>`)))
	}))
	t.Cleanup(srv.Close)

	custom := &http.Client{}
	c, err := NewClient(testConfig(), NewMemoryCounter(0, 0),
		WithGatewayURL(srv.URL),
		WithHTTPClient(custom),
	)
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}

	if _, err := c.SubmitAccounts(context.Background(), accountsRequest()); err != nil {
		t.Fatalf("SubmitAccounts: %v", err)
	}
	if c.httpClient != custom {
		t.Error("WithHTTPClient did not replace the HTTP client")
	}
}

func TestTrimForLogCapsLongBodies(t *testing.T) {
	if got := trimForLog([]byte("short")); got != "short" {
		t.Errorf("trimForLog short body = %q, want it unchanged", got)
	}

	long := strings.Repeat("a", maxErrorBodyBytes+500)
	got := trimForLog([]byte(long))
	if len(got) != maxErrorBodyBytes+3 {
		t.Errorf("trimForLog length = %d, want %d plus the ellipsis", len(got), maxErrorBodyBytes)
	}
	if !strings.HasSuffix(got, "...") {
		t.Error("trimForLog should mark a truncated body")
	}
}

func TestNewEnvelopePropagatesCounterFailure(t *testing.T) {
	_, err := newEnvelope(testConfig(), nil, ClassAccounts, Body{}, func() (string, error) {
		return "", errors.New("counter exhausted")
	})
	if err == nil {
		t.Fatal("expected the counter failure to propagate")
	}
	if !strings.Contains(err.Error(), "counter exhausted") {
		t.Errorf("error = %v, want it to wrap the counter failure", err)
	}
}

func TestCounterFailureBlocksSubmission(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("no request should reach the gateway when the counter fails")
	}))
	t.Cleanup(srv.Close)

	c, err := NewClient(testConfig(), failingCounter{}, WithGatewayURL(srv.URL))
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}

	if _, err := c.SubmitAccounts(context.Background(), accountsRequest()); err == nil {
		t.Fatal("expected the submission to fail when the counter does")
	}
}

// failingCounter models a counter whose backing store is unavailable.
type failingCounter struct{}

func (failingCounter) NextTransactionID(context.Context) (string, error) {
	return "", errors.New("counter unavailable")
}

func (failingCounter) NextSubmissionNumber(context.Context) (string, error) {
	return "", errors.New("counter unavailable")
}

func TestAPIDetectsUntrustedIssuerByType(t *testing.T) {
	// The classification also has to hold when the x509 failure arrives as a
	// concrete typed error rather than wrapped in a transport error.
	c, _ := NewClient(testConfig(), NewMemoryCounter(0, 0))

	got := c.transportError("Op", x509.UnknownAuthorityError{})
	if got.Kind != TransportTLS {
		t.Errorf("Kind = %q, want %q for an unknown authority", got.Kind, TransportTLS)
	}
}
