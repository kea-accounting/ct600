package service

import (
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
	err := CalculateCT600Tax("2024-12-01", "2025-11-30", 106329.0, ct600)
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
}

func TestCalculateCT600Tax_OverwritesExistingValues(t *testing.T) {
	fy := 2099
	ct600 := &models.CT600Data{
		TaxCalculation: &models.TaxCalculation{FY1: &fy},
	}

	err := CalculateCT600Tax("2024-01-01", "2024-12-31", 106329.0, ct600)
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

	err := CalculateCT600Tax("2024-01-01", "2024-12-31", 106329.0, ct600)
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

	err := CalculateCT600Tax("2024-01-01", "2024-12-31", 106329.0, ct600)
	assert.NoError(t, err)

	require.NotNil(t, ct600.ExtraFields.TaxChargeable)
	assert.Equal(t, *ct600.ExtraFields.NetCorporationTaxLiability, *ct600.ExtraFields.TaxChargeable)
	require.NotNil(t, ct600.TaxReconciliation)
	assert.Equal(t, *ct600.ExtraFields.TaxChargeable, *ct600.TaxReconciliation.SelfAssessmentBeforeRestitutionAndCoronavirus)
}
