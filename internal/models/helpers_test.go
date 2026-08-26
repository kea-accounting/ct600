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

func ptrBool(b bool) *bool {
	return &b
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
		// Detail expense boxes take precedence over the summary captions.
		assert.Equal(t, 3910.0, view.Comp.ProfitBeforeTax) // 5000 + 100 - 1000 - 190
		assert.Equal(t, 3850.0, view.Comp.AdjustedTradingProfit)

		// Figures Transferred Checks
		assert.Equal(t, 3850.0, view.Comp.NetTradingProfits)
		assert.Equal(t, 100.0, view.Comp.ProfitsFromNonTradingLoan)
		assert.Equal(t, 3950.0, view.Comp.ProfitsBeforeOtherDeductions)
		assert.Equal(t, 3850.0, view.Comp.TotalProfitsChargeable)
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
	t.Run("derives interest and dividends from income breakdown", func(t *testing.T) {
		req := AccountsRequest{
			Period: Period{End: "2023-12-31"},
			Financials: &Financials{
				ProfitAndLoss: &ProfitAndLoss{
					Turnover:               ptrFloat64(5000.0),
					CostOfSales:            ptrFloat64(1000.0),
					OtherIncome:            ptrFloat64(999.0), // must be overridden by breakdown
					StaffCosts:             ptrFloat64(200.0),
					OtherOperatingExpenses: ptrFloat64(500.0),
					TaxCharge:              ptrFloat64(100.0),
				},
				IncomeBreakdown: &IncomeBreakdown{
					BankBuildingSocietyInterest: ptrFloat64(250.0),
					OtherInterestReceived:       ptrFloat64(75.0),
					UKDividendsReceived:         ptrFloat64(120.0),
				},
			},
		}

		view, err := BuildAccountsView(req)
		require.NoError(t, err)

		assert.Equal(t, 325.0, view.Comp.InterestReceived) // 250 + 75
		assert.Equal(t, 75.0, view.Comp.OtherInterestReceived)
		assert.Equal(t, 120.0, view.Comp.DividendsReceived)
		assert.Equal(t, 325.0, view.Comp.ProfitsFromNonTradingLoan)
	})

	t.Run("falls back to P&L other income without breakdown", func(t *testing.T) {
		req := AccountsRequest{
			Period: Period{End: "2023-12-31"},
			Financials: &Financials{
				ProfitAndLoss: &ProfitAndLoss{
					Turnover:               ptrFloat64(5000.0),
					CostOfSales:            ptrFloat64(1000.0),
					OtherIncome:            ptrFloat64(150.0),
					StaffCosts:             ptrFloat64(200.0),
					OtherOperatingExpenses: ptrFloat64(500.0),
					TaxCharge:              ptrFloat64(100.0),
				},
			},
		}

		view, err := BuildAccountsView(req)
		require.NoError(t, err)

		assert.Equal(t, 150.0, view.Comp.InterestReceived)
	})

	t.Run("accounts other income sums breakdown when not entered directly", func(t *testing.T) {
		req := AccountsRequest{
			Period: Period{End: "2023-12-31"},
			Financials: &Financials{
				ProfitAndLoss: &ProfitAndLoss{
					Turnover:               ptrFloat64(5000.0),
					CostOfSales:            ptrFloat64(1000.0),
					StaffCosts:             ptrFloat64(200.0),
					OtherOperatingExpenses: ptrFloat64(500.0),
					TaxCharge:              ptrFloat64(100.0),
				},
				IncomeBreakdown: &IncomeBreakdown{
					BankBuildingSocietyInterest: ptrFloat64(250.0),
					UKDividendsReceived:         ptrFloat64(120.0),
					SundryOtherIncome:           ptrFloat64(30.0),
				},
			},
		}

		view, err := BuildAccountsView(req)
		require.NoError(t, err)

		assert.Equal(t, 400.0, view.PL.OtherIncome)        // 250 + 120 + 30
		assert.Equal(t, 3700.0, view.Comp.ProfitBeforeTax) // 5000 + 400 - 1000 - 200 - 500
	})

	t.Run("carries income breakdown into CT600 boxes when unset", func(t *testing.T) {
		ct := &CT600Data{}
		fin := &Financials{IncomeBreakdown: &IncomeBreakdown{
			BankBuildingSocietyInterest:       ptrFloat64(10.0),
			AnnualPaymentsNotOtherwiseCharged: ptrFloat64(20.0),
			OverseasDividendsNonExempt:        ptrFloat64(30.0),
			UKPropertyBusinessIncome:          ptrFloat64(40.0),
			UKDividendsReceived:               ptrFloat64(50.0),
		}}

		applyIncomeBreakdown(fin, ct)

		require.NotNil(t, ct.Income)
		require.NotNil(t, ct.Income.AnnualPaymentsNotOtherwiseCharged)
		assert.Equal(t, 20.0, *ct.Income.AnnualPaymentsNotOtherwiseCharged)
		require.NotNil(t, ct.Income.NonExemptDividendsFromNonUKResident)
		assert.Equal(t, 30.0, *ct.Income.NonExemptDividendsFromNonUKResident)
		require.NotNil(t, ct.ExtraFields.IncomeFromAPropertyBusiness)
		assert.Equal(t, 40.0, *ct.ExtraFields.IncomeFromAPropertyBusiness)
		require.NotNil(t, ct.Indicators.FrankedInvestmentIncome)
		assert.Equal(t, 50.0, *ct.Indicators.FrankedInvestmentIncome)
	})

	t.Run("does not overwrite directly entered CT600 boxes", func(t *testing.T) {
		direct := 777.0
		ct := &CT600Data{
			Income: &Income{
				AnnualPaymentsNotOtherwiseCharged: &direct,
			},
			ExtraFields: &ExtraFields{
				IncomeFromAPropertyBusiness: &direct,
			},
		}
		fin := &Financials{IncomeBreakdown: &IncomeBreakdown{
			AnnualPaymentsNotOtherwiseCharged: ptrFloat64(20.0),
			UKPropertyBusinessIncome:          ptrFloat64(40.0),
		}}

		applyIncomeBreakdown(fin, ct)

		require.NotNil(t, ct.Income.AnnualPaymentsNotOtherwiseCharged)
		assert.Equal(t, 777.0, *ct.Income.AnnualPaymentsNotOtherwiseCharged)
		require.NotNil(t, ct.ExtraFields.IncomeFromAPropertyBusiness)
		assert.Equal(t, 777.0, *ct.ExtraFields.IncomeFromAPropertyBusiness)
	})

	t.Run("syncs UI fields into ExtraFields twins", func(t *testing.T) {
		groupCompanies := 2
		ct := &CT600Data{
			Indicators: &Indicators{
				NumberOf51PercentGroupCompanies: &groupCompanies,
				ClaimMadeByLargeCompany:         ptrBool(true),
			},
			ReliefsAndDeductions: &ReliefsAndDeductions{
				UnderlyingRateReliefClaim: ptrBool(true),
			},
		}
		fin := &Financials{IncomeBreakdown: &IncomeBreakdown{}}

		applyIncomeBreakdown(fin, ct)

		require.NotNil(t, ct.ExtraFields.NumberOf51GroupCompanies)
		assert.Equal(t, 2.0, *ct.ExtraFields.NumberOf51GroupCompanies)
		require.NotNil(t, ct.ExtraFields.PutAnXInBox655IfTheClaimIsMadeByALargeCompany)
		assert.True(t, *ct.ExtraFields.PutAnXInBox655IfTheClaimIsMadeByALargeCompany)
		require.NotNil(t, ct.ExtraFields.PutAnXInBox455IfBox450IncludesAnUnderlyingRateReliefClaim)
		assert.True(t, *ct.ExtraFields.PutAnXInBox455IfBox450IncludesAnUnderlyingRateReliefClaim)
	})

	t.Run("expense detail takes precedence over P&L summary captions", func(t *testing.T) {
		// Tall Street Limited, period ended 30 Nov 2025: the statutory accounts
		// state Other charges of £1,521 while the five detail lines sum to
		// £1,522. HMRC rebuilds profit before tax from the detail boxes, so the
		// computation must too (106,329, not 106,330).
		req := AccountsRequest{
			Period: Period{Start: "2024-12-01", End: "2025-11-30"},
			Financials: &Financials{
				ProfitAndLoss: &ProfitAndLoss{
					Turnover:               ptrFloat64(135506.0),
					CostOfSales:            ptrFloat64(0.0),
					StaffCosts:             ptrFloat64(30909.0),
					OtherOperatingExpenses: ptrFloat64(1521.0),
					OtherIncome:            ptrFloat64(3254.0),
				},
				Expenses: &ComputationsExpenses{
					DirectorsPension:      ptrFloat64(22799.0),
					DirectorsRemuneration: ptrFloat64(8110.0),
					BankCharges:           ptrFloat64(318.0),
					Insurance:             ptrFloat64(217.0),
					TravelSubsistence:     ptrFloat64(63.0),
					AdminExpenses:         ptrFloat64(443.0),
					SundryExpenses:        ptrFloat64(481.0),
				},
			},
		}

		view, err := BuildAccountsView(req)
		require.NoError(t, err)

		assert.Equal(t, 106329.0, view.Comp.ProfitBeforeTax) // 135506 + 3254 - 32431
		assert.Equal(t, 32431.0, view.Comp.TotalExpenses)
	})

	t.Run("P&L summary fields still drive profit when no expense detail", func(t *testing.T) {
		req := AccountsRequest{
			Period: Period{Start: "2024-12-01", End: "2025-11-30"},
			Financials: &Financials{
				ProfitAndLoss: &ProfitAndLoss{
					Turnover:               ptrFloat64(135506.0),
					StaffCosts:             ptrFloat64(30909.0),
					OtherOperatingExpenses: ptrFloat64(1521.0),
					OtherIncome:            ptrFloat64(3254.0),
				},
			},
		}

		view, err := BuildAccountsView(req)
		require.NoError(t, err)

		assert.Equal(t, 106330.0, view.Comp.ProfitBeforeTax)
	})
}

func TestDateHelpers(t *testing.T) {
	tm := time.Date(2023, 5, 4, 12, 0, 0, 0, time.UTC)

	assert.Equal(t, "4.5.23", shortDate(tm))
	assert.Equal(t, "4 May 2023", longDateEN(tm))
}
