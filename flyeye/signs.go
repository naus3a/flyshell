// The marks standing on the rings, drawn by instancing.
//
// Each kind of mark is one small template held once on the card, in its own
// flat frame: x across, y up, half a unit from the middle. An instance is
// three floats, its centre in the world. The vertex shader lifts the template
// into the camera's plane and widens it, so the marks face the camera without
// any of their geometry being rebuilt.
//
// What makes this worth doing is that the centres do not change between
// frames either. Only the camera's right and up do, and those are uniforms,
// so once the drawing is built this layer costs nothing at all to draw again.
package main

import (
	"math"

	"github.com/go-gl/gl/v3.3-core/gl"
)

const signVert = `#version 330 core
layout(location = 0) in vec2 aPos;
layout(location = 1) in vec2 aOther;
layout(location = 2) in float aSide;
layout(location = 3) in vec3 aCentre;
uniform mat4 uMVP;
uniform vec2 uRes;
uniform float uWidth;
uniform float uSize;
uniform vec3 uRight;
uniform vec3 uUp;
out float vDist;

vec3 lift(vec2 p) {
	return aCentre + uRight * (p.x * uSize) + uUp * (p.y * uSize);
}

void main() {
	vec4 pa = uMVP * vec4(lift(aPos), 1.0);
	vec4 pb = uMVP * vec4(lift(aOther), 1.0);

	vec2 halfRes = uRes * 0.5;
	vec2 sa = pa.xy / max(pa.w, 1e-5) * halfRes;
	vec2 sb = pb.xy / max(pb.w, 1e-5) * halfRes;

	vec2 d = sb - sa;
	float len = length(d);
	vec2 dir = len > 1e-5 ? d / len : vec2(1.0, 0.0);
	vec2 nrm = vec2(-dir.y, dir.x);

	pa.xy += nrm * (uWidth * 0.5) * aSide / halfRes * pa.w;
	gl_Position = pa;
	vDist = pa.w;
}
` + "\x00"

// seg is one line of a template, in the mark's own flat frame.
type seg struct{ x0, y0, x1, y1 float32 }

// The three marks. Defined once here and used both by the templates on the
// card and by the world-space drawing, so the two can never disagree.

// a folder: pointing down, into itself
func triDownSegs() []seg {
	return []seg{
		{-0.5, 0.5, 0.5, 0.5},
		{0.5, 0.5, 0, -0.5},
		{0, -0.5, -0.5, 0.5},
	}
}

// the way back out: pointing up, at the folder above
func triUpSegs() []seg {
	return []seg{
		{-0.5, -0.5, 0.5, -0.5},
		{0.5, -0.5, 0, 0.5},
		{0, 0.5, -0.5, -0.5},
	}
}

// saltSegments is how round the circle is. The template is uploaded once, so
// this costs nothing to store; it does multiply the vertices the card shades
// per instance, which is the only reason not to make it enormous.
const saltSegments = 32

// a file: a circle cut by its horizontal diameter, the alchemical mark for
// salt, which is the fixed residue left behind. A file is exactly that.
func saltSegs() []seg {
	const segs = saltSegments
	out := make([]seg, 0, segs+1)
	px, py := float32(0.5), float32(0)
	for i := 1; i <= segs; i++ {
		a := 2 * math.Pi * float64(i) / float64(segs)
		x := 0.5 * float32(math.Cos(a))
		y := 0.5 * float32(math.Sin(a))
		out = append(out, seg{px, py, x, y})
		px, py = x, y
	}
	return append(out, seg{-0.5, 0, 0.5, 0})
}

// expand2 turns flat segments into the six vertices a pair of triangles
// needs, the same way expand does for world-space lines: both triangles off
// one diagonal, and a vertex carrying the far end first has its side flipped.
func expand2(segs []seg) (pos, other []float32, side []float32) {
	pos = make([]float32, 0, len(segs)*12)
	other = make([]float32, 0, len(segs)*12)
	side = make([]float32, 0, len(segs)*6)
	for _, s := range segs {
		a := [2]float32{s.x0, s.y0}
		b := [2]float32{s.x1, s.y1}
		ends := [6][2][2]float32{
			{a, b}, {a, b}, {b, a},
			{a, b}, {b, a}, {b, a},
		}
		sides := [6]float32{-1, +1, -1, -1, -1, +1}
		for v := 0; v < 6; v++ {
			pos = append(pos, ends[v][0][0], ends[v][0][1])
			other = append(other, ends[v][1][0], ends[v][1][1])
			side = append(side, sides[v])
		}
	}
	return pos, other, side
}

// signBuf is one template on the card, with the list of places it stands.
type signBuf struct {
	vao                   uint32
	posVBO, othVBO, sdVBO uint32
	instVBO               uint32
	verts                 int32 // vertices in the template
	count                 int32 // how many instances
}

func newSignBuf(segs []seg) signBuf {
	var s signBuf
	pos, oth, sd := expand2(segs)
	s.verts = int32(len(pos) / 2)

	gl.GenVertexArrays(1, &s.vao)
	gl.BindVertexArray(s.vao)
	for i, p := range []struct {
		vbo  *uint32
		data []float32
		size int32
	}{
		{&s.posVBO, pos, 2},
		{&s.othVBO, oth, 2},
		{&s.sdVBO, sd, 1},
	} {
		gl.GenBuffers(1, p.vbo)
		gl.BindBuffer(gl.ARRAY_BUFFER, *p.vbo)
		gl.BufferData(gl.ARRAY_BUFFER, len(p.data)*4, gl.Ptr(p.data), gl.STATIC_DRAW)
		gl.EnableVertexAttribArray(uint32(i))
		gl.VertexAttribPointer(uint32(i), p.size, gl.FLOAT, false, 0, nil)
	}

	gl.GenBuffers(1, &s.instVBO)
	gl.BindBuffer(gl.ARRAY_BUFFER, s.instVBO)
	gl.EnableVertexAttribArray(3)
	gl.VertexAttribPointer(3, 3, gl.FLOAT, false, 0, nil)
	gl.VertexAttribDivisor(3, 1) // one centre per instance, not per vertex
	return s
}

// setAt uploads where this mark stands. Called when the drawing is rebuilt,
// never per frame.
func (s *signBuf) setAt(at []float32) {
	s.count = int32(len(at) / 3)
	gl.BindVertexArray(s.vao)
	gl.BindBuffer(gl.ARRAY_BUFFER, s.instVBO)
	if len(at) == 0 {
		return
	}
	gl.BufferData(gl.ARRAY_BUFFER, len(at)*4, gl.Ptr(at), gl.STATIC_DRAW)
}

// setSigns sorts every mark in the scene by kind and hands each list to its
// template. One pass over the marks, once per rebuild.
func (r *renderer) setSigns(s *scene) {
	var down, up, file []float32
	for _, d := range s.discs {
		for _, m := range d.marks {
			var to *[]float32
			switch m.kind {
			case markDir:
				to = &down
			case markUp:
				to = &up
			default:
				to = &file
			}
			*to = append(*to, m.at.x, m.at.y, m.at.z)
		}
	}
	r.signFolder.setAt(down)
	r.signBack.setAt(up)
	r.signFile.setAt(file)
}

// drawSigns draws all three kinds. The camera's frame arrives as uniforms,
// which is the only thing about them that changes from one frame to the next.
func (r *renderer) drawSigns(mvp mat4, c rgba, width, size float32, right, up vec3) {
	gl.UseProgram(r.signProg)
	gl.UniformMatrix4fv(r.signMVP, 1, false, &mvp[0])
	gl.Uniform2f(r.signRes, float32(r.w), float32(r.h))
	gl.Uniform1f(r.signWidth, width)
	gl.Uniform1f(r.signSize, size)
	gl.Uniform3f(r.signRight, right.x, right.y, right.z)
	gl.Uniform3f(r.signUp, up.x, up.y, up.z)
	gl.Uniform4f(r.signColor, c.r, c.g, c.b, c.a)
	gl.Uniform1f(r.signFog, r.fog)

	for _, s := range []*signBuf{&r.signFolder, &r.signBack, &r.signFile} {
		if s.count == 0 {
			continue
		}
		gl.BindVertexArray(s.vao)
		gl.DrawArraysInstanced(gl.TRIANGLES, 0, s.verts, s.count)
	}
}

// ---- filled marks ----
//
// The one thing in the picture that is not line work: the disc at the middle
// of an egg. It needs a program of its own, because a filled triangle must
// not be widened the way a line is.

const fillVert = `#version 330 core
layout(location = 0) in vec2 aPos;
layout(location = 1) in vec3 aCentre;
uniform mat4 uMVP;
uniform float uSize;
uniform vec3 uRight;
uniform vec3 uUp;
out float vDist;
void main() {
	vec3 w = aCentre + uRight * (aPos.x * uSize) + uUp * (aPos.y * uSize);
	gl_Position = uMVP * vec4(w, 1.0);
	vDist = gl_Position.w;
}
` + "\x00"

// sunRingSegs is the ring of the egg's mark: the same circle as salt, with no
// diameter across it.
func sunRingSegs() []seg {
	const segs = saltSegments
	out := make([]seg, 0, segs)
	px, py := float32(0.5), float32(0)
	for i := 1; i <= segs; i++ {
		a := 2 * math.Pi * float64(i) / float64(segs)
		x := 0.5 * float32(math.Cos(a))
		y := 0.5 * float32(math.Sin(a))
		out = append(out, seg{px, py, x, y})
		px, py = x, y
	}
	return out
}

// sunDiscRadius is the filled centre, as a fraction of the mark's own half
// width. The point within the circle is small: much larger and it stops
// reading as a point and starts reading as a filled circle.
const sunDiscRadius = 0.18

// sunDiscPts is the middle of the egg's mark: a fan of triangles, flat, in the
// mark's own frame.
func sunDiscPts() []float32 {
	const segs = saltSegments
	out := make([]float32, 0, segs*6)
	for i := 0; i < segs; i++ {
		a0 := 2 * math.Pi * float64(i) / float64(segs)
		a1 := 2 * math.Pi * float64(i+1) / float64(segs)
		out = append(out,
			0, 0,
			sunDiscRadius*float32(math.Cos(a0)), sunDiscRadius*float32(math.Sin(a0)),
			sunDiscRadius*float32(math.Cos(a1)), sunDiscRadius*float32(math.Sin(a1)),
		)
	}
	return out
}

// fillBuf is a filled template with the places it stands.
type fillBuf struct {
	vao          uint32
	posVBO       uint32
	instVBO      uint32
	verts, count int32
}

func newFillBuf(pts []float32) fillBuf {
	var f fillBuf
	f.verts = int32(len(pts) / 2)
	gl.GenVertexArrays(1, &f.vao)
	gl.BindVertexArray(f.vao)

	gl.GenBuffers(1, &f.posVBO)
	gl.BindBuffer(gl.ARRAY_BUFFER, f.posVBO)
	gl.BufferData(gl.ARRAY_BUFFER, len(pts)*4, gl.Ptr(pts), gl.STATIC_DRAW)
	gl.EnableVertexAttribArray(0)
	gl.VertexAttribPointer(0, 2, gl.FLOAT, false, 0, nil)

	gl.GenBuffers(1, &f.instVBO)
	gl.BindBuffer(gl.ARRAY_BUFFER, f.instVBO)
	gl.EnableVertexAttribArray(1)
	gl.VertexAttribPointer(1, 3, gl.FLOAT, false, 0, nil)
	gl.VertexAttribDivisor(1, 1)
	return f
}

func (f *fillBuf) setAt(at []float32) {
	f.count = int32(len(at) / 3)
	gl.BindVertexArray(f.vao)
	gl.BindBuffer(gl.ARRAY_BUFFER, f.instVBO)
	if len(at) == 0 {
		return
	}
	gl.BufferData(gl.ARRAY_BUFFER, len(at)*4, gl.Ptr(at), gl.STATIC_DRAW)
}

// setEggs places the clutch for a moment in time. The ring and the filled
// middle stand in the same places, so both get the same list.
// Unlike the other marks the
// Unlike the other marks the
// eggs move, so this runs every frame; it is a handful of floats an egg, and
// the positions are worked out on the processor rather than in the shader so
// that the orbit stays one piece of arithmetic with one home.
func (r *renderer) setEggs(s *scene, t float64) {
	at := r.eggAt[:0] // kept between frames so the orbits do not churn memory
	for _, d := range s.discs {
		for _, e := range d.eggs {
			p := d.centre.add(e.at(t))
			at = append(at, p.x, p.y, p.z)
		}
	}
	r.eggAt = at
	r.eggRing.setAt(at)
	r.eggDisc.setAt(at)
}

// drawEggs draws the ring as widened line work and the middle as filled
// triangles, both facing the camera.
func (r *renderer) drawEggs(mvp mat4, c rgba, width, size float32, right, up vec3) {
	if r.eggRing.count > 0 {
		gl.UseProgram(r.signProg)
		gl.UniformMatrix4fv(r.signMVP, 1, false, &mvp[0])
		gl.Uniform2f(r.signRes, float32(r.w), float32(r.h))
		gl.Uniform1f(r.signWidth, width)
		gl.Uniform1f(r.signSize, size)
		gl.Uniform3f(r.signRight, right.x, right.y, right.z)
		gl.Uniform3f(r.signUp, up.x, up.y, up.z)
		gl.Uniform4f(r.signColor, c.r, c.g, c.b, c.a)
		gl.Uniform1f(r.signFog, r.fog)
		gl.BindVertexArray(r.eggRing.vao)
		gl.DrawArraysInstanced(gl.TRIANGLES, 0, r.eggRing.verts, r.eggRing.count)
	}
	if r.eggDisc.count > 0 {
		gl.UseProgram(r.fillProg)
		gl.UniformMatrix4fv(r.fillMVP, 1, false, &mvp[0])
		gl.Uniform1f(r.fillSize, size)
		gl.Uniform3f(r.fillRight, right.x, right.y, right.z)
		gl.Uniform3f(r.fillUp, up.x, up.y, up.z)
		gl.Uniform4f(r.fillColor, c.r, c.g, c.b, c.a)
		gl.Uniform1f(r.fillFog, r.fog)
		gl.BindVertexArray(r.eggDisc.vao)
		gl.DrawArraysInstanced(gl.TRIANGLES, 0, r.eggDisc.verts, r.eggDisc.count)
	}
}
