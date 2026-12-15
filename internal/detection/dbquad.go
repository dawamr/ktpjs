package detection

import (
	"fmt"
	"math"
	"sort"

	"ktp-ocr/internal/pipeline"
)

// BoxesQuads is Boxes plus a fitted quad per accepted component. Components are
// labeled once; each is filtered and unclipped with exactly the Boxes rules, so
// the returned bounds stay byte-identical to Boxes and quads[i] always
// describes bounds[i]. Boxes' fail-closed behavior carries over unchanged.
func BoxesQuads(prob pipeline.Tensor, width, height int, p DBParams) ([]Quad, []Box, error) {
	if len(prob.Shape) != 4 || prob.Shape[0] != 1 || prob.Shape[1] != 1 {
		return nil, nil, fmt.Errorf("detection: prob shape %v, want [1,1,H,W]", prob.Shape)
	}
	ph, pw := prob.Shape[2], prob.Shape[3]
	if ph <= 0 || pw <= 0 {
		return nil, nil, fmt.Errorf("detection: prob dims %dx%d must be positive", pw, ph)
	}
	if width <= 0 || height <= 0 {
		return nil, nil, fmt.Errorf("detection: image dims %dx%d must be positive", width, height)
	}
	if p.MaxBoxes <= 0 {
		return nil, nil, fmt.Errorf("detection: MaxBoxes %d must be positive", p.MaxBoxes)
	}
	if err := prob.Validate(); err != nil {
		return nil, nil, fmt.Errorf("detection: prob tensor invalid: %w", err)
	}
	mask := make([]uint8, ph*pw)
	for i, v := range prob.Data {
		f := float64(v)
		if math.IsNaN(f) || math.IsInf(f, 0) {
			return nil, nil, fmt.Errorf("detection: prob data non-finite at index %d", i)
		}
		if f >= p.Thresh {
			mask[i] = 1
		}
	}
	comps := labelComponents(prob, mask, ph, pw, p.MaxBoxes, true)

	sx := float64(width) / float64(pw)
	sy := float64(height) / float64(ph)
	type accepted struct {
		q Quad
		b Box
	}
	out := make([]accepted, 0, len(comps))
	for _, c := range comps {
		score := c.sum / float64(c.pixels)
		if score < p.BoxThresh {
			continue
		}
		bx0 := float64(c.x0) * sx
		by0 := float64(c.y0) * sy
		bx1 := float64(c.x1) * sx
		by1 := float64(c.y1) * sy
		w := bx1 - bx0
		h := by1 - by0
		if int(math.Round(math.Min(w, h))) < p.MinSize {
			continue
		}
		perimeter := 2 * (w + h)
		if perimeter <= 0 {
			continue
		}
		delta := p.UnclipRatio * (w * h) / perimeter
		b := Box{
			X0: clampInt(int(math.Round(bx0-delta)), 0, width),
			Y0: clampInt(int(math.Round(by0-delta)), 0, height),
			X1: clampInt(int(math.Round(bx1+delta)), 0, width),
			Y1: clampInt(int(math.Round(by1+delta)), 0, height),
		}
		if b.X1-b.X0 < 1 || b.Y1-b.Y0 < 1 {
			continue
		}
		out = append(out, accepted{q: fitQuad(c.idx, pw, sx, sy, p.UnclipRatio, b), b: b})
	}
	if len(out) == 0 {
		return nil, nil, ErrNoTextBoxes
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].b.Y0 != out[j].b.Y0 {
			return out[i].b.Y0 < out[j].b.Y0
		}
		return out[i].b.X0 < out[j].b.X0
	})
	quads := make([]Quad, len(out))
	boxes := make([]Box, len(out))
	for i, a := range out {
		quads[i], boxes[i] = a.q, a.b
	}
	return quads, boxes, nil
}

// fitQuad fits the TL,TR,BR,BL quad of one component given its prob-map pixel
// indices: principal line direction from the covariance, extent along that
// direction, then the same isotropic unclip delta Boxes applies. If the fit
// cannot form a valid polygon (too few pixels, collinear), it falls back to the
// component's axis-aligned bounds so the recognizer still gets a crop.
func fitQuad(idx []int, pw int, sx, sy, unclipRatio float64, bounds Box) Quad {
	if len(idx) == 0 {
		return axisQuad(bounds)
	}
	pts := make([]Point, len(idx))
	cx, cy := 0.0, 0.0
	for i, raw := range idx {
		y, x := raw/pw, raw%pw
		fx := (float64(x) + 0.5) * sx
		fy := (float64(y) + 0.5) * sy
		pts[i] = Point{X: fx, Y: fy}
		cx += fx
		cy += fy
	}
	n := float64(len(pts))
	cx /= n
	cy /= n
	var sxx, sxy, syy float64
	for _, pt := range pts {
		dx, dy := pt.X-cx, pt.Y-cy
		sxx += dx * dx
		sxy += dx * dy
		syy += dy * dy
	}
	// Principal axis of the 2x2 covariance: the dominant eigenvector's angle.
	// Text lines are wider than tall, so the dominant axis is the line
	// direction. Keep it pointing right so corners stay left-to-right.
	theta := 0.5 * math.Atan2(2*sxy, sxx-syy)
	ux, uy := math.Cos(theta), math.Sin(theta)
	if ux < 0 {
		ux, uy = -ux, -uy
	}
	minU, maxU, minV, maxV := math.Inf(1), math.Inf(-1), math.Inf(1), math.Inf(-1)
	for _, pt := range pts {
		dx, dy := pt.X-cx, pt.Y-cy
		u := dx*ux + dy*uy
		v := -dx*uy + dy*ux
		minU, maxU = math.Min(minU, u), math.Max(maxU, u)
		minV, maxV = math.Min(minV, v), math.Max(maxV, v)
	}
	area := (maxU - minU) * (maxV - minV)
	perimeter := 2 * ((maxU - minU) + (maxV - minV))
	delta := 0.0
	if perimeter > 0 {
		delta = unclipRatio * area / perimeter
	}
	halfW := (maxU-minU)/2 + delta
	halfH := (maxV-minV)/2 + delta
	midU := (minU + maxU) / 2
	midV := (minV + maxV) / 2
	corner := func(u, v float64) Point {
		return Point{
			X: cx + midU*ux - midV*uy + u*ux - v*uy,
			Y: cy + midU*uy + midV*ux + u*uy + v*ux,
		}
	}
	q := QuadOrder([4]Point{
		corner(-halfW, -halfH), corner(halfW, -halfH),
		corner(halfW, halfH), corner(-halfW, halfH),
	})
	if !q.Valid(0.5) || q.Area() == 0 {
		return axisQuad(bounds)
	}
	return q
}

// axisQuad returns the component's axis-aligned bounds as a TL,TR,BR,BL quad.
// It is the fallback when the principal-axis fit degenerates (a round blob has
// no line direction), so the crop path never fails on a box Boxes accepted.
func axisQuad(b Box) Quad {
	return Quad{
		{X: float64(b.X0), Y: float64(b.Y0)},
		{X: float64(b.X1), Y: float64(b.Y0)},
		{X: float64(b.X1), Y: float64(b.Y1)},
		{X: float64(b.X0), Y: float64(b.Y1)},
	}
}
