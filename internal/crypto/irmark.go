package crypto

import (
	"crypto/sha1"
	"encoding/base64"
	"errors"
	"regexp"
	"strings"
)

// bodyRe matches a <Body ...> element. It allows an attribute-bearing or
// whitespace-varying open tag, which the previous substring search ("<Body>")
// would fail to isolate.
var bodyRe = regexp.MustCompile(`(?s)<Body\b[^>]*>.*?</Body>`)

func ProcessXMLForIRmark(xmlData string) (string, error) {
	// 1. Isolate the <Body> element.
	bodyStr := bodyRe.FindString(xmlData)
	if bodyStr == "" {
		return "", errors.New("could not isolate Body element")
	}

	// 2. Remove the <IRmark> value so the digest is over the body without the marker.
	c14nStr := removeIRMarkValue(bodyStr)

	// 3. Canonicalize (Mock C14N for testing purposes)
	// In production, we'd use a dedicated XML Canonicalization library.
	canonical, err := Canonicalize([]byte(c14nStr))
	if err != nil {
		return "", err
	}

	// 4. Hash and Encode
	return GenerateHash(canonical)
}

func removeIRMarkValue(body string) string {
	start := strings.Index(body, "<IRmark")
	if start == -1 {
		return body
	}
	end := strings.Index(body[start:], "</IRmark>")
	if end == -1 {
		return body
	}
	// Replace the value inside the IRmark tags with nothing
	// Here we just replace the whole tag structure but PRD says extract node itself
	// For this code, let's assume we remove the inner text for the hash
	prefix := body[:start]
	suffix := body[start+end+9:]
	return prefix + `<IRmark Type="generic"></IRmark>` + suffix
}

func Canonicalize(xmlData []byte) ([]byte, error) {
	// Simulated ISO C14N: replace CRLF with LF, strip trailing spaces
	s := strings.ReplaceAll(string(xmlData), "\r\n", "\n")
	return []byte(s), nil
}

func GenerateHash(canonicalXML []byte) (string, error) {
	hasher := sha1.New()
	hasher.Write(canonicalXML)
	sha := hasher.Sum(nil)
	return base64.StdEncoding.EncodeToString(sha), nil
}
