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
