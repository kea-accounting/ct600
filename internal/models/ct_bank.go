package models

import "strings"

// CT-2014-v1-994.xsd's BankAccountDetails (boxes 920 to 940). SortCode and
// AccountNumber are fixed-width digit strings: the schema allows no separators
// at all, so a sort code typed the way it appears on a bank statement
// ("20-00-00") cannot be filed as typed.
const (
	// SortCodeDigits is the fixed width of SortCode, pattern [0-9]{6}.
	SortCodeDigits = 6
	// AccountNumberDigits is the fixed width of AccountNumber, pattern [0-9]{8}.
	AccountNumberDigits = 8
)

// NormalizeSortCode returns the six-digit form of a sort code, stripping the
// spaces and hyphens it is conventionally written with. ok is false when what
// remains is not exactly SortCodeDigits digits, which the caller must report
// rather than guess at: a misfiled sort code sends a repayment to the wrong
// branch.
func NormalizeSortCode(s string) (digits string, ok bool) {
	return digitsOnly(s, SortCodeDigits)
}

// NormalizeAccountNumber returns the eight-digit form of an account number,
// stripping the spaces and hyphens it is conventionally written with. ok is
// false unless exactly AccountNumberDigits digits remain.
func NormalizeAccountNumber(s string) (digits string, ok bool) {
	return digitsOnly(s, AccountNumberDigits)
}

func digitsOnly(s string, width int) (string, bool) {
	var b strings.Builder
	b.Grow(width)
	for _, r := range s {
		switch {
		case r >= '0' && r <= '9':
			b.WriteRune(r)
		case r == ' ' || r == '-':
			// Separators are a display convention, not part of the value.
		default:
			return "", false
		}
		if b.Len() > width {
			return "", false
		}
	}
	digits := b.String()
	return digits, len(digits) == width
}
