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
	replay := flag.String("replay", "", "read a recorded tick stream instead of standard input")
	speed := flag.Float64("speed", 1, "how much of her time passes per second, when replaying")
	scale := flag.Float64("scale", 0, "pixels per glyph pixel; 0 picks one from the screen height")
	flag.Parse()

	src, closeSrc, pace, err := open(*replay)
	if err != nil {
		die(err)
	}
	defer closeSrc()
	if pace > 0 {
		pace = *speed
	}

	f, err := parseFont()
	if err != nil {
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
	fmt.Fprintf(os.Stderr, "# %s\n", gl.GoStr(gl.GetString(gl.VERSION)))

	r, err := newRenderer(f)
	if err != nil {
		die(err)
	}

	s := newState()
	go func() {
		s.read(src, pace)
	}()

	for !win.ShouldClose() {
		fw, fh := win.GetFramebufferSize() // not the window size, on a retina screen
		px := float32(*scale)
		if px <= 0 {
			px = float32(fh) / 240 // about 30 lines of text down the screen
			if px < 1 {
				px = 1
			}
		}
		r.begin(fw, fh)
		paint(r, s.snapshot(), float32(fw), float32(fh), px)
		win.SwapBuffers()
		glfw.PollEvents()
	}
}

// paint is the whole picture, and the only place to change the look.
func paint(r *renderer, s view, w, h, px float32) {
	margin := px * 8
	line := float32(glyphH+3) * px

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
	r.text(margin, y, px, dim, root)
	y += line

	// a red mark for her, then the path she is standing in
	r.rect(margin, y+px, px*4, float32(glyphH)*px*2-px*2, red)
	r.text(margin+px*7, y, px*2, white, place)
	y += line * 2.2

	if s.facing != "" {
		r.text(margin, y, px, dim, "FACING")
		r.text(margin+textWidth("FACING ", px), y, px, white, s.facing)
		y += line
	}
	if s.verb != "" {
		r.text(margin, y, px, dim, s.verb)
	}

	// the measurements, against the right edge
	right := func(row float32, s string, c rgba) {
		r.text(w-margin-textWidth(s, px), margin+row*line, px, c, s)
	}
	right(0, fmt.Sprintf("T %d", s.ticks), dim)
	right(1, fmt.Sprintf("%.1fS", s.brainMs/1000), dim)
	right(2, fmt.Sprintf("RISE %.2f", s.rise), white)
	if !s.alive {
		right(3, "ENDED", red)
	}

	// the ring, down the left, below everything else
	y = h - margin - float32(len(s.ring))*line
	for _, e := range s.ring {
		c := dim
		if e == s.facing {
			c = white
		}
		r.text(margin, y, px, c, e)
		y += line
	}
}
