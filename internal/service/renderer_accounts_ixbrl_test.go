package service

import (
	"os"
	"strings"
	"testing"

	"kea-api/internal/models"
)

// TestGenerateAccountsIXBRL renders accounts.html with known sentinel values,
// performs lightweight in-process checks that the expected iXBRL facts are
// present, and writes the raw XHTML to /tmp/ixbrl_output.xhtml so that the
// Arelle validation step in CI can consume it.
func TestGenerateAccountsIXBRL(t *testing.T) {
	r := NewRenderer("../../templates")

	view := sentinelAccountsView()

	html, err := r.GenerateAccountsHTML(&view)
	if err != nil {
		t.Fatalf("GenerateAccountsHTML: %v", err)
	}

	// ── In-process smoke checks ──────────────────────────────────────────────
	// Verify that key sentinel values appear inside the correct iXBRL fact tags.
	checks := []struct {
		desc    string
		tag     string
		value   string
	}{
		{
			desc:  "Turnover fact",
			tag:   `name="core:TurnoverRevenue"`,
			value: "135,506",
		},
		{
			desc:  "StaffCosts fact",
			tag:   `name="core:StaffCostsEmployeeBenefitsExpense"`,
			value: "42,000",
		},
		{
			desc:  "CurrentAssets fact",
			tag:   `name="core:CurrentAssets"`,
			value: "88,000",
		},
		{
			desc:  "NetCurrentAssets fact",
			tag:   `name="core:NetCurrentAssetsLiabilities"`,
			value: "68,000",
		},
		{
			desc:  "Equity fact",
			tag:   `name="core:Equity"`,
			value: "78,000",
		},
	}

	for _, c := range checks {
		// Both the tag and value must appear in the document; find the tag
		// position and check the value is close by (within 500 bytes).
		idx := strings.Index(html, c.tag)
		if idx == -1 {
			t.Errorf("%s: iXBRL tag %q not found in rendered output", c.desc, c.tag)
			continue
		}
		end := idx + 500
		if end > len(html) {
			end = len(html)
		}
		if !strings.Contains(html[idx:end], c.value) {
			t.Errorf("%s: expected value %q near tag %q (not found in next 500 chars)", c.desc, c.value, c.tag)
		}
	}

	// ── Write output for Arelle ──────────────────────────────────────────────
	outPath := "/tmp/ixbrl_output.xhtml"
	if err := os.WriteFile(outPath, []byte(html), 0o644); err != nil {
		t.Fatalf("write iXBRL output: %v", err)
	}
	t.Logf("iXBRL output written to %s (%d bytes)", outPath, len(html))
}

// sentinelAccountsView returns an AccountsView with well-known sentinel values
// that are used both by the in-process smoke checks and by the Arelle
// extraction assertions in scripts/validate_ixbrl.py.
func sentinelAccountsView() models.AccountsView {
	return models.AccountsView{
		CompanyName:   "Test Sentinel Ltd",
		CompanyNumber: "99999999",
		UTR:           "9999999999",

		FiledAt:      "2025-01-01",
		ApprovalDate: "1 January 2025",

		Address: &models.Address{
			Line1:      "1 Test Street",
			City:       "London",
			PostalCode: "EC1A 1AA",
		},

		PrincipalActivities: "Software development",
		IsDormant:           false,

		DirectorName:   "Alice Test",
		DirectorStatus: "Director",

		Dates: models.AccountsDateFields{
			PeriodStart:    "2024-01-01",
			PeriodEnd:      "2024-12-31",
			PriorYearStart: "2023-01-01",
			PriorYearEnd:   "2023-12-31",

			PeriodStartShort: "1.1.24",
			PeriodEndShort:   "31.12.24",

			PeriodStartLong: "01 January 2024",
			PeriodEndLong:   "31 December 2024",
			PeriodEndEN:     "31 December 2024",

			PeriodStartSlash:  "01/01/2024",
			PeriodEndSlash:    "31/12/2024",
			PeriodStartCT600:  "01012024",
			PeriodEndCT600:    "31122024",

			CurrentYear: "2024",
			PriorYear:   "2023",
		},

		// Sentinel P&L (current year)
		PL: models.PLView{
			Turnover:               135506,
			OtherIncome:            2000,
			StaffCosts:             42000,
			OtherOperatingExpenses: 18000,
			TaxCharge:              5000,
			ProfitForPeriod:        72506,
		},

		// Prior year P&L
		PLPrior: models.PLView{
			Turnover:               120000,
			OtherIncome:            1500,
			StaffCosts:             40000,
			OtherOperatingExpenses: 15000,
			TaxCharge:              4000,
			ProfitForPeriod:        62500,
		},

		// Sentinel balance sheet (current year)
		BS: models.BSView{
			FixedAssets:            10000,
			CurrentAssets:          88000,
			CreditorsWithinOneYear: 20000,
			NetCurrentAssets:       68000,
			TotalNetAssets:         78000,
			TotalEquity:            78000,
		},

		BSPrior: models.BSView{
			FixedAssets:            12000,
			CurrentAssets:          75000,
			CreditorsWithinOneYear: 18000,
			NetCurrentAssets:       57000,
			TotalNetAssets:         69000,
			TotalEquity:            69000,
		},

		AverageEmployees:          3,
		OffBalanceSheetDisclosure: "No",

		Comp: models.ComputationsView{
			GrossProfit:      117506,
			InterestReceived: 500,

			DirectorsPension:      5000,
			DirectorsRemuneration: 36000,
			BankCharges:           200,
			Insurance:             800,
			TravelSubsistence:     1000,
			AdminExpenses:         3000,
			SundryExpenses:        1000,
			TotalExpenses:         47000,

			ProfitBeforeTax:          72506,
			LossOnSaleOfFixedAssets:  0,
			NonTradeInterestReceived: 500,
			NetCapitalAllowances:     2000,
			AdjustedTradingProfit:    70006,

			NetTradingProfits:            70006,
			ProfitsFromNonTradingLoan:    500,
			ProfitsBeforeOtherDeductions: 70506,
			QualifyingDonations:          0,
			TotalProfitsChargeable:       70506,
		},

		CT600: nil,
	}
}
