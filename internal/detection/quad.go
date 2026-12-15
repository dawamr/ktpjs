package detection

import "math"

// Point is a text-quad corner in image coordinates (pixel centers, float).
type Point struct{ X, Y float64 }

// Quad is a four-corner text-line polygon ordered TL, TR, BR, BL. Ordering
// is the clock-wise hull from the top-left corner, which both the DB polygon
// fit and the crop rectification assume.
type Quad [4]Point

// QuadOrder returns the corners reordered TL, TR, BR, BL using the standard
// DB extreme-point rule: TL minimizes x+y, BR maximizes x+y, TR maximizes
// x-y, BL minimizes x-y. The rule is stable under corner shuffling and
// degrades gracefully on a rotated square.
func QuadOrder(p [4]Point) Quad {
	tl, br, tr, bl := p[0], p[0], p[0], p[0]
	for _, q := range p[1:] {
		if q.X+q.Y < tl.X+tl.Y {
			tl = q
		}
		if q.X+q.Y > br.X+br.Y {
			br = q
		}
		if q.X-q.Y > tr.X-tr.Y {
			tr = q
		}
		if q.X-q.Y < bl.X-bl.Y {
			bl = q
		}
	}
	return Quad{tl, tr, br, bl}
}

// Area returns the shoelace area of the quad in its stored corner order. A
// self-crossing (bowtie) ordering yields zero: callers that need a geometric
// area order the corners with QuadOrder first.
func (q Quad) Area() float64 {
	sum := 0.0
	for i := range q {
		j := (i + 1) % len(q)
		sum += q[i].X*q[j].Y - q[j].X*q[i].Y
	}
	return math.Abs(sum) / 2
}

// edge returns the vector and length of edge i (corner i to corner i+1).
func (q Quad) edge(i int) (dx, dy, length float64) {
	j := (i + 1) % len(q)
	dx = q[j].X - q[i].X
	dy = q[j].Y - q[i].Y
	return dx, dy, math.Hypot(dx, dy)
}

// Bounds returns the axis-aligned bounding box of the quad, rounded to whole
// pixels and clamped to a width x height frame. A quad fully outside the frame
// clips to an empty box (X1 <= X0 or Y1 <= Y0).
func (q Quad) Bounds(width, height int) Box {
	minX, minY := q[0].X, q[0].Y
	maxX, maxY := q[0].X, q[0].Y
	for _, p := range q[1:] {
		minX = math.Min(minX, p.X)
		minY = math.Min(minY, p.Y)
		maxX = math.Max(maxX, p.X)
		maxY = math.Max(maxY, p.Y)
	}
	return Box{
		X0: clampInt(int(math.Round(minX)), 0, width),
		Y0: clampInt(int(math.Round(minY)), 0, height),
		X1: clampInt(int(math.Round(maxX)), 0, width),
		Y1: clampInt(int(math.Round(maxY)), 0, height),
	}
}

// Contains reports whether (x, y) lies inside the quad, using the sign of the
// cross product against each edge in corner order. The result is only
// meaningful for an ordered (non self-crossing) quad.
func (q Quad) Contains(x, y float64) bool {
	neg, pos := false, false
	for i := range q {
		j := (i + 1) % len(q)
		cross := (q[j].X-q[i].X)*(y-q[i].Y) - (q[j].Y-q[i].Y)*(x-q[i].X)
		if cross < 0 {
			neg = true
		}
		if cross > 0 {
			pos = true
		}
	}
	return !neg || !pos
}

// Valid reports whether the quad is a usable text polygon: non-zero area and
// every edge at least minSide long. Collinear or duplicate-corner inputs
// (zero area) are rejected.
func (q Quad) Valid(minSide float64) bool {
	if q.Area() <= 0 {
		return false
	}
	for i := range q {
		if _, _, l := q.edge(i); l < minSide {
			return false
		}
	}
	return true
}
