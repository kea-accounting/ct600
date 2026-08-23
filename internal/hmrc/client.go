package hmrc

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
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

	var govResp GovTalkResponse
	if err := xml.Unmarshal(body, &govResp); err != nil {
		return nil, fmt.Errorf("failed to parse HMRC response: %w", err)
	}

	if len(govResp.GovTalkDetails.GovTalkErrors.Error) > 0 {
		hErr := govResp.GovTalkDetails.GovTalkErrors.Error[0]
		return nil, fmt.Errorf("HMRC Error %s: %s", hErr.Number, hErr.Message)
	}

	return &govResp, nil
}
