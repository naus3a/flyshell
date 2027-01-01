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

// binding is one row: a name and the setting behind it.
type binding struct {
	name   string
	kind   kind
	f      *float64
	b      *bool
	layout bool // changing this one means the folders must be placed again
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

	mx, my   float64
	want     float32 // the type size asked for
	px       float32 // the size actually used, which shrinks to fit a small window
	w, h     float32 // the window, so the rows know how many fit in a column
	dirty    bool    // a layout setting changed and the level needs rebuilding
	navDirty bool    // navigation was switched, so the cursor must follow
}

func newUI(c *config, path string) *ui {
	return &ui{
		focus: -1,
		cfg:   c,
		path:  path,
		items: []binding{
			{name: "navigation", kind: kBool, b: &c.Nav},
			{name: "fly pilots", kind: kBool, b: &c.Pilot},
			{name: "third person", kind: kBool, b: &c.Third},
			{name: "body", kind: kFloat, f: &c.Body},
			{name: "cam_back", kind: kFloat, f: &c.CamBack},
			{name: "cam_over", kind: kFloat, f: &c.CamOver},
			{name: "cam_lead", kind: kFloat, f: &c.CamLead},
			{name: "drift", kind: kFloat, f: &c.Drift},
			{name: "drift_speed", kind: kFloat, f: &c.DriftRate},
			{name: "turn", kind: kFloat, f: &c.Glide},
			{name: "travel", kind: kFloat, f: &c.Travel},
			{name: "speed", kind: kFloat, f: &c.Speed},
			{name: "look", kind: kFloat, f: &c.Look},
			{name: "fov", kind: kFloat, f: &c.Fov},
			{name: "text", kind: kFloat, f: &c.Text},
			{name: "min radius", kind: kFloat, f: &c.MinRadius, layout: true},
			{name: "per element", kind: kFloat, f: &c.PerElem, layout: true},
			{name: "pad", kind: kFloat, f: &c.Pad, layout: true},
			{name: "jitter", kind: kFloat, f: &c.Jitter, layout: true},
			{name: "area", kind: kBool, b: &c.Area, layout: true},
			{name: "lift", kind: kFloat, f: &c.Lift, layout: true},
			{name: "triangle", kind: kFloat, f: &c.Tri, layout: true},
			{name: "file text", kind: kFloat, f: &c.FileText},
			{name: "hex", kind: kFloat, f: &c.Hex},
			{name: "reveal", kind: kFloat, f: &c.Reveal},
			{name: "shade", kind: kFloat, f: &c.Shade},
			{name: "step", kind: kFloat, f: &c.Step, layout: true},
			{name: "egg", kind: kFloat, f: &c.Egg, layout: true},
			{name: "orbit_slow", kind: kFloat, f: &c.OrbitSlow, layout: true},
			{name: "orbit_fast", kind: kFloat, f: &c.OrbitFast, layout: true},
			{name: "tree view", kind: kFloat, f: &c.Tree},
			{name: "log", kind: kFloat, f: &c.Log},
			{name: "line gap", kind: kFloat, f: &c.Gap, layout: true},
			{name: "line width", kind: kFloat, f: &c.LineWidth},
			{name: "fog", kind: kFloat, f: &c.Fog},
			{name: "background", kind: kFloat, f: &c.Bg},
			{name: "bg spread", kind: kFloat, f: &c.BgSpread},
			{name: "glow", kind: kFloat, f: &c.Glow},
			{name: "blur", kind: kFloat, f: &c.Blur},
			{name: "blur rounds", kind: kFloat, f: &c.Rounds},
		},
	}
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
		if u.panelW() <= w-u.originX()*2 && u.panelH() <= h-u.originY() {
			return
		}
	}
	u.px = floor
}

// slots is every row the panel draws: the knobs, the save button, and the
// line that says what just happened.
func (u *ui) slots() int { return len(u.items) + 2 }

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
	per := u.perCol()
	return (u.slots() + per - 1) / per
}

// slot is where row i sits: down its column, then on to the next.
func (u *ui) slot(i int) (x, y float32) {
	per := u.perCol()
	return u.originX() + u.px + float32(i/per)*u.colW(),
		u.originY() + u.px + float32(i%per)*u.rowH()
}

func (u *ui) panelW() float32 { return float32(u.cols()) * u.colW() }

func (u *ui) panelH() float32 {
	n := u.slots()
	if per := u.perCol(); n > per {
		n = per
	}
	return float32(n)*u.rowH() + u.px*2
}

// fieldRect is where row i's editable box is.
func (u *ui) fieldRect(i int) (x, y, w, h float32) {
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
		x, y, w, h := u.fieldRect(i)
		if !hit(u.mx, u.my, x, y, w, h) {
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
		if u.items[i].kind == kFloat {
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

	// names
	for i, it := range u.items {
		x, y := u.slot(i)
		r.text2d(x, y, it.name, s)
	}
	r.flushText(m, dim)

	// values
	for i, it := range u.items {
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
