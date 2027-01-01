// What reaches the screen: lines and letters, both unlit.
//
// Two programs. Lines carry a position and a flat colour, nothing else.
// Letters are quads cut from the font atlas and turned to face the camera,
// so a name stays readable from wherever you are standing while still
// shrinking with distance like everything else in the space.
package main

import (
	"fmt"
	"math"
	"strings"

	"github.com/go-gl/gl/v3.3-core/gl"
)

const lineVert = `#version 330 core
layout(location = 0) in vec3 aPos;
uniform mat4 uMVP;
void main() {
	gl_Position = uMVP * vec4(aPos, 1.0);
}
` + "\x00"

const lineFrag = `#version 330 core
uniform vec4 uColor;
out vec4 fragColor;
void main() {
	fragColor = uColor;
}
` + "\x00"

const textVert = `#version 330 core
layout(location = 0) in vec3 aPos;
layout(location = 1) in vec2 aUV;
uniform mat4 uMVP;
out vec2 vUV;
void main() {
	vUV = aUV;
	gl_Position = uMVP * vec4(aPos, 1.0);
}
` + "\x00"

const textFrag = `#version 330 core
in vec2 vUV;
uniform vec4 uColor;
uniform sampler2D uTex;
out vec4 fragColor;
void main() {
	// the atlas holds coverage, which becomes alpha: no shading anywhere
	fragColor = vec4(uColor.rgb, uColor.a * texture(uTex, vUV).r);
}
` + "\x00"

type rgba struct{ r, g, b, a float32 }

var (
	white = rgba{0.92, 0.92, 0.92, 1}
	dim   = rgba{0.38, 0.38, 0.38, 1}
	red   = rgba{0.85, 0.12, 0.12, 1}
	// the sage of the synapse log in pocketfly, #a3b18a: close to a tinted
	// grey, so it sits in the palette without becoming a second accent
	sage = rgba{0.639, 0.694, 0.541, 1}
	// Dracula purple, #bd93f9: the other accent from pocketfly, kept here for
	// the one folder and the one file she is attending to right now
	dracula = rgba{0.741, 0.576, 0.976, 1}
	// between dim and white, for the tail of a log line: present, but not
	// competing with the verb in front of it
	fade = rgba{0.62, 0.62, 0.62, 1}
)

type renderer struct {
	lineProg, lineVAO, lineVBO uint32
	lineMVP, lineColor         int32
	verts                      []float32 // x,y,z

	textProg, textVAO           uint32
	textPosVBO, textUVVBO, tex  uint32
	textMVP, textColor, textTex int32
	tpos                        []float32 // x,y,z
	tuv                         []float32 // u,v

	// the rings, the cubes and the vertical lines never move: they are
	// uploaded once and drawn with no work on the processor at all. Only the
	// camera-facing parts are rebuilt per frame.
	staticVAO, staticVBO uint32
	staticN              int32
	eggVAO, eggVBO       uint32
	eggN                 int32

	// the structure of the drawing, carried as triangles so it can have
	// width, and drawn again into the glow buffer
	thickProg                                  uint32
	thickMVP, thickRes, thickWidth, thickColor int32
	frame                                      thickBuf
	signs                                      thickBuf

	// One atlas per type size. Text drawn on the screen at a fixed size is
	// rasterised at exactly that size, so a texel is a pixel and the glyphs
	// are as sharp as the face allows. Scaling one big atlas down to 12px,
	// which is what this used to do, is soft whatever font is loaded.
	fontName string
	atlases  map[int]*atlas
	bad      map[int]bool // sizes that would not rasterise, so they are not retried

	face *typeface
	w, h int
}

type atlas struct {
	face *typeface
	tex  uint32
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

func link(vertSrc, fragSrc string) (uint32, error) {
	vs, err := compile(vertSrc, gl.VERTEX_SHADER)
	if err != nil {
		return 0, err
	}
	fs, err := compile(fragSrc, gl.FRAGMENT_SHADER)
	if err != nil {
		return 0, err
	}
	p := gl.CreateProgram()
	gl.AttachShader(p, vs)
	gl.AttachShader(p, fs)
	gl.LinkProgram(p)

	var ok int32
	gl.GetProgramiv(p, gl.LINK_STATUS, &ok)
	if ok == gl.FALSE {
		var n int32
		gl.GetProgramiv(p, gl.INFO_LOG_LENGTH, &n)
		log := strings.Repeat("\x00", int(n)+1)
		gl.GetProgramInfoLog(p, n, nil, gl.Str(log))
		return 0, fmt.Errorf("link: %s", log)
	}
	gl.DeleteShader(vs)
	gl.DeleteShader(fs)
	return p, nil
}

func newRenderer(fontName string, worldPx float64) (*renderer, error) {
	r := &renderer{
		fontName: fontName,
		atlases:  map[int]*atlas{},
		bad:      map[int]bool{},
	}

	var err error
	if r.lineProg, err = link(lineVert, lineFrag); err != nil {
		return nil, err
	}
	gl.GenVertexArrays(1, &r.lineVAO)
	gl.BindVertexArray(r.lineVAO)
	gl.GenBuffers(1, &r.lineVBO)
	gl.BindBuffer(gl.ARRAY_BUFFER, r.lineVBO)
	gl.EnableVertexAttribArray(0)
	gl.VertexAttribPointer(0, 3, gl.FLOAT, false, 0, nil)
	gl.UseProgram(r.lineProg)
	r.lineMVP = gl.GetUniformLocation(r.lineProg, gl.Str("uMVP\x00"))
	r.lineColor = gl.GetUniformLocation(r.lineProg, gl.Str("uColor\x00"))

	gl.GenVertexArrays(1, &r.eggVAO)
	gl.BindVertexArray(r.eggVAO)
	gl.GenBuffers(1, &r.eggVBO)
	gl.BindBuffer(gl.ARRAY_BUFFER, r.eggVBO)
	gl.EnableVertexAttribArray(0)
	gl.VertexAttribPointer(0, 3, gl.FLOAT, false, 0, nil)

	gl.GenVertexArrays(1, &r.staticVAO)
	gl.BindVertexArray(r.staticVAO)
	gl.GenBuffers(1, &r.staticVBO)
	gl.BindBuffer(gl.ARRAY_BUFFER, r.staticVBO)
	gl.EnableVertexAttribArray(0)
	gl.VertexAttribPointer(0, 3, gl.FLOAT, false, 0, nil)

	if r.thickProg, err = link(thickVert, lineFrag); err != nil {
		return nil, err
	}
	gl.UseProgram(r.thickProg)
	r.thickMVP = gl.GetUniformLocation(r.thickProg, gl.Str("uMVP\x00"))
	r.thickRes = gl.GetUniformLocation(r.thickProg, gl.Str("uRes\x00"))
	r.thickWidth = gl.GetUniformLocation(r.thickProg, gl.Str("uWidth\x00"))
	r.thickColor = gl.GetUniformLocation(r.thickProg, gl.Str("uColor\x00"))
	r.frame = r.newThick()
	r.signs = r.newThick()

	if r.textProg, err = link(textVert, textFrag); err != nil {
		return nil, err
	}
	gl.GenVertexArrays(1, &r.textVAO)
	gl.BindVertexArray(r.textVAO)
	// two buffers rather than one interleaved, so both attributes start at
	// offset zero and no pointer arithmetic is needed
	gl.GenBuffers(1, &r.textPosVBO)
	gl.BindBuffer(gl.ARRAY_BUFFER, r.textPosVBO)
	gl.EnableVertexAttribArray(0)
	gl.VertexAttribPointer(0, 3, gl.FLOAT, false, 0, nil)
	gl.GenBuffers(1, &r.textUVVBO)
	gl.BindBuffer(gl.ARRAY_BUFFER, r.textUVVBO)
	gl.EnableVertexAttribArray(1)
	gl.VertexAttribPointer(1, 2, gl.FLOAT, false, 0, nil)

	gl.UseProgram(r.textProg)
	r.textMVP = gl.GetUniformLocation(r.textProg, gl.Str("uMVP\x00"))
	r.textColor = gl.GetUniformLocation(r.textProg, gl.Str("uColor\x00"))
	r.textTex = gl.GetUniformLocation(r.textProg, gl.Str("uTex\x00"))
	gl.Uniform1i(r.textTex, 0)

	gl.Enable(gl.DEPTH_TEST)
	gl.DepthFunc(gl.LESS)
	gl.Enable(gl.BLEND)
	gl.BlendFunc(gl.SRC_ALPHA, gl.ONE_MINUS_SRC_ALPHA)

	// the atlas the world labels use; the panels make their own
	if err := r.use(worldPx); err != nil {
		return nil, err
	}
	return r, nil
}

// begin takes the size and empties the scratch buffers. It deliberately does
// not clear the screen: with the glow on, the base layer is already down by
// the time this is called, and clearing would wipe it.
func (r *renderer) begin(w, h int) {
	r.w, r.h = w, h
	gl.Viewport(0, 0, int32(w), int32(h))
	r.verts = r.verts[:0]
	r.tpos = r.tpos[:0]
	r.tuv = r.tuv[:0]
}

// clear wipes the screen, for when there is no glow to lay down first.
func (r *renderer) clear() {
	gl.BindFramebuffer(gl.FRAMEBUFFER, 0)
	gl.ClearColor(0, 0, 0, 1)
	gl.Clear(gl.COLOR_BUFFER_BIT | gl.DEPTH_BUFFER_BIT)
}

func (r *renderer) line(a, b vec3) {
	r.verts = append(r.verts, a.x, a.y, a.z, b.x, b.y, b.z)
}

// ring is an unfilled circle lying flat on the XZ plane, so it is seen edge
// on from within the plane and whole from above.
func (r *renderer) ring(centre vec3, radius float32) {
	segs := int(radius * 6)
	if segs < 24 {
		segs = 24
	}
	if segs > 160 {
		segs = 160
	}
	prev := vec3{centre.x + radius, centre.y, centre.z}
	for i := 1; i <= segs; i++ {
		a := 2 * math.Pi * float64(i) / float64(segs)
		p := vec3{
			centre.x + radius*float32(math.Cos(a)),
			centre.y,
			centre.z + radius*float32(math.Sin(a)),
		}
		r.line(prev, p)
		prev = p
	}
}

func (r *renderer) box(centre vec3, side float32) {
	h := side / 2
	lo := vec3{centre.x - h, centre.y - h, centre.z - h}
	hi := vec3{centre.x + h, centre.y + h, centre.z + h}
	c := [8]vec3{
		{lo.x, lo.y, lo.z}, {hi.x, lo.y, lo.z}, {hi.x, hi.y, lo.z}, {lo.x, hi.y, lo.z},
		{lo.x, lo.y, hi.z}, {hi.x, lo.y, hi.z}, {hi.x, hi.y, hi.z}, {lo.x, hi.y, hi.z},
	}
	for _, e := range [12][2]int{
		{0, 1}, {1, 2}, {2, 3}, {3, 0},
		{4, 5}, {5, 6}, {6, 7}, {7, 4},
		{0, 4}, {1, 5}, {2, 6}, {3, 7},
	} {
		r.line(c[e[0]], c[e[1]])
	}
}

// label writes a string centred on a point in space, on a quad turned to face
// the camera. right and up come from the camera; scale is world units per
// pixel of the atlas.
func (r *renderer) label(centre vec3, s string, right, up vec3, scale float32) {
	t := r.face
	pen := -float32(t.width(s)) / 2
	// the baseline sits half an ascent below the middle, which puts the ink
	// of ordinary lower-case text on the point rather than above it
	vshift := -float32(t.ascent) / 2

	for i := 0; i < len(s); i++ {
		g := t.at(s[i])
		x0 := pen + float32(g.offX)
		x1 := x0 + float32(t.cellW)
		y0 := -float32(g.offY) + vshift // up is positive here, offY points down
		y1 := y0 - float32(t.cellH)
		pen += float32(g.advance)

		at := func(x, y float32) vec3 {
			return centre.
				add(right.scale(x * scale)).
				add(up.scale(y * scale))
		}
		tl, tr := at(x0, y0), at(x1, y0)
		bl, br := at(x0, y1), at(x1, y1)

		r.tpos = append(r.tpos,
			tl.x, tl.y, tl.z, bl.x, bl.y, bl.z, br.x, br.y, br.z,
			tl.x, tl.y, tl.z, br.x, br.y, br.z, tr.x, tr.y, tr.z)
		r.tuv = append(r.tuv,
			g.u0, g.v0, g.u0, g.v1, g.u1, g.v1,
			g.u0, g.v0, g.u1, g.v1, g.u1, g.v0)
	}
}

func (r *renderer) flushLines(mvp mat4, c rgba) {
	if len(r.verts) == 0 {
		return
	}
	gl.UseProgram(r.lineProg)
	gl.BindVertexArray(r.lineVAO)
	gl.BindBuffer(gl.ARRAY_BUFFER, r.lineVBO)
	gl.BufferData(gl.ARRAY_BUFFER, len(r.verts)*4, gl.Ptr(r.verts), gl.STREAM_DRAW)
	gl.UniformMatrix4fv(r.lineMVP, 1, false, &mvp[0])
	gl.Uniform4f(r.lineColor, c.r, c.g, c.b, c.a)
	gl.DrawArrays(gl.LINES, 0, int32(len(r.verts)/3))
	r.verts = r.verts[:0]
}

func (r *renderer) flushText(mvp mat4, c rgba) {
	if len(r.tpos) == 0 {
		return
	}
	gl.UseProgram(r.textProg)
	gl.BindVertexArray(r.textVAO)
	gl.ActiveTexture(gl.TEXTURE0)
	gl.BindTexture(gl.TEXTURE_2D, r.tex)

	gl.BindBuffer(gl.ARRAY_BUFFER, r.textPosVBO)
	gl.BufferData(gl.ARRAY_BUFFER, len(r.tpos)*4, gl.Ptr(r.tpos), gl.STREAM_DRAW)
	gl.BindBuffer(gl.ARRAY_BUFFER, r.textUVVBO)
	gl.BufferData(gl.ARRAY_BUFFER, len(r.tuv)*4, gl.Ptr(r.tuv), gl.STREAM_DRAW)

	gl.UniformMatrix4fv(r.textMVP, 1, false, &mvp[0])
	gl.Uniform4f(r.textColor, c.r, c.g, c.b, c.a)
	gl.DrawArrays(gl.TRIANGLES, 0, int32(len(r.tpos)/3))
	r.tpos = r.tpos[:0]
	r.tuv = r.tuv[:0]
}

// ---- the overlay ----
//
// The debug panel is drawn in screen pixels with the same two programs: an
// orthographic matrix in place of the camera's, and the atlas's one filled
// cell standing in for a rectangle. Nothing new is needed on the GPU.

// ortho maps pixels to clip space with the origin at the top left and y
// growing downward, which is how the panel is laid out.
func ortho(w, h float32) mat4 {
	var m mat4
	m[0] = 2 / w
	m[5] = -2 / h
	m[10] = -1
	m[12] = -1
	m[13] = 1
	m[15] = 1
	return m
}

func (r *renderer) quad(x0, y0, x1, y1, u0, v0, u1, v1 float32) {
	r.tpos = append(r.tpos,
		x0, y0, 0, x0, y1, 0, x1, y1, 0,
		x0, y0, 0, x1, y1, 0, x1, y0, 0)
	r.tuv = append(r.tuv,
		u0, v0, u0, v1, u1, v1,
		u0, v0, u1, v1, u1, v0)
}

// rect2d fills a rectangle in screen pixels.
func (r *renderer) rect2d(x, y, w, h float32) {
	u0, v0, u1, v1 := r.face.solid()
	r.quad(x, y, x+w, y+h, u0, v0, u1, v1)
}

// text2d writes a string in screen pixels, left aligned, with x, y the top
// left of its line box.
func (r *renderer) text2d(x, y float32, s string, scale float32) {
	t := r.face
	pen := x
	for i := 0; i < len(s); i++ {
		g := t.at(s[i])
		x0 := pen + float32(g.offX)*scale
		y0 := y + float32(t.ascent+g.offY)*scale
		r.quad(x0, y0, x0+float32(t.cellW)*scale, y0+float32(t.cellH)*scale,
			g.u0, g.v0, g.u1, g.v1)
		pen += float32(g.advance) * scale
	}
}

func (r *renderer) widthPx(s string, scale float32) float32 {
	return float32(r.face.width(s)) * scale
}

// overlayOn lifts the depth test so the panel sits above the space.
func (r *renderer) overlayOn()  { gl.Disable(gl.DEPTH_TEST) }
func (r *renderer) overlayOff() { gl.Enable(gl.DEPTH_TEST) }

// triDown is a wireframe triangle with its point downward, turned to face the
// camera. A folder is a sign rather than an object, so unlike a file's cube
// it has no fixed orientation of its own, and never vanishes edge on.
func (r *renderer) triDown(centre vec3, size float32, right, up vec3) {
	h := size / 2
	apex := centre.add(up.scale(-h))
	tl := centre.add(right.scale(-h)).add(up.scale(h))
	tr := centre.add(right.scale(h)).add(up.scale(h))
	r.line(tl, tr)
	r.line(tr, apex)
	r.line(apex, tl)
}

// ---- the part that does not move ----

// setStatic uploads the geometry that only changes when a setting does.
func (r *renderer) setStatic(v []float32) {
	r.staticN = int32(len(v) / 3)
	gl.BindVertexArray(r.staticVAO)
	gl.BindBuffer(gl.ARRAY_BUFFER, r.staticVBO)
	if len(v) == 0 {
		return
	}
	gl.BufferData(gl.ARRAY_BUFFER, len(v)*4, gl.Ptr(v), gl.STATIC_DRAW)
}

// buildStatic gathers the fixed detail: the cubes standing for files. The
// circles and the lines between folders are the frame, and go to their own
// buffer so they can carry width and light.
func (r *renderer) buildStatic(s *scene, c *config) {
	r.verts = r.verts[:0]
	for _, d := range s.discs {
		for _, m := range d.marks {
			if m.kind == markFile {
				r.box(m.at, float32(c.Cube))
			}
		}
	}
	r.setStatic(r.verts)
	r.verts = r.verts[:0]
}

// buildFrame uploads the circles and the vertical lines as widened geometry.
func (r *renderer) buildFrame(s *scene) {
	r.frame.upload(frameLines(s, r), gl.STATIC_DRAW)
}

// buildSigns gathers the triangles. They face the camera, so unlike the rest
// of the frame they have to be rebuilt every frame.
func (r *renderer) buildSigns(s *scene, c *config, right, up vec3) {
	r.verts = r.verts[:0]
	for _, d := range s.discs {
		for _, m := range d.marks {
			switch m.kind {
			case markDir:
				r.triDown(m.at, float32(c.Tri), right, up)
			case markUp:
				r.triUp(m.at, float32(c.Tri), right, up)
			}
		}
	}
	r.signs.upload(r.verts, gl.DYNAMIC_DRAW)
	r.verts = r.verts[:0]
}

func (r *renderer) drawStatic(mvp mat4, c rgba) {
	if r.staticN == 0 {
		return
	}
	gl.UseProgram(r.lineProg)
	gl.BindVertexArray(r.staticVAO)
	gl.UniformMatrix4fv(r.lineMVP, 1, false, &mvp[0])
	gl.Uniform4f(r.lineColor, c.r, c.g, c.b, c.a)
	gl.DrawArrays(gl.LINES, 0, r.staticN)
}

// triUp is the way back out: a triangle pointing at the folder upstairs.
func (r *renderer) triUp(centre vec3, size float32, right, up vec3) {
	h := size / 2
	apex := centre.add(up.scale(h))
	bl := centre.add(right.scale(-h)).add(up.scale(-h))
	br := centre.add(right.scale(h)).add(up.scale(-h))
	r.line(bl, br)
	r.line(br, apex)
	r.line(apex, bl)
}

// sphere is a wireframe egg: three great circles, one in each plane. Enough
// to read as a ball from any angle, and nothing more.
func (r *renderer) sphere(centre vec3, radius float32, segs int) {
	for axis := 0; axis < 3; axis++ {
		var prev vec3
		for i := 0; i <= segs; i++ {
			a := 2 * math.Pi * float64(i) / float64(segs)
			c := float32(math.Cos(a)) * radius
			s := float32(math.Sin(a)) * radius
			var p vec3
			switch axis {
			case 0:
				p = vec3{centre.x + c, centre.y + s, centre.z}
			case 1:
				p = vec3{centre.x + c, centre.y, centre.z + s}
			default:
				p = vec3{centre.x, centre.y + c, centre.z + s}
			}
			if i > 0 {
				r.line(prev, p)
			}
			prev = p
		}
	}
}

// ---- the eggs, which get a buffer of their own ----
//
// They are fixed geometry like the rings, but kept apart so they can be
// coloured, dimmed or animated without touching anything else.

func (r *renderer) buildEggs(s *scene, c *config) {
	r.verts = r.verts[:0]
	for _, d := range s.discs {
		for _, e := range d.eggs {
			r.sphere(e, float32(c.Egg), 14)
		}
	}
	r.eggN = int32(len(r.verts) / 3)
	gl.BindVertexArray(r.eggVAO)
	gl.BindBuffer(gl.ARRAY_BUFFER, r.eggVBO)
	if len(r.verts) > 0 {
		gl.BufferData(gl.ARRAY_BUFFER, len(r.verts)*4, gl.Ptr(r.verts), gl.STATIC_DRAW)
	}
	r.verts = r.verts[:0]
}

func (r *renderer) drawEggs(mvp mat4, c rgba) {
	if r.eggN == 0 {
		return
	}
	gl.UseProgram(r.lineProg)
	gl.BindVertexArray(r.eggVAO)
	gl.UniformMatrix4fv(r.lineMVP, 1, false, &mvp[0])
	gl.Uniform4f(r.lineColor, c.r, c.g, c.b, c.a)
	gl.DrawArrays(gl.LINES, 0, r.eggN)
}

// use selects the atlas for a line height of px screen pixels, making it if
// this is the first time that size has been asked for. Everything drawn after
// it, until the next call, comes from that atlas.
//
// The face is rasterised twice: once to find out how tall its lines come out
// at a given size, then again at a size corrected so that a line is px tall.
// That makes the scale factor the callers apply come out at one, which is the
// whole point of having more than one atlas.
func (r *renderer) use(px float64) error {
	key := int(px + 0.5)
	if key < 6 {
		key = 6
	}
	if a, ok := r.atlases[key]; ok {
		r.face, r.tex = a.face, a.tex
		return nil
	}
	if r.bad[key] {
		return nil // already tried and failed: keep whatever is current
	}

	f, err := newTypeface(r.fontName, float64(key))
	if err != nil {
		r.bad[key] = true
		if r.face != nil {
			return nil
		}
		return err
	}
	if f.line > 0 && f.line != key {
		if adj, err2 := newTypeface(r.fontName, fitSize(float64(key), float64(key), float64(f.line))); err2 == nil {
			f = adj
		}
	}

	var tex uint32
	gl.GenTextures(1, &tex)
	gl.BindTexture(gl.TEXTURE_2D, tex)
	gl.PixelStorei(gl.UNPACK_ALIGNMENT, 1) // one byte per texel, rows unpadded
	gl.TexImage2D(gl.TEXTURE_2D, 0, gl.R8, int32(f.w), int32(f.h), 0,
		gl.RED, gl.UNSIGNED_BYTE, gl.Ptr(f.pixels))
	gl.TexParameteri(gl.TEXTURE_2D, gl.TEXTURE_MIN_FILTER, gl.LINEAR)
	gl.TexParameteri(gl.TEXTURE_2D, gl.TEXTURE_MAG_FILTER, gl.LINEAR)
	gl.TexParameteri(gl.TEXTURE_2D, gl.TEXTURE_WRAP_S, gl.CLAMP_TO_EDGE)
	gl.TexParameteri(gl.TEXTURE_2D, gl.TEXTURE_WRAP_T, gl.CLAMP_TO_EDGE)

	r.atlases[key] = &atlas{face: f, tex: tex}
	r.face, r.tex = f, tex
	return nil
}

// fitSize is the size to rasterise at so that a line of text comes out want
// pixels tall, given that rasterising at "at" produced a line of "line".
// Line height is very nearly proportional to size, so one correction lands
// close enough that the scale the callers apply is one.
func fitSize(want, at, line float64) float64 {
	if line <= 0 {
		return at
	}
	return at * want / line
}
