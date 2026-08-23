package ch

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"time"
)

// Response size caps: legal JSON responses, and iXBRL accounts documents
// (HMRC caps a filing message at 25MB). Prevents unbounded memory allocation
// driven by an attacker-chosen company number.
const (
	maxJSONBytes     = 1 << 20  // 1 MiB
	maxDocumentBytes = 25 << 20 // 25 MiB
	httpTimeout      = 30 * time.Second
)

type Client struct {
	BaseURL     string
	DocumentURL string
	APIKey      string
	HTTPClient  *http.Client
}

func NewClient() *Client {
	return &Client{
		BaseURL:     "https://api.company-information.service.gov.uk",
		DocumentURL: "https://document-api.company-information.service.gov.uk",
		APIKey:      os.Getenv("COMPANIES_HOUSE_API_KEY"),
		HTTPClient:  &http.Client{Timeout: httpTimeout},
	}
}

// CompanyProfile represents the response from /company/{number}
type CompanyProfile struct {
	CompanyName             string `json:"company_name"`
	RegisteredOfficeAddress struct {
		AddressLine1 string `json:"address_line_1"`
		AddressLine2 string `json:"address_line_2"`
		Locality     string `json:"locality"`
		PostalCode   string `json:"postal_code"`
	} `json:"registered_office_address"`
	SICCodes []string `json:"sic_codes"`
	Accounts *struct {
		NextAccounts *struct {
			PeriodStartOn string `json:"period_start_on"`
			PeriodEndOn   string `json:"period_end_on"`
		} `json:"next_accounts"`
		LastAccounts *struct {
			PeriodEndOn string `json:"period_end_on"`
		} `json:"last_accounts"`
	} `json:"accounts"`
}

// FilingHistory represents the response from /company/{number}/filing-history
type FilingHistory struct {
	Items []FilingItem `json:"items"`
}

type FilingItem struct {
	Category string `json:"category"`
	Type     string `json:"type"`
	Links    struct {
		DocumentMetadata string `json:"document_metadata"`
	} `json:"links"`
}

func (c *Client) GetCompanyProfile(companyNumber string) (*CompanyProfile, error) {
	url := fmt.Sprintf("%s/company/%s", c.BaseURL, companyNumber)
	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return nil, err
	}
	req.SetBasicAuth(c.APIKey, "")

	resp, err := c.HTTPClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("companies house API returned status: %d", resp.StatusCode)
	}

	body, err := readAllLimited(resp.Body, maxJSONBytes)
	if err != nil {
		return nil, err
	}
	var profile CompanyProfile
	if err := json.Unmarshal(body, &profile); err != nil {
		return nil, err
	}
	return &profile, nil
}

func (c *Client) GetLatestAccountsFiling(companyNumber string) (*FilingItem, error) {
	url := fmt.Sprintf("%s/company/%s/filing-history?category=accounts&items_per_page=10", c.BaseURL, companyNumber)
	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return nil, err
	}
	req.SetBasicAuth(c.APIKey, "")

	resp, err := c.HTTPClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("companies house API returned status: %d", resp.StatusCode)
	}

	body, err := readAllLimited(resp.Body, maxJSONBytes)
	if err != nil {
		return nil, err
	}
	var history FilingHistory
	if err := json.Unmarshal(body, &history); err != nil {
		return nil, err
	}

	for _, item := range history.Items {
		if item.Category == "accounts" && item.Links.DocumentMetadata != "" {
			return &item, nil
		}
	}
	return nil, fmt.Errorf("no accounts filing found with document metadata")
}

func (c *Client) DownloadDocument(documentMetadataURL string) ([]byte, error) {
	url := fmt.Sprintf("%s/content", documentMetadataURL)
	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return nil, err
	}
	req.SetBasicAuth(c.APIKey, "")
	req.Header.Set("Accept", "application/xhtml+xml")

	resp, err := c.HTTPClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("companies house document API returned status: %d", resp.StatusCode)
	}

	return readAllLimited(resp.Body, maxDocumentBytes)
}

// readAllLimited reads at most max bytes and errors if the body is larger, so
// an untrusted upstream cannot force unbounded memory allocation.
func readAllLimited(r io.Reader, max int64) ([]byte, error) {
	lr := io.LimitReader(r, max+1)
	b, err := io.ReadAll(lr)
	if err != nil {
		return nil, err
	}
	if int64(len(b)) > max {
		return nil, fmt.Errorf("response body exceeds %d bytes", max)
	}
	return b, nil
}
