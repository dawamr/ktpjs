package layout

import (
	"testing"

	imgpkg "ktp-ocr/internal/image"
)

func ln(text string, x0, y0, x1, y1 int) Line {
	return Line{Text: text, Box: &imgpkg.Box{X0: x0, Y0: y0, X1: x1, Y1: y1}}
}

func lnConf(text string, conf float64, x0, y0, x1, y1 int) Line {
	l := ln(text, x0, y0, x1, y1)
	l.Confidence = &conf
	return l
}

func rowTexts(r Row) []string {
	out := make([]string, len(r.Lines))
	for i, l := range r.Lines {
		out[i] = l.Text
	}
	return out
}

func TestGroupRowsSameY(t *testing.T) {
	rows, stats := GroupRows([]Line{
		ln("B", 200, 12, 260, 32),
		ln("A", 20, 10, 90, 30),
	})
	if len(rows) != 1 {
		t.Fatalf("rows = %d, want 1", len(rows))
	}
	if got := rows[0].CY; got != 21 {
		t.Errorf("CY = %v, want 21", got)
	}
	if got := rowTexts(rows[0]); len(got) != 2 || got[0] != "A" || got[1] != "B" {
		t.Errorf("lines = %v, want x-ordered [A B]", got)
	}
	if stats != (Stats{Input: 2, WithoutBox: 0, Rows: 1}) {
		t.Errorf("stats = %+v", stats)
	}
}

func TestGroupRowsGapSplitsRows(t *testing.T) {
	rows, _ := GroupRows([]Line{
		ln("A", 20, 0, 90, 20),
		ln("B", 20, 80, 90, 100),
	})
	if len(rows) != 2 {
		t.Fatalf("rows = %d, want 2", len(rows))
	}
}

// Tolerance must be 0.55 * median height, not mean or max: heights
// 10/20/60/20/20 have median 20 -> tolerance 11, so centers 10 apart merge
// and centers 12 apart stay separate (mean-based tolerance would merge both).
func TestGroupRowsMedianTolerance(t *testing.T) {
	base := []Line{
		ln("h10", 0, 0, 50, 10),    // center 5
		ln("h20", 0, 100, 50, 120), // center 110
		ln("h60", 0, 300, 50, 360), // center 330
	}
	merged := append(append([]Line{}, base...),
		ln("a", 0, 500, 50, 520), // center 510
		ln("b", 0, 510, 50, 530), // center 520, gap 10 < 11
	)
	rows, _ := GroupRows(merged)
	if len(rows) != 4 {
		t.Fatalf("merged case rows = %d, want 4", len(rows))
	}
	separate := append(append([]Line{}, base...),
		ln("a", 0, 500, 50, 520), // center 510
		ln("b", 0, 512, 50, 532), // center 522, gap 12 > 11
	)
	rows, _ = GroupRows(separate)
	if len(rows) != 5 {
		t.Fatalf("separate case rows = %d, want 5 (median tolerance 11)", len(rows))
	}
}

func TestGroupRowsTallBoxDoesNotPullDistantLine(t *testing.T) {
	// heights 200 and 20 -> median 110, tolerance 60.5; centers 90 apart.
	rows, _ := GroupRows([]Line{
		ln("tall", 0, 0, 50, 200),   // center 100
		ln("line", 0, 188, 50, 208), // center 198
	})
	if len(rows) != 2 {
		t.Fatalf("rows = %d, want 2", len(rows))
	}
}

func TestGroupRowsEmpty(t *testing.T) {
	rows, stats := GroupRows(nil)
	if len(rows) != 0 {
		t.Fatalf("rows = %d, want 0", len(rows))
	}
	if stats != (Stats{}) {
		t.Errorf("stats = %+v", stats)
	}
}

func TestGroupRowsDropsLinesWithoutBox(t *testing.T) {
	rows, stats := GroupRows([]Line{
		{Text: "no box"},
		ln("A", 0, 0, 50, 20),
	})
	if len(rows) != 1 {
		t.Fatalf("rows = %d, want 1", len(rows))
	}
	if stats.Input != 2 || stats.WithoutBox != 1 || stats.Rows != 1 {
		t.Errorf("stats = %+v", stats)
	}
}

func TestGroupRowsDeterministicTies(t *testing.T) {
	lines := []Line{
		ln("b", 40, 0, 90, 20),
		ln("a", 40, 0, 90, 20),
		ln("c", 40, 0, 90, 20),
	}
	want := ""
	for i := 0; i < 5; i++ {
		rows, _ := GroupRows(append([]Line{}, lines...))
		if len(rows) != 1 {
			t.Fatalf("rows = %d, want 1", len(rows))
		}
		got := rowTexts(rows[0])
		joined := got[0] + got[1] + got[2]
		if i == 0 {
			want = joined
			if want != "abc" {
				t.Fatalf("tie order = %q, want abc", want)
			}
			continue
		}
		if joined != want {
			t.Fatalf("tie order changed on run %d: %q != %q", i, joined, want)
		}
	}
}

func TestGroupRowsDegenerateBoxesNoPanic(t *testing.T) {
	rows, _ := GroupRows([]Line{
		ln("zero", 10, 10, 10, 10),
		ln("inverted", 50, 30, 40, 20),
	})
	if len(rows) != 2 {
		t.Fatalf("rows = %d, want 2", len(rows))
	}
}

func TestGroupRowsXOrderWithinRow(t *testing.T) {
	rows, _ := GroupRows([]Line{
		ln("right", 200, 10, 260, 30),
		ln("left", 20, 10, 90, 30),
		ln("middle", 100, 10, 180, 30),
	})
	if got := rowTexts(rows[0]); got[0] != "left" || got[1] != "middle" || got[2] != "right" {
		t.Errorf("lines = %v, want x order", got)
	}
}
