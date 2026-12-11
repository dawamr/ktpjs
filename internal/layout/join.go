package layout

import "strings"

// wrapFields are the fields whose values may span multiple lines. Matching
// uses the raw label text only: "alamat" as a case-insensitive prefix (the
// plan's required case), "nama" and "pekerjaan" as exact matches (allowed by
// policy, not required). Field mapping beyond these names stays in the
// parser.
var wrapFields = map[string]bool{
	"nama":      true,
	"pekerjaan": true,
}

// AttachContinuations appends a row with an empty label to the previous
// labeled row when the previous field is in wrapFields and the row starts
// in the value column. A continuation row under a non-wrapping field is
// left as its own row (the parser ignores it). A label-less row with no
// value text is ignored. Joining appends the continuation lines to the
// previous row's Lines, so value text joins in y order and x order is
// preserved within each source row. Returns rows and the count joined.
func AttachContinuations(rows []Row, valueX int) ([]Row, int) {
	out := make([]Row, 0, len(rows))
	joined := 0
	for _, r := range rows {
		label, value, _ := SplitRow(r, valueX)
		if label == "" && value == "" {
			// Empty row: not joined, kept as its own (ignored) row.
			out = append(out, r)
			continue
		}
		if label == "" && value != "" && startsInValueColumn(r, valueX) && len(out) > 0 && wrapsLabel(lastLabel(out, valueX)) {
			prev := &out[len(out)-1]
			prev.Lines = append(prev.Lines, r.Lines...)
			prev.CY = rowCenterY(*prev)
			joined++
			continue
		}
		out = append(out, r)
	}
	return out, joined
}

func lastLabel(rows []Row, valueX int) string {
	label, _, _ := SplitRow(rows[len(rows)-1], valueX)
	return label
}

func wrapsLabel(label string) bool {
	l := strings.ToLower(strings.TrimSpace(label))
	if l == "" {
		return false
	}
	if strings.HasPrefix(l, "alamat") {
		return true
	}
	return wrapFields[l]
}

func startsInValueColumn(r Row, valueX int) bool {
	for _, l := range r.Lines {
		if l.Box == nil {
			continue
		}
		return l.Box.X0 >= valueX
	}
	return false
}
