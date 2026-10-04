package models

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// The computation taxonomy is chosen from the accounting period end date.
// HMRC accepts "Corporation Tax computational 2024" only for periods ending on
// or before 31 March 2026; periods ending after that are rejected with error
// 3320 unless they reference the 2025 taxonomy.
func TestComputationTaxonomyFor(t *testing.T) {
	cases := []struct {
		name      string
		periodEnd string
		want      string
	}{
		{"the last day the 2024 taxonomy is accepted", "2026-03-31", "comp/2024-01-01"},
		{"the first day past it moves to 2025", "2026-04-01", "comp/2025-01-01"},
		{"a period well inside the 2024 window", "2025-06-30", "comp/2024-01-01"},
		{"the filed period, 306 days after a change of accounting date", "2026-10-02", "comp/2025-01-01"},
		{"an old period stays on the version it already files under", "2019-12-31", "comp/2024-01-01"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := ComputationTaxonomyFor(tc.periodEnd)
			assert.Contains(t, got.Namespace, tc.want)
			assert.Contains(t, got.EntryPoint, tc.want)
			// The entry point must live inside the namespace it declares.
			assert.Contains(t, got.EntryPoint, got.Namespace)
		})
	}
}

func TestComputationTaxonomyBoundaryIsContiguous(t *testing.T) {
	// Every day either side of the advised boundary must map to a version, and
	// the version must change exactly once there.
	before := ComputationTaxonomyFor("2026-03-31")
	after := ComputationTaxonomyFor("2026-04-01")
	assert.NotEqual(t, before.Namespace, after.Namespace)
	assert.Equal(t, before.Namespace, ComputationTaxonomyFor("2026-03-30").Namespace)
	assert.Equal(t, after.Namespace, ComputationTaxonomyFor("2026-04-02").Namespace)
}
