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
	eggs    []egg   // her clutch, each on its own slow orbit of the centre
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
		// the orbits are held about the folder's middle; the centre is
		// added when they are placed for a given moment
		d.eggs = eggSpots(d.n.path, d.n.eggs+laid[d.n.path], d.radius,
			float32(c.OrbitSlow), float32(c.OrbitFast))
	}
	return s
}

// egg is one of her clutch, turning slowly about the middle of its folder.
//
// u and v are a right-angled pair spanning the plane of the orbit, u pointing
// at where the egg starts. A position on its own cannot fix a plane, since
// every plane through it is a candidate, so the second axis is drawn from the
// same per-egg seed as the first.
type egg struct {
	u, v   vec3    // the plane of the orbit; u is where it starts
	radius float32 // how far out it runs
	rate   float32 // turns a second, signed, so the clutch does not wheel as one
}

// at gives the egg's offset from the middle of its folder at a moment.
func (e egg) at(t float64) vec3 {
	a := 2 * math.Pi * float64(e.rate) * t
	c, s := float32(math.Cos(a)), float32(math.Sin(a))
	return e.u.scale(e.radius * c).add(e.v.scale(e.radius * s))
}

// eggSpots scatters a clutch through the body of its folder and sets each one
// turning. A random direction on the sphere and a random distance inside the
// radius put the egg somewhere in the volume rather than on a shell; that
// distance becomes the radius it orbits at, so nothing moves from where it
// used to sit, it only starts moving.
//
// Everything comes from a hash of the path and the egg's number, so a clutch
// falls the same way and turns at the same rates every run. That matters more
// than it looks: eggs are uploaded as fragments of her memory, and a clutch
// that rearranged itself between runs would undo the idea.
func eggSpots(path string, n int, radius, slow, fast float32) []egg {
	if n <= 0 {
		return nil
	}
	if fast < slow {
		slow, fast = fast, slow
	}
	out := make([]egg, 0, n)
	for i := 0; i < n; i++ {
		v := eggHash(path, i, 0)
		w := eggHash(path, i, 1)

		const span = 1 << 21
		u := func(h uint64, shift uint) float64 {
			return float64((h>>shift)&(span-1)) / float64(span)
		}
		// a direction spread evenly over the sphere, not bunched at the poles
		dir := onSphere(u(v, 0), u(v, 21))
		dist := radius * float32(u(v, 42))

		// a second direction from the same seed, squared off against the
		// first, gives the plane the egg turns in
		plane := onSphere(u(w, 0), u(w, 21))
		side := square(dir, plane)

		rate := slow + (fast-slow)*float32(u(w, 42))
		if v>>63 == 1 {
			rate = -rate // half of them the other way round
		}
		out = append(out, egg{u: dir, v: side, radius: dist, rate: rate})
	}
	return out
}

func eggHash(path string, i int, salt byte) uint64 {
	h := fnv.New64a()
	h.Write([]byte(path))
	h.Write([]byte{byte(i), byte(i >> 8), byte(i >> 16), salt})
	return h.Sum64()
}

// onSphere turns two numbers in [0,1) into a unit vector spread evenly over
// the sphere. Taking the height uniformly is what keeps it off the poles.
func onSphere(a, b float64) vec3 {
	cosT := 2*a - 1
	sinT := math.Sqrt(1 - cosT*cosT)
	phi := 2 * math.Pi * b
	return vec3{
		x: float32(sinT * math.Cos(phi)),
		y: float32(cosT),
		z: float32(sinT * math.Sin(phi)),
	}
}

// square returns a unit vector at a right angle to a, taken from the part of
// b that does not lie along it. Should b happen to lie along a, leaving
// nothing to take, any perpendicular will do.
func square(a, b vec3) vec3 {
	c := b.add(a.scale(-b.dot(a)))
	if c.dot(c) < 1e-8 {
		c = a.cross(vec3{0, 1, 0})
		if c.dot(c) < 1e-8 {
			c = a.cross(vec3{1, 0, 0})
		}
	}
	return c.norm()
}

// dirsOf picks out the folders among a node's children. Files live on the
// ring of the folder that holds them; only folders get a circle of their own.
func dirsOf(n *node) []*node {
	if n == nil {
		return nil
	}
	out := make([]*node, 0, len(n.children))
	for _, k := range n.children {
		if k.dir {
			out = append(out, k)
		}
	}
	return out
}

// hang places everything below one folder, and everything below that.
//
// Each child drops from the triangle that stands for it on the parent's ring.
// The line falls from the parent's circle, and the child's circle is pushed
// out along the same bearing, so that seen from above the tree opens outward
// instead of folding back over itself.
//
// Depth is by placement order, not by how deep in the tree a folder sits:
// every circle goes a step below the last one placed, so no two can share a
// plane and there is no need to test circles against one another.
func (s *scene) hang(d *disc, lk look) {
	d.marks = ringMarks(d, lk)
	for _, m := range d.marks {
		if m.kind != markDir || m.n == nil {
			continue
		}
		// the bearing the mark stands on, carried outward from the centre
		out := vec3{
			x: float32(math.Cos(float64(m.angle))),
			z: float32(math.Sin(float64(m.angle))),
		}

		// a step below everything placed so far, and in any case clear of
		// the parent by more than the ring stands above its own circle, or
		// the child's ring would rise through the parent's floor
		need := lk.step
		if min := lk.lift + lk.step*0.25; min > need {
			need = min
		}
		y := -lk.step * float32(len(s.discs))
		if top := d.centre.y - need; y > top {
			y = top
		}

		// the line lands on the child's ring, at the point of its circle
		// nearest the folder it came from
		r := lk.radiusOf(m.n)
		contact := vec3{m.at.x, y + lk.lift, m.at.z}
		centre := vec3{m.at.x, y, m.at.z}.add(out.scale(r))

		k := &disc{
			n:       m.n,
			centre:  centre,
			radius:  r,
			parent:  d,
			contact: contact,
			inward:  m.angle + math.Pi, // from the new centre, back up the line
			level:   len(s.discs),
		}
		s.discs = append(s.discs, k)
		s.byPath[k.n.path] = k

		// the line leaves the parent's circle, not the triangle above it,
		// and stops short of the ".." it arrives at so the text has room
		from := vec3{m.at.x, d.centre.y, m.at.z}
		to := contact.add(vec3{0, lk.gap, 0})
		if lo := from.y - (from.y-contact.y)*0.2; to.y > lo {
			to.y = lo // a fifth of the drop stays visible whatever the gap
		}
		s.drops = append(s.drops, [2]vec3{from, to})

		s.hang(k, lk)
	}
}

// extent is half the width of what has been placed, from the middle out to
// the furthest edge on either axis. The opening camera is framed from it, so
// it has to cover the circles themselves and not only their middles.
func extent(ds []*disc) float32 {
	var e float32
	for _, d := range ds {
		for _, v := range [...]float32{
			abs(d.centre.x) + d.radius,
			abs(d.centre.z) + d.radius,
		} {
			if v > e {
				e = v
			}
		}
	}
	if e <= 0 {
		e = 1 // an empty tree still needs the camera to stand somewhere
	}
	return e
}

func abs(f float32) float32 {
	if f < 0 {
		return -f
	}
	return f
}

// nameGap is how far above a mark its name sits. Every mark on a ring is the
// same size, so the answer does not turn on which shape it is: half the
// shape, then enough of a line's height that the text does not touch it.
func nameGap(m mark, c *config) float32 {
	return float32(c.Tri)/2 + float32(c.FileText)*0.7
}

// perchFor works out where the camera stands and what it looks at for a
// place in the tree and the thing she is facing within it: in the middle of
// the folder, at the height of its ring, turned to the mark she is at.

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
