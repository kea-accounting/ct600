package service

import (
	"testing"

	"kea-api/internal/models"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCalculateCT600Tax(t *testing.T) {
	ct600 := &models.CT600Data{}

	totalProfit := 106329.0
	err := CalculateCT600Tax("2024-01-01", "2024-12-31", totalProfit, ct600)
	assert.NoError(t, err)

	assert.NotNil(t, ct600.TaxCalculation.FY1)
	assert.Equal(t, 2023, *ct600.TaxCalculation.FY1)
	assert.NotNil(t, ct600.TaxCalculation.FY2)
	assert.Equal(t, 2024, *ct600.TaxCalculation.FY2)

	// Apportioned profits are rounded to the nearest dollar.
	profit1 := *ct600.TaxCalculation.FY1Profit1
	profit2 := *ct600.TaxCalculation.FY2Profit1

	assert.Equal(t, 26437.0, profit1)
	assert.Equal(t, 79892.0, profit2)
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
