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
			PollInterval  int    `xml:"PollInterval"`
		} `xml:"MessageDetails"`
	} `xml:"Header"`
	GovTalkDetails struct {
		GovTalkErrors struct {
			Error []struct {
				Number  string `xml:"Number"`
				Type    string `xml:"Type"`
				Message string `xml:"Text"`
			} `xml:"Error"`
		} `xml:"GovTalkErrors"`
	} `xml:"GovTalkDetails"`
}

func (c *Client) Submit(xmlPayload []byte) (*GovTalkResponse, error) {
	return c.SubmitWithHeaders(xmlPayload, nil)
}

// SubmitWithHeaders posts a GovTalk payload, forwarding any extra headers
// (e.g. HMRC fraud-prevention Gov-Client-* headers) unchanged.
func (c *Client) SubmitWithHeaders(xmlPayload []byte, headers http.Header) (*GovTalkResponse, error) {
	req, err := http.NewRequest(http.MethodPost, c.BaseURL, bytes.NewBuffer(xmlPayload))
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
			msgs = append(msgs, fmt.Sprintf("HMRC Error %s (%s): %s", e.Number, e.Type, e.Message))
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
