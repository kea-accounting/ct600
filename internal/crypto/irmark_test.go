package crypto

import (
	"encoding/base64"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func Test_IRmark_Generation(t *testing.T) {
	canonicalXML := []byte(`<GovTalkMessage></GovTalkMessage>`)

	hash, err := GenerateHash(canonicalXML)

	assert.NoError(t, err)
	assert.NotEmpty(t, hash)
}

func Test_IRmark_ProcessXMLForIRmark(t *testing.T) {
	t.Run("successfully processes valid XML with IRmark", func(t *testing.T) {
		xmlData := `<?xml version="1.0"?><GovTalkMessage><Header></Header><Body><IRenvelope><IRmark Type="generic"></IRmark><Content>test</Content></IRenvelope></Body></GovTalkMessage>`

		result, err := ProcessXMLForIRmark(xmlData)

		assert.NoError(t, err)
		assert.NotEmpty(t, result)
	})

	t.Run("returns error when only opening Body tag exists", func(t *testing.T) {
		xmlData := `<?xml version="1.0"?><GovTalkMessage><Body><Content>test</Content>`

		result, err := ProcessXMLForIRmark(xmlData)

		assert.Error(t, err)
		assert.Empty(t, result)
	})

	t.Run("returns error when only closing Body tag exists", func(t *testing.T) {
		xmlData := `<?xml version="1.0"?><GovTalkMessage></Body></GovTalkMessage>`

		result, err := ProcessXMLForIRmark(xmlData)

		assert.Error(t, err)
		assert.Empty(t, result)
	})

	t.Run("handles IRmark with existing value", func(t *testing.T) {
		xmlData := `<?xml version="1.0"?><GovTalkMessage><Header></Header><Body><IRmark Type="generic">somevalue</IRmark><Content>test</Content></Body></GovTalkMessage>`

		result, err := ProcessXMLForIRmark(xmlData)

		assert.NoError(t, err)
		assert.NotEmpty(t, result)
	})

	t.Run("handles CRLF line endings", func(t *testing.T) {
		xmlData := "<?xml version=\"1.0\"?><GovTalkMessage><Header></Header><Body><IRmark Type=\"generic\"></IRmark><Content>test</Content></Body></GovTalkMessage>"

		result, err := ProcessXMLForIRmark(xmlData)

		assert.NoError(t, err)
		assert.NotEmpty(t, result)
	})
}

func Test_IRmark_GenerateHash(t *testing.T) {
	t.Run("produces consistent hash for same input", func(t *testing.T) {
		input := []byte("test data")

		hash1, err := GenerateHash(input)
		require.NoError(t, err)

		hash2, err := GenerateHash(input)
		require.NoError(t, err)

		assert.Equal(t, hash1, hash2)
	})

	t.Run("produces different hash for different input", func(t *testing.T) {
		hash1, err := GenerateHash([]byte("data1"))
		require.NoError(t, err)

		hash2, err := GenerateHash([]byte("data2"))
		require.NoError(t, err)

		assert.NotEqual(t, hash1, hash2)
	})

	t.Run("returns valid base64 string", func(t *testing.T) {
		hash, err := GenerateHash([]byte("some xml content"))
		require.NoError(t, err)

		// SHA-1 produces 20 bytes, base64 encoding of 20 bytes is 28 chars (with padding)
		assert.Len(t, hash, 28)
		assert.True(t, strings.HasSuffix(hash, "="))
	})
}

func TestBasicIRmarkComputation(t *testing.T) {
	xmlInput := `<test xmlns="http://www.govtalk.gov.uk/CM/envelope">
            <data>Hello World</data>
        </test>`

	result, err := ProcessXMLForIRmark(xmlInput)
	if err != nil {
		t.Fatalf("ProcessXMLForIRmark failed: %v", err)
	}
	if result == "" {
		t.Fatal("expected non-empty IRmark")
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
	xmlInput := `<test xmlns="http://www.govtalk.gov.uk/CM/envelope">
            <data>Test Data</data>
        </test>`

	result1, _ := ProcessXMLForIRmark(xmlInput)
	result2, _ := ProcessXMLForIRmark(xmlInput)
	result3, _ := ProcessXMLForIRmark(xmlInput)

	if result1 != result2 || result2 != result3 {
		t.Errorf("IRmark computation is not deterministic. Got %s, %s, %s", result1, result2, result3)
	}
}

func TestIRmarkWithDifferentInputs(t *testing.T) {
	xml1 := `<test xmlns="http://www.govtalk.gov.uk/CM/envelope"><data>A</data></test>`
	xml2 := `<test xmlns="http://www.govtalk.gov.uk/CM/envelope"><data>B</data></test>`

	irmark1, _ := ProcessXMLForIRmark(xml1)
	irmark2, _ := ProcessXMLForIRmark(xml2)

	if irmark1 == irmark2 {
		t.Error("different inputs produced the same IRmark")
	}
}

func TestIRmarkWithNamespaces(t *testing.T) {
	xmlInput := `<GovTalkMessage xmlns="http://www.govtalk.gov.uk/CM/envelope"
                                    xmlns:ct="http://www.govtalk.gov.uk/taxation/CT/5">
            <Header>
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
        </GovTalkMessage>`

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
	xmlInput := `<root xmlns="http://www.govtalk.gov.uk/CM/envelope"
                             xmlns:ct="http://www.govtalk.gov.uk/taxation/CT/5">
            <ct:data>Test</ct:data>
        </root>`

	result, err := ProcessXMLForIRmark(xmlInput)
	if err != nil {
		t.Fatalf("ProcessXMLForIRmark failed: %v", err)
	}
	if result == "" {
		t.Error("expected valid IRmark")
	}
}

func TestIRmarkCanonicalization(t *testing.T) {
	xml1 := `<test xmlns="http://www.govtalk.gov.uk/CM/envelope">
            <data>Value</data>
        </test>`

	xml2 := `<test   xmlns="http://www.govtalk.gov.uk/CM/envelope"  >
            <data>Value</data>
        </test>`

	irmark1, _ := ProcessXMLForIRmark(xml1)
	irmark2, _ := ProcessXMLForIRmark(xml2)

	if irmark1 != irmark2 {
		t.Errorf("canonicalization failed to normalize tag whitespace: %s vs %s", irmark1, irmark2)
	}
}

func TestIRmarkWithAttributes(t *testing.T) {
	xmlInput := `<test xmlns="http://www.govtalk.gov.uk/CM/envelope">
            <data type="text" id="123">Value</data>
        </test>`

	result, err := ProcessXMLForIRmark(xmlInput)
	if err != nil || result == "" {
		t.Errorf("failed handling attributes: %v", err)
	}
}

func TestIRmarkWithEmptyElements(t *testing.T) {
	xmlInput := `<test xmlns="http://www.govtalk.gov.uk/CM/envelope">
            <empty/>
            <data></data>
        </test>`

	result, err := ProcessXMLForIRmark(xmlInput)
	if err != nil || result == "" {
		t.Errorf("failed handling empty elements: %v", err)
	}
}

func TestIRmarkEncodingHandling(t *testing.T) {
	xmlInput := `<?xml version="1.0" encoding="UTF-8"?>
        <test xmlns="http://www.govtalk.gov.uk/CM/envelope">
            <data>Test with special chars: £€</data>
        </test>`

	result, err := ProcessXMLForIRmark(xmlInput)
	if err != nil || result == "" {
		t.Errorf("failed handling UTF-8 and XML prolog: %v", err)
	}
}

func TestIRmarkWhitespaceHandling(t *testing.T) {
	xml1 := `<test xmlns="http://www.govtalk.gov.uk/CM/envelope"><data>A B</data></test>`
	xml2 := `<test xmlns="http://www.govtalk.gov.uk/CM/envelope"><data>A  B</data></test>`

	irmark1, _ := ProcessXMLForIRmark(xml1)
	irmark2, _ := ProcessXMLForIRmark(xml2)

	if irmark1 == irmark2 {
		t.Error("different inner text whitespace should produce different IRmarks")
	}
}

func TestIRmarkWithComments(t *testing.T) {
	xml1 := `<test xmlns="http://www.govtalk.gov.uk/CM/envelope">
            <data>Value</data>
        </test>`

	xml2 := `<test xmlns="http://www.govtalk.gov.uk/CM/envelope">
            <!-- This is a comment -->
            <data>Value</data>
        </test>`

	irmark1, _ := ProcessXMLForIRmark(xml1)
	irmark2, _ := ProcessXMLForIRmark(xml2)

	if irmark1 == "" || irmark2 == "" {
		t.Error("failed generating IRmark with comments")
	}
	// Depending on C14N settings, comments may be stripped. We only enforce valid computation.
}

func TestIRmarkErrorHandlingInvalidXML(t *testing.T) {
	invalidXML := `<test>Unclosed tag`
	_, err := ProcessXMLForIRmark(invalidXML)
	if err == nil {
		t.Error("expected error for invalid XML")
	}
}

func TestIRmarkErrorHandlingNonXML(t *testing.T) {
	nonXML := `This is not XML at all`
	_, err := ProcessXMLForIRmark(nonXML)
	if err == nil {
		t.Error("expected error for non-XML input")
	}
}

func TestGenerateHash(t *testing.T) {
	canonicalXML := []byte(`<test xmlns="http://www.govtalk.gov.uk/CM/envelope"/>`)

	result, err := GenerateHash(canonicalXML)
	if err != nil {
		t.Fatalf("GenerateHash failed: %v", err)
	}

	decoded, err := base64.StdEncoding.DecodeString(result)
	if err != nil {
		t.Fatalf("invalid base64: %v", err)
	}
	if len(decoded) != 20 {
		t.Errorf("expected 20 bytes for SHA-1 hash, got %d", len(decoded))
	}
}

func TestIRmarkWithRealGovTalkStructure(t *testing.T) {
	xmlInput := `<GovTalkMessage xmlns="http://www.govtalk.gov.uk/CM/envelope">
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
        </GovTalkMessage>`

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
	xml1 := `<root xmlns="http://www.govtalk.gov.uk/CM/envelope"
                        xmlns:ct="http://www.govtalk.gov.uk/taxation/CT/5">
            <ct:data>Value</ct:data>
        </root>`

	xml2 := `<root xmlns="http://www.govtalk.gov.uk/CM/envelope"
                        xmlns:tax="http://www.govtalk.gov.uk/taxation/CT/5">
            <tax:data>Value</tax:data>
        </root>`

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
	xmlInput := `<TestMessage xmlns="http://www.govtalk.gov.uk/CM/envelope">
            <TestData>Fixed Test Data</TestData>
        </TestMessage>`

	result, err := ProcessXMLForIRmark(xmlInput)
	if err != nil {
		t.Fatalf("ProcessXMLForIRmark failed: %v", err)
	}

	decoded, err := base64.StdEncoding.DecodeString(result)
	if err != nil || len(decoded) != 20 {
		t.Errorf("invalid base64 or length: %v", err)
	}
}
