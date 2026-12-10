// Local-only smoke test for the image decode/resize path. It runs against
// the gitignored, owner-authorized sample images in dummy-sample-ktp/ and
// skips whenever that directory is absent (CI, fresh clones). It never
// prints, copies or commits image content, and it never runs OCR: the
// samples are authorized for this decode/resize smoke test only.
package image

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLocalAuthorizedSampleDecodeResizeSmoke(t *testing.T) {
	const dir = "../../dummy-sample-ktp"
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Skipf("dummy-sample-ktp/ absent or unreadable (%v); skipping local smoke test", err)
	}

	decoded := 0
	for _, e := range entries {
		name := e.Name()
		ext := strings.ToLower(filepath.Ext(name))
		if e.IsDir() || (ext != ".jpg" && ext != ".jpeg" && ext != ".png") {
			continue
		}
		f, err := os.Open(filepath.Join(dir, name))
		if err != nil {
			t.Fatalf("open %s: %v", name, err)
		}
		img, err := Decode(f)
		closeErr := f.Close()
		if err != nil {
			t.Fatalf("Decode(%s): %v", name, err)
		}
		if closeErr != nil {
			t.Fatalf("close %s: %v", name, closeErr)
		}
		if err := img.Validate(); err != nil {
			t.Fatalf("Validate after Decode(%s): %v", name, err)
		}

		// Resize to a small fixed box, like a preprocessing stage would.
		small, err := ResizeNearest(img, 64, 40)
		if err != nil {
			t.Fatalf("ResizeNearest(%s): %v", name, err)
		}
		if err := small.Validate(); err != nil {
			t.Fatalf("Validate after ResizeNearest(%s): %v", name, err)
		}
		decoded++
	}
	if decoded == 0 {
		t.Skip("no decodable sample images in dummy-sample-ktp/; skipping")
	}
	t.Logf("decoded and resized %d authorized local sample images (content not read or reported)", decoded)
}
