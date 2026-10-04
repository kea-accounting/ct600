package service

import (
	"math"
	"testing"

	"kea-api/internal/models"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCalculateCT600Tax(t *testing.T) {
	ct600 := &models.CT600Data{}

	// Worked example: TY 01 Dec 2024 – 30 Nov 2025, profit £106,329.
	// FY2024 (121/365 days): profit rounded to £35249, tax 35249 × 25% = 8812.25.
	// FY2025 (244/365 days): profit rounded to £71080, tax 71080 × 25% = 17770.00.
	// Box 430 = 26582.25.
	err := CalculateCT600Tax("2024-12-01", "2025-11-30", 106329.0, 106329.0, ct600)
	assert.NoError(t, err)

	require.NotNil(t, ct600.TaxCalculation)
	require.NotNil(t, ct600.TaxCalculation.FY1)
	assert.Equal(t, 2024, *ct600.TaxCalculation.FY1)
	require.NotNil(t, ct600.TaxCalculation.FY2)
	assert.Equal(t, 2025, *ct600.TaxCalculation.FY2)

	// Apportioned profits are rounded to the nearest pound before tax.
	assert.Equal(t, 35249.0, *ct600.TaxCalculation.FY1Profit1)
	assert.Equal(t, 71080.0, *ct600.TaxCalculation.FY2Profit1)

	// Tax is derived from the rounded profit and is not itself rounded.
	assert.Equal(t, 8812.25, *ct600.TaxCalculation.FY1Tax1)
	assert.Equal(t, 17770.0, *ct600.TaxCalculation.FY2Tax1)

	// Box 430 is the plain sum of the per-FY tax figures.
	require.NotNil(t, ct600.ExtraFields.CorporationTax)
	assert.Equal(t, 26582.25, *ct600.ExtraFields.CorporationTax)

	// Boxes 430, 435 and 440 are rounded to two decimal places.
	require.NotNil(t, ct600.TaxCalculation.MarginalReliefForRingFenceTrades)
	require.NotNil(t, ct600.ExtraFields.CorporationTaxChargeable)
	mr := *ct600.TaxCalculation.MarginalReliefForRingFenceTrades
	assert.Equal(t, math.Round(mr*100)/100, mr)
	ct440 := *ct600.ExtraFields.CorporationTaxChargeable
	assert.Equal(t, math.Round(ct440*100)/100, ct440)
	assert.Equal(t, math.Round((*ct600.ExtraFields.CorporationTax-mr)*100)/100, ct440)
}

func TestCalculateCT600Tax_OverwritesExistingValues(t *testing.T) {
	fy := 2099
	ct600 := &models.CT600Data{
		TaxCalculation: &models.TaxCalculation{FY1: &fy},
	}

	err := CalculateCT600Tax("2024-01-01", "2024-12-31", 106329.0, 106329.0, ct600)
	assert.NoError(t, err)
	require.NotNil(t, ct600.TaxCalculation)
	require.NotNil(t, ct600.TaxCalculation.FY1)
	assert.Equal(t, 2023, *ct600.TaxCalculation.FY1)
}

func TestCalculateCT600Tax_ComputesBoxes510And525(t *testing.T) {
	supplementary := 505.25
	incomeTaxDeducted := 123.45
	ct600 := &models.CT600Data{
		TaxReconciliation: &models.TaxReconciliation{
			SupplementaryChargePayable:       &supplementary,
			IncomeTaxDeductedFromGrossIncome: &incomeTaxDeducted,
		},
	}

	err := CalculateCT600Tax("2024-01-01", "2024-12-31", 106329.0, 106329.0, ct600)
	assert.NoError(t, err)

	// Box 510 = boxes 475 + 480 + 500 + 501 + 502 + 505.
	require.NotNil(t, ct600.ExtraFields.TaxChargeable)
	box510 := *ct600.ExtraFields.TaxChargeable
	assert.Equal(t, *ct600.ExtraFields.NetCorporationTaxLiability+supplementary, box510)

	// Box 525 = box 510 minus box 515.
	require.NotNil(t, ct600.TaxReconciliation.SelfAssessmentBeforeRestitutionAndCoronavirus)
	assert.Equal(t, box510-incomeTaxDeducted, *ct600.TaxReconciliation.SelfAssessmentBeforeRestitutionAndCoronavirus)
}

func TestCalculateCT600Tax_ComputesBoxesWithoutReconciliationInput(t *testing.T) {
	ct600 := &models.CT600Data{}

	err := CalculateCT600Tax("2024-01-01", "2024-12-31", 106329.0, 106329.0, ct600)
	assert.NoError(t, err)

	require.NotNil(t, ct600.ExtraFields.TaxChargeable)
	assert.Equal(t, *ct600.ExtraFields.NetCorporationTaxLiability, *ct600.ExtraFields.TaxChargeable)
	require.NotNil(t, ct600.TaxReconciliation)
	assert.Equal(t, *ct600.ExtraFields.TaxChargeable, *ct600.TaxReconciliation.SelfAssessmentBeforeRestitutionAndCoronavirus)
}

func TestCalculateCT600Tax_ComputesBoxes300And600(t *testing.T) {
	deductions := 295.25
	paid := 100.0
	ct600 := &models.CT600Data{
		ExtraFields: &models.ExtraFields{
			TotalOfDeductionsAndReliefs: &deductions,
		},
		TaxReconciliation: &models.TaxReconciliation{
			TaxAlreadyPaid: &paid,
		},
	}

	err := CalculateCT600Tax("2024-12-01", "2025-11-30", 106329.0, 106329.0, ct600)
	assert.NoError(t, err)

	// Box 300 = box 235 minus box 295.
	require.NotNil(t, ct600.ExtraFields.ProfitsBeforeQualifyingDonationsAndGroupRelief)
	assert.Equal(t, 106329.0-deductions, *ct600.ExtraFields.ProfitsBeforeQualifyingDonationsAndGroupRelief)

	// Box 600 = box 525 minus credit boxes (here only box 595); box 605 is zero.
	box525 := *ct600.TaxReconciliation.SelfAssessmentBeforeRestitutionAndCoronavirus
	require.NotNil(t, ct600.ExtraFields.TaxOutstanding)
	require.NotNil(t, ct600.ExtraFields.TaxOverpaidIncludingSurplusOrPayableCredits)
	assert.Equal(t, box525-paid, *ct600.ExtraFields.TaxOutstanding)
	assert.Equal(t, 0.0, *ct600.ExtraFields.TaxOverpaidIncludingSurplusOrPayableCredits)
}

func TestCalculateCT600Tax_ComputesBox605WhenOverpaid(t *testing.T) {
	rdCredit := 50000.0
	ct600 := &models.CT600Data{
		TaxReconciliation: &models.TaxReconciliation{
			TotalOfRAndDCreditAndCreativeTaxCredit: &rdCredit,
		},
	}

	err := CalculateCT600Tax("2024-12-01", "2025-11-30", 106329.0, 106329.0, ct600)
	assert.NoError(t, err)

	// Credits exceed box 525, so the balance lands in box 605 and box 600 is zero.
	box525 := *ct600.TaxReconciliation.SelfAssessmentBeforeRestitutionAndCoronavirus
	require.NotNil(t, ct600.ExtraFields.TaxOutstanding)
	require.NotNil(t, ct600.ExtraFields.TaxOverpaidIncludingSurplusOrPayableCredits)
	assert.Equal(t, rdCredit-box525, *ct600.ExtraFields.TaxOverpaidIncludingSurplusOrPayableCredits)
	assert.Equal(t, 0.0, *ct600.ExtraFields.TaxOutstanding)
}
func TestAllocateWholePounds_SumsToTotal(t *testing.T) {
	// The invariant HMRC relies on: the allocated parts sum to exactly the
	// box 315 figure, whatever the shares. Per-slice rounding breaks this at
	// the half-pound tie, so the residual has to be handed out deliberately.
	cases := []struct {
		name  string
		total float64
		parts []float64
	}{
		{"equal split", 100, []float64{50.5, 49.5}},
		{"half pound tie", 167, []float64{75.5, 91.5}},
		{"single slice", 501, []float64{501}},
		{"odd split", 10065, []float64{4549.4, 5515.6}},
		{"three slices", 1000, []float64{333.3, 333.3, 333.4}},
		{"sub pound parts", 3, []float64{1.0, 1.0, 1.0}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			slices := make([]FYApportionment, len(tc.parts))
			for i, share := range tc.parts {
				slices[i] = FYApportionment{Share: share}
			}

			allocateWholePounds(slices, tc.total)

			sum := 0.0
			for i, s := range slices {
				assert.Equal(t, math.Trunc(s.Profit), s.Profit,
					"slice %d must be a whole number of pounds", i)
				assert.LessOrEqual(t, s.Profit, math.Ceil(s.Share)+0.001,
					"slice %d must not exceed its own share", i)
				sum += s.Profit
			}
			assert.Equal(t, tc.total, sum, "parts must sum to the total exactly")
		})
	}
}
