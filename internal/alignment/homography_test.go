package alignment

import "testing"

func TestWarpIdentity(t *testing.T) {
	src := alignmentTestImage(t, 100, 100)
	corners := [4]Point{{0, 0}, {99, 0}, {99, 99}, {0, 99}}
	dst, err := WarpCard(src, corners, 100, 100)
	if err != nil {
		t.Fatalf("WarpCard identity: unexpected error: %v", err)
	}
	// Identity: sample at pixel centers of the source.
	for _, p := range [][2]int{{50, 50}, {10, 90}, {0, 0}, {99, 99}} {
		got, want := alignmentPixel(dst, p[0], p[1]), alignmentPixel(src, p[0], p[1])
		if got != want {
			t.Errorf("identity warp at (%d,%d): got %v, want %v", p[0], p[1], got, want)
		}
	}
}

func TestWarpExactRectMap(t *testing.T) {
	src := alignmentTestImage(t, 200, 120)
	corners := [4]Point{{10, 10}, {109, 10}, {109, 69}, {10, 69}}
	dst, err := WarpCard(src, corners, 100, 60)
	if err != nil {
		t.Fatalf("WarpCard exact rect: unexpected error: %v", err)
	}
	// Axis-aligned quad maps linearly: dst(x,y) maps to src (x+10, y+10).
	for _, p := range [][2]int{{0, 0}, {50, 30}, {99, 59}, {25, 45}} {
		got, want := alignmentPixel(dst, p[0], p[1]), alignmentPixel(src, p[0]+10, p[1]+10)
		if got != want {
			t.Errorf("rect warp at (%d,%d): got %v, want %v", p[0], p[1], got, want)
		}
	}
}

func TestWarpProjectiveInverse(t *testing.T) {
	// Warp a linear-gradient source by a known projective quad and check
	// that sampled colors match the analytic gradient at the homography's
	// predicted source coordinate.
	srcW, srcH := 200, 150
	src := makeGradientImage(t, srcW, srcH)
	quad := [4]Point{{20, 15}, {170, 25}, {160, 130}, {30, 140}}
	dst, err := WarpCard(src, quad, 856, 540)
	if err != nil {
		t.Fatalf("WarpCard projective: unexpected error: %v", err)
	}
	h, err := computeHomography(canonicalCorners(856, 540), quad)
	if err != nil {
		t.Fatalf("computeHomography: unexpected error: %v", err)
	}
	for _, p := range [][2]float64{{0.3, 0.4}, {0.5, 0.5}, {0.7, 0.6}, {0.25, 0.75}, {0.8, 0.2}} {
		dx, dy := p[0]*856, p[1]*540
		sx, sy := h.apply(dx, dy)
		want := sampleBilinearGradient(srcW, srcH, sx, sy)
		got := alignmentPixel(dst, int(dx), int(dy))
		if diff := colorDiff(got, want); diff > 3 {
			t.Errorf("projective warp at dst(%.0f,%.0f): got %v, want %v (src %.2f,%.2f, diff %d)",
				dx, dy, got, want, sx, sy, diff)
		}
	}
}

func TestWarpInvalidQuads(t *testing.T) {
	src := alignmentTestImage(t, 100, 100)
	cases := []struct {
		name    string
		corners [4]Point
	}{
		{"duplicate", [4]Point{{10, 10}, {10, 10}, {80, 80}, {10, 80}}},
		{"crossed", [4]Point{{10, 10}, {10, 80}, {80, 80}, {80, 10}}},
		{"collinear", [4]Point{{10, 10}, {40, 40}, {70, 70}, {80, 80}}},
		{"degenerate zero area", [4]Point{}}, // all zero
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := WarpCard(src, tc.corners, 856, 540)
			if err == nil {
				t.Fatalf("expected error for %s quad", tc.name)
			}
		})
	}
}

func TestWarpIllConditioned(t *testing.T) {
	// A very thin sliver quad is numerically ill-conditioned and must be
	// rejected, not produce a garbage image or panic.
	src := alignmentTestImage(t, 100, 100)
	thin := [4]Point{{10, 50}, {90, 50}, {90, 51}, {10, 51}}
	if _, err := WarpCard(src, thin, 856, 540); err == nil {
		t.Fatal("expected error for thin sliver quad")
	}
}

func TestWarpInvalidSizes(t *testing.T) {
	src := alignmentTestImage(t, 100, 100)
	quad := [4]Point{{0, 0}, {99, 0}, {99, 99}, {0, 99}}
	for _, size := range [][2]int{{0, 540}, {856, 0}, {-1, 100}, {1 << 15, 1 << 15}, {856, 1 << 20}} {
		if _, err := WarpCard(src, quad, size[0], size[1]); err == nil {
			t.Errorf("expected error for size %v", size)
		}
	}
}

func TestWarpDefaultCanvasSize(t *testing.T) {
	src := alignmentTestImage(t, 100, 100)
	quad := [4]Point{{0, 0}, {99, 0}, {99, 99}, {0, 99}}
	dst, err := WarpCard(src, quad, DefaultCardWidth, DefaultCardHeight)
	if err != nil {
		t.Fatalf("WarpCard: unexpected error: %v", err)
	}
	if dst.Width != DefaultCardWidth || dst.Height != DefaultCardHeight {
		t.Errorf("got %dx%d, want %dx%d", dst.Width, dst.Height, DefaultCardWidth, DefaultCardHeight)
	}
}

func TestCanonicalCorners(t *testing.T) {
	got := canonicalCorners(856, 540)
	want := [4]Point{{0, 0}, {855, 0}, {855, 539}, {0, 539}}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("corner %d: got %v, want %v", i, got[i], want[i])
		}
	}
}

func TestHomographyApply(t *testing.T) {
	src := [4]Point{{0, 0}, {99, 0}, {99, 99}, {0, 99}}
	dst := [4]Point{{10, 10}, {109, 10}, {109, 69}, {10, 69}}
	h, err := computeHomography(src, dst)
	if err != nil {
		t.Fatalf("computeHomography: unexpected error: %v", err)
	}
	for i, p := range src {
		x, y := h.apply(p.X, p.Y)
		if d := hypot2(x-dst[i].X, y-dst[i].Y); d > 1e-6 {
			t.Errorf("corner %d mapped to (%.4f,%.4f), want %v (err %.2e)", i, x, y, dst[i], d)
		}
	}
}

func TestHomographyRejectsCollinear(t *testing.T) {
	if _, err := computeHomography(
		[4]Point{{0, 0}, {1, 0}, {2, 0}, {0, 1}},
		[4]Point{{0, 0}, {1, 0}, {2, 0}, {0, 1}},
	); err == nil {
		t.Fatal("expected error for collinear source quad")
	}
}

func TestWarpOutputFormatPreserved(t *testing.T) {
	src := alignmentTestImage(t, 100, 100)
	quad := [4]Point{{5, 5}, {94, 5}, {94, 94}, {5, 94}}
	dst, err := WarpCard(src, quad, 50, 40)
	if err != nil {
		t.Fatalf("WarpCard: unexpected error: %v", err)
	}
	if dst.Format != src.Format {
		t.Errorf("format changed: got %v, want %v", dst.Format, src.Format)
	}
	if len(dst.Pix) != 50*40*3 {
		t.Errorf("pix length %d, want %d", len(dst.Pix), 50*40*3)
	}
}
