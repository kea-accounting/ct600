package filing

import (
	"encoding/base64"
	"encoding/xml"
)

// CompanyDataRequest asks the gateway to return a company's Companies House
// record. Submitting it with valid credentials is the cheapest way to prove
// that the presenter ID, authentication value, company number and company
// authentication code are all correct before filing anything.
type CompanyDataRequest struct {
	XMLName xml.Name `xml:"http://xmlgw.companieshouse.gov.uk CompanyDataRequest"`

	XMLNSXSI       string `xml:"xmlns:xsi,attr"`
	SchemaLocation string `xml:"xsi:schemaLocation,attr"`

	CompanyNumber             string `xml:"CompanyNumber"`
	CompanyAuthenticationCode string `xml:"CompanyAuthenticationCode"`
	MadeUpDate                string `xml:"MadeUpDate"`
}

// NewCompanyDataRequest builds the company data request. madeUpDate is the
// accounting reference date to key the response on, in YYYY-MM-DD form.
func NewCompanyDataRequest(cfg Config, madeUpDate string) *CompanyDataRequest {
	return &CompanyDataRequest{
		XMLNSXSI:                  XSINamespace,
		SchemaLocation:            GatewayNamespace + " " + CompanyDataSchema,
		CompanyNumber:             cfg.CompanyNumber,
		CompanyAuthenticationCode: cfg.CompanyAuthenticationCode,
		MadeUpDate:                madeUpDate,
	}
}

// FormSubmission is the accounts document: a header naming the company and the
// submission, plus a base64-wrapped iXBRL document.
type FormSubmission struct {
	XMLName xml.Name `xml:"http://xmlgw.companieshouse.gov.uk/Header FormSubmission"`

	XMLNSXSI       string `xml:"xmlns:xsi,attr"`
	SchemaLocation string `xml:"xsi:schemaLocation,attr"`

	FormHeader FormHeader `xml:"FormHeader"`
	DateSigned string     `xml:"DateSigned"`

	// Form is a mandatory empty element in the schema. A non-nil pointer to an
	// empty struct renders as <Form></Form>, which has the same infoset as the
	// <Form/> the reference implementation emits.
	Form *struct{} `xml:"Form"`

	Document AccountsDocument `xml:"Document"`
}

// FormHeader identifies the company, the submission and its presenter contact.
type FormHeader struct {
	CompanyNumber             string `xml:"CompanyNumber"`
	CompanyType               string `xml:"CompanyType"`
	CompanyName               string `xml:"CompanyName"`
	CompanyAuthenticationCode string `xml:"CompanyAuthenticationCode"`
	PackageReference          string `xml:"PackageReference"`
	Language                  string `xml:"Language"`
	FormIdentifier            string `xml:"FormIdentifier"`
	SubmissionNumber          string `xml:"SubmissionNumber"`
	ContactName               string `xml:"ContactName"`
	ContactNumber             string `xml:"ContactNumber"`
}

// AccountsDocument carries the encoded accounts.
type AccountsDocument struct {
	// Data is the iXBRL document, base64-encoded as the schema requires.
	Data string `xml:"Data"`
	// Date is the document's date, in YYYY-MM-DD form.
	Date string `xml:"Date"`
	// Filename is the name the document is stored under at Companies House.
	Filename string `xml:"Filename"`
	// ContentType is always application/xml for iXBRL accounts.
	ContentType string `xml:"ContentType"`
	// Category is always ACCOUNTS for an accounts submission.
	Category string `xml:"Category"`
}

// AccountsRequest is the caller-supplied content of an accounts submission.
// SubmissionNumber is not a field: it is drawn from the Counter, because
// Companies House requires it to be unique within the presenter.
type AccountsRequest struct {
	// CompanyName is the company's registered name as it appears at Companies
	// House. GetCompanyData is the reliable way to confirm it.
	CompanyName string

	// Accounts is the iXBRL accounts document, conforming to a taxonomy
	// Companies House accepts.
	Accounts []byte

	// Filename is the name the document is stored under, for example
	// "accounts.html".
	Filename string

	// DateSigned is the date the accounts were signed, in YYYY-MM-DD form.
	DateSigned string

	// DocumentDate is the date the document is dated, in YYYY-MM-DD form. It is
	// normally the accounting reference date.
	DocumentDate string
}

// newFormSubmission wraps the caller's content in a submission document with a
// freshly drawn submission number.
func newFormSubmission(cfg Config, req AccountsRequest, submissionNumber string) *FormSubmission {
	packageRef := cfg.PackageReference
	if packageRef == "" {
		packageRef = "0000"
	}

	return &FormSubmission{
		XMLNSXSI:       XSINamespace,
		SchemaLocation: HeaderNamespace + " " + FormSubmissionSchema,
		FormHeader: FormHeader{
			CompanyNumber:             cfg.CompanyNumber,
			CompanyType:               cfg.CompanyType,
			CompanyName:               req.CompanyName,
			CompanyAuthenticationCode: cfg.CompanyAuthenticationCode,
			PackageReference:          packageRef,
			Language:                  DefaultLanguage,
			FormIdentifier:            FormIdentifierAccounts,
			SubmissionNumber:          submissionNumber,
			ContactName:               cfg.ContactName,
			ContactNumber:             cfg.ContactNumber,
		},
		DateSigned: req.DateSigned,
		Form:       &struct{}{},
		Document: AccountsDocument{
			Data:        base64.StdEncoding.EncodeToString(req.Accounts),
			Date:        req.DocumentDate,
			Filename:    req.Filename,
			ContentType: DocumentContentType,
			Category:    DocumentCategoryAccounts,
		},
	}
}

// GetSubmissionStatus asks for the status of one previous submission, or of
// every submission by this presenter when SubmissionNumber is empty.
type GetSubmissionStatus struct {
	XMLName xml.Name `xml:"http://xmlgw.companieshouse.gov.uk GetSubmissionStatus"`

	XMLNSXSI       string `xml:"xmlns:xsi,attr"`
	SchemaLocation string `xml:"xsi:schemaLocation,attr"`

	SubmissionNumber string `xml:"SubmissionNumber,omitempty"`
	PresenterID      string `xml:"PresenterID"`
}

// NewGetSubmissionStatus builds a submission status request. An empty
// submissionNumber asks for every submission made by the presenter.
func NewGetSubmissionStatus(cfg Config, submissionNumber string) *GetSubmissionStatus {
	return &GetSubmissionStatus{
		XMLNSXSI:         XSINamespace,
		SchemaLocation:   GatewayNamespace + " " + SubmissionStatusSchema,
		SubmissionNumber: submissionNumber,
		PresenterID:      cfg.PresenterID,
	}
}
