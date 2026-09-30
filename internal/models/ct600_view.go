package models

// BuildCT600View constructs the rendering view for a CT600 filing from the
// raw submission request. The combined accounts/computations/CT600 document
// is rendered from an AccountsRequest-shaped view, so the CT600 request is
// mapped onto that shape first.
func BuildCT600View(req CT600Request, companyName string) (AccountsView, error) {
	accountsReq := AccountsRequest{
		CompanyNumber:       req.CompanyNumber,
		CompanyName:         companyName,
		UTR:                 req.UTR,
		Period:              req.Period,
		Declarant:           req.Declarant,
		Address:             req.Address,
		PrincipalActivities: req.PrincipalActivities,
		FirstYear:           req.FirstYear,
		AccountsType:        req.AccountsType,
		Financials:          req.Financials,
		CT600:               req.CT600,
	}

	view, err := BuildAccountsView(accountsReq)
	if err != nil {
		return AccountsView{}, err
	}
	// A corporation tax filing always carries the profit and loss account:
	// HMRC expects the accounts attachment to reconcile with the figures on
	// the CT600, and FRS 105 micro-entity accounts are incomplete without it.
	view.IncludePL = true
	view.CompanyName = companyName
	return view, nil
}
