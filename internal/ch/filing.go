package ch

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"os"

	"github.com/google/uuid"
)

// SubmitClient talks to the Companies House filing APIs: the Transactions
// API (create, close and poll a transaction) plus the accounts-filing
// resource (confirm the company, set the accounts package type, upload the
// packaged accounts). Unlike the public-data Client, every call requires an
// OAuth bearer token from a Companies House presenter account.
type SubmitClient struct {
	BaseURL    string
	UploadURL  string
	APIToken   string // OAuth access token from a CH presenter account
	HTTPClient *http.Client
}

// PackageTypeUKSEF is the UKSEF accounts package: statutory accounts for a
// single UK company rendered in iXBRL (FRS 102 / FRS 105).
const PackageTypeUKSEF = "uksef"

// NewSubmitClient builds a client from environment configuration. Returns
// nil when CH_FILING_ACCESS_TOKEN is not set: Companies House submission
// then stays disabled while previews keep working.
//
// Configuration:
//
//	CH_FILING_ACCESS_TOKEN  OAuth access token for a CH presenter account (required)
//	CH_FILING_URL           API base (defaults to the live API; point at
//	                        https://api-sandbox.company-information.service.gov.uk for sandbox)
//	CH_FILING_UPLOAD_URL    Accounts zip upload/validation endpoint
func NewSubmitClient() *SubmitClient {
	token := os.Getenv("CH_FILING_ACCESS_TOKEN")
	if token == "" {
		return nil
	}
	baseURL := os.Getenv("CH_FILING_URL")
	if baseURL == "" {
		baseURL = "https://api.company-information.service.gov.uk"
	}
	return &SubmitClient{
		BaseURL:    baseURL,
		UploadURL:  os.Getenv("CH_FILING_UPLOAD_URL"),
		APIToken:   token,
		HTTPClient: &http.Client{Timeout: httpTimeout},
	}
}

// Transaction is the Companies House envelope for one filing.
type Transaction struct {
	ID        string `json:"id"`
	Reference string `json:"reference"`
	Status    string `json:"status"`
}

// FilingStatus is one filing resource's outcome inside a closed transaction.
type FilingStatus struct {
	Status        string `json:"status"`
	CompanyNumber string `json:"company_number"`
	Type          string `json:"type"`
}

// TransactionStatus is the polled state of a submitted transaction.
type TransactionStatus struct {
	ID      string                  `json:"id"`
	Status  string                  `json:"status"`
	Filings map[string]FilingStatus `json:"filings"`
}

// CreateTransaction opens a transaction for the company. The returned ID
// addresses every subsequent filing step.
func (c *SubmitClient) CreateTransaction(ctx context.Context, companyNumber, companyName string) (*Transaction, error) {
	body := map[string]string{
		"company_number": companyNumber,
		"description":    "Accounts for " + companyName,
		"reference":      "Kea accounts filing",
	}
	resp, err := c.do(ctx, http.MethodPost, c.BaseURL+"/transactions", body)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusCreated && resp.StatusCode != http.StatusOK {
		return nil, c.errorFromResponse(resp)
	}
	var txn Transaction
	if err := json.NewDecoder(resp.Body).Decode(&txn); err != nil {
		return nil, fmt.Errorf("companies house create transaction: decode response: %w", err)
	}
	return &txn, nil
}

// ConfirmCompany attaches the accounts-filing resource to the transaction
// and returns the accounts filing ID.
func (c *SubmitClient) ConfirmCompany(ctx context.Context, transactionID, companyNumber, companyName string) (string, error) {
	url := fmt.Sprintf("%s/transactions/%s/accounts-filing/company/%s/confirm", c.BaseURL, transactionID, companyNumber)
	resp, err := c.do(ctx, http.MethodPut, url, map[string]string{"company_name": companyName})
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", c.errorFromResponse(resp)
	}
	var out struct {
		AccountsFilingID string `json:"accounts_filing_id"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return "", fmt.Errorf("companies house confirm company: decode response: %w", err)
	}
	return out.AccountsFilingID, nil
}

// SetPackageType declares which accounts package the filing carries.
func (c *SubmitClient) SetPackageType(ctx context.Context, transactionID, accountsFilingID, packageType string) error {
	url := fmt.Sprintf("%s/transactions/%s/accounts-filing/%s", c.BaseURL, transactionID, accountsFilingID)
	resp, err := c.do(ctx, http.MethodPut, url, map[string]string{"package_type": packageType})
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusNoContent && resp.StatusCode != http.StatusOK {
		return c.errorFromResponse(resp)
	}
	return nil
}

// UploadPackage sends the packaged accounts (zip) to the CH accounts
// validation/upload gateway and returns the assigned file ID.
func (c *SubmitClient) UploadPackage(ctx context.Context, transactionID, accountsFilingID string, zipPackage []byte) (string, error) {
	if c.UploadURL == "" {
		return "", fmt.Errorf("companies house upload: CH_FILING_UPLOAD_URL is not configured")
	}

	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	for field, value := range map[string]string{
		"transaction_id":     transactionID,
		"accounts_filing_id": accountsFilingID,
	} {
		if err := mw.WriteField(field, value); err != nil {
			return "", fmt.Errorf("companies house upload: write field: %w", err)
		}
	}
	fw, err := mw.CreateFormFile("file", "accounts.zip")
	if err != nil {
		return "", fmt.Errorf("companies house upload: create form file: %w", err)
	}
	if _, err := fw.Write(zipPackage); err != nil {
		return "", fmt.Errorf("companies house upload: write zip: %w", err)
	}
	if err := mw.Close(); err != nil {
		return "", fmt.Errorf("companies house upload: close multipart body: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.UploadURL, &buf)
	if err != nil {
		return "", err
	}
	req.Header.Set("Authorization", "Bearer "+c.APIToken)
	req.Header.Set("X-Request-ID", uuid.NewString())
	req.Header.Set("Content-Type", mw.FormDataContentType())

	resp, err := c.HTTPClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("companies house upload: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusCreated {
		return "", c.errorFromResponse(resp)
	}
	var out struct {
		FileID string `json:"file_id"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return "", fmt.Errorf("companies house upload: decode response: %w", err)
	}
	return out.FileID, nil
}

// CloseTransaction submits the transaction to Companies House. After this
// the filing is immutable and processing begins.
func (c *SubmitClient) CloseTransaction(ctx context.Context, transactionID string) error {
	resp, err := c.do(ctx, http.MethodPut, c.BaseURL+"/transactions/"+transactionID, map[string]string{"status": "closed"})
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusNoContent {
		return c.errorFromResponse(resp)
	}
	return nil
}

// GetTransactionStatus polls the accept/reject state of a closed
// transaction. Filings map keys are resource URIs.
func (c *SubmitClient) GetTransactionStatus(ctx context.Context, transactionID string) (*TransactionStatus, error) {
	resp, err := c.do(ctx, http.MethodGet, c.BaseURL+"/transactions/"+transactionID, nil)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, c.errorFromResponse(resp)
	}
	var status TransactionStatus
	if err := json.NewDecoder(resp.Body).Decode(&status); err != nil {
		return nil, fmt.Errorf("companies house transaction status: decode response: %w", err)
	}
	return &status, nil
}

// do sends a JSON request with the bearer token and a fresh request ID.
func (c *SubmitClient) do(ctx context.Context, method, url string, body any) (*http.Response, error) {
	var reader io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		reader = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, url, reader)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+c.APIToken)
	req.Header.Set("X-Request-ID", uuid.NewString())
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.HTTPClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("companies house %s %s: %w", method, url, err)
	}
	return resp, nil
}

// errorFromResponse renders CH's error envelope:
// {"errors": [{"error": "..."}]}.
func (c *SubmitClient) errorFromResponse(resp *http.Response) error {
	body, _ := io.ReadAll(io.LimitReader(resp.Body, maxJSONBytes))
	var envelope struct {
		Errors []struct {
			Error string `json:"error"`
		} `json:"errors"`
	}
	if err := json.Unmarshal(body, &envelope); err == nil && len(envelope.Errors) > 0 {
		return fmt.Errorf("companies house API error (HTTP %d): %s", resp.StatusCode, envelope.Errors[0].Error)
	}
	return fmt.Errorf("companies house API returned HTTP %d: %s", resp.StatusCode, truncate(string(body), 256))
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n]
}
