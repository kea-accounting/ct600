package models

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestCT600DataNormalize(t *testing.T) {
	t.Run("normalizes nil CT600Data", func(t *testing.T) {
		ct := &CT600Data{}
		ct.Normalize()

		// Assert all top-level struct pointers are initialized
		assert.NotNil(t, ct.CompanyInfo)
		assert.NotNil(t, ct.AboutThisReturn)
		assert.NotNil(t, ct.AboutThisReturn.SupplementaryPages)
		assert.NotNil(t, ct.Income)
		assert.NotNil(t, ct.ChargeableGains)
		assert.NotNil(t, ct.DeductionsAndReliefs)
		assert.NotNil(t, ct.TaxCalculation)
		assert.NotNil(t, ct.ReliefsAndDeductions)
		assert.NotNil(t, ct.TaxReconciliation)
		assert.NotNil(t, ct.Indicators)
		assert.NotNil(t, ct.InformationAboutEnhancedExpenditure)
		assert.NotNil(t, ct.CapitalAllowances)
		assert.NotNil(t, ct.LossesDeficitsAndExcessAmounts)
		assert.NotNil(t, ct.OverpaymentsAndRepayments)
		assert.NotNil(t, ct.OverpaymentsAndRepayments.BankDetails)
		assert.NotNil(t, ct.Declaration)
		assert.NotNil(t, ct.ExtraFields)
	})

	t.Run("preserves existing data during normalization", func(t *testing.T) {
		val := 1500.0
		ct := &CT600Data{
			CompanyInfo: &CompanyInfo{
				CompanyName: ptrString("Test Co"),
			},
			Income: &Income{
				AnnualPaymentsNotOtherwiseCharged: &val,
			},
			ExtraFields: &ExtraFields{
				CorporationTax: &val,
			},
		}

		ct.Normalize()

		// Verify existing fields were untouched
		assert.Equal(t, "Test Co", *ct.CompanyInfo.CompanyName)
		assert.NotNil(t, ct.Income)
		assert.NotNil(t, ct.Income.AnnualPaymentsNotOtherwiseCharged)
		assert.Equal(t, 1500.0, *ct.Income.AnnualPaymentsNotOtherwiseCharged)
		assert.NotNil(t, ct.ExtraFields)
		assert.Equal(t, 1500.0, *ct.ExtraFields.CorporationTax)

		// Verify other fields were created
		assert.NotNil(t, ct.AboutThisReturn)
		assert.NotNil(t, ct.TaxCalculation)
	})
}

func ptrString(s string) *string {
	return &s
}
