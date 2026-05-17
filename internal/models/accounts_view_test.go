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
