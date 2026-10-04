package models

import "strings"

// CT-2014-v1-994.xsd's CTaddressStructure — the shape of every address block on
// the return, including the nominated person's in box 960.
const (
	// CTAddressMinLines is the schema's minOccurs on Line.
	CTAddressMinLines = 2
	// CTAddressMaxLines is the schema's maxOccurs on Line.
	CTAddressMaxLines = 3
	// CTAddressLineMax is the maxLength facet on a single Line.
	CTAddressLineMax = 28
)

// ctAddressAllowed is the character set a Line may contain: CT_CTaddressLineType
// minus the characters the CTaddressStructure Line restriction pattern removes
// (punctuation such as ! % * + = _ ; : @ < > ? and the currency symbols).
const ctAddressAllowed = "abcdefghijklmnopqrstuvwxyz" +
	"ABCDEFGHIJKLMNOPQRSTUVWXYZ" +
	"0123456789" +
	" ,.()/'&-"

// NormalizeCTAddress turns a free-text address into the Line values
// CTaddressStructure accepts: at most CTAddressMaxLines lines of at most
// CTAddressLineMax characters, drawn from the permitted character set, padded
// with an empty line up to the CTAddressMinLines minimum.
//
// ok is false when the address has no valid encoding — nothing survives
// character filtering, or it needs more than three lines. Callers must reject
// that rather than file a truncated address, since a dropped or mangled address
// on a repayment instruction sends the money to the wrong place.
func NormalizeCTAddress(raw string) (lines []string, ok bool) {
	var out []string
	for _, candidate := range strings.FieldsFunc(raw, func(r rune) bool { return r == '\n' || r == '\r' }) {
		for _, line := range wrapAddressLine(stripAddressChars(candidate), CTAddressLineMax) {
			out = append(out, line)
			if len(out) > CTAddressMaxLines {
				return nil, false
			}
		}
	}
	switch {
	case len(out) == 0:
		return nil, false
	case len(out) < CTAddressMinLines:
		for len(out) < CTAddressMinLines {
			out = append(out, "")
		}
	}
	return out, true
}

// stripAddressChars drops characters the schema's Line pattern excludes and
// collapses the whitespace runs that dropping them leaves behind.
func stripAddressChars(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	pendingSpace := false
	for _, r := range s {
		switch {
		case r == ' ' || r == '\t':
			pendingSpace = true
		case strings.ContainsRune(ctAddressAllowed, r):
			if pendingSpace && b.Len() > 0 {
				b.WriteByte(' ')
			}
			pendingSpace = false
			b.WriteRune(r)
		}
	}
	return b.String()
}

// wrapAddressLine greedily fills lines of at most max characters, breaking at
// spaces. A single word longer than max is split rather than dropped, because
// the schema caps the line length but places no cap on how a long token is
// divided across the lines available.
func wrapAddressLine(s string, max int) []string {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil
	}
	var lines []string
	current := ""
	flush := func() {
		if current != "" {
			lines = append(lines, current)
			current = ""
		}
	}
	for _, word := range strings.Split(s, " ") {
		if word == "" {
			continue
		}
		for len(word) > max {
			flush()
			lines = append(lines, word[:max])
			word = word[max:]
		}
		if current == "" {
			current = word
			continue
		}
		if len(current)+1+len(word) <= max {
			current += " " + word
			continue
		}
		flush()
		current = word
	}
	flush()
	return lines
}
