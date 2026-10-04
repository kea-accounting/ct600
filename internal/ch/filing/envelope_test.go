package filing

import (
	"bytes"
	"encoding/base64"
	"encoding/xml"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// testConfig is a complete, syntactically plausible configuration. The
// presenter and authentication values are fixtures, not credentials.
func testConfig() Config {
	return Config{
		PresenterID:               "PRESENTER",
		AuthenticationValue:       "AUTHENT",
		CompanyNumber:             "01234567",
		CompanyAuthenticationCode: "ABCD1234",
		CompanyType:               "EW",
		Email:                     "test@example.org",
		ContactName:               "Jill Lazula",
		ContactNumber:             "07900 123456",
		PackageReference:          "0000",
	}
}

func mustEnvelope(t *testing.T, cfg Config, class string, body Body) *Envelope {
	t.Helper()
	env, err := newEnvelope(cfg, NewMemoryCounter(0, 0), class, body, func() (string, error) {
		return "1", nil
	})
	if err != nil {
		t.Fatalf("newEnvelope: %v", err)
	}
	return env
}

func TestEnvelopeStructure(t *testing.T) {
	cfg := testConfig()
	env := mustEnvelope(t, cfg, ClassAccounts, Body{
		Accounts: newFormSubmission(cfg, AccountsRequest{
			CompanyName:  "TEST COMPANY LIMITED",
			Accounts:     []byte("<html/>"),
			Filename:     "accounts.html",
			DateSigned:   "2019-01-01",
			DocumentDate: "2021-09-14",
		}, "S00001"),
	})

	raw, err := env.Marshal()
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}
	got := string(raw)

	if !strings.HasPrefix(got, `<?xml version="1.0" encoding="UTF-8"?>`) {
		t.Errorf("missing XML declaration, got:\n%s", got)
	}

	for _, want := range []string{
		`xmlns="` + EnvelopeNamespace + `"`,
		`xmlns:xsi="` + XSINamespace + `"`,
		`xsi:schemaLocation="` + EnvelopeNamespace + " " + EnvelopeSchema + `"`,
		`<EnvelopeVersion>` + EnvelopeVersion + `</EnvelopeVersion>`,
		`<Class>` + ClassAccounts + `</Class>`,
		`<Qualifier>` + QualifierRequest + `</Qualifier>`,
		`<TransactionID>1</TransactionID>`,
		`<GatewayTest>0</GatewayTest>`,
		`<Method>` + AuthenticationMethod + `</Method>`,
		`<EmailAddress>test@example.org</EmailAddress>`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("envelope missing %q\ngot:\n%s", want, got)
		}
	}

	// The body document carries its own namespace and schemaLocation.
	for _, want := range []string{
		`<FormSubmission xmlns="` + HeaderNamespace + `"`,
		`xsi:schemaLocation="` + HeaderNamespace + " " + FormSubmissionSchema + `"`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("body document missing %q\ngot:\n%s", want, got)
		}
	}
}

func TestEnvelopeElementOrder(t *testing.T) {
	cfg := testConfig()
	env := mustEnvelope(t, cfg, ClassAccounts, Body{
		Accounts: newFormSubmission(cfg, AccountsRequest{}, "S00001"),
	})
	raw, err := env.Marshal()
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}

	// Egov_ch-v2-0.xsd declares GovTalkMessage as an ordered sequence, so a
	// reordering is a schema violation even though the document stays
	// well-formed.
	order := []string{
		"<EnvelopeVersion>", "<Header>", "<MessageDetails>", "<Class>",
		"<Qualifier>", "<TransactionID>", "<GatewayTest>", "<SenderDetails>",
		"<IDAuthentication>", "<SenderID>", "<Authentication>", "<Method>",
		"<Value>", "<EmailAddress>", "</SenderDetails>", "<GovTalkDetails>",
		"<Body>",
	}
	pos := -1
	for _, tag := range order {
		at := strings.Index(string(raw), tag)
		if at < 0 {
			t.Fatalf("element %s absent from envelope:\n%s", tag, raw)
		}
		if at < pos {
			t.Errorf("element %s at offset %d is out of order (previous was %d)", tag, at, pos)
		}
		pos = at
	}
}

func TestEnvelopeAuthUsesDigestsNotCredentials(t *testing.T) {
	cfg := testConfig()
	env := mustEnvelope(t, cfg, ClassCompanyDataRequest, Body{
		CompanyDataRequest: NewCompanyDataRequest(cfg, "2016-05-13"),
	})
	raw, err := env.Marshal()
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}
	got := string(raw)

	// The credentials must appear only as digests. This is the property that
	// stops a presenter secret reaching the network in the clear.
	if strings.Contains(got, cfg.PresenterID) {
		t.Errorf("presenter ID present in clear:\n%s", got)
	}
	if strings.Contains(got, cfg.AuthenticationValue) {
		t.Errorf("authentication value present in clear:\n%s", got)
	}
	if !strings.Contains(got, "<SenderID>"+SenderIDDigest(cfg.PresenterID)+"</SenderID>") {
		t.Errorf("SenderID digest missing or wrong:\n%s", got)
	}
	if !strings.Contains(got, "<Value>"+AuthenticationDigest(cfg.AuthenticationValue)+"</Value>") {
		t.Errorf("authentication digest missing or wrong:\n%s", got)
	}
}

// TestDigestKnownAnswer pins MD5 against a published vector, so a future change
// to the digest cannot silently alter what the gateway authenticates.
func TestDigestKnownAnswer(t *testing.T) {
	const want = "098f6bcd4621d373cade4e832627b4f6" // md5("test")
	if got := digest("test"); got != want {
		t.Errorf("digest(%q) = %q, want %q", "test", got, want)
	}
}

func TestCompanyDataRequestDocument(t *testing.T) {
	cfg := testConfig()
	req := NewCompanyDataRequest(cfg, "2016-05-13")

	raw, err := xml.MarshalIndent(req, "", "\t")
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	got := string(raw)

	for _, want := range []string{
		`<CompanyDataRequest xmlns="` + GatewayNamespace + `"`,
		`<CompanyNumber>01234567</CompanyNumber>`,
		`<CompanyAuthenticationCode>ABCD1234</CompanyAuthenticationCode>`,
		`<MadeUpDate>2016-05-13</MadeUpDate>`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("company data request missing %q\ngot:\n%s", want, got)
		}
	}
}

func TestFormSubmissionDocument(t *testing.T) {
	cfg := testConfig()
	accounts := []byte("<html xmlns=\"http://www.w3.org/1999/xhtml\"><body>Accounts</body></html>")

	sub := newFormSubmission(cfg, AccountsRequest{
		CompanyName:  "TEST COMPANY LIMITED",
		Accounts:     accounts,
		Filename:     "accts.html",
		DateSigned:   "2019-01-01",
		DocumentDate: "2021-09-14",
	}, "S00027")

	raw, err := xml.MarshalIndent(sub, "", "\t")
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	got := string(raw)

	if sub.Form == nil {
		t.Error("Form must be non-nil: the schema requires the empty Form element")
	}
	if !strings.Contains(got, "<Form></Form>") {
		t.Errorf("expected an empty Form element, got:\n%s", got)
	}

	decoded, err := base64.StdEncoding.DecodeString(sub.Document.Data)
	if err != nil {
		t.Fatalf("Document.Data is not valid base64: %v", err)
	}
	if string(decoded) != string(accounts) {
		t.Errorf("base64 round trip mismatch: got %q", decoded)
	}

	if sub.FormHeader.SubmissionNumber != "S00027" {
		t.Errorf("SubmissionNumber = %q, want S00027", sub.FormHeader.SubmissionNumber)
	}
	if sub.FormHeader.FormIdentifier != FormIdentifierAccounts {
		t.Errorf("FormIdentifier = %q, want %q", sub.FormHeader.FormIdentifier, FormIdentifierAccounts)
	}
	if sub.FormHeader.Language != DefaultLanguage {
		t.Errorf("Language = %q, want %q", sub.FormHeader.Language, DefaultLanguage)
	}
	if sub.Document.ContentType != DocumentContentType {
		t.Errorf("ContentType = %q, want %q", sub.Document.ContentType, DocumentContentType)
	}
	if sub.Document.Category != DocumentCategoryAccounts {
		t.Errorf("Category = %q, want %q", sub.Document.Category, DocumentCategoryAccounts)
	}
	if sub.FormHeader.PackageReference != "0000" {
		t.Errorf("PackageReference = %q, want 0000", sub.FormHeader.PackageReference)
	}
}

func TestGetSubmissionStatusDocument(t *testing.T) {
	cfg := testConfig()

	withID := NewGetSubmissionStatus(cfg, "S00027")
	if !strings.Contains(mustMarshal(t, withID), "<SubmissionNumber>S00027</SubmissionNumber>") {
		t.Error("expected the submission number in the document")
	}

	// With no submission number the element must be absent, not empty, so the
	// gateway reads it as "all submissions by this presenter".
	all := mustMarshal(t, NewGetSubmissionStatus(cfg, ""))
	if strings.Contains(all, "SubmissionNumber") {
		t.Errorf("empty submission number should be omitted, got:\n%s", all)
	}
	if !strings.Contains(all, "<PresenterID>PRESENTER</PresenterID>") {
		t.Errorf("expected the presenter ID, got:\n%s", all)
	}
}

// TestDocumentsAreWellFormed checks every document type parses back as XML. Go's
// decoder is strict about unbalanced tags, so this catches truncated output.
func TestDocumentsAreWellFormed(t *testing.T) {
	cfg := testConfig()
	docs := map[string]any{
		"CompanyDataRequest": NewCompanyDataRequest(cfg, "2016-05-13"),
		"FormSubmission": newFormSubmission(cfg, AccountsRequest{
			CompanyName: "TEST COMPANY LIMITED", Accounts: []byte("<html/>"),
			Filename: "accts.html", DateSigned: "2019-01-01", DocumentDate: "2021-09-14",
		}, "S00001"),
		"GetSubmissionStatus": NewGetSubmissionStatus(cfg, "S00001"),
	}

	for name, doc := range docs {
		t.Run(name, func(t *testing.T) {
			raw := mustMarshal(t, doc)
			if err := xml.Unmarshal([]byte(raw), new(any)); err != nil {
				t.Errorf("document is not well-formed XML: %v\n%s", err, raw)
			}
		})
	}
}

// TestEnvelopeValidatesAgainstXSD validates the generated envelope against the
// real Companies House schema with xmllint. This is the check that catches an
// element-order or namespace mistake the unit assertions cannot.
func TestEnvelopeValidatesAgainstXSD(t *testing.T) {
	schema := filepath.Join("testdata", "schema", "Egov_ch-v2-0.xsd")
	if _, err := exec.LookPath("xmllint"); err != nil {
		t.Skip("xmllint not available")
	}
	if _, err := os.Stat(schema); err != nil {
		t.Skipf("schema not available: %v", err)
	}

	cfg := testConfig()
	env := mustEnvelope(t, cfg, ClassAccounts, Body{
		Accounts: newFormSubmission(cfg, AccountsRequest{
			CompanyName: "TEST COMPANY LIMITED", Accounts: []byte("<html/>"),
			Filename: "accts.html", DateSigned: "2019-01-01", DocumentDate: "2021-09-14",
		}, "S00001"),
	})

	raw, err := env.Marshal()
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}

	cmd := exec.Command("xmllint", "--noout", "--schema", schema, "-")
	cmd.Stdin = bytes.NewReader(raw)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("envelope failed schema validation: %v\n%s\nenvelope:\n%s", err, out, raw)
	}
	if !strings.Contains(string(out), "validates") {
		t.Errorf("unexpected xmllint output: %s", out)
	}
}

func mustMarshal(t *testing.T, doc any) string {
	t.Helper()
	raw, err := xml.MarshalIndent(doc, "", "\t")
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	return string(raw)
}
