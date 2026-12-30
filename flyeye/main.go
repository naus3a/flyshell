// flyeye draws what flyshell is doing, in OpenGL.
//
//	flyshell -nest ./sandbox -tick | flyeye
//	flyeye -replay session.tick -speed 8
//
// Escape closes it. This first pass only shows where she is in the tree; the
// brain, the nest and the smells come next.
package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"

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
	socket := flag.String("connect", "", "watch the socket flyshell opened with -listen, instead of standard input")
	fontPath := flag.String("font", "mono", "mono or regular, both built in, or the path of a TTF or OTF")
	size := flag.Float64("size", 15, "type size in points")
	flag.Parse()

	s := newState()
	if err := s.start(*socket); err != nil {
		die(err)
	}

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

	win.SetKeyCallback(func(w *glfw.Window, k glfw.Key, _ int, action glfw.Action, _ glfw.ModifierKey) {
		if action == glfw.Press && (k == glfw.KeyEscape || k == glfw.KeyQ) {
			w.SetShouldClose(true)
		}
	})

	if err := gl.Init(); err != nil {
		die(err)
	}

	// on a retina screen the framebuffer is larger than the window, so the
	// type is rasterised at the real pixel size and stays sharp while keeping
	// the size asked for
	ww, _ := win.GetSize()
	fw0, _ := win.GetFramebufferSize()
	dpi := 1.0
	if ww > 0 {
		dpi = float64(fw0) / float64(ww)
	}
	face, err := newTypeface(*fontPath, *size*dpi)
	if err != nil {
		die(err)
	}
	fmt.Fprintf(os.Stderr, "# %s, %.0fpt at %.0fx\n", gl.GoStr(gl.GetString(gl.VERSION)), *size, dpi)

	r, err := newRenderer(face)
	if err != nil {
		die(err)
	}

	for !win.ShouldClose() {
		fw, fh := win.GetFramebufferSize() // not the window size, on a retina screen
		r.begin(fw, fh)
		paint(r, s.snapshot(), float32(fw), float32(fh))
		win.SwapBuffers()
		glfw.PollEvents()
	}
}

// paint is the whole picture, and the only place to change the look.
func paint(r *renderer, s view, w, h float32) {
	em := float32(r.face.em)
	line := float32(r.face.line)
	margin := em * 3

	// where she is: the root dimmed, the path below it bright
	root := s.root
	place := s.place
	if root != "" && strings.HasPrefix(place, root) {
		place = strings.TrimPrefix(place, root)
		place = strings.TrimPrefix(place, string(filepath.Separator))
	}
	if place == "" {
		place = "."
	}

	y := margin
	r.text(margin, y, dim, root)
	y += line

	// a red mark for her, then the path she is standing in
	r.rect(margin, y+line*0.25, em*0.5, line*0.5, red)
	r.text(margin+em*1.5, y, white, place)
	y += line * 2

	if s.facing != "" {
		r.text(margin, y, dim, "facing")
		r.text(margin+float32(r.face.width("facing  ")), y, white, s.facing)
		y += line
	}
	if s.verb != "" {
		r.text(margin, y, dim, s.verb)
	}

	// the measurements, against the right edge
	right := func(row int, str string, c rgba) {
		r.text(w-margin-float32(r.face.width(str)), margin+float32(row)*line, c, str)
	}
	right(0, fmt.Sprintf("%d", s.ticks), dim)
	right(1, fmt.Sprintf("%.1fs", s.brainMs/1000), dim)
	right(2, fmt.Sprintf("rise %.2f", s.rise), white)
	if !s.alive {
		right(3, "waiting", red)
	}

	// the ring, down the left, below everything else
	y = h - margin - float32(len(s.ring))*line
	for _, e := range s.ring {
		c := dim
		if e == s.facing {
			c = white
		}
		r.text(margin, y, c, e)
		y += line
	}
}
