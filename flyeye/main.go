// flyeye draws the tree flyshell lives in, in OpenGL.
//
//	flyeye -nest ./_sandbox
//	flyeye -nest ./_sandbox -windowed
//
// A preparation pass: it maps the nest and holds it, but draws only a single
// wireframe cube, so the space and the way through it can be judged before
// anything is hung in it. No fly yet.
//
// Mouse turns the camera, arrow keys move it relative to where it looks.
// Escape or Q closes it.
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
	speed := flag.Float64("speed", 40, "camera units per second on the arrow keys")
	sens := flag.Float64("look", 0.0022, "camera radians per pixel of mouse")
	fov := flag.Float64("fov", 60, "vertical field of view, in degrees")
	flag.Parse()

	// the tree is mapped before the window opens: if the nest is wrong, that
	// should be said plainly rather than behind a black screen
	var t *tree
	if *nest != "" {
		var err error
		if t, err = walk(*nest, *maxNodes); err != nil {
			die(err)
		}
		fmt.Fprintf(os.Stderr, "# %s: %d entries, %d dirs, %d files, %d deep\n",
			t.root.path, t.nodes, t.dirs, t.files, t.deepest)
		if t.clipped {
			fmt.Fprintf(os.Stderr, "# stopped at -max-nodes %d: the picture is partial\n", *maxNodes)
		}
	}
	_ = t // held for the next pass, when the tree is what gets drawn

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
	var err error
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

	cam := &camera{
		pos:   vec3{0, 0, 0},
		speed: float32(*speed),
		sens:  float32(*sens),
	}

	// the pointer is taken and hidden, so turning never runs out of desk
	win.SetInputMode(glfw.CursorMode, glfw.CursorDisabled)
	win.SetCursorPosCallback(func(_ *glfw.Window, x, y float64) { cam.look(x, y) })

	win.SetKeyCallback(func(w *glfw.Window, k glfw.Key, _ int, action glfw.Action, _ glfw.ModifierKey) {
		if action == glfw.Press && (k == glfw.KeyEscape || k == glfw.KeyQ) {
			w.SetShouldClose(true)
		}
	})

	if err := gl.Init(); err != nil {
		die(err)
	}
	fmt.Fprintf(os.Stderr, "# %s\n", gl.GoStr(gl.GetString(gl.VERSION)))

	r, err := newRenderer()
	if err != nil {
		die(err)
	}

	last := glfw.GetTime()
	for !win.ShouldClose() {
		now := glfw.GetTime()
		dt := now - last
		last = now
		cam.step(win, dt)

		fw, fh := win.GetFramebufferSize() // not the window size, on a retina screen
		r.begin(fw, fh)

		aspect := float32(1)
		if fh > 0 {
			aspect = float32(fw) / float32(fh)
		}
		mvp := perspective(float32(*fov)*math.Pi/180, aspect, 0.1, 10000).mul(cam.view())

		paint(r, mvp)

		win.SwapBuffers()
		glfw.PollEvents()
	}
}

// paint is the whole picture, and the only place to change the look.
func paint(r *renderer, mvp mat4) {
	r.box(vec3{0, 0, -50}, 20)
	r.flush(mvp, white)
}