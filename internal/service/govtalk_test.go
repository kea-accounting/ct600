package service

import (
	"bytes"
	"encoding/xml"
	"kea-api/internal/models"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBuildGovTalkMessage(t *testing.T) {
	t.Run("successfully builds message with valid payload", func(t *testing.T) {
		turnover := 50000.0
		payload := models.CT600Request{
			CompanyNumber: "12345678",
			UTR:           "1234567890",
			Period:        models.Period{End: "2025-03-31"},
			Financials: &models.Financials{
				ProfitAndLoss: &models.ProfitAndLoss{
					Turnover: &turnover,
				},
			},
		}

		ctData := &models.CT600Data{}

		result, err := BuildGovTalkMessage(payload, ctData, "<html />", "<html />")
		require.NoError(t, err)

		var parsedMsg GovTalkMessage
		err = xml.Unmarshal(result, &parsedMsg)
		require.NoError(t, err)

		assert.Equal(t, "http://www.govtalk.gov.uk/CM/envelope", parsedMsg.Xmlns)
		assert.Equal(t, "2.0", parsedMsg.EnvelopeVersion)
		assert.Equal(t, "HMRC-CT-CT600", parsedMsg.Header.MessageDetails.Class)
		assert.Equal(t, "request", parsedMsg.Header.MessageDetails.Qualifier)
		assert.Equal(t, "submit", parsedMsg.Header.MessageDetails.Function)
		assert.Equal(t, "XML", parsedMsg.Header.MessageDetails.Transformation)
		assert.Equal(t, 0, parsedMsg.Header.MessageDetails.GatewayTest)

		assert.Equal(t, "HMRC", parsedMsg.GovTalkDetails.TargetDetails.Organisation)

		assert.Equal(t, "http://www.govtalk.gov.uk/taxation/CT/5", parsedMsg.Body.IRenvelope.Xmlns)
		assert.Equal(t, HMRCWholePound(50000.0), parsedMsg.Body.IRenvelope.TaxReturn.Turnover.Total)
		assert.Equal(t, "2025-03-31", parsedMsg.Body.IRenvelope.IRheader.PeriodEnd)
		assert.Equal(t, "GBP", parsedMsg.Body.IRenvelope.IRheader.DefaultCurrency)
		assert.Equal(t, "Company", parsedMsg.Body.IRenvelope.IRheader.Sender)

		assert.Equal(t, "generic", parsedMsg.Body.IRenvelope.IRheader.IRmark.Type)
		assert.NotEmpty(t, parsedMsg.Body.IRenvelope.IRheader.IRmark.Value)

		assert.Equal(t, "new", parsedMsg.Body.IRenvelope.TaxReturn.ReturnType)
		assert.Equal(t, "12345678", parsedMsg.Body.IRenvelope.TaxReturn.CompanyInfo.RegistrationNumber)
		assert.Equal(t, "1234567890", parsedMsg.Body.IRenvelope.TaxReturn.CompanyInfo.Reference)

		assert.Equal(t, "yes", parsedMsg.Body.IRenvelope.TaxReturn.ReturnInfo.Accounts.ThisPeriodAccounts)
		assert.Equal(t, "yes", parsedMsg.Body.IRenvelope.TaxReturn.ReturnInfo.Computations.ThisPeriodComputations)

		assert.NotNil(t, parsedMsg.Body.IRenvelope.TaxReturn.AttachedFiles)
	})

	t.Run("successfully builds message with empty turnover", func(t *testing.T) {
		payload := models.CT600Request{
			CompanyNumber: "12345678",
			UTR:           "1234567890",
			Period:        models.Period{End: "2025-03-31"},
			Financials: &models.Financials{
				ProfitAndLoss: &models.ProfitAndLoss{},
			},
		}

		ctData := &models.CT600Data{}

		result, err := BuildGovTalkMessage(payload, ctData, "", "")
		require.NoError(t, err)

		var parsedMsg GovTalkMessage
		err = xml.Unmarshal(result, &parsedMsg)
		require.NoError(t, err)

		assert.Equal(t, HMRCWholePound(0.0), parsedMsg.Body.IRenvelope.TaxReturn.Turnover.Total)
		assert.NotEmpty(t, parsedMsg.Body.IRenvelope.IRheader.IRmark.Value)

		assert.Equal(t, "Not within charge to CT", parsedMsg.Body.IRenvelope.TaxReturn.ReturnInfo.Accounts.NoAccountsReason)
		assert.Equal(t, "Not within charge to CT", parsedMsg.Body.IRenvelope.TaxReturn.ReturnInfo.Computations.NoComputationsReason)
		assert.Nil(t, parsedMsg.Body.IRenvelope.TaxReturn.AttachedFiles)
	})

	t.Run("successfully builds message with completely nil financials", func(t *testing.T) {
		payload := models.CT600Request{
			CompanyNumber: "12345678",
			UTR:           "1234567890",
			Period:        models.Period{End: "2025-03-31"},
		}

		ctData := &models.CT600Data{}

		result, err := BuildGovTalkMessage(payload, ctData, "", "")
		require.NoError(t, err)

		var parsedMsg GovTalkMessage
		err = xml.Unmarshal(result, &parsedMsg)
		require.NoError(t, err)

		assert.Equal(t, HMRCWholePound(0.0), parsedMsg.Body.IRenvelope.TaxReturn.Turnover.Total)
	})

	t.Run("sets UTR in both GovTalkDetails and IRheader Keys", func(t *testing.T) {
		payload := models.CT600Request{
			CompanyNumber: "12345678",
			UTR:           "1234567890",
			Period:        models.Period{End: "2025-03-31"},
		}

		result, err := BuildGovTalkMessage(payload, nil, "", "")
		require.NoError(t, err)

		var parsedMsg GovTalkMessage
		err = xml.Unmarshal(result, &parsedMsg)
		require.NoError(t, err)

		require.Len(t, parsedMsg.GovTalkDetails.Keys.TaxReference, 1)
		assert.Equal(t, "UTR", parsedMsg.GovTalkDetails.Keys.TaxReference[0].Type)
		assert.Equal(t, "1234567890", parsedMsg.GovTalkDetails.Keys.TaxReference[0].Value)

		require.Len(t, parsedMsg.Body.IRenvelope.IRheader.Keys.TaxReference, 1)
		assert.Equal(t, "UTR", parsedMsg.Body.IRenvelope.IRheader.Keys.TaxReference[0].Type)
		assert.Equal(t, "1234567890", parsedMsg.Body.IRenvelope.IRheader.Keys.TaxReference[0].Value)
	})

	t.Run("sets declaration defaults", func(t *testing.T) {
		payload := models.CT600Request{
			CompanyNumber: "12345678",
			UTR:           "1234567890",
			Period:        models.Period{End: "2025-03-31"},
		}

		result, err := BuildGovTalkMessage(payload, nil, "", "")
		require.NoError(t, err)

		var parsedMsg GovTalkMessage
		err = xml.Unmarshal(result, &parsedMsg)
		require.NoError(t, err)

		assert.Equal(t, "yes", parsedMsg.Body.IRenvelope.TaxReturn.Declaration.AcceptDeclaration)
		assert.Equal(t, "Company Director", parsedMsg.Body.IRenvelope.TaxReturn.Declaration.Name)
		assert.Equal(t, "Director", parsedMsg.Body.IRenvelope.TaxReturn.Declaration.Status)
	})

	t.Run("sets period covered from payload", func(t *testing.T) {
		payload := models.CT600Request{
			CompanyNumber: "12345678",
			UTR:           "1234567890",
			Period:        models.Period{Start: "2024-04-01", End: "2025-03-31"},
		}

		result, err := BuildGovTalkMessage(payload, nil, "", "")
		require.NoError(t, err)

		var parsedMsg GovTalkMessage
		err = xml.Unmarshal(result, &parsedMsg)
		require.NoError(t, err)

		assert.Equal(t, "2024-04-01", parsedMsg.Body.IRenvelope.TaxReturn.CompanyInfo.PeriodCovered.From)
		assert.Equal(t, "2025-03-31", parsedMsg.Body.IRenvelope.TaxReturn.CompanyInfo.PeriodCovered.To)
	})

	t.Run("apportions tax using financial-year rates", func(t *testing.T) {
		turnover := 100000.0
		payload := models.CT600Request{
			CompanyNumber: "12345678",
			UTR:           "1234567890",
			Period:        models.Period{Start: "2024-04-01", End: "2025-03-31"},
			Financials: &models.Financials{
				ProfitAndLoss: &models.ProfitAndLoss{
					Turnover: &turnover,
				},
			},
		}

		result, err := BuildGovTalkMessage(payload, nil, "", "")
		require.NoError(t, err)

		var parsedMsg GovTalkMessage
		err = xml.Unmarshal(result, &parsedMsg)
		require.NoError(t, err)

		// FY2025: £100k sits between the apportioned small-profits (£50k)
		// and upper (£250k) limits, so marginal relief applies:
		// 100000*25% − (250000−100000)*3/200 = 22750.
		assert.Equal(t, HMRCDecimal(25000.0), *parsedMsg.Body.IRenvelope.TaxReturn.TaxCalc.CorporationTax) // box 430
		assert.Equal(t, HMRCDecimal(22750.0), parsedMsg.Body.IRenvelope.TaxReturn.TaxCalc.NetCorporationTaxChargeable)
		assert.Equal(t, HMRCDecimal(22750.0), parsedMsg.Body.IRenvelope.TaxReturn.TaxOutstanding.TaxPayable)
	})

	t.Run("truncates whole-pound boxes that carry pence", func(t *testing.T) {
		turnover := 15158.59
		payload := models.CT600Request{
			CompanyNumber: "12345678",
			UTR:           "1234567890",
			Period:        models.Period{Start: "2024-04-01", End: "2025-03-31"},
			Financials: &models.Financials{
				ProfitAndLoss: &models.ProfitAndLoss{
					Turnover: &turnover,
				},
			},
		}

		result, err := BuildGovTalkMessage(payload, nil, "", "")
		require.NoError(t, err)

		// HMRC's CT schema restricts whole-pound boxes to the pattern `.*\.00`.
		// Pence are truncated rather than rounded so the XML matches the
		// printed form the declarant signs.
		assert.Contains(t, string(result), "<Total>15158.00</Total>")
		assert.NotContains(t, string(result), "<Total>15159.00</Total>")
		assert.NotContains(t, string(result), "<Profits>15159.00</Profits>")
		assert.NotContains(t, string(result), "15158.59")

		// Pound-and-pence boxes keep their pence.
		assert.NotContains(t, string(result), "<CorporationTax>0.00</CorporationTax>")
	})

	t.Run("truncates rather than rounds, matching the printed form", func(t *testing.T) {
		cases := []struct {
			in   float64
			want string
		}{
			{15158.59, "<Total>15158.00</Total>"},
			{15629.80, "<Total>15629.00</Total>"},
			{999.49, "<Total>999.00</Total>"},
			{0.49, "<Total>0.00</Total>"},
			{15158.00, "<Total>15158.00</Total>"},
		}

		for _, c := range cases {
			var buf bytes.Buffer
			enc := xml.NewEncoder(&buf)
			require.NoError(t, HMRCWholePound(c.in).MarshalXML(enc, xml.StartElement{Name: xml.Name{Local: "Total"}}))
			require.NoError(t, enc.Flush())

			got := buf.String()
			assert.Equal(t, c.want, got, "input %v", c.in)
			assert.NotContains(t, got, ",", "commas never match the schema pattern")
		}
	})
}

// HMRC cross-checks the boxes against each other, so the figures the return
// reports have to reconcile. These assertions are the rules that were being
// broken: the whole chain was fed from a single value, and the apportioned
// financial-year profits were rounded independently of box 315.
func TestBuildGovTalkMessage_BoxArithmetic(t *testing.T) {
	// Parsing into the typed structs keeps the assertions on named fields, so a
	// renamed element fails loudly instead of silently reading the wrong box.
	build := func(t *testing.T, turnover float64, losses *float64, ct *models.CT600Data, period models.Period) CompanyTaxCalculationXML {
		t.Helper()
		fin := &models.Financials{ProfitAndLoss: &models.ProfitAndLoss{Turnover: &turnover}}
		if losses != nil {
			fin.Losses = &models.Losses{BroughtForward: losses}
		}
		out, err := BuildGovTalkMessage(models.CT600Request{
			CompanyNumber: "12345678",
			UTR:           "1234567890",
			Period:        period,
			Financials:    fin,
		}, ct, "", "")
		require.NoError(t, err)

		var msg GovTalkMessage
		require.NoError(t, xml.Unmarshal(out, &msg))
		require.NotNil(t, msg.Body)
		require.NotNil(t, msg.Body.IRenvelope)
		require.NotNil(t, msg.Body.IRenvelope.TaxReturn.TaxCalc)
		return *msg.Body.IRenvelope.TaxReturn.TaxCalc
	}

	t.Run("box 315 equals box 300 minus donations and group relief", func(t *testing.T) {
		unquoted, management := 200.25, 1000.50
		donations, groupRelief, groupReliefCF := 500.60, 300.20, 45.90

		ct := &models.CT600Data{}
		ct.DeductionsAndReliefs = &models.DeductionsAndReliefs{
			LossesOnUnquotedShares:             &unquoted,
			ManagementExpenses:                 &management,
			QualifyingDonations:                &donations,
			GroupRelief:                        &groupRelief,
			GroupReliefForCarriedForwardLosses: &groupReliefCF,
		}

		calc := build(t, 15158.59, nil, ct, models.Period{Start: "2024-04-01", End: "2025-03-31"})

		deref := func(p *HMRCWholePound) float64 {
			if p == nil {
				return 0
			}
			return float64(*p)
		}
		box295 := deref(calc.DeductionsAndReliefs.Total)
		box305 := deref(calc.ChargesAndReliefs.QualifyingDonations)
		box310 := deref(calc.ChargesAndReliefs.GroupRelief)
		box312 := deref(calc.ChargesAndReliefs.GroupReliefForCarriedForwardLosses)

		// [300] = [235] - [295]
		assert.InDelta(t,
			float64(calc.ProfitsBeforeOtherDeductions)-box295,
			float64(calc.ChargesAndReliefs.ProfitsBeforeDonationsAndGroupRelief), 0.001,
			"[300] must equal [235] minus [295]")

		// [315] = [300] - ([305] + [310] + [312])
		assert.InDelta(t,
			float64(calc.ChargesAndReliefs.ProfitsBeforeDonationsAndGroupRelief)-(box305+box310+box312),
			float64(calc.ChargeableProfits), 0.001,
			"[315] must equal [300] minus [305], [310] and [312]")
	})

	t.Run("box 165 equals box 155 minus box 160", func(t *testing.T) {
		losses := 1000.40
		calc := build(t, 15158.59, &losses, &models.CT600Data{},
			models.Period{Start: "2024-04-01", End: "2025-03-31"})

		require.NotNil(t, calc.Income.Trading.LossesBroughtForward)
		assert.InDelta(t,
			float64(calc.Income.Trading.Profits)-float64(*calc.Income.Trading.LossesBroughtForward),
			float64(calc.Income.Trading.NetProfits), 0.001,
			"[165] must equal [155] minus [160]")
	})

	t.Run("box 220 equals box 210 minus box 215", func(t *testing.T) {
		// HMRC rule F013.1. Box 220 was previously accepted as an input, so a
		// caller could report gains that did not equal the two boxes they are
		// derived from and the return would be rejected.
		gross, losses := 500.55, 199.75

		ct := &models.CT600Data{}
		ct.ChargeableGains = &models.ChargeableGains{
			GrossChargeableGains:                   &gross,
			AllowableLossesIncludingBroughtForward: &losses,
		}

		calc := build(t, 15158.59, nil, ct, models.Period{Start: "2024-04-01", End: "2025-03-31"})

		require.NotNil(t, calc.ChargeableGains)
		// 210 and 215 are each truncated to whole pounds before 220 is derived,
		// so 500 - 199 rather than trunc(500.55 - 199.75).
		assert.InDelta(t,
			float64(*calc.ChargeableGains.GrossGains)-float64(*calc.ChargeableGains.AllowableLosses),
			float64(*calc.ChargeableGains.NetChargeableGains), 0.001,
			"[220] must equal [210] minus [215]")
	})

	t.Run("box 235 equals the income boxes net of losses brought forward", func(t *testing.T) {
		// HMRC rule F014.1: [235] = [165] + [170] + [175] + [180] + [185] + [190]
		// + [195] + [200] + [205] + [220] - ([225] + [230]).
		annualPayments := 100.75
		dividends := 200.60
		incomeTaxDeducted := 50.40
		propertyIncome := 75.90
		intangibleGains := 25.30
		tonnage := 10.80
		otherIncome := 15.20
		grossGains, allowableLosses := 500.55, 199.75
		lossesAgainstIncome := 400.70
		nonTradeDeficits := 120.40

		ct := &models.CT600Data{}
		ct.Income = &models.Income{
			AnnualPaymentsNotOtherwiseCharged:      &annualPayments,
			NonExemptDividendsFromNonUKResident:    &dividends,
			IncomeTaxDeducted:                      &incomeTaxDeducted,
			NonTradingGainsOnIntangibleFixedAssets: &intangibleGains,
			TonnageTaxProfits:                      &tonnage,
			IncomeNotUnderAnyOtherHeading:          &otherIncome,
		}
		ct.ExtraFields = &models.ExtraFields{IncomeFromAPropertyBusiness: &propertyIncome}
		ct.ChargeableGains = &models.ChargeableGains{GrossChargeableGains: &grossGains, AllowableLossesIncludingBroughtForward: &allowableLosses}
		ct.DeductionsAndReliefs = &models.DeductionsAndReliefs{
			LossesBroughtForwardAgainstInvestmentIncome: &lossesAgainstIncome,
			NonTradeDeficitsBroughtForward:              &nonTradeDeficits,
		}

		calc := build(t, 15158.59, nil, ct, models.Period{Start: "2024-04-01", End: "2025-03-31"})

		deref := func(p *HMRCWholePound) float64 {
			if p == nil {
				return 0
			}
			return float64(*p)
		}
		incomeBoxes := deref(calc.Income.NonLoanAnnuitiesAnnualPaymentsDiscounts) +
			deref(calc.Income.NonUKdividends) +
			deref(calc.Income.DeductedIncome) +
			deref(calc.Income.PropertyBusinessIncome) +
			deref(calc.Income.NonTradingGainsIntangibles) +
			deref(calc.Income.TonnageTaxProfits) +
			deref(calc.Income.OtherIncome)

		require.NotNil(t, calc.ChargeableGains)
		require.NotNil(t, calc.DeductionsAndReliefs)
		expected := float64(calc.Income.Trading.NetProfits) +
			deref(calc.Income.NonTradingLoanProfitsAndGains) +
			incomeBoxes +
			float64(*calc.ChargeableGains.NetChargeableGains) -
			(deref(calc.LossesBroughtForward) + deref(calc.NonTradeDeficitsOnLoans))

		assert.InDelta(t, expected, float64(calc.ProfitsBeforeOtherDeductions), 0.001,
			"[235] must equal the income boxes net of [225] and [230]")
	})

	t.Run("apportioned profits sum exactly to box 315", func(t *testing.T) {
		// A period straddling two financial years splits box 315 across boxes
		// 335 and 385. Rounding each slice on its own used to drift a pound away
		// from box 315, which HMRC rejects as [315] != sum of [335] and [385].
		// 167.50 and 501.00 land a slice exactly on half a pound, which is the
		// only way per-slice rounding can push the parts a pound past box 315:
		// the shares always sum to a whole pound, so any drift is bounded by
		// the tie case.
		for _, turnover := range []float64{15158.59, 15629.80, 999.99, 100.65, 1.49, 167.50, 501.00} {
			calc := build(t, turnover, nil, &models.CT600Data{},
				models.Period{Start: "2024-11-01", End: "2025-09-30"})

			fyTotal := float64(calc.CorporationTaxChargeable.FinancialYearOne.Details.Profit)
			if calc.CorporationTaxChargeable.FinancialYearTwo != nil {
				fyTotal += float64(calc.CorporationTaxChargeable.FinancialYearTwo.Details.Profit)
			}
			assert.InDelta(t, float64(calc.ChargeableProfits), fyTotal, 0.001,
				"[315] must equal the sum of [335] and [385] for turnover %v", turnover)
		}
	})
}

func TestBuildSandboxGovTalkMessage(t *testing.T) {
	t.Run("builds sandbox message with GatewayTest flag", func(t *testing.T) {
		turnover := 75000.0
		payload := models.CT600Request{
			CompanyNumber: "12345678",
			UTR:           "1234567890",
			Period:        models.Period{End: "2025-03-31"},
			Financials: &models.Financials{
				ProfitAndLoss: &models.ProfitAndLoss{
					Turnover: &turnover,
				},
			},
		}

		ctData := &models.CT600Data{}
		cfg := &SandboxConfig{
			GatewayUserID:   "CTUser100",
			GatewayPassword: "test_password",
			VendorID:        "1234",
			ProductID:       "Kea API",
			ProductVersion:  "1.0.0",
		}

		result, err := BuildSandboxGovTalkMessage(payload, ctData, "c2FuZGJveF9peGJybA==", "c2FuZGJveF9peGJybA==", cfg)
		require.NoError(t, err)

		var parsedMsg GovTalkMessage
		err = xml.Unmarshal(result, &parsedMsg)
		require.NoError(t, err)

		assert.Equal(t, 1, parsedMsg.Header.MessageDetails.GatewayTest)
		assert.Equal(t, "CTUser100", parsedMsg.Header.SenderDetails.IDAuthentication.SenderID)
		assert.NotNil(t, parsedMsg.Header.SenderDetails.IDAuthentication.Authentication)
		assert.Equal(t, "clear", parsedMsg.Header.SenderDetails.IDAuthentication.Authentication.Method)
		assert.Equal(t, "Principal", parsedMsg.Header.SenderDetails.IDAuthentication.Authentication.Role)
		assert.Equal(t, "test_password", parsedMsg.Header.SenderDetails.IDAuthentication.Authentication.Value)
		assert.Equal(t, HMRCWholePound(75000.0), parsedMsg.Body.IRenvelope.TaxReturn.Turnover.Total)
		assert.Equal(t, "c2FuZGJveF9peGJybA==", parsedMsg.Body.IRenvelope.TaxReturn.AttachedFiles.XBRLSubmission.Accounts.Instance.InlineXBRLDocument.Content)
		assert.NotEmpty(t, parsedMsg.Body.IRenvelope.IRheader.IRmark.Value)

		assert.Equal(t, "1234", parsedMsg.GovTalkDetails.ChannelRouting.Channel.URI)
		assert.Equal(t, "Kea API", parsedMsg.GovTalkDetails.ChannelRouting.Channel.Product)
		assert.Equal(t, "1.0.0", parsedMsg.GovTalkDetails.ChannelRouting.Channel.Version)
	})

	t.Run("builds sandbox message with nil config", func(t *testing.T) {
		payload := models.CT600Request{
			CompanyNumber: "12345678",
			UTR:           "1234567890",
			Period:        models.Period{End: "2025-03-31"},
		}

		ctData := &models.CT600Data{}

		result, err := BuildSandboxGovTalkMessage(payload, ctData, "", "", nil)
		require.NoError(t, err)

		var parsedMsg GovTalkMessage
		err = xml.Unmarshal(result, &parsedMsg)
		require.NoError(t, err)

		assert.Equal(t, 1, parsedMsg.Header.MessageDetails.GatewayTest)
	})

	t.Run("builds sandbox message without UTR", func(t *testing.T) {
		payload := models.CT600Request{
			CompanyNumber: "12345678",
			Period:        models.Period{End: "2025-03-31"},
		}

		ctData := &models.CT600Data{}

		result, err := BuildSandboxGovTalkMessage(payload, ctData, "", "", nil)
		require.NoError(t, err)

		var parsedMsg GovTalkMessage
		err = xml.Unmarshal(result, &parsedMsg)
		require.NoError(t, err)

		assert.Empty(t, parsedMsg.GovTalkDetails.Keys.TaxReference)
		assert.Empty(t, parsedMsg.Body.IRenvelope.IRheader.Keys.TaxReference)
	})

	t.Run("builds sandbox message with nil financials", func(t *testing.T) {
		payload := models.CT600Request{
			CompanyNumber: "12345678",
			UTR:           "1234567890",
			Period:        models.Period{End: "2025-03-31"},
		}

		ctData := &models.CT600Data{}

		result, err := BuildSandboxGovTalkMessage(payload, ctData, "", "", &SandboxConfig{
			GatewayUserID:   "CTUser100",
			GatewayPassword: "pass",
		})
		require.NoError(t, err)

		var parsedMsg GovTalkMessage
		err = xml.Unmarshal(result, &parsedMsg)
		require.NoError(t, err)

		assert.Equal(t, HMRCWholePound(0.0), parsedMsg.Body.IRenvelope.TaxReturn.Turnover.Total)
	})

	t.Run("sets correct GovTalk envelope headers", func(t *testing.T) {
		payload := models.CT600Request{
			CompanyNumber: "12345678",
			UTR:           "1234567890",
			Period:        models.Period{End: "2025-03-31"},
		}

		ctData := &models.CT600Data{}

		result, err := BuildSandboxGovTalkMessage(payload, ctData, "", "", nil)
		require.NoError(t, err)

		var parsedMsg GovTalkMessage
		err = xml.Unmarshal(result, &parsedMsg)
		require.NoError(t, err)

		assert.Equal(t, "http://www.govtalk.gov.uk/CM/envelope", parsedMsg.Xmlns)
		assert.Equal(t, "2.0", parsedMsg.EnvelopeVersion)
		assert.Equal(t, "HMRC-CT-CT600", parsedMsg.Header.MessageDetails.Class)
		assert.Equal(t, "request", parsedMsg.Header.MessageDetails.Qualifier)
		assert.Equal(t, "submit", parsedMsg.Header.MessageDetails.Function)
		assert.Equal(t, "XML", parsedMsg.Header.MessageDetails.Transformation)
		assert.Equal(t, "http://www.govtalk.gov.uk/taxation/CT/5", parsedMsg.Body.IRenvelope.Xmlns)
	})

	t.Run("includes UTR in TaxReference key", func(t *testing.T) {
		payload := models.CT600Request{
			CompanyNumber: "12345678",
			UTR:           "1234567890",
			Period:        models.Period{End: "2025-03-31"},
		}

		ctData := &models.CT600Data{}

		result, err := BuildSandboxGovTalkMessage(payload, ctData, "", "", nil)
		require.NoError(t, err)

		var parsedMsg GovTalkMessage
		err = xml.Unmarshal(result, &parsedMsg)
		require.NoError(t, err)

		require.Len(t, parsedMsg.GovTalkDetails.Keys.TaxReference, 1)
		assert.Equal(t, "UTR", parsedMsg.GovTalkDetails.Keys.TaxReference[0].Type)
		assert.Equal(t, "1234567890", parsedMsg.GovTalkDetails.Keys.TaxReference[0].Value)
	})

	t.Run("sets manifest with correct schema", func(t *testing.T) {
		payload := models.CT600Request{
			CompanyNumber: "12345678",
			UTR:           "1234567890",
			Period:        models.Period{End: "2025-03-31"},
		}

		result, err := BuildSandboxGovTalkMessage(payload, nil, "", "", nil)
		require.NoError(t, err)

		var parsedMsg GovTalkMessage
		err = xml.Unmarshal(result, &parsedMsg)
		require.NoError(t, err)

		assert.Equal(t, "http://www.govtalk.gov.uk/taxation/CT/5", parsedMsg.Body.IRenvelope.IRheader.Manifest.Contains.Reference.Namespace)
		assert.Equal(t, "2022-v1.99", parsedMsg.Body.IRenvelope.IRheader.Manifest.Contains.Reference.SchemaVersion)
		assert.Equal(t, "CompanyTaxReturn", parsedMsg.Body.IRenvelope.IRheader.Manifest.Contains.Reference.TopElementName)
	})

	t.Run("sets company info from CT600Data", func(t *testing.T) {
		companyName := "Test Company Ltd"
		companyType := "6"
		ctData := &models.CT600Data{
			CompanyInfo: &models.CompanyInfo{
				CompanyName:   &companyName,
				TypeOfCompany: &companyType,
			},
		}

		payload := models.CT600Request{
			CompanyNumber: "12345678",
			UTR:           "1234567890",
			Period:        models.Period{End: "2025-03-31"},
		}

		result, err := BuildSandboxGovTalkMessage(payload, ctData, "", "", nil)
		require.NoError(t, err)

		var parsedMsg GovTalkMessage
		err = xml.Unmarshal(result, &parsedMsg)
		require.NoError(t, err)

		assert.Equal(t, "Test Company Ltd", parsedMsg.Body.IRenvelope.TaxReturn.CompanyInfo.CompanyName)
		assert.Equal(t, "12345678", parsedMsg.Body.IRenvelope.TaxReturn.CompanyInfo.RegistrationNumber)
		assert.Equal(t, 6, parsedMsg.Body.IRenvelope.TaxReturn.CompanyInfo.CompanyType)
	})
}

func TestBuildPollMessage(t *testing.T) {
	t.Run("mirrors class, GatewayTest and credentials from the original submission", func(t *testing.T) {
		turnover := 50000.0
		payload := models.CT600Request{
			CompanyNumber: "12345678",
			UTR:           "1234567890",
			Period:        models.Period{End: "2025-03-31"},
			Financials: &models.Financials{
				ProfitAndLoss: &models.ProfitAndLoss{Turnover: &turnover},
			},
		}
		cfg := &SandboxConfig{
			GatewayUserID:   "CTUser100",
			GatewayPassword: "testpass",
		}

		original, err := BuildSandboxGovTalkMessage(payload, &models.CT600Data{}, "", "", cfg)
		require.NoError(t, err)

		pollBytes, err := BuildPollMessage(original, "corr_abc123")
		require.NoError(t, err)

		var poll GovTalkMessage
		require.NoError(t, xml.Unmarshal(pollBytes, &poll))

		assert.Equal(t, "http://www.govtalk.gov.uk/CM/envelope", poll.Xmlns)
		assert.Equal(t, "2.0", poll.EnvelopeVersion)
		assert.Equal(t, "HMRC-CT-CT600", poll.Header.MessageDetails.Class)
		assert.Equal(t, "poll", poll.Header.MessageDetails.Qualifier)
		assert.Equal(t, "corr_abc123", poll.Header.MessageDetails.CorrelationID)
		assert.Equal(t, 1, poll.Header.MessageDetails.GatewayTest)

		// // The poll body must be empty -- no IRenvelope/tax return payload.
		assert.NotContains(t, string(pollBytes), "IRenvelope")
	})

	t.Run("errors on unparseable original payload", func(t *testing.T) {
		_, err := BuildPollMessage([]byte("not xml"), "corr_1")
		assert.Error(t, err)
	})
}

func TestExtractTurnover(t *testing.T) {
	t.Run("returns turnover when present", func(t *testing.T) {
		val := 50000.0
		payload := models.CT600Request{
			Financials: &models.Financials{
				ProfitAndLoss: &models.ProfitAndLoss{Turnover: &val},
			},
		}
		assert.Equal(t, 50000.0, extractTurnover(payload))
	})

	t.Run("returns 0 when financials is nil", func(t *testing.T) {
		payload := models.CT600Request{}
		assert.Equal(t, 0.0, extractTurnover(payload))
	})

	t.Run("returns 0 when turnover is nil", func(t *testing.T) {
		payload := models.CT600Request{
			Financials: &models.Financials{
				ProfitAndLoss: &models.ProfitAndLoss{},
			},
		}
		assert.Equal(t, 0.0, extractTurnover(payload))
	})
}

// HMRC rules F034.4/F041.4 only admit the small profits rate into the
// CorporationTaxChargeable computation for a company of type 0 when
// AssociatedCompanies/StartingOrSmallCompaniesRate is present. Without it the
// gateway rejects the return with errors 9200/9209, which is what happened to
// a small company filed at 19%.
func TestBuildGovTalkMessage_SmallCompaniesRateFlag(t *testing.T) {
	build := func(t *testing.T, taxCalc *models.TaxCalculation, reqCT600 *models.CT600Data) GovTalkMessage {
		t.Helper()
		companyName := "Test Company Ltd"
		companyType := "0"
		ctData := &models.CT600Data{
			CompanyInfo: &models.CompanyInfo{
				CompanyName:   &companyName,
				TypeOfCompany: &companyType,
			},
			TaxCalculation: taxCalc,
		}
		payload := models.CT600Request{
			CompanyNumber: "12345678",
			UTR:           "1234567890",
			Period:        models.Period{Start: "2024-04-01", End: "2025-03-31"},
			CT600:         reqCT600,
		}

		result, err := BuildSandboxGovTalkMessage(payload, ctData, "", "", nil)
		require.NoError(t, err)

		var parsed GovTalkMessage
		require.NoError(t, xml.Unmarshal(result, &parsed))
		return parsed
	}

	fy := func(year, rate, tax float64) *models.TaxCalculation {
		y := int(year)
		p := 50000.0
		return &models.TaxCalculation{
			FY1:           &y,
			FY1Profit1:    &p,
			FY1RateOfTax1: &rate,
			FY1Tax1:       &tax,
		}
	}

	t.Run("small profits rate is qualified by the starting-or-small flag", func(t *testing.T) {
		msg := build(t, fy(2024, 0.19, 9500), nil)

		chargeable := msg.Body.IRenvelope.TaxReturn.TaxCalc.CorporationTaxChargeable
		require.NotNil(t, chargeable.AssociatedCompanies, "the flag must be present or HMRC rejects with 9200")
		require.NotNil(t, chargeable.AssociatedCompanies.StartingOrSmallCompaniesRate)
		assert.Equal(t, "yes", *chargeable.AssociatedCompanies.StartingOrSmallCompaniesRate)
		assert.Equal(t, "2024", chargeable.FinancialYearOne.Year)
	})

	t.Run("main rate needs no qualifying flag", func(t *testing.T) {
		msg := build(t, fy(2024, 0.25, 12500), nil)

		chargeable := msg.Body.IRenvelope.TaxReturn.TaxCalc.CorporationTaxChargeable
		if chargeable.AssociatedCompanies != nil {
			assert.Nil(t, chargeable.AssociatedCompanies.StartingOrSmallCompaniesRate)
		}
	})

	t.Run("associated company counts are still reported alongside the flag", func(t *testing.T) {
		count := 2
		req := &models.CT600Data{
			ExtraFields: &models.ExtraFields{
				NumberOfAssociatedCompaniesInThisPeriod:             &count,
				NumberOfAssociatedCompaniesInTheFirstFinancialYear:  1,
				NumberOfAssociatedCompaniesInTheSecondFinancialYear: 2,
			},
		}
		msg := build(t, fy(2024, 0.19, 9500), req)

		chargeable := msg.Body.IRenvelope.TaxReturn.TaxCalc.CorporationTaxChargeable
		require.NotNil(t, chargeable.AssociatedCompanies)
		require.NotNil(t, chargeable.AssociatedCompanies.StartingOrSmallCompaniesRate)
		require.NotNil(t, chargeable.AssociatedCompanies.ThisPeriod)
		assert.Equal(t, 2, *chargeable.AssociatedCompanies.ThisPeriod)
		require.NotNil(t, chargeable.AssociatedCompanies.AssociatedCompaniesFinancialYears)
		assert.Equal(t, 1, chargeable.AssociatedCompanies.AssociatedCompaniesFinancialYears.FirstYear)
		assert.Equal(t, 2, chargeable.AssociatedCompanies.AssociatedCompaniesFinancialYears.SecondYear)
	})

	// Rule F047.0: box 435 (marginal relief) may only be completed when box
	// 329 is present, for periods ending after 31 March 2023. A company in the
	// marginal band is charged at the main rate, so the rate alone does not
	// carry box 329 and the gateway rejects the return with 9417 without it.
	t.Run("marginal relief at the main rate also carries box 329", func(t *testing.T) {
		calc := fy(2024, 0.25, 12500)
		relief := 218.75
		calc.MarginalReliefForRingFenceTrades = &relief

		msg := build(t, calc, nil)
		taxCalc := msg.Body.IRenvelope.TaxReturn.TaxCalc
		chargeable := taxCalc.CorporationTaxChargeable

		require.NotNil(t, taxCalc.MarginalReliefForRingFenceTrades, "marginal relief must still be reported")
		require.NotNil(t, chargeable.AssociatedCompanies, "box 435 without box 329 is rejected with 9417")
		require.NotNil(t, chargeable.AssociatedCompanies.StartingOrSmallCompaniesRate)
		assert.Equal(t, "yes", *chargeable.AssociatedCompanies.StartingOrSmallCompaniesRate)
	})

	// Rule F220.3: net chargeable tax equals corporation tax less the
	// marginal relief reported in box 435, so the relief cannot simply be
	// dropped from the document without folding it into box 430.
	t.Run("net chargeable tax stays consistent with the reported relief", func(t *testing.T) {
		ct600 := &models.CT600Data{}
		require.NoError(t, CalculateCT600Tax("2025-04-01", "2026-03-31", 55000, 55000, ct600))

		tax := ct600.ExtraFields.CorporationTax
		relief := ct600.TaxCalculation.MarginalReliefForRingFenceTrades
		net := ct600.ExtraFields.CorporationTaxChargeable
		require.NotNil(t, tax)
		require.NotNil(t, relief)
		require.NotNil(t, net)

		// Marginal relief must actually apply for this assertion to mean anything.
		require.Greater(t, *relief, 0.0)
		assert.InDelta(t, *tax-*relief, *net, 0.01, "box 440 must equal box 430 minus box 435")
	})
}
