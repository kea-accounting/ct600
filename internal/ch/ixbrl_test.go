package ch_test

import (
	"testing"

	"kea-api/internal/ch"
)

func TestExtractPriorYearFinancials(t *testing.T) {
	ixbrlData := []byte(`
		<html xmlns:ix="http://www.xbrl.org/2008/inlineXBRL">
			<body>
				<ix:nonFraction name="uk-core:FixedAssets" contextRef="CY">1000.50</ix:nonFraction>
				<ix:nonFraction name="uk-core:CurrentAssets" contextRef="CY">500.25</ix:nonFraction>
				<ix:nonFraction name="uk-core:Turnover" contextRef="CY">2000.00</ix:nonFraction>
				<ix:nonFraction name="uk-core:FixedAssets" contextRef="PY">900.00</ix:nonFraction>
			</body>
		</html>
	`)

	priorYear, err := ch.ExtractPriorYearFinancials(ixbrlData)
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}

	if priorYear.FixedAssets == nil || *priorYear.FixedAssets != 1000.50 {
		t.Errorf("expected FixedAssets to be 1000.50, got %v", priorYear.FixedAssets)
	}
	if priorYear.CurrentAssets == nil || *priorYear.CurrentAssets != 500.25 {
		t.Errorf("expected CurrentAssets to be 500.25, got %v", priorYear.CurrentAssets)
	}
	if priorYear.Turnover == nil || *priorYear.Turnover != 2000.00 {
		t.Errorf("expected Turnover to be 2000.00, got %v", priorYear.Turnover)
	}
}

func TestExtractPriorYearFinancials_AllFields(t *testing.T) {
	ixbrlData := []byte(`
		<html xmlns:ix="http://www.xbrl.org/2008/inlineXBRL">
			<body>
				<ix:nonFraction name="uk-core:FixedAssets" contextRef="CY">10000</ix:nonFraction>
				<ix:nonFraction name="uk-core:CurrentAssets" contextRef="CY">5000</ix:nonFraction>
				<ix:nonFraction name="uk-core:CreditorsWithinOneYear" contextRef="CY">2000</ix:nonFraction>
				<ix:nonFraction name="uk-core:CreditorsAfterOneYear" contextRef="CY">3000</ix:nonFraction>
				<ix:nonFraction name="uk-core:ShareCapital" contextRef="CY">100</ix:nonFraction>
				<ix:nonFraction name="uk-core:MembersCapital" contextRef="CY">500</ix:nonFraction>
				<ix:nonFraction name="uk-core:ProfitLossAccountReserve" contextRef="CY">8000</ix:nonFraction>
				<ix:nonFraction name="uk-core:Turnover" contextRef="CY">20000</ix:nonFraction>
				<ix:nonFraction name="uk-core:ProfitLossBeforeTax" contextRef="CY">15000</ix:nonFraction>
				<ix:nonFraction name="uk-core:OtherOperatingIncome" contextRef="CY">1000</ix:nonFraction>
				<ix:nonFraction name="uk-core:StaffCosts" contextRef="CY">5000</ix:nonFraction>
				<ix:nonFraction name="uk-core:OtherOperatingExpenses" contextRef="CY">3000</ix:nonFraction>
				<ix:nonFraction name="uk-core:TaxCharge" contextRef="CY">2000</ix:nonFraction>
				<ix:nonFraction name="uk-core:ProfitLossForPeriod" contextRef="CY">13000</ix:nonFraction>
			</body>
		</html>
	`)

	priorYear, err := ch.ExtractPriorYearFinancials(ixbrlData)
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}

	assertField(t, "FixedAssets", priorYear.FixedAssets, 10000)
	assertField(t, "CurrentAssets", priorYear.CurrentAssets, 5000)
	assertField(t, "CreditorsWithinOneYear", priorYear.CreditorsWithinOneYear, 2000)
	assertField(t, "CreditorsAfterOneYear", priorYear.CreditorsAfterOneYear, 3000)
	assertField(t, "ShareCapital", priorYear.ShareCapital, 100)
	assertField(t, "MembersCapital", priorYear.MembersCapital, 500)
	assertField(t, "ProfitAndLossAccount", priorYear.ProfitAndLossAccount, 8000)
	assertField(t, "Turnover", priorYear.Turnover, 20000)
	assertField(t, "ProfitBeforeTax", priorYear.ProfitBeforeTax, 15000)
	assertField(t, "OtherIncome", priorYear.OtherIncome, 1000)
	assertField(t, "StaffCosts", priorYear.StaffCosts, 5000)
	assertField(t, "OtherOperatingExpenses", priorYear.OtherOperatingExpenses, 3000)
	assertField(t, "TaxCharge", priorYear.TaxCharge, 2000)
	assertField(t, "ProfitForPeriod", priorYear.ProfitForPeriod, 13000)
}

func TestExtractPriorYearFinancials_IgnoresNonCYContext(t *testing.T) {
	ixbrlData := []byte(`
		<html xmlns:ix="http://www.xbrl.org/2008/inlineXBRL">
			<body>
				<ix:nonFraction name="uk-core:FixedAssets" contextRef="PY">9000</ix:nonFraction>
				<ix:nonFraction name="uk-core:FixedAssets" contextRef="current-year">8000</ix:nonFraction>
			</body>
		</html>
	`)

	priorYear, err := ch.ExtractPriorYearFinancials(ixbrlData)
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}

	if priorYear.FixedAssets != nil {
		t.Errorf("expected FixedAssets to be nil (no CY context), got %v", priorYear.FixedAssets)
	}
}

func TestExtractPriorYearFinancials_EmptyData(t *testing.T) {
	ixbrlData := []byte(`<html><body></body></html>`)

	priorYear, err := ch.ExtractPriorYearFinancials(ixbrlData)
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}

	if priorYear.FixedAssets != nil || priorYear.CurrentAssets != nil || priorYear.Turnover != nil {
		t.Errorf("expected all fields to be nil for empty data")
	}
}

func TestExtractPriorYearFinancials_MalformedXML(t *testing.T) {
	ixbrlData := []byte(`not valid xml at all`)

	priorYear, err := ch.ExtractPriorYearFinancials(ixbrlData)
	if err != nil {
		t.Fatalf("expected no error for malformed XML (parser just stops), got %v", err)
	}

	if priorYear == nil {
		t.Fatal("expected non-nil priorYear even for malformed XML")
	}
}

func TestExtractPriorYearFinancials_NonNumericElements(t *testing.T) {
	ixbrlData := []byte(`
		<html xmlns:ix="http://www.xbrl.org/2008/inlineXBRL">
			<body>
				<ix:nonNumeric name="uk-core:CompanyName" contextRef="CY">Test Company</ix:nonNumeric>
			</body>
		</html>
	`)

	priorYear, err := ch.ExtractPriorYearFinancials(ixbrlData)
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}

	if priorYear == nil {
		t.Fatal("expected non-nil priorYear")
	}
}

func assertField(t *testing.T, name string, val *float64, expected float64) {
	t.Helper()
	if val == nil {
		t.Errorf("expected %s to be %v, got nil", name, expected)
		return
	}
	if *val != expected {
		t.Errorf("expected %s to be %v, got %v", name, expected, *val)
	}
}

func TestExtractPriorYearFinancials_ThousandsSeparators(t *testing.T) {
	ixbrlData := []byte(`
		<html xmlns:ix="http://www.xbrl.org/2008/inlineXBRL">
			<body>
				<ix:nonFraction name="core:CurrentAssets" contextRef="CY_END" format="ixt2:numdotdecimal">67,099</ix:nonFraction>
				<ix:nonFraction name="core:Turnover" contextRef="CY" format="ixt2:numdotdecimal">1,234,567</ix:nonFraction>
				<ix:nonFraction name="core:ProfitLossBeforeTax" contextRef="CY_END" format="ixt2:numdotdecimal">(1,234)</ix:nonFraction>
				<ix:nonFraction name="core:StaffCosts" contextRef="CY" format="ixt2:numdotdecimal">1,234.56</ix:nonFraction>
			</body>
		</html>
	`)

	priorYear, err := ch.ExtractPriorYearFinancials(ixbrlData)
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}

	assertField(t, "CurrentAssets", priorYear.CurrentAssets, 67099)
	assertField(t, "Turnover", priorYear.Turnover, 1234567)
	assertField(t, "ProfitBeforeTax", priorYear.ProfitBeforeTax, -1234)
	assertField(t, "StaffCosts", priorYear.StaffCosts, 1234.56)
}

func TestExtractPriorYearFinancials_AggregatesDoNotCorruptLineItems(t *testing.T) {
	ixbrlData := []byte(`
		<html xmlns:ix="http://www.xbrl.org/2008/inlineXBRL">
			<body>
				<ix:nonFraction name="core:CurrentAssets" contextRef="CY_END" format="ixt2:numdotdecimal">67,099</ix:nonFraction>
				<ix:nonFraction name="core:NetCurrentAssetsLiabilities" contextRef="CY_END" format="ixt2:numdotdecimal">42,685</ix:nonFraction>
				<ix:nonFraction name="core:TotalAssetsLessCurrentLiabilities" contextRef="CY_END" format="ixt2:numdotdecimal">42,685</ix:nonFraction>
				<ix:nonFraction name="core:Equity" contextRef="CY_END" format="ixt2:numdotdecimal">42,685</ix:nonFraction>
			</body>
		</html>
	`)

	priorYear, err := ch.ExtractPriorYearFinancials(ixbrlData)
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}

	assertField(t, "CurrentAssets", priorYear.CurrentAssets, 67099)
}

func TestExtractPriorYearFinancials_CreditorsSplitByContext(t *testing.T) {
	ixbrlData := []byte(`
		<html xmlns:ix="http://www.xbrl.org/2008/inlineXBRL">
			<body>
				<ix:nonFraction name="core:Creditors" contextRef="CreditorsWithinOneYear_CY_END" format="ixt2:numdotdecimal">24,414</ix:nonFraction>
				<ix:nonFraction name="core:Creditors" contextRef="CreditorsAfterOneYear_CY_END" format="ixt2:numdotdecimal">3,000</ix:nonFraction>
			</body>
		</html>
	`)

	priorYear, err := ch.ExtractPriorYearFinancials(ixbrlData)
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}

	assertField(t, "CreditorsWithinOneYear", priorYear.CreditorsWithinOneYear, 24414)
	assertField(t, "CreditorsAfterOneYear", priorYear.CreditorsAfterOneYear, 3000)
}
