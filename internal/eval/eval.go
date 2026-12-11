// Package eval is the CER and field-exact-match harness skeleton.
//
// It is pure metrics code: no dataset loader, no network, no real identity
// data. The harness stays a skeleton until the owner approves explicitly
// authorized evaluation data. It must never be run on synthetic fixtures to
// produce an accuracy claim, and it must never read dummy-sample-ktp/.
package eval

import (
	"sort"

	"ktp-ocr/pkg/ktp"
)

// FieldCase pairs one field's authorized-data ground truth with the pipeline
// result for the same field.
type FieldCase struct {
	Field    ktp.FieldName
	Expected string // authorized-data ground truth; never synthetic accuracy
	Actual   ktp.FieldResult
}

// FieldExactMatch compares Actual.Value to Expected exactly (case-sensitive,
// no normalization). A missing (nil) Actual.Value never matches. It reports
// one boolean per case, in input order.
func FieldExactMatch(cases []FieldCase) []bool {
	out := make([]bool, len(cases))
	for i, c := range cases {
		if c.Actual.Value == nil {
			out[i] = c.Expected == ""
			continue
		}
		out[i] = *c.Actual.Value == c.Expected
	}
	return out
}

// CER is the character error rate: Levenshtein distance between expected and
// actual divided by max(len(expected), 1), clamped to [0, 1]. Empty expected
// and empty actual is 0; empty expected and non-empty actual is 1. No
// normalization is applied.
func CER(expected, actual string) float64 {
	d := levenshtein(expected, actual)
	denom := len(expected)
	if denom == 0 {
		denom = 1
	}
	r := float64(d) / float64(denom)
	if r > 1 {
		r = 1
	}
	return r
}

// Summary aggregates field exact match and raw-line CER into one score per
// field: score = 0.5 * (exactMatchRate + (1 - meanCER)), where CER is
// computed on Actual.Raw against Expected. Raw-line CER is the skeleton's
// character-level signal; field EM is the strict signal. Fields with no
// cases are absent from the map. It is a skeleton: no dataset, no accuracy
// claim, no authorized data.
func Summary(cases []FieldCase) map[ktp.FieldName]float64 {
	if len(cases) == 0 {
		return map[ktp.FieldName]float64{}
	}
	// Deterministic field order for aggregation; the map itself is unordered.
	fields := make([]ktp.FieldName, 0, len(cases))
	seen := make(map[ktp.FieldName]bool, len(cases))
	for _, c := range cases {
		if !seen[c.Field] {
			seen[c.Field] = true
			fields = append(fields, c.Field)
		}
	}
	sort.Slice(fields, func(i, j int) bool { return fields[i] < fields[j] })

	out := make(map[ktp.FieldName]float64, len(fields))
	for _, f := range fields {
		var group []FieldCase
		for _, c := range cases {
			if c.Field == f {
				group = append(group, c)
			}
		}
		var emCount, cerSum float64
		for _, c := range group {
			if FieldExactMatch([]FieldCase{c})[0] {
				emCount++
			}
			raw := ""
			if c.Actual.Raw != nil {
				raw = *c.Actual.Raw
			}
			cerSum += CER(c.Expected, raw)
		}
		n := float64(len(group))
		out[f] = 0.5 * (emCount/n + (1 - cerSum/n))
	}
	return out
}

// levenshtein is the standard edit distance (insert, delete, substitute),
// each cost 1.
func levenshtein(a, b string) int {
	ra, rb := []rune(a), []rune(b)
	if len(ra) == 0 {
		return len(rb)
	}
	if len(rb) == 0 {
		return len(ra)
	}
	prev := make([]int, len(rb)+1)
	curr := make([]int, len(rb)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(ra); i++ {
		curr[0] = i
		for j := 1; j <= len(rb); j++ {
			cost := 1
			if ra[i-1] == rb[j-1] {
				cost = 0
			}
			curr[j] = min3(curr[j-1]+1, prev[j]+1, prev[j-1]+cost)
		}
		prev, curr = curr, prev
	}
	return prev[len(rb)]
}

func min3(a, b, c int) int {
	if b < a {
		a = b
	}
	if c < a {
		a = c
	}
	return a
}
