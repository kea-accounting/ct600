package models

import (
	"fmt"
	"math"
	"regexp"
	"strings"
	"time"
)

// FieldIssue is a single validation finding. Errors block submission;
// warnings do not. Field is the JSON path of the offending input (matching
// the frontend's input ids so issues can deep-link), Box is the official
// CT600 box number where applicable.
type FieldIssue struct {
	Field   string `json:"field"`
	Box     string `json:"box,omitempty"`
	Message string `json:"message"`
}

// ValidationResult is the outcome of pre-submission validation.
type ValidationResult struct {
	Errors   []FieldIssue `json:"errors,omitempty"`
	Warnings []FieldIssue `json:"warnings,omitempty"`
}

var utrPattern = regexp.MustCompile(`^\d{10}$`)

func errIssue(field, box, format string, args ...any) FieldIssue {
	return FieldIssue{Field: field, Box: box, Message: fmt.Sprintf(format, args...)}
}

func blank(s *string) bool { return s == nil || strings.TrimSpace(*s) == "" }

// orpBankDetails is the repayment account block, or nil when the return does
// not carry one.
func orpBankDetails(orp *OverpaymentsAndRepayments) *BankDetails {
	if orp == nil {
		return nil
	}
	return orp.BankDetails
}

// ValidateCT600 checks a CT600 return for the minimum content of a valid
// HMRC submission. Required-field failures are returned as Errors (callers
// must hard-block); plausibility problems (balance-sheet balance, size
// thresholds, long periods) are Warnings.
//
// requireCredentials controls whether Government Gateway credentials are
// demanded: real submissions need them, dry runs render without them.
func ValidateCT600(req CT600Request, requireCredentials bool) *ValidationResult {
	res := &ValidationResult{}
	addErr := func(i FieldIssue) { res.Errors = append(res.Errors, i) }
	addWarn := func(i FieldIssue) { res.Warnings = append(res.Warnings, i) }

	if req.CompanyNumber == "" {
		addErr(errIssue("company_number", "", "Company number is required"))
	}
	if !utrPattern.MatchString(req.UTR) {
		addErr(errIssue("utr", "2", "UTR must be exactly 10 digits"))
	}

	start, startErr := time.Parse("2006-01-02", req.Period.Start)
	end, endErr := time.Parse("2006-01-02", req.Period.End)
	switch {
	case req.Period.Start == "":
		addErr(errIssue("period.start", "3", "Accounting period start date is required"))
	case startErr != nil:
		addErr(errIssue("period.start", "3", "Accounting period start %q is not a valid date (YYYY-MM-DD)", req.Period.Start))
	}
	switch {
	case req.Period.End == "":
		addErr(errIssue("period.end", "4", "Accounting period end date is required"))
	case endErr != nil:
		addErr(errIssue("period.end", "4", "Accounting period end %q is not a valid date (YYYY-MM-DD)", req.Period.End))
	}
	if startErr == nil && endErr == nil && !end.After(start) {
		addErr(errIssue("period.end", "4", "Accounting period end must be after the period start"))
	}
	if startErr == nil && endErr == nil && end.Sub(start).Hours() > 366*24 {
		addWarn(FieldIssue{
			Field:   "period.end",
			Message: "The accounting period is longer than 12 months; HMRC may require two returns covering this period",
		})
	}

	if req.Declarant == nil || req.Declarant.Name == "" {
		addErr(errIssue("declarant.name", "975", "Declaration name is required"))
	}
	if req.Declarant == nil || req.Declarant.Status == "" {
		addErr(errIssue("declarant.status", "950", "Declarant status (e.g. Director) is required"))
	}
	if req.Declarant == nil || req.Declarant.Date == "" {
		addErr(errIssue("declarant.date", "980", "Declaration date is required"))
	} else if _, derr := time.Parse("2006-01-02", req.Declarant.Date); derr != nil {
		addErr(errIssue("declarant.date", "980", "Declaration date %q is not a valid date (YYYY-MM-DD)", req.Declarant.Date))
	}

	// Nominated person details live in the repayments and bank details
	// section. They are only required when the repayment is requested to an
	// external account — signalled by supplying any bank detail.
	var orp *OverpaymentsAndRepayments
	if req.CT600 != nil {
		orp = req.CT600.OverpaymentsAndRepayments
	}
	bankSet := false
	if orp != nil && orp.BankDetails != nil {
		b := orp.BankDetails
		for _, v := range []*string{b.BankName, b.BranchSortCode, b.AccountNumber, b.NameOfAccount, b.BuildingSocietyReference} {
			if v != nil && *v != "" {
				bankSet = true
			}
		}
	}
	if bankSet {
		if orp == nil || orp.NominatedPersonStatus == nil || *orp.NominatedPersonStatus == "" {
			addErr(errIssue("ct600.overpayments_and_repayments.nominated_person_status", "945",
				"Authority status is required when requesting a repayment to an external account"))
		}
		if orp == nil || orp.NominatedPersonName == nil || *orp.NominatedPersonName == "" {
			addErr(errIssue("ct600.overpayments_and_repayments.nominated_person_name", "955",
				"Nominated person name is required when requesting a repayment to an external account"))
		}
		if orp == nil || orp.NominatedPersonAddress == nil || *orp.NominatedPersonAddress == "" {
			addErr(errIssue("ct600.overpayments_and_repayments.nominated_person_address", "960",
				"Nominated person address is required when requesting a repayment to an external account"))
		}
		if orp == nil || orp.NominatedPersonReference == nil || *orp.NominatedPersonReference == "" {
			addErr(errIssue("ct600.overpayments_and_repayments.nominated_person_reference", "965",
				"Nominated person reference is required when requesting a repayment to an external account"))
		}
		// BankAccountDetails requires BankName, SortCode, AccountNumber and
		// AccountName together, with the two numeric boxes as bare fixed-width
		// digits. A sort code typed as 20-00-00 cannot be filed as typed.
		if bd := orpBankDetails(orp); bd != nil {
			if blank(bd.BankName) {
				addErr(errIssue("ct600.overpayments_and_repayments.bank_details.bank_name", "920",
					"Bank name is required when requesting a repayment to an external account"))
			}
			if blank(bd.NameOfAccount) {
				addErr(errIssue("ct600.overpayments_and_repayments.bank_details.name_of_account", "935",
					"Name of account is required when requesting a repayment to an external account"))
			}
			if blank(bd.BranchSortCode) {
				addErr(errIssue("ct600.overpayments_and_repayments.bank_details.branch_sort_code", "925",
					"Branch sort code is required when requesting a repayment to an external account"))
			} else if _, ok := NormalizeSortCode(*bd.BranchSortCode); !ok {
				addErr(errIssue("ct600.overpayments_and_repayments.bank_details.branch_sort_code", "925",
					"Branch sort code must be 6 digits; spaces and hyphens are allowed"))
			}
			if blank(bd.AccountNumber) {
				addErr(errIssue("ct600.overpayments_and_repayments.bank_details.account_number", "930",
					"Account number is required when requesting a repayment to an external account"))
			} else if _, ok := NormalizeAccountNumber(*bd.AccountNumber); !ok {
				addErr(errIssue("ct600.overpayments_and_repayments.bank_details.account_number", "930",
					"Account number must be 8 digits; spaces and hyphens are allowed"))
			}
		}
		// Box 960 is filed as two or three 28-character lines. An address that
		// has no such encoding cannot be filed, and trimming it to fit would
		// send the repayment somewhere other than where it was addressed.
		if orp != nil && orp.NominatedPersonAddress != nil && *orp.NominatedPersonAddress != "" {
			if _, ok := NormalizeCTAddress(*orp.NominatedPersonAddress); !ok {
				addErr(errIssue("ct600.overpayments_and_repayments.nominated_person_address", "960",
					"Nominated person address must be expressible in three lines of 28 characters, using letters, digits and the characters , . ( ) / ' & -"))
			}
		}
	}

	// Supplementary pages: this service files the core CT600 only. A ticked
	// page without its data would produce an invalid filing, so refuse.
	if req.CT600 != nil && req.CT600.AboutThisReturn != nil && req.CT600.AboutThisReturn.SupplementaryPages != nil {
		for page, box := range req.CT600.AboutThisReturn.SupplementaryPages.ticked() {
			addErr(FieldIssue{
				Field:   "ct600.about_this_return.supplementary_pages." + page,
				Box:     box,
				Message: fmt.Sprintf("Box %s: supplementary page %s is required for this answer but cannot be filed by this service — untick it or file via an agent", box, page),
			})
		}
	}

	// Accounts: a return with attached accounts needs at least a P&L
	// turnover and some balance sheet figures.
	if req.Financials == nil || req.Financials.ProfitAndLoss == nil || req.Financials.ProfitAndLoss.Turnover == nil {
		addErr(errIssue("financials.profit_and_loss.turnover", "", "Turnover is required to prepare the accounts"))
	}
	bsFieldsSet := 0
	if req.Financials != nil && req.Financials.BalanceSheet != nil {
		b := req.Financials.BalanceSheet
		for _, v := range []*float64{b.FixedAssets, b.CurrentAssets, b.CreditorsWithinOneYear, b.CreditorsAfterOneYear, b.ShareCapital, b.MembersCapital, b.ProfitAndLossAccount} {
			if v != nil {
				bsFieldsSet++
			}
		}
	}
	if bsFieldsSet == 0 {
		addErr(errIssue("financials.balance_sheet", "", "At least one balance sheet figure is required to prepare the accounts"))
	}

	if requireCredentials {
		if req.Credentials.GovernmentGatewayID == "" {
			addErr(errIssue("credentials.government_gateway_id", "", "Government Gateway ID is required to submit"))
		}
		if req.Credentials.GovernmentGatewayPassword == "" {
			addErr(errIssue("credentials.government_gateway_password", "", "Government Gateway password is required to submit"))
		}
	}

	// --- Warnings (plausibility, not validity) ---
	if fin := req.Financials; fin != nil {
		if bs := fin.BalanceSheet; bs != nil {
			netAssets := derefFloat(bs.FixedAssets) + derefFloat(bs.CurrentAssets) -
				derefFloat(bs.CreditorsWithinOneYear) - derefFloat(bs.CreditorsAfterOneYear)
			equity := derefFloat(bs.ShareCapital) + derefFloat(bs.MembersCapital) +
				derefFloat(bs.ProfitAndLossAccount)
			hasEquity := bs.ShareCapital != nil || bs.MembersCapital != nil || bs.ProfitAndLossAccount != nil
			if hasEquity && math.Abs(netAssets-equity) > 0.005 {
				addWarn(FieldIssue{
					Field:   "financials.balance_sheet.share_capital",
					Message: fmt.Sprintf("Balance sheet does not balance: net assets (£%.2f) differ from capital and reserves (£%.2f)", netAssets, equity),
				})
			}
			if math.Abs(netAssets) > 316000 {
				addWarn(FieldIssue{
					Field:   "financials.balance_sheet.fixed_assets",
					Message: "Balance sheet total exceeds £316k — above the micro-entity threshold; Companies House may reject micro-entity accounts",
				})
			}
		}
		if pl := fin.ProfitAndLoss; pl != nil && pl.Turnover != nil && *pl.Turnover > 632000 {
			addWarn(FieldIssue{
				Field:   "financials.profit_and_loss.turnover",
				Message: "Turnover exceeds £632k — above the micro-entity threshold; Companies House may reject micro-entity accounts",
			})
		}
	}

	// Schematron CT-2014-v1-994 validations
	nowUTC := time.Now().UTC()
	today := time.Date(nowUTC.Year(), nowUTC.Month(), nowUTC.Day(), 0, 0, 0, 0, time.UTC)

	// Rule a_N012.2: Box 30 cannot be later than yesterday (must be < today)
	if startErr == nil && !start.Before(today) {
		addErr(errIssue("period.start", "3", "Accounting period start date cannot be later than yesterday"))
	}
	// Rule a_N013.1: Box 35 should be on or after Box 30
	// Rule a_N013.2: Box 35 cannot be later than today unless Box 4 = 3
	if endErr == nil {
		if startErr == nil && end.Before(start) {
			addErr(errIssue("period.end", "4", "Accounting period end must be on or after the period start"))
		}
		if end.After(today) && (req.CT600 == nil || req.CT600.CompanyInfo == nil || req.CT600.CompanyInfo.TypeOfCompany == nil || *req.CT600.CompanyInfo.TypeOfCompany != "3") {
			addErr(errIssue("period.end", "4", "Accounting period end date cannot be later than today"))
		}
	}

	if ct := req.CT600; ct != nil {
		// --- Trading Profits & Losses (Boxes 155, 160, 165) ---
		var tradingProfit float64
		if req.Financials != nil && req.Financials.ProfitAndLoss != nil && req.Financials.ProfitAndLoss.Turnover != nil {
			compView := calculateComputationsView(req.Financials, req.CT600)
			tradingProfit = compView.NetTradingProfits
		}
		var lossesBF float64
		if req.Financials != nil && req.Financials.Losses != nil {
			lossesBF = derefFloat(req.Financials.Losses.BroughtForward)
		}
		if lossesBF > 0 && tradingProfit <= 0 {
			addErr(errIssue("financials.profit_and_loss.turnover", "155", "Trading profit (box 155) must be greater than 0 if losses brought forward (box 160: £%.2f) are claimed", lossesBF))
		}
		if lossesBF > tradingProfit {
			addErr(errIssue("financials.losses.brought_forward", "160", "Trading losses brought forward (£%.2f) cannot exceed trading profits (box 155: £%.2f)", lossesBF, tradingProfit))
		}

		// --- Tonnage Tax (Box 200) ---
		if inc := ct.Income; inc != nil && inc.TonnageTaxProfits != nil && *inc.TonnageTaxProfits > 0 {
			if ct.AboutThisReturn == nil || ct.AboutThisReturn.SupplementaryPages == nil || ct.AboutThisReturn.SupplementaryPages.CT600F == nil || !*ct.AboutThisReturn.SupplementaryPages.CT600F {
				addErr(errIssue("ct600.income.tonnage_tax_profits", "200", "Tonnage tax profits require supplementary page CT600F"))
			}
		}

		// --- Chargeable Gains (Boxes 210, 215, 220) ---
		if cg := ct.ChargeableGains; cg != nil {
			gross := derefFloat(cg.GrossChargeableGains)
			losses := derefFloat(cg.AllowableLossesIncludingBroughtForward)
			if gross < 0 {
				addErr(errIssue("ct600.chargeable_gains.gross_chargeable_gains", "210", "Gross chargeable gains cannot be negative"))
			}
			if losses < 0 {
				addErr(errIssue("ct600.chargeable_gains.allowable_losses_including_brought_forward", "215", "Allowable losses cannot be negative"))
			}
			if losses > 0 && gross <= 0 {
				addErr(errIssue("ct600.chargeable_gains.gross_chargeable_gains", "210", "Gross chargeable gains must be greater than 0 if allowable losses (box 215) are claimed"))
			}
			if losses > gross {
				addErr(errIssue("ct600.chargeable_gains.allowable_losses_including_brought_forward", "215", "Allowable losses (£%.2f) cannot exceed gross chargeable gains (box 210: £%.2f)", losses, gross))
			}

			// Box 220 is derived from 210 and 215 in the box chain, so there is
			// nothing to validate or back-fill here.
		}

		// --- Deductions and Reliefs Bounds (Boxes 225-290) ---
		compView := calculateComputationsView(req.Financials, ct)
		nonTradingProfit := compView.ProfitsFromNonTradingLoan
		if inc := ct.Income; inc != nil {
			nonTradingProfit += derefFloat(inc.AnnualPaymentsNotOtherwiseCharged) +
				derefFloat(inc.NonExemptDividendsFromNonUKResident) +
				derefFloat(inc.IncomeTaxDeducted) +
				derefFloat(inc.NonTradingGainsOnIntangibleFixedAssets) +
				derefFloat(inc.TonnageTaxProfits) +
				derefFloat(inc.IncomeNotUnderAnyOtherHeading)
		}
		if extra := ct.ExtraFields; extra != nil {
			nonTradingProfit += derefFloat(extra.IncomeFromAPropertyBusiness)
		}
		if cg := ct.ChargeableGains; cg != nil {
			nonTradingProfit += derefFloat(cg.GrossChargeableGains) -
				derefFloat(cg.AllowableLossesIncludingBroughtForward)
		}

		if dr := ct.DeductionsAndReliefs; dr != nil {
			lossesInv := derefFloat(dr.LossesBroughtForwardAgainstInvestmentIncome)
			if lossesInv < 0 {
				addErr(errIssue("ct600.deductions_and_reliefs.losses_brought_forward_against_investment_income", "225", "Losses brought forward cannot be negative"))
			} else if lossesInv > nonTradingProfit {
				addErr(errIssue("ct600.deductions_and_reliefs.losses_brought_forward_against_investment_income", "225", "Losses brought forward against investment income (£%.2f) cannot exceed non-trading profits (£%.2f)", lossesInv, nonTradingProfit))
			}

			nonTradeDeficitsBF := derefFloat(dr.NonTradeDeficitsBroughtForward)
			remNonTrading := nonTradingProfit - lossesInv
			if remNonTrading < 0 {
				remNonTrading = 0
			}
			if nonTradeDeficitsBF < 0 {
				addErr(errIssue("ct600.deductions_and_reliefs.non_trade_deficits_brought_forward", "230", "Non-trade deficits brought forward cannot be negative"))
			} else if nonTradeDeficitsBF > remNonTrading {
				addErr(errIssue("ct600.deductions_and_reliefs.non_trade_deficits_brought_forward", "230", "Non-trade deficits brought forward (£%.2f) cannot exceed remaining non-trading profits (£%.2f)", nonTradeDeficitsBF, remNonTrading))
			}

			// Profits before other deductions (Box 235)
			profitsBeforeDeductions := compView.ProfitsBeforeOtherDeductions
			remProfit := profitsBeforeDeductions

			checkCap := func(field, box, name string, val *float64) {
				if val == nil {
					return
				}
				v := *val
				if v < 0 {
					addErr(errIssue(field, box, "%s cannot be negative", name))
					return
				}
				if v > remProfit {
					addErr(errIssue(field, box, "%s (£%.2f) cannot exceed remaining profits before deductions (£%.2f)", name, v, remProfit))
				} else {
					remProfit -= v
				}
			}

			checkCap("ct600.deductions_and_reliefs.losses_on_unquoted_shares", "240", "Losses on unquoted shares", dr.LossesOnUnquotedShares)
			checkCap("ct600.deductions_and_reliefs.management_expenses", "245", "Management expenses", dr.ManagementExpenses)
			checkCap("ct600.deductions_and_reliefs.capital_allowances_for_management", "255", "Capital allowances for management", dr.CapitalAllowancesForManagement)
			checkCap("ct600.deductions_and_reliefs.non_trade_deficits_for_this_period", "260", "Non-trade deficits for this period", dr.NonTradeDeficitsForThisPeriod)
			checkCap("ct600.deductions_and_reliefs.carried_forward_non_trade_deficits", "263", "Carried-forward non-trade deficits", dr.CarriedForwardNonTradeDeficits)
			checkCap("ct600.deductions_and_reliefs.non_trading_losses_on_intangible_fixed_assets", "265", "Non-trading losses on intangible fixed assets", dr.NonTradingLossesOnIntangibleFixedAssets)

			if dr.TradingLossesOfThisOrLaterPeriod != nil {
				tl := *dr.TradingLossesOfThisOrLaterPeriod
				if tl < 0 {
					addErr(errIssue("ct600.deductions_and_reliefs.trading_losses_of_this_or_later_period", "275", "Trading losses claimed cannot be negative"))
				} else if tl > remProfit {
					addErr(errIssue("ct600.deductions_and_reliefs.trading_losses_of_this_or_later_period", "275", "Trading losses claimed (£%.2f) cannot exceed remaining profits before deductions (£%.2f)", tl, remProfit))
				} else {
					remProfit -= tl
				}

				if dr.AmountsCarriedBackFromLaterPeriodsIncluded != nil && *dr.AmountsCarriedBackFromLaterPeriodsIncluded && tl <= 0 {
					addErr(errIssue("ct600.deductions_and_reliefs.trading_losses_of_this_or_later_period", "275", "Trading losses (box 275) must be greater than 0 if amounts carried back from later periods (box 280) is checked"))
				}
				if (dr.AmountsCarriedBackFromLaterPeriodsIncluded == nil || !*dr.AmountsCarriedBackFromLaterPeriodsIncluded) && ct.LossesDeficitsAndExcessAmounts != nil && ct.LossesDeficitsAndExcessAmounts.LossesOfTradesWhollyOrPartlyInUK != nil {
					arising := *ct.LossesDeficitsAndExcessAmounts.LossesOfTradesWhollyOrPartlyInUK
					if tl > arising {
						addErr(errIssue("ct600.deductions_and_reliefs.trading_losses_of_this_or_later_period", "275", "Trading losses claimed (£%.2f) cannot exceed trading losses arising in this period (box 780: £%.2f)", tl, arising))
					}
				}
			}

			checkCap("ct600.deductions_and_reliefs.trading_losses_carried_forward", "285", "Trading losses carried forward", dr.TradingLossesCarriedForward)
			checkCap("ct600.deductions_and_reliefs.non_trade_capital_allowances", "290", "Non-trade capital allowances", dr.NonTradeCapitalAllowances)

			// --- Donations & Group Relief (Boxes 300, 305, 310, 312) ---
			profitsBeforeDonations := compView.TotalProfitsChargeable + derefFloat(dr.QualifyingDonations)
			if dr.QualifyingDonations != nil {
				qd := *dr.QualifyingDonations
				if qd < 0 {
					addErr(errIssue("ct600.deductions_and_reliefs.qualifying_donations", "305", "Qualifying donations cannot be negative"))
				} else if qd > profitsBeforeDonations {
					addErr(errIssue("ct600.deductions_and_reliefs.qualifying_donations", "305", "Qualifying donations (£%.2f) cannot exceed profits before donations (box 300: £%.2f)", qd, profitsBeforeDonations))
				}
			}

			if dr.GroupRelief != nil && *dr.GroupRelief > 0 {
				gr := *dr.GroupRelief
				remForGroup := profitsBeforeDonations - derefFloat(dr.QualifyingDonations)
				if remForGroup < 0 {
					remForGroup = 0
				}
				if gr > remForGroup {
					addErr(errIssue("ct600.deductions_and_reliefs.group_relief", "310", "Group relief (£%.2f) cannot exceed remaining profits (£%.2f)", gr, remForGroup))
				}
				if ct.AboutThisReturn == nil || ct.AboutThisReturn.SupplementaryPages == nil || ct.AboutThisReturn.SupplementaryPages.CT600C == nil || !*ct.AboutThisReturn.SupplementaryPages.CT600C {
					addErr(errIssue("ct600.deductions_and_reliefs.group_relief", "310", "Group relief requires supplementary page CT600C"))
				}
			}

			if dr.GroupReliefForCarriedForwardLosses != nil && *dr.GroupReliefForCarriedForwardLosses > 0 {
				grCF := *dr.GroupReliefForCarriedForwardLosses
				remForGroupCF := profitsBeforeDonations - derefFloat(dr.QualifyingDonations) - derefFloat(dr.GroupRelief)
				if remForGroupCF < 0 {
					remForGroupCF = 0
				}
				if grCF > remForGroupCF {
					addErr(errIssue("ct600.deductions_and_reliefs.group_relief_for_carried_forward_losses", "312", "Group relief for carried-forward losses (£%.2f) cannot exceed remaining profits (£%.2f)", grCF, remForGroupCF))
				}
				if ct.AboutThisReturn == nil || ct.AboutThisReturn.SupplementaryPages == nil || ct.AboutThisReturn.SupplementaryPages.CT600C == nil || !*ct.AboutThisReturn.SupplementaryPages.CT600C {
					addErr(errIssue("ct600.deductions_and_reliefs.group_relief_for_carried_forward_losses", "312", "Group relief for carried-forward losses requires supplementary page CT600C"))
				}
			}
		}

		// --- Special Profits (Boxes 320, 325) ---
		if tc := ct.TaxCalculation; tc != nil {
			chargeableProfits := compView.TotalProfitsChargeable
			if tc.RingFenceProfitsIncluded != nil && *tc.RingFenceProfitsIncluded {
				if ct.AboutThisReturn == nil || ct.AboutThisReturn.SupplementaryPages == nil || ct.AboutThisReturn.SupplementaryPages.CT600I == nil || !*ct.AboutThisReturn.SupplementaryPages.CT600I {
					addErr(errIssue("ct600.tax_calculation.ring_fence_profits_included", "320", "Ring fence profits require supplementary page CT600I"))
				}
			}
			if tc.NorthernIrelandProfitsIncluded != nil && *tc.NorthernIrelandProfitsIncluded {
				if extra := ct.ExtraFields; extra == nil || extra.NiTradingActivity == nil || !*extra.NiTradingActivity {
					addErr(errIssue("ct600.tax_calculation.northern_ireland_profits_included", "325", "Northern Ireland profits require Northern Ireland trading activity (box 5) to be indicated"))
				}
			}
			_ = chargeableProfits
		}

		// --- Reliefs and Deductions against Tax Chargeable (Boxes 445-465) ---
		if rd := ct.ReliefsAndDeductions; rd != nil {
			if rd.UnderlyingRateReliefClaim != nil && *rd.UnderlyingRateReliefClaim && (rd.DoubleTaxationRelief == nil || *rd.DoubleTaxationRelief <= 0) {
				addErr(errIssue("ct600.reliefs_and_deductions.double_taxation_relief", "450", "Double taxation relief (box 450) must be greater than 0 if underlying rate claim (box 455) is checked"))
			}
			if rd.AmountCarriedBackFromLaterPeriod != nil && *rd.AmountCarriedBackFromLaterPeriod && (rd.DoubleTaxationRelief == nil || *rd.DoubleTaxationRelief <= 0) {
				addErr(errIssue("ct600.reliefs_and_deductions.double_taxation_relief", "450", "Double taxation relief (box 450) must be greater than 0 if amount carried back (box 460) is checked"))
			}

			if rd.CJRSAndJobSupportSchemeReceived != nil {
				rec := *rd.CJRSAndJobSupportSchemeReceived
				due := derefFloat(rd.CJRSAndJobSupportSchemeEntitlement)
				assessed := derefFloat(rd.CJRSOverpaymentAlreadyAssessed)
				if rec < (due + assessed) {
					addErr(errIssue("ct600.reliefs_and_deductions.cjrs_and_job_support_scheme_received", "471", "Coronavirus scheme support received (£%.2f) must be at least support due plus overpayments already assessed (£%.2f)", rec, due+assessed))
				}
				// Rule a_F088.1: Box 526 must be present if Box 471 is present
				if ct.TaxReconciliation == nil || ct.TaxReconciliation.CoronavirusSupportSchemesOverpaymentNowDue == nil {
					addErr(errIssue("ct600.tax_reconciliation.coronavirus_support_schemes_overpayment_now_due", "526", "Coronavirus support schemes overpayment now due (box 526) must be present if CJRS support received (box 471) is present"))
				}
			}
		}

		// --- Tax Reconciliation / Supplementary Pages (Boxes 480, 485, 490, 497, 505) ---
		if tr := ct.TaxReconciliation; tr != nil {
			if tr.TaxPayableOnLoansToParticipators != nil && *tr.TaxPayableOnLoansToParticipators > 0 {
				if ct.AboutThisReturn == nil || ct.AboutThisReturn.SupplementaryPages == nil || ct.AboutThisReturn.SupplementaryPages.CT600A == nil || !*ct.AboutThisReturn.SupplementaryPages.CT600A {
					addErr(errIssue("ct600.tax_reconciliation.tax_payable_on_loans_to_participators", "480", "Tax payable on loans to participators requires supplementary page CT600A"))
				}
			}
			if tr.CompletedBoxA70 != nil && *tr.CompletedBoxA70 && (tr.TaxPayableOnLoansToParticipators == nil || *tr.TaxPayableOnLoansToParticipators <= 0) {
				addErr(errIssue("ct600.tax_reconciliation.tax_payable_on_loans_to_participators", "480", "Tax payable on loans to participators (box 480) must be present if CT600A relief due (box 485) is claimed"))
			}
			if tr.CFCTaxPayable != nil && *tr.CFCTaxPayable > 0 {
				if ct.AboutThisReturn == nil || ct.AboutThisReturn.SupplementaryPages == nil || ct.AboutThisReturn.SupplementaryPages.CT600B == nil || !*ct.AboutThisReturn.SupplementaryPages.CT600B {
					addErr(errIssue("ct600.tax_reconciliation.cfc_tax_payable", "490", "CFC tax payable requires supplementary page CT600B"))
				}
			}
			if tr.SupplementaryChargePayable != nil && *tr.SupplementaryChargePayable > 0 {
				if ct.AboutThisReturn == nil || ct.AboutThisReturn.SupplementaryPages == nil || ct.AboutThisReturn.SupplementaryPages.CT600I == nil || !*ct.AboutThisReturn.SupplementaryPages.CT600I {
					addErr(errIssue("ct600.tax_reconciliation.supplementary_charge_payable", "505", "Supplementary charge payable requires supplementary page CT600I"))
				}
			}
		}

		if extra := ct.ExtraFields; extra != nil {
			if extra.ResidentialPropertyDeveloperTaxRpdtPayable != nil && *extra.ResidentialPropertyDeveloperTaxRpdtPayable > 0 {
				if ct.AboutThisReturn == nil || ct.AboutThisReturn.SupplementaryPages == nil || ct.AboutThisReturn.SupplementaryPages.CT600N == nil || !*ct.AboutThisReturn.SupplementaryPages.CT600N {
					addErr(errIssue("ct600.extra_fields.residentialpropertydevelopertaxrpdtpayable", "497", "RPDT payable requires supplementary page CT600N"))
				}
			}
		}
	}

	return res
}

// ChargeableGainsOrNil returns the chargeable-gains section, or nil when absent.
func (d *CT600Data) ChargeableGainsOrNil() *ChargeableGains {
	if d == nil {
		return nil
	}
	return d.ChargeableGains
}

// ticked returns the ticked supplementary pages keyed by JSON name with
// their official box numbers.
func (s *SupplementaryPages) ticked() map[string]string {
	if s == nil {
		return nil
	}
	pages := map[string]string{
		"ct600_a": "95", "ct600_b": "100", "ct600_c": "105", "ct600_d": "110",
		"ct600_e": "115", "ct600_f": "120", "ct600_g": "125", "ct600_h": "130",
		"ct600_i": "135", "ct600_j": "140", "ct600_k": "141", "ct600_l": "142",
		"ct600_m": "143", "ct600_n": "144", "ct600_p": "96",
	}
	out := map[string]string{}
	for name, box := range pages {
		var flag *bool
		switch name {
		case "ct600_a":
			flag = s.CT600A
		case "ct600_b":
			flag = s.CT600B
		case "ct600_c":
			flag = s.CT600C
		case "ct600_d":
			flag = s.CT600D
		case "ct600_e":
			flag = s.CT600E
		case "ct600_f":
			flag = s.CT600F
		case "ct600_g":
			flag = s.CT600G
		case "ct600_h":
			flag = s.CT600H
		case "ct600_i":
			flag = s.CT600I
		case "ct600_j":
			flag = s.CT600J
		case "ct600_k":
			flag = s.CT600K
		case "ct600_l":
			flag = s.CT600L
		case "ct600_m":
			flag = s.CT600M
		case "ct600_n":
			flag = s.CT600N
		case "ct600_p":
			flag = s.CT600P
		}
		if flag != nil && *flag {
			out[name] = box
		}
	}
	return out
}

// TotalProfitsChargeable derives the return's total profits after donations
// and losses brought forward — the figure that drives the tax calculation.
func TotalProfitsChargeable(fin *Financials, ct600 *CT600Data) float64 {
	return calculateComputationsView(fin, ct600).TotalProfitsChargeable
}

// ComputationsViewFor exposes the whole box chain so the printed form and the
// GovTalk XML can read identical figures for boxes 155 through 315.
func ComputationsViewFor(fin *Financials, ct600 *CT600Data) ComputationsView {
	return calculateComputationsView(fin, ct600)
}
