package api

import (
	"encoding/json"
	"net/http"

	"kea-api/internal/models"
	"kea-api/internal/service"
)

// HandlePreviewAccounts renders accounts.html with comprehensive mock data so
// every field in the template can be visually verified without a real filing.
// The HTML is written directly to the response (no JSON wrapper).
//
// GET /preview/accounts
func (api *API) HandlePreviewAccounts(w http.ResponseWriter, r *http.Request) {
	view := mockAccountsView()

	if view.CT600 == nil {
		view.CT600 = &models.CT600Data{}
	}
	if view.Comp.TotalProfitsChargeable > 0 {
		err := service.CalculateCT600Tax(view.Dates.PeriodStart, view.Dates.PeriodEnd, view.Comp.TotalProfitsChargeable, view.CT600)
		if err != nil {
			http.Error(w, "tax calculation error: "+err.Error(), http.StatusInternalServerError)
			return
		}
	}

	html, err := api.Renderer.GenerateAccountsHTML(&view)
	if err != nil {
		http.Error(w, "template render error: "+err.Error(), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/xhtml+xml; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(html))
}

// HandlePreviewCHAccounts renders ch_accounts.html with comprehensive mock data
// so every field in the template can be visually verified without a real filing.
// The HTML is written directly to the response (no JSON wrapper).
// The include_pl query parameter (default: true) controls whether the P&L
// section is included in the rendered output.
//
// GET /preview/ch-accounts?include_pl=true
func (api *API) HandlePreviewCHAccounts(w http.ResponseWriter, r *http.Request) {
	view := mockAccountsView()

	// Default to including P&L unless explicitly disabled.
	includePL := r.URL.Query().Get("include_pl") != "false"
	view.IncludePL = includePL

	html, err := api.Renderer.GenerateCHAccountsHTML(&view)
	if err != nil {
		http.Error(w, "template render error: "+err.Error(), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/xhtml+xml; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(html))
}

// HandlePreviewIXBRL accepts a JSON request with company financial data and
// returns a fully rendered iXBRL HTML document.  This endpoint is useful for
// testing iXBRL generation with arbitrary data without going through the full
// filing pipeline.
//
// POST /preview/ixbrl
func (api *API) HandlePreviewIXBRL(w http.ResponseWriter, r *http.Request) {
	var payload models.AccountsView
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		writeJSON(w, http.StatusBadRequest, models.ApiResponse{
			Success: false,
			Error:   &models.ApiError{Code: "invalid_request", Message: err.Error()},
		})
		return
	}

	if payload.CompanyName == "" {
		writeJSON(w, http.StatusBadRequest, models.ApiResponse{
			Success: false,
			Error:   &models.ApiError{Code: "invalid_request", Message: "company_name is required"},
		})
		return
	}

	if payload.CT600 == nil {
		payload.CT600 = &models.CT600Data{}
	}
	if payload.Comp.TotalProfitsChargeable > 0 {
		err := service.CalculateCT600Tax(payload.Dates.PeriodStart, payload.Dates.PeriodEnd, payload.Comp.TotalProfitsChargeable, payload.CT600)
		if err != nil {
			http.Error(w, "tax calculation error: "+err.Error(), http.StatusInternalServerError)
			return
		}
	}

	html, err := api.Renderer.GenerateAccountsHTML(&payload)
	if err != nil {
		http.Error(w, "template render error: "+err.Error(), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/xhtml+xml; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(html))
}



func ptr[T any](v T) *T { return &v }

// mockAccountsView returns an AccountsView populated with realistic sample
// values that exercise every field in accounts.html.
func mockAccountsView() models.AccountsView {
	return models.AccountsView{
		// ── Company identity ──────────────────────────────────────────────
		CompanyName:   "Acme Widgets Limited",
		CompanyNumber: "12345678",
		UTR:           "1234567890",

		// ── Filing metadata ───────────────────────────────────────────────
		FiledAt:      "2025-01-15",
		ApprovalDate: "15 January 2025",

		// ── Registered office ─────────────────────────────────────────────
		Address: &models.Address{
			Line1:      "10 Commerce Street",
			Line2:      "Suite 4B",
			Line3:      "Northgate Business Park",
			City:       "Manchester",
			PostalCode: "M1 1AA",
		},

		// ── Activities / dormancy ─────────────────────────────────────────
		PrincipalActivities: "Manufacture and sale of industrial widgets",
		IsDormant:           false,

		// ── Director ──────────────────────────────────────────────────────
		DirectorName:   "Jane Doe",
		DirectorStatus: "Director",

		// ── Period dates ──────────────────────────────────────────────────
		Dates: models.AccountsDateFields{
			PeriodStart:    "2024-01-01",
			PeriodEnd:      "2024-12-31",
			PriorYearStart: "2023-01-01",
			PriorYearEnd:   "2023-12-31",

			PeriodStartShort: "1.1.24",
			PeriodEndShort:   "31.12.24",

			PeriodStartLong: "01 January 2024",
			PeriodEndLong:   "31 December 2024",
			PeriodEndEN:     "31 December 2024",

			PeriodStartSlash: "01/01/2024",
			PeriodEndSlash:   "31/12/2024",

			CurrentYear: "2024",
			PriorYear:   "2023",
		},

		// ── Profit and Loss – current year ────────────────────────────────
		PL: models.PLView{
			Turnover:               250000,
			OtherIncome:            5000,
			StaffCosts:             80000,
			OtherOperatingExpenses: 45000,
			TaxCharge:              9500,
			ProfitForPeriod:        120500,
		},

		// ── Profit and Loss – prior year ──────────────────────────────────
		PLPrior: models.PLView{
			Turnover:               220000,
			OtherIncome:            3000,
			StaffCosts:             75000,
			OtherOperatingExpenses: 40000,
			TaxCharge:              8200,
			ProfitForPeriod:        99800,
		},

		// ── Balance sheet – current year ──────────────────────────────────
		BS: models.BSView{
			FixedAssets:            35000,
			CurrentAssets:          180000,
			CreditorsWithinOneYear: 25000,
			NetCurrentAssets:       155000,
			TotalNetAssets:         190000,
			TotalEquity:            190000,
		},

		// ── Balance sheet – prior year ────────────────────────────────────
		BSPrior: models.BSView{
			FixedAssets:            40000,
			CurrentAssets:          160000,
			CreditorsWithinOneYear: 30000,
			NetCurrentAssets:       130000,
			TotalNetAssets:         170000,
			TotalEquity:            170000,
		},

		// ── Employees ─────────────────────────────────────────────────────
		AverageEmployees: 8,

		// ── Off-balance-sheet disclosure ──────────────────────────────────
		OffBalanceSheetDisclosure: "No",

		// ── Computations section ──────────────────────────────────────────
		Comp: models.ComputationsView{
			GrossProfit:      205000,
			InterestReceived: 1500,

			DirectorsPension:      10000,
			DirectorsRemuneration: 48000,
			BankCharges:           500,
			Insurance:             1200,
			TravelSubsistence:     2300,
			AdminExpenses:         8000,
			SundryExpenses:        2500,
			TotalExpenses:         72500,

			ProfitBeforeTax:          130000,
			LossOnSaleOfFixedAssets:  0,
			NonTradeInterestReceived: 1500,
			NetCapitalAllowances:     5000,
			AdjustedTradingProfit:    123500,

			NetTradingProfits:            123500,
			ProfitsFromNonTradingLoan:    1500,
			ProfitsBeforeOtherDeductions: 125000,
			TotalProfitsChargeable:       124500,
		},

		// ── CT600 data ────────────────────────────────────────────────────
		CT600: mockCT600Data(),
	}
}

// mockCT600Data returns a CT600Data struct with sample values for all major
// sections so every rendered box in the CT600 portion of accounts.html is
// populated.
func mockCT600Data() *models.CT600Data {
	return &models.CT600Data{
		CompanyInfo: &models.CompanyInfo{
			CompanyName:   ptr("Acme Widgets Limited"),
			TypeOfCompany: ptr("Private limited by shares"),
		},

		AboutThisReturn: &models.AboutThisReturn{
			RepaymentsThisPeriod:                         ptr(false),
			MakingMoreThanOneReturnNow:                   ptr(false),
			EstimatedFigures:                             ptr(false),
			CompanyPartOfGroupNotSmall:                   ptr(false),
			NoticeOfDisclosableAvoidanceSchemes:          ptr(false),
			CompensatingAdjustmentClaimed:                ptr(false),
			CompanyQualifiesForSMEExemption:              ptr(true),
			AttachedAccountsAndComputationsForThisPeriod: ptr(true),
		},

		Income: &models.Income{
			BankInterestAndNonTradingProfits: ptr(1500.0),
			IncomeTaxDeducted:                ptr(300.0),
		},

		ChargeableGains: &models.ChargeableGains{
			GrossChargeableGains:                   ptr(0.0),
			AllowableLossesIncludingBroughtForward: ptr(0.0),
			NetChargeableGains:                     ptr(0.0),
		},

		DeductionsAndReliefs: &models.DeductionsAndReliefs{
			QualifyingDonations: ptr(500.0),
		},

		TaxCalculation: &models.TaxCalculation{
			FY1:           ptr(2024),
			FY1Profit1:    ptr(124500.0),
			FY1RateOfTax1: ptr(25.0),
		},

		ReliefsAndDeductions: &models.ReliefsAndDeductions{
			DoubleTaxationRelief: ptr(0.0),
		},

		TaxReconciliation: &models.TaxReconciliation{
			IncomeTaxDeductedFromGrossIncome:              ptr(300.0),
			SelfAssessmentBeforeRestitutionAndCoronavirus: ptr(31125.0),
			TaxAlreadyPaid: ptr(31125.0),
		},

		Indicators: &models.Indicators{
			ExportYesGoods:                        ptr(true),
			ExportYesServices:                     ptr(false),
			ExportNoNeither:                       ptr(false),
			NumberOf51PercentGroupCompanies:       ptr(0),
			ShouldHaveMadeInstalmentPaymentsLarge: ptr(false),
		},

		CapitalAllowances: &models.CapitalAllowances{
			AnnualInvestmentAllowance: ptr(5000.0),
			MachineryAndPlantMainPool: ptr(5000.0),
		},

		LossesDeficitsAndExcessAmounts: &models.LossesDeficitsAndExcessAmounts{
			LossesOfTradesWhollyOrPartlyInUK: ptr(0.0),
		},

		OverpaymentsAndRepayments: &models.OverpaymentsAndRepayments{
			SmallRepayments:           ptr(false),
			RepaymentOfCorporationTax: ptr(0.0),
		},

		Declaration: &models.Declaration{
			CompanyName:         ptr("Acme Widgets Limited"),
			NominatedPersonName: ptr("Jane Doe"),
			Date:                ptr("2025-01-15"),
		},

		ExtraFields: &models.ExtraFields{
			CorporationTax:                                 ptr(31125.0),
			CorporationTaxChargeable:                       ptr(31125.0),
			TotalTurnoverFromTrade:                         ptr(250000.0),
			ProfitsBeforeQualifyingDonationsAndGroupRelief: ptr(125000.0),
			TaxOutstanding:                                 ptr(0.0),
			NetCorporationTaxLiability:                     ptr(31125.0),
			SelfAssessmentOfTaxPayable:                     ptr(31125.0),
		},
	}
}
