package hmrc

import (
	"encoding/xml"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func Test_Submit_GatewaySuccess(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(`<GovTalkMessage><CorrelationID>123</CorrelationID><PollInterval>10</PollInterval></GovTalkMessage>`))
	}))
	defer server.Close()

	client := NewClient(server.URL)
	_, err := client.Submit([]byte("<xml></xml>"))

	assert.NoError(t, err)
}

func Test_Submit_GatewayError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(`<GovTalkMessage><GovTalkDetails><GovTalkErrors><Error><Number>1046</Number></Error></GovTalkErrors></GovTalkDetails></GovTalkMessage>`))
	}))
	defer server.Close()

	client := NewClient(server.URL)
	_, err := client.Submit([]byte("<xml></xml>"))

	assert.ErrorContains(t, err, "HMRC Error 1046")
}

func Test_Submit_WithFullResponse(t *testing.T) {
	t.Run("parses correlation ID and poll interval", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			assert.Equal(t, "application/xml", r.Header.Get("Content-Type"))
			w.WriteHeader(http.StatusOK)
			w.Write([]byte(`<?xml version="1.0"?><GovTalkMessage><Header><MessageDetails><CorrelationID>abc-123</CorrelationID><PollInterval>15</PollInterval></MessageDetails></Header></GovTalkMessage>`))
		}))
		defer server.Close()

		client := NewClient(server.URL)
		resp, err := client.Submit([]byte("<test></test>"))

		assert.NoError(t, err)
		assert.Equal(t, "abc-123", resp.Header.MessageDetails.CorrelationID)
		assert.Equal(t, 15, resp.Header.MessageDetails.PollInterval)
	})

	t.Run("returns error on malformed XML response", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
			w.Write([]byte(`not valid xml`))
		}))
		defer server.Close()

		client := NewClient(server.URL)
		_, err := client.Submit([]byte("<xml></xml>"))

		assert.Error(t, err)
		assert.Contains(t, err.Error(), "failed to parse HMRC response")
	})

	t.Run("returns error with error number and message", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
			w.Write([]byte(`<GovTalkMessage><GovTalkDetails><GovTalkErrors><Error><Number>3304</Number><Type>fatal</Type><Text>Duplicate submission</Text></Error></GovTalkErrors></GovTalkDetails></GovTalkMessage>`))
		}))
		defer server.Close()

		client := NewClient(server.URL)
		_, err := client.Submit([]byte("<xml></xml>"))

		assert.Error(t, err)
		assert.Contains(t, err.Error(), "HMRC Error 3304")
		assert.Contains(t, err.Error(), "Duplicate submission")
	})

	t.Run("returns error on network failure", func(t *testing.T) {
		client := NewClient("http://localhost:1")
		_, err := client.Submit([]byte("<xml></xml>"))

		assert.Error(t, err)
	})
}

func Test_Submit_BusinessErrorIncludesLocation(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(`<?xml version='1.0' encoding='UTF-8'?><GovTalkMessage xmlns="http://www.govtalk.gov.uk/CM/envelope"><EnvelopeVersion>2.0</EnvelopeVersion><Header><MessageDetails><Class>HMRC-CT-CT600</Class><Qualifier>error</Qualifier><Function>submit</Function><TransactionID></TransactionID><CorrelationID>C02D78AA2AE44077B7875121FD01FF68</CorrelationID><ResponseEndPoint PollInterval="10">https://test-transaction-engine.tax.service.gov.uk/submission</ResponseEndPoint><Transformation>XML</Transformation><GatewayTimestamp>2026-08-30T05:28:16.546</GatewayTimestamp></MessageDetails><SenderDetails/></Header><GovTalkDetails><Keys></Keys><GovTalkErrors><Error><RaisedBy>Department</RaisedBy><Number>3001</Number><Type>business</Type><Text>The submission of this document has failed due to departmental specific business logic in the Body tag.</Text></Error></GovTalkErrors></GovTalkDetails><Body><ErrorResponse xmlns="http://www.govtalk.gov.uk/CM/errorresponse" SchemaVersion="2.0"><Application><MessageCount>10</MessageCount></Application><Error><RaisedBy>ChRIS</RaisedBy><Number>9234</Number><Type>business</Type><Text>Box 440 must equal Box 430 minus Box 435</Text><Location>/hd:GovTalkMessage[1]/hd:Body[1]/ct:IRenvelope[1]/ct:CompanyTaxReturn[1]/ct:CompanyTaxCalculation[1]/ct:NetCorporationTaxChargeable[1]</Location></Error><Error><RaisedBy>ChRIS</RaisedBy><Number>9247</Number><Type>business</Type><Text>Box 470 must equal the sum of Boxes 445, 450 and 465</Text><Location>/hd:GovTalkMessage[1]/hd:Body[1]/ct:IRenvelope[1]/ct:CompanyTaxReturn[1]/ct:CompanyTaxCalculation[1]/ct:TaxReliefsAndDeductions[1]/ct:TotalReliefsAndDeductions[1]</Location></Error><Error><RaisedBy>ChRIS</RaisedBy><Number>9248</Number><Type>business</Type><Text>Box 475 must equal Box 440 minus Box 470</Text><Location>/hd:GovTalkMessage[1]/hd:Body[1]/ct:IRenvelope[1]/ct:CompanyTaxReturn[1]/ct:CalculationOfTaxOutstandingOrOverpaid[1]/ct:NetCorporationTaxLiability[1]</Location></Error><Error><RaisedBy>ChRIS</RaisedBy><Number>9316</Number><Type>business</Type><Text>If Box 90 'No computations reason' is absent then computations must be attached</Text><Location>/hd:GovTalkMessage[1]/hd:Body[1]/ct:IRenvelope[1]/ct:CompanyTaxReturn[1]/ct:AttachedFiles[1]/ct:XBRLsubmission[1]</Location></Error><Error><RaisedBy>ChRIS</RaisedBy><Number>9965</Number><Type>business</Type><Text>You must provide a Tax Computation with the return unless you provide a valid reason not to supply it</Text><Location>/hd:GovTalkMessage[1]/hd:Body[1]/ct:IRenvelope[1]/ct:CompanyTaxReturn[1]/ct:ReturnInfoSummary[1]/ct:Computations[1]</Location></Error><Error><RaisedBy>ChRIS</RaisedBy><Number>0</Number><Type>xbrl.core.xml.SchemaValidationError.cvc-complex-type_2_4_c</Type><Text>cvc-complex-type.2.4.c: The matching wildcard is strict, but no declaration can be found for element 'ct-comp:BusinessNameDomain'.</Text><Location>Accounts</Location></Error><Error><RaisedBy>ChRIS</RaisedBy><Number>0</Number><Type>xbrl.core.xml.SchemaValidationError.cvc-complex-type_2_4_c</Type><Text>cvc-complex-type.2.4.c: The matching wildcard is strict, but no declaration can be found for element 'ct-comp:BusinessNameDomain'.</Text><Location>Accounts</Location></Error><Error><RaisedBy>ChRIS</RaisedBy><Number>0</Number><Type>xbrl.core.xml.SchemaValidationError.cvc-complex-type_2_4_c</Type><Text>cvc-complex-type.2.4.c: The matching wildcard is strict, but no declaration can be found for element 'ct-comp:BusinessNameDomain'.</Text><Location>Accounts</Location></Error><Error><RaisedBy>ChRIS</RaisedBy><Number>0</Number><Type>xbrl.core.xml.SchemaValidationError.cvc-complex-type_2_4_a</Type><Text>cvc-complex-type.2.4.a: Invalid content was found starting with element '{"http://www.hmrc.gov.uk/schemas/ct/comp/2024-01-01":CompanyName}'. One of '{"http://www.xbrl.org/2003/instance":item, "http://www.xbrl.org/2003/instance":tuple, "http://www.xbrl.org/2003/instance":context, "http://www.xbrl.org/2003/instance":unit, "http://www.xbrl.org/2003/linkbase":footnoteLink}' is expected.</Text><Location>Accounts</Location></Error><Error><RaisedBy>ChRIS</RaisedBy><Number>3317</Number><Type>business</Type><Text>If you are trying to use one of the recognised UK Taxonomies (UK GAAP or UK IFRS) there appears to be an error in the Taxonomy reference - please contact your software supplier. If you are trying to use any other taxonomy it may be that it is not supported by HMRC's systems, please contact Online Services Helpdesk on 0300 200 3600.</Text><Location>Accounts</Location></Error></ErrorResponse></Body></GovTalkMessage>`))
	}))
	defer server.Close()

	client := NewClient(server.URL)
	_, err := client.Submit([]byte("<xml></xml>"))

	assert.Error(t, err)
	assert.Contains(t, err.Error(), "HMRC Error 3001 (business)")
	// Every business error in the body must reach the caller: the return is
	// rejected for each offending box, not just the first.
	for _, want := range []string{
		"HMRC Error 9234 (business): Box 440 must equal Box 430 minus Box 435",
		"HMRC Error 9247 (business): Box 470 must equal the sum of Boxes 445, 450 and 465",
		"/ct:NetCorporationTaxChargeable[1]",
		"/ct:TotalReliefsAndDeductions[1]",
	} {
		assert.Contains(t, err.Error(), want)
	}
}

func Test_GovTalkResponse_ResponseEndPoint(t *testing.T) {
	t.Run("prefers ResponseEndPoint's PollInterval attribute over a bare PollInterval element", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
			w.Write([]byte(`<GovTalkMessage><Header><MessageDetails><CorrelationID>abc-123</CorrelationID><ResponseEndPoint PollInterval="5">https://test-transaction-engine.tax.service.gov.uk/poll</ResponseEndPoint></MessageDetails></Header></GovTalkMessage>`))
		}))
		defer server.Close()

		client := NewClient(server.URL)
		resp, err := client.Submit([]byte("<test></test>"))

		assert.NoError(t, err)
		assert.Equal(t, 5, resp.EffectivePollInterval())
		assert.Equal(t, "https://test-transaction-engine.tax.service.gov.uk/poll", resp.PollURL())
	})

	t.Run("falls back to the bare PollInterval element when ResponseEndPoint is absent", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
			w.Write([]byte(`<GovTalkMessage><Header><MessageDetails><CorrelationID>abc-123</CorrelationID><PollInterval>15</PollInterval></MessageDetails></Header></GovTalkMessage>`))
		}))
		defer server.Close()

		client := NewClient(server.URL)
		resp, err := client.Submit([]byte("<test></test>"))

		assert.NoError(t, err)
		assert.Equal(t, 15, resp.EffectivePollInterval())
		assert.Equal(t, "", resp.PollURL())
	})
}

func Test_SubmitTo_PostsToExplicitURL(t *testing.T) {
	var hitPath string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hitPath = r.URL.Path
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(`<GovTalkMessage><Header><MessageDetails><CorrelationID>abc-123</CorrelationID></MessageDetails></Header></GovTalkMessage>`))
	}))
	defer server.Close()

	client := NewClient(server.URL + "/submission")
	_, err := client.SubmitTo(server.URL+"/poll", []byte("<poll></poll>"))

	assert.NoError(t, err)
	assert.Equal(t, "/poll", hitPath)
}

func Test_NewClient(t *testing.T) {
	client := NewClient("https://test.hmrc.gov.uk")

	assert.Equal(t, "https://test.hmrc.gov.uk", client.BaseURL)
	assert.NotNil(t, client.HTTPClient)
}

func Test_Submit_ReadsQualifierAndKeepsRawDocument(t *testing.T) {
	t.Run("parses the qualifier so a caller can tell an acknowledgement from a result", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
			w.Write([]byte(`<GovTalkMessage xmlns="http://www.govtalk.gov.uk/CM/envelope"><Header><MessageDetails><Class>HMRC-CT-CT600</Class><Qualifier>poll</Qualifier><Function>submit</Function></MessageDetails></Header><Body><IRenvelope/></Body></GovTalkMessage>`))
		}))
		defer server.Close()

		resp, err := NewClient(server.URL).Submit([]byte("<test></test>"))

		assert.NoError(t, err)
		assert.Equal(t, QualifierPoll, resp.Header.MessageDetails.Qualifier)
		assert.Equal(t, "HMRC-CT-CT600", resp.Header.MessageDetails.Class)
	})

	t.Run("keeps the document verbatim, including a body that has no typed form", func(t *testing.T) {
		const document = `<GovTalkMessage><Header><MessageDetails><Qualifier>response</Qualifier></MessageDetails></Header><Body><IRenvelope><IRheader><SenderDetails/></IRheader></IRenvelope></Body></GovTalkMessage>`
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
			w.Write([]byte(document))
		}))
		defer server.Close()

		resp, err := NewClient(server.URL).Submit([]byte("<test></test>"))

		assert.NoError(t, err)
		// The CT600 result body has no typed representation, so without the
		// raw document a success and an empty response are indistinguishable.
		assert.Equal(t, document, resp.Raw)
		assert.Equal(t, QualifierResponse, resp.Header.MessageDetails.Qualifier)
		assert.Empty(t, resp.Errors())
	})

	t.Run("treats business errors without any gateway error as a failure", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
			w.Write([]byte(`<GovTalkMessage><Header><MessageDetails><Qualifier>error</Qualifier></MessageDetails></Header><Body><ErrorResponse><Error><Number>9234</Number><Type>business</Type><Text>Box 440 must equal Box 430 minus Box 435</Text><Location>/hd:GovTalkMessage[1]/hd:Body[1]</Location></Error></ErrorResponse></Body></GovTalkMessage>`))
		}))
		defer server.Close()

		resp, err := NewClient(server.URL).Submit([]byte("<test></test>"))

		assert.Error(t, err)
		require.NotNil(t, resp)
		assert.Contains(t, err.Error(), "HMRC Error 9234 (business): Box 440 must equal Box 430 minus Box 435 (Location: /hd:GovTalkMessage[1]/hd:Body[1])")
		// The response is still returned so the caller can store it.
		assert.NotEmpty(t, resp.Raw)
	})

	t.Run("reports gateway and business errors together", func(t *testing.T) {
		var parsed GovTalkResponse
		require.NoError(t, xml.Unmarshal([]byte(
			`<GovTalkMessage><GovTalkDetails><GovTalkErrors><Error><Number>3001</Number><Type>business</Type><Text>Document rejected</Text></Error></GovTalkErrors></GovTalkDetails>`+
				`<Body><ErrorResponse><Error><Number>9234</Number><Type>business</Type><Text>Box 440 mismatch</Text></Error></ErrorResponse></Body></GovTalkMessage>`), &parsed))

		errs := parsed.Errors()
		require.Len(t, errs, 2)
		assert.Equal(t, "3001", errs[0].Number)
		assert.Equal(t, "9234", errs[1].Number)

		// Each error appears once, however many collections carry it.
		assert.Equal(t, 2, strings.Count(FormatErrors(errs), "HMRC Error"))
	})
}
