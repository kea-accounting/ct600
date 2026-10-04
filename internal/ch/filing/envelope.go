package filing

import (
	"crypto/md5"
	"encoding/hex"
	"encoding/xml"
	"fmt"
)

// SenderIDDigest and AuthenticationDigest derive the identifiers the gateway
// authenticates against.
//
// MD5 is used because the Companies House Software Filing gateway specifies it,
// not as a security control. Both values are one-way digests of the presenter ID
// and authentication value, so the credentials themselves never cross the wire.
// The protocol offers no stronger option: the XSD permits only clear, CHMD5 and
// W3Csigned, and the reference implementation pairs "clear" with these digests.
func digest(s string) string {
	sum := md5.Sum([]byte(s))
	return hex.EncodeToString(sum[:])
}

// SenderIDDigest returns the SenderID the gateway expects for a presenter.
func SenderIDDigest(presenterID string) string { return digest(presenterID) }

// AuthenticationDigest returns the Authentication/Value the gateway expects for
// an authentication value.
func AuthenticationDigest(authenticationValue string) string { return digest(authenticationValue) }

// Envelope is the GovTalk message wrapper. Field order follows the sequence
// declared by Egov_ch-v2-0.xsd; the schema is order-sensitive.
type Envelope struct {
	XMLName xml.Name `xml:"http://www.govtalk.gov.uk/CM/envelope GovTalkMessage"`

	// Go's encoding/xml cannot be told to emit a preferred namespace prefix, so
	// xsi:schemaLocation is written with a literal attribute name and the prefix
	// is declared by hand. Declaring the namespace separately is required: an
	// undeclared prefix would not be well-formed XML.
	XMLNSXSI       string `xml:"xmlns:xsi,attr"`
	SchemaLocation string `xml:"xsi:schemaLocation,attr"`

	EnvelopeVersion string         `xml:"EnvelopeVersion"`
	Header          Header         `xml:"Header"`
	Details         GovTalkDetails `xml:"GovTalkDetails"`
	Body            Body           `xml:"Body"`
}

// Header carries the routing and authentication material.
type Header struct {
	MessageDetails MessageDetails `xml:"MessageDetails"`
	SenderDetails  SenderDetails  `xml:"SenderDetails"`
}

// MessageDetails selects the operation and carries the transaction ID.
type MessageDetails struct {
	// Class names the gateway operation, for example "Accounts".
	Class string `xml:"Class"`

	// Qualifier is "request" outbound.
	Qualifier string `xml:"Qualifier"`

	// TransactionID must be unique within the presenter.
	TransactionID string `xml:"TransactionID"`

	// GatewayTest is "1" for a test message and "0" for a live one.
	GatewayTest string `xml:"GatewayTest"`
}

// SenderDetails identifies and authenticates the presenter.
type SenderDetails struct {
	IDAuthentication IDAuthentication `xml:"IDAuthentication"`
	EmailAddress     string           `xml:"EmailAddress,omitempty"`
}

// IDAuthentication is the presenter's identity and its proof of possession.
type IDAuthentication struct {
	SenderID       string       `xml:"SenderID"`
	Authentication GovTalkAuthn `xml:"Authentication"`
}

// GovTalkAuthn is a single authentication method and its value.
type GovTalkAuthn struct {
	Method string `xml:"Method"`
	Value  string `xml:"Value"`
}

// GovTalkDetails carries keys and, on a response, gateway errors.
type GovTalkDetails struct {
	Keys GovTalkKeys `xml:"Keys"`
}

// GovTalkKeys is present but empty; the Software Filing gateway does not use
// GovTalk message keys for these operations.
type GovTalkKeys struct{}

// Body carries exactly one request document. The Companies House schemas place
// each document type in a different namespace, so every field pins both the
// namespace and the element name. Nil fields are omitted by encoding/xml, so
// exactly one of them is set.
type Body struct {
	CompanyDataRequest *CompanyDataRequest
	Accounts           *FormSubmission
	SubmissionStatus   *GetSubmissionStatus
}

// newEnvelope builds the envelope for one operation, drawing a fresh
// transaction ID from the counter.
func newEnvelope(cfg Config, counter Counter, class string, body Body, nextTx func() (string, error)) (*Envelope, error) {
	txID, err := nextTx()
	if err != nil {
		return nil, fmt.Errorf("companies house software filing: transaction id: %w", err)
	}

	testFlag := cfg.TestFlag
	if testFlag == "" {
		testFlag = "0"
	}

	return &Envelope{
		XMLNSXSI:        XSINamespace,
		SchemaLocation:  EnvelopeNamespace + " " + EnvelopeSchema,
		EnvelopeVersion: EnvelopeVersion,
		Header: Header{
			MessageDetails: MessageDetails{
				Class:         class,
				Qualifier:     QualifierRequest,
				TransactionID: txID,
				GatewayTest:   testFlag,
			},
			SenderDetails: SenderDetails{
				IDAuthentication: IDAuthentication{
					SenderID: SenderIDDigest(cfg.PresenterID),
					Authentication: GovTalkAuthn{
						Method: AuthenticationMethod,
						Value:  AuthenticationDigest(cfg.AuthenticationValue),
					},
				},
				EmailAddress: cfg.Email,
			},
		},
		Details: GovTalkDetails{Keys: GovTalkKeys{}},
		Body:    body,
	}, nil
}

// Marshal renders the envelope as an XML document including the declaration.
func (e *Envelope) Marshal() ([]byte, error) {
	out, err := xml.MarshalIndent(e, "", "\t")
	if err != nil {
		return nil, fmt.Errorf("companies house software filing: marshal envelope: %w", err)
	}
	return append([]byte(xml.Header), out...), nil
}
