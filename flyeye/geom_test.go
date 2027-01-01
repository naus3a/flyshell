package main

import (
	"math"
	"os"
	"path/filepath"
	"testing"
)

func near(a, b float32) bool { return math.Abs(float64(a-b)) < 1e-4 }

// apply runs a point through a column-major mat4 and divides by w.
func apply(m mat4, p vec3) (x, y, z, w float32) {
	x = m[0]*p.x + m[4]*p.y + m[8]*p.z + m[12]
	y = m[1]*p.x + m[5]*p.y + m[9]*p.z + m[13]
	z = m[2]*p.x + m[6]*p.y + m[10]*p.z + m[14]
	w = m[3]*p.x + m[7]*p.y + m[11]*p.z + m[15]
	return
}

func TestDefaultFrame(t *testing.T) {
	c := &camera{}
	f, r, u := c.forward(), c.right(), c.right().cross(c.forward())
	if !near(f.x, 0) || !near(f.y, 0) || !near(f.z, -1) {
		t.Fatalf("forward = %+v, want (0,0,-1)", f)
	}
	if !near(r.x, 1) || !near(r.y, 0) || !near(r.z, 0) {
		t.Fatalf("right = %+v, want (1,0,0)", r)
	}
	if !near(u.x, 0) || !near(u.y, 1) || !near(u.z, 0) {
		t.Fatalf("up = %+v, want (0,1,0)", u)
	}
	v := c.view()
	want := mat4{1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1}
	for i := range v {
		if !near(v[i], want[i]) {
			t.Fatalf("view at origin = %v, want identity", v)
		}
	}
}

// The cube the first pass draws must actually be on screen.
func TestCubeOnScreen(t *testing.T) {
	c := &camera{}
	mvp := perspective(60*math.Pi/180, 16.0/9.0, 0.1, 10000).mul(c.view())

	h := float32(10.0)
	corners := []vec3{}
	for _, sx := range []float32{-1, 1} {
		for _, sy := range []float32{-1, 1} {
			for _, sz := range []float32{-1, 1} {
				corners = append(corners, vec3{sx * h, sy * h, -50 + sz*h})
			}
		}
	}
	for _, p := range corners {
		x, y, z, w := apply(mvp, p)
		if w <= 0 {
			t.Fatalf("corner %+v is behind the camera (w=%v)", p, w)
		}
		nx, ny, nz := x/w, y/w, z/w
		if nx < -1 || nx > 1 || ny < -1 || ny > 1 {
			t.Fatalf("corner %+v projects off screen: ndc (%.3f, %.3f)", p, nx, ny)
		}
		if nz < -1 || nz > 1 {
			t.Fatalf("corner %+v outside the depth range: ndc z %.3f", p, nz)
		}
	}

	// the centre must land dead centre
	x, y, _, w := apply(mvp, vec3{0, 0, -50})
	if !near(x/w, 0) || !near(y/w, 0) {
		t.Fatalf("cube centre projects to (%.3f, %.3f), want (0,0)", x/w, y/w)
	}

	// and the near face must be larger on screen than the far one
	_, nyNear, _, wNear := apply(mvp, vec3{0, 10, -40})
	_, nyFar, _, wFar := apply(mvp, vec3{0, 10, -60})
	if nyNear/wNear <= nyFar/wFar {
		t.Fatalf("no perspective: near %.3f, far %.3f", nyNear/wNear, nyFar/wFar)
	}
}

func TestLookAndMove(t *testing.T) {
	// mouse right turns toward +X
	c := &camera{sens: 0.01}
	c.look(0, 0) // seed
	c.look(100, 0)
	if c.yaw >= 0 {
		t.Fatalf("mouse right gave yaw %v, want negative", c.yaw)
	}
	f := c.forward()
	if f.x <= 0 {
		t.Fatalf("after turning right, forward = %+v, want +x", f)
	}

	// mouse up looks up
	c2 := &camera{sens: 0.01}
	c2.look(0, 0)
	c2.look(0, -100) // GLFW y grows downward
	if c2.forward().y <= 0 {
		t.Fatalf("mouse up gave forward %+v, want +y", c2.forward())
	}

	// pitch cannot go over the top
	c3 := &camera{sens: 1}
	c3.look(0, 0)
	c3.look(0, -1000)
	if c3.pitch > math.Pi/2 {
		t.Fatalf("pitch ran past vertical: %v", c3.pitch)
	}

	// forward moves along -Z, and the view then puts the cube behind
	c4 := &camera{speed: 10}
	c4.pos = c4.pos.add(c4.forward().scale(60))
	if !near(c4.pos.z, -60) {
		t.Fatalf("moving forward 60 gave z %v, want -60", c4.pos.z)
	}
	mvp := perspective(60*math.Pi/180, 16.0/9.0, 0.1, 10000).mul(c4.view())
	_, _, _, w := apply(mvp, vec3{0, 0, -50})
	if w > 0 {
		t.Fatalf("walked past the cube but it is still in front (w=%v)", w)
	}
}

// The walk must see exactly what she sees: files and directories, never a
// symlink, and never anything outside the root.
func TestWalk(t *testing.T) {
	root := t.TempDir()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(os.MkdirAll(filepath.Join(root, "a", "b"), 0o755))
	must(os.WriteFile(filepath.Join(root, "one.txt"), []byte("x"), 0o644))
	must(os.WriteFile(filepath.Join(root, "a", "two.txt"), []byte("yy"), 0o644))
	must(os.WriteFile(filepath.Join(root, "a", "b", "three.txt"), []byte("zzz"), 0o644))
	must(os.WriteFile(filepath.Join(root, eggName), []byte("eggs"), 0o644))
	outside := t.TempDir()
	must(os.WriteFile(filepath.Join(outside, "trespass.txt"), []byte("!"), 0o644))
	must(os.Symlink(outside, filepath.Join(root, "OUTSIDE")))

	tr, err := walk(root, 500000)
	if err != nil {
		t.Fatal(err)
	}
	// root + a + a/b + three files = 6; the symlink and the egg file are not things
	if tr.nodes != 6 || tr.dirs != 3 || tr.files != 3 {
		t.Fatalf("nodes=%d dirs=%d files=%d, want 6/3/3", tr.nodes, tr.dirs, tr.files)
	}
	if tr.deepest != 2 {
		t.Fatalf("deepest=%d, want 2", tr.deepest)
	}
	for _, c := range tr.root.children {
		if c.name == "OUTSIDE" || c.name == eggName {
			t.Fatalf("%s entered the tree", c.name)
		}
	}
	if tr.find(outside) != nil || tr.find("/etc") != nil {
		t.Fatal("find reached outside the root")
	}
	deep := tr.find(filepath.Join(root, "a", "b", "three.txt"))
	if deep == nil || deep.depth != 3 || deep.dir {
		t.Fatalf("find missed the deep file: %+v", deep)
	}

	// an unreadable directory is empty, not fatal
	must(os.MkdirAll(filepath.Join(root, "locked"), 0o755))
	must(os.Chmod(filepath.Join(root, "locked"), 0o000))
	defer os.Chmod(filepath.Join(root, "locked"), 0o755)
	if _, err := walk(root, 500000); err != nil {
		t.Fatalf("an unreadable directory stopped the walk: %v", err)
	}

	// the cap bounds it
	tr2, err := walk(root, 3)
	if err != nil {
		t.Fatal(err)
	}
	if !tr2.clipped || tr2.nodes > 4 {
		t.Fatalf("cap of 3 gave %d nodes, clipped=%v", tr2.nodes, tr2.clipped)
	}
}

// ---- the arrangement ----

func fakeTree(names []string, counts []int) *node {
	root := &node{name: "root", path: "/r", dir: true}
	for i, nm := range names {
		d := &node{name: nm, path: "/r/" + nm, dir: true, depth: 1, parent: root}
		for j := 0; j < counts[i]; j++ {
			d.children = append(d.children, &node{
				name: "f", path: d.path + "/f", depth: 2, parent: d,
			})
		}
		root.children = append(root.children, d)
	}
	return root
}

var sandboxish = func() (*node, look) {
	names := []string{"code", "deep", "docs", "empty", "locked", "prose", "tasteless", "twins", "words"}
	counts := []int{3, 1, 3, 0, 0, 7, 2, 3, 5}
	return fakeTree(names, counts), look{minRadius: 2, perElem: 1, pad: 0.35, jitter: 0.6}
}

// No two circles may cross, however the jitter falls.
func TestNoOverlap(t *testing.T) {
	root, lk := sandboxish()
	ps := arrange(dirsOf(root), vec3{0, 0, 0}, lk)
	if len(ps) != 9 {
		t.Fatalf("placed %d, want 9", len(ps))
	}
	for i := range ps {
		for j := i + 1; j < len(ps); j++ {
			dx := ps[i].centre.x - ps[j].centre.x
			dz := ps[i].centre.z - ps[j].centre.z
			d := math.Sqrt(float64(dx*dx + dz*dz))
			if min := float64(ps[i].radius + ps[j].radius); d < min-1e-4 {
				t.Fatalf("%s and %s overlap: centres %.3f apart, radii sum %.3f",
					ps[i].n.name, ps[j].n.name, d, min)
			}
		}
	}
}

// Jitter at full strength must still not overlap, and must stay in its cell.
func TestNoOverlapAtFullJitter(t *testing.T) {
	root, lk := sandboxish()
	lk.jitter, lk.pad = 1, 0
	ps := arrange(dirsOf(root), vec3{0, 0, 0}, lk)
	for i := range ps {
		for j := i + 1; j < len(ps); j++ {
			dx := ps[i].centre.x - ps[j].centre.x
			dz := ps[i].centre.z - ps[j].centre.z
			d := math.Sqrt(float64(dx*dx + dz*dz))
			if min := float64(ps[i].radius + ps[j].radius); d < min-1e-4 {
				t.Fatalf("%s and %s overlap at full jitter: %.3f < %.3f",
					ps[i].n.name, ps[j].n.name, d, min)
			}
		}
	}
}

// Everything lies flat on one plane, and an empty folder is still visible.
func TestFlatAndVisible(t *testing.T) {
	root, lk := sandboxish()
	ps := arrange(dirsOf(root), vec3{0, 7, 0}, lk)
	for _, p := range ps {
		if !near(p.centre.y, 7) {
			t.Fatalf("%s is off the plane at y=%v", p.n.name, p.centre.y)
		}
		if p.radius < lk.minRadius {
			t.Fatalf("%s has radius %v, below the floor", p.n.name, p.radius)
		}
	}
	// a folder holding more is drawn larger
	var empty, prose float32
	for _, p := range ps {
		switch p.n.name {
		case "empty":
			empty = p.radius
		case "prose":
			prose = p.radius
		}
	}
	if !(prose > empty) {
		t.Fatalf("prose (7 things) is not larger than empty (0): %v vs %v", prose, empty)
	}
}

// The same tree must arrange identically every time.
func TestArrangeIsStable(t *testing.T) {
	root, lk := sandboxish()
	a := arrange(dirsOf(root), vec3{0, 0, 0}, lk)
	b := arrange(dirsOf(root), vec3{0, 0, 0}, lk)
	for i := range a {
		if a[i].centre != b[i].centre || a[i].radius != b[i].radius {
			t.Fatalf("%s moved between runs", a[i].n.name)
		}
	}
	// and the nudge itself is a property of the path, not of the run
	x1, z1 := jitterOf("/r/prose")
	x2, z2 := jitterOf("/r/prose")
	if x1 != x2 || z1 != z2 {
		t.Fatal("jitterOf is not stable")
	}
	if x1 < -1 || x1 > 1 || z1 < -1 || z1 > 1 {
		t.Fatalf("jitterOf out of range: %v, %v", x1, z1)
	}
	// different paths land differently, or the field would be a plain grid
	x3, _ := jitterOf("/r/words")
	if x1 == x3 {
		t.Fatal("every folder got the same nudge")
	}
}

// The camera main.go sets up must actually be looking at the level.
func TestFramingSeesTheLevel(t *testing.T) {
	root, lk := sandboxish()
	ps := arrange(dirsOf(root), vec3{0, 0, 0}, lk)
	e := extent(ps)
	high, back := e*0.9, e*1.7
	c := &camera{
		pos:   vec3{0, high, back},
		pitch: -float32(math.Atan2(float64(high), float64(back))),
	}
	mvp := perspective(60*math.Pi/180, 16.0/9.0, 0.1, 10000).mul(c.view())

	for _, p := range ps {
		for _, q := range []vec3{
			p.centre,
			{p.centre.x + p.radius, p.centre.y, p.centre.z},
			{p.centre.x - p.radius, p.centre.y, p.centre.z},
			{p.centre.x, p.centre.y, p.centre.z + p.radius},
			{p.centre.x, p.centre.y, p.centre.z - p.radius},
		} {
			x, y, _, w := apply(mvp, q)
			if w <= 0 {
				t.Fatalf("%s is behind the camera", p.n.name)
			}
			if nx, ny := x/w, y/w; nx < -1 || nx > 1 || ny < -1 || ny > 1 {
				t.Fatalf("%s falls outside the frame at ndc (%.2f, %.2f)", p.n.name, nx, ny)
			}
		}
	}
}

// ---- the billboarded names ----

// synthFace is a typeface with known metrics and no font file behind it, so
// the placement arithmetic can be checked on its own.
func synthFace() *typeface {
	t := &typeface{w: 256, h: 256, cellW: 10, cellH: 16, ascent: 12, line: 20, em: 8}
	for i := range t.glyphs {
		t.glyphs[i] = glyph{u0: 0, v0: 0, u1: 1, v1: 1, offX: 0, offY: -12, advance: 8}
	}
	return t
}

func TestLabelIsCentred(t *testing.T) {
	r := &renderer{face: synthFace()}
	centre := vec3{5, 3, -7}
	right, up := vec3{1, 0, 0}, vec3{0, 1, 0}
	r.label(centre, "abcd", right, up, 1)

	if got, want := len(r.tpos)/3, 4*6; got != want {
		t.Fatalf("%d vertices for 4 characters, want %d", got, want)
	}
	if got, want := len(r.tuv)/2, 4*6; got != want {
		t.Fatalf("%d uvs for 4 characters, want %d", got, want)
	}

	// the ink must straddle the point horizontally
	var minX, maxX float32 = 1e9, -1e9
	for i := 0; i < len(r.tpos); i += 3 {
		if r.tpos[i] < minX {
			minX = r.tpos[i]
		}
		if r.tpos[i] > maxX {
			maxX = r.tpos[i]
		}
	}
	mid := (minX + maxX) / 2
	if math.Abs(float64(mid-centre.x)) > 1.01 { // half a cell of slop at most
		t.Fatalf("text centred at x=%.2f, want %.2f", mid, centre.x)
	}
	if maxX <= centre.x || minX >= centre.x {
		t.Fatalf("text does not straddle the point: %.2f to %.2f", minX, maxX)
	}

	// and straddle it vertically too, rather than hanging above or below
	var minY, maxY float32 = 1e9, -1e9
	for i := 1; i < len(r.tpos); i += 3 {
		if r.tpos[i] < minY {
			minY = r.tpos[i]
		}
		if r.tpos[i] > maxY {
			maxY = r.tpos[i]
		}
	}
	if maxY <= centre.y || minY >= centre.y {
		t.Fatalf("text sits off the point vertically: %.2f to %.2f", minY, maxY)
	}

	// nothing may leave the plane the billboard basis defines
	for i := 2; i < len(r.tpos); i += 3 {
		if !near(r.tpos[i], centre.z) {
			t.Fatalf("a vertex left the billboard plane: z=%v", r.tpos[i])
		}
	}
}

// Turned to face the camera, the name must lie in the plane the camera's own
// right and up vectors span, whatever direction that is.
func TestLabelFacesTheCamera(t *testing.T) {
	c := &camera{sens: 0.01}
	c.look(0, 0)
	c.look(250, -80) // some arbitrary direction
	right := c.right()
	up := right.cross(c.forward())
	fwd := c.forward()

	r := &renderer{face: synthFace()}
	centre := vec3{-3, 2, 11}
	r.label(centre, "words", right, up, 0.5)

	for i := 0; i < len(r.tpos); i += 3 {
		v := vec3{r.tpos[i], r.tpos[i+1], r.tpos[i+2]}.sub(centre)
		if d := v.dot(fwd); math.Abs(float64(d)) > 1e-4 {
			t.Fatalf("a vertex is %v out of the plane facing the camera", d)
		}
	}
}

// ---- what stands on the circumference ----

func TestRingSitsOnTheCircle(t *testing.T) {
	root, lk := sandboxish()
	lk.lift, lk.step = 1.2, 3
	ds := arrange(dirsOf(root), vec3{0, 0, 0}, lk)

	for _, d := range ds {
		ms := ringMarks(d, lk)
		if len(ms) != len(d.n.children) { // the top level has no ".."
			t.Fatalf("%s: %d marks for %d children", d.n.name, len(ms), len(d.n.children))
		}
		if len(ms) == 0 {
			continue
		}
		var angles []float64
		for _, m := range ms {
			dx, dz := m.at.x-d.centre.x, m.at.z-d.centre.z
			if r := float32(math.Sqrt(float64(dx*dx + dz*dz))); !near(r, d.radius) {
				t.Fatalf("%s: a mark is %v from the centre, want %v", d.n.name, r, d.radius)
			}
			if !near(m.at.y, d.centre.y+lk.lift) {
				t.Fatalf("%s: a mark is at y=%v, want %v", d.n.name, m.at.y, d.centre.y+lk.lift)
			}
			angles = append(angles, math.Atan2(float64(dz), float64(dx)))
		}
		if len(angles) > 2 {
			want := 2 * math.Pi / float64(len(angles))
			for i := 1; i < len(angles); i++ {
				gap := angles[i] - angles[i-1]
				for gap < 0 {
					gap += 2 * math.Pi
				}
				if math.Abs(gap-want) > 1e-4 {
					t.Fatalf("%s: gap %d is %.4f, want %.4f", d.n.name, i, gap, want)
				}
			}
		}
		if !near(ms[0].at.x, d.centre.x+d.radius) || !near(ms[0].at.z, d.centre.z) {
			t.Fatalf("%s: the top level ring does not start at +X", d.n.name)
		}
	}
}

func TestRingFollowsHerOrder(t *testing.T) {
	root := &node{name: "r", path: "/r", dir: true}
	for _, nm := range []string{"alpha", "beta", "gamma"} {
		root.children = append(root.children, &node{name: nm, path: "/r/" + nm})
	}
	d := &disc{n: root, centre: vec3{0, 0, 0}, radius: 5}
	ms := ringMarks(d, look{})
	for i, want := range []string{"alpha", "beta", "gamma"} {
		if ms[i].name != want {
			t.Fatalf("position %d holds %s, want %s", i, ms[i].name, want)
		}
	}
}

func TestEmptyFolderHasNoRing(t *testing.T) {
	d := &disc{n: &node{name: "empty", dir: true}, centre: vec3{1, 2, 3}, radius: 2}
	if ms := ringMarks(d, look{}); ms != nil {
		t.Fatalf("an empty folder produced %d marks", len(ms))
	}
}

func TestTriangleFacesCameraAndPointsDown(t *testing.T) {
	c := &camera{sens: 0.01}
	c.look(0, 0)
	c.look(-130, 40)
	right := c.right()
	up := right.cross(c.forward())
	fwd := c.forward()

	for _, tc := range []struct {
		name string
		draw func(*renderer, vec3, float32, vec3, vec3)
		sign float32
	}{
		{"down", (*renderer).triDown, -1},
		{"up", (*renderer).triUp, +1},
	} {
		r := &renderer{}
		centre := vec3{2, 5, -4}
		tc.draw(r, centre, 2, right, up)

		if got := len(r.verts) / 6; got != 3 {
			t.Fatalf("%s: %d lines, want 3", tc.name, got)
		}
		var far float32
		var farPt vec3
		for i := 0; i < len(r.verts); i += 3 {
			v := vec3{r.verts[i], r.verts[i+1], r.verts[i+2]}
			if d := v.sub(centre).dot(fwd); math.Abs(float64(d)) > 1e-4 {
				t.Fatalf("%s: a vertex is %v out of the camera's plane", tc.name, d)
			}
			if h := v.sub(centre).dot(up) * tc.sign; h > far {
				far, farPt = h, v
			}
		}
		if far <= 0 {
			t.Fatalf("%s: no vertex on the pointing side", tc.name)
		}
		n := 0
		for i := 0; i < len(r.verts); i += 3 {
			if (vec3{r.verts[i], r.verts[i+1], r.verts[i+2]}) == farPt {
				n++
			}
		}
		if n != 2 { // the apex ends two of the three lines
			t.Fatalf("%s: the point appears %d times, want 2", tc.name, n)
		}
	}
}

// Every mark on a ring is the same size now, so a name clears its shape
// whichever shape that is.
func TestNameGapClearsTheShape(t *testing.T) {
	c := defaults()
	c.Tri, c.FileText = 4, 2

	for _, m := range []mark{
		{name: "f", kind: markFile},
		{name: "d", kind: markDir},
		{name: "..", kind: markUp},
	} {
		got := nameGap(m, &c)
		if want := float32(4.0/2 + 2*0.7); !near(got, want) {
			t.Fatalf("%s sits at %v, want %v", m.name, got, want)
		}
		if got <= float32(c.Tri/2) {
			t.Fatalf("%s overlaps its own shape", m.name)
		}
	}
	// a bigger mark pushes its name further out
	c.Tri = 8
	if nameGap(mark{kind: markFile}, &c) <= float32(4.0/2+2*0.7) {
		t.Fatal("growing the mark did not move its name")
	}
}

// ---- the whole tree ----

// deepTree is a few levels with branching, for exercising the recursion.
func deepTree() *tree {
	mk := func(parent *node, name string, dir bool) *node {
		n := &node{name: name, path: parent.path + "/" + name, dir: dir,
			depth: parent.depth + 1, parent: parent}
		parent.children = append(parent.children, n)
		return n
	}
	root := &node{name: "r", path: "/r", dir: true}
	for _, a := range []string{"alpha", "beta"} {
		A := mk(root, a, true)
		for _, b := range []string{"one", "two", "three"} {
			B := mk(A, b, true)
			mk(B, "leaf.txt", false)
			if b == "two" {
				C := mk(B, "deeper", true)
				mk(C, "bottom.txt", false)
			}
		}
		mk(A, "note.txt", false)
	}
	return &tree{root: root, nodes: 1, dirs: 1, deepest: 4}
}

func TestEveryFolderGetsADisc(t *testing.T) {
	tr := deepTree()
	s := buildScene(tr, defaults(), nil)

	var want int
	var count func(*node)
	count = func(n *node) {
		for _, c := range n.children {
			if c.dir {
				want++
				count(c)
			}
		}
	}
	count(tr.root)
	if len(s.discs) != want {
		t.Fatalf("%d discs for %d folders", len(s.discs), want)
	}
	// one line down per folder below the top level
	top := len(dirsOf(tr.root))
	if len(s.drops) != want-top {
		t.Fatalf("%d lines for %d hanging folders", len(s.drops), want-top)
	}
}

// Nothing can overlap, because nothing shares a plane.
func TestDiscsNeverShareAPlane(t *testing.T) {
	s := buildScene(deepTree(), defaults(), nil)
	seen := map[float32][]string{}
	for _, d := range s.discs {
		if d.parent == nil {
			continue // the top level is a grid, and shares one plane by design
		}
		seen[d.centre.y] = append(seen[d.centre.y], d.n.name)
	}
	for y, names := range seen {
		if len(names) > 1 {
			t.Fatalf("%v holds more than one disc: %v", y, names)
		}
	}
}

func TestEachDiscIsBelowItsParent(t *testing.T) {
	s := buildScene(deepTree(), defaults(), nil)
	c := defaults()
	for _, d := range s.discs {
		if d.parent == nil {
			continue
		}
		if d.centre.y >= d.parent.centre.y {
			t.Fatalf("%s at y=%v is not below %s at y=%v",
				d.n.name, d.centre.y, d.parent.n.name, d.parent.centre.y)
		}
		if gap := d.parent.centre.y - d.centre.y; gap < float32(c.Step)-1e-4 {
			t.Fatalf("%s is only %v below its parent, want at least %v",
				d.n.name, gap, c.Step)
		}
	}
}

// The line lands on the disc, and the disc reaches away from its parent.
func TestHangingGeometry(t *testing.T) {
	c := defaults()
	lk := lookOf(c)
	s := buildScene(deepTree(), c, nil)

	byNode := map[*node]*disc{}
	for _, d := range s.discs {
		byNode[d.n] = d
	}

	for _, d := range s.discs {
		if d.parent == nil {
			continue
		}
		// the contact point is on this disc's own circumference
		dx, dz := d.contact.x-d.centre.x, d.contact.z-d.centre.z
		if r := float32(math.Sqrt(float64(dx*dx + dz*dz))); !near(r, d.radius) {
			t.Fatalf("%s: the line lands %v from the centre, want %v on the edge",
				d.n.name, r, d.radius)
		}
		// and at the level of its ring, so the line joins triangle to triangle
		if !near(d.contact.y, d.centre.y+lk.lift) {
			t.Fatalf("%s: the contact is at y=%v, want %v", d.n.name, d.contact.y, d.centre.y+lk.lift)
		}
		// inward really points back at the line
		wantX := d.centre.x + d.radius*float32(math.Cos(float64(d.inward)))
		wantZ := d.centre.z + d.radius*float32(math.Sin(float64(d.inward)))
		if !near(wantX, d.contact.x) || !near(wantZ, d.contact.z) {
			t.Fatalf("%s: inward does not point at the contact", d.n.name)
		}
		// the disc reaches outward: its centre is further from the parent's
		// centre than the contact point is
		p := d.parent
		dc := math.Hypot(float64(d.centre.x-p.centre.x), float64(d.centre.z-p.centre.z))
		pc := math.Hypot(float64(d.contact.x-p.centre.x), float64(d.contact.z-p.centre.z))
		if dc <= pc {
			t.Fatalf("%s reaches inward: centre %.3f from parent, contact %.3f",
				d.n.name, dc, pc)
		}
		if !near(float32(pc), p.radius) {
			t.Fatalf("%s: the line does not drop from the parent's edge (%.3f vs %v)",
				d.n.name, pc, p.radius)
		}
	}

	// every line runs straight down, and meets what can actually be seen:
	// the parent's circle at the top, the point of the ".." triangle below
	for _, dp := range s.drops {
		if !near(dp[0].x, dp[1].x) || !near(dp[0].z, dp[1].z) {
			t.Fatalf("a line is not vertical: %+v to %+v", dp[0], dp[1])
		}
		if dp[1].y >= dp[0].y {
			t.Fatalf("a line does not go down: %v to %v", dp[0].y, dp[1].y)
		}
	}
	for _, d := range s.discs {
		if d.parent == nil {
			continue
		}
		var found bool
		for _, dp := range s.drops {
			if !near(dp[0].x, d.contact.x) || !near(dp[0].z, d.contact.z) {
				continue
			}
			found = true
			// the top sits on the parent's circle, not above it on the ring
			if !near(dp[0].y, d.parent.centre.y) {
				t.Fatalf("%s: the line starts at y=%v, want the circle at %v",
					d.n.name, dp[0].y, d.parent.centre.y)
			}
			r := math.Hypot(float64(dp[0].x-d.parent.centre.x),
				float64(dp[0].z-d.parent.centre.z))
			if math.Abs(r-float64(d.parent.radius)) > 1e-4 {
				t.Fatalf("%s: the line leaves %v from the parent's middle, want %v on its edge",
					d.n.name, r, d.parent.radius)
			}
			// and the bottom stops short, by the gap that is set
			if want := d.contact.y + float32(c.Gap); !near(dp[1].y, want) {
				t.Fatalf("%s: the line ends at y=%v, want %v", d.n.name, dp[1].y, want)
			}
			if dp[1].y >= dp[0].y {
				t.Fatalf("%s: the line is upside down", d.n.name)
			}
			// which must clear the triangle and the name standing above it
			name := d.contact.y + nameGap(mark{kind: markUp}, &c) + float32(c.FileText)/2
			if dp[1].y < name {
				t.Fatalf("%s: the line ends at %v, inside the \"..\" text which "+
					"reaches %v", d.n.name, dp[1].y, name)
			}
		}
		if !found {
			t.Fatalf("%s has no line down to it", d.n.name)
		}
	}
}

// ".." stands where the line lands, and only where she would have one.
func TestDotDot(t *testing.T) {
	c := defaults()
	s := buildScene(deepTree(), c, nil)

	for _, d := range s.discs {
		ms := ringMarks(d, lookOf(c))
		var ups int
		for _, m := range ms {
			if m.kind != markUp {
				continue
			}
			ups++
			if m.name != ".." {
				t.Fatalf("%s: the way back is called %q", d.n.name, m.name)
			}
			if m.at != d.contact {
				t.Fatalf("%s: %q is not at the contact point", d.n.name, m.name)
			}
			if m.n != d.parent.n {
				t.Fatalf("%s: %q does not refer to the folder above", d.n.name, m.name)
			}
		}
		switch {
		case d.parent == nil && ups != 0:
			t.Fatalf("%s is at the top level but has %q", d.n.name, "..")
		case d.parent != nil && ups != 1:
			t.Fatalf("%s has %d ways back out, want 1", d.n.name, ups)
		}
		if want := len(d.n.children) + ups; len(ms) != want {
			t.Fatalf("%s: ring holds %d, want %d", d.n.name, len(ms), want)
		}
	}
}

func TestSceneIsStable(t *testing.T) {
	c := defaults()
	a, b := buildScene(deepTree(), c, nil), buildScene(deepTree(), c, nil)
	if len(a.discs) != len(b.discs) {
		t.Fatal("the tree placed differently between runs")
	}
	for i := range a.discs {
		if a.discs[i].centre != b.discs[i].centre || a.discs[i].radius != b.discs[i].radius {
			t.Fatalf("%s moved between runs", a.discs[i].n.name)
		}
	}
}

// No combination of settings may turn a line upside down, however hard the
// gap is pushed against the room there is.
func TestLinesNeverInvert(t *testing.T) {
	for _, step := range []float64{0.5, 1, 3, 4, 20} {
		for _, gap := range []float64{0, 1, 2.2, 5, 50} {
			for _, lift := range []float64{0, 1.2, 4} {
				c := defaults()
				c.Step, c.Gap, c.Lift = step, gap, lift
				s := buildScene(deepTree(), c, nil)
				for _, dp := range s.drops {
					if dp[1].y >= dp[0].y {
						t.Fatalf("step=%v gap=%v lift=%v: a line runs from %v up to %v",
							step, gap, lift, dp[0].y, dp[1].y)
					}
					if !near(dp[0].x, dp[1].x) || !near(dp[0].z, dp[1].z) {
						t.Fatalf("step=%v gap=%v lift=%v: a line is not vertical",
							step, gap, lift)
					}
				}
			}
		}
	}
}

// At the settings that ship, the line must clear the ".." and its name
// without being clamped, or the default is not actually usable.
func TestDefaultGapClearsTheNameWithoutClamping(t *testing.T) {
	c := defaults()
	if room := c.Step - c.Lift; room <= c.Gap {
		t.Fatalf("the defaults leave %v of room for a gap of %v: the line "+
			"would always be clamped", room, c.Gap)
	}
	s := buildScene(deepTree(), c, nil)
	for _, d := range s.discs {
		if d.parent == nil {
			continue
		}
		for _, dp := range s.drops {
			if !near(dp[0].x, d.contact.x) || !near(dp[0].z, d.contact.z) {
				continue
			}
			if want := d.contact.y + float32(c.Gap); !near(dp[1].y, want) {
				t.Fatalf("%s: the default gap was clamped, %v instead of %v",
					d.n.name, dp[1].y, want)
			}
			top := d.contact.y + nameGap(mark{kind: markUp}, &c) + float32(c.FileText)/2
			if dp[1].y < top {
				t.Fatalf("%s: the line ends at %v, inside the name that reaches %v",
					d.n.name, dp[1].y, top)
			}
		}
	}
}

// The salt mark must be a closed circle in the camera's plane with its
// horizontal diameter across it, and nothing off that plane.
func TestSaltIsACircleWithItsDiameter(t *testing.T) {
	c := &camera{sens: 0.01}
	c.look(0, 0)
	c.look(90, -40) // some arbitrary direction
	right := c.right()
	up := right.cross(c.forward())
	fwd := c.forward()

	r := &renderer{}
	centre := vec3{3, -2, 7}
	r.salt(centre, 2, right, up) // radius 1

	if n := len(r.verts) / 6; n != saltSegments+1 {
		t.Fatalf("%d lines, want %d round plus the diameter", n, saltSegments)
	}

	var onBar int
	for i := 0; i < len(r.verts); i += 3 {
		d := vec3{r.verts[i], r.verts[i+1], r.verts[i+2]}.sub(centre)
		if off := d.dot(fwd); off > 1e-4 || off < -1e-4 {
			t.Fatalf("a vertex is %v off the plane facing the camera", off)
		}
		// radius 1, so the squared length is 1: every vertex is on the rim,
		// the diameter's two ends included
		if !near(d.dot(d), 1) {
			t.Fatalf("a vertex is %v from the centre, want 1", d.dot(d))
		}
		if near(d.dot(up), 0) {
			onBar++
		}
	}
	// the diameter is horizontal in the camera's frame: its ends and the two
	// segment joins there sit at the centre's own height
	if onBar < 4 {
		t.Fatalf("only %d vertices lie on the horizontal", onBar)
	}

	// and it closes: the last point of the rim meets the first
	first := vec3{r.verts[0], r.verts[1], r.verts[2]}
	rim := saltSegments * 6
	last := vec3{r.verts[rim-3], r.verts[rim-2], r.verts[rim-1]}
	if d := last.sub(first); !near(d.dot(d), 0) {
		t.Fatalf("the circle does not close: %+v to %+v", first, last)
	}
}
