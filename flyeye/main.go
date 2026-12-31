// flyeye draws the tree flyshell lives in, in OpenGL.
//
//	flyeye -nest ./_sandbox
//	flyeye -nest ./_sandbox -windowed
//
// Folders are unfilled circles lying flat on the XZ plane, sized by how much
// they hold and named at their centre. No fly yet.
//
// d opens the debug panel, where navigation is switched on and everything
// tunable can be typed into and saved. Escape backs out; Escape or Q with
// nothing open closes the window.
package main

import (
	"flag"
	"fmt"
	"math"
	"os"
	"runtime"

	"github.com/go-gl/gl/v3.3-core/gl"
	"github.com/go-gl/glfw/v3.3/glfw"
)

func init() {
	// GLFW must be driven from the thread it was initialised on
	runtime.LockOSThread()
}

func die(err error) {
	fmt.Fprintln(os.Stderr, "flyeye:", err)
	os.Exit(1)
}

func main() {
	windowed := flag.Bool("windowed", false, "a window instead of the whole screen")
	width := flag.Int("w", 1280, "window width, with -windowed")
	height := flag.Int("h", 720, "window height, with -windowed")
	nest := flag.String("nest", "", "the tree she lives in: mapped on start")
	maxNodes := flag.Int("max-nodes", 500000, "stop mapping after this many entries")
	confPath := flag.String("config", "config.json", "settings, written by the debug panel")
	fontName := flag.String("font", "mono", "mono or regular, both built in, or the path of a TTF or OTF")
	uiPx := flag.Float64("ui", 13, "debug panel type size, in points")

	// these mirror the settings, and only override the file when actually given
	d := defaults()
	nav := flag.Bool("nav", d.Nav, "start with navigation on")
	speed := flag.Float64("speed", d.Speed, "camera units per second on the arrow keys")
	sens := flag.Float64("look", d.Look, "camera radians per pixel of mouse")
	fov := flag.Float64("fov", d.Fov, "vertical field of view, in degrees")
	textH := flag.Float64("text", d.Text, "world height of a line of type")
	minR := flag.Float64("min-radius", d.MinRadius, "radius of a folder holding nothing")
	perElem := flag.Float64("per-elem", d.PerElem, "radius added per thing a folder holds")
	pad := flag.Float64("pad", d.Pad, "room around the largest circle, as a fraction of it")
	jitter := flag.Float64("jitter", d.Jitter, "how far a folder may wander off its cell, 0 to 1")
	byArea := flag.Bool("area", d.Area, "count sets the area instead of the radius")
	lift := flag.Float64("lift", d.Lift, "how far above the circle its contents sit")
	cube := flag.Float64("cube", d.Cube, "side of the cube standing for a file")
	tri := flag.Float64("tri", d.Tri, "size of the triangle standing for a subfolder")
	fileText := flag.Float64("file-text", d.FileText, "world height of a filename")
	flag.Parse()

	cfg, found, err := loadConfig(*confPath)
	if err != nil {
		die(err)
	}
	cfg.fromFlags(map[string]any{
		"nav": nav, "speed": speed, "look": sens, "fov": fov, "text": textH,
		"min-radius": minR, "per-elem": perElem, "pad": pad, "jitter": jitter,
		"area": byArea, "lift": lift, "cube": cube, "tri": tri,
		"file-text": fileText,
	})
	if found {
		fmt.Fprintf(os.Stderr, "# settings from %s\n", *confPath)
	}

	// the tree is mapped before the window opens: if the nest is wrong, that
	// should be said plainly rather than behind a black screen
	if *nest == "" {
		die(fmt.Errorf("-nest is required: there is nothing to draw without a tree"))
	}
	t, err := walk(*nest, *maxNodes)
	if err != nil {
		die(err)
	}
	fmt.Fprintf(os.Stderr, "# %s: %d entries, %d dirs, %d files, %d deep\n",
		t.root.path, t.nodes, t.dirs, t.files, t.deepest)
	if t.clipped {
		fmt.Fprintf(os.Stderr, "# stopped at -max-nodes %d: the picture is partial\n", *maxNodes)
	}

	level := arrange(dirsOf(t.root), vec3{0, 0, 0}, lookOf(cfg))
	fmt.Fprintf(os.Stderr, "# %d folders at the root level\n", len(level))

	if err := glfw.Init(); err != nil {
		die(err)
	}
	defer glfw.Terminate()

	glfw.WindowHint(glfw.ContextVersionMajor, 3)
	glfw.WindowHint(glfw.ContextVersionMinor, 3)
	glfw.WindowHint(glfw.OpenGLProfile, glfw.OpenGLCoreProfile)
	glfw.WindowHint(glfw.OpenGLForwardCompatible, glfw.True) // required on macOS
	glfw.WindowHint(glfw.Samples, 0)                         // nothing here wants smoothing

	var win *glfw.Window
	if *windowed {
		win, err = glfw.CreateWindow(*width, *height, "flyeye", nil, nil)
	} else {
		mon := glfw.GetPrimaryMonitor()
		mode := mon.GetVideoMode()
		glfw.WindowHint(glfw.RedBits, mode.RedBits)
		glfw.WindowHint(glfw.GreenBits, mode.GreenBits)
		glfw.WindowHint(glfw.BlueBits, mode.BlueBits)
		glfw.WindowHint(glfw.RefreshRate, mode.RefreshRate)
		win, err = glfw.CreateWindow(mode.Width, mode.Height, "flyeye", mon, nil)
	}
	if err != nil {
		die(fmt.Errorf("no OpenGL 3.3 window: %w", err))
	}
	win.MakeContextCurrent()
	glfw.SwapInterval(1)

	// on a retina screen the framebuffer is larger than the window: the atlas
	// is rasterised at real pixels, and the panel is laid out in them, so the
	// cursor has to be scaled to match or nothing would be clickable
	ww, _ := win.GetSize()
	fw0, _ := win.GetFramebufferSize()
	dpi := 1.0
	if ww > 0 {
		dpi = float64(fw0) / float64(ww)
	}

	// stand back far enough to hold the whole level, and look down at it
	e := extent(level)
	high, back := e*0.9, e*1.7
	cam := &camera{
		pos:   vec3{0, high, back},
		pitch: -float32(math.Atan2(float64(high), float64(back))),
	}

	u := newUI(&cfg, *confPath)
	u.px = float32(*uiPx * dpi)

	// the pointer is only taken while flying, so the panel can be clicked
	setCursor := func() {
		if cfg.Nav && !u.open {
			win.SetInputMode(glfw.CursorMode, glfw.CursorDisabled)
		} else {
			win.SetInputMode(glfw.CursorMode, glfw.CursorNormal)
		}
		cam.haveLast = false // never jump on the first movement after a change
	}
	setCursor()

	win.SetCursorPosCallback(func(_ *glfw.Window, x, y float64) {
		u.mx, u.my = x*dpi, y*dpi
		if cfg.Nav && !u.open {
			cam.look(x, y)
		}
	})

	win.SetMouseButtonCallback(func(_ *glfw.Window, b glfw.MouseButton, action glfw.Action, _ glfw.ModifierKey) {
		if b == glfw.MouseButtonLeft && action == glfw.Press {
			u.click()
		}
	})

	win.SetCharCallback(func(_ *glfw.Window, c rune) {
		if u.editing() {
			u.typed(c)
			return
		}
		if c == 'd' || c == 'D' {
			u.open = !u.open
			u.cancel()
			setCursor()
		}
	})

	win.SetKeyCallback(func(w *glfw.Window, k glfw.Key, _ int, action glfw.Action, _ glfw.ModifierKey) {
		if action != glfw.Press && action != glfw.Repeat {
			return
		}
		if u.editing() {
			switch k {
			case glfw.KeyBackspace:
				u.backspace()
			case glfw.KeyEnter, glfw.KeyKPEnter:
				u.commit()
			case glfw.KeyTab:
				u.next()
			case glfw.KeyEscape:
				u.cancel()
			}
			return
		}
		switch k {
		case glfw.KeyEscape:
			if u.open { // back out of the panel before leaving altogether
				u.open = false
				setCursor()
				return
			}
			w.SetShouldClose(true)
		case glfw.KeyQ:
			w.SetShouldClose(true)
		}
	})

	if err := gl.Init(); err != nil {
		die(err)
	}
	fmt.Fprintf(os.Stderr, "# %s\n", gl.GoStr(gl.GetString(gl.VERSION)))

	face, err := newTypeface(*fontName, 32*dpi) // rasterised large, scaled down in use
	if err != nil {
		die(err)
	}
	r, err := newRenderer(face)
	if err != nil {
		die(err)
	}

	var marks []mark // kept between frames so the slice is grown only once
	last := glfw.GetTime()
	for !win.ShouldClose() {
		now := glfw.GetTime()
		dt := now - last
		last = now

		if u.navDirty {
			setCursor()
			u.navDirty = false
		}
		if u.dirty {
			level = arrange(dirsOf(t.root), vec3{0, 0, 0}, lookOf(cfg))
			u.dirty = false
		}

		cam.speed = float32(cfg.Speed)
		cam.sens = float32(cfg.Look)
		if cfg.Nav && !u.editing() {
			cam.step(win, dt)
		}

		fw, fh := win.GetFramebufferSize() // not the window size, on a retina screen
		r.begin(fw, fh)

		aspect := float32(1)
		if fh > 0 {
			aspect = float32(fw) / float32(fh)
		}
		mvp := perspective(float32(cfg.Fov)*math.Pi/180, aspect, 0.1, 10000).mul(cam.view())

		marks = paint(r, mvp, level, cam, &cfg, float32(face.line), marks)

		r.overlayOn()
		u.draw(r, float32(fw), float32(fh))
		r.overlayOff()

		win.SwapBuffers()
		glfw.PollEvents()
	}
}

// paint is the space itself, and the only place to change how it looks.
func paint(r *renderer, mvp mat4, level []placed, cam *camera, cfg *config, linePx float32, marks []mark) []mark {
	// the names and the signs turn with the camera, so they stay legible
	// from anywhere; a file's cube keeps its own orientation in the world
	right := cam.right()
	up := right.cross(cam.forward())

	// gathered once and used by both passes, so a deep tree is not walked
	// and allocated for twice in every frame
	marks = marks[:0]
	for _, p := range level {
		r.ring(p.centre, p.radius)
		marks = append(marks, ringOf(p, float32(cfg.Lift))...)
	}
	for _, m := range marks {
		if m.n.dir {
			r.triDown(m.at, float32(cfg.Tri), right, up)
		} else {
			r.box(m.at, float32(cfg.Cube))
		}
	}
	r.flushLines(mvp, white)

	for _, p := range level {
		r.label(p.centre, p.n.name, right, up, float32(cfg.Text)/linePx)
	}
	r.flushText(mvp, white)

	// a name rides on top of its own shape, lifted in world Y rather than
	// screen up, so it holds still while you orbit
	nameScale := float32(cfg.FileText) / linePx
	for _, m := range marks {
		r.label(m.at.add(vec3{0, nameGap(m, cfg), 0}), m.n.name, right, up, nameScale)
	}
	r.flushText(mvp, dim)

	return marks
}
