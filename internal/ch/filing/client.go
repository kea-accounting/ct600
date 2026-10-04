package filing

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// Response size caps. Request documents carry a base64-wrapped iXBRL accounts
// file, which Companies House caps at 25MB; the stored image returned by
// GetAccountsImage is the same order of magnitude. The cap stops an untrusted
// gateway response driving unbounded allocation.
const (
	maxResponseBytes = 25 << 20 // 25 MiB
	defaultTimeout   = 30 * time.Second

	// maxErrorBodyBytes is how much of an unexpected response body is kept on a
	// TransportError for diagnosis.
	maxErrorBodyBytes = 1000
)

// Client talks to the Companies House Software Filing gateway for one company.
//
// A Client is safe for concurrent use provided its Counter is, which
// MemoryCounter is.
type Client struct {
	cfg        Config
	counter    Counter
	httpClient *http.Client
	gatewayURL string
}

// Option configures a Client.
type Option func(*Client)

// WithHTTPClient replaces the HTTP client, for tests or for callers that need
// their own transport policy.
func WithHTTPClient(h *http.Client) Option {
	return func(c *Client) {
		if h != nil {
			c.httpClient = h
		}
	}
}

// WithGatewayURL overrides the gateway endpoint. It must be an absolute URL.
func WithGatewayURL(u string) Option {
	return func(c *Client) {
		if u != "" {
			c.gatewayURL = u
		}
	}
}

// NewClient validates cfg and returns a client for it.
//
// counter must be durable and scoped to the presenter: Companies House rejects
// a reused transaction ID, and addresses submissions by a submission number
// that must be unique within the presenter.
func NewClient(cfg Config, counter Counter, opts ...Option) (*Client, error) {
	if err := cfg.validate(); err != nil {
		return nil, err
	}
	if counter == nil {
		return nil, fmt.Errorf("%w: no counter supplied", ErrNotConfigured)
	}

	c := &Client{
		cfg:        cfg,
		counter:    counter,
		httpClient: &http.Client{Timeout: defaultTimeout},
		gatewayURL: DefaultGatewayURL,
	}
	if cfg.GatewayURL != "" {
		c.gatewayURL = cfg.GatewayURL
	}
	for _, opt := range opts {
		opt(c)
	}
	return c, nil
}

// GetCompanyData returns the company's Companies House record, keyed on
// madeUpDate (YYYY-MM-DD).
//
// It is also the credential check: a nil error means the presenter ID,
// authentication value, company number and company authentication code were all
// accepted. Call it before a first filing to find out whether a submission
// would be accepted.
func (c *Client) GetCompanyData(ctx context.Context, madeUpDate string) (*CompanyData, error) {
	resp, err := c.do(ctx, "GetCompanyData", ClassCompanyDataRequest, Body{
		CompanyDataRequest: NewCompanyDataRequest(c.cfg, madeUpDate),
	})
	if err != nil {
		return nil, err
	}

	var data CompanyData
	if err := xml.Unmarshal(resp.Body.Raw, &data); err != nil {
		return nil, c.decodeErr("GetCompanyData", err)
	}
	return &data, nil
}

// SubmitAccounts submits an iXBRL accounts document and returns the submission
// number Companies House will know it by.
//
// The submission number is drawn before the request is sent, so it is returned
// even when the outcome is unknown. If the error is a *TransportError the
// submission may still have been received; resolve it with GetSubmissionStatus
// rather than resubmitting, because a second attempt consumes a second
// submission number and may file the accounts twice.
func (c *Client) SubmitAccounts(ctx context.Context, req AccountsRequest) (string, error) {
	submissionNumber, err := c.counter.NextSubmissionNumber(ctx)
	if err != nil {
		return "", fmt.Errorf("companies house software filing: submission number: %w", err)
	}

	submission := newFormSubmission(c.cfg, req, submissionNumber)

	if _, err := c.do(ctx, "SubmitAccounts", ClassAccounts, Body{Accounts: submission}); err != nil {
		return submissionNumber, err
	}
	return submissionNumber, nil
}

// GetSubmissionStatus returns the status of submissionNumber, or of every
// submission by this presenter when submissionNumber is empty.
func (c *Client) GetSubmissionStatus(ctx context.Context, submissionNumber string) ([]SubmissionStatus, error) {
	resp, err := c.do(ctx, "GetSubmissionStatus", ClassGetSubmissionStat, Body{
		SubmissionStatus: NewGetSubmissionStatus(c.cfg, submissionNumber),
	})
	if err != nil {
		return nil, err
	}

	var status SubmissionStatusResponse
	if err := xml.Unmarshal(resp.Body.Raw, &status); err != nil {
		return nil, c.decodeErr("GetSubmissionStatus", err)
	}
	return status.Status, nil
}

// GetAccountsImage returns the stored image of an accounts submission as the
// gateway returns it, with no decoding applied.
//
// Companies House does not document this operation's response, and the
// reference implementation only prints the body without interpreting it. The
// returned bytes are therefore whatever the gateway sent; callers that need the
// document must decode it themselves.
func (c *Client) GetAccountsImage(ctx context.Context, req AccountsRequest) ([]byte, error) {
	submissionNumber, err := c.counter.NextSubmissionNumber(ctx)
	if err != nil {
		return nil, fmt.Errorf("companies house software filing: submission number: %w", err)
	}

	submission := newFormSubmission(c.cfg, req, submissionNumber)

	resp, err := c.do(ctx, "GetAccountsImage", ClassAccountsImage, Body{Accounts: submission})
	if err != nil {
		return nil, err
	}
	return resp.Body.Raw, nil
}

// do wraps a body document in an envelope, posts it and checks the gateway's
// errors block.
func (c *Client) do(ctx context.Context, op, class string, body Body) (*responseEnvelope, error) {
	env, err := newEnvelope(c.cfg, c.counter, class, body, func() (string, error) {
		return c.counter.NextTransactionID(ctx)
	})
	if err != nil {
		return nil, err
	}

	payload, err := env.Marshal()
	if err != nil {
		return nil, err
	}

	raw, err := c.post(ctx, op, payload)
	if err != nil {
		return nil, err
	}

	var resp responseEnvelope
	if err := xml.Unmarshal(raw, &resp); err != nil {
		return nil, c.decodeErr(op, err)
	}

	if apiErr := resp.apiError(); apiErr != nil {
		return nil, apiErr
	}
	return &resp, nil
}

// post sends the envelope and returns the raw response body.
func (c *Client) post(ctx context.Context, op string, payload []byte) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.gatewayURL, bytes.NewReader(payload))
	if err != nil {
		return nil, &TransportError{Kind: TransportNetwork, Op: op, Err: err}
	}
	req.Header.Set("Content-Type", "text/xml")
	req.Header.Set("Accept", "text/xml")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, c.transportError(op, err)
	}
	defer resp.Body.Close()

	body, err := readAllLimited(resp.Body, maxResponseBytes)
	if err != nil {
		// A truncated or oversized body means the gateway answered with
		// something unusable, which is a decode problem rather than a network
		// one.
		return nil, &TransportError{Kind: TransportDecode, Op: op, StatusCode: resp.StatusCode, Err: err}
	}

	if resp.StatusCode != http.StatusOK {
		return nil, &TransportError{
			Kind:       TransportStatus,
			Op:         op,
			StatusCode: resp.StatusCode,
			Body:       trimForLog(body),
		}
	}
	return body, nil
}

// transportError classifies a round-trip failure. A certificate or trust
// problem is separated from an ordinary connection failure because it is a
// configuration problem that retrying cannot fix.
func (c *Client) transportError(op string, err error) *TransportError {
	kind := TransportNetwork

	var certErr *tls.CertificateVerificationError
	var hostErr x509.HostnameError
	var unknownAuthority x509.UnknownAuthorityError
	switch {
	case errors.As(err, &certErr), errors.As(err, &hostErr), errors.As(err, &unknownAuthority):
		kind = TransportTLS
	default:
		// tls.CertificateVerificationError was added in Go 1.20, but a
		// handshake can still surface an x509 failure wrapped in a way the
		// errors.As chain above misses, so fall back to the library's own prefix.
		if strings.Contains(err.Error(), "x509:") || strings.Contains(err.Error(), "tls:") {
			kind = TransportTLS
		}
	}

	return &TransportError{Kind: kind, Op: op, Err: err}
}

func (c *Client) decodeErr(op string, err error) error {
	return &TransportError{Kind: TransportDecode, Op: op, Err: err}
}

// readAllLimited reads at most max bytes and errors if the body is larger, so
// an untrusted upstream cannot force unbounded allocation.
func readAllLimited(r io.Reader, max int64) ([]byte, error) {
	limited := io.LimitReader(r, max+1)
	data, err := io.ReadAll(limited)
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > max {
		return nil, fmt.Errorf("response exceeds %d bytes", max)
	}
	return data, nil
}

// trimForLog caps a body for inclusion on an error.
func trimForLog(body []byte) string {
	if len(body) > maxErrorBodyBytes {
		return string(body[:maxErrorBodyBytes]) + "..."
	}
	return string(body)
}
