package models

import (
	"encoding/base64"
	"strings"
	"time"
)

// CHAccountsRequest is a Companies House statutory accounts submission.
//
// The accounts document is supplied by the caller rather than rendered here.
// Companies House validates it against its own accepted taxonomies (UK-IFRS,
// FRS 102, FRS 105) and rejects anything else with a validation error. Kea's
// renderer targets HMRC's CT600 computational taxonomy, so its output is not a
// Companies House document and must not be posted as one.
type CHAccountsRequest struct {
	// CompanyID files against a saved company in the web app. Optional; when
	// set, CompanyNumber must match the saved company.
	CompanyID string `json:"company_id,omitempty"`

	// CompanyName is the company's registered name as Companies House holds
	// it; a mismatch is rejected. It defaults to the saved company's name, and
	// is read from Companies House itself when neither is available.
	CompanyName string `json:"company_name,omitempty"`

	CompanyNumber string `json:"company_number"`

	// CompanyAuthenticationCode authorises this filing for the company. It is
	// collected per filing and never stored (see CONTEXT.md / ADR 0002).
	CompanyAuthenticationCode string `json:"company_authentication_code"`

	// CompanyType is the Companies House company type code, for example "EW".
	// Defaults to CH_DEFAULT_COMPANY_TYPE.
	CompanyType string `json:"company_type,omitempty"`

	// ContactName and ContactNumber reach Companies House staff if they need
	// to query the submission. They default to the presenter's contact details.
	ContactName   string `json:"contact_name,omitempty"`
	ContactNumber string `json:"contact_number,omitempty"`

	// MadeUpDate is the accounting reference date, YYYY-MM-DD. It is also the
	// period_end recorded against the filing.
	MadeUpDate string `json:"made_up_date"`

	// DateSigned is the date the accounts were signed, YYYY-MM-DD.
	DateSigned string `json:"date_signed"`

	// DocumentDate is the date the document is dated, YYYY-MM-DD. Defaults to
	// MadeUpDate.
	DocumentDate string `json:"document_date,omitempty"`

	// AccountsIXBRL is the base64-encoded iXBRL accounts document. It must
	// conform to a taxonomy Companies House accepts.
	AccountsIXBRL string `json:"accounts_ixbrl"`

	// Filename is the name the document is stored under at Companies House.
	// Defaults to "accounts.html".
	Filename string `json:"filename,omitempty"`

	// DryRun validates the request and renders nothing outbound, so a caller
	// can preflight without spending a submission number.
	DryRun bool `json:"dry_run,omitempty"`

	// Confirmation must be LiveConfirmation to submit. Companies House has no
	// sandbox for accounts filing, so a real submission always needs the
	// explicit typed confirmation.
	Confirmation string `json:"confirmation,omitempty"`
}

// CHAccountsCreatedResponse is the data payload of a 202 Companies House
// submission response, and of a 200 dry run.
type CHAccountsCreatedResponse struct {
	FilingID string `json:"filing_id"`

	// SubmissionID is the S00001-form identifier Companies House knows the
	// submission by. It is allocated before the request is sent, so it is
	// present even when the outcome is unknown — which is exactly when a
	// caller needs it to ask for the submission's status.
	SubmissionID string `json:"submission_id,omitempty"`

	CompanyNumber string `json:"company_number"`
	Status        string `json:"status"`

	// DryRun marks a response that validated without contacting Companies House.
	DryRun bool `json:"dry_run,omitempty"`

	Validation string       `json:"validation,omitempty"`
	Warnings   []FieldIssue `json:"warnings,omitempty"`
}

// ValidateCHAccounts checks a Companies House accounts submission.
//
// requireCredentials controls whether the company authentication code is
// demanded: real submissions need it, dry runs do not.
func ValidateCHAccounts(req CHAccountsRequest, requireCredentials bool) *ValidationResult {
	res := &ValidationResult{}
	addErr := func(i FieldIssue) { res.Errors = append(res.Errors, i) }
	addWarn := func(i FieldIssue) { res.Warnings = append(res.Warnings, i) }

	if strings.TrimSpace(req.CompanyNumber) == "" {
		addErr(errIssue("company_number", "", "Company number is required"))
	} else if n := strings.TrimSpace(req.CompanyNumber); len(n) != 8 {
		addErr(errIssue("company_number", "", "Company number must be 8 characters"))
	}

	if requireCredentials && strings.TrimSpace(req.CompanyAuthenticationCode) == "" {
		addErr(errIssue("company_authentication_code", "",
			"Company authentication code is required to file with Companies House"))
	}

	validateCHDate := func(field, value, label string) {
		if strings.TrimSpace(value) == "" {
			addErr(errIssue(field, "", "%s is required", label))
			return
		}
		if _, err := time.Parse("2006-01-02", strings.TrimSpace(value)); err != nil {
			addErr(errIssue(field, "", "%s %q is not a valid date (YYYY-MM-DD)", label, value))
		}
	}
	validateCHDate("made_up_date", req.MadeUpDate, "Made-up date")
	validateCHDate("date_signed", req.DateSigned, "Date signed")
	if d := strings.TrimSpace(req.DocumentDate); d != "" {
		validateCHDate("document_date", d, "Document date")
	}

	// The document is carried base64-encoded, as the gateway requires.
	decoded, err := base64.StdEncoding.DecodeString(strings.TrimSpace(req.AccountsIXBRL))
	switch {
	case strings.TrimSpace(req.AccountsIXBRL) == "":
		addErr(errIssue("accounts_ixbrl", "", "Accounts document is required"))
	case err != nil:
		addErr(errIssue("accounts_ixbrl", "", "Accounts document is not valid base64"))
	case len(decoded) == 0:
		addErr(errIssue("accounts_ixbrl", "", "Accounts document is empty"))
	case !isProbablyXBRL(decoded):
		// A cheap preflight. Companies House would reject this anyway, but it
		// costs nothing to say so here instead of burning a submission number.
		addWarn(errIssue("accounts_ixbrl", "",
			"Accounts document does not look like iXBRL: no inline XBRL namespace found"))
	}

	return res
}

// isProbablyXBRL reports whether a document carries the inline XBRL namespace.
// It is a heuristic guard, not a conformance check.
func isProbablyXBRL(doc []byte) bool {
	return strings.Contains(string(doc), "http://www.xbrl.org/2013/inlineXBRL")
}
