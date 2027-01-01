// The glow.
//
// The frame of the drawing is rendered once more into a small offscreen
// buffer, blurred in two passes, and laid down as the base layer before any
// sharp geometry goes on top. Blurring at half resolution is both cheaper and
// softer: the same nine taps reach twice as far across the picture.
package main

import (
	"fmt"

	"github.com/go-gl/gl/v3.3-core/gl"
)

const quadVert = `#version 330 core
layout(location = 0) in vec2 aPos;
out vec2 vUV;
void main() {
	vUV = aPos * 0.5 + 0.5;
	gl_Position = vec4(aPos, 0.0, 1.0);
}
` + "\x00"

const blurFrag = `#version 330 core
in vec2 vUV;
uniform sampler2D uTex;
uniform vec2 uStep;
out vec4 fragColor;
void main() {
	// a nine tap gaussian, separable: this runs once across and once down
	float w[5] = float[](0.2270270270, 0.1945945946, 0.1216216216,
	                     0.0540540541, 0.0162162162);
	vec4 c = texture(uTex, vUV) * w[0];
	for (int i = 1; i < 5; i++) {
		c += texture(uTex, vUV + uStep * float(i)) * w[i];
		c += texture(uTex, vUV - uStep * float(i)) * w[i];
	}
	fragColor = c;
}
` + "\x00"

// The ground the whole thing sits on: a radial fall-off from the middle,
// dark enough that the white lines still carry the picture. The hue is here
// and nowhere else, so this is the line to change to re-tint the space.
const bgFrag = `#version 330 core
in vec2 vUV;
uniform float uStrength;
uniform float uSpread;
uniform float uAspect;
uniform float uHorizon;
uniform float uHaze;
uniform float uTanHalf;
uniform vec3 uFwd;
uniform vec3 uRight;
uniform vec3 uUp;
uniform sampler2D uSky;
uniform float uTrees;
out vec4 fragColor;
void main() {
	// a true circle rather than an ellipse stretched to the window, measured
	// out to the corner so the fall-off always lands at the same place
	vec2 d = (vUV - 0.5) * vec2(uAspect, 1.0);
	float r = clamp(length(d) / length(vec2(uAspect, 1.0) * 0.5), 0.0, 1.0);

	vec3 core = vec3(0.039, 0.051, 0.078); // a cold near-black
	float vign = 1.0 - pow(r, uSpread);    // one in the middle, nought at the corner
	vec3 col = core * vign;

	if (uHorizon > 0.0) {
		// the ray this pixel looks along, rebuilt from the camera's frame
		vec2 ndc = vUV * 2.0 - 1.0;
		vec3 dir = normalize(uFwd
			+ uRight * (ndc.x * uTanHalf * uAspect)
			+ uUp * (ndc.y * uTanHalf));

		// An endless flat plane puts its horizon at eye level whatever the
		// height you watch it from, which is exactly where the ray stops
		// rising. So the band needs nothing but the ray: it lies down and
		// tips as she does, with no horizon height to set and nothing to
		// keep in step with where the tree happens to be.
		float h = dir.y;
		float band = exp(-(h * h) / max(uHaze * uHaze, 1e-6));

		// and a little more light under the line than over it, because the
		// world is down there and the emptiness is up
		float under = smoothstep(0.0, -uHaze * 2.0, h) * 0.35;

		// held back toward the corners so it sits inside the vignette
		// instead of lying on top of it
		vec3 haze = vec3(0.16, 0.21, 0.30);
		col += haze * (band + under) * uHorizon * mix(0.45, 1.0, vign);

		if (uTrees > 0.0) {
			// The bearing the eye looks along, which is the only thing a
			// far vertical's place on the screen depends on. One fetch
			// answers for every vertical at that bearing, so the count
			// costs nothing here; it was all paid at startup.
			float bearing = atan(dir.x, dir.z);
			float mass = texture(uSky, vec2(bearing * 0.15915494 + 0.5, 0.5)).r;

			// No fall-off with height. A line that far off runs the whole
			// way up the frame, and anything else leaves a bare band
			// across the top. Verticals converging on the zenith as she
			// looks up is what they really do.
			col += haze * mass * uTrees * mix(0.45, 1.0, vign);
		}
	}

	fragColor = vec4(col * uStrength, 1.0);
}
` + "\x00"

const compFrag = `#version 330 core
in vec2 vUV;
uniform sampler2D uTex;
uniform float uStrength;
out vec4 fragColor;
void main() {
	fragColor = vec4(texture(uTex, vUV).rgb * uStrength, 1.0);
}
` + "\x00"

type glow struct {
	fbo  [2]uint32
	tex  [2]uint32
	w, h int32

	quadVAO, quadVBO uint32
	blurProg         uint32
	blurTex, blurStp int32
	compProg         uint32
	compTex, compStr int32

	bgProg                       uint32
	bgStr, bgSpread, bgAspect    int32
	bgHorizon, bgHaze, bgTanHalf int32
	bgFwd, bgRight, bgUp         int32
	bgSky, bgTrees               int32
	skyTex                       uint32
}

const glowDivisor = 2 // the glow is worked out at half the window's size

func newGlow() (*glow, error) {
	g := &glow{}

	var err error
	if g.blurProg, err = link(quadVert, blurFrag); err != nil {
		return nil, fmt.Errorf("blur: %w", err)
	}
	gl.UseProgram(g.blurProg)
	g.blurTex = gl.GetUniformLocation(g.blurProg, gl.Str("uTex\x00"))
	g.blurStp = gl.GetUniformLocation(g.blurProg, gl.Str("uStep\x00"))
	gl.Uniform1i(g.blurTex, 0)

	if g.compProg, err = link(quadVert, compFrag); err != nil {
		return nil, fmt.Errorf("composite: %w", err)
	}
	gl.UseProgram(g.compProg)
	g.compTex = gl.GetUniformLocation(g.compProg, gl.Str("uTex\x00"))
	g.compStr = gl.GetUniformLocation(g.compProg, gl.Str("uStrength\x00"))
	gl.Uniform1i(g.compTex, 0)

	if g.bgProg, err = link(quadVert, bgFrag); err != nil {
		return nil, fmt.Errorf("background: %w", err)
	}
	gl.UseProgram(g.bgProg)
	g.bgStr = gl.GetUniformLocation(g.bgProg, gl.Str("uStrength\x00"))
	g.bgSpread = gl.GetUniformLocation(g.bgProg, gl.Str("uSpread\x00"))
	g.bgAspect = gl.GetUniformLocation(g.bgProg, gl.Str("uAspect\x00"))
	g.bgHorizon = gl.GetUniformLocation(g.bgProg, gl.Str("uHorizon\x00"))
	g.bgHaze = gl.GetUniformLocation(g.bgProg, gl.Str("uHaze\x00"))
	g.bgTanHalf = gl.GetUniformLocation(g.bgProg, gl.Str("uTanHalf\x00"))
	g.bgFwd = gl.GetUniformLocation(g.bgProg, gl.Str("uFwd\x00"))
	g.bgRight = gl.GetUniformLocation(g.bgProg, gl.Str("uRight\x00"))
	g.bgUp = gl.GetUniformLocation(g.bgProg, gl.Str("uUp\x00"))
	g.bgSky = gl.GetUniformLocation(g.bgProg, gl.Str("uSky\x00"))
	g.bgTrees = gl.GetUniformLocation(g.bgProg, gl.Str("uTrees\x00"))

	// one triangle strip covering the screen, in clip space already
	quad := []float32{-1, -1, 1, -1, -1, 1, 1, 1}
	gl.GenVertexArrays(1, &g.quadVAO)
	gl.BindVertexArray(g.quadVAO)
	gl.GenBuffers(1, &g.quadVBO)
	gl.BindBuffer(gl.ARRAY_BUFFER, g.quadVBO)
	gl.BufferData(gl.ARRAY_BUFFER, len(quad)*4, gl.Ptr(quad), gl.STATIC_DRAW)
	gl.EnableVertexAttribArray(0)
	gl.VertexAttribPointer(0, 2, gl.FLOAT, false, 0, nil)

	gl.GenFramebuffers(2, &g.fbo[0])
	gl.GenTextures(2, &g.tex[0])
	return g, nil
}

// resize rebuilds the buffers when the window changes. It does nothing if the
// size is already right, so it is safe to call every frame.
func (g *glow) resize(w, h int) error {
	nw, nh := int32(w/glowDivisor), int32(h/glowDivisor)
	if nw < 1 {
		nw = 1
	}
	if nh < 1 {
		nh = 1
	}
	if nw == g.w && nh == g.h {
		return nil
	}
	g.w, g.h = nw, nh

	for i := 0; i < 2; i++ {
		gl.BindTexture(gl.TEXTURE_2D, g.tex[i])
		gl.TexImage2D(gl.TEXTURE_2D, 0, gl.RGBA, nw, nh, 0,
			gl.RGBA, gl.UNSIGNED_BYTE, nil)
		gl.TexParameteri(gl.TEXTURE_2D, gl.TEXTURE_MIN_FILTER, gl.LINEAR)
		gl.TexParameteri(gl.TEXTURE_2D, gl.TEXTURE_MAG_FILTER, gl.LINEAR)
		// clamping matters: without it the blur wraps light round the edges
		gl.TexParameteri(gl.TEXTURE_2D, gl.TEXTURE_WRAP_S, gl.CLAMP_TO_EDGE)
		gl.TexParameteri(gl.TEXTURE_2D, gl.TEXTURE_WRAP_T, gl.CLAMP_TO_EDGE)

		gl.BindFramebuffer(gl.FRAMEBUFFER, g.fbo[i])
		gl.FramebufferTexture2D(gl.FRAMEBUFFER, gl.COLOR_ATTACHMENT0,
			gl.TEXTURE_2D, g.tex[i], 0)
		if st := gl.CheckFramebufferStatus(gl.FRAMEBUFFER); st != gl.FRAMEBUFFER_COMPLETE {
			gl.BindFramebuffer(gl.FRAMEBUFFER, 0)
			return fmt.Errorf("glow buffer %d is not usable (0x%x)", i, st)
		}
	}
	gl.BindFramebuffer(gl.FRAMEBUFFER, 0)
	return nil
}

// begin points drawing at the glow buffer and clears it.
func (g *glow) begin() {
	gl.BindFramebuffer(gl.FRAMEBUFFER, g.fbo[0])
	gl.Viewport(0, 0, g.w, g.h)
	gl.ClearColor(0, 0, 0, 1)
	gl.Clear(gl.COLOR_BUFFER_BIT)
	gl.Disable(gl.DEPTH_TEST) // the glow has no depth of its own
}

// blur runs the two passes, radius in texels of the small buffer, and leaves
// the result in tex[0]. More than one round widens it further.
func (g *glow) blur(rounds int, radius float32) {
	gl.UseProgram(g.blurProg)
	gl.BindVertexArray(g.quadVAO)
	gl.ActiveTexture(gl.TEXTURE0)
	if rounds < 1 {
		rounds = 1
	}
	for i := 0; i < rounds; i++ {
		// across, into 1
		gl.BindFramebuffer(gl.FRAMEBUFFER, g.fbo[1])
		gl.BindTexture(gl.TEXTURE_2D, g.tex[0])
		gl.Uniform2f(g.blurStp, radius/float32(g.w), 0)
		gl.DrawArrays(gl.TRIANGLE_STRIP, 0, 4)
		// and down, back into 0
		gl.BindFramebuffer(gl.FRAMEBUFFER, g.fbo[0])
		gl.BindTexture(gl.TEXTURE_2D, g.tex[1])
		gl.Uniform2f(g.blurStp, 0, radius/float32(g.h))
		gl.DrawArrays(gl.TRIANGLE_STRIP, 0, 4)
	}
}

// background clears the window and lays the gradient down. It always runs, so
// it is also what clears the screen: at a strength of zero it simply draws
// black, which is what a bare clear would have done anyway.
// sky is everything the ground pass needs. It travels as one value because
// the horizon is only correct when the frame it is rebuilt from is the frame
// the world is being drawn with, and splitting them invites the two to drift.
type sky struct {
	strength, spread float32
	aspect, tanHalf  float32
	horizon, haze    float32
	trees            float32
	fwd, right, up   vec3
}

func (g *glow) background(w, h int, s sky) {
	gl.BindFramebuffer(gl.FRAMEBUFFER, 0)
	gl.Viewport(0, 0, int32(w), int32(h))
	gl.ClearColor(0, 0, 0, 1)
	gl.Clear(gl.COLOR_BUFFER_BIT | gl.DEPTH_BUFFER_BIT)

	gl.Disable(gl.DEPTH_TEST)
	gl.Disable(gl.BLEND) // the ground is written, not mixed into anything
	gl.UseProgram(g.bgProg)
	gl.BindVertexArray(g.quadVAO)
	gl.Uniform1f(g.bgStr, s.strength)
	gl.Uniform1f(g.bgSpread, s.spread)
	gl.Uniform1f(g.bgAspect, s.aspect)
	gl.Uniform1f(g.bgHorizon, s.horizon)
	gl.Uniform1f(g.bgHaze, s.haze)
	gl.Uniform1f(g.bgTanHalf, s.tanHalf)
	gl.Uniform3f(g.bgFwd, s.fwd.x, s.fwd.y, s.fwd.z)
	gl.Uniform3f(g.bgRight, s.right.x, s.right.y, s.right.z)
	gl.Uniform3f(g.bgUp, s.up.x, s.up.y, s.up.z)
	gl.Uniform1f(g.bgTrees, s.trees)
	gl.ActiveTexture(gl.TEXTURE0)
	gl.BindTexture(gl.TEXTURE_2D, g.skyTex)
	gl.Uniform1i(g.bgSky, 0)
	gl.DrawArrays(gl.TRIANGLE_STRIP, 0, 4)
	gl.Enable(gl.BLEND)
}

// composite adds the blurred frame over the ground. It adds rather than
// replaces, so the gradient shows through wherever the glow is dark.
func (g *glow) composite(w, h int, strength float32) {
	gl.BindFramebuffer(gl.FRAMEBUFFER, 0)
	gl.Viewport(0, 0, int32(w), int32(h))

	gl.BlendFunc(gl.ONE, gl.ONE)
	gl.UseProgram(g.compProg)
	gl.BindVertexArray(g.quadVAO)
	gl.ActiveTexture(gl.TEXTURE0)
	gl.BindTexture(gl.TEXTURE_2D, g.tex[0])
	gl.Uniform1f(g.compStr, strength)
	gl.DrawArrays(gl.TRIANGLE_STRIP, 0, 4)
	gl.BlendFunc(gl.SRC_ALPHA, gl.ONE_MINUS_SRC_ALPHA)
}

// ready hands drawing back to the scene, with depth testing on and only the
// depth buffer cleared: the ground and the glow must survive.
func (g *glow) ready() {
	gl.Enable(gl.DEPTH_TEST)
	gl.Clear(gl.DEPTH_BUFFER_BIT)
}
