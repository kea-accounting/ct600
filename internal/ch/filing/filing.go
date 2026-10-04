// Package filing is a Go port of the Companies House Software Filing API
// client (github.com/cybermaggedon/companies-house-filing).
//
// The Software Filing API is a separate gateway from the Companies House
// public-data Web API that package ch uses for prefill. Software Filing is an
// authenticated XML interface at xmlgw.companieshouse.gov.uk: requests are
// GovTalk envelopes carrying a presenter ID, an authentication value and a
// company authentication code, and they are addressed by the presenter rather
// than by a public API key.
//
// It supports the accounts lifecycle:
//
//	GetCompanyData       verify credentials and read the company's CH record
//	SubmitAccounts       submit an iXBRL accounts document
//	GetSubmissionStatus  poll the status of a previous submission
//	GetAccountsImage     fetch the stored image of a submission
//
// # Credentials
// Presenter ID and authentication value belong to the platform operator, who
// must be registered as an approved software filer. The company
// authentication code belongs to the company being filed for and belongs to the
// person preparing the filing. None of these are persisted here; see
// docs/adr/0004-ch-software-filing-api.md.
//
// # Differences from the Python original
// The upstream library keeps its transaction and submission counters in a local
// state.json file. That cannot work for a multi-tenant service, so counters are
// supplied by the caller through Counter.
package filing

import (
	"errors"
	"fmt"
)

const (
	// EnvelopeNamespace is the GovTalk envelope namespace used by the
	// Companies House gateway.
	EnvelopeNamespace = "http://www.govtalk.gov.uk/CM/envelope"

	// GatewayNamespace is the namespace shared by the non-FormSubmission body
	// documents (company data and submission status).
	GatewayNamespace = "http://xmlgw.companieshouse.gov.uk"

	// HeaderNamespace is the namespace of the FormSubmission accounts document.
	HeaderNamespace = "http://xmlgw.companieshouse.gov.uk/Header"

	// XSINamespace is the XML Schema instance namespace, declared explicitly on
	// every document so that xsi:schemaLocation resolves.
	XSINamespace = "http://www.w3.org/2001/XMLSchema-instance"

	// EnvelopeSchema is the schema named by an envelope's xsi:schemaLocation.
	EnvelopeSchema = "http://xmlgw.companieshouse.gov.uk/v2-1/schema/Egov_ch-v2-0.xsd"

	// CompanyDataSchema is the schema of the company data request document.
	CompanyDataSchema = "http://xmlgw.companieshouse.gov.uk/v2-1/schema/CompanyData-v3-4.xsd"

	// FormSubmissionSchema is the schema of the accounts FormSubmission document.
	FormSubmissionSchema = "http://xmlgw.companieshouse.gov.uk/v1-1/schema/forms/FormSubmission-v2-11.xsd"

	// SubmissionStatusSchema is the schema of the submission status request
	// document.
	SubmissionStatusSchema = "http://xmlgw.companieshouse.gov.uk/v2-1/schema/GetSubmissionStatus-v2-5.xsd"

	// EnvelopeVersion is the envelope version sent on requests. The gateway
	// answers with its own version, which callers need not match.
	EnvelopeVersion = "1.0"

	// QualifierRequest marks an outbound envelope as a request.
	QualifierRequest = "request"
)

// Gateway classes. Class is restricted by the envelope schema to a name of
// 4-32 characters.
const (
	ClassCompanyDataRequest = "CompanyDataRequest"
	ClassAccounts           = "Accounts"
	ClassAccountsImage      = "AccountsImage"
	ClassGetSubmissionStat  = "GetSubmissionStatus"
)

// Document constants for an accounts submission.
const (
	// FormIdentifierAccounts is the FormIdentifier of an accounts submission and
	// is also the envelope Class for SubmitAccounts.
	FormIdentifierAccounts = "Accounts"

	// DocumentCategoryAccounts is the Document/Category of an accounts submission.
	DocumentCategoryAccounts = "ACCOUNTS"

	// DocumentContentType is the Document/ContentType of an accounts submission.
	// Companies House expects the base64-wrapped iXBRL document to declare XML.
	DocumentContentType = "application/xml"

	// DefaultLanguage is the FormHeader/Language of an accounts submission.
	DefaultLanguage = "EN"
)

// DefaultGatewayURL is the production Software Filing gateway.
const DefaultGatewayURL = "https://xmlgw.companieshouse.gov.uk/v1-0/xmlgw/Gateway"

// ErrNotConfigured is returned when a required Software Filing credential or
// company attribute is missing. Callers should surface it as a configuration
// error rather than retrying.
var ErrNotConfigured = errors.New("companies house software filing not configured")

// Config holds everything needed to talk to the gateway for one company.
//
// PresenterID and AuthenticationValue identify the approved software filer and
// are operator-wide. CompanyNumber and CompanyAuthenticationCode identify the
// company being filed for and are per-filing.
type Config struct {
	// PresenterID is the software filer's Companies House presenter ID.
	PresenterID string

	// AuthenticationValue is the presenter authentication value issued with the
	// presenter ID. It is never transmitted in the clear: the gateway receives
	// its MD5 digest (see AuthenticationDigest).
	AuthenticationValue string

	// CompanyNumber is the 8-character company registration number, zero-padded.
	CompanyNumber string

	// CompanyAuthenticationCode is the company authentication code (8 characters)
	// used to authorise filings for the company.
	CompanyAuthenticationCode string

	// CompanyType is the Companies House company type code, for example "EW".
	CompanyType string

	// Email is the presenter contact address recorded on every submission.
	Email string

	// ContactName and ContactNumber are shown to Companies House staff if they
	// need to query a submission.
	ContactName   string
	ContactNumber string

	// PackageReference is the presenter's package reference; Companies House
	// defaults it to "0000".
	PackageReference string

	// GatewayURL overrides DefaultGatewayURL. Empty means production.
	GatewayURL string

	// TestFlag is the GatewayTest flag. "1" marks the message as a test,
	// "0" (the default) as live.
	TestFlag string
}

// AuthenticationMethod is the SenderDetails/IDAuthentication/Authentication/
// Method value.
//
// The XSD permits clear, CHMD5 and W3Csigned. The reference implementation sends
// "clear" alongside the MD5 digest of the authentication value, and that pairing
// is what has been exercised against the live gateway, so it is the default here.
const AuthenticationMethod = "clear"

// validate reports the first missing required field. It is deliberately a
// configuration check rather than a schema check: submitting with an incomplete
// configuration burns a transaction ID and produces an opaque gateway error.
func (c Config) validate() error {
	required := []struct{ name, value string }{
		{"presenter ID", c.PresenterID},
		{"authentication value", c.AuthenticationValue},
		{"company number", c.CompanyNumber},
		{"company authentication code", c.CompanyAuthenticationCode},
	}
	for _, f := range required {
		if f.value == "" {
			return fmt.Errorf("%w: missing %s", ErrNotConfigured, f.name)
		}
	}
	return nil
}
