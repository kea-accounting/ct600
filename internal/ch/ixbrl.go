package ch

import (
	"bytes"
	"encoding/xml"
	"log"
	"strconv"
	"strings"

	"kea-api/internal/models"
)

// ExtractPriorYearFinancials parses iXBRL content and extracts prior year figures.
// It uses a simple approach to find the most common context references for the prior year
// and extracts the corresponding non-numeric/numeric values.
func ExtractPriorYearFinancials(ixbrlData []byte) (*models.PriorYear, error) {
	decoder := xml.NewDecoder(bytes.NewReader(ixbrlData))

	var priorYear models.PriorYear

	var inNonFraction bool
	var inNonNumeric bool
	var currentName string
	var currentContext string
	var factCount, cyFactCount, numericParseFailures int

	for {
		t, err := decoder.Token()
		if err != nil {
			break
		}

		switch se := t.(type) {
		case xml.StartElement:
			nameLocal := strings.ToLower(se.Name.Local)
			if nameLocal == "nonfraction" {
				inNonFraction = true
				for _, attr := range se.Attr {
					if strings.ToLower(attr.Name.Local) == "name" {
						currentName = attr.Value
					} else if strings.ToLower(attr.Name.Local) == "contextref" {
						currentContext = attr.Value
					}
				}
			} else if nameLocal == "nonnumeric" {
				inNonNumeric = true
				for _, attr := range se.Attr {
					if strings.ToLower(attr.Name.Local) == "name" {
						currentName = attr.Value
					} else if strings.ToLower(attr.Name.Local) == "contextref" {
						currentContext = attr.Value
					}
				}
			}
		case xml.CharData:
			if inNonFraction || inNonNumeric {
				factCount++
				if strings.Contains(strings.ToUpper(currentContext), "CY") {
					cyFactCount++
					valStr := strings.TrimSpace(string(se))
					val, err := strconv.ParseFloat(valStr, 64)
					if err != nil {
						numericParseFailures++
					}
					if err == nil {
						tag := strings.ToLower(currentName)
						if strings.Contains(tag, "fixedassets") && !strings.Contains(tag, "tangible") {
							priorYear.FixedAssets = &val
						} else if strings.Contains(tag, "currentassets") {
							priorYear.CurrentAssets = &val
						} else if strings.Contains(tag, "creditorsduevwithinoneyear") || strings.Contains(tag, "creditorswithinoneyear") {
							priorYear.CreditorsWithinOneYear = &val
						} else if strings.Contains(tag, "creditorsdueafteroneyear") || strings.Contains(tag, "creditorsafteroneyear") {
							priorYear.CreditorsAfterOneYear = &val
						} else if strings.Contains(tag, "sharecapital") {
							priorYear.ShareCapital = &val
						} else if strings.Contains(tag, "memberscapital") {
							priorYear.MembersCapital = &val
						} else if strings.Contains(tag, "profitlossaccountreserve") {
							priorYear.ProfitAndLossAccount = &val
						} else if strings.Contains(tag, "turnover") {
							priorYear.Turnover = &val
						} else if strings.Contains(tag, "profitlossbeforetax") {
							priorYear.ProfitBeforeTax = &val
						} else if strings.Contains(tag, "otheroperatingincome") || strings.Contains(tag, "otherincome") {
							priorYear.OtherIncome = &val
						} else if strings.Contains(tag, "staffcosts") {
							priorYear.StaffCosts = &val
						} else if strings.Contains(tag, "otheroperatingexpenses") {
							priorYear.OtherOperatingExpenses = &val
						} else if strings.Contains(tag, "taxontarget") || strings.Contains(tag, "taxcharge") || strings.Contains(tag, "taxonprofit") {
							priorYear.TaxCharge = &val
						} else if strings.Contains(tag, "profitlossforperiod") || strings.Contains(tag, "profitloss") {
							priorYear.ProfitForPeriod = &val
						}
					}
				}
			}
		case xml.EndElement:
			nameLocal := strings.ToLower(se.Name.Local)
			if nameLocal == "nonfraction" {
				inNonFraction = false
				currentName = ""
				currentContext = ""
			} else if nameLocal == "nonnumeric" {
				inNonNumeric = false
				currentName = ""
				currentContext = ""
			}
		}
	}

	log.Printf("ch: ixbrl extraction scanned facts=%d current-year_contexts=%d numeric_parse_failures=%d parsed bytes=%d",
		factCount, cyFactCount, numericParseFailures, len(ixbrlData))
	return &priorYear, nil
}
