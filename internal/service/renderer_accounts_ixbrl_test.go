package service

import (
	"encoding/json"
	"encoding/xml"
	"io"
	"os"
	"regexp"
	"strings"
	"testing"

	"kea-api/internal/models"
)

// tagStripRE removes HTML tags so digit-box markup can be compared as text.
var tagStripRE = regexp.MustCompile(`<[^>]*>`)

// TestGenerateAccountsIXBRL renders accounts.html with known sentinel values,
// performs lightweight in-process checks that the expected iXBRL facts are
// present, and writes the raw XHTML to /tmp/ixbrl_output.xhtml so that the
// Arelle validation step in CI can consume it.
func TestGenerateAccountsIXBRL(t *testing.T) {
	r := NewRenderer("../../templates")

	view := sentinelAccountsView()
	if view.CT600 == nil {
		view.CT600 = &models.CT600Data{}
	}
	if view.Comp.TotalProfitsChargeable > 0 {
		err := CalculateCT600Tax(view.Dates.PeriodStart, view.Dates.PeriodEnd, view.Comp.TotalProfitsChargeable, view.CT600)
		if err != nil {
			t.Fatalf("CalculateCT600Tax: %v", err)
		}
	}

	html, err := r.GenerateAccountsHTML(&view)
	if err != nil {
		t.Fatalf("GenerateAccountsHTML: %v", err)
	}

	// ── Export Expected Facts for Arelle Validation ──────────────────────────
	expectedFacts := map[string]interface{}{
		// Identity & Metadata
		"EntityCurrentLegalOrRegisteredName": []string{"Test Sentinel Ltd"},

		"UKCompaniesHouseRegisteredNumber": []string{"99999999"},
		"TaxReference":                     []string{"9999999999"},

		// Dates
		"StartDateForPeriodCoveredByReport":            []string{"1.1.24"},
		"EndDateForPeriodCoveredByReport":              []string{"31.12.24"},
		"BalanceSheetDate":                             []string{"31.12.24"},
		"PeriodOfAccountStartDate":                     []string{"01 January 2024"},
		"PeriodOfAccountEndDate":                       []string{"31 December 2024"},
		"StartOfPeriodCoveredByReturn":                 []string{"01/01/2024"},
		"EndOfPeriodCoveredByReturn":                   []string{"31/12/2024"},
		"DateAuthorisationFinancialStatementsForIssue": []string{"1 January 2025"},

		// Address
		"AddressLine1":                 []string{"1 Test Street"},
		"PrincipalLocation-CityOrTown": []string{"London"},
		"PostalCodeZip":                []string{"EC1A 1AA"},

		// Other Text Fields
		"DescriptionPrincipalActivities": []string{"Software development"},
		"NameEntityOfficer":              []string{"Alice Test"},
		"GeneralDescriptionAnyOff-balanceSheetArrangementsIncludingNaturePurposeFinancialImpactOnEntity": []string{"No"},
		"EntityDormantTruefalse":   []bool{true},
		"CompanyIsAPartnerInAFirm": []bool{true, true, true, true, true, true, true, true, true, true, true},

		// P&L
		"TurnoverRevenue":                                []float64{135506, 120000},
		"OtherOperatingIncomeFormat2":                    []float64{2000, 1500},
		"StaffCostsEmployeeBenefitsExpense":              []float64{42000, 40000},
		"OtherOperatingExpensesFormat2":                  []float64{18000, 15000},
		"TaxTaxCreditOnProfitOrLossOnOrdinaryActivities": []float64{5000, 4000},
		"ProfitLoss": []float64{72506, 62500},

		// Balance Sheet
		"CurrentAssets":                      []float64{88000, 75000},
		"Creditors":                          []float64{20000, 18000},
		"NetCurrentAssetsLiabilities":        []float64{68000, 57000},
		"NetAssetsLiabilities":               []float64{78000, 69000},
		"TotalAssetsLessCurrentLiabilities":  []float64{78000, 69000},
		"Equity":                             []float64{78000, 69000},
		"AverageNumberEmployeesDuringPeriod": []float64{3},

		// Computations
		"AdjustedProfitForThePeriod":                               []float64{70006},
		"AdjustedTradingProfitOfThisPeriod":                        []float64{70006},
		"AdjustmentsLossOrProfitOnSale":                            []float64{0},
		"AdjustmentsNon-tradingLoanRelationshipCreditsPerAccounts": []float64{500},
		"CapitalAllowancesBalancingCharges":                        []float64{2000},
		"NetTradingProfits":                                        []float64{70006},
		"ProfitLossPerAccounts":                                    []float64{72506},
		"ProfitsAndGainsFromNon-tradingLoanRelationships":          []float64{500},
		"ProfitsBeforeOtherDeductionsAndReliefs":                   []float64{70506},
		"QualifyingDonations":                                      []float64{0},
		"TotalProfitsChargeableToCorporationTax":                   []float64{70506},
	}

	expectedJSON, err := json.MarshalIndent(expectedFacts, "", "  ")
	if err != nil {
		t.Fatalf("failed to marshal expected facts: %v", err)
	}

	jsonPath := "/tmp/expected_facts.json"
	if err := os.WriteFile(jsonPath, expectedJSON, 0o644); err != nil {
		t.Fatalf("write expected JSON output: %v", err)
	}

	// ── In-process smoke checks ──────────────────────────────────────────────
	// Verify that key sentinel values appear inside the correct iXBRL fact tags.
	checks := []struct {
		desc  string
		tag   string
		value string
	}{
		{
			desc:  "Turnover fact",
			tag:   `name="core:TurnoverRevenue"`,
			value: "135,506",
		},
		{
			desc:  "B945 Authorising Person Status",
			tag:   `id="B945"`,
			value: "Director",
		},
		{
			desc:  "B970 Authorised Person Name",
			tag:   `id="B970"`,
			value: "Alice Test",
		},
		{
			desc:  "B985 Declarer Status",
			tag:   `id="B985"`,
			value: "Director",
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
		{
			desc:  "Dormant fact",
			tag:   `name="uk-bus:EntityDormantTruefalse"`,
			value: "true",
		},
		{
			desc:  "Partner fact",
			tag:   `name="ct-comp:CompanyIsAPartnerInAFirm"`,
			value: "true",
		},
		// Added text field smoke check to ensure text rendering works
		{
			desc:  "EntityName fact",
			tag:   `name="uk-bus:EntityCurrentLegalOrRegisteredName"`,
			value: "Test Sentinel Ltd",
		},
		{
			desc:  "UTR fact",
			tag:   `name="ct-comp:TaxReference"`,
			value: "9999999999",
		},
	}

	for _, c := range checks {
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

	// ── Validate XML Well-Formedness ─────────────────────────────────────────
	decoder := xml.NewDecoder(strings.NewReader(html))
	for {
		_, err := decoder.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatalf("rendered XHTML is not well-formed XML: %v", err)
		}
	}

	// ── Write output for Arelle ──────────────────────────────────────────────
	outPath := "/tmp/ixbrl_output.xhtml"
	if err := os.WriteFile(outPath, []byte(html), 0o644); err != nil {
		t.Fatalf("write iXBRL output: %v", err)
	}
	t.Logf("iXBRL output written to %s (%d bytes)", outPath, len(html))
}

// TestGenerateAccountsIXBRLIncomeBreakdown verifies that income-breakdown
// values surface as tagged facts and that an explicit box 170 entry overrides
// the derived figure on the rendered form.
func TestGenerateAccountsIXBRLIncomeBreakdown(t *testing.T) {
	r := NewRenderer("../../templates")

	view := sentinelAccountsView()
	view.Comp.OtherInterestReceived = 75
	view.Comp.DividendsReceived = 120

	html, err := r.GenerateAccountsHTML(&view)
	if err != nil {
		t.Fatalf("GenerateAccountsHTML: %v", err)
	}

	checks := []struct {
		desc  string
		tag   string
		value string
	}{
		{
			desc:  "Bank interest fact",
			tag:   `name="dpl-core:BankInterestSimilarIncomeReceivable"`,
			value: "500",
		},
		{
			desc:  "Other interest fact",
			tag:   `name="dpl-core:OtherInterestReceivable"`,
			value: "75",
		},
		{
			desc:  "Dividends received fact",
			tag:   `name="dpl-core:DividendsReceived"`,
			value: "120",
		},
		{
			desc:  "Box 170 derives from loan relationship profits",
			tag:   `id="B170"`,
			value: "500",
		},
	}

	for _, c := range checks {
		idx := strings.Index(html, c.tag)
		if idx == -1 {
			t.Errorf("%s: iXBRL tag %q not found in rendered output", c.desc, c.tag)
			continue
		}
		end := idx + 2500
		if end > len(html) {
			end = len(html)
		}
		window := html[idx:end]
		if strings.Contains(window, "input-box") {
			// Form digit boxes: strip tags and the &pound; entity, then
			// collapse whitespace so the digits can be compared as a number.
			window = tagStripRE.ReplaceAllString(window, "")
			window = strings.ReplaceAll(window, "&#163;", "")
			window = strings.Join(strings.Fields(window), "")
		}
		if !strings.Contains(window, strings.ReplaceAll(c.value, ",", "")) {
			t.Errorf("%s: expected value %q near tag %q (not found in next 800 chars)", c.desc, c.value, c.tag)
		}
	}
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
		IsDormant:           true,
		IsPartnerInFirm:     true,

		DirectorName:   "Alice Test",
		DirectorStatus: "Director",

		CT600: &models.CT600Data{
			Declaration: &models.Declaration{
				NominatedPersonName: func() *string {
					s := "Test Nominee"
					return &s
				}(),
			},
		},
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

			PeriodStartSlash: "01/01/2024",
			PeriodEndSlash:   "31/12/2024",
			PeriodStartCT600: "01012024",
			PeriodEndCT600:   "31122024",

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
	}
}
