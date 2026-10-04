package models

import (
	"fmt"
	"math"
	"time"
)

func derefFloat(f *float64) float64 {
	if f == nil {
		return 0
	}
	return *f
}

func derefInt(i *int) int {
	if i == nil {
		return 0
	}
	return *i
}

// applyIncomeBreakdown carries financials.income_breakdown values into the
// CT600 boxes they feed (only when the user has not set those boxes directly)
// and syncs UI-facing CT600 fields into their ExtraFields twins that the
// rendered form actually reads. Mutates ct in place; safe on nil arguments.
func applyIncomeBreakdown(fin *Financials, ct *CT600Data) {
	if fin == nil || fin.IncomeBreakdown == nil {
		return
	}
	ib := fin.IncomeBreakdown

	if ct == nil {
		ct = &CT600Data{}
	}
	if ct.ExtraFields == nil {
		ct.ExtraFields = &ExtraFields{}
	}

	// ExtraFields twins: the rendered form reads these, not the section fields.
	if ct.Indicators != nil && ct.Indicators.NumberOf51PercentGroupCompanies != nil &&
		ct.ExtraFields.NumberOf51GroupCompanies == nil {
		v := float64(*ct.Indicators.NumberOf51PercentGroupCompanies)
		ct.ExtraFields.NumberOf51GroupCompanies = &v
	}
	if ct.ReliefsAndDeductions != nil && ct.ReliefsAndDeductions.UnderlyingRateReliefClaim != nil &&
		ct.ExtraFields.PutAnXInBox455IfBox450IncludesAnUnderlyingRateReliefClaim == nil {
		v := *ct.ReliefsAndDeductions.UnderlyingRateReliefClaim
		ct.ExtraFields.PutAnXInBox455IfBox450IncludesAnUnderlyingRateReliefClaim = &v
	}
	if ct.Indicators != nil && ct.Indicators.ClaimMadeByLargeCompany != nil &&
		ct.ExtraFields.PutAnXInBox655IfTheClaimIsMadeByALargeCompany == nil {
		v := *ct.Indicators.ClaimMadeByLargeCompany
		ct.ExtraFields.PutAnXInBox655IfTheClaimIsMadeByALargeCompany = &v
	}

	// Breakdown lines → CT600 income boxes when not entered directly.
	if ib.AnnualPaymentsNotOtherwiseCharged != nil {
		if ct.Income == nil {
			ct.Income = &Income{}
		}
		if ct.Income.AnnualPaymentsNotOtherwiseCharged == nil {
			v := *ib.AnnualPaymentsNotOtherwiseCharged
			ct.Income.AnnualPaymentsNotOtherwiseCharged = &v
		}
	}
	if ib.OverseasDividendsNonExempt != nil {
		if ct.Income == nil {
			ct.Income = &Income{}
		}
		if ct.Income.NonExemptDividendsFromNonUKResident == nil {
			v := *ib.OverseasDividendsNonExempt
			ct.Income.NonExemptDividendsFromNonUKResident = &v
		}
	}
	if ib.UKPropertyBusinessIncome != nil && ct.ExtraFields.IncomeFromAPropertyBusiness == nil {
		v := *ib.UKPropertyBusinessIncome
		ct.ExtraFields.IncomeFromAPropertyBusiness = &v
	}
	if ib.UKDividendsReceived != nil {
		if ct.Indicators == nil {
			ct.Indicators = &Indicators{}
		}
		if ct.Indicators.FrankedInvestmentIncome == nil {
			v := *ib.UKDividendsReceived
			ct.Indicators.FrankedInvestmentIncome = &v
		}
	}
}

// BuildAccountsView constructs the presentation model for the accounts
// template from an AccountsRequest.  Date variants are derived from the
// ISO-8601 period strings; financial totals are computed from the submitted
// Financials and Computations fields.
func BuildAccountsView(req AccountsRequest) (AccountsView, error) {
	// ----------------------------------------------------------------
	// Parse period dates
	// ----------------------------------------------------------------
	periodEnd, err := time.Parse("2006-01-02", req.Period.End)
	if err != nil {
		return AccountsView{}, fmt.Errorf("invalid period.end %q: %w", req.Period.End, err)
	}

	var periodStart time.Time
	if req.Period.Start != "" {
		periodStart, err = time.Parse("2006-01-02", req.Period.Start)
		if err != nil {
			return AccountsView{}, fmt.Errorf("invalid period.start %q: %w", req.Period.Start, err)
		}
	} else {
		// Default to exactly one year before the period end
		periodStart = periodEnd.AddDate(-1, 0, 1)
	}

	priorEnd := periodEnd.AddDate(-1, 0, 0)
	priorStart := periodStart.AddDate(-1, 0, 0)

	dates := AccountsDateFields{
		PeriodStart:    periodStart.Format("2006-01-02"),
		PeriodEnd:      periodEnd.Format("2006-01-02"),
		PriorYearStart: priorStart.Format("2006-01-02"),
		PriorYearEnd:   priorEnd.Format("2006-01-02"),

		PeriodStartShort: shortDate(periodStart),
		PeriodEndShort:   shortDate(periodEnd),

		PeriodStartLong: periodStart.Format("02 January 2006"),
		PeriodEndLong:   periodEnd.Format("02 January 2006"),
		PeriodEndEN:     longDateEN(periodEnd),

		PeriodStartSlash: periodStart.Format("02/01/2006"),
		PeriodEndSlash:   periodEnd.Format("02/01/2006"),

		PeriodStartCT600: periodStart.Format("02012006"),
		PeriodEndCT600:   periodEnd.Format("02012006"),

		CurrentYear: fmt.Sprintf("%d", periodEnd.Year()),
		PriorYear:   fmt.Sprintf("%d", priorEnd.Year()),
	}

	// ----------------------------------------------------------------
	// Director / declarant
	// ----------------------------------------------------------------
	directorName := ""
	directorStatus := ""
	declarationDate := ""
	if req.Declarant != nil {
		directorName = req.Declarant.Name
		directorStatus = req.Declarant.Status
		declarationDate = req.Declarant.Date
	}

	// ----------------------------------------------------------------
	// Approval date
	// ----------------------------------------------------------------
	approvalDate := req.ApprovalDate
	if approvalDate == "" {
		// Default to the period-end date as a safe fallback
		approvalDate = longDateEN(periodEnd)
	} else {
		// Try to parse and reformat to a human-readable form
		if t, parseErr := time.Parse("2006-01-02", approvalDate); parseErr == nil {
			// BuildAccountsView constructs the presentation model for the accounts
			// template from an AccountsRequest.  Date variants are derived from the
			// ISO-8601 period strings; financial totals are computed from the submitted
			// Financials and Computations fields.
			approvalDate = longDateEN(t)
		}
	}

	// ----------------------------------------------------------------
	// P&L views
	// ----------------------------------------------------------------
	pl := PLView{}
	plPrior := PLView{}

	if req.Financials != nil && req.Financials.ProfitAndLoss != nil {
		p := req.Financials.ProfitAndLoss
		pl.Turnover = derefFloat(p.Turnover)
		// Accounts "Other income" mirrors the income breakdown sum so the
		// two views cannot disagree — there is no separate input for it.
		pl.OtherIncome = incomeBreakdownTotal(req.Financials.IncomeBreakdown)
		pl.StaffCosts = derefFloat(p.StaffCosts)
		// Accounts "Other charges" is the sum of the explicit expense
		// breakdown boxes — there is no separate input for it.
		if e := req.Financials.Expenses; e != nil {
			pl.OtherOperatingExpenses = derefFloat(e.BankCharges) + derefFloat(e.Insurance) +
				derefFloat(e.TravelSubsistence) + derefFloat(e.AdminExpenses) +
				derefFloat(e.SundryExpenses)
		}
		pl.TaxCharge = derefFloat(p.TaxCharge)
		pl.ProfitForPeriod = pl.Turnover + pl.OtherIncome - pl.StaffCosts - pl.OtherOperatingExpenses - pl.TaxCharge
	}

	if req.Financials != nil && req.Financials.BalanceSheet != nil && req.Financials.BalanceSheet.PriorYear != nil {
		py := req.Financials.BalanceSheet.PriorYear
		plPrior.Turnover = derefFloat(py.Turnover)
		plPrior.OtherIncome = derefFloat(py.OtherIncome)
		plPrior.StaffCosts = derefFloat(py.StaffCosts)
		plPrior.OtherOperatingExpenses = derefFloat(py.OtherOperatingExpenses)
		plPrior.TaxCharge = derefFloat(py.TaxCharge)
		if py.ProfitForPeriod != nil {
			plPrior.ProfitForPeriod = derefFloat(py.ProfitForPeriod)
		} else {
			plPrior.ProfitForPeriod = plPrior.Turnover + plPrior.OtherIncome - plPrior.StaffCosts - plPrior.OtherOperatingExpenses - plPrior.TaxCharge
		}
	}

	// ----------------------------------------------------------------
	// Balance sheet views
	// ----------------------------------------------------------------
	bs := BSView{}
	bsPrior := BSView{}

	if req.Financials != nil && req.Financials.BalanceSheet != nil {
		b := req.Financials.BalanceSheet
		bs.FixedAssets = derefFloat(b.FixedAssets)
		bs.CurrentAssets = derefFloat(b.CurrentAssets)
		bs.CreditorsWithinOneYear = derefFloat(b.CreditorsWithinOneYear)
		bs.NetCurrentAssets = bs.CurrentAssets - bs.CreditorsWithinOneYear
		bs.TotalNetAssets = bs.FixedAssets + bs.NetCurrentAssets
		bs.TotalEquity = bs.TotalNetAssets

		if b.PriorYear != nil {
			py := b.PriorYear
			bsPrior.FixedAssets = derefFloat(py.FixedAssets)
			bsPrior.CurrentAssets = derefFloat(py.CurrentAssets)
			bsPrior.CreditorsWithinOneYear = derefFloat(py.CreditorsWithinOneYear)
			bsPrior.NetCurrentAssets = bsPrior.CurrentAssets - bsPrior.CreditorsWithinOneYear
			bsPrior.TotalNetAssets = bsPrior.FixedAssets + bsPrior.NetCurrentAssets
			bsPrior.TotalEquity = bsPrior.TotalNetAssets
		}
	}

	// ----------------------------------------------------------------
	// Average employees
	// ----------------------------------------------------------------
	avgEmployees := 0
	if req.Financials != nil && req.Financials.AverageEmployees != nil {
		avgEmployees = derefInt(req.Financials.AverageEmployees)
	}

	// ----------------------------------------------------------------
	// Income breakdown → CT600 boxes and ExtraFields twins
	// ----------------------------------------------------------------
	applyIncomeBreakdown(req.Financials, req.CT600)

	// ----------------------------------------------------------------
	// Computations view (always derived from Financials)
	// ----------------------------------------------------------------
	comp := calculateComputationsView(req.Financials, req.CT600)

	// ----------------------------------------------------------------
	// Principal activities default
	// ----------------------------------------------------------------
	principalActivities := req.PrincipalActivities
	if principalActivities == "" {
		principalActivities = "No description of principal activity"
	}

	// ----------------------------------------------------------------
	// Off-balance-sheet disclosure default
	// ----------------------------------------------------------------
	offBS := "No"

	// The computation taxonomy is chosen by the accounting period end date:
	// HMRC accepts a version only for periods ending within its window.
	tax := ComputationTaxonomyFor(dates.PeriodEnd)

	return AccountsView{
		CompanyName:   req.CompanyName,
		CompanyNumber: req.CompanyNumber,
		UTR:           req.UTR,

		ApprovalDate: approvalDate,

		Address: req.Address,

		PrincipalActivities: principalActivities,
		IsDormant:           req.IsDormant,
		IsPartnerInFirm:     req.IsPartnerInFirm,

		DirectorName:    directorName,
		DirectorStatus:  directorStatus,
		DeclarationDate: declarationDate,

		Dates: dates,

		CompTaxonomyNamespace:  tax.Namespace,
		CompTaxonomyEntryPoint: tax.EntryPoint,

		PL:      pl,
		PLPrior: plPrior,
		BS:      bs,
		BSPrior: bsPrior,

		AverageEmployees: avgEmployees,

		OffBalanceSheetDisclosure: offBS,

		Comp:      comp,
		CT600:     req.CT600,
		IncludePL: req.IncludePL,
		ProductID: req.ProductID,
	}, nil
}

// incomeBreakdownTotal sums every line of the income breakdown; it is the
// accounts "Other income" figure whenever that field is not entered directly.
func incomeBreakdownTotal(ib *IncomeBreakdown) float64 {
	if ib == nil {
		return 0
	}
	return derefFloat(ib.BankBuildingSocietyInterest) +
		derefFloat(ib.OtherInterestReceived) +
		derefFloat(ib.UKDividendsReceived) +
		derefFloat(ib.OverseasDividendsNonExempt) +
		derefFloat(ib.AnnualPaymentsNotOtherwiseCharged) +
		derefFloat(ib.UKPropertyBusinessIncome) +
		derefFloat(ib.SundryOtherIncome)
}

func calculateComputationsView(fin *Financials, ct600 *CT600Data) ComputationsView {
	comp := ComputationsView{}
	if fin == nil {
		return comp
	}

	// Expense detail boxes: when present they take precedence over the P&L
	// summary captions. HMRC rebuilds profit before tax from these boxes, so
	// the computation must be derived from the same figures to reconcile.
	var staffDetail, otherDetail *float64
	if fin.Expenses != nil {
		e := fin.Expenses
		comp.DirectorsPension = derefFloat(e.DirectorsPension)
		comp.DirectorsRemuneration = derefFloat(e.DirectorsRemuneration)
		comp.BankCharges = derefFloat(e.BankCharges)
		comp.Insurance = derefFloat(e.Insurance)
		comp.TravelSubsistence = derefFloat(e.TravelSubsistence)
		comp.AdminExpenses = derefFloat(e.AdminExpenses)
		comp.SundryExpenses = derefFloat(e.SundryExpenses)

		if e.DirectorsPension != nil || e.DirectorsRemuneration != nil {
			s := comp.DirectorsPension + comp.DirectorsRemuneration
			staffDetail = &s
		}
		if e.BankCharges != nil || e.Insurance != nil || e.TravelSubsistence != nil ||
			e.AdminExpenses != nil || e.SundryExpenses != nil {
			o := comp.BankCharges + comp.Insurance + comp.TravelSubsistence +
				comp.AdminExpenses + comp.SundryExpenses
			otherDetail = &o
		}
	}

	if fin.ProfitAndLoss != nil {
		pl := fin.ProfitAndLoss
		turnover := derefFloat(pl.Turnover)
		costOfSales := derefFloat(pl.CostOfSales)
		// Other income is always the income-breakdown sum; there is no
		// separate input for it any more.
		otherIncome := incomeBreakdownTotal(fin.IncomeBreakdown)
		// Staff costs: expense detail wins when present, summary otherwise.
		staffCosts := derefFloat(pl.StaffCosts)
		if staffDetail != nil {
			staffCosts = *staffDetail
		}
		// There is no separate "other operating expenses" input any more;
		// the figure is always the expense-detail sum (0 when absent).
		otherOperatingExpenses := 0.0
		if otherDetail != nil {
			otherOperatingExpenses = *otherDetail
		}

		comp.GrossProfit = turnover - costOfSales
		comp.InterestReceived = otherIncome
		comp.ProfitBeforeTax = turnover + otherIncome - costOfSales - staffCosts - otherOperatingExpenses

	}
	if fin.IncomeBreakdown != nil {
		ib := fin.IncomeBreakdown
		if ib.BankBuildingSocietyInterest != nil || ib.OtherInterestReceived != nil {
			comp.InterestReceived = derefFloat(ib.BankBuildingSocietyInterest) + derefFloat(ib.OtherInterestReceived)
			comp.OtherInterestReceived = derefFloat(ib.OtherInterestReceived)
		}
		comp.DividendsReceived = derefFloat(ib.UKDividendsReceived)
	}

	if fin.TaxAdjustments != nil {
		ta := fin.TaxAdjustments
		comp.LossOnSaleOfFixedAssets = derefFloat(ta.OtherAdditions)
		comp.NetCapitalAllowances = derefFloat(ta.CapitalAllowances)
		comp.NonTradeInterestReceived = comp.InterestReceived

		comp.AdjustedTradingProfit = comp.ProfitBeforeTax +
			derefFloat(ta.DepreciationAddback) +
			derefFloat(ta.DisallowableExpenses) +
			derefFloat(ta.OtherAdditions) -
			derefFloat(ta.OtherDeductions) -
			comp.NonTradeInterestReceived -
			comp.NetCapitalAllowances
	} else {
		comp.NonTradeInterestReceived = comp.InterestReceived
		comp.AdjustedTradingProfit = comp.ProfitBeforeTax - comp.NonTradeInterestReceived
	}

	comp.TotalExpenses = comp.DirectorsPension + comp.DirectorsRemuneration +
		comp.BankCharges + comp.Insurance + comp.TravelSubsistence +
		comp.AdminExpenses + comp.SundryExpenses

	// Every box below is a whole-pound box: HMRC's schema requires the pattern
	// `.*\.00` and its arithmetic rules compare the reported values, not the
	// underlying pence. So each box is derived from its already-truncated
	// parents. Computing them from raw floats instead lets rounding drift a
	// pound per level, and the reported boxes then fail to reconcile.
	//
	// Trading losses brought forward belong in box 160, which HMRC nets off
	// inside box 165. They used to be subtracted from box 315 directly, where
	// no box reported them, leaving the return irreconcilable. Reporting them
	// in 160 keeps the same reduction in the tax base while making
	// [165] = [155] - [160] hold.
	comp.NetTradingProfits = whole(comp.AdjustedTradingProfit)                                    // 155
	comp.TradingLossesBroughtForward = whole(tradingLossesBroughtForward(fin))                    // 160
	comp.NetTradingProfitsAfterLosses = comp.NetTradingProfits - comp.TradingLossesBroughtForward // 165
	comp.ProfitsFromNonTradingLoan = whole(comp.InterestReceived)                                 // 170

	// Box 235 is the sum of every income box net of the losses brought forward
	// against it: [165] + [170] + [175] + [180] + [185] + [190] + [195] + [200]
	// + [205] + [220] - ([225] + [230]). Boxes 225 and 230 used to be reported
	// without being deducted here, so they neither reduced the tax base nor
	// reconciled, and HMRC rejects the return on rule F014.1.
	comp.OtherIncomeBoxes = whole(otherIncomeBoxes(ct600))                                         // 175-205
	comp.NetChargeableGains = grossChargeableGains(ct600) - allowableChargeableLosses(ct600)       // 220
	comp.LossesBroughtForwardAgainstInvestmentIncome = whole(lossesAgainstInvestmentIncome(ct600)) // 225
	comp.NonTradeDeficitsBroughtForward = whole(nonTradeDeficitsBroughtForward(ct600))             // 230
	comp.ProfitsBeforeOtherDeductions = comp.NetTradingProfitsAfterLosses + comp.ProfitsFromNonTradingLoan +
		comp.OtherIncomeBoxes + comp.NetChargeableGains -
		(comp.LossesBroughtForwardAgainstInvestmentIncome + comp.NonTradeDeficitsBroughtForward) // 235

	// [295] is always the sum of boxes 240 to 290. It used to accept an
	// override, which let a caller report a total the individual boxes did not
	// support; HMRC rejects that on rule F021.0.
	box295 := 0.0
	if ct600 != nil {
		box295 = sumDeductionBoxes(ct600.DeductionsAndReliefs)
	}
	qualifyingDonations := 0.0
	groupRelief := 0.0
	groupReliefCarriedForward := 0.0
	if ct600 != nil && ct600.DeductionsAndReliefs != nil {
		qualifyingDonations = whole(derefFloat(ct600.DeductionsAndReliefs.QualifyingDonations))
		groupRelief = whole(derefFloat(ct600.DeductionsAndReliefs.GroupRelief))
		groupReliefCarriedForward = whole(derefFloat(ct600.DeductionsAndReliefs.GroupReliefForCarriedForwardLosses))
	}

	comp.TotalOfDeductionsAndReliefs = whole(box295)                                                                           // 295
	comp.QualifyingDonations = qualifyingDonations                                                                             // 305
	comp.ProfitsBeforeQualifyingDonationsAndGroupRelief = comp.ProfitsBeforeOtherDeductions - comp.TotalOfDeductionsAndReliefs // 300
	comp.TotalProfitsChargeable = comp.ProfitsBeforeQualifyingDonationsAndGroupRelief -
		qualifyingDonations - groupRelief - groupReliefCarriedForward // 315
	if comp.TotalProfitsChargeable < 0 {
		comp.TotalProfitsChargeable = 0
	}
	return comp
}

// whole drops pence the way the CT600 form and HMRCWholePound both do. The box
// arithmetic has to run on these truncated values, because HMRC compares the
// figures the return actually reports rather than the underlying pence.
func whole(v float64) float64 {
	return math.Trunc(v)
}

// sumDeductionBoxes totals boxes 240 to 290, which HMRC requires to add up to
// the figure reported in box 295.
func sumDeductionBoxes(d *DeductionsAndReliefs) float64 {
	if d == nil {
		return 0.0
	}
	return derefFloat(d.LossesOnUnquotedShares) +
		derefFloat(d.ManagementExpenses) +
		derefFloat(d.CapitalAllowancesForManagement) +
		derefFloat(d.NonTradeDeficitsForThisPeriod) +
		derefFloat(d.CarriedForwardNonTradeDeficits) +
		derefFloat(d.NonTradingLossesOnIntangibleFixedAssets) +
		derefFloat(d.TradingLossesOfThisOrLaterPeriod) +
		derefFloat(d.TradingLossesCarriedForward) +
		derefFloat(d.NonTradeCapitalAllowances)
}

// tradingLossesBroughtForward returns the trading losses set against trading
// profits that box 160 reports. A second, duplicate input for the same figure
// used to live on ExtraFields; summing both double-counted whenever a caller
// supplied them together.
func tradingLossesBroughtForward(fin *Financials) float64 {
	if fin == nil || fin.Losses == nil {
		return 0
	}
	return derefFloat(fin.Losses.BroughtForward)
}

// chargeableGains and friends are nil-safe accessors for the boxes that feed
// box 235, so the chain above stays readable.
// Boxes 210 and 215 are reported separately, so each is truncated on its own
// before box 220 is derived. Summing first and truncating once would let box
// 220 drift from the two boxes HMRC requires it to equal.
func grossChargeableGains(ct600 *CT600Data) float64 {
	if ct600 == nil || ct600.ChargeableGains == nil {
		return 0
	}
	return whole(derefFloat(ct600.ChargeableGains.GrossChargeableGains))
}

func allowableChargeableLosses(ct600 *CT600Data) float64 {
	if ct600 == nil || ct600.ChargeableGains == nil {
		return 0
	}
	return whole(derefFloat(ct600.ChargeableGains.AllowableLossesIncludingBroughtForward))
}

func lossesAgainstInvestmentIncome(ct600 *CT600Data) float64 {
	if ct600 == nil || ct600.DeductionsAndReliefs == nil {
		return 0
	}
	return derefFloat(ct600.DeductionsAndReliefs.LossesBroughtForwardAgainstInvestmentIncome)
}

func nonTradeDeficitsBroughtForward(ct600 *CT600Data) float64 {
	if ct600 == nil || ct600.DeductionsAndReliefs == nil {
		return 0
	}
	return derefFloat(ct600.DeductionsAndReliefs.NonTradeDeficitsBroughtForward)
}

func otherIncomeBoxes(ct600 *CT600Data) float64 {
	if ct600 == nil {
		return 0
	}
	// Each box is truncated before being added, because that is how each one is
	// reported. Summing the raw pence first and truncating once would let box
	// 235 drift from the boxes it is required to equal.
	total := 0.0
	if ct600.Income != nil {
		total += whole(derefFloat(ct600.Income.AnnualPaymentsNotOtherwiseCharged))
		total += whole(derefFloat(ct600.Income.NonExemptDividendsFromNonUKResident))
		total += whole(derefFloat(ct600.Income.IncomeTaxDeducted))
		total += whole(derefFloat(ct600.Income.NonTradingGainsOnIntangibleFixedAssets))
		total += whole(derefFloat(ct600.Income.TonnageTaxProfits))
		total += whole(derefFloat(ct600.Income.IncomeNotUnderAnyOtherHeading))
	}
	if ct600.ExtraFields != nil {
		total += whole(derefFloat(ct600.ExtraFields.IncomeFromAPropertyBusiness))
	}
	return total
}

// shortDate formats a time.Time as D.M.YY (ixt2:datedaymonthyear).
func shortDate(t time.Time) string {
	return fmt.Sprintf("%d.%d.%02d", t.Day(), int(t.Month()), t.Year()%100)
}

// longDateEN formats a time.Time as "D Month YYYY" (ixt2:datedaymonthyearen).
func longDateEN(t time.Time) string {
	return fmt.Sprintf("%d %s %d", t.Day(), t.Month(), t.Year())
}
