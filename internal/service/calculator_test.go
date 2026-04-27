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

func Test_Calculate_NilFinancials(t *testing.T) {
	result, err := CalculateTax(nil)
	assert.NoError(t, err)
	assert.NotNil(t, result)
	assert.Equal(t, 0.0, result.Box145)

	fin := &models.Financials{}
	result, err = CalculateTax(fin)
	assert.NoError(t, err)
	assert.NotNil(t, result)
	assert.Equal(t, 0.0, result.Box145)
}

func Test_Calculate_AllExpenses(t *testing.T) {
	val := 100000.0
	cos := 20000.0
	staff := 30000.0
	other := 10000.0
	dep := 5000.0

	fin := &models.Financials{
		ProfitAndLoss: &models.ProfitAndLoss{
			Turnover:               &val,
			CostOfSales:            &cos,
			StaffCosts:             &staff,
			OtherOperatingExpenses: &other,
			Depreciation:           &dep,
		},
	}

	result, err := CalculateTax(fin)
	assert.NoError(t, err)

	// 100k - (20k + 30k + 10k) = 40k net profit
	assert.Equal(t, 100000.0, result.Box145)
	assert.Equal(t, 40000.0, result.Box155)
	assert.Equal(t, 40000.0, result.Box235)

	// 40k net profit + 5k depreciation = 45k chargeable
	assert.Equal(t, 45000.0, result.Box315)
}

func Test_CalculateApportionment_ErrorPropogation(t *testing.T) {
	// Our mock implementation of CalculateTax doesn't return errors currently,
	// but if it did, we'd want to test CalculateApportionment handles it.
	// Since we can't force it to error with current inputs easily without mocking,
	// we just acknowledge it's there. The coverage gap is line 59:
	// if err != nil { return nil, nil, err }

	// Example to just call it with nil to verify it doesn't panic
	res1, res2, err := CalculateApportionment(nil, "", "")
	assert.NoError(t, err)
	assert.Equal(t, 0.0, res1.Box145)
	assert.Equal(t, 0.0, res2.Box145)
}
