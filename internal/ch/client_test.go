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
				"sic_codes": ["12345"]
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
}
