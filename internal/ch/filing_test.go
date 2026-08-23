package ch

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// chError is the standard Companies House error envelope.
func chError(msg string) string {
	out, _ := json.Marshal(map[string]any{"errors": []map[string]string{{"error": msg}}})
	return string(out)
}

func TestBuildAccountsPackage(t *testing.T) {
	zipPackage, err := BuildAccountsPackage([]byte("<html>accounts</html>"), PackageMetadata{
		CompanyNumber: "12345678",
		CompanyName:   "Test Widgets Ltd",
		PeriodStart:   "2024-04-01",
		PeriodEnd:     "2025-03-31",
		AccountsType:  "FRS 102",
	})
	require.NoError(t, err)

	zr, err := zip.NewReader(bytes.NewReader(zipPackage), int64(len(zipPackage)))
	require.NoError(t, err)

	entries := map[string]string{}
	for _, f := range zr.File {
		rc, err := f.Open()
		require.NoError(t, err)
		content, err := io.ReadAll(rc)
		require.NoError(t, err)
		rc.Close()
		entries[f.Name] = string(content)
	}

	require.Contains(t, entries, "accounts.html")
	assert.Equal(t, "<html>accounts</html>", entries["accounts.html"])
	require.Contains(t, entries, "metadata.json")

	var meta PackageMetadata
	require.NoError(t, json.Unmarshal([]byte(entries["metadata.json"]), &meta))
	assert.Equal(t, "12345678", meta.CompanyNumber)
	assert.Equal(t, "Test Widgets Ltd", meta.CompanyName)
	assert.Equal(t, "2025-03-31", meta.PeriodEnd)
}

func TestSubmitClient_TransmissionFlow(t *testing.T) {
	var closedBody map[string]string
	var uploadForm map[string]string
	var uploadFile []byte
	var packageBody map[string]string

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "Bearer test-token", r.Header.Get("Authorization"))
		assert.NotEmpty(t, r.Header.Get("X-Request-ID"))

		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/transactions":
			var body map[string]string
			require.NoError(t, json.NewDecoder(r.Body).Decode(&body))
			assert.Equal(t, "12345678", body["company_number"])
			w.WriteHeader(http.StatusCreated)
			json.NewEncoder(w).Encode(map[string]string{"id": "012345-678901-234567", "reference": "ref", "status": "open"})

		case r.Method == http.MethodPut && r.URL.Path == "/transactions/012345-678901-234567/accounts-filing/company/12345678/confirm":
			w.WriteHeader(http.StatusOK)
			json.NewEncoder(w).Encode(map[string]string{"accounts_filing_id": "af-1"})

		case r.Method == http.MethodPut && r.URL.Path == "/transactions/012345-678901-234567/accounts-filing/af-1":
			require.NoError(t, json.NewDecoder(r.Body).Decode(&packageBody))
			w.WriteHeader(http.StatusNoContent)

		case r.Method == http.MethodPost && r.URL.Path == "/upload":
			require.NoError(t, r.ParseMultipartForm(10<<20))
			uploadForm = map[string]string{}
			for k, v := range r.MultipartForm.Value {
				uploadForm[k] = v[0]
			}
			f, _, err := r.FormFile("file")
			require.NoError(t, err)
			uploadFile, err = io.ReadAll(f)
			require.NoError(t, err)
			w.WriteHeader(http.StatusCreated)
			json.NewEncoder(w).Encode(map[string]string{"file_id": "file-9"})

		case r.Method == http.MethodPut && r.URL.Path == "/transactions/012345-678901-234567":
			require.NoError(t, json.NewDecoder(r.Body).Decode(&closedBody))
			w.WriteHeader(http.StatusNoContent)

		case r.Method == http.MethodGet && r.URL.Path == "/transactions/012345-678901-234567":
			w.WriteHeader(http.StatusOK)
			json.NewEncoder(w).Encode(map[string]any{
				"id":     "012345-678901-234567",
				"status": "closed",
				"filings": map[string]FilingStatus{
					"/transactions/012345-678901-234567/accounts-filing/af-1": {Status: "accepted", CompanyNumber: "12345678"},
				},
			})

		default:
			w.WriteHeader(http.StatusNotFound)
			w.Write([]byte(chError("unexpected route " + r.URL.Path)))
		}
	}))
	defer server.Close()

	client := &SubmitClient{
		BaseURL:    server.URL,
		UploadURL:  server.URL + "/upload",
		APIToken:   "test-token",
		HTTPClient: server.Client(),
	}
	ctx := context.Background()

	txn, err := client.CreateTransaction(ctx, "12345678", "Test Widgets Ltd")
	require.NoError(t, err)
	assert.Equal(t, "012345-678901-234567", txn.ID)

	accountsFilingID, err := client.ConfirmCompany(ctx, txn.ID, "12345678", "Test Widgets Ltd")
	require.NoError(t, err)
	assert.Equal(t, "af-1", accountsFilingID)

	require.NoError(t, client.SetPackageType(ctx, txn.ID, accountsFilingID, PackageTypeUKSEF))
	assert.Equal(t, PackageTypeUKSEF, packageBody["package_type"])

	fileID, err := client.UploadPackage(ctx, txn.ID, accountsFilingID, []byte("ZIPDATA"))
	require.NoError(t, err)
	assert.Equal(t, "file-9", fileID)
	assert.Equal(t, txn.ID, uploadForm["transaction_id"])
	assert.Equal(t, accountsFilingID, uploadForm["accounts_filing_id"])
	assert.Equal(t, []byte("ZIPDATA"), uploadFile)

	require.NoError(t, client.CloseTransaction(ctx, txn.ID))
	assert.Equal(t, "closed", closedBody["status"])

	status, err := client.GetTransactionStatus(ctx, txn.ID)
	require.NoError(t, err)
	assert.Equal(t, "closed", status.Status)
	require.Len(t, status.Filings, 1)
	for _, filing := range status.Filings {
		assert.Equal(t, "accepted", filing.Status)
	}
}

func TestSubmitClient_ErrorEnvelope(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnprocessableEntity)
		w.Write([]byte(chError("company number does not match transaction")))
	}))
	defer server.Close()

	client := &SubmitClient{
		BaseURL:    server.URL,
		APIToken:   "test-token",
		HTTPClient: server.Client(),
	}

	_, err := client.CreateTransaction(context.Background(), "12345678", "Test Ltd")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "company number does not match transaction")
	assert.Contains(t, err.Error(), "422")
}

func TestSubmitClient_UploadRequiresConfiguredURL(t *testing.T) {
	client := &SubmitClient{APIToken: "test-token", HTTPClient: http.DefaultClient}

	_, err := client.UploadPackage(context.Background(), "txn-1", "af-1", []byte("ZIPDATA"))
	require.Error(t, err)
	assert.Contains(t, err.Error(), "CH_FILING_UPLOAD_URL")
}

func TestNewSubmitClient_DisabledWithoutToken(t *testing.T) {
	t.Setenv("CH_FILING_ACCESS_TOKEN", "")
	assert.Nil(t, NewSubmitClient())

	t.Setenv("CH_FILING_ACCESS_TOKEN", "oauth-token")
	client := NewSubmitClient()
	require.NotNil(t, client)
	assert.Equal(t, "oauth-token", client.APIToken)
	assert.True(t, strings.HasPrefix(client.BaseURL, "https://"))

	t.Setenv("CH_FILING_URL", "https://api-sandbox.company-information.service.gov.uk")
	assert.Equal(t, "https://api-sandbox.company-information.service.gov.uk", NewSubmitClient().BaseURL)
}
