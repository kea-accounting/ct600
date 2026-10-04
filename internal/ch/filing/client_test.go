package filing

import (
	"context"
	"encoding/xml"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const responseHeaderXML = `<?xml version="1.0" encoding="UTF-8"?>
<GovTalkMessage xmlns="http://www.govtalk.gov.uk/CM/envelope" xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance">
	<EnvelopeVersion>1.0</EnvelopeVersion>
	<Header>
		<MessageDetails>
			<Class>TestResponse</Class>
			<Qualifier>response</Qualifier>
			<TransactionID>1</TransactionID>
		</MessageDetails>
	</Header>
	<GovTalkDetails><Keys/></GovTalkDetails>
`

// envelope wraps a body document in a minimal GovTalk response.
func envelope(body string) string {
	return responseHeaderXML + body + "\n</GovTalkMessage>"
}

// errorEnvelope reports a single gateway error.
func errorEnvelope(number, errType, text string) string {
	return responseHeaderXML + `
	<GovTalkDetails>
		<Keys/>
		<GovTalkErrors>
			<Error>
				<RaisedBy>Gateway</RaisedBy>
				<Number>` + number + `</Number>
				<Type>` + errType + `</Type>
				<Text>` + text + `</Text>
			</Error>
		</GovTalkErrors>
	</GovTalkDetails>
	<Body/>
</GovTalkMessage>`
}

// newTestClient returns a client pointed at a server that always answers with
// the given XML, plus the last request body it received.
func newTestClient(t *testing.T, response string) (*Client, *[]byte) {
	t.Helper()

	var seen []byte
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		seen = body
		w.Header().Set("Content-Type", "text/xml")
		io.WriteString(w, response)
	}))
	t.Cleanup(srv.Close)

	c, err := NewClient(testConfig(), NewMemoryCounter(0, 0), WithGatewayURL(srv.URL))
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	return c, &seen
}

func accountsRequest() AccountsRequest {
	return AccountsRequest{
		CompanyName:  "TEST COMPANY LIMITED",
		Accounts:     []byte(`<html xmlns="http://www.w3.org/1999/xhtml"><body>Accounts</body></html>`),
		Filename:     "accts.html",
		DateSigned:   "2019-01-01",
		DocumentDate: "2021-09-14",
	}
}

func TestGetCompanyData(t *testing.T) {
	// Shaped to CompanyData-v3-4.xsd: RegisteredOfficeAddress, top-level
	// MadeUpDate/NextDueDate and TradingOnMarket.
	resp := envelope(`<Body><CompanyData xmlns="http://xmlgw.companieshouse.gov.uk">
		<CompanyNumber>01234567</CompanyNumber>
		<CompanyName>TEST COMPANY LIMITED</CompanyName>
		<CompanyType>EW</CompanyType>
		<Jurisdiction>England/Wales</Jurisdiction>
		<TradingOnMarket>false</TradingOnMarket>
		<MadeUpDate>2021-09-14</MadeUpDate>
		<NextDueDate>2022-09-30</NextDueDate>
		<RegisteredOfficeAddress>
			<Premise>1</Premise>
			<Street>High Street</Street>
			<Thoroughfare>Compton</Thoroughfare>
			<PostTown>London</PostTown>
			<County>Greater London</County>
			<Postcode>SW1A 2AA</Postcode>
			<Country>England</Country>
		</RegisteredOfficeAddress>
		<SICCodes><SICCode>62012</SICCode><SICCode>62020</SICCode></SICCodes>
	</CompanyData></Body>`)

	c, seen := newTestClient(t, resp)

	data, err := c.GetCompanyData(context.Background(), "2016-05-13")
	if err != nil {
		t.Fatalf("GetCompanyData: %v", err)
	}

	if data.CompanyNumber != "01234567" {
		t.Errorf("CompanyNumber = %q", data.CompanyNumber)
	}
	if data.CompanyName != "TEST COMPANY LIMITED" {
		t.Errorf("CompanyName = %q", data.CompanyName)
	}
	if data.MadeUpDate != "2021-09-14" {
		t.Errorf("MadeUpDate = %q", data.MadeUpDate)
	}
	if data.NextDueDate != "2022-09-30" {
		t.Errorf("NextDueDate = %q", data.NextDueDate)
	}
	if data.TradingOnMarket != "false" {
		t.Errorf("TradingOnMarket = %q", data.TradingOnMarket)
	}
	if addr := data.RegisteredOfficeAddress; addr.PostTown != "London" || addr.Postcode != "SW1A 2AA" {
		t.Errorf("RegisteredOfficeAddress = %+v", addr)
	}
	if got := data.SICCodeList(); len(got) != 2 || got[0] != "62012" || got[1] != "62020" {
		t.Errorf("SICCodeList = %v, want [62012 62020]", got)
	}

	if !strings.Contains(string(*seen), "<Class>"+ClassCompanyDataRequest+"</Class>") {
		t.Errorf("request did not use class %s:\n%s", ClassCompanyDataRequest, *seen)
	}
	if !strings.Contains(string(*seen), "<MadeUpDate>2016-05-13</MadeUpDate>") {
		t.Errorf("request did not carry the made-up date:\n%s", *seen)
	}
}

func TestGetSubmissionStatus(t *testing.T) {
	resp := envelope(`<Body><SubmissionStatus xmlns="http://xmlgw.companieshouse.gov.uk">
		<Status>
			<SubmissionNumber>S00001</SubmissionNumber>
			<StatusCode>PENDING</StatusCode>
		</Status>
		<Status>
			<SubmissionNumber>S00002</SubmissionNumber>
			<StatusCode>ACCEPTED</StatusCode>
		</Status>
	</SubmissionStatus></Body>`)

	c, seen := newTestClient(t, resp)

	statuses, err := c.GetSubmissionStatus(context.Background(), "S00002")
	if err != nil {
		t.Fatalf("GetSubmissionStatus: %v", err)
	}

	if len(statuses) != 2 {
		t.Fatalf("got %d statuses, want 2", len(statuses))
	}
	if statuses[0].SubmissionNumber != "S00001" || statuses[0].StatusCode != "PENDING" {
		t.Errorf("status[0] = %+v", statuses[0])
	}
	if statuses[1].SubmissionNumber != "S00002" || statuses[1].StatusCode != "ACCEPTED" {
		t.Errorf("status[1] = %+v", statuses[1])
	}

	if !strings.Contains(string(*seen), "<SubmissionNumber>S00002</SubmissionNumber>") {
		t.Errorf("request did not carry the submission number:\n%s", *seen)
	}
	if !strings.Contains(string(*seen), "<Class>"+ClassGetSubmissionStat+"</Class>") {
		t.Errorf("request did not use class %s:\n%s", ClassGetSubmissionStat, *seen)
	}
}

func TestSubmitAccounts(t *testing.T) {
	c, seen := newTestClient(t, envelope(`<Body/>`))

	number, err := c.SubmitAccounts(context.Background(), accountsRequest())
	if err != nil {
		t.Fatalf("SubmitAccounts: %v", err)
	}

	// The reference implementation numbers submissions from 1 as S00001.
	if number != "S00001" {
		t.Errorf("submission number = %q, want S00001", number)
	}

	body := string(*seen)
	if !strings.Contains(body, "<Class>"+ClassAccounts+"</Class>") {
		t.Errorf("request did not use class %s:\n%s", ClassAccounts, body)
	}
	if !strings.Contains(body, "<FormIdentifier>Accounts</FormIdentifier>") {
		t.Errorf("request did not identify the form as Accounts:\n%s", body)
	}
	if !strings.Contains(body, "<SubmissionNumber>S00001</SubmissionNumber>") {
		t.Errorf("request did not carry the submission number:\n%s", body)
	}
	if !strings.Contains(body, "<Category>ACCOUNTS</Category>") {
		t.Errorf("request did not categorise the document as ACCOUNTS:\n%s", body)
	}
	if strings.Contains(body, cfgAuthLeak(t)) {
		t.Errorf("request leaked a credential:\n%s", body)
	}
}

// cfgAuthLeak returns the authentication value, used to assert it never appears
// on the wire.
func cfgAuthLeak(t *testing.T) string { return testConfig().AuthenticationValue }

func TestSubmitAccountsConsumesOneCounterValueEach(t *testing.T) {
	counter := NewMemoryCounter(0, 0)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, envelope(`<Body/>`))
	}))
	t.Cleanup(srv.Close)

	c, err := NewClient(testConfig(), counter, WithGatewayURL(srv.URL))
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}

	first, err := c.SubmitAccounts(context.Background(), accountsRequest())
	if err != nil {
		t.Fatalf("SubmitAccounts: %v", err)
	}
	second, err := c.SubmitAccounts(context.Background(), accountsRequest())
	if err != nil {
		t.Fatalf("SubmitAccounts: %v", err)
	}

	if first != "S00001" || second != "S00002" {
		t.Errorf("submission numbers = %q, %q; want S00001, S00002", first, second)
	}
	tx, _ := counter.Current()
	if tx != 3 {
		t.Errorf("next transaction ID = %d, want 3 (one per submission)", tx)
	}
}

// TestSubmitAccountsReturnsNumberOnTransportFailure covers the case where the
// submission may still have reached Companies House. The caller must be able to
// ask for its status, which it can only do with the number.
func TestSubmitAccountsReturnsNumberOnTransportFailure(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	t.Cleanup(srv.Close)

	c, err := NewClient(testConfig(), NewMemoryCounter(0, 0), WithGatewayURL(srv.URL))
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}

	number, err := c.SubmitAccounts(context.Background(), accountsRequest())
	if err == nil {
		t.Fatal("expected an error from a 500 response")
	}
	if number != "S00001" {
		t.Errorf("submission number = %q, want S00001 even though the call failed", number)
	}
}

func TestGatewayErrorTranslation(t *testing.T) {
	cases := []struct {
		name   string
		number string
		kind   ErrorKind
	}{
		{"authentication", "502", KindAuthentication},
		{"validation", "100", KindValidation},
		{"accounts corruption", "9999", KindAccountsCorruption},
		{"unrecognised", "4711", KindGateway},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c, _ := newTestClient(t, errorEnvelope(tc.number, "Test", "boom"))

			_, err := c.GetCompanyData(context.Background(), "2016-05-13")
			if err == nil {
				t.Fatal("expected an APIError")
			}

			apiErr, ok := err.(*APIError)
			if !ok {
				t.Fatalf("error type = %T, want *APIError", err)
			}
			if apiErr.Kind != tc.kind {
				t.Errorf("Kind = %q, want %q", apiErr.Kind, tc.kind)
			}
			if apiErr.Number != tc.number {
				t.Errorf("Number = %q, want %q", apiErr.Number, tc.number)
			}
			if apiErr.Text != "boom" {
				t.Errorf("Text = %q", apiErr.Text)
			}
			if !strings.Contains(apiErr.Error(), "boom") {
				t.Errorf("Error() = %q, want it to include the gateway text", apiErr.Error())
			}
		})
	}
}

// TestGatewayErrorTakesFirstEntry checks that a gateway reporting several
// errors surfaces one of them rather than silently succeeding.
func TestGatewayErrorTakesFirstEntry(t *testing.T) {
	resp := responseHeaderXML + `
	<GovTalkDetails>
		<Keys/>
		<GovTalkErrors>
			<Error><Number>502</Number><Type>Auth</Type><Text>first</Text></Error>
			<Error><Number>100</Number><Type>Valid</Type><Text>second</Text></Error>
		</GovTalkErrors>
	</GovTalkDetails>
	<Body/>
</GovTalkMessage>`

	c, _ := newTestClient(t, resp)

	_, err := c.GetCompanyData(context.Background(), "2016-05-13")
	apiErr, ok := err.(*APIError)
	if !ok {
		t.Fatalf("error type = %T, want *APIError", err)
	}
	if apiErr.Text != "first" {
		t.Errorf("Text = %q, want the first reported error", apiErr.Text)
	}
}

func TestNon200IsTransportStatus(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
		io.WriteString(w, "gateway is down")
	}))
	t.Cleanup(srv.Close)

	c, err := NewClient(testConfig(), NewMemoryCounter(0, 0), WithGatewayURL(srv.URL))
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}

	_, err = c.GetCompanyData(context.Background(), "2016-05-13")
	trErr, ok := err.(*TransportError)
	if !ok {
		t.Fatalf("error type = %T, want *TransportError", err)
	}
	if trErr.Kind != TransportStatus {
		t.Errorf("Kind = %q, want %q", trErr.Kind, TransportStatus)
	}
	if trErr.StatusCode != http.StatusServiceUnavailable {
		t.Errorf("StatusCode = %d, want %d", trErr.StatusCode, http.StatusServiceUnavailable)
	}
	if !strings.Contains(trErr.Body, "gateway is down") {
		t.Errorf("Body = %q, want the response text for diagnosis", trErr.Body)
	}
}

func TestUnreadableResponseIsDecodeError(t *testing.T) {
	c, _ := newTestClient(t, "this is not xml at all <<<")

	_, err := c.GetCompanyData(context.Background(), "2016-05-13")
	trErr, ok := err.(*TransportError)
	if !ok {
		t.Fatalf("error type = %T, want *TransportError", err)
	}
	if trErr.Kind != TransportDecode {
		t.Errorf("Kind = %q, want %q", trErr.Kind, TransportDecode)
	}
}

// TestWellFormedEnvelopeWithUnexpectedBodyIsDecodeError guards the case where the
// gateway answers 200 with a valid envelope whose body is not the document the
// operation expects.
func TestWellFormedEnvelopeWithUnexpectedBodyIsDecodeError(t *testing.T) {
	c, _ := newTestClient(t, envelope(`<Body><SomethingElse/></Body>`))

	_, err := c.GetCompanyData(context.Background(), "2016-05-13")
	if _, ok := err.(*TransportError); !ok {
		t.Fatalf("error type = %T, want *TransportError for an unexpected body", err)
	}
}

func TestGetAccountsImageReturnsRawBody(t *testing.T) {
	c, seen := newTestClient(t, envelope(`<Body><Image>BASE64IMAGE</Image></Body>`))

	raw, err := c.GetAccountsImage(context.Background(), accountsRequest())
	if err != nil {
		t.Fatalf("GetAccountsImage: %v", err)
	}
	if !strings.Contains(string(raw), "BASE64IMAGE") {
		t.Errorf("raw body = %q, want the gateway's bytes undecoded", raw)
	}
	if !strings.Contains(string(*seen), "<Class>"+ClassAccountsImage+"</Class>") {
		t.Errorf("request did not use class %s:\n%s", ClassAccountsImage, *seen)
	}
}

func TestConfigValidation(t *testing.T) {
	cases := []struct {
		name    string
		mutate  func(*Config)
		wantErr bool
	}{
		{"complete", func(*Config) {}, false},
		{"no presenter id", func(c *Config) { c.PresenterID = "" }, true},
		{"no authentication value", func(c *Config) { c.AuthenticationValue = "" }, true},
		{"no company number", func(c *Config) { c.CompanyNumber = "" }, true},
		{"no company authentication code", func(c *Config) { c.CompanyAuthenticationCode = "" }, true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cfg := testConfig()
			tc.mutate(&cfg)

			c, err := NewClient(cfg, NewMemoryCounter(0, 0))
			if tc.wantErr {
				if err == nil {
					t.Fatal("expected a configuration error")
				}
				if !strings.Contains(err.Error(), ErrNotConfigured.Error()) {
					t.Errorf("error = %v, want it to wrap ErrNotConfigured", err)
				}
				return
			}
			if err != nil {
				t.Fatalf("NewClient: %v", err)
			}
			if c.gatewayURL != DefaultGatewayURL {
				t.Errorf("gatewayURL = %q, want the default %q", c.gatewayURL, DefaultGatewayURL)
			}
		})
	}
}

func TestNewClientRequiresCounter(t *testing.T) {
	if _, err := NewClient(testConfig(), nil); err == nil {
		t.Fatal("expected an error when no counter is supplied")
	}
}

func TestGatewayURLOverride(t *testing.T) {
	cfg := testConfig()
	cfg.GatewayURL = "https://example.invalid/gateway"

	c, err := NewClient(cfg, NewMemoryCounter(0, 0))
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	if c.gatewayURL != cfg.GatewayURL {
		t.Errorf("gatewayURL = %q, want %q", c.gatewayURL, cfg.GatewayURL)
	}
}

func TestReadAllLimitedRejectsOversizedBody(t *testing.T) {
	data := strings.Repeat("a", 100)

	if _, err := readAllLimited(strings.NewReader(data), 100); err != nil {
		t.Errorf("a body of exactly the cap should be accepted, got %v", err)
	}
	if _, err := readAllLimited(strings.NewReader(data), 99); err == nil {
		t.Error("a body over the cap should be rejected")
	}
}

func TestEnvelopeRoundTripsThroughXML(t *testing.T) {
	cfg := testConfig()
	env := mustEnvelope(t, cfg, ClassAccounts, Body{
		Accounts: newFormSubmission(cfg, accountsRequest(), "S00001"),
	})
	raw, err := env.Marshal()
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}

	var back Envelope
	if err := xml.Unmarshal(raw, &back); err != nil {
		t.Fatalf("the marshalled envelope does not parse back: %v", err)
	}
	if back.Header.MessageDetails.Class != ClassAccounts {
		t.Errorf("round trip lost the class: %q", back.Header.MessageDetails.Class)
	}
}

// TestPackageReferenceDefaultsToZero covers the Companies House default when the
// presenter does not set one.
func TestPackageReferenceDefaultsToZero(t *testing.T) {
	cfg := testConfig()
	cfg.PackageReference = ""

	sub := newFormSubmission(cfg, accountsRequest(), "S00001")
	if sub.FormHeader.PackageReference != "0000" {
		t.Errorf("PackageReference = %q, want the Companies House default 0000", sub.FormHeader.PackageReference)
	}
}

func TestGetAccountsImagePropagatesGatewayError(t *testing.T) {
	c, _ := newTestClient(t, errorEnvelope("502", "Auth", "bad credentials"))

	if _, err := c.GetAccountsImage(context.Background(), accountsRequest()); err == nil {
		t.Fatal("expected an APIError")
	}
}

func TestGetSubmissionStatusPropagatesGatewayError(t *testing.T) {
	c, _ := newTestClient(t, errorEnvelope("9999", "Corrupt", "unreadable accounts"))

	if _, err := c.GetSubmissionStatus(context.Background(), "S00001"); err == nil {
		t.Fatal("expected an APIError")
	}
}
