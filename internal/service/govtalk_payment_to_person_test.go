package service

import (
	"bytes"
	"encoding/xml"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"kea-api/internal/models"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// nominatedEnvelope builds a full return carrying the supplied nominated-person
// details, so assertions can be made on the XML that would actually be filed.
func nominatedEnvelope(t *testing.T, op *models.OverpaymentsAndRepayments) []byte {
	t.Helper()
	turnover := 50000.0
	ct := &models.CT600Data{OverpaymentsAndRepayments: op}
	out, err := BuildGovTalkMessage(models.CT600Request{
		CompanyNumber: "12345678",
		UTR:           "1234567890",
		Period:        models.Period{Start: "2024-01-01", End: "2024-12-31"},
		Financials: &models.Financials{
			ProfitAndLoss: &models.ProfitAndLoss{Turnover: &turnover},
		},
	}, ct, "", "")
	require.NoError(t, err)
	return out
}

// nominatedBlock returns the PaymentToPerson block the generated message
// actually carries, or nil when the enclosing OverpaymentsAndRepayments
// element was omitted along with it.
func nominatedBlock(t *testing.T, out []byte) *PaymentToPersonXML {
	t.Helper()
	var msg GovTalkMessage
	require.NoError(t, xml.Unmarshal(out, &msg))
	require.NotNil(t, msg.Body)
	require.NotNil(t, msg.Body.IRenvelope)
	if msg.Body.IRenvelope.TaxReturn.Overpayments == nil {
		return nil
	}
	return msg.Body.IRenvelope.TaxReturn.Overpayments.PaymentToPerson
}

// bankBlock returns the BankAccountDetails block the generated message
// actually carries, or nil when the enclosing OverpaymentsAndRepayments
// element was omitted along with it.
func bankBlock(t *testing.T, out []byte) *BankAccountDetailsXML {
	t.Helper()
	var msg GovTalkMessage
	require.NoError(t, xml.Unmarshal(out, &msg))
	require.NotNil(t, msg.Body)
	require.NotNil(t, msg.Body.IRenvelope)
	if msg.Body.IRenvelope.TaxReturn.Overpayments == nil {
		return nil
	}
	return msg.Body.IRenvelope.TaxReturn.Overpayments.BankAccountDetails
}

func TestBuildGovTalkMessage_BankAccountDetails(t *testing.T) {
	t.Run("reduces a sort code and account number written as on a statement", func(t *testing.T) {
		// The schema's pattern is [0-9]{6} and [0-9]{8}; the separators HMRC
		// prints on bank statements are not permitted in the filed XML.
		out := nominatedEnvelope(t, &models.OverpaymentsAndRepayments{
			BankDetails: &models.BankDetails{
				BankName:                 ptrString("ACME Bank"),
				BranchSortCode:           ptrString("20-00-00"),
				AccountNumber:            ptrString("1234 5678"),
				NameOfAccount:            ptrString("Jane Doe"),
				BuildingSocietyReference: ptrString("BS-123456"),
			},
		})
		details := bankBlock(t, out)
		require.NotNil(t, details)
		assert.Equal(t, "ACME Bank", details.BankName)
		assert.Equal(t, "200000", details.SortCode)
		assert.Equal(t, "12345678", details.AccountNumber)
		assert.Equal(t, "Jane Doe", details.AccountName)
		assert.Equal(t, "BS-123456", details.BuildingSocReference)
	})

	t.Run("omits the block when any mandatory child is missing", func(t *testing.T) {
		// A partial BankAccountDetails is the schema's "Missing child
		// element(s)" failure.
		for _, bd := range []*models.BankDetails{
			{BankName: ptrString("ACME Bank")},
			{BankName: ptrString("ACME Bank"), BranchSortCode: ptrString("200000")},
			{BankName: ptrString("ACME Bank"), BranchSortCode: ptrString("200000"), AccountNumber: ptrString("12345678")},
			{BranchSortCode: ptrString("200000"), AccountNumber: ptrString("12345678"), NameOfAccount: ptrString("Jane Doe")},
			{BankName: ptrString("ACME Bank"), BranchSortCode: ptrString("20000"), AccountNumber: ptrString("12345678"), NameOfAccount: ptrString("Jane Doe")},
			{BankName: ptrString("ACME Bank"), BranchSortCode: ptrString("200000"), AccountNumber: ptrString("1234567"), NameOfAccount: ptrString("Jane Doe")},
		} {
			assert.Nil(t, bankBlock(t, nominatedEnvelope(t, &models.OverpaymentsAndRepayments{BankDetails: bd})))
		}
	})
}

func TestBuildGovTalkMessage_PaymentToPerson(t *testing.T) {
	t.Run("wraps a single-line address into the schema's lines and omits the box 945 status", func(t *testing.T) {
		// This exact address was rejected by HMRC: 49 characters on one Line
		// (maxLength 28, minOccurs 2) plus a status attribute the schema does
		// not declare.
		out := nominatedEnvelope(t, &models.OverpaymentsAndRepayments{
			NominatedPersonStatus:    ptrString("Director"),
			NominatedPersonName:      ptrString("Jane Doe"),
			NominatedPersonAddress:   ptrString("6/735 New South Head Rd, Rose Bay, NSW, Australia"),
			NominatedPersonReference: ptrString("NOM12345"),
		})

		assert.NotContains(t, string(out), "status=",
			"PaymentToPerson declares no attributes; box 945 has nowhere to go in the schema")

		ptp := nominatedBlock(t, out)
		require.NotNil(t, ptp)
		assert.Equal(t, "Jane Doe", ptp.Recipient)
		assert.Equal(t, "NOM12345", ptp.NomineeReference)
		assert.Len(t, ptp.Address.Line, 2)
		for _, l := range ptp.Address.Line {
			assert.LessOrEqual(t, len(l), models.CTAddressLineMax, "Line %q exceeds the schema maxLength", l)
		}
		// Wrapping must not lose any part of the address.
		joined := strings.Join(ptp.Address.Line, " ")
		for _, part := range []string{"735", "Rose Bay", "NSW", "Australia"} {
			assert.Contains(t, joined, part)
		}
	})

	t.Run("keeps an already-valid two-line address as given", func(t *testing.T) {
		out := nominatedEnvelope(t, &models.OverpaymentsAndRepayments{
			NominatedPersonName:      ptrString("Jane Doe"),
			NominatedPersonAddress:   ptrString("1 High Street\nRose Bay NSW 2027"),
			NominatedPersonReference: ptrString("NOM12345"),
		})
		ptp := nominatedBlock(t, out)
		require.NotNil(t, ptp)
		assert.Equal(t, []string{"1 High Street", "Rose Bay NSW 2027"}, ptp.Address.Line)
	})

	t.Run("pads a one-word address to the schema's two-line minimum", func(t *testing.T) {
		out := nominatedEnvelope(t, &models.OverpaymentsAndRepayments{
			NominatedPersonName:      ptrString("Jane Doe"),
			NominatedPersonAddress:   ptrString("Rosebay"),
			NominatedPersonReference: ptrString("NOM12345"),
		})
		ptp := nominatedBlock(t, out)
		require.NotNil(t, ptp)
		assert.Len(t, ptp.Address.Line, models.CTAddressMinLines)
	})

	t.Run("omits the block entirely when any required child is missing", func(t *testing.T) {
		// The schema requires Recipient, Address and NomineeReference together;
		// emitting a partial block is what produced "Incomplete content found
		// at element 'PaymentToPerson'".
		for _, op := range []*models.OverpaymentsAndRepayments{
			{NominatedPersonAddress: ptrString("1 High Street"), NominatedPersonReference: ptrString("NOM1")},
			{NominatedPersonName: ptrString("Jane Doe"), NominatedPersonReference: ptrString("NOM1")},
			{NominatedPersonName: ptrString("Jane Doe"), NominatedPersonAddress: ptrString("1 High Street")},
			{NominatedPersonName: ptrString("Jane Doe"), NominatedPersonAddress: ptrString("  ")},
		} {
			assert.Nil(t, nominatedBlock(t, nominatedEnvelope(t, op)))
		}
	})

	t.Run("omits the block when the address has no valid three-line encoding", func(t *testing.T) {
		// Three lines of 28 characters is 84 characters of capacity; this
		// address is longer, so there is no way to file it without dropping
		// part of it.
		out := nominatedEnvelope(t, &models.OverpaymentsAndRepayments{
			NominatedPersonName:      ptrString("Jane Doe"),
			NominatedPersonAddress:   ptrString("Unit 12, Riverside Commercial Park, 45 Long Meadow Road, Rose Bay, New South Wales, 2027, Australia"),
			NominatedPersonReference: ptrString("NOM12345"),
		})
		assert.Nil(t, nominatedBlock(t, out),
			"an unencodable address must not be trimmed into a valid-looking one")
	})
}

// TestCompanyTaxReturnValidatesAgainstCTSchema runs the generated IRenvelope
// through HMRC's real XSD. This is the check that would have caught all three
// defects: the status attribute, the over-long Line and the incomplete block.
func TestCompanyTaxReturnValidatesAgainstCTSchema(t *testing.T) {
	schema := filepath.Join("..", "..", "docs", "CT-2014-v1-994.xsd")
	if _, err := exec.LookPath("xmllint"); err != nil {
		t.Skip("xmllint not available")
	}
	if _, err := os.Stat(schema); err != nil {
		t.Skipf("schema not available: %v", err)
	}

	// The CT XSD's root is IRenvelope, so the GovTalk wrapper is stripped
	// before validation.
	envelopeRE := regexp.MustCompile(`(?s)<IRenvelope .*</IRenvelope>`)

	cases := map[string]*models.OverpaymentsAndRepayments{
		"single line address": {
			NominatedPersonStatus:    ptrString("Director"),
			NominatedPersonName:      ptrString("Jane Doe"),
			NominatedPersonAddress:   ptrString("6/735 New South Head Rd, Rose Bay, NSW, Australia"),
			NominatedPersonReference: ptrString("NOM12345"),
		},
		"two line address": {
			NominatedPersonName:      ptrString("Jane Doe"),
			NominatedPersonAddress:   ptrString("1 High Street\nRose Bay NSW 2027"),
			NominatedPersonReference: ptrString("NOM12345"),
		},
		"address needing every permitted character": {
			NominatedPersonName:      ptrString("Jane Doe"),
			NominatedPersonAddress:   ptrString("12 O'Neil & Sons, Flat 4/5 (B)"),
			NominatedPersonReference: ptrString("NOM12345"),
		},
		"address with characters the schema excludes": {
			NominatedPersonName:      ptrString("Jane Doe"),
			NominatedPersonAddress:   ptrString("12 £High: Street! #4"),
			NominatedPersonReference: ptrString("NOM12345"),
		},
		"one word address": {
			NominatedPersonName:      ptrString("Jane Doe"),
			NominatedPersonAddress:   ptrString("Rosebay"),
			NominatedPersonReference: ptrString("NOM12345"),
		},
		"bank details as typed on a statement": {
			NominatedPersonName:      ptrString("Jane Doe"),
			NominatedPersonAddress:   ptrString("1 High Street"),
			NominatedPersonReference: ptrString("NOM12345"),
			BankDetails: &models.BankDetails{
				BankName:                 ptrString("ACME Bank"),
				BranchSortCode:           ptrString("20-00-00"),
				AccountNumber:            ptrString("1234 5678"),
				NameOfAccount:            ptrString("Jane Doe"),
				BuildingSocietyReference: ptrString("BS-123456"),
			},
		},
		"bank details in the schema's own form": {
			BankDetails: &models.BankDetails{
				BankName:       ptrString("ACME Bank"),
				BranchSortCode: ptrString("200000"),
				AccountNumber:  ptrString("12345678"),
				NameOfAccount:  ptrString("Jane Doe"),
			},
		},
	}

	for name, op := range cases {
		t.Run(name, func(t *testing.T) {
			out := nominatedEnvelope(t, op)
			frag := envelopeRE.Find(out)
			require.NotNil(t, frag, "no IRenvelope in generated message")

			cmd := exec.Command("xmllint", "--noout", "--schema", schema, "-")
			cmd.Stdin = bytes.NewReader(frag)
			report, err := cmd.CombinedOutput()
			if err != nil {
				t.Fatalf("IRenvelope failed schema validation: %v\n%s\n%s", err, report, frag)
			}
			assert.Contains(t, string(report), "validates")
		})
	}
}
