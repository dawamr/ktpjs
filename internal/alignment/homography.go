package alignment

import (
	"errors"
	"fmt"
	"math"
)

// hypot2 is a small helper for Euclidean distance in validation and tests.
func hypot2(dx, dy float64) float64 {
	return math.Sqrt(dx*dx + dy*dy)
}

// homography is a 3x3 projective transform stored row-major: h[i*3+j] is
// row i, column j. The last element is normalized to 1.
type homography [9]float64

// apply maps a point (x, y) through the homography:
// (x', y') = ((h0 x + h1 y + h2)/w, (h3 x + h4 y + h5)/w), w = h6 x + h7 y + 1.
func (h homography) apply(x, y float64) (float64, float64) {
	w := h[6]*x + h[7]*y + 1
	return (h[0]*x + h[1]*y + h[2]) / w, (h[3]*x + h[4]*y + h[5]) / w
}

// computeHomography finds the projective transform mapping four source
// points onto four destination points. It solves the 8-unknown linear system
// with partial-pivoting Gauss elimination, so the transform is exact up to
// floating-point round-off for a non-degenerate quad. A degenerate source or
// destination quad yields an error: a homography through such points is not
// unique or not invertible, and using one would silently distort the card.
func computeHomography(src, dst [4]Point) (homography, error) {
	if err := validateQuad(src); err != nil {
		return homography{}, fmt.Errorf("alignment: source quad: %w", err)
	}
	if err := validateQuad(dst); err != nil {
		return homography{}, fmt.Errorf("alignment: destination quad: %w", err)
	}
	// For each corner pair (x,y)->(u,v), two equations:
	//   x h0 + y h1 + h2           - x u h6 - y u h7 = u
	//   x h3 + y h4 + h5           - x v h6 - y v h7 = v
	// with the last coefficient fixed to 1.
	a := make([]float64, 64)
	b := make([]float64, 8)
	for i := 0; i < 4; i++ {
		x, y := src[i].X, src[i].Y
		u, v := dst[i].X, dst[i].Y
		r0, r1 := i*2, i*2+1
		a[r0*8+0], a[r0*8+1], a[r0*8+2] = x, y, 1
		a[r0*8+6], a[r0*8+7] = -x*u, -y*u
		b[r0] = u
		a[r1*8+3], a[r1*8+4], a[r1*8+5] = x, y, 1
		a[r1*8+6], a[r1*8+7] = -x*v, -y*v
		b[r1] = v
	}
	hv, err := solve8(a, b)
	if err != nil {
		return homography{}, fmt.Errorf("alignment: solve homography: %w", err)
	}
	return homography{hv[0], hv[1], hv[2], hv[3], hv[4], hv[5], hv[6], hv[7], 1}, nil
}

// validateQuad rejects duplicate or zero/near-zero area corner sets (which
// includes collinear corners). Corners are expected in TL, TR, BR, BL order.
func validateQuad(q [4]Point) error {
	if math.Abs(signedArea(q)) < 1e-6 {
		return errors.New("degenerate quad (zero or near-zero area)")
	}
	for i := 0; i < 4; i++ {
		for j := i + 1; j < 4; j++ {
			if q[i] == q[j] {
				return fmt.Errorf("duplicate corners %d and %d", i, j)
			}
		}
	}
	return nil
}

// signedArea returns the shoelace area of the quad; a negative value means
// the corners are crossed (self-intersecting) rather than a simple polygon.
func signedArea(q [4]Point) float64 {
	sum := 0.0
	for i := range q {
		j := (i + 1) % len(q)
		sum += q[i].X*q[j].Y - q[j].X*q[i].Y
	}
	return sum / 2
}

// solve8 solves an 8x8 linear system a x = b with partial pivoting. It
// returns an error when the system is singular or numerically
// ill-conditioned: a tiny pivot means the quad does not determine a stable
// homography.
func solve8(a, b []float64) ([]float64, error) {
	const tiny = 1e-12
	x := make([]float64, 8)
	for col := 0; col < 8; col++ {
		pivot := col
		best := math.Abs(a[col*8+col])
		for row := col + 1; row < 8; row++ {
			if v := math.Abs(a[row*8+col]); v > best {
				best, pivot = v, row
			}
		}
		if best < tiny {
			return nil, errors.New("singular or ill-conditioned system")
		}
		if pivot != col {
			for j := 0; j < 8; j++ {
				a[col*8+j], a[pivot*8+j] = a[pivot*8+j], a[col*8+j]
			}
			b[col], b[pivot] = b[pivot], b[col]
		}
		piv := a[col*8+col]
		for row := col + 1; row < 8; row++ {
			f := a[row*8+col] / piv
			if f == 0 {
				continue
			}
			for j := col; j < 8; j++ {
				a[row*8+j] -= f * a[col*8+j]
			}
			b[row] -= f * b[col]
		}
	}
	for row := 7; row >= 0; row-- {
		sum := b[row]
		for j := row + 1; j < 8; j++ {
			sum -= a[row*8+j] * x[j]
		}
		x[row] = sum / a[row*8+row]
	}
	return x, nil
}
