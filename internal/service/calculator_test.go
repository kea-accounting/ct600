package service

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"kea-api/internal/models"
)

func Test_Calculate_NetTradingProfit(t *testing.T) {
	val := 50000.0
	cos := 15000.0
	fin := &models.Financials{
		ProfitAndLoss: &models.ProfitAndLoss{
			Turnover:    &val,
			CostOfSales: &cos,
		},
	}

	result, err := CalculateTax(fin)

	assert.NoError(t, err)
	assert.NotNil(t, result)
	assert.Equal(t, 50000.0, result.Box145, "Box 145 should equal Turnover")
	assert.Equal(t, 35000.0, result.Box155, "Box 155 should equal Net Trading Profits")
}

func Test_Calculate_DisallowedExpenses(t *testing.T) {
	val := 50000.0
	cos := 15000.0
	dep := 1500.0
	fin := &models.Financials{
		ProfitAndLoss: &models.ProfitAndLoss{
			Turnover:     &val,
			CostOfSales:  &cos,
			Depreciation: &dep,
		},
	}

	result, err := CalculateTax(fin)

	assert.NoError(t, err)
	assert.NotNil(t, result)
	assert.Equal(t, 36500.0, result.Box315, "Box 315 should add back Depreciation")
}

func Test_Calculate_Apportionment(t *testing.T) {
	val := 120000.0
	fin := &models.Financials{
		ProfitAndLoss: &models.ProfitAndLoss{
			Turnover: &val,
		},
	}

	// Example extended period across two years
	res1, res2, err := CalculateApportionment(fin, "2024-04-01", "2025-06-30")

	assert.NoError(t, err)
	assert.NotNil(t, res1)
	assert.NotNil(t, res2)
}
