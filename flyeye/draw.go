// Lines in space, unlit. One shader, one buffer, no texture, no shading
// model: a vertex is a position and that is all, so what reaches the screen
// is only where things are.
package main

import (
	"fmt"
	"strings"

	"github.com/go-gl/gl/v3.3-core/gl"
)

const vertSrc = `#version 330 core
layout(location = 0) in vec3 aPos;
uniform mat4 uMVP;
void main() {
	gl_Position = uMVP * vec4(aPos, 1.0);
}
` + "\x00"

const fragSrc = `#version 330 core
uniform vec4 uColor;
out vec4 fragColor;
void main() {
	fragColor = uColor;
}
` + "\x00"

type rgba struct{ r, g, b, a float32 }

var (
	white = rgba{0.92, 0.92, 0.92, 1}
	dim   = rgba{0.38, 0.38, 0.38, 1}
	red   = rgba{0.85, 0.12, 0.12, 1}
)

type renderer struct {
	prog         uint32
	vao, vbo     uint32
	uMVP, uColor int32
	verts        []float32 // x,y,z triples, cleared every flush
	w, h         int
}

func compile(src string, kind uint32) (uint32, error) {
	s := gl.CreateShader(kind)
	cs, free := gl.Strs(src)
	gl.ShaderSource(s, 1, cs, nil)
	free()
	gl.CompileShader(s)

	var ok int32
	gl.GetShaderiv(s, gl.COMPILE_STATUS, &ok)
	if ok == gl.FALSE {
		var n int32
		gl.GetShaderiv(s, gl.INFO_LOG_LENGTH, &n)
		log := strings.Repeat("\x00", int(n)+1)
		gl.GetShaderInfoLog(s, n, nil, gl.Str(log))
		return 0, fmt.Errorf("shader: %s", log)
	}
	return s, nil
}

func newRenderer() (*renderer, error) {
	vs, err := compile(vertSrc, gl.VERTEX_SHADER)
	if err != nil {
		return nil, err
	}
	fs, err := compile(fragSrc, gl.FRAGMENT_SHADER)
	if err != nil {
		return nil, err
	}

	prog := gl.CreateProgram()
	gl.AttachShader(prog, vs)
	gl.AttachShader(prog, fs)
	gl.LinkProgram(prog)

	var ok int32
	gl.GetProgramiv(prog, gl.LINK_STATUS, &ok)
	if ok == gl.FALSE {
		var n int32
		gl.GetProgramiv(prog, gl.INFO_LOG_LENGTH, &n)
		log := strings.Repeat("\x00", int(n)+1)
		gl.GetProgramInfoLog(prog, n, nil, gl.Str(log))
		return nil, fmt.Errorf("link: %s", log)
	}
	gl.DeleteShader(vs)
	gl.DeleteShader(fs)

	r := &renderer{prog: prog}
	gl.GenVertexArrays(1, &r.vao)
	gl.BindVertexArray(r.vao)
	gl.GenBuffers(1, &r.vbo)
	gl.BindBuffer(gl.ARRAY_BUFFER, r.vbo)
	gl.EnableVertexAttribArray(0)
	gl.VertexAttribPointer(0, 3, gl.FLOAT, false, 0, nil)

	gl.UseProgram(prog)
	r.uMVP = gl.GetUniformLocation(prog, gl.Str("uMVP\x00"))
	r.uColor = gl.GetUniformLocation(prog, gl.Str("uColor\x00"))

	gl.Enable(gl.DEPTH_TEST)
	gl.DepthFunc(gl.LESS)
	return r, nil
}

// begin clears the frame and takes the framebuffer size, which on a retina
// screen is larger than the window.
func (r *renderer) begin(w, h int) {
	r.w, r.h = w, h
	gl.Viewport(0, 0, int32(w), int32(h))
	gl.ClearColor(0, 0, 0, 1)
	gl.Clear(gl.COLOR_BUFFER_BIT | gl.DEPTH_BUFFER_BIT)
	r.verts = r.verts[:0]
}

func (r *renderer) line(a, b vec3) {
	r.verts = append(r.verts, a.x, a.y, a.z, b.x, b.y, b.z)
}

// box draws the twelve edges of an axis-aligned cube.
func (r *renderer) box(centre vec3, side float32) {
	h := side / 2
	lo := vec3{centre.x - h, centre.y - h, centre.z - h}
	hi := vec3{centre.x + h, centre.y + h, centre.z + h}

	c := [8]vec3{
		{lo.x, lo.y, lo.z}, {hi.x, lo.y, lo.z}, {hi.x, hi.y, lo.z}, {lo.x, hi.y, lo.z},
		{lo.x, lo.y, hi.z}, {hi.x, lo.y, hi.z}, {hi.x, hi.y, hi.z}, {lo.x, hi.y, hi.z},
	}
	edges := [12][2]int{
		{0, 1}, {1, 2}, {2, 3}, {3, 0}, // the far face
		{4, 5}, {5, 6}, {6, 7}, {7, 4}, // the near face
		{0, 4}, {1, 5}, {2, 6}, {3, 7}, // and the four between them
	}
	for _, e := range edges {
		r.line(c[e[0]], c[e[1]])
	}
}

// flush sends everything queued since begin as one draw.
func (r *renderer) flush(mvp mat4, c rgba) {
	if len(r.verts) == 0 {
		return
	}
	gl.UseProgram(r.prog)
	gl.BindVertexArray(r.vao)
	gl.BindBuffer(gl.ARRAY_BUFFER, r.vbo)
	gl.BufferData(gl.ARRAY_BUFFER, len(r.verts)*4, gl.Ptr(r.verts), gl.STREAM_DRAW)

	gl.UniformMatrix4fv(r.uMVP, 1, false, &mvp[0])
	gl.Uniform4f(r.uColor, c.r, c.g, c.b, c.a)
	gl.DrawArrays(gl.LINES, 0, int32(len(r.verts)/3))
	r.verts = r.verts[:0]
}