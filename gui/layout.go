package main

import (
	"math"

	widgets "goframework.io/desktop-ui-widgets"
	"goframework.io/desktop-ui/layout"
	"goframework.io/desktop-ui/style"
	"goframework.io/desktop-ui/widget"
	"goframework.io/graphics-paint2d"
)

// deskLayout lays the window's content out round one fixed area, the
// display over the keypad: the main area. Its size is the basic
// calculator's, Simple's 5 by 6 keys (a key a size of its own at the
// look's text scale), never less than the title bar's width, and the same
// for every tab whose keys fit it: a tab with more keys has smaller ones,
// and one whose keys cannot be that small (their labels' widths) widens
// it while it shows. What shows beside
// it adds to the window and never takes from the main area (the owner,
// 2026-11-14):
//
//   - the tabs, at the foot under the keys and the tax rate, while
//     advanced (the owner, 2026-11-15: at the bottom, not the top);
//   - the tab's panel, right of the keypad, for a tab with both (a tab
//     that is only a form has its panel in the keypad's place);
//   - Office's tax rate, under the keypad, while advanced;
//   - the tape, on the right, the whole height, while shown.
//
// Its natural size (Measure) is the sum of these, and the window is
// fitted to it (view.refit). Given more (a maximized window, one the
// person made larger) the main area and the panel take the width and the
// keypad the height; the tape keeps its own. Given less (a screen too
// small, a desktop that refused to grow the window) the tape gives up
// width first, then the panel, then the main area; the panel and the
// tape scroll.
type deskLayout struct {
	widget.Base
	tabs, screen, keypad, panel, bottom, tape widget.Component

	// what shows: the keypad, the panel, the tape, advanced (the tabs and
	// the bottom row)
	keys, panelOn, tapeOn, advanced bool
	// titleWidth is the title bar's natural width in device pixels (0:
	// none), which the main area is never narrower than less the pads;
	// titleChanged is told when it changes from one layout to the next
	// (the frame gave the title bar its caption buttons, or took them)
	titleWidth   func() float32
	titleChanged func()
	titleSeen    [4]float32 // the title bar's width, the control height and the box last laid out
}

// The lengths, as multiples of the look's control height, so they follow
// the text scale (look.json's textScale) and the display's.
const (
	keyHeight  = 1.45 // a key
	keyWidth   = 1.9
	keyGap     = 0.2 // between keys (the keypad grid's own gap)
	padding    = 0.45
	columnGap  = 0.5
	rowGap     = 0.35
	panelWidth = 12 // the panel's column
	tapeWidth  = 8.5
	tapeLeast  = 4 // what the tape keeps when the window is too small
	panelLeast = 6
	basicCols  = 5 // Simple's keypad, the basic calculator
	basicRows  = 6
)

func newDeskLayout(tabs, screen, keypad, panel, bottom, tape widget.Component) *deskLayout {
	made := &deskLayout{tabs: tabs, screen: screen, keypad: keypad, panel: panel, bottom: bottom, tape: tape, keys: true}
	made.Init(made)
	for _, child := range []widget.Component{tabs, screen, keypad, panel, bottom, tape} {
		made.Add(child)
	}
	return made
}

// unit is the look's control height, in device pixels.
func (thisRef *deskLayout) unit() float32 {
	if look := thisRef.Look(); look != nil {
		if h := look.Metrics().ControlH; h > 0 {
			return h
		}
	}
	return 28
}

func ceil(v float32) float32 { return float32(math.Ceil(float64(v) - 1e-3)) }

// geometry is where everything goes for a content of size: the boxes,
// and whether each child shows.
type geometry struct {
	tabs, screen, keypad, panel, bottom, tape paint2d.Rect
	showTabs, showPanel, showBottom, showTape bool
}

// natural are the main area's width and height, the panel's and the
// tape's widths, and the heights of the tabs, the display (at the left
// part's width) and the bottom row.
type natural struct {
	mainW, mainH, panelW, tapeW    float32
	tabsW, tabsH, screenH, bottomH float32 // tabsW: the tab bar's whole width, every title in full
	pad, colGap, rowGap            float32
}

func (thisRef *deskLayout) natural() natural {
	u := thisRef.unit()
	n := natural{pad: ceil(u * padding), colGap: ceil(u * columnGap), rowGap: ceil(u * rowGap)}
	gap := ceil(u * keyGap)
	n.mainW = basicCols*ceil(u*keyWidth) + (basicCols-1)*gap
	n.mainH = basicRows*ceil(u*keyHeight) + (basicRows-1)*gap
	if thisRef.titleWidth != nil {
		n.mainW = max(n.mainW, ceil(thisRef.titleWidth())-2*n.pad)
	}
	if kg, ok := thisRef.keypad.(*keyGrid); ok && thisRef.keys {
		// a tab whose labels cannot fit cells that small (Science's seven
		// columns in a face with wide labels) widens it rather than cut
		// them; a push button's own floor (a look's least button width)
		// does not, so the basic calculator's width is the same whatever
		// the look's buttons ask
		need := kg.need(u)
		n.mainW, n.mainH = max(n.mainW, need.X), max(n.mainH, need.Y)
	}
	if thisRef.keys && thisRef.panelOn {
		n.panelW = ceil(u * panelWidth)
	}
	if thisRef.tapeOn {
		n.tapeW = ceil(u * tapeWidth)
	}
	if thisRef.advanced && thisRef.tabs.Visible() {
		// the tabs run under everything, the tape too, their titles in
		// full: a window narrower than that is widened, and the room
		// over goes to the tape, or stays empty (never into the keys)
		if bar, ok := thisRef.tabs.(interface{ NaturalWidth() float32 }); ok {
			n.tabsW = ceil(bar.NaturalWidth())
		}
		n.tabsH = thisRef.tabs.Measure(layout.Loose(max(n.tabsW, thisRef.columnsW(n)), -1)).Y
	}
	if thisRef.advanced && thisRef.bottom.Visible() {
		n.bottomH = thisRef.bottom.Measure(layout.Loose(thisRef.leftW(n), -1)).Y
	}
	n.screenH = ceil(thisRef.screen.Measure(layout.Loose(thisRef.leftW(n), -1)).Y)
	return n
}

// leftW is the width of the display, the main area with the panel's
// column beside it.
func (thisRef *deskLayout) leftW(n natural) float32 {
	if n.panelW > 0 {
		return n.mainW + n.colGap + n.panelW
	}
	return n.mainW
}

// columnsW is the width of the columns: the left part and the tape.
func (thisRef *deskLayout) columnsW(n natural) float32 {
	w := thisRef.leftW(n)
	if n.tapeW > 0 {
		w += n.colGap + n.tapeW
	}
	return w
}

func (thisRef *deskLayout) size(n natural) paint2d.Point {
	w := 2*n.pad + max(thisRef.columnsW(n), n.tabsW)
	h := 2*n.pad + n.screenH + n.rowGap + n.mainH
	if n.tabsH > 0 {
		h += n.tabsH + n.rowGap
	}
	if n.bottomH > 0 {
		h += n.rowGap + n.bottomH
	}
	return paint2d.Pt(w, h)
}

func (thisRef *deskLayout) Measure(c layout.Constraints) paint2d.Point {
	return c.Constrain(thisRef.size(thisRef.natural()))
}

// place works the boxes out for a content r.
func (thisRef *deskLayout) place(r paint2d.Rect) geometry {
	n := thisRef.natural()
	want := thisRef.size(n)
	u := thisRef.unit()
	var g geometry

	// the widths: more goes to the main area and the panel, by their
	// widths; less is taken from the tape, the panel, then the main area
	mainW, panelW, tapeW := n.mainW, n.panelW, n.tapeW
	if extra := r.Dx() - want.X; extra > 0 {
		share := mainW + panelW
		mainW += extra * mainW / share
		panelW += extra * panelW / share
	} else if extra < 0 {
		short := -extra
		take := func(width *float32, least float32) {
			if *width <= 0 || short <= 0 {
				return
			}
			give := min(short, max(0, *width-least))
			*width -= give
			short -= give
		}
		take(&tapeW, ceil(u*tapeLeast))
		take(&panelW, ceil(u*panelLeast))
		take(&mainW, 0)
		take(&tapeW, 0)
		take(&panelW, 0)
	}
	// the heights: the keypad's row takes what is more or less
	mainH := max(0, n.mainH+r.Dy()-want.Y)

	x, y := r.Min.X+n.pad, r.Min.Y+n.pad
	leftW := mainW
	if n.panelW > 0 {
		leftW += n.colGap + panelW
	}
	// what the tabs widened the window by beyond the columns: the tape's
	// when it shows, else left empty at the right (the display and the
	// keys keep their size)
	if slack := n.tabsW - thisRef.columnsW(n); slack > 0 && r.Dx() >= want.X && n.tapeW > 0 {
		tapeW += slack
	}
	top := y
	g.screen = paint2d.XYWH(x, y, leftW, n.screenH)
	y += n.screenH + n.rowGap
	switch {
	case thisRef.keys && n.panelW > 0:
		g.keypad = paint2d.XYWH(x, y, mainW, mainH)
		g.panel, g.showPanel = paint2d.XYWH(x+mainW+n.colGap, y, panelW, mainH), true
	case thisRef.keys:
		g.keypad = paint2d.XYWH(x, y, mainW, mainH)
	case thisRef.panelOn:
		// a tab that is only a form
		g.panel, g.showPanel = paint2d.XYWH(x, y, leftW, mainH), true
	}
	y += mainH
	if n.bottomH > 0 {
		g.bottom, g.showBottom = paint2d.XYWH(x, y+n.rowGap, leftW, n.bottomH), true
		y += n.rowGap + n.bottomH
	}
	if n.tapeW > 0 && tapeW > 0 {
		g.tape, g.showTape = paint2d.XYWH(x+leftW+n.colGap, top, tapeW, y-top), true
	}
	if n.tabsH > 0 {
		// the tabs at the foot, under the keys and the tape (the owner,
		// 2026-11-15)
		g.tabs, g.showTabs = paint2d.XYWH(x, y+n.rowGap, r.Dx()-2*n.pad, n.tabsH), true
	}
	return g
}

func (thisRef *deskLayout) Arrange(r paint2d.Rect) {
	thisRef.SetBounds(r)
	// the title bar's width or the look's control height changed since the
	// last layout (the frame gave the title bar its caption buttons; a face
	// decoded when first drawn gave the look its true line height): the
	// window is fitted again
	var title float32
	if thisRef.titleWidth != nil {
		title = ceil(thisRef.titleWidth())
	}
	// so is a box that changed size under it (the desktop's frame became
	// the toolkit's, or the other way, after the fit: its border took the
	// content's pixels)
	if seen := [4]float32{title, thisRef.unit(), r.Dx(), r.Dy()}; seen != thisRef.titleSeen {
		thisRef.titleSeen = seen
		if thisRef.titleChanged != nil {
			thisRef.titleChanged()
		}
	}
	local := paint2d.XYWH(0, 0, r.Dx(), r.Dy())
	g := thisRef.place(local)
	put := func(child widget.Component, box paint2d.Rect, shown bool) {
		if !shown {
			box = paint2d.Rect{}
		}
		child.Arrange(box)
	}
	put(thisRef.tabs, g.tabs, g.showTabs)
	put(thisRef.screen, g.screen, true)
	put(thisRef.keypad, g.keypad, thisRef.keys)
	put(thisRef.panel, g.panel, g.showPanel)
	put(thisRef.bottom, g.bottom, g.showBottom)
	put(thisRef.tape, g.tape, g.showTape)
}

// keyGrid is the keypad: equal cells, columns by rows, a key in each, as
// large as the box it is given allows. Unlike a grid of rows that keep
// their content's height, it gives a key less than its natural height
// when the box is shorter (a small screen: the window stops at the work
// area), so every row stays in sight.
type keyGrid struct {
	widget.Base
	cols, rows int
	at         map[widget.Component][2]int // a key's row and column
}

func newKeyGrid() *keyGrid {
	made := &keyGrid{at: map[widget.Component][2]int{}}
	made.Init(made)
	return made
}

// reset empties the grid for cols by rows keys.
func (thisRef *keyGrid) reset(cols, rows int) {
	thisRef.ClearChildren()
	thisRef.cols, thisRef.rows = cols, rows
	thisRef.at = map[widget.Component][2]int{}
}

// place puts key in row, col.
func (thisRef *keyGrid) place(key widget.Component, row, col int) {
	thisRef.Add(key)
	thisRef.at[key] = [2]int{row, col}
}

func (thisRef *keyGrid) gap() float32 {
	if look := thisRef.Look(); look != nil {
		return ceil(style.Dip(look, 6))
	}
	return 6
}

// need is the least the keys' labels take: each cell as wide as the
// widest label with a margin each side (u, the control height, sets it),
// as tall as a control; a key drawn smaller than its button's natural
// size is fine, one whose label is cut is not.
func (thisRef *keyGrid) need(u float32) paint2d.Point {
	if thisRef.cols < 1 || thisRef.rows < 1 {
		return paint2d.Point{}
	}
	look := thisRef.Look()
	cell := u // an icon key's
	for _, key := range thisRef.Children() {
		if button, ok := key.(*widgets.Button); ok && button.Text != "" && look != nil {
			cell = max(cell, ceil(style.ControlAdvanceOf(look, style.RoleButton, button.Text)+u*0.6))
		}
	}
	g := thisRef.gap()
	return paint2d.Pt(float32(thisRef.cols)*cell+float32(thisRef.cols-1)*g, float32(thisRef.rows)*ceil(u)+float32(thisRef.rows-1)*g)
}

// Measure is the keys at their natural size: the widest and the tallest
// key's in every cell.
func (thisRef *keyGrid) Measure(c layout.Constraints) paint2d.Point {
	if thisRef.cols < 1 || thisRef.rows < 1 {
		return c.Constrain(paint2d.Point{})
	}
	var cell paint2d.Point
	for _, key := range thisRef.Children() {
		n := key.Measure(layout.Unbounded())
		cell.X, cell.Y = max(cell.X, ceil(n.X)), max(cell.Y, ceil(n.Y))
	}
	g := thisRef.gap()
	return c.Constrain(paint2d.Pt(float32(thisRef.cols)*cell.X+float32(thisRef.cols-1)*g, float32(thisRef.rows)*cell.Y+float32(thisRef.rows-1)*g))
}

func (thisRef *keyGrid) Arrange(r paint2d.Rect) {
	thisRef.SetBounds(r)
	if thisRef.cols < 1 || thisRef.rows < 1 {
		return
	}
	g := thisRef.gap()
	w := max(0, (r.Dx()-float32(thisRef.cols-1)*g)/float32(thisRef.cols))
	h := max(0, (r.Dy()-float32(thisRef.rows-1)*g)/float32(thisRef.rows))
	for _, key := range thisRef.Children() {
		at := thisRef.at[key]
		key.Arrange(paint2d.XYWH(float32(at[1])*(w+g), float32(at[0])*(h+g), w, h))
	}
}
