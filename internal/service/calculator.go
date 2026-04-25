package service

import (
	"kea-api/internal/models"
)

type CT600Data struct {
	Box145 float64 // Turnover
	Box155 float64 // Net Trading Profits
	Box235 float64 // Total Profits before deductions
	Box315 float64 // Profits Chargeable to CT
}

func CalculateTax(fin *models.Financials) (*CT600Data, error) {
	if fin == nil || fin.ProfitAndLoss == nil {
		return &CT600Data{}, nil
	}

	var box145, allowableExpenses, netProfit, box315 float64
	pl := fin.ProfitAndLoss

	if pl.Turnover != nil {
		box145 = *pl.Turnover
	}
	if pl.CostOfSales != nil {
		allowableExpenses += *pl.CostOfSales
	}
	if pl.StaffCosts != nil {
		allowableExpenses += *pl.StaffCosts
	}
	if pl.OtherOperatingExpenses != nil {
		allowableExpenses += *pl.OtherOperatingExpenses
	}

	netProfit = box145 - allowableExpenses
	box155 := netProfit

	// Box 235 is Total Profits before deductions. Here it matches net profit for simplicity
	box235 := netProfit

	box315 = netProfit
	if pl.Depreciation != nil {
		box315 += *pl.Depreciation
	}

	return &CT600Data{
		Box145: box145,
		Box155: box155,
		Box235: box235,
		Box315: box315,
	}, nil
}

func CalculateApportionment(fin *models.Financials, start, end string) (*CT600Data, *CT600Data, error) {
	// This function handles splitting a single trial balance into two periods
	// (usually for a >12m accounting period).
	// Simplistic 50/50 split for this implementation.
	fullResult, err := CalculateTax(fin)
	if err != nil {
		return nil, nil, err
	}

	half1 := &CT600Data{
		Box145: fullResult.Box145 / 2,
		Box155: fullResult.Box155 / 2,
		Box235: fullResult.Box235 / 2,
		Box315: fullResult.Box315 / 2,
	}
	half2 := &CT600Data{
		Box145: fullResult.Box145 / 2,
		Box155: fullResult.Box155 / 2,
		Box235: fullResult.Box235 / 2,
		Box315: fullResult.Box315 / 2,
	}

	return half1, half2, nil
}
