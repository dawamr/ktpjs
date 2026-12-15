package detection

import (
	"errors"
	"testing"

	"ktp-ocr/internal/image"
)

func graySrc() image.Image {
	img := image.Image{Width: 8, Height: 6, Format: image.PixelRGB8, Pix: make([]uint8, 8*6*3)}
	for y := 0; y < 6; y++ {
		for x := 0; x < 8; x++ {
			v := uint8(y*8 + x)
			i := (y*8 + x) * 3
			img.Pix[i], img.Pix[i+1], img.Pix[i+2] = v, v, v
		}
	}
	return img
}

func TestCropResizeShape(t *testing.T) {
	src := graySrc()
	boxes := []Box{{X0: 0, Y0: 0, X1: 4, Y1: 4}, {X0: 4, Y0: 2, X1: 8, Y1: 6}}
	tsr, _, err := CropResize(src, boxes, 48)
	if err != nil {
		t.Fatalf("CropResize: %v", err)
	}
	if len(tsr.Shape) != 4 || tsr.Shape[0] != 2 || tsr.Shape[1] != 3 || tsr.Shape[2] != 48 {
		t.Fatalf("shape = %v, want [2,3,48,W]", tsr.Shape)
	}
	w := tsr.Shape[3]
	if w <= 0 {
		t.Fatalf("width = %d, want positive", w)
	}
	if len(tsr.Data) != 2*3*48*w {
		t.Fatalf("data length %d, want %d", len(tsr.Data), 2*3*48*w)
	}
}

func TestCropResizeNormalization(t *testing.T) {
	src := image.Image{Width: 2, Height: 2, Format: image.PixelRGB8,
		Pix: []uint8{255, 0, 128, 255, 0, 128, 255, 0, 128, 255, 0, 128}}
	tsr, _, err := CropResize(src, []Box{{X0: 0, Y0: 0, X1: 2, Y1: 2}}, 2)
	if err != nil {
		t.Fatalf("CropResize: %v", err)
	}
	// srcW=2, srcH=2 -> recH=2, recW=2. Planar CHW, single row.
	want := func(v uint8) float32 { return (float32(v)/255.0 - 0.5) / 0.5 }
	cases := []struct {
		idx  int
		want float32
	}{
		{0, want(128)}, // B plane, (0,0)
		{1, want(128)}, // B plane, (0,1)
		{4, want(0)},   // G plane, (0,0)
		{5, want(0)},   // G plane, (0,1)
		{8, want(255)}, // R plane, (0,0)
	}
	for _, c := range cases {
		if tsr.Data[c.idx] != c.want {
			t.Fatalf("data[%d] = %v, want %v", c.idx, tsr.Data[c.idx], c.want)
		}
	}
}

func TestCropResizePaddingIsZero(t *testing.T) {
	src := graySrc()
	// Two crops of different widths: taller narrow box and shorter wide box.
	boxes := []Box{{X0: 0, Y0: 0, X1: 2, Y1: 6}, {X0: 4, Y0: 2, X1: 8, Y1: 4}}
	tsr, _, err := CropResize(src, boxes, 48)
	if err != nil {
		t.Fatalf("CropResize: %v", err)
	}
	w := tsr.Shape[3]
	// First crop: 2x6 -> recH 48, recW 16. Second: 4x2 -> recW 96. Batch width 96.
	if w != 96 {
		t.Fatalf("batch width = %d, want 96", w)
	}
	// Row 0 occupies cols [0,16); cols [16,96) are padding: 0.0 (PaddleOCR
	// pads the normalized tensor with zeros, not -0.5).
	for c := 0; c < 3; c++ {
		for y := 0; y < 48; y++ {
			for x := 16; x < 96; x++ {
				i := (c*48+y)*w + x
				if tsr.Data[i] != 0 {
					t.Fatalf("padding data[%d] = %v, want 0", i, tsr.Data[i])
				}
			}
		}
	}
}

func TestCropResizeSortsTopToBottomLeftToRight(t *testing.T) {
	src := graySrc()
	// Deliberately unsorted input.
	boxes := []Box{{X0: 4, Y0: 4, X1: 8, Y1: 6}, {X0: 0, Y0: 4, X1: 2, Y1: 6}, {X0: 0, Y0: 0, X1: 2, Y1: 2}}
	tsr, _, err := CropResize(src, boxes, 48)
	if err != nil {
		t.Fatalf("CropResize: %v", err)
	}
	// Sorted: (0,0) row, then (0,4) row, then (4,4) row. The first batch row
	// must come from the topmost box: its top-left normalized pixel is the
	// value of source pixel (0,0) = 0 -> (0/255-0.5)/0.5 = -1.
	want := float32(-1)
	if tsr.Data[0] != want {
		t.Fatalf("data[0] = %v, want %v (topmost box first)", tsr.Data[0], want)
	}
	// Second batch row starts at 3*48*W; its first pixel is source (0,4)=32.
	plane := 48 * tsr.Shape[3]
	want2 := (float32(32)/255.0 - 0.5) / 0.5
	if tsr.Data[3*plane] != want2 {
		t.Fatalf("second row pixel = %v, want %v", tsr.Data[3*plane], want2)
	}
}

func TestCropResizeErrors(t *testing.T) {
	src := graySrc()
	if _, _, err := CropResize(src, nil, 48); !errors.Is(err, ErrNoTextBoxes) {
		t.Fatalf("err = %v, want ErrNoTextBoxes", err)
	}
	if _, _, err := CropResize(src, []Box{{X0: 0, Y0: 0, X1: 2, Y1: 2}}, 0); err == nil {
		t.Fatal("expected error for recHeight 0")
	}
	if _, _, err := CropResize(image.Image{}, []Box{{X0: 0, Y0: 0, X1: 2, Y1: 2}}, 48); err == nil {
		t.Fatal("expected error for invalid source")
	}
}

func TestCropResizeClampsWideLine(t *testing.T) {
	// 1000x4 line scaled to recHeight 48 gives w=12000, which must be
	// clamped to MaxRecWidth instead of padding the batch to 12000.
	src := image.Image{Width: 1000, Height: 4, Format: image.PixelRGB8, Pix: make([]uint8, 1000*4*3)}
	tsr, _, err := CropResize(src, []Box{{X0: 0, Y0: 0, X1: 1000, Y1: 4}}, 48)
	if err != nil {
		t.Fatalf("CropResize: %v", err)
	}
	if tsr.Shape[3] != MaxRecWidth {
		t.Fatalf("batch width = %d, want %d", tsr.Shape[3], MaxRecWidth)
	}
}

func TestCropResizeBatchBudgetFailsEarly(t *testing.T) {
	// 800 crops of 600x48: each resize is 600*48*3 = 86400 float32
	// elements; 800 of them total 69.12M elements, over the
	// MaxTotalBytes/4 = 67.1M element budget. The batch must be
	// rejected, not allocated. Layout: 27 columns x 30 rows.
	const n = 800
	src := image.Image{Width: 16384, Height: 1440, Format: image.PixelRGB8,
		Pix: make([]uint8, 16384*1440*3)}
	var boxes []Box
	for i := 0; i < n; i++ {
		row, col := i/27, i%27
		boxes = append(boxes, Box{X0: col * 600, Y0: row * 48, X1: col*600 + 600, Y1: row*48 + 48})
	}
	_, _, err := CropResize(src, boxes, 48)
	if err == nil {
		t.Fatal("expected budget error for oversized batch")
	}
	t.Logf("budget error: %v", err)
}

func TestCropResizeReturnsOrderedClampedBoxes(t *testing.T) {
	src := image.Image{Width: 100, Height: 50, Format: image.PixelRGB8, Pix: make([]byte, 100*50*3)}
	// Unsorted input with an out-of-bounds negative edge: the returned
	// boxes must be in batch-row order (top-to-bottom, left-to-right)
	// and each must be the clamped source box.
	boxes := []Box{
		{X0: 50, Y0: 0, X1: 100, Y1: 10},
		{X0: -5, Y0: 5, X1: 200, Y1: 15},
	}
	tsr, got, err := CropResize(src, boxes, 10)
	if err != nil {
		t.Fatalf("CropResize: %v", err)
	}
	if tsr.Shape[0] != 2 {
		t.Fatalf("tensor rows = %d, want 2", tsr.Shape[0])
	}
	if len(got) != 2 {
		t.Fatalf("len(boxes) = %d, want 2", len(got))
	}
	want := []Box{
		{X0: 50, Y0: 0, X1: 100, Y1: 10},
		{X0: 0, Y0: 5, X1: 100, Y1: 15},
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("box[%d] = %+v, want %+v", i, got[i], want[i])
		}
	}
}

func TestCropResizeUsesBilinear(t *testing.T) {
	// A 2x1 horizontal gradient cropped to width 4 must be bilinearly
	// interpolated (0,64,191,255), not nearest-duplicated (0,0,255,255).
	// recHeight 2 vertically duplicates the single row identically in both
	// samplers, so the x profile isolates the resampler.
	src := image.Image{Width: 2, Height: 1, Format: image.PixelRGB8,
		Pix: []uint8{0, 0, 0, 255, 255, 255}}
	tsr, _, err := CropResize(src, []Box{{X0: 0, Y0: 0, X1: 2, Y1: 1}}, 2)
	if err != nil {
		t.Fatalf("CropResize: %v", err)
	}
	if tsr.Shape[3] != 4 {
		t.Fatalf("batch width = %d, want 4", tsr.Shape[3])
	}
	norm := func(v float32) float32 { return (v/255.0 - 0.5) / 0.5 }
	// R plane is plane index 2; row 0 x=0..3.
	plane := 2 * 2 * tsr.Shape[3]
	want := []float32{norm(0), norm(64), norm(191), norm(255)}
	for x, w := range want {
		got := tsr.Data[plane+x]
		if got < w-0.01 || got > w+0.01 {
			t.Fatalf("R pixel x=%d = %v, want %v (bilinear, not nearest)", x, got, w)
		}
	}
}
