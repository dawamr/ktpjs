package layout

import "testing"

func splitOne(t *testing.T, line Line, valueX int) (string, string, *float64) {
	t.Helper()
	rows, _ := GroupRows([]Line{line})
	if len(rows) != 1 {
		t.Fatalf("rows = %d, want 1", len(rows))
	}
	return SplitRow(rows[0], valueX)
}

func TestSplitRowTwoBoxes(t *testing.T) {
	rows, _ := GroupRows([]Line{
		lnConf("Nama", 0.4, 35, 10, 120, 30),
		lnConf("BUDI", 0.9, 189, 10, 260, 30),
	})
	label, value, conf := SplitRow(rows[0], 150)
	if label != "Nama" || value != "BUDI" {
		t.Errorf("label=%q value=%q", label, value)
	}
	if conf == nil || *conf != 0.9 {
		t.Errorf("conf = %v, want 0.9", conf)
	}
}

func TestSplitRowWideBoxAtColon(t *testing.T) {
	label, value, _ := splitOne(t, ln("Nama: BUDI", 35, 10, 300, 30), 150)
	if label != "Nama" || value != "BUDI" {
		t.Errorf("label=%q value=%q", label, value)
	}
}

func TestSplitRowSlashLabelKept(t *testing.T) {
	label, value, _ := splitOne(t, ln("Tempat/Tgl Lahir: BANDUNG", 35, 10, 300, 30), 150)
	if label != "Tempat/Tgl Lahir" || value != "BANDUNG" {
		t.Errorf("label=%q value=%q", label, value)
	}
}

func TestSplitRowColonLessProportional(t *testing.T) {
	label, value, _ := splitOne(t, ln("Nama BUDI", 35, 10, 300, 30), 150)
	if label != "Nama" || value != "BUDI" {
		t.Errorf("label=%q value=%q", label, value)
	}
}

func TestSplitRowValueBoxJustLeftOfValueColumn(t *testing.T) {
	// A value box may start a pixel or two left of the column edge after
	// rounding. Its whole text is the value; the space inside it must not be
	// mistaken for a label/value boundary.
	label, value, _ := splitOne(t, ln("SEUMUR HIDUP", 134, 10, 241, 30), 135)
	if label != "" || value != "SEUMUR HIDUP" {
		t.Errorf("label=%q value=%q", label, value)
	}
}

func TestSplitRowLabelOnly(t *testing.T) {
	label, value, conf := splitOne(t, ln("Nama", 35, 10, 120, 30), 150)
	if label != "Nama" || value != "" {
		t.Errorf("label=%q value=%q", label, value)
	}
	if conf != nil {
		t.Errorf("conf = %v, want nil", conf)
	}
}

func TestSplitRowValueOnly(t *testing.T) {
	label, value, _ := splitOne(t, ln("BUDI", 189, 10, 260, 30), 150)
	if label != "" || value != "BUDI" {
		t.Errorf("label=%q value=%q", label, value)
	}
}

func TestSplitRowTwoValueBoxesJoined(t *testing.T) {
	rows, _ := GroupRows([]Line{
		ln("BUDI", 189, 10, 240, 30),
		ln("SANTOSO", 250, 10, 330, 30),
	})
	label, value, _ := SplitRow(rows[0], 150)
	if label != "" || value != "BUDI SANTOSO" {
		t.Errorf("label=%q value=%q", label, value)
	}
}

func TestSplitRowTrimsText(t *testing.T) {
	label, value, _ := splitOne(t, ln("  Nama :  BUDI  ", 35, 10, 300, 30), 150)
	if label != "Nama" || value != "BUDI" {
		t.Errorf("label=%q value=%q", label, value)
	}
}

func TestSplitRowNilBoxIsValue(t *testing.T) {
	rows, _ := GroupRows([]Line{
		ln("BUDI", 189, 10, 260, 30),
	})
	label, value, _ := SplitRow(rows[0], 150)
	if label != "" || value != "BUDI" {
		t.Errorf("label=%q value=%q", label, value)
	}
}

func TestValueColumnPairEvidence(t *testing.T) {
	// Every field row is a label box followed by a value box. The value
	// column is the median of the value boxes' left edges, independent of
	// the card width.
	rows, _ := GroupRows([]Line{
		ln("Nama", 35, 10, 120, 30),
		ln("BUDI", 189, 10, 260, 30),
		ln("Alamat", 35, 40, 110, 60),
		ln("JL. MAWAR", 188, 40, 300, 60),
	})
	if got := ValueColumn(rows); got != 188 {
		t.Errorf("ValueColumn = %d, want 188", got)
	}
}

func TestValueColumnPairWideLabelColumn(t *testing.T) {
	// A card whose label column is wide (long labels) still yields the
	// value column from the label/value pair geometry: the band heuristic
	// would have missed this column, the pair median does not.
	rows, _ := GroupRows([]Line{
		ln("Kewarganegaraan", 22, 100, 121, 114),
		ln("Indonesia", 181, 100, 237, 114),
		ln("Kecamatan", 22, 70, 114, 84),
		ln("Duren Sawit", 181, 70, 249, 84),
	})
	if got := ValueColumn(rows); got != 181 {
		t.Errorf("ValueColumn = %d, want 181", got)
	}
}

func TestValueColumnPairSkipsNIKRow(t *testing.T) {
	// The NIK row's pair is not evidence (it sits above every other value),
	// so a lone NIK row leaves only the fallback.
	rows, _ := GroupRows([]Line{
		ln("NIK", 34, 70, 91, 102),
		ln("3201...", 180, 71, 460, 100),
	})
	// card width = 460 -> 0.237 * 460 = 109.0 -> 109
	if got := ValueColumn(rows); got != 109 {
		t.Errorf("ValueColumn = %d, want 109", got)
	}
}

func TestValueColumnFallback(t *testing.T) {
	// A single box per row gives no pair evidence; the fallback applies.
	rows, _ := GroupRows([]Line{
		ln("Status Perkawinan: KAWIN", 3, 10, 400, 40),
	})
	// card width = 400 -> 0.237 * 400 = 94.8 -> 95
	if got := ValueColumn(rows); got != 95 {
		t.Errorf("ValueColumn = %d, want 95", got)
	}
}

func TestValueColumnBandEvidence(t *testing.T) {
	// With no pair evidence the band median is used: card width = 500 ->
	// band [85, 165]; boxes below the NIK row's bottom (70) with left edges
	// in the band: 100 and 120 -> median (lower middle) 100.
	rows, _ := GroupRows([]Line{
		ln("NIK", 3, 10, 75, 40),
		ln("Kewarganegaraan: WNI", 3, 40, 500, 70),
		ln("BUDI", 100, 80, 240, 110),
		ln("SANTOSO", 120, 120, 300, 150),
	})
	if got := ValueColumn(rows); got != 100 {
		t.Errorf("ValueColumn = %d, want 100", got)
	}
}

func TestValueColumnBandSkipsAboveNIK(t *testing.T) {
	// A box in the band but above the NIK row (header text) is not
	// evidence: only the value below the NIK row counts.
	rows, _ := GroupRows([]Line{
		ln("PROVINSI X", 100, 0, 500, 30),
		ln("NIK", 3, 40, 75, 70),
		ln("BELUM MENIKAH", 120, 100, 240, 130),
	})
	if got := ValueColumn(rows); got != 120 {
		t.Errorf("ValueColumn = %d, want 120", got)
	}
}

func TestValueColumnBandOutsideIsNoEvidence(t *testing.T) {
	// Left edges outside the band (a wide label-side box at x=3 and a
	// side-column box at x=400, on separate rows) contribute nothing; the
	// fallback applies.
	rows, _ := GroupRows([]Line{
		ln("Status Perkawinan: X", 3, 10, 300, 40),
		ln("18-09-2016", 400, 60, 500, 90),
	})
	// card width = 500 -> band [85, 165]: empty -> 0.237*500 = 118.5 -> 119
	if got := ValueColumn(rows); got != 119 {
		t.Errorf("ValueColumn = %d, want 119", got)
	}
}

func TestValueColumnEmpty(t *testing.T) {
	if got := ValueColumn(nil); got != 0 {
		t.Errorf("ValueColumn = %d, want 0", got)
	}
}

func TestCardWidthLines(t *testing.T) {
	lines := []Line{
		ln("A", 3, 0, 75, 30),
		ln("B", 210, 0, 460, 30),
		ln("C", 0, 0, 30, 30),
	}
	if got := CardWidthLines(lines); got != 460 {
		t.Errorf("CardWidthLines = %d, want 460", got)
	}
	if got := CardWidthLines(nil); got != 0 {
		t.Errorf("CardWidthLines(nil) = %d, want 0", got)
	}
}

func TestSplitRowValueLeadingColonTrimmed(t *testing.T) {
	rows, _ := GroupRows([]Line{
		ln("Jenis Kelamin", 5, 200, 147, 226),
		ln(":PEREMPUAN", 204, 199, 313, 222),
	})
	label, value, _ := SplitRow(rows[0], 190)
	if label != "Jenis Kelamin" || value != "PEREMPUAN" {
		t.Errorf("label=%q value=%q", label, value)
	}
}

func TestValueColumnForCardPairIgnoresWidth(t *testing.T) {
	// Pair evidence does not depend on the card-width proxy, so a width as
	// far off as the detected right edge of a cropped card cannot move the
	// estimate.
	rows, _ := GroupRows([]Line{
		ln("Nama", 34, 115, 88, 137),
		ln("BUDI SANTOSO", 188, 114, 315, 135),
	})
	if got := ValueColumnForCard(rows, 346); got != 188 {
		t.Errorf("ValueColumnForCard(346) = %d, want 188", got)
	}
	if got := ValueColumnForCard(rows, 640); got != 188 {
		t.Errorf("ValueColumnForCard(640) = %d, want 188", got)
	}
}

func TestValueColumnForCardBandUsesWidth(t *testing.T) {
	// The band path is a fraction of the card, so the explicit width is the
	// one that decides where the band lies.
	rows, _ := GroupRows([]Line{
		ln("Status Perkawinan: X", 3, 10, 300, 40),
	})
	// width 640 -> band [109, 211]: no evidence -> 0.237*640 = 151.7 -> 152
	if got := ValueColumnForCard(rows, 640); got != 152 {
		t.Errorf("ValueColumnForCard(640) = %d, want 152", got)
	}
}

func TestCardWidthRows(t *testing.T) {
	rows, _ := GroupRows([]Line{
		ln("A", 3, 0, 75, 30),
		ln("B", 210, 0, 460, 30),
	})
	if got := CardWidthRows(rows); got != 460 {
		t.Errorf("CardWidthRows = %d, want 460", got)
	}
	if got := CardWidthRows(nil); got != 0 {
		t.Errorf("CardWidthRows(nil) = %d, want 0", got)
	}
}

func TestSplitRowDropsForeignColumn(t *testing.T) {
	// The value column ends after ":LAKILAKI"; the Gol. Darah label sits a
	// wide gap to the right and belongs to another card column, so it is
	// not part of the name field's value.
	rows, _ := GroupRows([]Line{
		ln("Jenis Kelamin", 35, 158, 150, 179),
		ln(":LAKILAKI", 189, 158, 283, 177),
		ln("Gol.Darah", 358, 158, 448, 177),
	})
	label, value, _ := SplitRow(rows[0], 189)
	if label != "Jenis Kelamin" || value != "LAKILAKI" {
		t.Errorf("label=%q value=%q", label, value)
	}
}

func TestSplitRowKeepsNearValueBoxes(t *testing.T) {
	// Boxes of the same value column with a normal word gap still join.
	rows, _ := GroupRows([]Line{
		ln("Alamat", 35, 10, 110, 30),
		ln("JL. MAWAR", 189, 10, 280, 30),
		ln("NO. 5", 288, 10, 350, 30),
	})
	label, value, _ := SplitRow(rows[0], 189)
	if label != "Alamat" || value != "JL. MAWAR NO. 5" {
		t.Errorf("label=%q value=%q", label, value)
	}
}
