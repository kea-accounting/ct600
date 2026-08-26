package models

import (
	"fmt"
	"math"
	"regexp"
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
		addErr(errIssue("declarant.name", "950", "Declarant name is required"))
	}
	if req.Declarant == nil || req.Declarant.Status == "" {
		addErr(errIssue("declarant.status", "950", "Declarant status (e.g. Director) is required"))
	}

	decl := req.CT600.DeclarationOrNil()
	if decl == nil || decl.Name == nil || *decl.Name == "" {
		addErr(errIssue("ct600.declaration.name", "975", "Declaration name is required"))
	}
	if decl == nil || decl.Date == nil || *decl.Date == "" {
		addErr(errIssue("ct600.declaration.date", "980", "Declaration date is required"))
	} else if _, derr := time.Parse("2006-01-02", *decl.Date); derr != nil {
		addErr(errIssue("ct600.declaration.date", "980", "Declaration date %q is not a valid date (YYYY-MM-DD)", *decl.Date))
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

	if cg := req.CT600.ChargeableGainsOrNil(); cg != nil &&
		cg.GrossChargeableGains != nil && cg.AllowableLossesIncludingBroughtForward != nil && cg.NetChargeableGains != nil &&
		math.Abs(*cg.GrossChargeableGains-*cg.AllowableLossesIncludingBroughtForward-*cg.NetChargeableGains) > 0.005 {
		addWarn(FieldIssue{
			Field:   "ct600.chargeable_gains.net_chargeable_gains",
			Box:     "220",
			Message: fmt.Sprintf("Net chargeable gains (box 220) should equal gross gains less allowable losses (£%.2f vs £%.2f)", *cg.NetChargeableGains, *cg.GrossChargeableGains-*cg.AllowableLossesIncludingBroughtForward),
		})
	}

	return res
}

// DeclarationOrNil returns the declaration section, or nil when absent.
func (d *CT600Data) DeclarationOrNil() *Declaration {
	if d == nil {
		return nil
	}
	return d.Declaration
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
