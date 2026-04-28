package ch

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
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
		HTTPClient:  &http.Client{},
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

	var profile CompanyProfile
	if err := json.NewDecoder(resp.Body).Decode(&profile); err != nil {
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

	var history FilingHistory
	if err := json.NewDecoder(resp.Body).Decode(&history); err != nil {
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

	return io.ReadAll(resp.Body)
}
