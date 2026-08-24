package models

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func ptrFloat64(f float64) *float64 {
	return &f
}

func ptrInt(i int) *int {
	return &i
}

func TestMapToTrialBalance(t *testing.T) {
	t.Run("maps fully populated ProfitAndLoss", func(t *testing.T) {
		pl := ProfitAndLoss{
			Turnover:               ptrFloat64(100.0),
			CostOfSales:            ptrFloat64(200.0),
			StaffCosts:             ptrFloat64(300.0),
			OtherOperatingExpenses: ptrFloat64(400.0),
			Depreciation:           ptrFloat64(500.0),
		}

		tb := MapToTrialBalance(pl)

		assert.Equal(t, 100.0, tb.Turnover)
		assert.Equal(t, 200.0, tb.CostOfSales)
		assert.Equal(t, 300.0, tb.StaffCosts)
		assert.Equal(t, 400.0, tb.OtherOperatingExpenses)
		assert.Equal(t, 500.0, tb.Depreciation)
	})

	t.Run("handles nil values gracefully", func(t *testing.T) {
		pl := ProfitAndLoss{
			Turnover: ptrFloat64(100.0),
			// Other fields are nil
		}

		tb := MapToTrialBalance(pl)

		assert.Equal(t, 100.0, tb.Turnover)
		assert.Equal(t, 0.0, tb.CostOfSales)
		assert.Equal(t, 0.0, tb.StaffCosts)
		assert.Equal(t, 0.0, tb.OtherOperatingExpenses)
		assert.Equal(t, 0.0, tb.Depreciation)
	})

	t.Run("handles completely empty ProfitAndLoss", func(t *testing.T) {
		pl := ProfitAndLoss{}

		tb := MapToTrialBalance(pl)

		assert.Equal(t, 0.0, tb.Turnover)
		assert.Equal(t, 0.0, tb.CostOfSales)
		assert.Equal(t, 0.0, tb.StaffCosts)
		assert.Equal(t, 0.0, tb.OtherOperatingExpenses)
		assert.Equal(t, 0.0, tb.Depreciation)
	})

	t.Run("handles negative values", func(t *testing.T) {
		pl := ProfitAndLoss{
			Turnover: ptrFloat64(-150.50),
		}

		tb := MapToTrialBalance(pl)

		assert.Equal(t, -150.50, tb.Turnover)
	})
}

func TestBuildAccountsView(t *testing.T) {
	t.Run("invalid period end returns error", func(t *testing.T) {
		req := AccountsRequest{
			Period: Period{
				End: "invalid-date",
			},
		}

		_, err := BuildAccountsView(req)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "invalid period.end")
	})

	t.Run("invalid period start returns error", func(t *testing.T) {
		req := AccountsRequest{
			Period: Period{
				Start: "invalid-date",
				End:   "2023-12-31",
			},
		}

		_, err := BuildAccountsView(req)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "invalid period.start")
	})

	t.Run("generates correct dates with explicit start", func(t *testing.T) {
		req := AccountsRequest{
			Period: Period{
				Start: "2023-01-01",
				End:   "2023-12-31",
			},
		}

		view, err := BuildAccountsView(req)
		require.NoError(t, err)

		assert.Equal(t, "2023-01-01", view.Dates.PeriodStart)
		assert.Equal(t, "2023-12-31", view.Dates.PeriodEnd)
		assert.Equal(t, "2022-01-01", view.Dates.PriorYearStart)
		assert.Equal(t, "2022-12-31", view.Dates.PriorYearEnd)

		assert.Equal(t, "1.1.23", view.Dates.PeriodStartShort)
		assert.Equal(t, "31.12.23", view.Dates.PeriodEndShort)

		assert.Equal(t, "01 January 2023", view.Dates.PeriodStartLong)
		assert.Equal(t, "31 December 2023", view.Dates.PeriodEndLong)
		assert.Equal(t, "31 December 2023", view.Dates.PeriodEndEN)

		assert.Equal(t, "01/01/2023", view.Dates.PeriodStartSlash)
		assert.Equal(t, "31/12/2023", view.Dates.PeriodEndSlash)

		assert.Equal(t, "01012023", view.Dates.PeriodStartCT600)
		assert.Equal(t, "31122023", view.Dates.PeriodEndCT600)

		assert.Equal(t, "2023", view.Dates.CurrentYear)
		assert.Equal(t, "2022", view.Dates.PriorYear)
	})

	t.Run("generates correct dates with implicit start", func(t *testing.T) {
		req := AccountsRequest{
			Period: Period{
				End: "2023-12-31",
			},
		}

		view, err := BuildAccountsView(req)
		require.NoError(t, err)

		assert.Equal(t, "2023-01-01", view.Dates.PeriodStart)
		assert.Equal(t, "2023-12-31", view.Dates.PeriodEnd)
		assert.Equal(t, "2022-01-01", view.Dates.PriorYearStart)
		assert.Equal(t, "2022-12-31", view.Dates.PriorYearEnd)
	})

	t.Run("handles declarant properly", func(t *testing.T) {
		req := AccountsRequest{
			Period: Period{
				End: "2023-12-31",
			},
			Declarant: &Declarant{
				Name:   "John Doe",
				Status: "Director",
			},
		}

		view, err := BuildAccountsView(req)
		require.NoError(t, err)

		assert.Equal(t, "John Doe", view.DirectorName)
		assert.Equal(t, "Director", view.DirectorStatus)
	})

	t.Run("handles approval date fallback", func(t *testing.T) {
		req := AccountsRequest{
			Period: Period{
				End: "2023-12-31",
			},
		}

		view, err := BuildAccountsView(req)
		require.NoError(t, err)

		// Falls back to period end formatted in english
		assert.Equal(t, "31 December 2023", view.ApprovalDate)
	})

	t.Run("handles explicit approval date formatting", func(t *testing.T) {
		req := AccountsRequest{
			Period: Period{
				End: "2023-12-31",
			},
			ApprovalDate: "2024-03-15",
		}

		view, err := BuildAccountsView(req)
		require.NoError(t, err)

		assert.Equal(t, "15 March 2024", view.ApprovalDate)
	})

	t.Run("computes financials views accurately", func(t *testing.T) {
		req := AccountsRequest{
			Period: Period{
				End: "2023-12-31",
			},
			Financials: &Financials{
				AverageEmployees: ptrInt(5),
				ProfitAndLoss: &ProfitAndLoss{
					Turnover:               ptrFloat64(1000.0),
					OtherIncome:            ptrFloat64(100.0),
					StaffCosts:             ptrFloat64(300.0),
					OtherOperatingExpenses: ptrFloat64(200.0),
					TaxCharge:              ptrFloat64(100.0),
				},
				BalanceSheet: &BalanceSheet{
					FixedAssets:            ptrFloat64(5000.0),
					CurrentAssets:          ptrFloat64(2000.0),
					CreditorsWithinOneYear: ptrFloat64(500.0),
					PriorYear: &PriorYear{
						Turnover:               ptrFloat64(800.0),
						OtherIncome:            ptrFloat64(50.0),
						StaffCosts:             ptrFloat64(200.0),
						OtherOperatingExpenses: ptrFloat64(100.0),
						TaxCharge:              ptrFloat64(50.0),
						FixedAssets:            ptrFloat64(4000.0),
						CurrentAssets:          ptrFloat64(1500.0),
						CreditorsWithinOneYear: ptrFloat64(400.0),
					},
				},
			},
		}

		view, err := BuildAccountsView(req)
		require.NoError(t, err)

		// P&L Checks
		assert.Equal(t, 1000.0, view.PL.Turnover)
		assert.Equal(t, 500.0, view.PL.ProfitForPeriod) // 1000+100-300-200-100 = 500

		// P&L Prior Checks
		assert.Equal(t, 800.0, view.PLPrior.Turnover)
		assert.Equal(t, 500.0, view.PLPrior.ProfitForPeriod) // 800+50-200-100-50 = 500

		// Balance Sheet Checks
		assert.Equal(t, 5000.0, view.BS.FixedAssets)
		assert.Equal(t, 1500.0, view.BS.NetCurrentAssets) // 2000 - 500 = 1500
		assert.Equal(t, 6500.0, view.BS.TotalNetAssets)   // 5000 + 1500 = 6500
		assert.Equal(t, 6500.0, view.BS.TotalEquity)

		// Balance Sheet Prior Checks
		assert.Equal(t, 4000.0, view.BSPrior.FixedAssets)
		assert.Equal(t, 1100.0, view.BSPrior.NetCurrentAssets) // 1500 - 400 = 1100
		assert.Equal(t, 5100.0, view.BSPrior.TotalNetAssets)   // 4000 + 1100 = 5100
		assert.Equal(t, 5100.0, view.BSPrior.TotalEquity)

		assert.Equal(t, 5, view.AverageEmployees)
	})

	t.Run("computes explicit profit for prior year", func(t *testing.T) {
		req := AccountsRequest{
			Period: Period{
				End: "2023-12-31",
			},
			Financials: &Financials{
				BalanceSheet: &BalanceSheet{
					PriorYear: &PriorYear{
						ProfitForPeriod: ptrFloat64(999.0), // Explicitly provided
					},
				},
			},
		}

		view, err := BuildAccountsView(req)
		require.NoError(t, err)

		assert.Equal(t, 999.0, view.PLPrior.ProfitForPeriod)
	})

	t.Run("computes computations view correctly", func(t *testing.T) {
		req := AccountsRequest{
			Period: Period{
				End: "2023-12-31",
			},
			Financials: &Financials{
				ProfitAndLoss: &ProfitAndLoss{
					Turnover:               ptrFloat64(5000.0),
					CostOfSales:            ptrFloat64(1000.0),
					OtherIncome:            ptrFloat64(100.0),
					StaffCosts:             ptrFloat64(200.0),
					OtherOperatingExpenses: ptrFloat64(500.0),
					TaxCharge:              ptrFloat64(100.0),
				},
				Expenses: &ComputationsExpenses{
					DirectorsPension:      ptrFloat64(10.0),
					DirectorsRemuneration: ptrFloat64(30.0),
					BankCharges:           ptrFloat64(50.0),
					Insurance:             ptrFloat64(15.0),
					TravelSubsistence:     ptrFloat64(20.0),
					AdminExpenses:         ptrFloat64(40.0),
					SundryExpenses:        ptrFloat64(25.0),
				},
				TaxAdjustments: &TaxAdjustments{
					DepreciationAddback:  ptrFloat64(150.0),
					CapitalAllowances:    ptrFloat64(300.0),
					DisallowableExpenses: ptrFloat64(20.0),
					OtherAdditions:       ptrFloat64(200.0),
					OtherDeductions:      ptrFloat64(30.0),
				},
				Losses: &Losses{
					BroughtForward: ptrFloat64(100.0),
				},
			},
		}

		view, err := BuildAccountsView(req)
		require.NoError(t, err)

		// Base Checks
		assert.Equal(t, 4000.0, view.Comp.GrossProfit)
		assert.Equal(t, 100.0, view.Comp.InterestReceived)

		// ComputationsExpenses Total Check
		assert.Equal(t, 190.0, view.Comp.TotalExpenses) // 10+30+50+15+20+40+25 = 190

		// Adjustments Checks
		assert.Equal(t, 3400.0, view.Comp.ProfitBeforeTax)
		assert.Equal(t, 3340.0, view.Comp.AdjustedTradingProfit)

		// Figures Transferred Checks
		assert.Equal(t, 3340.0, view.Comp.NetTradingProfits)
		assert.Equal(t, 100.0, view.Comp.ProfitsFromNonTradingLoan)
		assert.Equal(t, 3440.0, view.Comp.ProfitsBeforeOtherDeductions)
		assert.Equal(t, 3340.0, view.Comp.TotalProfitsChargeable)
	})

	t.Run("handles defaults for activities and off-balance sheet", func(t *testing.T) {
		req := AccountsRequest{
			Period: Period{
				End: "2023-12-31",
			},
		}

		view, err := BuildAccountsView(req)
		require.NoError(t, err)

		assert.Equal(t, "No description of principal activity", view.PrincipalActivities)
		assert.Equal(t, "No", view.OffBalanceSheetDisclosure)
	})

	t.Run("handles explicit principal activities", func(t *testing.T) {
		req := AccountsRequest{
			Period: Period{
				End: "2023-12-31",
			},
			PrincipalActivities: "Software development",
		}

		view, err := BuildAccountsView(req)
		require.NoError(t, err)

		assert.Equal(t, "Software development", view.PrincipalActivities)
	})
}

func TestDateHelpers(t *testing.T) {
	tm := time.Date(2023, 5, 4, 12, 0, 0, 0, time.UTC)

	assert.Equal(t, "4.5.23", shortDate(tm))
	assert.Equal(t, "4 May 2023", longDateEN(tm))
}
