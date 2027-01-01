// The debug panel: d opens it, and everything tunable is in it.
//
// Geometry is a pure function of the row index, so drawing and hit testing
// cannot disagree about where a field is. Values are edited as text and take
// effect on Enter, which keeps a half-typed number from being read as one.
package main

import (
	"fmt"
	"strconv"
)

type kind int

const (
	kFloat kind = iota
	kBool
)

// binding is one row: a name and the setting behind it, or a heading with
// neither, which is how a group announces itself.
type binding struct {
	name   string
	kind   kind
	f      *float64
	b      *bool
	layout bool // changing this one means the folders must be placed again
	head   bool // a heading rather than a setting: no box, no value
	tint   rgba // the group's colour, carried by every row in it
}

// The groups. Names are white whatever group they are in, because that is
// what reads; the colour is carried by the heading and by a bar down the left
// of the rows, which is enough to see the blocks at a glance without making
// forty-eight labels harder to read than they were.
var (
	gView  = rgba{0.741, 0.576, 0.976, 1} // where the camera is and how it moves
	gShape = rgba{0.639, 0.694, 0.541, 1} // how the folders are laid out
	gMark  = rgba{0.95, 0.75, 0.40, 1}    // the marks on the rings, and text
	gEgg   = rgba{0.95, 0.55, 0.70, 1}    // the clutch
	gPanel = rgba{0.45, 0.80, 0.85, 1}    // the tree and the log, flat on the glass
	gSky   = rgba{0.50, 0.62, 0.95, 1}    // everything behind everything
	gLight = rgba{0.90, 0.85, 0.55, 1}    // glow and blur
)

// group tags a run of rows and puts a heading in front of them.
func group(name string, c rgba, rows ...binding) []binding {
	out := make([]binding, 0, len(rows)+1)
	out = append(out, binding{name: name, head: true, tint: c})
	for _, r := range rows {
		r.tint = c
		out = append(out, r)
	}
	return out
}

type ui struct {
	open  bool
	focus int    // row being typed into, -1 for none
	buf   string // what has been typed so far
	items []binding

	cfg  *config
	path string
	note string // the last thing that happened, shown in the panel
	bad  bool   // the note is a complaint

	mx, my    float64
	want      float32  // the type size asked for
	px        float32  // the size actually used, which shrinks to fit a small window
	w, h      float32  // the window, so the rows know how many fit in a column
	places    [][2]int // column and row of each slot, worked out by place
	placedPer int      // the column height places was worked out for

	dirty    bool // a layout setting changed and the level needs rebuilding
	navDirty bool // navigation was switched, so the cursor must follow
}

func newUI(c *config, path string) *ui {
	return &ui{
		focus: -1,
		cfg:   c,
		path:  path,
		items: join(
			group("view", gView,
				binding{name: "navigation", kind: kBool, b: &c.Nav},
				binding{name: "fly pilots", kind: kBool, b: &c.Pilot},
				binding{name: "third person", kind: kBool, b: &c.Third},
				binding{name: "body", kind: kFloat, f: &c.Body},
				binding{name: "cam_back", kind: kFloat, f: &c.CamBack},
				binding{name: "cam_over", kind: kFloat, f: &c.CamOver},
				binding{name: "cam_lead", kind: kFloat, f: &c.CamLead},
				binding{name: "drift", kind: kFloat, f: &c.Drift},
				binding{name: "drift_speed", kind: kFloat, f: &c.DriftRate},
				binding{name: "turn", kind: kFloat, f: &c.Glide},
				binding{name: "travel", kind: kFloat, f: &c.Travel},
				binding{name: "speed", kind: kFloat, f: &c.Speed},
				binding{name: "look", kind: kFloat, f: &c.Look},
				binding{name: "fov", kind: kFloat, f: &c.Fov},
			),
			group("shape", gShape,
				binding{name: "min radius", kind: kFloat, f: &c.MinRadius, layout: true},
				binding{name: "per element", kind: kFloat, f: &c.PerElem, layout: true},
				binding{name: "pad", kind: kFloat, f: &c.Pad, layout: true},
				binding{name: "jitter", kind: kFloat, f: &c.Jitter, layout: true},
				binding{name: "area", kind: kBool, b: &c.Area, layout: true},
				binding{name: "lift", kind: kFloat, f: &c.Lift, layout: true},
				binding{name: "step", kind: kFloat, f: &c.Step, layout: true},
				binding{name: "line gap", kind: kFloat, f: &c.Gap, layout: true},
			),
			group("marks", gMark,
				binding{name: "triangle", kind: kFloat, f: &c.Tri, layout: true},
				binding{name: "line width", kind: kFloat, f: &c.LineWidth},
				binding{name: "text", kind: kFloat, f: &c.Text},
				binding{name: "file text", kind: kFloat, f: &c.FileText},
				binding{name: "hex", kind: kFloat, f: &c.Hex},
				binding{name: "reveal", kind: kFloat, f: &c.Reveal},
				binding{name: "shade", kind: kFloat, f: &c.Shade},
			),
			group("eggs", gEgg,
				binding{name: "egg", kind: kFloat, f: &c.Egg, layout: true},
				binding{name: "orbit_slow", kind: kFloat, f: &c.OrbitSlow, layout: true},
				binding{name: "orbit_fast", kind: kFloat, f: &c.OrbitFast, layout: true},
			),
			group("overlays", gPanel,
				binding{name: "tree view", kind: kFloat, f: &c.Tree},
				binding{name: "log", kind: kFloat, f: &c.Log},
			),
			group("sky", gSky,
				binding{name: "fog", kind: kFloat, f: &c.Fog},
				binding{name: "background", kind: kFloat, f: &c.Bg},
				binding{name: "bg spread", kind: kFloat, f: &c.BgSpread},
				binding{name: "horizon", kind: kFloat, f: &c.Horizon},
				binding{name: "haze", kind: kFloat, f: &c.Haze},
				binding{name: "trees", kind: kFloat, f: &c.Trees},
				binding{name: "tree_clumps", kind: kFloat, f: &c.TreeClumps},
				binding{name: "tree_count", kind: kFloat, f: &c.TreeCount},
				binding{name: "tree_spread", kind: kFloat, f: &c.TreeSpread},
				binding{name: "tree_wide", kind: kFloat, f: &c.TreeWide},
				binding{name: "tree_seed", kind: kFloat, f: &c.TreeSeed},
			),
			group("light", gLight,
				binding{name: "glow", kind: kFloat, f: &c.Glow},
				binding{name: "blur", kind: kFloat, f: &c.Blur},
				binding{name: "blur rounds", kind: kFloat, f: &c.Rounds},
			),
		),
	}
}

func join(gs ...[]binding) []binding {
	var out []binding
	for _, g := range gs {
		out = append(out, g...)
	}
	return out
}

// ---- geometry, shared by the drawing and the hit testing ----
//
// The rows fill a column, and when a column runs out of window they carry on
// in the next one along. There are thirty knobs now and there will be more;
// a panel taller than the screen cannot be saved from, and scrolling one
// would mean never seeing two settings at once, which is most of what a
// tuning panel is for.

func (u *ui) rowH() float32    { return u.px * 1.75 }
func (u *ui) originX() float32 { return u.px * 1.6 }
func (u *ui) originY() float32 { return u.px * 1.6 }
func (u *ui) labelW() float32  { return u.px * 9 }
func (u *ui) fieldW() float32  { return u.px * 7 }

// colW is one column: a name, its box, and a gap before the next column.
func (u *ui) colW() float32 { return u.labelW() + u.fieldW() + u.px*2 }

// fitted sizes the type to the window. Columns keep the panel inside the
// height, but enough of them will then run off the right edge, so on a small
// window the type comes down until the whole thing fits both ways. Called
// before anything is drawn or hit tested, so the two always agree.
func (u *ui) fitted(w, h float32) {
	u.w, u.h = w, h
	if u.want <= 0 {
		u.want = 13
	}
	const floor = 6
	for u.px = u.want; u.px > floor; u.px -= 0.5 {
		u.placedPer = -1 // the type size moved, so the rows may not sit where they did
		if u.panelW() <= w-u.originX()*2 && u.panelH() <= h-u.originY() {
			return
		}
	}
	u.px = floor
	u.placedPer = -1
}

// slots is every row the panel draws: the knobs and headings, the save
// button, and the line that says what just happened.
func (u *ui) slots() int { return len(u.items) + 2 }

// place works out which column and row each slot sits in.
//
// Geometry stays a pure function of the slot index, which is what keeps the
// drawing and the hit testing from ever disagreeing; it is looked up rather
// than divided out, because of a rule plain division cannot express: a group
// is not broken across columns. A heading at the foot of a column with its
// settings over in the next one is exactly what the grouping was for, and a
// group cut in half is only a little better.
//
// Packing whole groups costs nothing and usually gains: the panel is as tall
// as its tallest column, so pushing a group that will not fit down to the
// next column tends to make the whole thing shorter rather than wider.
//
// A group taller than a whole column has to flow, or it would never be
// placed at all.
func (u *ui) place() {
	per := u.perCol()
	if u.placedPer == per && len(u.places) == u.slots() {
		return
	}
	u.placedPer = per
	u.places = u.places[:0]

	col, row := 0, 0
	for i := 0; i < u.slots(); i++ {
		if i < len(u.items) && u.items[i].head {
			// how many rows this group wants, heading included
			n := 1
			for j := i + 1; j < len(u.items) && !u.items[j].head; j++ {
				n++
			}
			switch {
			case row > 0 && row+n > per && n <= per:
				col, row = col+1, 0 // the whole group goes in the next column
			case row == per-1 && per > 1:
				// a group too tall to keep whole still may not leave its
				// heading alone at the foot of a column
				col, row = col+1, 0
			}
		}
		if row >= per {
			col, row = col+1, 0
		}
		u.places = append(u.places, [2]int{col, row})
		row++
	}
}

// rows gives how many rows the tallest column holds, for the panel's height.
func (u *ui) rows() int {
	u.place()
	var n int
	for _, p := range u.places {
		if p[1]+1 > n {
			n = p[1] + 1
		}
	}
	return n
}

// perCol is how many slots fit down the window.
func (u *ui) perCol() int {
	if u.h <= 0 || u.rowH() <= 0 {
		return u.slots()
	}
	n := int((u.h - u.originY()*2) / u.rowH())
	if n < 1 {
		n = 1
	}
	return n
}

func (u *ui) cols() int {
	u.place()
	var n int
	for _, p := range u.places {
		if p[0]+1 > n {
			n = p[0] + 1
		}
	}
	if n < 1 {
		n = 1
	}
	return n
}

// slot is where row i sits: down its column, then on to the next.
func (u *ui) slot(i int) (x, y float32) {
	u.place()
	if i < 0 || i >= len(u.places) {
		return u.originX() + u.px, u.originY() + u.px
	}
	p := u.places[i]
	return u.originX() + u.px + float32(p[0])*u.colW(),
		u.originY() + u.px + float32(p[1])*u.rowH()
}

func (u *ui) panelW() float32 { return float32(u.cols()) * u.colW() }

func (u *ui) panelH() float32 { return float32(u.rows())*u.rowH() + u.px*2 }

// fieldRect is where row i's editable box is. A heading has none, and
// returns an empty box so that nothing draws it and nothing can hit it.
func (u *ui) fieldRect(i int) (x, y, w, h float32) {
	if i >= 0 && i < len(u.items) && u.items[i].head {
		return 0, 0, 0, 0
	}
	x, y = u.slot(i)
	return x + u.labelW(), y, u.fieldW(), u.rowH() * 0.86
}

// saveRect is the button, which takes the slot after the last knob.
func (u *ui) saveRect() (x, y, w, h float32) {
	x, y = u.slot(len(u.items))
	return x, y + u.rowH()*0.2, u.labelW() + u.fieldW(), u.rowH() * 0.86
}

func hit(mx, my float64, x, y, w, h float32) bool {
	fx, fy := float32(mx), float32(my)
	return fx >= x && fx <= x+w && fy >= y && fy <= y+h
}

// ---- input ----

// click returns true if it consumed the press.
func (u *ui) click() bool {
	if !u.open {
		return false
	}
	for i := range u.items {
		if u.items[i].head {
			continue
		}
		x, y, w, h := u.fieldRect(i)
		if w <= 0 || !hit(u.mx, u.my, x, y, w, h) {
			continue
		}
		switch u.items[i].kind {
		case kBool:
			*u.items[i].b = !*u.items[i].b
			u.after(u.items[i])
			u.focus, u.buf = -1, ""
		case kFloat:
			u.focus = i
			u.buf = trim(*u.items[i].f)
		}
		return true
	}
	if x, y, w, h := u.saveRect(); hit(u.mx, u.my, x, y, w, h) {
		u.saveNow()
		return true
	}
	// a press anywhere else in the panel lets go of the field
	u.focus, u.buf = -1, ""
	return hit(u.mx, u.my, u.originX(), u.originY(), u.panelW(), u.panelH())
}

func (u *ui) typed(c rune) {
	if u.focus < 0 {
		return
	}
	switch {
	case c >= '0' && c <= '9', c == '.', c == '-', c == 'e', c == 'E':
		if len(u.buf) < 16 {
			u.buf += string(c)
		}
	}
}

func (u *ui) backspace() {
	if u.focus >= 0 && u.buf != "" {
		u.buf = u.buf[:len(u.buf)-1]
	}
}

// commit parses what was typed. A value that is not a number is refused and
// said so, rather than silently becoming zero.
func (u *ui) commit() {
	if u.focus < 0 {
		return
	}
	it := u.items[u.focus]
	v, err := strconv.ParseFloat(u.buf, 64)
	if err != nil {
		u.note, u.bad = u.buf+" is not a number", true
		return
	}
	*it.f = v
	u.after(it)
	u.note, u.bad = it.name+" = "+trim(v), false
	u.focus, u.buf = -1, ""
}

func (u *ui) cancel() { u.focus, u.buf = -1, "" }

func (u *ui) next() {
	if u.focus < 0 {
		return
	}
	from := u.focus // commit lets go of the focus, so remember where we were
	u.commit()
	if u.focus >= 0 {
		return // it would not parse: stay on it rather than lose what was typed
	}
	for i := from + 1; i < len(u.items); i++ {
		if !u.items[i].head && u.items[i].kind == kFloat {
			u.focus, u.buf = i, trim(*u.items[i].f)
			return
		}
	}
	u.focus, u.buf = -1, ""
}

func (u *ui) after(it binding) {
	if it.layout {
		u.dirty = true
	}
	if it.b == &u.cfg.Nav {
		u.navDirty = true
	}
}

func (u *ui) saveNow() {
	if err := u.cfg.save(u.path); err != nil {
		u.note, u.bad = err.Error(), true
		return
	}
	u.note, u.bad = "saved "+u.path, false
}

// editing says whether the keyboard belongs to a field rather than the world.
func (u *ui) editing() bool { return u.open && u.focus >= 0 }

// ---- drawing ----

// draw paints the panel in screen pixels. It is called after the space, with
// the depth test lifted.
func (u *ui) draw(r *renderer, w, h float32) {
	if !u.open {
		return
	}
	u.fitted(w, h)
	r.use(float64(u.px))
	m := ortho(w, h)
	s := u.px / float32(r.face.line) // atlas pixels to panel pixels

	// the panel itself, as wide as the columns it grew into
	r.rect2d(u.originX(), u.originY(), u.panelW(), u.panelH())
	r.flushText(m, rgba{0, 0, 0, 0.82})

	// every field box, so the rows read as editable
	for i := range u.items {
		x, y, fw, fh := u.fieldRect(i)
		if fw <= 0 {
			continue // a heading has no box
		}
		r.rect2d(x, y, fw, fh)
	}
	bx, by, bw, bh := u.saveRect()
	r.rect2d(bx, by, bw, bh)
	r.flushText(m, rgba{0.14, 0.14, 0.14, 1})

	// the one being typed into is marked out
	if u.focus >= 0 {
		x, y, fw, fh := u.fieldRect(u.focus)
		r.rect2d(x, y, fw, fh)
		r.flushText(m, rgba{0.30, 0.10, 0.10, 1})
	}

	// A bar down the left of each group, in the group's colour. This is
	// what makes the blocks visible at a glance; the names themselves stay
	// white, because forty-eight tinted labels would be harder to read than
	// the grey ones they replaced.
	for g := 0; g < len(u.items); {
		tint := u.items[g].tint
		e := g
		for e < len(u.items) && u.items[e].tint == tint {
			e++
		}
		for i := g; i < e; i++ {
			x, y := u.slot(i)
			r.rect2d(x-u.px*0.7, y-u.px*0.1, u.px*0.22, u.rowH()*0.9)
		}
		r.flushText(m, rgba{tint.r, tint.g, tint.b, 0.75})
		g = e
	}

	// the headings, each in its own colour
	for g := 0; g < len(u.items); {
		tint := u.items[g].tint
		e := g
		for e < len(u.items) && u.items[e].tint == tint {
			e++
		}
		for i := g; i < e; i++ {
			if u.items[i].head {
				x, y := u.slot(i)
				r.text2d(x, y, u.items[i].name, s)
			}
		}
		r.flushText(m, tint)
		g = e
	}

	// names, white: grey was hard to read
	for i, it := range u.items {
		if it.head {
			continue
		}
		x, y := u.slot(i)
		r.text2d(x, y, it.name, s)
	}
	r.flushText(m, white)

	// values
	for i, it := range u.items {
		if it.head {
			continue
		}
		x, y, fw, _ := u.fieldRect(i)
		var str string
		switch {
		case u.focus == i:
			str = u.buf + "_"
		case it.kind == kBool:
			if *it.b {
				str = "on"
			} else {
				str = "off"
			}
		default:
			str = trim(*it.f)
		}
		r.text2d(x+fw-r.widthPx(str, s)-u.px*0.4, y, str, s)
	}
	r.text2d(bx+bw/2-r.widthPx("save", s)/2, by, "save", s)
	r.flushText(m, white)

	// what just happened, in the slot after the button
	if u.note != "" {
		nx, ny := u.slot(len(u.items) + 1)
		c := dim
		if u.bad {
			c = red
		}
		r.text2d(nx, ny, u.note, s)
		r.flushText(m, c)
	}
}

// trim prints a float the way a person would type it back.
func trim(v float64) string {
	s := strconv.FormatFloat(v, 'f', -1, 64)
	if len(s) > 10 {
		s = fmt.Sprintf("%.6g", v)
	}
	return s
}
