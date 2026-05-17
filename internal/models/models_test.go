package models

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestApiResponse_JSON(t *testing.T) {
	resp := ApiResponse{
		Success: true,
		Data: map[string]string{
			"status": "ok",
		},
		RequestID: "req-123",
	}

	b, err := json.Marshal(resp)
	require.NoError(t, err)

	assert.Contains(t, string(b), `"success":true`)
	assert.Contains(t, string(b), `"request_id":"req-123"`)
}

func TestCT600Request_JSON(t *testing.T) {
	payload := []byte(`{
		"company_number": "12345678",
		"utr": "1234567890",
		"period": {
			"start": "2024-04-01",
			"end": "2025-03-31"
		},
		"dry_run": true,
		"credentials": {
			"government_gateway_id": "test_id"
		}
	}`)

	var req CT600Request
	err := json.Unmarshal(payload, &req)
	require.NoError(t, err)

	assert.Equal(t, "12345678", req.CompanyNumber)
	assert.Equal(t, "1234567890", req.UTR)
	assert.Equal(t, "2024-04-01", req.Period.Start)
	assert.Equal(t, "2025-03-31", req.Period.End)
	assert.True(t, req.DryRun)
	assert.Equal(t, "test_id", req.Credentials.GovernmentGatewayID)
}

func TestAccountsRequest_JSON(t *testing.T) {
	payload := []byte(`{
		"company_number": "12345678",
		"company_name": "Test Co Ltd",
		"period": {
			"start": "2024-04-01",
			"end": "2025-03-31"
		},
		"is_dormant": false,
		"financials": {
			"average_employees": 5
		}
	}`)

	var req AccountsRequest
	err := json.Unmarshal(payload, &req)
	require.NoError(t, err)

	assert.Equal(t, "12345678", req.CompanyNumber)
	assert.Equal(t, "Test Co Ltd", req.CompanyName)
	assert.Equal(t, "2024-04-01", req.Period.Start)
	assert.Equal(t, "2025-03-31", req.Period.End)
	assert.False(t, req.IsDormant)

	require.NotNil(t, req.Financials)
	require.NotNil(t, req.Financials.AverageEmployees)
	assert.Equal(t, 5, *req.Financials.AverageEmployees)
}

func TestAccountsRequest_JSON_IgnoresComputedFields(t *testing.T) {
	payload := []byte(`{
		"company_number": "12345678",
		"period": {
			"start": "2024-04-01",
			"end": "2025-03-31"
		},
		"computations": {
			"gross_profit": 9999
		},
		"ct600": {
			"tax_calculation": {
				"fy1": 2099,
				"fy1_profit_1": 12345
			}
		}
	}`)

	var req AccountsRequest
	err := json.Unmarshal(payload, &req)
	require.NoError(t, err)

	assert.Nil(t, req.Computations)
	require.NotNil(t, req.CT600)
	assert.Nil(t, req.CT600.TaxCalculation)
}
