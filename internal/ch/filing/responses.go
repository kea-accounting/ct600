package filing

import (
	"encoding/xml"
	"fmt"
	"strings"
)

// ErrorKind classifies a gateway-reported failure so callers can decide what to
// do about it without parsing error text.
type ErrorKind string

const (
	// KindAuthentication means the presenter ID, authentication value, company
	// number or company authentication code was rejected. Retrying will not help.
	KindAuthentication ErrorKind = "authentication"

	// KindValidation means the gateway rejected the message itself. The document
	// usually needs changing before it will be accepted.
	KindValidation ErrorKind = "validation"

	// KindAccountsCorruption means the gateway could not read the submitted
	// accounts document.
	KindAccountsCorruption ErrorKind = "accounts_corruption"

	// KindGateway is any other error the gateway reported.
	KindGateway ErrorKind = "gateway"
)

// Gateway error numbers this client recognises. Only 502 is documented by
// Companies House; the other two come from the reference implementation, which
// notes them as undocumented.
const (
	errorNumberAuthentication     = "502"
	errorNumberValidation         = "100"
	errorNumberAccountsCorruption = "9999"
)

// APIError is a failure the gateway reported in its GovTalk errors block.
//
// This is a single type with a Kind discriminator rather than a type hierarchy:
// callers branch on Kind, and errors.As recovers the full detail.
type APIError struct {
	Kind ErrorKind
	// Number is the gateway's error number, for example "502".
	Number string
	// Type is the gateway's error type, for example "Validation".
	Type string
	// Text is the gateway's human-readable explanation.
	Text string
	// RaisedBy identifies the gateway component that raised the error.
	RaisedBy string
	// Location points at the offending part of the message, if the gateway says.
	Location string
}

func (e *APIError) Error() string {
	var b strings.Builder
	b.WriteString("companies house software filing: ")
	b.WriteString(string(e.Kind))
	if e.Number != "" {
		fmt.Fprintf(&b, " (error %s)", e.Number)
	}
	if e.Text != "" {
		b.WriteString(": ")
		b.WriteString(e.Text)
	}
	return b.String()
}

// TransportErrorKind classifies a failure to complete the round trip, as opposed
// to a failure the gateway reported.
type TransportErrorKind string

const (
	// TransportNetwork is a connection or timeout failure. It is usually transient.
	TransportNetwork TransportErrorKind = "network"

	// TransportTLS is a certificate or handshake failure. It is a configuration
	// or trust problem and will not resolve on retry.
	TransportTLS TransportErrorKind = "tls"

	// TransportStatus is a non-200 HTTP status.
	TransportStatus TransportErrorKind = "status"

	// TransportDecode is a response that was not a readable envelope.
	TransportDecode TransportErrorKind = "decode"
)

// TransportError is a failure to complete the round trip: the request never
// reached the gateway, the gateway answered with an unexpected status, or the
// answer could not be parsed. A nil APIError with a non-nil TransportError
// means the submission's fate is unknown and it should be checked with
// GetSubmissionStatus rather than blindly retried, because retrying burns a
// second submission number.
type TransportError struct {
	Kind TransportErrorKind
	// Op is the operation in flight, for example "SubmitAccounts".
	Op string
	// StatusCode is the HTTP status, set for TransportStatus.
	StatusCode int
	// Err is the underlying cause, if any.
	Err error
	// Body is a truncated copy of the response, for diagnosis.
	Body string
}

func (e *TransportError) Error() string {
	var b strings.Builder
	b.WriteString("companies house software filing: ")
	if e.Op != "" {
		b.WriteString(e.Op)
		b.WriteString(": ")
	}
	b.WriteString(string(e.Kind))
	if e.StatusCode != 0 {
		fmt.Fprintf(&b, " (HTTP %d)", e.StatusCode)
	}
	if e.Err != nil {
		b.WriteString(": ")
		b.WriteString(e.Err.Error())
	}
	return b.String()
}

// Unwrap exposes the underlying cause.
func (e *TransportError) Unwrap() error { return e.Err }

// gatewayError is one entry of the envelope's GovTalk errors block.
type gatewayError struct {
	RaisedBy string `xml:"RaisedBy"`
	Number   string `xml:"Number"`
	Type     string `xml:"Type"`
	Text     string `xml:"Text"`
	Location string `xml:"Location"`
}

// responseEnvelope is the gateway's answer. It is the same GovTalk shape as the
// request, with the body varying by operation.
type responseEnvelope struct {
	XMLName         xml.Name
	EnvelopeVersion string `xml:"EnvelopeVersion"`

	Header struct {
		MessageDetails struct {
			Class         string `xml:"Class"`
			Qualifier     string `xml:"Qualifier"`
			TransactionID string `xml:"TransactionID"`
		} `xml:"MessageDetails"`
	} `xml:"Header"`

	Details struct {
		Errors struct {
			Error []gatewayError `xml:"Error"`
		} `xml:"GovTalkErrors"`
	} `xml:"GovTalkDetails"`

	Body responseBody `xml:"Body"`
}

// responseBody keeps the body as raw XML so each operation can decode the
// document it expects.
type responseBody struct {
	Raw []byte `xml:",innerxml"`
}

// apiError converts the first gateway error into a classified APIError.
func (e *responseEnvelope) apiError() *APIError {
	if e == nil || len(e.Details.Errors.Error) == 0 {
		return nil
	}

	g := e.Details.Errors.Error[0]
	kind := KindGateway
	switch g.Number {
	case errorNumberAuthentication:
		kind = KindAuthentication
	case errorNumberValidation:
		kind = KindValidation
	case errorNumberAccountsCorruption:
		kind = KindAccountsCorruption
	}

	return &APIError{
		Kind:     kind,
		Number:   g.Number,
		Type:     g.Type,
		Text:     g.Text,
		RaisedBy: g.RaisedBy,
		Location: g.Location,
	}
}

// CompanyData is a company's Companies House record as returned by
// GetCompanyData.
//
// Element names follow CompanyData-v3-4.xsd. Note that the registered office
// element is RegisteredOfficeAddress and that MadeUpDate and NextDueDate sit at
// the top level, not under an accounts element; the fixtures shipped with the
// reference implementation use different names and do not match either its own
// parser or the schema.
type CompanyData struct {
	XMLName xml.Name `xml:"CompanyData"`

	CompanyNumber string `xml:"CompanyNumber"`
	CompanyName   string `xml:"CompanyName"`
	CompanyType   string `xml:"CompanyType"`
	Jurisdiction  string `xml:"Jurisdiction"`

	// TradingOnMarket is a schema boolean; it is left as a string so that an
	// unexpected value is visible rather than silently dropped.
	TradingOnMarket string `xml:"TradingOnMarket"`

	MadeUpDate  string `xml:"MadeUpDate"`
	NextDueDate string `xml:"NextDueDate"`

	RegisteredOfficeAddress Address `xml:"RegisteredOfficeAddress"`

	// SICCodes repeats up to four times per CompanyData-v3-4.xsd.
	SICCodes []SICCodeGroup `xml:"SICCodes"`
}

// Address is a Companies House postal address.
type Address struct {
	Premise      string `xml:"Premise"`
	Street       string `xml:"Street"`
	Thoroughfare string `xml:"Thoroughfare"`
	PostTown     string `xml:"PostTown"`
	County       string `xml:"County"`
	Postcode     string `xml:"Postcode"`
	Country      string `xml:"Country"`
}

// SICCodeGroup is one SICCodes element and the codes it carries.
type SICCodeGroup struct {
	SICCode []string `xml:"SICCode"`
}

// SICCodeList flattens the repeated SICCodes groups into the single list the
// reference implementation prints.
func (c *CompanyData) SICCodeList() []string {
	var out []string
	for _, g := range c.SICCodes {
		out = append(out, g.SICCode...)
	}
	return out
}

// SubmissionStatusResponse is the gateway's answer to a submission status
// request.
type SubmissionStatusResponse struct {
	XMLName xml.Name `xml:"SubmissionStatus"`

	Status []SubmissionStatus `xml:"Status"`
}

// SubmissionStatus is the state of one submission.
type SubmissionStatus struct {
	SubmissionNumber string `xml:"SubmissionNumber"`
	StatusCode       string `xml:"StatusCode"`
}
