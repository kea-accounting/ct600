package models

// Extended TrialBalance mapping for the service layer
type TrialBalance struct {
	Turnover               float64
	CostOfSales            float64
	StaffCosts             float64
	OtherOperatingExpenses float64
	Depreciation           float64
}

func derefFloat(f *float64) float64 {
	if f == nil {
		return 0
	}
	return *f
}

// Map helpers
func MapToTrialBalance(p ProfitAndLoss) TrialBalance {
	return TrialBalance{
		Turnover:               derefFloat(p.Turnover),
		CostOfSales:            derefFloat(p.CostOfSales),
		StaffCosts:             derefFloat(p.StaffCosts),
		OtherOperatingExpenses: derefFloat(p.OtherOperatingExpenses),
		Depreciation:           derefFloat(p.Depreciation),
	}
}
