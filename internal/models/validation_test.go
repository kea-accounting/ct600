package models

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

func f64(v float64) *float64 { return &v }
func str(s string) *string   { return &s }
func boolPtr(b bool) *bool   { return &b }

// validRequest passes every hard requirement; tests mutate it.
func validRequest() CT600Request {
	return CT600Request{
		CompanyNumber: "12345678",
		UTR:           "1234567890",
		Period:        Period{Start: "2024-04-01", End: "2025-03-31"},
		Credentials: Credentials{
			GovernmentGatewayID:       "gw",
			GovernmentGatewayPassword: "pw",
		},
		Declarant: &Declarant{Name: "Jane Doe", Status: "Director", Date: "2025-03-31"},
		Financials: &Financials{
			ProfitAndLoss: &ProfitAndLoss{Turnover: f64(50000)},
			BalanceSheet: &BalanceSheet{
				FixedAssets:            f64(1000),
				CurrentAssets:          f64(4000),
				CreditorsWithinOneYear: f64(1000),
				ShareCapital:           f64(1000),
				ProfitAndLossAccount:   f64(3000),
			},
		},
		CT600: &CT600Data{},
	}
}

func TestValidateCT600_Valid(t *testing.T) {
	res := ValidateCT600(validRequest(), true)
	assert.Empty(t, res.Errors, "expected no errors, got %+v", res.Errors)
	assert.Empty(t, res.Warnings)
}

func TestValidateCT600_MissingRequiredFields(t *testing.T) {
	res := ValidateCT600(CT600Request{}, false)
	fields := map[string]bool{}
	for _, e := range res.Errors {
		fields[e.Field] = true
	}
	for _, want := range []string{
		"company_number", "utr", "period.start", "period.end",
		"declarant.name", "declarant.status", "declarant.date",
		"financials.profit_and_loss.turnover", "financials.balance_sheet",
	} {
		assert.Truef(t, fields[want], "expected error for %q, got %+v", want, res.Errors)
	}
}

func TestValidateCT600_CredentialsOnlyWhenSubmitting(t *testing.T) {
	req := validRequest()
	req.Credentials = Credentials{}

	assert.Empty(t, ValidateCT600(req, false).Errors, "dry run must not require credentials")

	res := ValidateCT600(req, true)
	fields := map[string]bool{}
	for _, e := range res.Errors {
		fields[e.Field] = true
	}
	assert.True(t, fields["credentials.government_gateway_id"])
	assert.True(t, fields["credentials.government_gateway_password"])
}

func TestValidateCT600_UTRFormat(t *testing.T) {
	req := validRequest()
	req.UTR = "12345"
	res := ValidateCT600(req, false)
	found := false
	for _, e := range res.Errors {
		if e.Field == "utr" {
			found = true
		}
	}
	assert.True(t, found, "short UTR must be rejected")
}

func TestValidateCT600_PeriodOrdering(t *testing.T) {
	req := validRequest()
	req.Period = Period{Start: "2025-03-31", End: "2024-04-01"}
	res := ValidateCT600(req, false)
	found := false
	for _, e := range res.Errors {
		if e.Field == "period.end" && strings.Contains(e.Message, "after") {
			found = true
		}
	}
	assert.True(t, found, "end-before-start must be rejected")
}

func TestValidateCT600_PeriodTooLongWarns(t *testing.T) {
	req := validRequest()
	req.Period = Period{Start: "2023-01-01", End: "2025-01-01"}
	res := ValidateCT600(req, false)
	assert.NotEmpty(t, res.Warnings, "18-month period should warn")
}

func TestValidateCT600_SupplementaryPagesRefused(t *testing.T) {
	req := validRequest()
	req.CT600.AboutThisReturn = &AboutThisReturn{
		SupplementaryPages: &SupplementaryPages{CT600A: boolPtr(true)},
	}
	res := ValidateCT600(req, false)
	require1 := false
	for _, e := range res.Errors {
		if strings.Contains(e.Field, "supplementary_pages.ct600_a") {
			require1 = true
			assert.Equal(t, "95", e.Box)
			assert.Contains(t, e.Message, "cannot be filed by this service")
		}
	}
	assert.True(t, require1, "ticked CT600A must hard-fail with box 95")
}

func TestValidateCT600_BalanceSheetMismatchWarns(t *testing.T) {
	req := validRequest()
	req.Financials.BalanceSheet.ProfitAndLossAccount = f64(99999)
	res := ValidateCT600(req, false)
	assert.Len(t, res.Errors, 0)
	assert.NotEmpty(t, res.Warnings, "unbalanced balance sheet should warn")
}

func TestValidateCT600_MicroEntitySizeWarnings(t *testing.T) {
	req := validRequest()
	req.Financials.ProfitAndLoss.Turnover = f64(700000)
	req.Financials.BalanceSheet.CurrentAssets = f64(400000)
	req.Financials.BalanceSheet.ProfitAndLossAccount = f64(397000)
	res := ValidateCT600(req, false)
	assert.Len(t, res.Errors, 0, "size thresholds warn, never block")

	topics := 0
	for _, w := range res.Warnings {
		if strings.Contains(w.Message, "micro-entity threshold") {
			topics++
		}
	}
	assert.Equal(t, 2, topics, "expected turnover and balance-sheet warnings")
}

func TestValidateCT600_NominatedPersonOnlyRequiredForExternalAccount(t *testing.T) {

	req := validRequest()

	// No bank details: nominated person is optional and absence is fine.
	res := ValidateCT600(req, false)
	assert.Empty(t, res.Errors, "got %+v", res.Errors)

	// Bank details present (repayment to an external account) without the
	// nominee → status, name, address and reference are all required: the
	// schema's PaymentToPerson sequence has no optional child. The bank
	// sequence likewise requires all four of its own.
	req.CT600.OverpaymentsAndRepayments = &OverpaymentsAndRepayments{
		BankDetails: &BankDetails{BankName: str("ACME Bank")},
	}
	res = ValidateCT600(req, false)
	fields := map[string]bool{}
	for _, e := range res.Errors {
		fields[e.Field] = true
	}
	for _, want := range []string{
		"ct600.overpayments_and_repayments.nominated_person_status",
		"ct600.overpayments_and_repayments.nominated_person_name",
		"ct600.overpayments_and_repayments.nominated_person_address",
		"ct600.overpayments_and_repayments.nominated_person_reference",
		"ct600.overpayments_and_repayments.bank_details.branch_sort_code",
		"ct600.overpayments_and_repayments.bank_details.account_number",
		"ct600.overpayments_and_repayments.bank_details.name_of_account",
	} {
		assert.Truef(t, fields[want], "expected error for %q, got %+v", want, res.Errors)
	}

	// Supplying both blocks clears the errors. A sort code written the way it
	// appears on a statement is accepted and normalised, not rejected.
	req.CT600.OverpaymentsAndRepayments.BankDetails.BranchSortCode = str("20-00-00")
	req.CT600.OverpaymentsAndRepayments.BankDetails.AccountNumber = str("1234 5678")
	req.CT600.OverpaymentsAndRepayments.BankDetails.NameOfAccount = str("Jane Doe")
	req.CT600.OverpaymentsAndRepayments.NominatedPersonStatus = str("Director")
	req.CT600.OverpaymentsAndRepayments.NominatedPersonName = str("Jane Doe")
	req.CT600.OverpaymentsAndRepayments.NominatedPersonAddress = str("1 High Street")
	req.CT600.OverpaymentsAndRepayments.NominatedPersonReference = str("NOM12345")
	res = ValidateCT600(req, false)
	assert.Empty(t, res.Errors, "got %+v", res.Errors)
}

func TestTotalProfitsChargeable_DeductsDonationsAndLosses(t *testing.T) {
	fin := &Financials{
		ProfitAndLoss: &ProfitAndLoss{Turnover: f64(100000), StaffCosts: f64(20000)},
		Losses:        &Losses{BroughtForward: f64(5000)},
	}
	ct600 := &CT600Data{
		DeductionsAndReliefs: &DeductionsAndReliefs{QualifyingDonations: f64(1000)},
	}
	// 100000 - 20000 = 80000 profit before deductions; minus donations and losses.
	assert.Equal(t, 74000.0, TotalProfitsChargeable(fin, ct600))
}

func TestValidateCT600_SchematronRules(t *testing.T) {
	t.Run("FuturePeriodStartRejected", func(t *testing.T) {
		req := validRequest()
		req.Period.Start = "2099-01-01"
		res := ValidateCT600(req, false)
		assert.True(t, anyIssueWithBox(res.Errors, "3"))
	})

	t.Run("TradingLossesBroughtForwardExceedProfits", func(t *testing.T) {
		req := validRequest()
		req.Financials.ProfitAndLoss.Turnover = f64(10000)
		req.Financials.Losses = &Losses{BroughtForward: f64(20000)}
		res := ValidateCT600(req, false)
		assert.True(t, anyIssueWithBox(res.Errors, "160"))
	})

	t.Run("TonnageTaxRequiresPageF", func(t *testing.T) {
		req := validRequest()
		req.CT600.Income = &Income{TonnageTaxProfits: f64(5000)}
		res := ValidateCT600(req, false)
		assert.True(t, anyIssueWithBox(res.Errors, "200"))
	})

	t.Run("GroupReliefRequiresPageC", func(t *testing.T) {
		req := validRequest()
		req.CT600.DeductionsAndReliefs = &DeductionsAndReliefs{GroupRelief: f64(1000)}
		res := ValidateCT600(req, false)
		assert.True(t, anyIssueWithBox(res.Errors, "310"))
	})

	t.Run("NegativeGrossChargeableGainsRejected", func(t *testing.T) {
		req := validRequest()
		req.CT600.ChargeableGains = &ChargeableGains{GrossChargeableGains: f64(-500)}
		res := ValidateCT600(req, false)
		assert.True(t, anyIssueWithBox(res.Errors, "210"))
	})

	t.Run("CJRSReceivedLessThanDue", func(t *testing.T) {
		req := validRequest()
		req.CT600.ReliefsAndDeductions = &ReliefsAndDeductions{
			CJRSAndJobSupportSchemeReceived:    f64(100),
			CJRSAndJobSupportSchemeEntitlement: f64(500),
		}
		req.CT600.TaxReconciliation = &TaxReconciliation{
			CoronavirusSupportSchemesOverpaymentNowDue: f64(0),
		}
		res := ValidateCT600(req, false)
		assert.True(t, anyIssueWithBox(res.Errors, "471"))
	})

	t.Run("CJRSRequiresBox526", func(t *testing.T) {
		req := validRequest()
		req.CT600.ReliefsAndDeductions = &ReliefsAndDeductions{
			CJRSAndJobSupportSchemeReceived: f64(100),
		}
		res := ValidateCT600(req, false)
		assert.True(t, anyIssueWithBox(res.Errors, "526"))
	})

	t.Run("LoansToParticipatorsRequiresPageA", func(t *testing.T) {
		req := validRequest()
		req.CT600.TaxReconciliation = &TaxReconciliation{TaxPayableOnLoansToParticipators: f64(1500)}
		res := ValidateCT600(req, false)
		assert.True(t, anyIssueWithBox(res.Errors, "480"))
	})
}

func anyIssueWithBox(issues []FieldIssue, box string) bool {
	for _, issue := range issues {
		if issue.Box == box {
			return true
		}
	}
	return false
}
