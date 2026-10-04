package models

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNormalizeSortCode(t *testing.T) {
	t.Run("reduces the formats a sort code is written in to bare digits", func(t *testing.T) {
		// The schema's pattern is [0-9]{6}; "20-00-00" fails it verbatim.
		for _, raw := range []string{"200000", "20-00-00", "20 00 00", " 20-00-00 ", "20 - 00 - 00"} {
			digits, ok := NormalizeSortCode(raw)
			require.Truef(t, ok, "%q", raw)
			assert.Equalf(t, "200000", digits, "%q", raw)
		}
	})

	t.Run("refuses anything that is not six digits", func(t *testing.T) {
		for _, raw := range []string{
			"", " ", "12345", "1234567", "20-00-0", "abcdef", "20-00-0a",
			"20,00,00", "+200000", "20000.0", "20000000000",
		} {
			_, ok := NormalizeSortCode(raw)
			assert.Falsef(t, ok, "%q must not be accepted", raw)
		}
	})
}

func TestNormalizeAccountNumber(t *testing.T) {
	t.Run("reduces the formats an account number is written in to bare digits", func(t *testing.T) {
		for _, raw := range []string{"12345678", "1234-5678", "1234 5678", " 1234 5678 "} {
			digits, ok := NormalizeAccountNumber(raw)
			require.Truef(t, ok, "%q", raw)
			assert.Equalf(t, "12345678", digits, "%q", raw)
		}
	})

	t.Run("refuses anything that is not eight digits", func(t *testing.T) {
		for _, raw := range []string{
			"", "1234567", "123456789", "1234567a", "12-34-56-78-90",
		} {
			_, ok := NormalizeAccountNumber(raw)
			assert.Falsef(t, ok, "%q must not be accepted", raw)
		}
	})
}
