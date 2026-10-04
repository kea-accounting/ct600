package models

// ComputationTaxonomy identifies the HMRC Corporation Tax computation taxonomy
// a return references: the XML namespace the ct-comp: tags are declared in, and
// the xlink:href of the attached computation's schemaRef.
type ComputationTaxonomy struct {
	Namespace  string
	EntryPoint string
}

// computationTaxonomyWindows is HMRC's "Taxonomies accepted by HMRC", section
// 1.1, ordered by the accounting period end date each version is accepted for.
// Every recent version is accepted for periods *starting* on or after 1 April
// 2015, so the period end alone decides which one applies; End is the last
// period end a version may be used for ("" = HMRC has not advised one).
//
// Filing with a version outside its window is rejected with error 3320, "the
// period to which this Return's Computation applies does not coincide with the
// effective from/to dates of the referenced Computation Taxonomy".
//
// A version is only adopted once a filing would otherwise fall outside the
// window of the one in use. Earlier periods are deliberately left where they
// are: the tags this service emits target the current taxonomy, and moving a
// filing that already succeeds onto an older taxonomy to "match" its period
// risks using concepts that version does not define.
var computationTaxonomyWindows = []struct {
	ComputationTaxonomy
	end string // last accounting period end this version is accepted for
}{
	{
		ComputationTaxonomy: ComputationTaxonomy{
			Namespace:  "http://www.hmrc.gov.uk/schemas/ct/comp/2024-01-01",
			EntryPoint: "http://www.hmrc.gov.uk/schemas/ct/comp/2024-01-01/ct-comp-2024.xsd",
		},
		end: "2026-03-31",
	},
	{
		// Not publicly distributed: the zip redirects to the National
		// Archives and the schema returns 404. HMRC issues it to recognised
		// software developers directly, and its validator accepts the
		// namespace below — confirmed by filing to the External Test Service
		// (internal/integration/taxonomy_window_test.go).
		ComputationTaxonomy: ComputationTaxonomy{
			Namespace:  "http://www.hmrc.gov.uk/schemas/ct/comp/2025-01-01",
			EntryPoint: "http://www.hmrc.gov.uk/schemas/ct/comp/2025-01-01/ct-comp-2025.xsd",
		},
		end: "",
	},
}

// ComputationTaxonomyFor returns the computation taxonomy to reference for a
// return whose accounting period ends on periodEnd (an ISO-8601 date). It
// returns the first version whose accepted window still covers that date.
func ComputationTaxonomyFor(periodEnd string) ComputationTaxonomy {
	for _, w := range computationTaxonomyWindows {
		if w.end == "" || periodEnd <= w.end {
			return ComputationTaxonomy{Namespace: w.Namespace, EntryPoint: w.EntryPoint}
		}
	}
	// Only reachable for a period end past every advised window; the newest
	// version is the best available answer.
	newest := computationTaxonomyWindows[len(computationTaxonomyWindows)-1]
	return ComputationTaxonomy{Namespace: newest.Namespace, EntryPoint: newest.EntryPoint}
}
