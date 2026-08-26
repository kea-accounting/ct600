package service

import (
	"math"
	"time"

	"kea-api/internal/models"
)

// FYRate defines the tax rules for a specific financial year.
type FYRate struct {
	Year                   int
	MainRate               float64
	SmallProfitsRate       float64
	LowerLimit             float64
	UpperLimit             float64
	MarginalReliefFraction float64
}

// FinancialYears maps a year to its tax rules.
var FinancialYears = map[int]FYRate{
	2020: {Year: 2020, MainRate: 0.19, SmallProfitsRate: 0.19, LowerLimit: 0, UpperLimit: 0, MarginalReliefFraction: 0},
	2021: {Year: 2021, MainRate: 0.19, SmallProfitsRate: 0.19, LowerLimit: 0, UpperLimit: 0, MarginalReliefFraction: 0},
	2022: {Year: 2022, MainRate: 0.19, SmallProfitsRate: 0.19, LowerLimit: 0, UpperLimit: 0, MarginalReliefFraction: 0},
	2023: {Year: 2023, MainRate: 0.25, SmallProfitsRate: 0.19, LowerLimit: 50000, UpperLimit: 250000, MarginalReliefFraction: 3.0 / 200.0},
	2024: {Year: 2024, MainRate: 0.25, SmallProfitsRate: 0.19, LowerLimit: 50000, UpperLimit: 250000, MarginalReliefFraction: 3.0 / 200.0},
	2025: {Year: 2025, MainRate: 0.25, SmallProfitsRate: 0.19, LowerLimit: 50000, UpperLimit: 250000, MarginalReliefFraction: 3.0 / 200.0},
}

// GetFinancialYear returns the financial year that a given date falls into.
// The UK financial year runs from 1 April to 31 March and is named after the calendar year in which it starts.
func GetFinancialYear(d time.Time) int {
	if d.Month() >= time.April {
		return d.Year()
	}
	return d.Year() - 1
}

// DaysInAccountingPeriod calculates the number of days between start and end inclusive.
func DaysInAccountingPeriod(start, end time.Time) int {
	return int(end.Sub(start).Hours()/24) + 1
}

type FYApportionment struct {
	Year    int
	Days    int
	Profit  float64
	TaxRate float64
	Tax     float64
}

// CalculateCT600Tax computes the tax calculation and fills the relevant fields in CT600Data.
// profitsBeforeOtherDeductions is CT600 box 235; totalProfit is box 315.
func CalculateCT600Tax(startStr, endStr string, profitsBeforeOtherDeductions, totalProfit float64, ct600 *models.CT600Data) error {
	start, err := time.Parse("2006-01-02", startStr)
	if err != nil {
		return err
	}
	end, err := time.Parse("2006-01-02", endStr)
	if err != nil {
		return err
	}

	totalDays := DaysInAccountingPeriod(start, end)
	if totalDays <= 0 {
	}

	if ct600.TaxCalculation == nil {
		ct600.TaxCalculation = &models.TaxCalculation{}
	}
	if ct600.ExtraFields == nil {
		ct600.ExtraFields = &models.ExtraFields{}
	}

	// Always recompute these values server-side.
	ct600.TaxCalculation.FY1 = nil
	ct600.TaxCalculation.FY1Profit1 = nil
	ct600.TaxCalculation.FY1RateOfTax1 = nil
	ct600.TaxCalculation.FY1Tax1 = nil
	ct600.TaxCalculation.FY2 = nil
	ct600.TaxCalculation.FY2Profit1 = nil
	ct600.TaxCalculation.FY2RateOfTax1 = nil
	ct600.TaxCalculation.FY2Tax1 = nil
	ct600.TaxCalculation.MarginalReliefForRingFenceTrades = nil

	// Compute ProfitsBeforeQualifyingDonationsAndGroupRelief (Box 300):
	// box 235 minus box 295. Requires the deductions total to be present.
	if ct600.ExtraFields.TotalOfDeductionsAndReliefs != nil {
		box300 := math.Round((profitsBeforeOtherDeductions-*ct600.ExtraFields.TotalOfDeductionsAndReliefs)*100) / 100
		ct600.ExtraFields.ProfitsBeforeQualifyingDonationsAndGroupRelief = &box300 // Box 300
	}

	fyStart := GetFinancialYear(start)
	fyEnd := GetFinancialYear(end)

	var fyApportions []FYApportionment

	currentStart := start
	for fy := fyStart; fy <= fyEnd; fy++ {
		// End of this financial year is March 31 of the next calendar year
		fyEndDate := time.Date(fy+1, time.March, 31, 0, 0, 0, 0, time.UTC)

		periodEnd := end
		if fyEndDate.Before(end) {
			periodEnd = fyEndDate
		}

		daysInPeriod := DaysInAccountingPeriod(currentStart, periodEnd)
		if daysInPeriod > 0 {
			// Apportioned profit is rounded to the nearest pound; tax is
			// then derived from the rounded figure without further rounding.
			profitForFY := math.Round((float64(daysInPeriod) / float64(totalDays)) * totalProfit)

			// Get rules for this FY
			rules, ok := FinancialYears[fy]
			if !ok {
				// Default to 25% main rate if rules not found (for future years)
				rules = FinancialYears[2024]
				rules.Year = fy
			}

			// Apportion limits
			apportionedLower := rules.LowerLimit * (float64(totalDays) / 365.0)

			taxRate := rules.MainRate
			if rules.LowerLimit > 0 && totalProfit <= apportionedLower {
				taxRate = rules.SmallProfitsRate
			}

			// Base tax before marginal relief
			tax := profitForFY * taxRate

			fyApportions = append(fyApportions, FYApportionment{
				Year:    fy,
				Days:    daysInPeriod,
				Profit:  profitForFY,
				TaxRate: taxRate,
				Tax:     tax,
			})
		}

		currentStart = fyEndDate.AddDate(0, 0, 1)
	}

	// Calculate overall marginal relief if applicable
	var totalMarginalRelief float64 = 0

	// Calculate marginal relief per FY based on the apportioned limits.
	for i, apport := range fyApportions {
		rules, ok := FinancialYears[apport.Year]
		if !ok {
			rules = FinancialYears[2024]
			rules.Year = apport.Year
		}
		if rules.MarginalReliefFraction > 0 {
			apportionedLower := rules.LowerLimit * (float64(totalDays) / 365.0)
			apportionedUpper := rules.UpperLimit * (float64(totalDays) / 365.0)

			if totalProfit > apportionedLower && totalProfit <= apportionedUpper {
				fyMR := (apportionedUpper - totalProfit) * rules.MarginalReliefFraction * (float64(apport.Days) / float64(totalDays))
				totalMarginalRelief += fyMR
			}
		}

		// Populate CT600Data
		if i == 0 {
			y := apport.Year
			ct600.TaxCalculation.FY1 = &y
			p := apport.Profit
			ct600.TaxCalculation.FY1Profit1 = &p
			r := apport.TaxRate
			ct600.TaxCalculation.FY1RateOfTax1 = &r
			t := apport.Tax
			ct600.TaxCalculation.FY1Tax1 = &t
		} else if i == 1 {
			y := apport.Year
			ct600.TaxCalculation.FY2 = &y
			p := apport.Profit
			ct600.TaxCalculation.FY2Profit1 = &p
			r := apport.TaxRate
			ct600.TaxCalculation.FY2RateOfTax1 = &r
			t := apport.Tax
			ct600.TaxCalculation.FY2Tax1 = &t
		}
	}

	totalTax := 0.0
	for _, apport := range fyApportions {
		totalTax += apport.Tax
	}
	// Boxes 430, 435 and 440 are reported to two decimal places.
	totalTax = math.Round(totalTax*100) / 100
	totalMarginalRelief = math.Round(totalMarginalRelief*100) / 100
	taxChargeable := math.Round((totalTax-totalMarginalRelief)*100) / 100

	ct600.ExtraFields.CorporationTax = &totalTax
	ct600.TaxCalculation.MarginalReliefForRingFenceTrades = &totalMarginalRelief // Box 435
	ct600.ExtraFields.CorporationTaxChargeable = &taxChargeable                  // Box 440

	// Compute NetCorporationTaxLiability (Box 475)
	netCorporationTaxLiability := taxChargeable
	if ct600.ExtraFields.TotalReliefsAndDeductionInTermsOfTax != nil {
		netCorporationTaxLiability -= *ct600.ExtraFields.TotalReliefsAndDeductionInTermsOfTax
	}
	ct600.ExtraFields.NetCorporationTaxLiability = &netCorporationTaxLiability // Box 475

	// Compute TaxChargeable (Box 510): total of boxes 475, 480, 500, 501, 502 and 505.
	if ct600.TaxReconciliation == nil {
		ct600.TaxReconciliation = &models.TaxReconciliation{}
	}
	recon := ct600.TaxReconciliation
	taxChargeableBox510 := netCorporationTaxLiability +
		ptrVal(recon.TaxPayableOnLoansToParticipators) +
		ptrVal(recon.CFCTaxAndBankLevyPayable) +
		ptrVal(ct600.ExtraFields.EogplPayable) +
		ptrVal(ct600.ExtraFields.EglPayable) +
		ptrVal(recon.SupplementaryChargePayable)
	ct600.ExtraFields.TaxChargeable = &taxChargeableBox510 // Box 510

	// Compute SelfAssessmentBeforeRestitutionAndCoronavirus (Box 525):
	// box 510 minus box 515.
	selfAssessmentBeforeRestitution := taxChargeableBox510 - ptrVal(recon.IncomeTaxDeductedFromGrossIncome)
	recon.SelfAssessmentBeforeRestitutionAndCoronavirus = &selfAssessmentBeforeRestitution // Box 525

	// Compute SelfAssessmentOfTaxPayable (Box 528)
	selfAssessment := netCorporationTaxLiability
	if ct600.TaxReconciliation != nil && ct600.TaxReconciliation.IncomeTaxDeductedFromGrossIncome != nil {
		selfAssessment -= *ct600.TaxReconciliation.IncomeTaxDeductedFromGrossIncome
	}
	ct600.ExtraFields.SelfAssessmentOfTaxPayable = &selfAssessment // Box 528

	// Compute TaxOutstanding (Box 600) and TaxOverpaidIncludingSurplusOrPayableCredits
	// (Box 605): box 525 minus the credit boxes 545, 560, 565 and 595. A positive
	// balance is outstanding tax; a negative one is tax overpaid.
	credits := ptrVal(recon.TotalOfRAndDCreditAndCreativeTaxCredit) +
		ptrVal(recon.TotalLandRemediationAndLifeAssurance) +
		ptrVal(recon.CapitalAllowancesFirstYearTaxCredit) +
		ptrVal(recon.TaxAlreadyPaid)
	balance := math.Round((selfAssessmentBeforeRestitution-credits)*100) / 100
	taxOutstanding := balance
	taxOverpaid := -balance
	if taxOverpaid < 0 {
		taxOverpaid = 0
	} else if taxOutstanding < 0 {
		taxOutstanding = 0
	}
	ct600.ExtraFields.TaxOutstanding = &taxOutstanding                           // Box 600
	ct600.ExtraFields.TaxOverpaidIncludingSurplusOrPayableCredits = &taxOverpaid // Box 605

	return nil
}
