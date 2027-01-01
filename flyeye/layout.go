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
	marks   []mark  // what stands on the edge, in her order
	eggs    []vec3  // her clutch, scattered through the body of the folder
}

// markNamed finds an entry of this folder's ring by the name flyshell uses
// for it, which is how her attention is turned into a direction to look.
func (d *disc) markNamed(name string) (mark, bool) {
	if name == "" {
		return mark{}, false
	}
	for _, m := range d.marks {
		if m.name == name {
			return m, true
		}
	}
	return mark{}, false
}

// scene is the whole drawing, built once and kept until a setting changes.
type scene struct {
	discs  []*disc
	drops  [][2]vec3        // the vertical lines, parent triangle to child triangle
	byPath map[string]*disc // where she says she is, to where that is drawn
}

// allMarks is every mark in the scene, for the few callers that want one
// flat list rather than to walk the discs.
func (s *scene) allMarks() []mark {
	var out []mark
	for _, d := range s.discs {
		out = append(out, d.marks...)
	}
	return out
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
	tri       float32 // size of a subfolder's triangle, which the line meets
	gap       float32 // where the line stops above the ".." it arrives at
}

func lookOf(c config) look {
	lk := look{
		minRadius: float32(c.MinRadius),
		perElem:   float32(c.PerElem),
		pad:       float32(c.Pad),
		jitter:    float32(c.Jitter),
		lift:      float32(c.Lift),
		step:      float32(c.Step),
		tri:       float32(c.Tri),
		gap:       float32(c.Gap),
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
// laid is what she has deposited since flyeye started watching, by place; it
// is added to what the walk already found on disk.
func buildScene(t *tree, c config, laid map[string]int) *scene {
	lk := lookOf(c)
	s := &scene{byPath: map[string]*disc{}}
	if t == nil || t.root == nil {
		return s
	}
	for _, d := range arrange(dirsOf(t.root), vec3{0, 0, 0}, lk) {
		s.discs = append(s.discs, d)
		s.byPath[d.n.path] = d
	}
	// the top level shares one plane; everything below descends from there
	for _, d := range append([]*disc(nil), s.discs...) {
		s.hang(d, lk)
	}
	for _, d := range s.discs {
		spots := eggSpots(d.n.path, d.n.eggs+laid[d.n.path], d.radius)
		for i := range spots { // the offsets are about the folder's middle
			spots[i] = d.centre.add(spots[i])
		}
		d.eggs = spots
	}
	return s
}

// eggSpots scatters a clutch through the body of its folder: a random
// direction and a random distance under the radius, so they sit all around
// the middle in three dimensions rather than on the plane.
//
// Each position comes from the folder's path and the egg's number, so it is
// the same every run. That matters more than it looks: eggs are uploaded as
// fixed geometry, and anything re-randomised would jump every time the
// drawing is rebuilt.
func eggSpots(path string, n int, radius float32) []vec3 {
	if n <= 0 {
		return nil
	}
	out := make([]vec3, 0, n)
	for i := 0; i < n; i++ {
		h := fnv.New64a()
		h.Write([]byte(path))
		h.Write([]byte{byte(i), byte(i >> 8), byte(i >> 16)})
		v := h.Sum64()

		const span = 1 << 21
		u := func(shift uint) float64 {
			return float64((v>>shift)&(span-1)) / float64(span)
		}
		// a direction spread evenly over the sphere, not bunched at the poles
		cosT := 2*u(0) - 1
		sinT := math.Sqrt(1 - cosT*cosT)
		phi := 2 * math.Pi * u(21)
		dist := float64(radius) * u(42)

		out = append(out, vec3{
			x: float32(dist * sinT * math.Cos(phi)),
			y: float32(dist * cosT),
			z: float32(dist * sinT * math.Sin(phi)),
		})
	}
	return out
}

// hang places a disc's ring, then a disc under every subfolder in it.
func (s *scene) hang(d *disc, lk look) {
	d.marks = ringMarks(d, lk)

	for _, m := range d.marks {
		if m.kind != markDir {
			continue
		}
		// straight down from the triangle, to the same place on the plane
		// of the new disc
		level := len(s.discs)
		y := -lk.step * float32(level)

		// It must sit below the folder it hangs from, and far enough below
		// that its own ring clears that folder's circle: the ring stands
		// "lift" above its own plane, so a lift larger than a step would
		// otherwise put the new folder's ring above the old folder's circle
		// and leave no downward line to draw at all.
		need := lk.step
		if min := lk.lift + lk.step*0.25; min > need {
			need = min
		}
		if top := d.centre.y - need; y > top {
			y = top
		}
		contact := vec3{m.at.x, y + lk.lift, m.at.z}

		// The line joins what can be seen, not the middles of two triangles:
		// it leaves the parent where it meets that circle, and stops short
		// of the folder below rather than running into it.
		//
		// How short is a matter of taste, so it is a setting. Stopping at
		// the triangle's point is not enough: the name sits above the point,
		// and the line would come down straight through the "..".
		from := vec3{m.at.x, d.centre.y, m.at.z}
		to := contact.add(vec3{0, lk.gap, 0})

		// A gap wider than the room between the two folders would turn the
		// line upside down. That is a real possibility, since clearing the
		// name needs about 1.9 and the room is only step minus lift: keep at
		// least a fifth of the way down visible whatever is asked for.
		if lo := from.y - (from.y-contact.y)*0.2; to.y > lo {
			to.y = lo
		}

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
		s.byPath[child.n.path] = child
		s.drops = append(s.drops, [2]vec3{from, to})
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

// nameGap is how far above a mark its name sits: clear of the shape standing
// there, plus a little air. Every mark on a ring is now the same size, so
// there is one answer.
func nameGap(m mark, c *config) float32 {
	return float32(c.Tri/2 + c.FileText*0.7)
}

// ---- the fly at the controls ----

// perchFor works out where the camera belongs when she is driving: standing
// at the middle of the folder she is in, level with the things on its edge,
// turned toward whichever of them she is attending to.
//
// ok is false when she is somewhere that is not drawn, which in practice
// means the nest root itself: there is no disc for it, and the camera should
// stay up above the whole tree looking down.
func perchFor(s *scene, place, facing string, lift float32) (eye, target vec3, ok bool) {
	d := s.byPath[place]
	if d == nil {
		return eye, target, false
	}
	// the centre of the circle, raised to the height of its ring, so that
	// looking at an entry is exactly level and Y stays up
	eye = vec3{d.centre.x, d.centre.y + lift, d.centre.z}

	if m, found := d.markNamed(facing); found {
		return eye, m.at, true
	}
	if len(d.marks) > 0 {
		return eye, d.marks[0].at, true // not pointed at anything yet
	}
	// an empty folder has nothing to face: look outward, away from the way back
	a := float64(d.inward) + math.Pi
	if d.parent == nil {
		a = 0
	}
	return eye, vec3{
		eye.x + d.radius*float32(math.Cos(a)),
		eye.y,
		eye.z + d.radius*float32(math.Sin(a)),
	}, true
}
