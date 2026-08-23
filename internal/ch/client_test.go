package ch_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"kea-api/internal/ch"
)

func TestGetCompanyProfile(t *testing.T) {
	mockServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/company/12345678" {
			w.WriteHeader(http.StatusOK)
			w.Write([]byte(`{
				"company_name": "TEST COMPANY LTD",
				"registered_office_address": {
					"address_line_1": "1 Test Street",
					"locality": "London",
					"postal_code": "TE1 1ST"
				},
				"sic_codes": ["12345"],
				"accounts": {
					"next_accounts": {
						"period_start_on": "2024-04-01",
						"period_end_on": "2025-03-31"
					},
					"last_accounts": {
						"period_end_on": "2024-03-31"
					}
				}
			}`))
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer mockServer.Close()

	client := ch.NewClient()
	client.BaseURL = mockServer.URL

	profile, err := client.GetCompanyProfile("12345678")
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}

	if profile.CompanyName != "TEST COMPANY LTD" {
		t.Errorf("expected company name TEST COMPANY LTD, got %s", profile.CompanyName)
	}
	if profile.Accounts == nil || profile.Accounts.NextAccounts == nil {
		t.Fatalf("expected accounts information to be parsed")
	}
	if profile.Accounts.NextAccounts.PeriodStartOn != "2024-04-01" {
		t.Errorf("expected period start 2024-04-01, got %s", profile.Accounts.NextAccounts.PeriodStartOn)
	}
	if profile.Accounts.NextAccounts.PeriodEndOn != "2025-03-31" {
		t.Errorf("expected period end 2025-03-31, got %s", profile.Accounts.NextAccounts.PeriodEndOn)
	}
}

func TestGetLatestAccountsFiling(t *testing.T) {
	t.Run("returns latest accounts filing with document metadata", func(t *testing.T) {
		mockServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/company/12345678/filing-history" {
				w.WriteHeader(http.StatusOK)
				w.Write([]byte(`{
					"items": [
						{
							"category": "accounts",
							"type": "AA",
							"links": {
								"document_metadata": "/document/abc123"
							}
						},
						{
							"category": "confirmation-statement",
							"type": "CS01",
							"links": {}
						}
					]
				}`))
				return
			}
			w.WriteHeader(http.StatusNotFound)
		}))
		defer mockServer.Close()

		client := ch.NewClient()
		client.BaseURL = mockServer.URL

		filing, err := client.GetLatestAccountsFiling("12345678")
		if err != nil {
			t.Fatalf("expected no error, got %v", err)
		}

		if filing.Category != "accounts" {
			t.Errorf("expected category accounts, got %s", filing.Category)
		}
		if filing.Links.DocumentMetadata != "/document/abc123" {
			t.Errorf("expected document metadata /document/abc123, got %s", filing.Links.DocumentMetadata)
		}
	})

	t.Run("returns error when no accounts filing found", func(t *testing.T) {
		mockServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
			w.Write([]byte(`{"items": []}`))
		}))
		defer mockServer.Close()

		client := ch.NewClient()
		client.BaseURL = mockServer.URL

		_, err := client.GetLatestAccountsFiling("12345678")
		if err == nil {
			t.Fatal("expected error, got nil")
		}
	})

	t.Run("returns error when accounts filing has no document metadata", func(t *testing.T) {
		mockServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
			w.Write([]byte(`{
				"items": [
					{
						"category": "accounts",
						"type": "AA",
						"links": {}
					}
				]
			}`))
		}))
		defer mockServer.Close()

		client := ch.NewClient()
		client.BaseURL = mockServer.URL

		_, err := client.GetLatestAccountsFiling("12345678")
		if err == nil {
			t.Fatal("expected error, got nil")
		}
	})

	t.Run("returns error on non-200 status", func(t *testing.T) {
		mockServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusNotFound)
		}))
		defer mockServer.Close()

		client := ch.NewClient()
		client.BaseURL = mockServer.URL

		_, err := client.GetLatestAccountsFiling("12345678")
		if err == nil {
			t.Fatal("expected error, got nil")
		}
	})
}

func TestDownloadDocument(t *testing.T) {
	t.Run("downloads document successfully", func(t *testing.T) {
		mockServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/document/abc123/content" {
				w.Header().Set("Content-Type", "application/xhtml+xml")
				w.WriteHeader(http.StatusOK)
				w.Write([]byte(`<html><body>test document</body></html>`))
				return
			}
			w.WriteHeader(http.StatusNotFound)
		}))
		defer mockServer.Close()

		client := ch.NewClient()
		client.DocumentURL = mockServer.URL

		doc, err := client.DownloadDocument(mockServer.URL + "/document/abc123")
		if err != nil {
			t.Fatalf("expected no error, got %v", err)
		}

		if string(doc) != `<html><body>test document</body></html>` {
			t.Errorf("unexpected document content: %s", string(doc))
		}
	})

	t.Run("returns error on non-200 status", func(t *testing.T) {
		mockServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusNotFound)
		}))
		defer mockServer.Close()

		client := ch.NewClient()
		client.DocumentURL = mockServer.URL

		_, err := client.DownloadDocument(mockServer.URL + "/document/abc123")
		if err == nil {
			t.Fatal("expected error, got nil")
		}
	})

	t.Run("sets correct Accept header", func(t *testing.T) {
		mockServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			accept := r.Header.Get("Accept")
			if accept != "application/xhtml+xml" {
				t.Errorf("expected Accept header application/xhtml+xml, got %s", accept)
			}
			w.WriteHeader(http.StatusOK)
			w.Write([]byte(`test`))
		}))
		defer mockServer.Close()

		client := ch.NewClient()
		client.DocumentURL = mockServer.URL

		_, err := client.DownloadDocument(mockServer.URL + "/document/abc123")
		if err != nil {
			t.Fatalf("expected no error, got %v", err)
		}
	})
}
