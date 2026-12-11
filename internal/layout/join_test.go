package layout

import "testing"

func splitRowLabelValue(t *testing.T, row Row) (string, string) {
	t.Helper()
	label, value, _ := SplitRow(row, 140)
	return label, value
}

func TestAttachContinuationsAlamat(t *testing.T) {
	rows, _ := GroupRows([]Line{
		ln("Alamat", 35, 0, 120, 20),
		ln("JL MAWAR", 150, 0, 300, 20),
		ln("NO 5", 150, 40, 280, 60),
	})
	joined, count := AttachContinuations(rows, 140)
	if count != 1 || len(joined) != 1 {
		t.Fatalf("rows = %d, joined = %d, want 1/1", len(joined), count)
	}
	label, value := splitRowLabelValue(t, joined[0])
	if label != "Alamat" || value != "JL MAWAR NO 5" {
		t.Errorf("label=%q value=%q", label, value)
	}
}

func TestAttachContinuationsCaseInsensitive(t *testing.T) {
	rows, _ := GroupRows([]Line{
		ln("ALAMAT", 35, 0, 120, 20),
		ln("JL MAWAR", 150, 0, 300, 20),
		ln("NO 5", 150, 40, 280, 60),
	})
	joined, count := AttachContinuations(rows, 140)
	if count != 1 || len(joined) != 1 {
		t.Fatalf("rows = %d, joined = %d, want 1/1", len(joined), count)
	}
}

func TestAttachContinuationsNotUnderNonWrappingField(t *testing.T) {
	rows, _ := GroupRows([]Line{
		ln("Nik", 35, 0, 120, 20),
		ln("3214567890123456", 150, 0, 300, 20),
		ln("NO 5", 150, 40, 280, 60),
	})
	joined, count := AttachContinuations(rows, 140)
	if count != 0 || len(joined) != 2 {
		t.Fatalf("rows = %d, joined = %d, want 2/0", len(joined), count)
	}
}

func TestAttachContinuationsTwoJoinedInYOrder(t *testing.T) {
	rows, _ := GroupRows([]Line{
		ln("Alamat", 35, 0, 120, 20),
		ln("JL MAWAR", 150, 0, 300, 20),
		ln("NO 5", 150, 40, 280, 60),
		ln("RT 1", 150, 80, 280, 100),
	})
	joined, count := AttachContinuations(rows, 140)
	if count != 2 || len(joined) != 1 {
		t.Fatalf("rows = %d, joined = %d, want 1/2", len(joined), count)
	}
	_, value := splitRowLabelValue(t, joined[0])
	if value != "JL MAWAR NO 5 RT 1" {
		t.Errorf("value = %q", value)
	}
}

func TestAttachContinuationsLabelColumnNotJoined(t *testing.T) {
	rows, _ := GroupRows([]Line{
		ln("Alamat", 35, 0, 120, 20),
		ln("JL MAWAR", 150, 0, 300, 20),
		ln("RT 01", 35, 40, 120, 60), // starts left of valueX
	})
	joined, count := AttachContinuations(rows, 140)
	if count != 0 || len(joined) != 2 {
		t.Fatalf("rows = %d, joined = %d, want 2/0", len(joined), count)
	}
}

func TestAttachContinuationsEmptyLabellessIgnored(t *testing.T) {
	rows, _ := GroupRows([]Line{
		ln("Alamat", 35, 0, 120, 20),
		ln("JL MAWAR", 150, 0, 300, 20),
		ln("", 150, 40, 280, 60),
	})
	joined, count := AttachContinuations(rows, 140)
	if count != 0 || len(joined) != 2 {
		t.Fatalf("rows = %d, joined = %d, want 2/0", len(joined), count)
	}
}

func TestAttachContinuationsFirstRowLabellessNotJoined(t *testing.T) {
	rows, _ := GroupRows([]Line{
		ln("JL MAWAR", 150, 0, 300, 20),
		ln("NO 5", 150, 40, 280, 60),
	})
	joined, count := AttachContinuations(rows, 140)
	if count != 0 || len(joined) != 2 {
		t.Fatalf("rows = %d, joined = %d, want 2/0", len(joined), count)
	}
}
