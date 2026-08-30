package crypto

import (
	"bytes"
	"crypto/sha1"
	"encoding/base64"
	"encoding/xml"
	"fmt"
	"io"
	"sort"
	"strings"
)

const (
	govTalkEnvelopeNS = "http://www.govtalk.gov.uk/CM/envelope"
	xsiNS             = "http://www.w3.org/2001/XMLSchema-instance"
)

// ProcessXMLForIRmark isolates the <Body> element, strips <IRmark>, and
// canonicalizes (C14N) the output in a single token-streaming pass.
func ProcessXMLForIRmark(xmlData string) (string, error) {
	dec := xml.NewDecoder(strings.NewReader(xmlData))
	var out bytes.Buffer

	inBody := false
	irMarkDepth := 0
	nsStack := []string{""}

	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return "", fmt.Errorf("parsing XML: %w", err)
		}

		switch t := tok.(type) {
		case xml.StartElement:
			// 1. Identify <Body> and begin capturing
			if t.Name.Local == "Body" && (t.Name.Space == govTalkEnvelopeNS || t.Name.Space == "") {
				inBody = true
				// Inject inherited namespaces required for HMRC validation
				t.Attr = append(t.Attr,
					xml.Attr{Name: xml.Name{Local: "xmlns"}, Value: govTalkEnvelopeNS},
					xml.Attr{Name: xml.Name{Space: "xmlns", Local: "xsi"}, Value: xsiNS},
				)
			}

			// 2. Identify <IRmark> and track depth to skip it
			if t.Name.Local == "IRmark" {
				irMarkDepth++
				continue
			}

			if !inBody || irMarkDepth > 0 {
				continue
			}

			// --- C14N Start Element ---
			parentNS := nsStack[len(nsStack)-1]
			currentNS := t.Name.Space
			nsStack = append(nsStack, currentNS)

			out.WriteByte('<')
			out.WriteString(t.Name.Local)

			// C14N default namespace declaration
			if currentNS != parentNS {
				out.WriteString(` xmlns="`)
				out.WriteString(c14nEscapeAttr(currentNS))
				out.WriteByte('"')
			}

			// Filter and sort attributes alphabetically per C14N spec
			var attrs []xml.Attr
			for _, a := range t.Attr {
				if a.Name.Space == "xmlns" || a.Name.Local == "xmlns" {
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
			if t.Name.Local == "IRmark" {
				irMarkDepth--
				continue
			}

			if !inBody || irMarkDepth > 0 {
				if t.Name.Local == "Body" {
					inBody = false
				}
				continue
			}

			// --- C14N End Element ---
			nsStack = nsStack[:len(nsStack)-1]
			out.WriteString("</")
			out.WriteString(t.Name.Local)
			out.WriteByte('>')

			if t.Name.Local == "Body" {
				inBody = false
			}

		case xml.CharData:
			if !inBody || irMarkDepth > 0 {
				continue
			}
			out.WriteString(c14nEscapeText(string(t)))

		case xml.Comment, xml.ProcInst, xml.Directive:
			// C14N drops these entirely
		}
	}

	return GenerateHash(out.Bytes())
}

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
	return base64.StdEncoding.EncodeToString(hasher.Sum(nil)), nil
}
