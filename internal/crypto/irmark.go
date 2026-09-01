package crypto

import (
	"context"
	"crypto/sha1"
	"encoding/base64"
	"fmt"
	"os"

	"github.com/lestrrat-go/helium"
	"github.com/lestrrat-go/helium/c14n"
)

// ProcessXMLForIRmark takes the raw XML bytes, canonicalizes them to W3C C14N 1.0,
// and returns the SHA1 base64 hash.
func ProcessXMLForIRmark(xmlBytes []byte) (string, error) {
	ctx := context.Background()

	// Parse the XML with helium
	doc, err := helium.NewParser().Parse(ctx, xmlBytes)
	if err != nil {
		return "", fmt.Errorf("error parsing xml with helium: %w", err)
	}
	defer doc.Free()

	// Serialize the document using strict W3C Canonical XML 1.0 rules.
	// Because we fed it <Body xmlns="..."> it will canonicalize it perfectly.
	canonicalXML, err := c14n.NewCanonicalizer(c14n.C14N10).CanonicalizeTo(doc)
	if err != nil {
		return "", fmt.Errorf("error generating C14N: %w", err)
	}

	// Debug dump to compare against Python
	os.WriteFile("/tmp/ct600_debug_payload_pre.xml", canonicalXML, 0644)

	// Hash the canonicalized output
	hasher := sha1.New()
	hasher.Write(canonicalXML)
	return base64.StdEncoding.EncodeToString(hasher.Sum(nil)), nil
}
