// Lines with width.
//
// glLineWidth above 1 does nothing in a 3.3 core profile on macOS, so a thick
// line has to be geometry. Each segment becomes two triangles, widened in the
// vertex shader along the screen-space perpendicular, which keeps its weight
// constant however far away it is: a ring at the bottom of the tree is drawn
// as heavily as one at the top.
package main

import (
	"github.com/go-gl/gl/v3.3-core/gl"
)

const thickVert = `#version 330 core
layout(location = 0) in vec3 aPos;
layout(location = 1) in vec3 aOther;
layout(location = 2) in float aSide;
uniform mat4 uMVP;
uniform vec2 uRes;
uniform float uWidth;
out float vDist;
void main() {
	vec4 pa = uMVP * vec4(aPos, 1.0);
	vec4 pb = uMVP * vec4(aOther, 1.0);

	// both ends in pixels, so the width can be set in pixels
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

// expand turns a list of line segments into the six vertices a pair of
// triangles needs, each carrying its own end, the far end, and which side of
// the line it sits on.
func expand(seg []float32) (pos, other, side []float32) {
	n := len(seg) / 6 // three floats a point, two points a segment
	pos = make([]float32, 0, n*18)
	other = make([]float32, 0, n*18)
	side = make([]float32, 0, n*6)

	for i := 0; i < n; i++ {
		s := seg[i*6:]
		ax, ay, az := s[0], s[1], s[2]
		bx, by, bz := s[3], s[4], s[5]

		// The quad's corners, going round, are A-n, A+n, B+n, B-n. Both
		// triangles must be cut from the SAME diagonal, A-n to B+n:
		//
		//	A-n, A+n, B+n   and   A-n, B+n, B-n
		//
		// Taking one from each diagonal looks plausible and leaves a hole
		// down the middle of every line.
		//
		// A vertex that carries the far end first has its perpendicular
		// reversed, since the shader works it out from pos to other, so the
		// side it asks for is flipped to compensate.
		ends := [6][2][3]float32{
			{{ax, ay, az}, {bx, by, bz}}, // A-n
			{{ax, ay, az}, {bx, by, bz}}, // A+n
			{{bx, by, bz}, {ax, ay, az}}, // B+n
			{{ax, ay, az}, {bx, by, bz}}, // A-n
			{{bx, by, bz}, {ax, ay, az}}, // B+n
			{{bx, by, bz}, {ax, ay, az}}, // B-n
		}
		sides := [6]float32{-1, +1, -1, -1, -1, +1}
		for v := 0; v < 6; v++ {
			pos = append(pos, ends[v][0][0], ends[v][0][1], ends[v][0][2])
			other = append(other, ends[v][1][0], ends[v][1][1], ends[v][1][2])
			side = append(side, sides[v])
		}
	}
	return pos, other, side
}

// thickBuf is one set of segments held on the card, ready to draw.
type thickBuf struct {
	vao                   uint32
	posVBO, othVBO, sdVBO uint32
	n                     int32
}

func (r *renderer) newThick() thickBuf {
	var t thickBuf
	gl.GenVertexArrays(1, &t.vao)
	gl.BindVertexArray(t.vao)
	for i, vbo := range []*uint32{&t.posVBO, &t.othVBO, &t.sdVBO} {
		gl.GenBuffers(1, vbo)
		gl.BindBuffer(gl.ARRAY_BUFFER, *vbo)
		gl.EnableVertexAttribArray(uint32(i))
		size := int32(3)
		if i == 2 {
			size = 1
		}
		gl.VertexAttribPointer(uint32(i), size, gl.FLOAT, false, 0, nil)
	}
	return t
}

func (t *thickBuf) upload(seg []float32, usage uint32) {
	pos, oth, sd := expand(seg)
	t.n = int32(len(pos) / 3)
	gl.BindVertexArray(t.vao)
	if t.n == 0 {
		return
	}
	for _, p := range []struct {
		vbo uint32
		d   []float32
	}{{t.posVBO, pos}, {t.othVBO, oth}, {t.sdVBO, sd}} {
		gl.BindBuffer(gl.ARRAY_BUFFER, p.vbo)
		gl.BufferData(gl.ARRAY_BUFFER, len(p.d)*4, gl.Ptr(p.d), usage)
	}
}

func (r *renderer) drawThick(t *thickBuf, mvp mat4, c rgba, width float32) {
	if t.n == 0 {
		return
	}
	gl.UseProgram(r.thickProg)
	gl.BindVertexArray(t.vao)
	gl.UniformMatrix4fv(r.thickMVP, 1, false, &mvp[0])
	gl.Uniform2f(r.thickRes, float32(r.w), float32(r.h))
	gl.Uniform1f(r.thickWidth, width)
	gl.Uniform4f(r.thickColor, c.r, c.g, c.b, c.a)
	gl.Uniform1f(r.thickFog, r.fog)
	gl.DrawArrays(gl.TRIANGLES, 0, t.n)
}

// frameLines is the structure of the drawing: the circles and the lines that
// join a folder to the ones below it. These carry the weight and the glow;
// everything else is drawn thin on top.
func frameLines(s *scene, r *renderer) []float32 {
	r.verts = r.verts[:0]
	for _, d := range s.discs {
		r.ring(d.centre, d.radius)
	}
	for _, dp := range s.drops {
		r.line(dp[0], dp[1])
	}
	out := append([]float32(nil), r.verts...)
	r.verts = r.verts[:0]
	return out
}
