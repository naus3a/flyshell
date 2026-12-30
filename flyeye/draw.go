package main

// The whole of the drawing: one shader, one texture, one buffer.
//
// Everything on screen is a quad sampling the glyph atlas, text and rectangles
// alike, because the atlas has one cell filled in solid. Each call uploads its
// own geometry and draws it, which at a few dozen strings a frame costs
// nothing and keeps this readable.

import (
	"fmt"
	"strings"

	"github.com/go-gl/gl/v3.3-core/gl"
)

const vertexSrc = `#version 330 core
layout(location = 0) in vec2 a_pos;
layout(location = 1) in vec2 a_uv;
uniform vec2 u_res;
out vec2 v_uv;
void main() {
	vec2 p = a_pos / u_res * 2.0 - 1.0;
	gl_Position = vec4(p.x, -p.y, 0.0, 1.0);
	v_uv = a_uv;
}
` + "\x00"

const fragmentSrc = `#version 330 core
in vec2 v_uv;
uniform sampler2D u_tex;
uniform vec4 u_color;
out vec4 frag;
void main() {
	// the atlas holds coverage, so it becomes alpha: the rasteriser's own
	// antialiasing, blended rather than thresholded
	float a = texture(u_tex, v_uv).r * u_color.a;
	if (a <= 0.0) discard;
	frag = vec4(u_color.rgb, a);
}
` + "\x00"

type rgba struct{ r, g, b, a float32 }

var (
	white = rgba{1, 1, 1, 1}
	dim   = rgba{0.35, 0.35, 0.35, 1}
	red   = rgba{0.85, 0.12, 0.12, 1}
)

type renderer struct {
	prog          uint32
	vao           uint32
	posVBO, uvVBO uint32
	tex           uint32
	uRes, uColor  int32
	face          *typeface
	pos, uv       []float32
	w, h          int
}

func compile(src string, kind uint32) (uint32, error) {
	s := gl.CreateShader(kind)
	csrc, free := gl.Strs(src)
	gl.ShaderSource(s, 1, csrc, nil)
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

func newRenderer(f *typeface) (*renderer, error) {
	vs, err := compile(vertexSrc, gl.VERTEX_SHADER)
	if err != nil {
		return nil, err
	}
	fs, err := compile(fragmentSrc, gl.FRAGMENT_SHADER)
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

	r := &renderer{prog: prog, face: f}
	gl.GenVertexArrays(1, &r.vao)
	gl.BindVertexArray(r.vao)

	// two buffers rather than one interleaved, so every attribute starts at
	// offset zero and no pointer arithmetic is needed
	gl.GenBuffers(1, &r.posVBO)
	gl.BindBuffer(gl.ARRAY_BUFFER, r.posVBO)
	gl.EnableVertexAttribArray(0)
	gl.VertexAttribPointer(0, 2, gl.FLOAT, false, 0, nil)

	gl.GenBuffers(1, &r.uvVBO)
	gl.BindBuffer(gl.ARRAY_BUFFER, r.uvVBO)
	gl.EnableVertexAttribArray(1)
	gl.VertexAttribPointer(1, 2, gl.FLOAT, false, 0, nil)

	gl.GenTextures(1, &r.tex)
	gl.BindTexture(gl.TEXTURE_2D, r.tex)
	gl.PixelStorei(gl.UNPACK_ALIGNMENT, 1)
	gl.TexImage2D(gl.TEXTURE_2D, 0, gl.R8, int32(f.w), int32(f.h), 0,
		gl.RED, gl.UNSIGNED_BYTE, gl.Ptr(f.pixels))
	gl.TexParameteri(gl.TEXTURE_2D, gl.TEXTURE_MIN_FILTER, gl.NEAREST)
	gl.TexParameteri(gl.TEXTURE_2D, gl.TEXTURE_MAG_FILTER, gl.NEAREST)
	gl.TexParameteri(gl.TEXTURE_2D, gl.TEXTURE_WRAP_S, gl.CLAMP_TO_EDGE)
	gl.TexParameteri(gl.TEXTURE_2D, gl.TEXTURE_WRAP_T, gl.CLAMP_TO_EDGE)

	r.uRes = gl.GetUniformLocation(prog, gl.Str("u_res\x00"))
	r.uColor = gl.GetUniformLocation(prog, gl.Str("u_color\x00"))
	gl.Uniform1i(gl.GetUniformLocation(prog, gl.Str("u_tex\x00")), 0)

	gl.Enable(gl.BLEND)
	gl.BlendFunc(gl.SRC_ALPHA, gl.ONE_MINUS_SRC_ALPHA)
	return r, nil
}

func (r *renderer) begin(w, h int) {
	r.w, r.h = w, h
	gl.Viewport(0, 0, int32(w), int32(h))
	gl.ClearColor(0, 0, 0, 1)
	gl.Clear(gl.COLOR_BUFFER_BIT)
	gl.UseProgram(r.prog)
	gl.BindVertexArray(r.vao)
	gl.ActiveTexture(gl.TEXTURE0)
	gl.BindTexture(gl.TEXTURE_2D, r.tex)
	gl.Uniform2f(r.uRes, float32(w), float32(h))
}

// quad appends two triangles covering a box, sampling the given cell.
func (r *renderer) quad(x, y, w, h float32, u0, v0, u1, v1 float32) {
	r.pos = append(r.pos,
		x, y, x+w, y, x+w, y+h,
		x, y, x+w, y+h, x, y+h)
	r.uv = append(r.uv,
		u0, v0, u1, v0, u1, v1,
		u0, v0, u1, v1, u0, v1)
}

func (r *renderer) flush(c rgba) {
	if len(r.pos) == 0 {
		return
	}
	gl.Uniform4f(r.uColor, c.r, c.g, c.b, c.a)
	gl.BindBuffer(gl.ARRAY_BUFFER, r.posVBO)
	gl.BufferData(gl.ARRAY_BUFFER, len(r.pos)*4, gl.Ptr(r.pos), gl.STREAM_DRAW)
	gl.BindBuffer(gl.ARRAY_BUFFER, r.uvVBO)
	gl.BufferData(gl.ARRAY_BUFFER, len(r.uv)*4, gl.Ptr(r.uv), gl.STREAM_DRAW)
	gl.DrawArrays(gl.TRIANGLES, 0, int32(len(r.pos)/2))
	r.pos = r.pos[:0]
	r.uv = r.uv[:0]
}

// text draws a string with the top of its line box at x, y. Positions are
// whole pixels, because the glyphs were rasterised at this size and any
// fraction would soften them.
func (r *renderer) text(x, y float32, c rgba, s string) {
	pen := int(x + 0.5)
	top := int(y + 0.5)
	w, h := float32(r.face.cellW), float32(r.face.cellH)
	for i := 0; i < len(s); i++ {
		g := r.face.at(s[i])
		if s[i] != ' ' {
			r.quad(float32(pen+g.offX), float32(top+r.face.ascent+g.offY), w, h, g.u0, g.v0, g.u1, g.v1)
		}
		pen += g.advance
	}
	r.flush(c)
}

func (r *renderer) rect(x, y, w, h float32, c rgba) {
	u0, v0, u1, v1 := r.face.solid()
	r.quad(x, y, w, h, u0, v0, u1, v1)
	r.flush(c)
}
