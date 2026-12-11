package detection

import (
	"context"
	"errors"
	"math"
	"testing"

	"ktp-ocr/internal/pipeline"
)

// fakeForward records the scale of the tensor it received and returns a
// fixed probability map with one high-probability rectangle.
type fakeForward struct {
	gotMinMax [2]float32
	called    int
	prob      pipeline.Tensor
	err       error
}

func (f *fakeForward) forward(_ context.Context, in pipeline.Tensor) (pipeline.Tensor, error) {
	f.called++
	if f.err != nil {
		return pipeline.Tensor{}, f.err
	}
	minV, maxV := float32(math.MaxFloat32), float32(-math.MaxFloat32)
	for _, v := range in.Data {
		if v < minV {
			minV = v
		}
		if v > maxV {
			maxV = v
		}
	}
	f.gotMinMax = [2]float32{minV, maxV}
	return f.prob, nil
}

// probWithRect returns a [1,1,H,W] probability map with the given rectangle
// (inclusive coords) at probability 0.9, background 0.
func probWithRect(h, w int, x0, y0, x1, y1 int) pipeline.Tensor {
	data := make([]float32, h*w)
	for y := y0; y < y1; y++ {
		for x := x0; x < x1; x++ {
			data[y*w+x] = 0.9
		}
	}
	return pipeline.Tensor{Shape: []int{1, 1, h, w}, Data: data}
}

// inputTensor returns a [3,H,W] tensor in [0,1]: 0.25 everywhere except the
// rectangle, which is 0.75 (a visible dark-on-light line).
func inputTensor(h, w int, x0, y0, x1, y1 int) pipeline.Tensor {
	data := make([]float32, 3*h*w)
	for c := 0; c < 3; c++ {
		base := c * h * w
		for i := range data[:h*w] {
			data[base+i] = 0.25
		}
		for y := y0; y < y1; y++ {
			for x := x0; x < x1; x++ {
				data[base+y*w+x] = 0.75
			}
		}
	}
	return pipeline.Tensor{Shape: []int{3, h, w}, Data: data}
}

func TestDBDetectorDetectHappyPath(t *testing.T) {
	h, w := 32, 64
	ff := &fakeForward{prob: probWithRect(h, w, 4, 4, 60, 12)}
	det := &DBDetector{Forward: ff.forward, Params: DefaultDBParams(), RecHeight: 48}
	out, _, err := det.Detect(context.Background(), inputTensor(h, w, 4, 4, 60, 12))
	if err != nil {
		t.Fatalf("Detect: %v", err)
	}
	if len(out.Shape) != 4 || out.Shape[0] != 1 || out.Shape[1] != 3 || out.Shape[2] != 48 {
		t.Fatalf("out shape = %v, want [1,3,48,W]", out.Shape)
	}
	if err := out.Validate(); err != nil {
		t.Fatalf("out tensor invalid: %v", err)
	}
}

func TestDBDetectorScalesInputToMinusOneOne(t *testing.T) {
	h, w := 32, 32
	ff := &fakeForward{prob: probWithRect(h, w, 2, 2, 30, 10)}
	det := &DBDetector{Forward: ff.forward, Params: DefaultDBParams(), RecHeight: 48}
	if _, _, err := det.Detect(context.Background(), inputTensor(h, w, 2, 2, 30, 10)); err != nil {
		t.Fatalf("Detect: %v", err)
	}
	if ff.called != 1 {
		t.Fatalf("forward called %d times, want 1", ff.called)
	}
	if ff.gotMinMax[0] != -0.5 || ff.gotMinMax[1] != 0.5 {
		t.Fatalf("forward input range = %v, want [-0.5,0.5]", ff.gotMinMax)
	}
}

func TestDBDetectorForwardErrorPropagates(t *testing.T) {
	boom := errors.New("neural boom")
	ff := &fakeForward{err: boom}
	det := &DBDetector{Forward: ff.forward, Params: DefaultDBParams(), RecHeight: 48}
	_, _, err := det.Detect(context.Background(), inputTensor(32, 32, 2, 2, 30, 10))
	if !errors.Is(err, boom) {
		t.Fatalf("err = %v, want %v", err, boom)
	}
}

func TestDBDetectorZeroBoxesReturnsErrNoTextBoxes(t *testing.T) {
	h, w := 32, 32
	// All-zero probability map: no components, no boxes.
	ff := &fakeForward{prob: pipeline.Tensor{Shape: []int{1, 1, h, w}, Data: make([]float32, h*w)}}
	det := &DBDetector{Forward: ff.forward, Params: DefaultDBParams(), RecHeight: 48}
	_, _, err := det.Detect(context.Background(), inputTensor(h, w, 2, 2, 30, 10))
	if !errors.Is(err, ErrNoTextBoxes) {
		t.Fatalf("err = %v, want ErrNoTextBoxes", err)
	}
}

func TestDBDetectorCancelledContextSkipsForward(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	ff := &fakeForward{prob: probWithRect(32, 32, 2, 2, 30, 10)}
	det := &DBDetector{Forward: ff.forward, Params: DefaultDBParams(), RecHeight: 48}
	if _, _, err := det.Detect(ctx, inputTensor(32, 32, 2, 2, 30, 10)); !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want context.Canceled", err)
	}
	if ff.called != 0 {
		t.Fatalf("forward called %d times, want 0", ff.called)
	}
}

func TestDBDetectorRejectsMalformedInput(t *testing.T) {
	ff := &fakeForward{prob: probWithRect(32, 32, 2, 2, 30, 10)}
	det := &DBDetector{Forward: ff.forward, Params: DefaultDBParams(), RecHeight: 48}
	bad := pipeline.Tensor{Shape: []int{4, 8}, Data: make([]float32, 32)}
	if _, _, err := det.Detect(context.Background(), bad); err == nil {
		t.Fatal("malformed shape accepted")
	}
	// Data length mismatch.
	bad2 := pipeline.Tensor{Shape: []int{3, 8, 8}, Data: make([]float32, 10)}
	if _, _, err := det.Detect(context.Background(), bad2); err == nil {
		t.Fatal("mismatched data length accepted")
	}
	// Nil forward.
	detNil := &DBDetector{Params: DefaultDBParams(), RecHeight: 48}
	if _, _, err := detNil.Detect(context.Background(), inputTensor(32, 32, 2, 2, 30, 10)); err == nil {
		t.Fatal("nil Forward accepted")
	}
}

func TestDBDetectorRecHeightPropagates(t *testing.T) {
	h, w := 32, 64
	ff := &fakeForward{prob: probWithRect(h, w, 4, 4, 60, 12)}
	det := &DBDetector{Forward: ff.forward, Params: DefaultDBParams(), RecHeight: 32}
	out, _, err := det.Detect(context.Background(), inputTensor(h, w, 4, 4, 60, 12))
	if err != nil {
		t.Fatalf("Detect: %v", err)
	}
	if out.Shape[2] != 32 {
		t.Fatalf("out shape = %v, want rec height 32", out.Shape)
	}
}

func TestDetResizeTarget(t *testing.T) {
	// min side < 736: upscale so min side reaches 736, then round to 32.
	rh, rw := detResizeTarget(32, 64)
	if rh != 736 || rw != 1472 {
		t.Fatalf("detResizeTarget(32,64) = %d,%d, want 736,1472", rh, rw)
	}
	// min side >= 736: ratio stays 1, only multiple-of-32 rounding.
	rh, rw = detResizeTarget(736, 1280)
	if rh != 736 || rw != 1280 {
		t.Fatalf("detResizeTarget(736,1280) = %d,%d, want 736,1280", rh, rw)
	}
	// 3000x4000: ratio 1, 3000 rounds to 3008, 4000 stays.
	rh, rw = detResizeTarget(3000, 4000)
	if rh != 3008 || rw != 4000 {
		t.Fatalf("detResizeTarget(3000,4000) = %d,%d, want 3008,4000", rh, rw)
	}
	// Tiny input still yields at least 32.
	rh, rw = detResizeTarget(1, 1)
	if rh != 736 || rw != 736 {
		t.Fatalf("detResizeTarget(1,1) = %d,%d, want 736,736", rh, rw)
	}
}

func TestResizeCHWBilinear(t *testing.T) {
	// 2x2 single-value-per-channel input; resize to 4x4 must reproduce the
	// flat value everywhere.
	in := pipeline.Tensor{Shape: []int{3, 2, 2}, Data: []float32{
		0.1, 0.1, 0.1, 0.1,
		0.5, 0.5, 0.5, 0.5,
		0.9, 0.9, 0.9, 0.9,
	}}
	out, err := resizeCHW(in, 4, 4)
	if err != nil {
		t.Fatalf("resizeCHW: %v", err)
	}
	if len(out.Shape) != 3 || out.Shape[1] != 4 || out.Shape[2] != 4 {
		t.Fatalf("shape = %v, want [3,4,4]", out.Shape)
	}
	want := []float32{0.1, 0.5, 0.9}
	for c := 0; c < 3; c++ {
		for i := 0; i < 16; i++ {
			v := out.Data[c*16+i]
			if math.Abs(float64(v-want[c])) > 1e-6 {
				t.Fatalf("plane %d [%d] = %g, want %g", c, i, v, want[c])
			}
		}
	}
}

func TestDBDetectorResizeBeforeForward(t *testing.T) {
	// A 32x64 input must be resized to 736x1472 before the forward call, and
	// the returned prob map (in resized coords) must map boxes back to the
	// original frame.
	h, w := 32, 64
	ff := &fakeForward{prob: probWithRect(h, w, 4, 4, 60, 12)}
	det := &DBDetector{Forward: ff.forward, Params: DefaultDBParams(), RecHeight: 48}
	_, _, err := det.Detect(context.Background(), inputTensor(h, w, 4, 4, 60, 12))
	if err != nil {
		t.Fatalf("Detect: %v", err)
	}
	// The fake forward ignores the input, so instead verify via a capturing
	// forward below.
	cap := &capturingForward{prob: probWithRect(736, 1472, 64, 32, 1200, 96)}
	det2 := &DBDetector{Forward: cap.forward, Params: DefaultDBParams(), RecHeight: 48}
	if _, _, err := det2.Detect(context.Background(), inputTensor(h, w, 4, 4, 60, 12)); err != nil {
		t.Fatalf("Detect: %v", err)
	}
	if cap.gotShape[1] != 736 || cap.gotShape[2] != 1472 {
		t.Fatalf("forward input shape = %v, want [3,736,1472]", cap.gotShape)
	}
	// prob rect x [64,1200) of 1472, y [32,96) of 736 maps back to x
	// [64/1472*64, 1200/1472*64) = [3, 53), y [32/736*32, 96/736*32) = [2, 5).
	if len(cap.boxes) != 1 {
		t.Fatalf("boxes = %v, want 1", cap.boxes)
	}
	b := cap.boxes[0]
	if b.X0 < 0 || b.X0 > 6 || b.X1 < 50 || b.X1 > 60 || b.Y0 > 4 || b.Y1 < 3 {
		t.Fatalf("box = %+v, want roughly x [3,53) y [2,5) in 32x64 frame", b)
	}
}

type capturingForward struct {
	prob     pipeline.Tensor
	gotShape []int
	boxes    []Box
}

func (f *capturingForward) forward(_ context.Context, in pipeline.Tensor) (pipeline.Tensor, error) {
	f.gotShape = append([]int(nil), in.Shape...)
	boxes, err := Boxes(f.prob, in.Shape[2], in.Shape[1], DefaultDBParams())
	if err != nil {
		return pipeline.Tensor{}, err
	}
	// Boxes scales to the frame given; rescale to the original 32x64.
	sx, sy := 64.0/float64(in.Shape[2]), 32.0/float64(in.Shape[1])
	for _, b := range boxes {
		f.boxes = append(f.boxes, Box{
			X0: int(math.Round(float64(b.X0) * sx)),
			X1: int(math.Round(float64(b.X1) * sx)),
			Y0: int(math.Round(float64(b.Y0) * sy)),
			Y1: int(math.Round(float64(b.Y1) * sy)),
		})
	}
	return f.prob, nil
}

func TestDBDetectorDetectReturnsCropBoxes(t *testing.T) {
	h, w := 32, 64
	ff := &fakeForward{prob: probWithRect(h, w, 4, 4, 60, 12)}
	det := &DBDetector{Forward: ff.forward, Params: DefaultDBParams(), RecHeight: 48}
	out, boxes, err := det.Detect(context.Background(), inputTensor(h, w, 4, 4, 60, 12))
	if err != nil {
		t.Fatalf("Detect: %v", err)
	}
	if len(boxes) != out.Shape[0] {
		t.Fatalf("boxes = %d, tensor rows = %d, want equal", len(boxes), out.Shape[0])
	}
	if len(boxes) == 0 {
		t.Fatal("no boxes returned")
	}
	for i, b := range boxes {
		if b.X0 < 0 || b.Y0 < 0 || b.X1 > w || b.Y1 > h || b.X0 >= b.X1 || b.Y0 >= b.Y1 {
			t.Errorf("box[%d] = %+v not clamped inside %dx%d", i, b, w, h)
		}
	}
}
