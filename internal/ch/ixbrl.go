package ch

import (
	"bytes"
	"encoding/xml"
	"log"
	"strconv"
	"strings"

	"kea-api/internal/models"
)

// ExtractPriorYearFinancials parses iXBRL content and extracts current-year
// figures, which become the prior-year column when prefilling a new filing.
// Facts whose contextRef contains "CY" (e.g. "CY", "CY_END",
// "CreditorsWithinOneYear_CY_END") count as current year.
//
// Values are normalised for the formats real Companies House accounts use:
// thousands separators ("67,099", "1.234.567,89") and parentheses for
// negatives ("(1,234)").
func ExtractPriorYearFinancials(ixbrlData []byte) (*models.PriorYear, error) {
	decoder := xml.NewDecoder(bytes.NewReader(ixbrlData))
	decoder.Strict = false // CH iXBRL is XHTML: tolerate entities and loose markup

	var priorYear models.PriorYear

	var inFact bool
	var isFraction bool
	var currentName string
	var currentContext string
	var buf strings.Builder
	var factCount, cyFactCount, numericParseFailures, assignments int

	for {
		tok, err := decoder.Token()
		if err != nil {
			break
		}

		switch se := tok.(type) {
		case xml.StartElement:
			local := strings.ToLower(se.Name.Local)
			if local == "nonfraction" || local == "nonnumeric" {
				inFact = true
				isFraction = local == "nonfraction"
				currentName, currentContext = "", ""
				buf.Reset()
				for _, attr := range se.Attr {
					switch strings.ToLower(attr.Name.Local) {
					case "name":
						currentName = attr.Value
					case "contextref":
						currentContext = attr.Value
					}
				}
			}
		case xml.CharData:
			if inFact {
				buf.Write(se)
			}
		case xml.EndElement:
			local := strings.ToLower(se.Name.Local)
			if local != "nonfraction" && local != "nonnumeric" {
				continue
			}
			inFact = false
			raw := buf.String()

			factCount++
			if !strings.Contains(strings.ToUpper(currentContext), "CY") {
				continue
			}
			cyFactCount++
			val, ok := parseIXValue(raw)
			if !ok {
				if isFraction {
					numericParseFailures++
					log.Printf("ch: ixbrl: unparseable value %q name=%s context=%s", strings.TrimSpace(raw), currentName, currentContext)
				}
				continue
			}
			if assignPriorYear(&priorYear, currentName, currentContext, val) {
				assignments++
			}
		}
	}

	log.Printf("ch: ixbrl extraction scanned facts=%d current-year_contexts=%d numeric_parse_failures=%d assignments=%d parsed bytes=%d",
		factCount, cyFactCount, numericParseFailures, assignments, len(ixbrlData))
	return &priorYear, nil
}

// parseIXValue converts ix fact text content to a float, handling the value
// formats seen in Companies House accounts: thousands separators ("67,099",
// "1.234.567,89") and parentheses for negatives ("(1,234)").
func parseIXValue(raw string) (float64, bool) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return 0, false
	}
	negative := false
	if strings.HasPrefix(s, "(") && strings.HasSuffix(s, ")") {
		negative = true
		s = strings.TrimSpace(s[1 : len(s)-1])
	}
	if strings.HasPrefix(s, "-") {
		negative = !negative
		s = s[1:]
	}
	val, err := strconv.ParseFloat(normalizeThousands(s), 64)
	if err != nil {
		return 0, false
	}
	if negative {
		val = -val
	}
	return val, true
}

// normalizeThousands strips thousands separators, leaving exactly one decimal
// point. Heuristics: with both '.' and ',' present the right-most is the
// decimal separator; a single ',' followed by 1–2 digits is decimal,
// otherwise a thousands separator.
func normalizeThousands(s string) string {
	lastDot := strings.LastIndex(s, ".")
	lastComma := strings.LastIndex(s, ",")
	if lastDot >= 0 && lastComma >= 0 {
		if lastComma > lastDot { // "1.234.567,89"
			s = strings.ReplaceAll(s, ".", "")
			return strings.ReplaceAll(s, ",", ".")
		}
		return strings.ReplaceAll(s, ",", "") // "1,234,567.89"
	}
	if lastComma >= 0 {
		if strings.Count(s, ",") == 1 && len(s)-lastComma-1 <= 2 {
			return strings.Replace(s, ",", ".", 1) // "1234,56"
		}
		return strings.ReplaceAll(s, ",", "") // "67,099"
	}
	return s
}

// assignPriorYear maps one parsed fact onto a PriorYear field and reports
// whether it matched a known financial item. Order matters: aggregates are
// rejected before line items whose names they contain
// ("NetCurrentAssetsLiabilities" contains "currentassets").
func assignPriorYear(py *models.PriorYear, name, contextRef string, val float64) bool {
	tag := strings.ToLower(name)
	if i := strings.Index(tag, ":"); i >= 0 {
		tag = tag[i+1:] // drop taxonomy prefix (core:, uk-gaap:, ns2:, …)
	}
	ctx := strings.ToLower(contextRef)

	// core:Creditors carries the within/after-one-year split in the context
	// id ("CreditorsWithinOneYear_CY_END"), not in the fact name.
	if tag == "creditors" {
		switch {
		case strings.Contains(ctx, "withinoneyear"):
			py.CreditorsWithinOneYear = &val
		case strings.Contains(ctx, "afteroneyear"), strings.Contains(ctx, "aftermorethanoneyear"):
			py.CreditorsAfterOneYear = &val
		default:
			return false
		}
		return true
	}

	var field **float64
	switch {
	case strings.Contains(tag, "netcurrentassets"),
		strings.Contains(tag, "totalassetslesscurrentliabilities"),
		strings.Contains(tag, "netassetsliabilities"),
		strings.Contains(tag, "equity"):
		return false // aggregates, never prefill line items
	case strings.Contains(tag, "fixedassets") && !strings.Contains(tag, "tangible") && !strings.Contains(tag, "intangible") && !strings.Contains(tag, "investment"):
		field = &py.FixedAssets
	case strings.Contains(tag, "currentassets"):
		field = &py.CurrentAssets
	case strings.Contains(tag, "creditorsduewithinoneyear"), strings.Contains(tag, "creditorswithinoneyear"), strings.Contains(tag, "creditorsamountsfallingduewithinoneyear"):
		field = &py.CreditorsWithinOneYear
	case strings.Contains(tag, "creditorsdueafteroneyear"), strings.Contains(tag, "creditorsafteroneyear"), strings.Contains(tag, "creditorsamountsfallingdueafteroneyear"):
		field = &py.CreditorsAfterOneYear
	case strings.Contains(tag, "sharecapital"):
		field = &py.ShareCapital
	case strings.Contains(tag, "memberscapital"):
		field = &py.MembersCapital
	case strings.Contains(tag, "profitlossaccountreserve"), strings.Contains(tag, "profitandlossaccount"):
		field = &py.ProfitAndLossAccount
	case strings.Contains(tag, "turnover"), strings.Contains(tag, "revenue"):
		field = &py.Turnover
	case strings.Contains(tag, "profitlossbeforetax"):
		field = &py.ProfitBeforeTax
	case strings.Contains(tag, "otheroperatingincome"), strings.Contains(tag, "otherincome"):
		field = &py.OtherIncome
	case strings.Contains(tag, "staffcosts"), strings.Contains(tag, "employeecosts"):
		field = &py.StaffCosts
	case strings.Contains(tag, "otheroperatingexpenses"), strings.Contains(tag, "otheroperatingcharges"):
		field = &py.OtherOperatingExpenses
	case strings.Contains(tag, "taxcharge"), strings.Contains(tag, "taxonprofit"), strings.Contains(tag, "taxontarget"):
		field = &py.TaxCharge
	case strings.Contains(tag, "profitlossforperiod"), strings.Contains(tag, "profitloss"):
		field = &py.ProfitForPeriod
	default:
		return false
	}
	*field = &val
	return true
}
