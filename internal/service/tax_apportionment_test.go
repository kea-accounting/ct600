package service

import (
	"github.com/stretchr/testify/assert"
	"kea-api/internal/models"
	"testing"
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

	// We can check profits approx
	profit1 := *ct600.TaxCalculation.FY1Profit1
	profit2 := *ct600.TaxCalculation.FY2Profit1

	assert.InDelta(t, 26436.99, profit1, 1.0)
	assert.InDelta(t, 79892.01, profit2, 1.0)
}
