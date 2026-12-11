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

func TestValueColumnFallback(t *testing.T) {
	rows, _ := GroupRows([]Line{
		ln("BUDI", 189, 10, 260, 30),
		ln("SANTOSO", 300, 10, 400, 30),
	})
	// card width = 400 -> 0.237 * 400 = 94.8 -> 95
	if got := ValueColumn(rows); got != 95 {
		t.Errorf("ValueColumn = %d, want 95", got)
	}
}

func TestValueColumnFromColonEvidence(t *testing.T) {
	// "Nama: BUDI" in 35..300 (width 265): value starts after 6 of 10 chars
	// -> 35 + round(0.6 * 265) = 194.
	rows, _ := GroupRows([]Line{
		ln("Nama: BUDI", 35, 10, 300, 30),
		ln("BUDI", 189, 40, 260, 60),
	})
	if got := ValueColumn(rows); got != 194 {
		t.Errorf("ValueColumn = %d, want 194", got)
	}
}

func TestValueColumnMedianOfEvidence(t *testing.T) {
	// Evidence xs 194 and 100 (box 0..300, "N: v" value starts after 3 of 4
	// chars -> 0 + round(0.75 * 300) = 225; use "N: v" -> 225). Median of
	// [194, 225] is lower middle = 194; add 300 for a clear median.
	rows, _ := GroupRows([]Line{
		ln("Nama: BUDI", 35, 0, 300, 20), // evidence 194
		ln("Umur: 30", 100, 30, 300, 50), // value starts after 6 of 8 -> 100 + 0.75*200 = 250
		ln("x", 200, 60, 300, 80),
	})
	if got := ValueColumn(rows); got != 194 {
		t.Errorf("ValueColumn = %d, want 194", got)
	}
}

func TestValueColumnEmpty(t *testing.T) {
	if got := ValueColumn(nil); got != 0 {
		t.Errorf("ValueColumn = %d, want 0", got)
	}
}
