package crypto

import (
	"bytes"
	"crypto/sha1"
	"encoding/base64"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"regexp"
	"sort"
	"strings"
)

// bodyRe matches a <Body ...> element. It allows an attribute-bearing or
// whitespace-varying open tag, which the previous substring search ("<Body>")
// would fail to isolate.
var bodyRe = regexp.MustCompile(`(?s)<Body\b[^>]*>.*?</Body>`)

// govTalkEnvelopeNS and xsiNS are the namespaces HMRC's GovTalk envelope
// declares on the <GovTalkMessage> root (see buildBaseGovTalkMessage in
// internal/service/govtalk.go). <Body> never redeclares them itself -- it
// inherits them from its ancestor. When we isolate <Body> as a standalone
// fragment to compute the IRmark, real Canonical XML (the ISO/W3C C14N the
// IRmark spec is built on) requires those inherited, in-scope namespace
// declarations to be rendered on the fragment's new root. Skipping this step
// means our hash is computed over different bytes than the ones HMRC's own
// C14N implementation recomputes from the full envelope, so IRmark
// verification -- a departmental business-logic check run on the Body after
// schema validation -- fails on every submission. This is the most likely
// cause of HMRC error 3001 "business logic in the Body tag".
const (
	govTalkEnvelopeNS = "http://www.govtalk.gov.uk/CM/envelope"
	xsiNS             = "http://www.w3.org/2001/XMLSchema-instance"
)

func ProcessXMLForIRmark(xmlData string) (string, error) {
	// 1. Isolate the <Body> element.
	bodyStr := bodyRe.FindString(xmlData)
	if bodyStr == "" {
		return "", errors.New("could not isolate Body element")
	}

	// 2. Remove the <IRmark> value so the digest is over the body without the marker.
	c14nStr := removeIRMarkValue(bodyStr)

	// 3. Restore the namespace declarations <Body> inherits from
	// <GovTalkMessage> in the full envelope, since they won't appear on the
	// isolated fragment otherwise.
	c14nStr = declareInheritedNamespaces(c14nStr)

	// 4. Canonicalize per (a simplified, default-namespace-only) Canonical XML.
	canonical, err := Canonicalize([]byte(c14nStr))
	if err != nil {
		return "", err
	}

	// 5. Hash and Encode
	return GenerateHash(canonical)
}

// declareInheritedNamespaces adds the xmlns/xmlns:xsi declarations that the
// real <Body> element inherits from its <GovTalkMessage> ancestor, but which
// won't be present on the isolated <Body>...</Body> fragment we extract via
// bodyRe. It's a no-op if the fragment already declares its own xmlns
// (defensive; the real envelope never does this today).
func declareInheritedNamespaces(bodyStr string) string {
	openTagEnd := strings.Index(bodyStr, ">")
	if openTagEnd == -1 {
		return bodyStr
	}
	openTag := bodyStr[:openTagEnd]
	if strings.Contains(openTag, "xmlns") {
		return bodyStr
	}
	newOpenTag := openTag + ` xmlns="` + govTalkEnvelopeNS + `" xmlns:xsi="` + xsiNS + `"`
	return newOpenTag + bodyStr[openTagEnd:]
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
	// Per HMRC's IRmark algorithm, the <IRmark> node itself is removed
	// entirely from the digest input -- not just its value, and not
	// replaced with an empty placeholder tag. The surrounding whitespace
	// (the prefix/suffix here) must be left untouched.
	prefix := body[:start]
	suffix := body[start+end+len("</IRmark>"):]
	return prefix + suffix
}

// Canonicalize renders xmlData per a simplified Canonical XML (C14N), the
// form the IRmark digest must be computed over: comments, processing
// instructions, and directives are dropped; in-scope default-namespace
// declarations are rendered only where they change from the parent (so a
// fragment root that inherited its namespace from an ancestor no longer
// present -- e.g. an isolated <Body> -- still renders it); attributes are
// sorted by (namespace, local name); attribute and text escaping follow the
// C14N rules; and empty elements are never self-closed.
//
// This only tracks default (unprefixed) namespaces: every GovTalk/CT element
// this codebase emits uses a default xmlns rather than a namespace prefix
// (see the struct tags in internal/service/govtalk.go), so encoding/xml's
// namespace-resolving Decoder.Token is sufficient without a fuller C14N
// implementation.
func Canonicalize(xmlData []byte) ([]byte, error) {
	dec := xml.NewDecoder(bytes.NewReader(xmlData))
	var out bytes.Buffer

	// nsStack tracks the effective default namespace in scope at each
	// open-element depth (nsStack[0] is the implicit "no namespace" scope
	// outside any element), so we only emit an xmlns declaration when it
	// actually differs from the parent's.
	nsStack := []string{""}

	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("canonicalizing XML: %w", err)
		}

		switch t := tok.(type) {
		case xml.StartElement:
			parentNS := nsStack[len(nsStack)-1]
			nsStack = append(nsStack, t.Name.Space)

			out.WriteByte('<')
			out.WriteString(t.Name.Local)
			if t.Name.Space != parentNS {
				out.WriteString(` xmlns="`)
				out.WriteString(c14nEscapeAttr(t.Name.Space))
				out.WriteByte('"')
			}

			attrs := make([]xml.Attr, 0, len(t.Attr))
			for _, a := range t.Attr {
				if a.Name.Space == "xmlns" || a.Name.Local == "xmlns" {
					// xmlns/xmlns:* declarations are structural, not data;
					// they're re-derived from Name.Space above instead of
					// copied verbatim.
					continue
				}
				attrs = append(attrs, a)
			}
			sort.Slice(attrs, func(i, j int) bool {
				if attrs[i].Name.Space != attrs[j].Name.Space {
					return attrs[i].Name.Space < attrs[j].Name.Space
				}
				return attrs[i].Name.Local < attrs[j].Name.Local
			})
			for _, a := range attrs {
				out.WriteByte(' ')
				if a.Name.Space != "" {
					out.WriteString(a.Name.Space)
					out.WriteByte(':')
				}
				out.WriteString(a.Name.Local)
				out.WriteString(`="`)
				out.WriteString(c14nEscapeAttr(a.Value))
				out.WriteByte('"')
			}
			out.WriteByte('>')

		case xml.EndElement:
			nsStack = nsStack[:len(nsStack)-1]
			out.WriteString("</")
			out.WriteString(t.Name.Local)
			out.WriteByte('>')

		case xml.CharData:
			out.WriteString(c14nEscapeText(string(t)))

		case xml.Comment, xml.ProcInst, xml.Directive:
			// C14N drops comments, processing instructions, and doctype
			// directives entirely.
		}
	}

	return out.Bytes(), nil
}

// c14nEscapeAttr escapes an attribute value per the Canonical XML attribute
// production.
func c14nEscapeAttr(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch r {
		case '&':
			b.WriteString("&amp;")
		case '<':
			b.WriteString("&lt;")
		case '"':
			b.WriteString("&quot;")
		case '\t':
			b.WriteString("&#x9;")
		case '\n':
			b.WriteString("&#xA;")
		case '\r':
			b.WriteString("&#xD;")
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

// c14nEscapeText escapes character data per the Canonical XML text
// production. Unlike attribute values, a literal newline is left untouched
// -- only a bare carriage return is escaped -- and '>' must be escaped where
// '<' and '&' are, since C14N text nodes are otherwise indistinguishable
// from markup.
func c14nEscapeText(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch r {
		case '&':
			b.WriteString("&amp;")
		case '<':
			b.WriteString("&lt;")
		case '>':
			b.WriteString("&gt;")
		case '\r':
			b.WriteString("&#xD;")
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

func GenerateHash(canonicalXML []byte) (string, error) {
	hasher := sha1.New()
	hasher.Write(canonicalXML)
	sha := hasher.Sum(nil)
	return base64.StdEncoding.EncodeToString(sha), nil
}
