// Camera and the small amount of linear algebra the picture needs.
//
// The space is OpenGL's own: X across the screen, Y up it, -Z away into it.
// Matrices are column-major, which is the layout glUniformMatrix4fv expects
// with transpose = false, so nothing is flipped on the way to the shader.
package main

import (
	"math"

	"github.com/go-gl/glfw/v3.3/glfw"
)

type vec3 struct{ x, y, z float32 }

func (a vec3) add(b vec3) vec3      { return vec3{a.x + b.x, a.y + b.y, a.z + b.z} }
func (a vec3) sub(b vec3) vec3      { return vec3{a.x - b.x, a.y - b.y, a.z - b.z} }
func (a vec3) scale(s float32) vec3 { return vec3{a.x * s, a.y * s, a.z * s} }
func (a vec3) dot(b vec3) float32   { return a.x*b.x + a.y*b.y + a.z*b.z }

func (a vec3) cross(b vec3) vec3 {
	return vec3{a.y*b.z - a.z*b.y, a.z*b.x - a.x*b.z, a.x*b.y - a.y*b.x}
}

func (a vec3) norm() vec3 {
	n := float32(math.Sqrt(float64(a.dot(a))))
	if n == 0 {
		return a
	}
	return a.scale(1 / n)
}

// mat4 is column-major: element (row, col) lives at m[col*4+row].
type mat4 [16]float32

func (m mat4) mul(n mat4) mat4 {
	var o mat4
	for c := 0; c < 4; c++ {
		for r := 0; r < 4; r++ {
			var s float32
			for k := 0; k < 4; k++ {
				s += m[k*4+r] * n[c*4+k]
			}
			o[c*4+r] = s
		}
	}
	return o
}

func perspective(fovY, aspect, near, far float32) mat4 {
	f := float32(1 / math.Tan(float64(fovY)/2))
	var m mat4
	m[0] = f / aspect
	m[5] = f
	m[10] = (far + near) / (near - far)
	m[11] = -1
	m[14] = (2 * far * near) / (near - far)
	return m
}

const worldUpY = 1 // Y is up, and stays up: no roll

// camera is a free fly: position plus where it is looking. Nothing else.
type camera struct {
	pos        vec3
	yaw, pitch float32 // radians; yaw 0 and pitch 0 look straight down -Z
	speed      float32 // units per second
	sens       float32 // radians per pixel of mouse

	lastX, lastY float64
	haveLast     bool
}

// forward is the way the camera is looking, pitch included, so moving
// forward goes where you are pointed rather than along the floor.
func (c *camera) forward() vec3 {
	cp := float32(math.Cos(float64(c.pitch)))
	return vec3{
		x: -float32(math.Sin(float64(c.yaw))) * cp,
		y: float32(math.Sin(float64(c.pitch))),
		z: -float32(math.Cos(float64(c.yaw))) * cp,
	}
}

func (c *camera) right() vec3 {
	return c.forward().cross(vec3{0, worldUpY, 0}).norm()
}

// view is the inverse of the camera's own frame: the world brought to it.
func (c *camera) view() mat4 {
	f := c.forward()
	r := c.right()
	u := r.cross(f)

	var m mat4
	m[0], m[4], m[8] = r.x, r.y, r.z
	m[1], m[5], m[9] = u.x, u.y, u.z
	m[2], m[6], m[10] = -f.x, -f.y, -f.z
	m[12], m[13], m[14] = -r.dot(c.pos), -u.dot(c.pos), f.dot(c.pos)
	m[15] = 1
	return m
}

// look turns the camera by a mouse movement, in pixels. Right looks right,
// up looks up, and pitch stops just short of straight up or down so the
// frame never degenerates.
func (c *camera) look(x, y float64) {
	if !c.haveLast {
		c.lastX, c.lastY, c.haveLast = x, y, true
		return
	}
	dx, dy := x-c.lastX, y-c.lastY
	c.lastX, c.lastY = x, y

	c.yaw -= float32(dx) * c.sens
	c.pitch -= float32(dy) * c.sens // GLFW's Y grows downward

	const limit = math.Pi/2 - 0.01
	if c.pitch > limit {
		c.pitch = limit
	}
	if c.pitch < -limit {
		c.pitch = -limit
	}
}

// step walks the camera for one frame, on the arrow keys, relative to where
// it is looking.
func (c *camera) step(win *glfw.Window, dt float64) {
	f, r := c.forward(), c.right()
	var d vec3
	if win.GetKey(glfw.KeyUp) == glfw.Press {
		d = d.add(f)
	}
	if win.GetKey(glfw.KeyDown) == glfw.Press {
		d = d.sub(f)
	}
	if win.GetKey(glfw.KeyRight) == glfw.Press {
		d = d.add(r)
	}
	if win.GetKey(glfw.KeyLeft) == glfw.Press {
		d = d.sub(r)
	}
	if d == (vec3{}) {
		return
	}
	c.pos = c.pos.add(d.norm().scale(c.speed * float32(dt)))
}

// aimAt turns the camera to look at a point, leaving it where it is. Y stays
// up: there is no roll, so looking level at something on the ring keeps the
// up vector exactly on the Y axis.
func (c *camera) aimAt(target vec3) {
	d := target.sub(c.pos)
	if d.dot(d) < 1e-12 {
		return // nowhere to look: leave the angles alone
	}
	n := d.norm()
	c.yaw = float32(math.Atan2(float64(-n.x), float64(-n.z)))
	c.pitch = float32(math.Asin(float64(n.y)))
}

// ---- easing from one perch to the next ----

// wrapNear returns the angle equal to target that is nearest ref, so that
// interpolating from ref to it takes the short way round. Without this a turn
// from +170 to -170 degrees goes 340 degrees the wrong way.
func wrapNear(target, ref float32) float32 {
	d := target - ref
	for d > math.Pi {
		d -= 2 * math.Pi
	}
	for d < -math.Pi {
		d += 2 * math.Pi
	}
	return ref + d
}

// ease is the cubic 3t^2 - 2t^3: zero speed at both ends, so a move starts
// and stops rather than switching on and off.
func ease(u float32) float32 {
	switch {
	case u <= 0:
		return 0
	case u >= 1:
		return 1
	}
	return u * u * (3 - 2*u)
}

// glide carries the camera from wherever it is to wherever she has gone.
//
// Position and the two angles are eased separately. There is no third angle
// to worry about: Y stays up, so this is a turret with two degrees of
// freedom, and interpolating the two independently keeps it upright for the
// whole move. A quaternion path between two upright orientations would roll
// in the middle and unroll at the end.
type glide struct {
	fromPos, toPos     vec3
	fromYaw, toYaw     float32
	fromPitch, toPitch float32
	wantYaw            float32 // as asked for, before wrapping, for comparing
	t, dur             float32
	set                bool
}

// retarget aims at a new perch, starting from wherever the camera is now, so
// a change part way through a move continues from the middle of it rather
// than snapping back. Asking for the perch it is already heading to does
// nothing, which is the ordinary case every frame she holds still.
//
// Turning and travelling take different times. Which is which needs no
// bookkeeping: standing in a folder and looking from one entry to the next
// leaves the eye where it is, so a destination that moves the eye is a
// journey between folders and a destination that only changes the aim is a
// turn on the spot.
func (g *glide) retarget(cam *camera, pos vec3, yaw, pitch, turnFor, travelFor float32) {
	if g.set && g.toPos == pos && g.wantYaw == yaw && g.toPitch == pitch {
		return
	}
	dur := turnFor
	if !g.set || g.toPos != pos {
		dur = travelFor
	}
	g.fromPos, g.fromYaw, g.fromPitch = cam.pos, cam.yaw, cam.pitch
	g.toPos, g.toPitch = pos, pitch
	g.wantYaw = yaw
	g.toYaw = wrapNear(yaw, cam.yaw)
	g.t, g.dur, g.set = 0, dur, true
}

// clear forgets where it was going, so the next retarget starts fresh. Used
// when the controls are taken back by hand.
func (g *glide) clear() { g.set = false }

func (g *glide) done() bool { return !g.set || g.dur <= 0 || g.t >= g.dur }

// step advances the move by one frame.
func (g *glide) step(cam *camera, dt float32) {
	if !g.set {
		return
	}
	if g.dur <= 0 { // no time to take: be there
		cam.pos, cam.yaw, cam.pitch = g.toPos, g.toYaw, g.toPitch
		return
	}
	g.t += dt
	e := ease(g.t / g.dur)
	cam.pos = vec3{
		g.fromPos.x + (g.toPos.x-g.fromPos.x)*e,
		g.fromPos.y + (g.toPos.y-g.fromPos.y)*e,
		g.fromPos.z + (g.toPos.z-g.fromPos.z)*e,
	}
	cam.yaw = g.fromYaw + (g.toYaw-g.fromYaw)*e
	cam.pitch = g.fromPitch + (g.toPitch-g.fromPitch)*e
}
