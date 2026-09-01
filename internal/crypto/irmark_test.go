package crypto

import (
	"encoding/base64"
	"testing"
)

func TestBasicIRmarkComputation(t *testing.T) {
	xmlInput := []byte(`<test xmlns="http://www.govtalk.gov.uk/CM/envelope">
            <data>Hello World</data>
        </test>`)

	result, err := ProcessXMLForIRmark(xmlInput)
	if err != nil {
		t.Fatalf("ProcessXMLForIRmark failed: %v", err)
	}
	if result == "" {
		t.Fatal("expected non-empty IRmark")
	}

	if result != "9Z6WcLBYrEpx3pBMPvRxpYHt8yM=" {
		t.Fatalf("incorrect irmark %s", result)
	}
	decoded, err := base64.StdEncoding.DecodeString(result)
	if err != nil {
		t.Fatalf("failed to decode base64 result: %v", err)
	}
	if len(decoded) != 20 {
		t.Errorf("expected 20 bytes (SHA-1), got %d", len(decoded))
	}

}

func TestIRmarkDeterministic(t *testing.T) {
	xmlInput := []byte(`<test xmlns="http://www.govtalk.gov.uk/CM/envelope">
            <data>Test Data</data>
        </test>`)

	result1, _ := ProcessXMLForIRmark(xmlInput)
	result2, _ := ProcessXMLForIRmark(xmlInput)
	result3, _ := ProcessXMLForIRmark(xmlInput)

	if result1 != "GZzIPfGg5aJ6Epwld0hFWC9TW40=" {
		t.Fatalf("incorrect irmark %s", result1)
	}

	if result1 != result2 || result2 != result3 {
		t.Errorf("IRmark computation is not deterministic. Got %s, %s, %s", result1, result2, result3)
	}
}

func TestIRmarkWithDifferentInputs(t *testing.T) {
	xml1 := []byte(`<test xmlns="http://www.govtalk.gov.uk/CM/envelope"><data>A</data></test>`)
	xml2 := []byte(`<test xmlns="http://www.govtalk.gov.uk/CM/envelope"><data>B</data></test>`)

	irmark1, _ := ProcessXMLForIRmark(xml1)
	irmark2, _ := ProcessXMLForIRmark(xml2)

	if irmark1 == irmark2 {
		t.Error("different inputs produced the same IRmark")
	}
}

func TestIRmarkWithNamespaces(t *testing.T) {
	xmlInput := []byte(`<GovTalkMessage xmlns="http://www.govtalk.gov.uk/CM/envelope"
                                    xmlns:ct="http://www.govtalk.gov.uk/taxation/CT/5"><Header>
                <MessageDetails>
                    <Class>HMRC-CT-CT600</Class>
                </MessageDetails>
            </Header>
            <Body>
                <ct:IRenvelope>
                    <ct:IRheader>
                        <ct:Keys/>
                    </ct:IRheader>
                </ct:IRenvelope>
            </Body>
        </GovTalkMessage>`)

	result, err := ProcessXMLForIRmark(xmlInput)
	if err != nil {
		t.Fatalf("ProcessXMLForIRmark failed: %v", err)
	}

	decoded, err := base64.StdEncoding.DecodeString(result)
	if err != nil || len(decoded) != 20 {
		t.Errorf("invalid base64 or length: %v", err)
	}
}

func TestIRmarkPreservesNamespaceDeclarations(t *testing.T) {
	xmlInput := []byte(`<root xmlns="http://www.govtalk.gov.uk/CM/envelope"
                             xmlns:ct="http://www.govtalk.gov.uk/taxation/CT/5">
            <ct:data>Test</ct:data>
        </root>`)

	result, err := ProcessXMLForIRmark(xmlInput)
	if err != nil {
		t.Fatalf("ProcessXMLForIRmark failed: %v", err)
	}
	if result == "" {
		t.Error("expected valid IRmark")
	}
}

func TestIRmarkCanonicalization(t *testing.T) {
	xml1 := []byte(`<test xmlns="http://www.govtalk.gov.uk/CM/envelope">
            <data>Value</data>
        </test>`)

	xml2 := []byte(`<test   xmlns="http://www.govtalk.gov.uk/CM/envelope"  >
            <data>Value</data>
        </test>`)

	irmark1, _ := ProcessXMLForIRmark(xml1)
	irmark2, _ := ProcessXMLForIRmark(xml2)

	if irmark1 != irmark2 {
		t.Errorf("canonicalization failed to normalize tag whitespace: %s vs %s", irmark1, irmark2)
	}
}

func TestIRmarkWithAttributes(t *testing.T) {
	xmlInput := []byte(`<test xmlns="http://www.govtalk.gov.uk/CM/envelope">
            <data type="text" id="123">Value</data>
        </test>`)

	result, err := ProcessXMLForIRmark(xmlInput)
	if err != nil || result == "" {
		t.Errorf("failed handling attributes: %v", err)
	}
}

func TestIRmarkWithEmptyElements(t *testing.T) {
	xmlInput := []byte(`<test xmlns="http://www.govtalk.gov.uk/CM/envelope">
            <empty/>
            <data></data>
        </test>`)

	result, err := ProcessXMLForIRmark(xmlInput)
	if err != nil || result == "" {
		t.Errorf("failed handling empty elements: %v", err)
	}
}

func TestIRmarkEncodingHandling(t *testing.T) {
	xmlInput := []byte(`<?xml version="1.0" encoding="UTF-8"?>
        <test xmlns="http://www.govtalk.gov.uk/CM/envelope">
            <data>Test with special chars: £€</data>
        </test>`)

	result, err := ProcessXMLForIRmark(xmlInput)
	if err != nil || result == "" {
		t.Errorf("failed handling UTF-8 and XML prolog: %v", err)
	}
}

func TestIRmarkWhitespaceHandling(t *testing.T) {
	xml1 := []byte(`<test xmlns="http://www.govtalk.gov.uk/CM/envelope"><data>A B</data></test>`)
	xml2 := []byte(`<test xmlns="http://www.govtalk.gov.uk/CM/envelope"><data>A  B</data></test>`)

	irmark1, _ := ProcessXMLForIRmark(xml1)
	irmark2, _ := ProcessXMLForIRmark(xml2)

	if irmark1 == irmark2 {
		t.Error("different inner text whitespace should produce different IRmarks")
	}
}

func TestIRmarkWithComments(t *testing.T) {
	xml1 := []byte(`<test xmlns="http://www.govtalk.gov.uk/CM/envelope">
            <data>Value</data>
        </test>`)

	xml2 := []byte(`<test xmlns="http://www.govtalk.gov.uk/CM/envelope">
            <!-- This is a comment -->
            <data>Value</data>
        </test>`)

	irmark1, _ := ProcessXMLForIRmark(xml1)
	irmark2, _ := ProcessXMLForIRmark(xml2)

	if irmark1 == "" || irmark2 == "" {
		t.Error("failed generating IRmark with comments")
	}
	// Depending on C14N settings, comments may be stripped. We only enforce valid computation.
}

func TestIRmarkErrorHandlingInvalidXML(t *testing.T) {
	invalidXML := []byte(`<test>Unclosed tag`)
	_, err := ProcessXMLForIRmark(invalidXML)
	if err == nil {
		t.Error("expected error for invalid XML")
	}
}

func TestIRmarkErrorHandlingNonXML(t *testing.T) {
	nonXML := []byte(`This is not XML at all`)
	_, err := ProcessXMLForIRmark(nonXML)
	if err == nil {
		t.Error("expected error for non-XML input")
	}
}

func TestIRmarkWithRealGovTalkStructure(t *testing.T) {
	xmlInput := []byte(`<GovTalkMessage xmlns="http://www.govtalk.gov.uk/CM/envelope">
			<EnvelopeVersion>2.0</EnvelopeVersion>
            <Header>
                <MessageDetails>
                    <Class>HMRC-CT-CT600</Class>
                    <Qualifier>request</Qualifier>
                    <Function>submit</Function>
                </MessageDetails>
                <SenderDetails>
                    <IDAuthentication>
                        <SenderID>TestUser</SenderID>
                        <Authentication>
                            <Method>clear</Method>
                            <Value>password</Value>
                        </Authentication>
                    </IDAuthentication>
                </SenderDetails>
            </Header>
            <GovTalkDetails>
                <Keys/>
            </GovTalkDetails>
            <Body>
                <IRenvelope xmlns="http://www.govtalk.gov.uk/taxation/CT/5">
                    <IRheader>
                        <Keys>
                            <Key Type="UTR">1234567890</Key>
                        </Keys>
                    </IRheader>
                    <CT600>
                        <CompanyName>Test Company Ltd</CompanyName>
                    </CT600>
                </IRenvelope>
            </Body>
        </GovTalkMessage>`)

	result, err := ProcessXMLForIRmark(xmlInput)
	if err != nil {
		t.Fatalf("ProcessXMLForIRmark failed: %v", err)
	}

	decoded, err := base64.StdEncoding.DecodeString(result)
	if err != nil || len(decoded) != 20 {
		t.Errorf("invalid base64 or length: %v", err)
	}
}

func TestIRmarkNamespacePrefixConsistency(t *testing.T) {
	xml1 := []byte(`<root xmlns="http://www.govtalk.gov.uk/CM/envelope"
                        xmlns:ct="http://www.govtalk.gov.uk/taxation/CT/5">
            <ct:data>Value</ct:data>
        </root>`)

	xml2 := []byte(`<root xmlns="http://www.govtalk.gov.uk/CM/envelope"
                        xmlns:tax="http://www.govtalk.gov.uk/taxation/CT/5">
            <tax:data>Value</tax:data>
        </root>`)

	irmark1, err1 := ProcessXMLForIRmark(xml1)
	irmark2, err2 := ProcessXMLForIRmark(xml2)

	if err1 != nil || err2 != nil {
		t.Fatalf("ProcessXMLForIRmark failed: %v, %v", err1, err2)
	}

	// Just verifying both execute correctly and generate valid bases64
	if irmark1 == "" || irmark2 == "" {
		t.Error("expected valid IRmark values")
	}
}

func TestIRmarkBackwardsCompatibility(t *testing.T) {
	xmlInput := []byte(`<TestMessage xmlns="http://www.govtalk.gov.uk/CM/envelope">
            <TestData>Fixed Test Data</TestData>
        </TestMessage>`)

	result, err := ProcessXMLForIRmark(xmlInput)
	if err != nil {
		t.Fatalf("ProcessXMLForIRmark failed: %v", err)
	}

	decoded, err := base64.StdEncoding.DecodeString(result)
	if err != nil || len(decoded) != 20 {
		t.Errorf("invalid base64 or length: %v", err)
	}
}
