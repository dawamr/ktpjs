package detection

import (
	"math"
	"testing"
)

func TestQuadOrderNormalizesCorners(t *testing.T) {
	p := [4]Point{{X: 2, Y: 1}, {X: 10, Y: 4}, {X: 9, Y: 10}, {X: 1, Y: 7}}
	q := QuadOrder(p)
	want := Quad{{X: 2, Y: 1}, {X: 10, Y: 4}, {X: 9, Y: 10}, {X: 1, Y: 7}}
	for i := range want {
		if q[i] != want[i] {
			t.Fatalf("corner %d = %v, want %v (quad %v)", i, q[i], want[i], q)
		}
	}
}

func TestQuadOrderScrambledIsStable(t *testing.T) {
	// Same square, corners shuffled four ways: every input must produce the
	// identical TL,TR,BR,BL ordering.
	tl, tr, br, bl := Point{X: 2, Y: 1}, Point{X: 10, Y: 4}, Point{X: 9, Y: 10}, Point{X: 1, Y: 7}
	want := Quad{tl, tr, br, bl}
	cases := [4][4]Point{
		{tr, br, tl, bl},
		{bl, tl, br, tr},
		{br, bl, tr, tl},
		{br, tr, bl, tl},
	}
	for i, c := range cases {
		if got := QuadOrder(c); got != want {
			t.Fatalf("case %d: %v != %v", i, got, want)
		}
	}
}

func TestQuadAreaAndValidity(t *testing.T) {
	axis := Quad{{X: 0, Y: 0}, {X: 10, Y: 0}, {X: 10, Y: 4}, {X: 0, Y: 4}}
	if math.Abs(axis.Area()-40) > 1e-9 {
		t.Fatalf("area = %v, want 40", axis.Area())
	}
	if !axis.Valid(1) {
		t.Fatal("axis quad rejected")
	}
	line := Quad{{X: 0, Y: 0}, {X: 2, Y: 2}, {X: 4, Y: 4}, {X: 6, Y: 6}}
	if line.Valid(1) {
		t.Fatal("collinear quad accepted")
	}
	dup := Quad{{X: 0, Y: 0}, {X: 0, Y: 0}, {X: 3, Y: 4}, {X: 3, Y: 4}}
	if dup.Valid(1) {
		t.Fatal("duplicate-corner quad accepted")
	}
	bowtie := Quad{{X: 0, Y: 0}, {X: 10, Y: 10}, {X: 10, Y: 0}, {X: 0, Y: 10}}
	if bowtie.Area() > 1e-9 {
		t.Fatalf("self-crossing area = %v, want ~0 after ordering", bowtie.Area())
	}
}

func TestQuadBoundsClampsToImage(t *testing.T) {
	q := Quad{{X: -2, Y: 1}, {X: 8, Y: 0}, {X: 9, Y: 5}, {X: 0, Y: 6}}
	if b := q.Bounds(10, 10); b != (Box{X0: 0, Y0: 0, X1: 9, Y1: 6}) {
		t.Fatalf("bounds = %+v", b)
	}
	far := Quad{{X: 20, Y: 20}, {X: 30, Y: 20}, {X: 30, Y: 30}, {X: 20, Y: 30}}
	if b := far.Bounds(10, 10); b.X1 > b.X0 || b.Y1 > b.Y0 {
		t.Fatalf("out-of-frame bounds = %+v, want empty", b)
	}
}
