package hmrc

import (
	"bytes"
	"encoding/xml"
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

type GovTalkResponse struct {
	Header struct {
		MessageDetails struct {
			CorrelationID string `xml:"CorrelationID"`
			// PollInterval is read directly for backward compatibility with
			// simplified GovTalk fixtures. HMRC's real Transaction Engine
			// instead nests the interval as an attribute on ResponseEndPoint
			// (see EffectivePollInterval).
			PollInterval int `xml:"PollInterval"`
			// ResponseEndPoint, when present, is the URL subsequent poll
			// requests must be sent to (which may differ from the original
			// submission URL), with the recommended poll interval carried as
			// its PollInterval attribute. See EffectivePollInterval/PollURL.
			ResponseEndPoint struct {
				PollInterval int    `xml:"PollInterval,attr"`
				URL          string `xml:",chardata"`
			} `xml:"ResponseEndPoint"`
		} `xml:"MessageDetails"`
	} `xml:"Header"`
	GovTalkDetails struct {
		GovTalkErrors struct {
			Error []struct {
				RaisedBy string `xml:"RaisedBy"`
				Number   string `xml:"Number"`
				Type     string `xml:"Type"`
				Message  string `xml:"Text"`
				// Location is an XPath into the submitted document pinpointing
				// the element that triggered a business-rule rejection (Type
				// "business"). HMRC's generic "business logic in the Body tag"
				// wrapper (error 3001) is often accompanied by a second, more
				// specific Error entry whose Location names the actual offending
				// box/element -- surface it so failures are diagnosable.
				Location string `xml:"Location"`
			} `xml:"Error"`
		} `xml:"GovTalkErrors"`
	} `xml:"GovTalkDetails"`
	// Body contains HMRC's detailed ErrorResponse when a business-rule
	// rejection (typically error 3001) occurs. Each Error entry carries
	// a per-field XPath Location that pinpoints the offending CT600 box.
	Body struct {
		ErrorResponse struct {
			Errors []struct {
				RaisedBy string `xml:"RaisedBy"`
				Number   string `xml:"Number"`
				Type     string `xml:"Type"`
				Message  string `xml:"Text"`
				Location string `xml:"Location"`
			} `xml:"Error"`
		} `xml:"ErrorResponse"`
	} `xml:"Body"`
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

	if errs := govResp.GovTalkDetails.GovTalkErrors.Error; len(errs) > 0 {
		msgs := make([]string, 0, len(errs))
		for _, e := range errs {
			msg := fmt.Sprintf("HMRC Error %s (%s): %s", e.Number, e.Type, e.Message)
			if e.Location != "" {
				msg += fmt.Sprintf(" (Location: %s)", e.Location)
			}
			// Append detailed business errors from the Body's ErrorResponse,
			// which HMRC populates alongside error 3001 to give per-field
			// XPath locations. Number them so operators can correlate them
			// with the submission.
			for i, be := range govResp.Body.ErrorResponse.Errors {
				beMsg := fmt.Sprintf(" Business Error %d: [%s] %s", i+1, be.Number, be.Message)
				if be.Location != "" {
					beMsg += fmt.Sprintf(" (Location: %s)", be.Location)
				}
				msg += beMsg
			}
			msgs = append(msgs, msg)
		}
		return nil, fmt.Errorf("%s", strings.Join(msgs, "; "))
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
