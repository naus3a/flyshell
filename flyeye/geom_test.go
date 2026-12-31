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