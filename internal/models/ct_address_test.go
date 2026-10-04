package models

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNormalizeCTAddress(t *testing.T) {
	t.Run("keeps an address that already fits on two lines unchanged", func(t *testing.T) {
		lines, ok := NormalizeCTAddress("1 High Street\nRose Bay NSW 2027")
		require.True(t, ok)
		assert.Equal(t, []string{"1 High Street", "Rose Bay NSW 2027"}, lines)
	})

	t.Run("pads a single line up to the schema minimum", func(t *testing.T) {
		lines, ok := NormalizeCTAddress("Rosebay")
		require.True(t, ok)
		assert.Equal(t, []string{"Rosebay", ""}, lines)
	})

	t.Run("wraps a long single line at word boundaries without losing content", func(t *testing.T) {
		// This address is what HMRC rejected as a 49-character Line.
		lines, ok := NormalizeCTAddress("6/735 New South Head Rd, Rose Bay, NSW, Australia")
		require.True(t, ok)
		assert.Len(t, lines, 2)
		for _, l := range lines {
			assert.LessOrEqual(t, len(l), CTAddressLineMax)
		}
		assert.Equal(t, "6/735 New South Head Rd,", lines[0])
		assert.Equal(t, "Rose Bay, NSW, Australia", lines[1])
	})

	t.Run("never exceeds three lines", func(t *testing.T) {
		lines, ok := NormalizeCTAddress(strings.Repeat("abcdefgh ", 7) + "end")
		require.True(t, ok)
		assert.Len(t, lines, CTAddressMaxLines)
		for _, l := range lines {
			assert.LessOrEqual(t, len(l), CTAddressLineMax)
		}
	})

	t.Run("refuses an address with no valid three-line encoding", func(t *testing.T) {
		_, ok := NormalizeCTAddress("Unit 12, Riverside Commercial Park, 45 Long Meadow Road, Rose Bay, New South Wales, 2027, Australia")
		assert.False(t, ok, "capacity is 3x28 characters; trimming this would misdirect a repayment")
	})

	t.Run("refuses an address that is empty once excluded characters are dropped", func(t *testing.T) {
		for _, raw := range []string{"", "   ", "\n\n", "!!!:::", "£€"} {
			_, ok := NormalizeCTAddress(raw)
			assert.Falsef(t, ok, "%q should have no valid encoding", raw)
		}
	})

	t.Run("drops characters the schema pattern excludes", func(t *testing.T) {
		lines, ok := NormalizeCTAddress("12 £High: Street! #4")
		require.True(t, ok)
		assert.Equal(t, []string{"12 High Street 4", ""}, lines)
	})

	t.Run("splits a single token longer than the line limit", func(t *testing.T) {
		lines, ok := NormalizeCTAddress(strings.Repeat("A", 30))
		require.True(t, ok)
		assert.Equal(t, []string{strings.Repeat("A", 28), "AA"}, lines)
	})

	t.Run("every produced line satisfies the schema's length and count limits", func(t *testing.T) {
		for _, raw := range []string{
			"1 High Street",
			"6/735 New South Head Rd, Rose Bay, NSW, Australia",
			"Flat 4/5 (B) 12 O'Neil & Sons, Rose Bay NSW 2027",
			strings.Repeat("word ", 12),
		} {
			lines, ok := NormalizeCTAddress(raw)
			require.Truef(t, ok, "%q", raw)
			assert.GreaterOrEqualf(t, len(lines), CTAddressMinLines, "%q", raw)
			assert.LessOrEqualf(t, len(lines), CTAddressMaxLines, "%q", raw)
			for _, l := range lines {
				assert.LessOrEqualf(t, len(l), CTAddressLineMax, "%q -> %q", raw, l)
			}
		}
	})
}
