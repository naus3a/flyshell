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
	"path/filepath"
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
	socket := flag.String("connect", "", "watch the socket flyshell opened with -listen, instead of standard input")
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
	pilot := flag.Bool("pilot", d.Pilot, "the fly drives the camera")
	glideFor := flag.Float64("glide", d.Glide, "seconds to turn from one entry of a ring to another")
	travelFor := flag.Float64("travel", d.Travel, "seconds to travel from one folder to another")
	eggR := flag.Float64("egg", d.Egg, "radius of one egg")
	third := flag.Bool("third", d.Third, "watch her from behind rather than through her eyes")
	body := flag.Float64("body", d.Body, "length of the fly's body, base to tip")
	camBack := flag.Float64("cam-back", d.CamBack, "how far behind her the camera sits")
	camOver := flag.Float64("cam-over", d.CamOver, "how far above her the camera sits")
	camLead := flag.Float64("cam-lead", d.CamLead, "how far ahead of her the camera looks")
	drift := flag.Float64("drift", d.Drift, "how far the camera wanders, in world units")
	driftRate := flag.Float64("drift-speed", d.DriftRate, "how fast the camera wanders")
	orbitSlow := flag.Float64("orbit-slow", d.OrbitSlow, "slowest egg orbit, in turns a second")
	orbitFast := flag.Float64("orbit-fast", d.OrbitFast, "fastest egg orbit, in turns a second")
	lineW := flag.Float64("line-width", d.LineWidth, "pixels across for the circles and the lines down")
	fog := flag.Float64("fog", d.Fog, "distance at which things are half hidden; 0 for none")
	bg := flag.Float64("bg", d.Bg, "how much of the ground gradient is laid down; 0 is flat black")
	horizon := flag.Float64("horizon", d.Horizon, "brightness of the haze at eye level; 0 is none")
	haze := flag.Float64("haze", d.Haze, "height of the haze band, as a slope of the view ray")
	trees := flag.Float64("trees", d.Trees, "how strongly the distant verticals show; 0 is none")
	treeCount := flag.Float64("tree-count", d.TreeCount, "how many verticals in each knot")
	treeClumps := flag.Float64("tree-clumps", d.TreeClumps, "how many knots of verticals round the turn")
	treeSpread := flag.Float64("tree-spread", d.TreeSpread, "how wide a knot is, in degrees of bearing")
	treeWide := flag.Float64("tree-wide", d.TreeWide, "thickness of one vertical, in degrees of bearing")
	treeSeed := flag.Float64("tree-seed", d.TreeSeed, "which skyline stands there")
	bgSpread := flag.Float64("bg-spread", d.BgSpread, "how quickly the ground falls off toward the corners")
	glowStr := flag.Float64("glow", d.Glow, "how much of the blurred frame is laid underneath")
	blurPx := flag.Float64("blur", d.Blur, "texels per blur tap")
	rounds := flag.Float64("rounds", d.Rounds, "how many times the blur is run")
	gap := flag.Float64("gap", d.Gap, "where the line down stops above the folder it reaches")
	treePx := flag.Float64("tree", d.Tree, "type size of the tree down the left; 0 hides it")
	logPx := flag.Float64("log", d.Log, "type size of her log down the right; 0 hides it")
	lift := flag.Float64("lift", d.Lift, "how far above the circle its contents sit")
	tri := flag.Float64("tri", d.Tri, "size of the triangle standing for a subfolder")
	fileText := flag.Float64("file-text", d.FileText, "world height of a filename")
	hexPx := flag.Float64("hex", d.Hex, "world height of a line in the readout beside a file")
	revealFor := flag.Float64("reveal", d.Reveal, "seconds for a readout to open and to close")
	shade := flag.Float64("shade", d.Shade, "how opaque the readout's backing is; 0 leaves it bare")
	step := flag.Float64("step", d.Step, "how far each folder drops below the one before it")
	flag.Parse()

	cfg, found, err := loadConfig(*confPath)
	if err != nil {
		die(err)
	}
	cfg.fromFlags(map[string]any{
		"nav": nav, "speed": speed, "look": sens, "fov": fov, "text": textH,
		"min-radius": minR, "per-elem": perElem, "pad": pad, "jitter": jitter,
		"area": byArea, "pilot": pilot, "glide": glideFor, "travel": travelFor,
		"lift": lift, "tri": tri,
		"file-text": fileText, "step": step, "egg": eggR, "third": third, "body": body, "cam_back": camBack,
		"cam_over": camOver, "cam_lead": camLead,
		"drift": drift, "drift_speed": driftRate, "orbit_slow": orbitSlow, "orbit_fast": orbitFast, "hex": hexPx, "reveal": revealFor, "shade": shade,
		"line-width": lineW, "glow": glowStr, "blur": blurPx, "rounds": rounds,
		"bg": bg, "bg-spread": bgSpread, "horizon": horizon, "haze": haze, "trees": trees,
		"tree-count": treeCount, "tree-clumps": treeClumps,
		"tree-spread": treeSpread, "tree-wide": treeWide,
		"tree-seed": treeSeed, "fog": fog,
		"gap": gap, "tree": treePx, "log": logPx,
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

	// she is optional: without a feed this is just a space to fly through
	var fly *state
	piped := false
	if st, err := os.Stdin.Stat(); err == nil && st.Mode()&os.ModeCharDevice == 0 {
		piped = true
	}
	if *socket != "" || piped {
		fly = newState()
		if err := fly.start(*socket); err != nil {
			die(err)
		}
		if *socket != "" {
			fmt.Fprintf(os.Stderr, "# watching %s\n", *socket)
		}
	}

	laid := map[string]int{}
	if fly != nil {
		laid = fly.eggCounts()
	}
	sc := buildScene(t, cfg, laid)
	var eggs, nests int
	for _, dd := range sc.discs {
		if n := len(dd.eggs); n > 0 {
			eggs += n
			nests++
		}
	}
	fmt.Fprintf(os.Stderr, "# %d folders, %d things on their edges, %d levels deep\n",
		len(sc.discs), len(sc.allMarks()), t.deepest)
	fmt.Fprintf(os.Stderr, "# %d eggs already in %d nests\n", eggs, nests)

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

	// above everything, looking down at it: this is also where the camera
	// sits whenever she is somewhere that is not drawn, such as the nest root
	e := extent(sc.discs)
	// what the feed drives, and what the controls drive: her own frame. The
	// camera is no longer this thing, it hangs off it.
	her := &camera{pos: vec3{0, e * 1.9, e * 0.55}}
	her.aimAt(vec3{0, 0, 0})
	home := *her

	u := newUI(&cfg, *confPath)
	u.want = float32(*uiPx * dpi)
	fbw, fbh := win.GetFramebufferSize()
	u.fitted(float32(fbw), float32(fbh)) // so a click before the first frame lands

	// the pointer is only taken while flying, so the panel can be clicked
	setCursor := func() {
		if cfg.Nav && !u.open {
			win.SetInputMode(glfw.CursorMode, glfw.CursorDisabled)
		} else {
			win.SetInputMode(glfw.CursorMode, glfw.CursorNormal)
		}
		her.haveLast = false // never jump on the first movement after a change
	}
	setCursor()

	win.SetCursorPosCallback(func(_ *glfw.Window, x, y float64) {
		u.mx, u.my = x*dpi, y*dpi
		if cfg.Nav && !u.open {
			her.look(x, y)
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

	// the world labels are rasterised large, because they are scaled by
	// distance and there is no one screen size to match
	worldPx := 32 * dpi
	r, err := newRenderer(*fontName, worldPx)
	if err != nil {
		die(err)
	}
	r.buildFrame(sc)
	r.setSigns(sc)

	gw, err := newGlow()
	if err != nil {
		die(err)
	}
	// the skyline is laid out once and handed over once; it is rebaked only
	// when one of the settings that shapes it is typed into
	baked := struct{ clumps, n, spread, wide, seed float64 }{}
	rebake := func() {
		want := struct{ clumps, n, spread, wide, seed float64 }{
			cfg.TreeClumps, cfg.TreeCount, cfg.TreeSpread, cfg.TreeWide, cfg.TreeSeed}
		if want == baked && gw.skyTex != 0 {
			return
		}
		baked = want
		gw.uploadSkyline(bakeSkyline(int(cfg.TreeClumps), int(cfg.TreeCount),
			float32(cfg.TreeSpread), float32(cfg.TreeWide), uint64(cfg.TreeSeed)))
	}
	rebake()

	tv := newTreeView(t)
	var lv logView

	var g glide
	var rv reveal
	eggVer := 0
	warned, glowWarned := false, false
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
			sc = buildScene(t, cfg, laid)
			r.buildFrame(sc)
			r.setSigns(sc)
			u.dirty = false
		}

		// a new egg changes fixed geometry, so the drawing is rebuilt then
		// and only then, rather than being checked every frame
		if fly != nil {
			if ver := fly.snapshot().eggVer; ver != eggVer {
				eggVer = ver
				laid = fly.eggCounts()
				sc = buildScene(t, cfg, laid)
				r.buildFrame(sc)
				r.setSigns(sc)
			}
		}

		// the clutch turns, so it is placed afresh each frame
		r.setEggs(sc, now)

		place, facing := "", ""
		if fly != nil {
			v := fly.snapshot()
			place = v.place
			if m, ok := sc.byPath[place]; ok {
				if _, found := m.markNamed(v.facing); found && v.facing != ".." {
					facing = filepath.Join(place, v.facing)
				}
			}
		}

		// the readout follows her attention: only the file she is facing
		// gets one, and it opens and closes as that changes
		rv.step(facing, float32(dt), float32(cfg.Reveal))

		her.speed = float32(cfg.Speed)
		her.sens = float32(cfg.Look)
		switch {
		case cfg.Nav:
			// the controls are taken back: she stops driving, and the move
			// she was making is forgotten so it cannot snap back later
			g.clear()
			if !u.editing() {
				her.step(win, dt)
			}
		case cfg.Pilot && fly != nil:
			v := fly.snapshot()
			if eye, target, ok := perchFor(sc, v.place, v.facing, float32(cfg.Lift)); ok {
				want := camera{pos: eye}
				want.aimAt(target)
				g.retarget(her, want.pos, want.yaw, want.pitch,
					float32(cfg.Glide), float32(cfg.Travel))
			} else {
				g.retarget(her, home.pos, home.yaw, home.pitch,
					float32(cfg.Glide), float32(cfg.Travel))
				// the two roots disagreeing is the likely cause, and silence
				// would make it look like she simply is not moving
				if v.place != "" && v.place != t.root.path && !warned {
					fmt.Fprintf(os.Stderr,
						"# she says she is at %s, which is not in the tree mapped from %s\n",
						v.place, t.root.path)
					warned = true
				}
			}
			g.step(her, float32(dt))
		}

		// she moves, so her body is handed over again each frame. Drawn only
		// in the third person: from inside her own head there is nothing to
		// see but the inside of it.
		if cfg.Third {
			r.setBody(her, float32(cfg.Body))
		} else {
			r.setBody(her, 0)
		}

		fw, fh := win.GetFramebufferSize() // not the window size, on a retina screen
		u.fitted(float32(fw), float32(fh)) // rows per column, and the type to fit
		aspect := float32(1)
		if fh > 0 {
			aspect = float32(fw) / float32(fh)
		}
		// The camera is a child of her node: it is read off her and never
		// drives her, so the motion is the same motion it always was,
		// watched from a step behind instead of from inside her head.
		// A negative cam_back swings it round to face her.
		cam := her
		if cfg.Third {
			c := overShoulder(her, follow{
				back:   float32(cfg.CamBack),
				over:   float32(cfg.CamOver),
				lead:   float32(cfg.CamLead),
				drift:  float32(cfg.Drift),
				rate:   float32(cfg.DriftRate),
				aspect: aspect,
			}, now)
			cam = &c
		}

		mvp := perspective(float32(cfg.Fov)*math.Pi/180, aspect, 0.1, 10000).mul(cam.view())

		// the fog is set once a frame and applies to everything in the world.
		// It is held as one over the half distance so that nought can mean
		// none, with no test in the shader.
		r.fog = 0
		if cfg.Fog > 0 {
			r.fog = float32(1 / cfg.Fog)
		}

		// the marks on the rings face the camera, but only their frame does:
		// where they stand was uploaded when the drawing was built
		camRight := cam.right()
		camUp := camRight.cross(cam.forward())

		// the frame is drawn once into a small buffer, blurred, and laid
		// down as the base layer; then everything is drawn sharp on top
		lit := cfg.Glow > 0
		if lit {
			if err := gw.resize(fw, fh); err != nil {
				if !glowWarned {
					fmt.Fprintln(os.Stderr, "flyeye:", err, "- carrying on without the glow")
					glowWarned = true
				}
				lit = false
			}
		}
		if lit {
			gw.begin()
			r.w, r.h = int(gw.w), int(gw.h)
			r.drawThick(&r.frame, mvp, white, float32(cfg.LineWidth)/glowDivisor)
			r.drawThick(&r.body, mvp, white, float32(cfg.LineWidth)/glowDivisor)
			r.drawSigns(mvp, white, float32(cfg.LineWidth)/glowDivisor,
				float32(cfg.Tri), camRight, camUp)
			r.drawEggs(mvp, white, float32(cfg.LineWidth)/glowDivisor,
				float32(cfg.Egg), camRight, camUp)
			gw.blur(int(cfg.Rounds), float32(cfg.Blur))
		}

		// the ground is laid on the window first, then the glow is added
		// over it, so the gradient shows through wherever the glow is dark
		gw.background(fw, fh, sky{
			strength: float32(cfg.Bg),
			spread:   float32(cfg.BgSpread),
			aspect:   aspect,
			tanHalf:  float32(math.Tan(cfg.Fov * math.Pi / 180 / 2)),
			horizon:  float32(cfg.Horizon),
			haze:     float32(cfg.Haze),
			trees:    float32(cfg.Trees),
			fwd:      cam.forward(),
			right:    camRight,
			up:       camUp,
		})
		if lit {
			gw.composite(fw, fh, float32(cfg.Glow))
		}
		gw.ready()

		r.begin(fw, fh)

		paint(r, mvp, sc, cam, &cfg, worldPx, fly, &rv)

		// the tree and the log are flat on the screen: no distance, no fog
		r.fog = 0
		r.overlayOn()
		tv.follow(int((float32(fh)-float32(cfg.Tree)*2.4)/(float32(cfg.Tree)*1.5)),
			facing, place)
		tv.ease(float32(dt))
		tv.draw(r, float32(fw), float32(fh), float32(cfg.Tree), place, facing)
		if fly != nil && cfg.Log > 0 {
			rows := int((float32(fh) - float32(cfg.Log)*2.4) / (float32(cfg.Log) * 1.5))
			lv.raw = fly.logTail(rows, lv.raw)
			lv.draw(r, float32(fw), float32(fh), float32(cfg.Log), lv.raw)
		}
		r.overlayOff()

		r.overlayOn()
		u.draw(r, float32(fw), float32(fh))
		r.overlayOff()

		win.SwapBuffers()
		glfw.PollEvents()
	}
}

// paint is the space itself, and the only place to change how it looks.
//
// The circles, the cubes and the lines between folders were uploaded once and
// cost nothing to draw again. Only what has to face the camera is rebuilt.
func paint(r *renderer, mvp mat4, sc *scene, cam *camera, cfg *config, worldPx float64, fly *state, rv *reveal) {
	right := cam.right()
	up := right.cross(cam.forward())

	r.drawThick(&r.frame, mvp, white, float32(cfg.LineWidth))
	r.drawThick(&r.body, mvp, white, float32(cfg.LineWidth))
	r.drawSigns(mvp, white, float32(cfg.LineWidth), float32(cfg.Tri), right, up)
	r.drawEggs(mvp, white, float32(cfg.LineWidth), float32(cfg.Egg), right, up)

	r.use(worldPx) // the world's own atlas, before any text is built
	linePx := float32(r.face.line)

	for _, d := range sc.discs {
		r.label(d.centre, d.n.name, right, up, float32(cfg.Text)/linePx)
	}
	r.flushText(mvp, white)

	// a folder's name, and the way back out, ride on top of their own shape,
	// lifted in world Y rather than screen up so they hold still while you
	// orbit. A file's name is in its readout instead.
	nameScale := float32(cfg.FileText) / linePx
	for _, d := range sc.discs {
		for _, m := range d.marks {
			if m.kind == markFile {
				continue
			}
			r.label(m.at.add(vec3{0, nameGap(m, cfg), 0}), m.name, right, up, nameScale)
		}
	}
	r.flushText(mvp, dim)

	paintPanels(r, mvp, sc, cfg, right, up, linePx, fly, rv)
}

// paintPanels writes the readout beside every file: its name, then what she
// smelled in it. Two passes, because a flush carries one colour and the
// channel indices are told apart from their strengths.
func paintPanels(r *renderer, mvp mat4, sc *scene, cfg *config, right, up vec3,
	linePx float32, fly *state, rv *reveal) {
	if cfg.Hex <= 0 || fly == nil {
		return
	}
	path, open, ok := rv.showing()
	if !ok {
		return
	}
	// find the mark it belongs to, which is one of the ring she is standing in
	var at vec3
	var name string
	var found bool
	for _, d := range sc.discs {
		for _, m := range d.marks {
			if m.kind == markFile && m.n != nil && m.n.path == path {
				at, name, found = m.at, m.name, true
			}
		}
	}
	if !found {
		return
	}

	sx := float32(cfg.Hex) / linePx
	sy := sx * open // the panel opens and closes by squashing
	lineH := float32(cfg.Hex) * open

	// clear of the mark: the readout used to touch the salt circle, which
	// read as one object rather than a thing and its label
	gap := float32(cfg.Tri)/2 + float32(cfg.Hex)*1.5

	rows := panelRows(name, fly.smellOf(path))

	// The name is anchored where it would sit in a full readout, so it does
	// not move when the channels arrive. Room is kept for all of them from
	// the start: a name that jumps when the data lands is worse than a gap.
	//
	// titleBand is the air under the name, where the rule goes, in lines.
	const titleBand = 0.45
	rowOff := func(i int) float32 {
		if i == 0 {
			return 0
		}
		return float32(i) + titleBand
	}
	top := rowOff(panelHexRows) / 2 // the full block centred on the mark
	rowAt := func(i int) vec3 {
		return at.
			add(right.scale(gap)).
			add(up.scale((top - rowOff(i)) * lineH))
	}

	// the corners of the backing, which the border and the rule share
	var wide float32
	for _, row := range rows {
		if w := float32(r.face.width(row)) * sx; w > wide {
			wide = w
		}
	}
	if w := float32(r.face.width("1C FF 35 D6")) * sx; w > wide {
		wide = w // a short name must not make a narrow window
	}
	pad := float32(cfg.Hex) * 0.4
	boxTop := rowAt(0).add(up.scale(lineH * 0.85)).add(right.scale(-pad))
	boxW := wide + pad*2
	boxH := (rowOff(panelHexRows)+0.85+0.3)*lineH + pad*open

	// the backing, pushed away from the camera so it cannot fight the text
	// for the same depth
	if cfg.Shade > 0 {
		fwd := up.cross(right) // away from the camera
		r.worldRect(boxTop.add(fwd.scale(float32(cfg.Hex)*0.1)),
			boxW, boxH, right, up)
		r.flushText(mvp, rgba{0, 0, 0, float32(cfg.Shade) * open})
	}

	// a thin border, and a rule under the name: this reads as a small window
	// rather than as text floating on a dark patch
	tl := boxTop
	tr := tl.add(right.scale(boxW))
	bl := tl.add(up.scale(-boxH))
	br := bl.add(right.scale(boxW))
	r.line(tl, tr)
	r.line(tr, br)
	r.line(br, bl)
	r.line(bl, tl)
	rule := rowAt(0).add(up.scale(-lineH * 0.5))
	r.line(rule.add(right.scale(-pad)), rule.add(right.scale(wide+pad)))
	r.flushLines(mvp, white)

	// the names and the strengths share a colour, the indices have their own
	for _, idxPass := range []bool{false, true} {
		for i, row := range rows {
			org := rowAt(i)
			if i == 0 { // the name
				if !idxPass {
					r.worldText(org, row, right, up, sx, sy)
				}
				continue
			}
			hexRun(row, func(off int, isIdx bool) {
				if isIdx != idxPass {
					return
				}
				x := org.add(right.scale(float32(r.face.width(row[:off])) * sx))
				r.worldText(x, row[off:off+2], right, up, sx, sy)
			})
		}
		if idxPass {
			r.flushText(mvp, dracula)
		} else {
			r.flushText(mvp, sage)
		}
	}
}
