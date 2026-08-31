package crypto

import (
	"bytes"
	"crypto/sha1"
	"encoding/base64"
	"encoding/xml"
	"fmt"

	"github.com/beevik/etree"
	"github.com/ucarion/c14n"
)

// ProcessXMLForIRmark mimics the Python implementation by manipulating the
// XML tree to enforce strict HMRC namespaces before canonicalizing.
func ProcessXMLForIRmark(xmlData string) (string, error) {
	doc := etree.NewDocument()
	if err := doc.ReadFromString(xmlData); err != nil {
		return "", fmt.Errorf("error reading xml with etree: %w", err)
	}

	root := doc.Root()
	if root == nil {
		return "", fmt.Errorf("XML has no root element")
	}

	// 1. Modify the root element IN-PLACE
	// Force the root element to use the default namespace (no prefix)
	root.Space = ""

	// Clear all existing attributes
	root.Attr = nil

	// Explicitly apply the GovTalk and CT namespaces
	root.CreateAttr("xmlns", "http://www.govtalk.gov.uk/CM/envelope")
	root.CreateAttr("xmlns:ct", "http://www.govtalk.gov.uk/taxation/CT/5")

	// 2. Create a clean document for output
	// Moving the modified root into a fresh Document automatically strips
	// any <?xml ...?> declarations (ProcInst) from the original doc payload.
	cleanDoc := etree.NewDocument()
	cleanDoc.WriteSettings = etree.WriteSettings{
		CanonicalEndTags: true,
		CanonicalText:    true,
		CanonicalAttrVal: true,
	}
	cleanDoc.SetRoot(root)

	var buf bytes.Buffer
	if _, err := cleanDoc.WriteTo(&buf); err != nil {
		return "", fmt.Errorf("error writing XML: %w", err)
	}

	// 3. Run the strict W3C Canonicalizer
	c14nDec := xml.NewDecoder(bytes.NewReader(buf.Bytes()))
	canonicalXML, err := c14n.Canonicalize(c14nDec)
	if err != nil {
		return "", fmt.Errorf("error running c14n: %w", err)
	}

	return GenerateHash(canonicalXML)
}

func GenerateHash(canonicalXML []byte) (string, error) {
	hasher := sha1.New()
	hasher.Write(canonicalXML)
	return base64.StdEncoding.EncodeToString(hasher.Sum(nil)), nil
}
