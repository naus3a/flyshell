// Where everything sits.
//
// A folder is a disc: a circle lying flat on the XZ plane with its contents
// standing on the edge. Every subfolder on that edge hangs a line straight
// down to a disc of its own, which is placed so that the line lands on its
// near side and the disc reaches away from its parent. Seen from above the
// tree opens outward; seen from the side it descends.
//
// Nothing is tested for overlap. It cannot overlap, because every disc is
// given a level below the one placed before it, so no two discs share a
// plane at all.
package main

import (
	"hash/fnv"
	"math"
	"sort"
)

type markKind int

const (
	markFile markKind = iota // a cube
	markDir                  // a triangle pointing down, with a disc below it
	markUp                   // a triangle pointing up: ".."
)

// mark is one entry in a folder's ring, standing on the circumference.
type mark struct {
	n     *node
	name  string
	at    vec3
	angle float32 // where on the edge, so a child can be hung from it
	kind  markKind
}

// disc is one folder.
type disc struct {
	n       *node
	centre  vec3
	radius  float32
	parent  *disc
	contact vec3    // where the line from the parent lands, and ".." stands
	inward  float32 // the angle, from this centre, back toward the parent
	level   int     // how many discs were placed before this one
}

// scene is the whole drawing, built once and kept until a setting changes.
type scene struct {
	discs []*disc
	marks []mark
	drops [][2]vec3 // the vertical lines, parent triangle to child triangle
}

// look is everything about the arrangement that is a matter of taste.
type look struct {
	minRadius float32 // an empty folder is still a folder, and must be visible
	perElem   float32 // added per thing the folder holds
	pad       float32 // cell slack around the largest circle, as a fraction
	jitter    float32 // how much of the spare room a folder may wander into
	byArea    float32 // 1 = count sets the area, 0 = count sets the radius
	lift      float32 // how far the ring stands above its circle
	step      float32 // how far each disc drops below the one before it
}

func lookOf(c config) look {
	lk := look{
		minRadius: float32(c.MinRadius),
		perElem:   float32(c.PerElem),
		pad:       float32(c.Pad),
		jitter:    float32(c.Jitter),
		lift:      float32(c.Lift),
		step:      float32(c.Step),
	}
	if c.Area {
		lk.byArea = 1
	}
	return lk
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
	x := float32(int32(uint32(v))) / float32(math.MaxInt32)
	z := float32(int32(uint32(v>>32))) / float32(math.MaxInt32)
	return x, z
}

// arrange lays the top level out on a grid. Only the top level needs one:
// everything below it is placed by the line it hangs from.
//
// Each circle is kept inside its own cell by at least its own radius, which
// is what stops two of them from ever crossing: neighbouring cells are a
// cell apart, and each circle gives up its radius from that distance at
// worst, so the closest two can come is touching.
func arrange(sibs []*node, centre vec3, lk look) []*disc {
	if len(sibs) == 0 {
		return nil
	}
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

	out := make([]*disc, 0, len(order))
	for i, n := range order {
		col, row := i%cols, i/cols
		cx := centre.x - float32(cols-1)*cell/2 + float32(col)*cell
		cz := centre.z - float32(rows-1)*cell/2 + float32(row)*cell

		slack := cell/2 - radii[i]
		if slack < 0 {
			slack = 0
		}
		jx, jz := jitterOf(n.path)
		cx += jx * slack * lk.jitter
		cz += jz * slack * lk.jitter

		out = append(out, &disc{n: n, centre: vec3{cx, centre.y, cz}, radius: radii[i]})
	}
	return out
}

// ringMarks shares a folder's contents out around its edge.
//
// The order is her order: the children as tree.go sorted them, which is the
// same sort flyshell's look() uses, with ".." among them exactly when she
// would have one, which is everywhere but the root. ".." is pinned to the
// point the line from above lands on, so the way back out is the point
// nearest the folder it leads to.
func ringMarks(d *disc, lk look) []mark {
	kids := d.n.children
	total := len(kids)
	up := d.parent != nil
	if up {
		total++
	}
	if total == 0 {
		return nil
	}

	out := make([]mark, 0, total)
	var start float64
	first := 0
	if up {
		start = float64(d.inward)
		first = 1
		out = append(out, mark{
			n: d.parent.n, name: "..", at: d.contact,
			angle: d.inward, kind: markUp,
		})
	}
	for i, k := range kids {
		a := start + 2*math.Pi*float64(first+i)/float64(total)
		kind := markFile
		if k.dir {
			kind = markDir
		}
		out = append(out, mark{
			n: k, name: k.name, kind: kind, angle: float32(a),
			at: vec3{
				x: d.centre.x + d.radius*float32(math.Cos(a)),
				y: d.centre.y + lk.lift,
				z: d.centre.z + d.radius*float32(math.Sin(a)),
			},
		})
	}
	return out
}

// buildScene walks the whole tree and places every folder in it.
//
// The descent is depth first, so a folder and everything under it stay near
// each other in Y and a chain can be followed down by eye.
func buildScene(t *tree, c config) *scene {
	lk := lookOf(c)
	s := &scene{}
	if t == nil || t.root == nil {
		return s
	}
	for _, d := range arrange(dirsOf(t.root), vec3{0, 0, 0}, lk) {
		s.discs = append(s.discs, d)
	}
	// the top level shares one plane; everything below descends from there
	for _, d := range append([]*disc(nil), s.discs...) {
		s.hang(d, lk)
	}
	return s
}

// hang places a disc's ring, then a disc under every subfolder in it.
func (s *scene) hang(d *disc, lk look) {
	ms := ringMarks(d, lk)
	s.marks = append(s.marks, ms...)

	for _, m := range ms {
		if m.kind != markDir {
			continue
		}
		// straight down from the triangle, to the same place on the plane
		// of the new disc
		level := len(s.discs)
		y := -lk.step * float32(level)
		if y > d.centre.y-lk.step { // never above the folder it hangs from
			y = d.centre.y - lk.step
		}
		contact := vec3{m.at.x, y + lk.lift, m.at.z}

		// and the new disc reaches away from its parent, so that seen from
		// above the tree opens outward
		r := lk.radiusOf(m.n)
		out := vec3{float32(math.Cos(float64(m.angle))), 0, float32(math.Sin(float64(m.angle)))}
		child := &disc{
			n:       m.n,
			centre:  vec3{contact.x + out.x*r, y, contact.z + out.z*r},
			radius:  r,
			parent:  d,
			contact: contact,
			inward:  m.angle + math.Pi, // from the new centre, back toward the line
			level:   level,
		}
		s.discs = append(s.discs, child)
		s.drops = append(s.drops, [2]vec3{m.at, contact})
		s.hang(child, lk)
	}
}

// extent is the half-width of the top level, for framing the camera on it.
func extent(ds []*disc) float32 {
	var e float32
	for _, d := range ds {
		if d.parent != nil {
			continue
		}
		for _, v := range []float32{abs(d.centre.x) + d.radius, abs(d.centre.z) + d.radius} {
			if v > e {
				e = v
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

// nameGap is how far above a mark its name sits: clear of whatever shape
// stands there, plus a little air.
func nameGap(m mark, c *config) float32 {
	size := c.Cube
	if m.kind != markFile {
		size = c.Tri
	}
	return float32(size/2 + c.FileText*0.7)
}
