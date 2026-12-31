// Where the folders sit.
//
// Siblings share out the XZ plane on a grid, then each is nudged off its cell
// centre so the field reads as grown rather than ruled. The nudge is derived
// from the folder's own path, so it is the same every run: flying away and
// back finds the place unchanged, and adding a folder moves no other folder.
package main

import (
	"hash/fnv"
	"math"
	"sort"
)

type placed struct {
	n      *node
	centre vec3
	radius float32
}

// look is everything about the arrangement that is a matter of taste.
type look struct {
	minRadius float32 // an empty folder is still a folder, and must be visible
	perElem   float32 // added per thing the folder holds
	pad       float32 // cell slack around the largest circle, as a fraction
	jitter    float32 // how much of the spare room a folder may wander into
	byArea    float32 // 1 = count sets the area, 0 = count sets the radius
}

// radius of a folder: by default proportional to how much it holds, which is
// what was asked for, with a floor so nothing disappears.
func (lk look) radiusOf(n *node) float32 {
	c := float32(len(n.children))
	if lk.byArea > 0 {
		c = float32(math.Sqrt(float64(c)))
	}
	return lk.minRadius + lk.perElem*c
}

// jitterOf turns a path into two stable offsets in [-1, 1].
func jitterOf(path string) (float32, float32) {
	h := fnv.New64a()
	h.Write([]byte(path))
	v := h.Sum64()
	x := float32(int32(uint32(v)))/float32(math.MaxInt32) - 0
	z := float32(int32(uint32(v>>32)))/float32(math.MaxInt32) - 0
	return x, z
}

// arrange lays a set of sibling folders flat on the XZ plane around centre.
//
// Each circle is kept inside its own cell by at least its own radius, which
// is what stops two of them from ever crossing: neighbouring cells are a
// cell apart, and each circle gives up its radius from that distance at
// worst, so the closest two can come is touching.
func arrange(sibs []*node, centre vec3, lk look) []placed {
	if len(sibs) == 0 {
		return nil
	}
	// a stable order, so the grid does not depend on how the tree was read
	order := append([]*node(nil), sibs...)
	sort.Slice(order, func(i, j int) bool { return order[i].name < order[j].name })

	var maxR float32
	radii := make([]float32, len(order))
	for i, n := range order {
		radii[i] = lk.radiusOf(n)
		if radii[i] > maxR {
			maxR = radii[i]
		}
	}

	cols := int(math.Ceil(math.Sqrt(float64(len(order)))))
	rows := (len(order) + cols - 1) / cols
	cell := 2 * maxR * (1 + lk.pad)

	out := make([]placed, 0, len(order))
	for i, n := range order {
		col, row := i%cols, i/cols
		cx := centre.x - float32(cols-1)*cell/2 + float32(col)*cell
		cz := centre.z - float32(rows-1)*cell/2 + float32(row)*cell

		// the room this circle has to wander without leaving its cell
		slack := cell/2 - radii[i]
		if slack < 0 {
			slack = 0
		}
		jx, jz := jitterOf(n.path)
		cx += jx * slack * lk.jitter
		cz += jz * slack * lk.jitter

		out = append(out, placed{n: n, centre: vec3{cx, centre.y, cz}, radius: radii[i]})
	}
	return out
}

// extent is the half-width of everything placed, for framing the camera on it.
func extent(ps []placed) float32 {
	var e float32
	for _, p := range ps {
		for _, d := range []float32{
			abs(p.centre.x) + p.radius,
			abs(p.centre.z) + p.radius,
		} {
			if d > e {
				e = d
			}
		}
	}
	if e == 0 {
		e = 10
	}
	return e
}

func abs(f float32) float32 {
	if f < 0 {
		return -f
	}
	return f
}

// dirsOf is the folders directly inside a node, which is what a level is.
func dirsOf(n *node) []*node {
	if n == nil {
		return nil
	}
	var out []*node
	for _, c := range n.children {
		if c.dir {
			out = append(out, c)
		}
	}
	return out
}

// lookOf is the arrangement the current settings ask for.
func lookOf(c config) look {
	lk := look{
		minRadius: float32(c.MinRadius),
		perElem:   float32(c.PerElem),
		pad:       float32(c.Pad),
		jitter:    float32(c.Jitter),
	}
	if c.Area {
		lk.byArea = 1
	}
	return lk
}

// ---- what a folder holds, arranged on its edge ----

// mark is one thing inside a folder, standing on that folder's circumference.
type mark struct {
	n  *node
	at vec3
}

// ringOf shares a folder's contents evenly round its edge and lifts them
// clear of the plane.
//
// The order is the order of n.children, which tree.go sorted by name: the
// same sort flyshell's look() uses, so this ring runs the way hers does.
// It starts at +X, where the circle itself starts, so a mark sits on the
// line rather than beside it.
func ringOf(p placed, lift float32) []mark {
	kids := p.n.children
	if len(kids) == 0 {
		return nil
	}
	out := make([]mark, 0, len(kids))
	for i, k := range kids {
		a := 2 * math.Pi * float64(i) / float64(len(kids))
		out = append(out, mark{n: k, at: vec3{
			x: p.centre.x + p.radius*float32(math.Cos(a)),
			y: p.centre.y + lift,
			z: p.centre.z + p.radius*float32(math.Sin(a)),
		}})
	}
	return out
}

// nameGap is how far above a mark its name sits: clear of whatever shape
// stands there, plus a little air.
func nameGap(m mark, c *config) float32 {
	size := c.Cube
	if m.n.dir {
		size = c.Tri
	}
	return float32(size/2 + c.FileText*0.7)
}
