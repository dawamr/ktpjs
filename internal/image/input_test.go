package image

import (
	"strings"
	"testing"
)

func TestImageValidate(t *testing.T) {
	tests := []struct {
		name    string
		im      Image
		wantErr bool
	}{
		{
			name: "valid gray8",
			im:   Image{Width: 2, Height: 2, Format: PixelGray8, Pix: make([]uint8, 4)},
		},
		{
			name: "valid rgb8",
			im:   Image{Width: 2, Height: 2, Format: PixelRGB8, Pix: make([]uint8, 12)},
		},
		{
			name: "valid rgba8",
			im:   Image{Width: 2, Height: 2, Format: PixelRGBA8, Pix: make([]uint8, 16)},
		},
		{
			name:    "zero width",
			im:      Image{Width: 0, Height: 2, Format: PixelGray8, Pix: make([]uint8, 2)},
			wantErr: true,
		},
		{
			name:    "negative height",
			im:      Image{Width: 2, Height: -1, Format: PixelGray8, Pix: make([]uint8, 2)},
			wantErr: true,
		},
		{
			name:    "width above max",
			im:      Image{Width: MaxDimension + 1, Height: 1, Format: PixelGray8, Pix: nil},
			wantErr: true,
		},
		{
			name:    "height above max",
			im:      Image{Width: 1, Height: MaxDimension + 1, Format: PixelGray8, Pix: nil},
			wantErr: true,
		},
		{
			name:    "unknown format",
			im:      Image{Width: 1, Height: 1, Format: PixelFormat(99), Pix: make([]uint8, 1)},
			wantErr: true,
		},
		{
			name:    "pix length mismatch",
			im:      Image{Width: 2, Height: 2, Format: PixelRGB8, Pix: make([]uint8, 11)},
			wantErr: true,
		},
		{
			name:    "overflow dimensions",
			im:      Image{Width: MaxDimension, Height: MaxDimension, Format: PixelRGBA8, Pix: nil},
			wantErr: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.im.Validate()
			if (err != nil) != tt.wantErr {
				t.Errorf("Validate() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestBytesPerPixel(t *testing.T) {
	if got := PixelGray8.BytesPerPixel(); got != 1 {
		t.Errorf("gray8 bpp = %d, want 1", got)
	}
	if got := PixelRGB8.BytesPerPixel(); got != 3 {
		t.Errorf("rgb8 bpp = %d, want 3", got)
	}
	if got := PixelRGBA8.BytesPerPixel(); got != 4 {
		t.Errorf("rgba8 bpp = %d, want 4", got)
	}
}

func TestDecodeUnsupportedData(t *testing.T) {
	cases := map[string][]byte{
		"empty":         {},
		"text":          []byte("not an image at all"),
		"gif":           []byte("GIF89a" + strings.Repeat("\x00", 32)),
		"truncated png": []byte("\x89PNG\r\n\x1a\n" + "\x00\x00\x00\rIHDR"),
	}
	for name, data := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := Decode(strings.NewReader(string(data))); err == nil {
				t.Fatal("Decode() expected error for invalid input, got nil")
			}
		})
	}
}
