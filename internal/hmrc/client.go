package hmrc

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

const (
	// hmrcMaxResponseBytes caps the HMRC Gateway response body (a GovTalk
	// envelope is small) to prevent unbounded memory allocation.
	hmrcMaxResponseBytes = 1 << 20
	hmrcHTTPTimeout      = 30 * time.Second
)

type Client struct {
	BaseURL    string
	HTTPClient *http.Client
}

func NewClient(baseURL string) *Client {
	return &Client{
		BaseURL:    baseURL,
		HTTPClient: &http.Client{Timeout: hmrcHTTPTimeout},
	}
}

// Qualifier values the Transaction Engine puts on an inbound envelope to say
// whether a submission has produced its result yet.
const (
	// QualifierPoll is an acknowledgement: HMRC has queued the return and
	// wants to be polled again. It is not an outcome.
	QualifierPoll = "poll"
	// QualifierResponse carries the final result of the submission.
	QualifierResponse = "response"
	// QualifierError carries the reason the submission failed.
	QualifierError = "error"
)

type GovTalkError struct {
	RaisedBy string `xml:"RaisedBy" json:"raised_by,omitempty"`
	Number   string `xml:"Number" json:"number,omitempty"`
	Type     string `xml:"Type" json:"type,omitempty"`
	Message  string `xml:"Text" json:"message,omitempty"`
	Location string `xml:"Location" json:"location,omitempty"`
}

type GovTalkResponse struct {
	// Raw is the response document exactly as HMRC sent it. The typed fields
	// below only model the envelope and the error shapes: the CT600 result
	// itself (the IREnvelope acknowledgement) has no typed form here, so
	// without Raw a successful submission and a silently empty one are
	// indistinguishable once stored.
	Raw    string `json:"raw_xml,omitempty"`
	Header struct {
		MessageDetails struct {
			Class            string `xml:"Class" json:"class,omitempty"`
			Qualifier        string `xml:"Qualifier" json:"qualifier,omitempty"`
			Function         string `xml:"Function" json:"function,omitempty"`
			TransactionID    string `xml:"TransactionID" json:"transaction_id,omitempty"`
			CorrelationID    string `xml:"CorrelationID" json:"correlation_id,omitempty"`
			PollInterval     int    `xml:"PollInterval" json:"poll_interval,omitempty"`
			ResponseEndPoint struct {
				PollInterval int    `xml:"PollInterval,attr" json:"poll_interval,omitempty"`
				URL          string `xml:",chardata" json:"url,omitempty"`
			} `xml:"ResponseEndPoint" json:"response_end_point,omitempty"`
		} `xml:"MessageDetails" json:"message_details,omitempty"`
	} `xml:"Header" json:"header,omitempty"`
	GovTalkDetails struct {
		GovTalkErrors struct {
			Error []GovTalkError `xml:"Error" json:"error,omitempty"`
		} `xml:"GovTalkErrors" json:"gov_talk_errors,omitempty"`
	} `xml:"GovTalkDetails" json:"gov_talk_details,omitempty"`
	Body struct {
		ErrorResponse struct {
			Errors []GovTalkError `xml:"Error" json:"errors,omitempty"`
		} `xml:"ErrorResponse" json:"error_response,omitempty"`
	} `xml:"Body" json:"body,omitempty"`
}

// Errors returns every error HMRC reported, gateway-level (GovTalkErrors) and
// business-level (Body/ErrorResponse) alike. A rejected CT600 routinely
// arrives carrying only the business errors, so callers must not inspect one
// collection on its own and conclude the submission succeeded.
func (r *GovTalkResponse) Errors() []GovTalkError {
	gateway := r.GovTalkDetails.GovTalkErrors.Error
	business := r.Body.ErrorResponse.Errors
	if len(gateway) == 0 && len(business) == 0 {
		return nil
	}
	out := make([]GovTalkError, 0, len(gateway)+len(business))
	out = append(out, gateway...)
	out = append(out, business...)
	return out
}

// FormatErrors renders HMRC's errors as a single line suitable for a log or an
// error message, preserving the number and location HMRC supplied so the
// offending box in the return can be found.
func FormatErrors(errs []GovTalkError) string {
	parts := make([]string, 0, len(errs))
	for _, e := range errs {
		var b strings.Builder
		fmt.Fprintf(&b, "HMRC Error %s", e.Number)
		if e.Type != "" {
			fmt.Fprintf(&b, " (%s)", e.Type)
		}
		if e.Message != "" {
			fmt.Fprintf(&b, ": %s", e.Message)
		}
		if e.Location != "" {
			fmt.Fprintf(&b, " (Location: %s)", e.Location)
		}
		parts = append(parts, b.String())
	}
	return strings.Join(parts, "; ")
}

// EffectivePollInterval returns the poll interval (in seconds) HMRC asked
// for, whether it was carried as a bare <PollInterval> element (used by
// simplified test fixtures) or as the PollInterval attribute on
// <ResponseEndPoint> (the shape HMRC's real Transaction Engine uses). Zero
// means processing is complete and no further polling is required.
func (r *GovTalkResponse) EffectivePollInterval() int {
	if r.Header.MessageDetails.ResponseEndPoint.PollInterval > 0 {
		return r.Header.MessageDetails.ResponseEndPoint.PollInterval
	}
	return r.Header.MessageDetails.PollInterval
}

// PollURL returns the endpoint subsequent poll requests must be sent to, as
// specified by the gateway's ResponseEndPoint. It returns "" if the gateway
// didn't supply one, in which case callers should keep using whatever URL
// they already have (e.g. the original submission URL).
func (r *GovTalkResponse) PollURL() string {
	return strings.TrimSpace(r.Header.MessageDetails.ResponseEndPoint.URL)
}

func (c *Client) Submit(xmlPayload []byte) (*GovTalkResponse, error) {
	return c.SubmitWithHeaders(xmlPayload, nil)
}

// SubmitWithHeaders posts a GovTalk payload to the client's base URL,
// forwarding any extra headers (e.g. HMRC fraud-prevention Gov-Client-*
// headers) unchanged.
func (c *Client) SubmitWithHeaders(xmlPayload []byte, headers http.Header) (*GovTalkResponse, error) {
	return c.SubmitToWithHeaders(c.BaseURL, xmlPayload, headers)
}

// SubmitTo posts a GovTalk payload to an explicit URL. HMRC's acknowledgement
// can hand back a ResponseEndPoint distinct from the submission URL that
// subsequent polls must target (see GovTalkResponse.PollURL); this lets
// callers honour that instead of always reusing the original endpoint.
func (c *Client) SubmitTo(url string, xmlPayload []byte) (*GovTalkResponse, error) {
	return c.SubmitToWithHeaders(url, xmlPayload, nil)
}

// SubmitToWithHeaders is SubmitTo with extra headers forwarded unchanged.
func (c *Client) SubmitToWithHeaders(url string, xmlPayload []byte, headers http.Header) (*GovTalkResponse, error) {
	req, err := http.NewRequest(http.MethodPost, url, bytes.NewBuffer(xmlPayload))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/xml")
	for name, values := range headers {
		for _, v := range values {
			req.Header.Add(name, v)
		}
	}

	resp, err := c.HTTPClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, hmrcMaxResponseBytes+1))
	if err != nil {
		return nil, err
	}
	if len(body) > hmrcMaxResponseBytes {
		return nil, fmt.Errorf("HMRC response body exceeds %d bytes", hmrcMaxResponseBytes)
	}

	// Non-2xx responses carry gateway faults (rate limits, auth failures,
	// load-balancer HTML pages). Surface the status and a trimmed body —
	// a bare status line is not enough to diagnose a failed submission.
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("HMRC gateway returned HTTP %d: %s", resp.StatusCode, trimForLog(body))
	}

	var govResp GovTalkResponse
	if err := xml.Unmarshal(body, &govResp); err != nil {
		return nil, fmt.Errorf("failed to parse HMRC response: %w (body: %s)", err, trimForLog(body))
	}
	// Keep the document verbatim: the CT600 result body has no typed form, so
	// this is the only faithful record of what HMRC actually returned.
	govResp.Raw = string(body)

	// Business errors live in Body/ErrorResponse and gateway errors in
	// GovTalkDetails; a rejection may carry either or both, and both mean the
	// submission failed.
	if errs := govResp.Errors(); len(errs) > 0 {
		return &govResp, errors.New(FormatErrors(errs))
	}

	return &govResp, nil
}

// trimForLog bounds a response body before embedding it in an error so a
// hostile or accidental HTML page cannot flood the logs; whitespace runs are
// collapsed so XML/HTML fragments stay on one line.
func trimForLog(body []byte) string {
	const maxLogChars = 1000
	s := strings.Join(strings.Fields(string(body)), " ")
	if len(s) > maxLogChars {
		return s[:maxLogChars] + "…"
	}
	return s
}
