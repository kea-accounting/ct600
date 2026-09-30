package models

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAccountsView_JSON(t *testing.T) {
	// Build a dummy AccountsView struct to verify serialization properties
	// (mainly ensuring fields are exported and struct doesn't panic on marshal)
	view := AccountsView{
		CompanyName:   "Test View Company",
		CompanyNumber: "87654321",
		Dates: AccountsDateFields{
			PeriodEnd:   "2025-03-31",
			CurrentYear: "2025",
		},
		PL: PLView{
			Turnover: 50000.0,
		},
		BS: BSView{
			FixedAssets: 10000.0,
		},
		Comp: ComputationsView{
			GrossProfit: 45000.0,
		},
	}

	b, err := json.Marshal(view)
	require.NoError(t, err)

	assert.Contains(t, string(b), `"company_name":"Test View Company"`)
	assert.Contains(t, string(b), `"turnover":50000`)
	assert.Contains(t, string(b), `"fixed_assets":10000`)
	assert.Contains(t, string(b), `"gross_profit":45000`)
}

func TestBuildCT600View_AddressAndActivities(t *testing.T) {
	toPtr := func(f float64) *float64 { return &f }
	req := CT600Request{
		CompanyNumber: "12345678",
		UTR:           "1234567890",
		Period: Period{
			Start: "2024-04-01",
			End:   "2025-03-31",
		},
		Address: &Address{
			Line1:      "10 Downing Street",
			City:       "London",
			PostalCode: "SW1A 2AA",
		},
		PrincipalActivities: "Public administration",
		Financials: &Financials{
			ProfitAndLoss: &ProfitAndLoss{
				Turnover: toPtr(100000),
			},
			BalanceSheet: &BalanceSheet{
				FixedAssets: toPtr(50000),
			},
		},
	}

	view, err := BuildCT600View(req, "Cabinet Office Ltd")
	require.NoError(t, err)
	assert.Equal(t, "Cabinet Office Ltd", view.CompanyName)
	assert.Equal(t, "12345678", view.CompanyNumber)
	assert.NotNil(t, view.Address)
	assert.Equal(t, "10 Downing Street", view.Address.Line1)
	assert.Equal(t, "SW1A 2AA", view.Address.PostalCode)
	assert.Equal(t, "Public administration", view.PrincipalActivities)
}

// A CT600 filing renders the accounts attachment, so the profit and loss
// account must be part of the view — otherwise the filed iXBRL omits the
// P&L page and its tagged turnover and profit figures.
func TestBuildCT600View_IncludesProfitAndLoss(t *testing.T) {
	toPtr := func(f float64) *float64 { return &f }
	req := CT600Request{
		CompanyNumber: "12345678",
		UTR:           "1234567890",
		Period:        Period{Start: "2024-04-01", End: "2025-03-31"},
		Financials: &Financials{
			ProfitAndLoss: &ProfitAndLoss{
				Turnover:   toPtr(100000),
				StaffCosts: toPtr(40000),
			},
		},
	}

	view, err := BuildCT600View(req, "P&L Ltd")
	require.NoError(t, err)
	assert.True(t, view.IncludePL, "CT600 filings must carry the profit and loss account")
}
