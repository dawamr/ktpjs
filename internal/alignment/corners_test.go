package alignment

import (
	"math"
	"testing"

	im "ktp-ocr/internal/image"
)

func TestCornerPreprocessLetterboxAndPlanarRGB(t *testing.T) {
	src := im.Image{Width: 2, Height: 1, Format: im.PixelRGB8, Pix: []byte{255, 0, 0, 0, 0, 255}}
	in, err := PreprocessCorners(src)
	if err != nil {
		t.Fatal(err)
	}
	if in.Shape != [4]int{1, 3, CornerInputSize, CornerInputSize} {
		t.Fatalf("shape = %v", in.Shape)
	}
	if in.Scale != 128 || in.OffX != 0 || in.OffY != 64 {
		t.Fatalf("letterbox geometry = scale %v off %v,%v", in.Scale, in.OffX, in.OffY)
	}
	plane := CornerInputSize * CornerInputSize
	if in.Data[0] != 0 {
		t.Fatalf("top padding not black: %v", in.Data[0])
	}
	row := 64 * CornerInputSize
	if in.Data[row] != 1 || in.Data[plane+row] != 0 || in.Data[2*plane+row] != 0 {
		t.Fatalf("R plane wrong at left pixel: %v %v %v", in.Data[row], in.Data[plane+row], in.Data[2*plane+row])
	}
	if in.Data[row+CornerInputSize-1] != 0 || in.Data[2*plane+row+CornerInputSize-1] != 1 {
		t.Fatal("B plane wrong at right pixel")
	}
}

func TestCornerPreprocessRejectsInvalid(t *testing.T) {
	if _, err := PreprocessCorners(im.Image{}); err == nil {
		t.Fatal("expected invalid image error")
	}
	gray := im.Image{Width: 1, Height: 1, Format: im.PixelGray8, Pix: []byte{1}}
	if _, err := PreprocessCorners(gray); err == nil {
		t.Fatal("expected non-rgb8 rejection")
	}
}

func TestCornerHeatmapPeaksOrderingAndMapping(t *testing.T) {
	const w = CornerHeatmapSize
	data := make([]float32, CornerCount*w*w)
	peaks := [4][2]int{{20, 30}, {100, 30}, {100, 90}, {20, 90}}
	for c, p := range peaks {
		pix := make([]float32, w*w)
		pix[p[1]*w+p[0]] = 1
		copy(data[c*w*w:], pix)
	}
	d := CornerDetector{ConfidenceThreshold: 0.5}
	in := CornersInput{Scale: 1, OffX: 0, OffY: 0}
	got, err := d.DetectFromHeatmaps(data, in, 256, 256)
	if err != nil {
		t.Fatal(err)
	}
	want := [4]Point{{41, 61}, {201, 61}, {201, 181}, {41, 181}}
	for i := range want {
		if math.Abs(got.Points[i].X-want[i].X) > 1e-9 || math.Abs(got.Points[i].Y-want[i].Y) > 1e-9 {
			t.Fatalf("corner %d = %+v, want %+v", i, got.Points[i], want[i])
		}
	}
	if !got.Valid || got.Area <= 0 || got.Score != 1 {
		t.Fatalf("unexpected corners summary: %+v", got)
	}
}

func TestCornerClassicFallbackOnBadHeatmaps(t *testing.T) {
	d := CornerDetector{ConfidenceThreshold: 0.2}
	cases := map[string][]float32{
		"empty":      nil,
		"wrong-size": make([]float32, 3),
		"nan": func() []float32 {
			x := make([]float32, CornerCount*CornerHeatmapSize*CornerHeatmapSize)
			x[5] = float32(math.NaN())
			return x
		}(),
		"out-of-range": func() []float32 {
			x := make([]float32, CornerCount*CornerHeatmapSize*CornerHeatmapSize)
			x[7] = 2
			return x
		}(),
		"low-confidence": make([]float32, CornerCount*CornerHeatmapSize*CornerHeatmapSize),
	}
	for name, data := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := d.DetectFromHeatmaps(data, CornersInput{Scale: 1}, 100, 100); err == nil {
				t.Fatal("expected rejection so caller can fall back")
			}
		})
	}
}

func TestCornerDegenerateQuadRejected(t *testing.T) {
	const w = CornerHeatmapSize
	data := make([]float32, CornerCount*w*w)
	// All four corners share one peak -> zero-area quad.
	for c := 0; c < CornerCount; c++ {
		data[c*w*w+5*w+5] = 1
	}
	d := CornerDetector{ConfidenceThreshold: 0.5}
	if _, err := d.DetectFromHeatmaps(data, CornersInput{Scale: 1}, 64, 64); err == nil {
		t.Fatal("expected degenerate quad rejection")
	}
}
