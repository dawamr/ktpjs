package image

import (
	"math"
	"testing"

	"ktp-ocr/internal/pipeline"
)

func TestNormalizeBGR(t *testing.T) {
	// 2x1 RGB: R=0,255 G=128 B=255 / R=255 G=0 B=0.
	src := Image{Width: 2, Height: 1, Format: PixelRGB8,
		Pix: []uint8{0, 128, 255, 255, 0, 0}}
	got, err := NormalizeBGR(src)
	if err != nil {
		t.Fatalf("NormalizeBGR: %v", err)
	}
	if len(got) != 6 {
		t.Fatalf("len = %d, want 6", len(got))
	}
	// Planar CHW in BGR order: all blues, then all greens, then all reds.
	want := []float32{1, 0, 128.0 / 255.0, 0, 0, 1}
	for i := range want {
		if math.Abs(float64(got[i]-want[i])) > 1e-6 {
			t.Fatalf("got[%d] = %g, want %g", i, got[i], want[i])
		}
	}
}

func TestNormalizeBGRGrayRejected(t *testing.T) {
	src := Image{Width: 1, Height: 1, Format: PixelGray8, Pix: []uint8{0}}
	if _, err := NormalizeBGR(src); err == nil {
		t.Error("gray8 input: expected error, got nil")
	}
}

func TestNormalizeBGRInvalidInput(t *testing.T) {
	src := Image{Width: 1, Height: 1, Format: PixelRGB8, Pix: nil}
	if _, err := NormalizeBGR(src); err == nil {
		t.Error("invalid image: expected error, got nil")
	}
}

func TestToTensor(t *testing.T) {
	src := Image{Width: 2, Height: 3, Format: PixelRGB8, Pix: make([]uint8, 18)}
	for i := range src.Pix {
		src.Pix[i] = uint8(i)
	}
	tsr, err := ToTensor(src)
	if err != nil {
		t.Fatalf("ToTensor: %v", err)
	}
	if len(tsr.Shape) != 3 || tsr.Shape[0] != 3 || tsr.Shape[1] != 3 || tsr.Shape[2] != 2 {
		t.Fatalf("shape = %v, want [3 3 2]", tsr.Shape)
	}
	if len(tsr.Data) != 18 {
		t.Fatalf("len(Data) = %d, want 18", len(tsr.Data))
	}
	if err := pipeline.Tensor(tsr).Validate(); err != nil {
		t.Fatalf("tensor Validate: %v", err)
	}
	// Channel order B,G,R (plane 0 = B); values scaled to [0,1]. Pixel
	// (1,0) starts at index 3: R=3, G=4, B=5. Blue plane offset 1 =
	// 5/255; green plane offset 3+1 = 4/255.
	if math.Abs(float64(tsr.Data[1]-5.0/255.0)) > 1e-6 {
		t.Fatalf("Data[1] = %g, want %g", tsr.Data[1], 5.0/255.0)
	}
	if math.Abs(float64(tsr.Data[7]-4.0/255.0)) > 1e-6 {
		t.Fatalf("Data[7] = %g, want %g", tsr.Data[7], 4.0/255.0)
	}
}

func TestToTensorInvalid(t *testing.T) {
	if _, err := ToTensor(Image{Width: 0, Height: 0, Format: PixelRGB8, Pix: nil}); err == nil {
		t.Error("zero-size image: expected error, got nil")
	}
}

func TestNormalizeBGRBounds(t *testing.T) {
	// Every output value must stay within [0,1] for arbitrary input bytes.
	src := Image{Width: 2, Height: 2, Format: PixelRGB8, Pix: make([]uint8, 12)}
	for i := range src.Pix {
		src.Pix[i] = uint8(i * 23)
	}
	got, err := NormalizeBGR(src)
	if err != nil {
		t.Fatalf("NormalizeBGR: %v", err)
	}
	for i, v := range got {
		if v < 0 || v > 1 {
			t.Fatalf("got[%d] = %g outside [0,1]", i, v)
		}
	}
}
