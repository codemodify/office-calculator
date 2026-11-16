package main

import (
	"fmt"
	"image"
	"image/draw"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/codemodify/office-calculator/calcapi"
	ui "goframework.io/desktop-ui"
	"goframework.io/desktop-ui/platform"
	"goframework.io/desktop-ui/style"
	"goframework.io/desktop-ui/widget"
	"goframework.io/graphics-paint2d"
)

// settle pumps until the window is fitted to what shows now.
func settle(t *testing.T, application *ui.Application, window *ui.Window, thisRef *view) {
	t.Helper()
	wait(t, application, func() bool {
		w, h, ok := window.ContentFitSize()
		return ok && thisRef.fitW == w && thisRef.fitH == h
	})
	for range 4 {
		application.PumpOnce()
	}
}

// nameOf is c's accessible name.
func nameOf(c widget.Component) string {
	if named, ok := c.(interface{ AccessibleName() string }); ok {
		return named.AccessibleName()
	}
	return ""
}

// mainArea is the display's and the keypad's sizes, in device pixels.
func mainArea(thisRef *view) (screen, keypad paint2d.Point) {
	s, k := thisRef.screen.Bounds(), thisRef.keypad.Bounds()
	return paint2d.Pt(s.Dx(), s.Dy()), paint2d.Pt(k.Dx(), k.Dy())
}

// inside reports whether c is laid out with some size inside the window.
func inside(window *ui.Window, c widget.Component) bool {
	if !c.Visible() || c.Host() == nil {
		return false
	}
	at := widget.DeviceOrigin(c)
	b := c.Bounds()
	box := window.WindowRect()
	return b.Dx() > 0 && b.Dy() > 0 && at.X >= box.Min.X-0.5 && at.Y >= box.Min.Y-0.5 &&
		at.X+b.Dx() <= box.Max.X+0.5 && at.Y+b.Dy() <= box.Max.Y+0.5
}

var frames = []struct {
	name string
	deco platform.Decorations
}{{"the desktop's frame", platform.DecorationsServer}, {"desktop-ui's frame", platform.DecorationsClient}}

// The first size is the basic calculator's, with nothing round it: the
// window is the content's fitted size, the keypad the basic 5 by 6 keys
// (or the title bar's width, which is what decides it), far from the
// 1240 by 760 of before; the window's minimum is that size.
func TestFirstSizeFitsTheBasicCalculator(t *testing.T) {
	for _, decorated := range frames {
		for _, scale := range []float32{1, 2} {
			application, window, thisRef := startWith(t, false, decorated.deco, scale)
			settle(t, application, window, thisRef)
			frame(t, application, window, fmt.Sprintf("gui-first-%d-%v.png", decorated.deco, scale))
			w, h := window.Size()
			fw, fh, _ := window.ContentFitSize()
			if w != fw || h != fh {
				t.Fatalf("%s %vx: the window is %dx%d, the content fits %dx%d", decorated.name, scale, w, h, fw, fh)
			}
			if w > 700 || h > 640 {
				t.Fatalf("%s %vx: the first size is %dx%d", decorated.name, scale, w, h)
			}
			if mw, mh := window.MinSize(); int(mw) != w || int(mh) != h {
				t.Fatalf("%s %vx: the minimum is %vx%v, the size %dx%d", decorated.name, scale, mw, mh, w, h)
			}
			n := thisRef.desk.natural()
			_, keypad := mainArea(thisRef)
			if keypad.X < n.mainW-1 || keypad.X > n.mainW+1 || keypad.Y < n.mainH-1 || keypad.Y > n.mainH+1 {
				t.Fatalf("%s %vx: the keypad is %v, the main area %vx%v", decorated.name, scale, keypad, n.mainW, n.mainH)
			}
			for _, c := range []widget.Component{thisRef.undo, thisRef.redo, thisRef.showTape, thisRef.advanced, thisRef.grouping, thisRef.settings} {
				if !inside(window, c) {
					t.Fatalf("%s %vx: %s is cut from the title bar", decorated.name, scale, nameOf(c))
				}
			}
		}
	}
}

// The tape grows the window by its own width and keeps the main area's
// size; hiding it gives the window its size back.
func TestTheTapeGrowsTheWindow(t *testing.T) {
	for _, decorated := range frames {
		application, window, thisRef := startWith(t, false, decorated.deco, 1)
		settle(t, application, window, thisRef)
		// placed away from the corner: the window grows to the right and
		// down only (the toolkit asks for a size, never a place; desk's
		// KWin and sway on Wayland, KWin on X11 keep the top left)
		if off, ok := window.Surface().(*platform.Offscreen); ok {
			off.SimulatePopups(platform.FrameRect{W: 1600, H: 1000})
			window.Move(300, 200)
			for range 3 {
				application.PumpOnce()
			}
		}
		x0, y0, _ := window.Position()
		w, h := window.Size()
		screen, keypad := mainArea(thisRef)

		if !window.ClickComponent(thisRef.showTape) {
			t.Fatal("no show tape to click")
		}
		wait(t, application, func() bool { return thisRef.state.Settings.Tape && thisRef.showTape.Checked })
		settle(t, application, window, thisRef)
		frame(t, application, window, fmt.Sprintf("gui-tape-%d.png", decorated.deco))
		tw, th := window.Size()
		if tw <= w+100 || th != h {
			t.Fatalf("%s: the tape gave %dx%d from %dx%d", decorated.name, tw, th, w, h)
		}
		if s, k := mainArea(thisRef); s != screen || k != keypad {
			t.Fatalf("%s: the main area went %v %v from %v %v", decorated.name, s, k, screen, keypad)
		}
		if x, y, _ := window.Position(); x != x0 || y != y0 {
			t.Fatalf("%s: showing the tape moved the window from %d,%d to %d,%d", decorated.name, x0, y0, x, y)
		}
		if !inside(window, thisRef.tapeSide) {
			t.Fatalf("%s: the tape is not in the window", decorated.name)
		}

		window.ClickComponent(thisRef.showTape)
		wait(t, application, func() bool { return !thisRef.state.Settings.Tape && !thisRef.showTape.Checked })
		settle(t, application, window, thisRef)
		if bw, bh := window.Size(); bw != w || bh != h {
			t.Fatalf("%s: hiding the tape gave %dx%d, was %dx%d", decorated.name, bw, bh, w, h)
		}
		if x, y, _ := window.Position(); x != x0 || y != y0 {
			t.Fatalf("%s: hiding the tape moved the window from %d,%d to %d,%d", decorated.name, x0, y0, x, y)
		}
		if mw, mh := window.MinSize(); int(mw) != w || int(mh) != h {
			t.Fatalf("%s: the minimum stayed %vx%v", decorated.name, mw, mh)
		}
		if s, k := mainArea(thisRef); s != screen || k != keypad {
			t.Fatalf("%s: the main area went %v %v from %v %v", decorated.name, s, k, screen, keypad)
		}
	}
}

// Advanced grows the window by the tabs and the tax rate, and by the
// panel for a tab with one, the main area the same in every tab; back to
// basic gives the window its size back. With the tape too, both add.
func TestAdvancedGrowsTheWindow(t *testing.T) {
	application, window, thisRef := startWith(t, false, platform.DecorationsServer, 1) // the narrower title bar
	settle(t, application, window, thisRef)
	w, h := window.Size()
	screen, keypad := mainArea(thisRef)

	window.ClickComponent(thisRef.advanced)
	wait(t, application, func() bool { return thisRef.state.Settings.Advanced && thisRef.tabs.Visible() })
	settle(t, application, window, thisRef)
	aw, ah := window.Size()
	if ah <= h || aw < w { // wider only for the tabs' titles at the foot
		t.Fatalf("advanced on Simple gave %dx%d from %dx%d", aw, ah, w, h)
	}
	if s, k := mainArea(thisRef); s != screen || k != keypad {
		t.Fatalf("advanced: the main area went %v %v from %v %v", s, k, screen, keypad)
	}
	if tb, kb := widget.DeviceOrigin(thisRef.tabs).Y, widget.DeviceOrigin(thisRef.keypad).Y+thisRef.keypad.Bounds().Dy(); tb < kb {
		t.Fatalf("the tabs at %v are not under the keys (their foot at %v)", tb, kb)
	}
	for index, mode := range thisRef.modes {
		alt(thisRef, index+1)
		wait(t, application, func() bool { return thisRef.mode.ID == mode.ID })
		settle(t, application, window, thisRef)
		frame(t, application, window, "gui-advanced-"+mode.ID+".png")
		mw, mh := window.Size()
		if mw < w || mh <= h {
			t.Fatalf("%s: the window is %dx%d, smaller than the basic %dx%d", mode.ID, mw, mh, w, h)
		}
		if len(mode.Keypad.Rows) > 0 {
			if _, k := mainArea(thisRef); k.X < keypad.X || k.Y < keypad.Y {
				t.Fatalf("%s: the keypad is %v, smaller than the main area's %v", mode.ID, k, keypad)
			}
			for id, key := range thisRef.keys {
				if !inside(window, key) || key.Bounds().Dx() < style.ControlAdvanceOf(key.Look(), style.RoleButton, key.Text)+2 {
					t.Fatalf("%s: key %s is cut (%v)", mode.ID, id, key.Bounds())
				}
			}
		}
		if thisRef.state.Panel != nil && len(mode.Keypad.Rows) > 0 && mw <= w {
			t.Fatalf("%s: its panel did not widen the window (%d)", mode.ID, mw)
		}
	}

	window.ClickComponent(thisRef.showTape)
	wait(t, application, func() bool { return thisRef.state.Settings.Tape })
	settle(t, application, window, thisRef)
	frame(t, application, window, "gui-advanced-tape.png")
	alt(thisRef, 1)
	wait(t, application, func() bool { return thisRef.mode.ID == calcapi.ModeSimple })
	settle(t, application, window, thisRef)
	if _, k := mainArea(thisRef); k != keypad {
		t.Fatalf("advanced and the tape: the keypad is %v, was %v", k, keypad)
	}
	window.ClickComponent(thisRef.showTape)
	window.ClickComponent(thisRef.advanced)
	wait(t, application, func() bool { return !thisRef.state.Settings.Tape && !thisRef.state.Settings.Advanced })
	settle(t, application, window, thisRef)
	if bw, bh := window.Size(); bw != w || bh != h {
		t.Fatalf("back to basic gave %dx%d, was %dx%d", bw, bh, w, h)
	}
	if s, k := mainArea(thisRef); s != screen || k != keypad {
		t.Fatalf("basic again: the main area went %v %v from %v %v", s, k, screen, keypad)
	}
}

// A window the person made larger is fitted again at the next change; a maximized one
// keeps the desktop's size, the tape sharing it.
func TestTheWindowsOwnSize(t *testing.T) {
	application, window, thisRef := startWith(t, false, platform.DecorationsClient, 1)
	settle(t, application, window, thisRef)
	w, h := window.Size()
	window.SetSize(w+60, h+40)
	for range 4 {
		application.PumpOnce()
	}
	window.ClickComponent(thisRef.showTape)
	wait(t, application, func() bool { return thisRef.state.Settings.Tape })
	settle(t, application, window, thisRef)
	tw, th := window.Size()
	window.ClickComponent(thisRef.showTape)
	wait(t, application, func() bool { return !thisRef.state.Settings.Tape })
	settle(t, application, window, thisRef)
	// fitted again, exactly: a desktop's pixel or two over the size asked
	// for must not stay (the pre-try gate under sway)
	if bw, bh := window.Size(); bw != w || bh != h {
		t.Fatalf("after the tape the window is %dx%d, the fit %dx%d (it was made %dx%d by hand; tape: %dx%d)", bw, bh, w, h, w+60, h+40, tw, th)
	}

	window.SetMaximized(true)
	for range 4 {
		application.PumpOnce()
	}
	if !window.WindowState().Maximized {
		t.Skip("the offscreen desktop did not maximize")
	}
	mw, mh := window.Size()
	window.ClickComponent(thisRef.showTape)
	wait(t, application, func() bool { return thisRef.state.Settings.Tape })
	settle(t, application, window, thisRef)
	if nw, nh := window.Size(); nw != mw || nh != mh {
		t.Fatalf("maximized went %dx%d from %dx%d", nw, nh, mw, mh)
	}
	if !inside(window, thisRef.tapeSide) {
		t.Fatal("maximized: the tape is not in the window")
	}
}

// The title bar: Undo and Redo are icons with names and tips; the three
// toggles keep their lowercase labels, are toggles to a screen reader,
// and light as the daemon says; Settings opens Appearance.
func TestTheTitleBar(t *testing.T) {
	application, window, thisRef := startWith(t, false, platform.DecorationsClient, 1)
	settle(t, application, window, thisRef)
	if window.TitleBar() != thisRef.head || window.CaptionStyle() != style.CaptionMerged {
		t.Fatal("the header bar is not the window's merged caption")
	}
	for _, button := range []struct {
		icon style.ToolIcon
		got  style.ToolIcon
		name string
		tip  string
	}{{style.IconUndo, thisRef.undo.Icon, thisRef.undo.AccessibleName(), thisRef.undo.Tip}, {style.IconRedo, thisRef.redo.Icon, thisRef.redo.AccessibleName(), thisRef.redo.Tip}} {
		if button.got != button.icon || button.name == "" || button.tip == "" {
			t.Fatalf("an icon button: icon %v, name %q, tip %q", button.got, button.name, button.tip)
		}
	}
	for label, button := range map[string]interface {
		widget.Component
	}{"show tape": thisRef.showTape, "advanced": thisRef.advanced, "1k sep": thisRef.grouping} {
		if nameOf(button) != label {
			t.Fatalf("a toggle is named %q, want %q", nameOf(button), label)
		}
	}
	// show tape and advanced are icons, their words the name and the tip
	if thisRef.showTape.Icon == style.IconNone || thisRef.advanced.Icon == style.IconNone || thisRef.showTape.Text != "" ||
		!strings.HasPrefix(thisRef.showTape.Tip, "show tape") || !strings.HasPrefix(thisRef.advanced.Tip, "advanced") ||
		!thisRef.showTape.Toggle || !thisRef.advanced.Toggle || !thisRef.grouping.Toggle || thisRef.grouping.Text != "1k sep" || !strings.HasPrefix(thisRef.grouping.Tip, "Thousands separators") {
		t.Fatalf("the toggles: %v %q, %v %q", thisRef.showTape.Icon, thisRef.showTape.Tip, thisRef.advanced.Icon, thisRef.advanced.Tip)
	}
	if !application.HideWindowMenu() {
		t.Fatal("the window menu button is shown")
	}
	if !thisRef.grouping.Checked {
		t.Fatal("1k sep is off; the daemon says on")
	}
	window.ClickComponent(thisRef.grouping)
	wait(t, application, func() bool { return !thisRef.state.Settings.Grouping && !thisRef.grouping.Checked })
	window.ClickComponent(thisRef.grouping)
	wait(t, application, func() bool { return thisRef.state.Settings.Grouping && thisRef.grouping.Checked })
	if window.Focus() != nil {
		t.Fatalf("a title bar button took the keyboard: %T", window.Focus())
	}
}

// Under every theme pack in the build the title bar holds its buttons in
// the window and the main area keeps its size: the window refits as the
// look changes.
func TestEveryPack(t *testing.T) {
	application, window, thisRef := startWith(t, false, platform.DecorationsClient, 1)
	settle(t, application, window, thisRef)
	packs := style.ListThemes()
	if len(packs) < 20 {
		t.Fatalf("%d packs in the build: desktop-ui-themes-all is not linked", len(packs))
	}
	folder := os.Getenv("OFFICE_CALCULATOR_FRAMES")
	for _, pack := range packs {
		application.SetTheme(style.ThemeOverride{Pack: pack.Name})
		thisRef.fitted = ""
		thisRef.refit()
		settle(t, application, window, thisRef)
		n := thisRef.desk.natural()
		if _, k := mainArea(thisRef); k.X < n.mainW-1 || k.Y < n.mainH-1 {
			t.Fatalf("%s: the keypad is %v, the main area %vx%v", pack.Name, k, n.mainW, n.mainH)
		}
		for _, c := range []widget.Component{thisRef.undo, thisRef.redo, thisRef.showTape, thisRef.advanced, thisRef.grouping, thisRef.settings} {
			if !inside(window, c) {
				t.Fatalf("%s: %s is cut from the title bar", pack.Name, nameOf(c))
			}
		}
		if folder != "" {
			if err := window.WritePNG(filepath.Join(folder, "gui-pack-"+pack.Name+".png")); err != nil {
				t.Fatal(err)
			}
		}
	}
}

// Light until a theme is picked; then the pick, or the shared theme once
// that is asked for.
func TestLightByDefault(t *testing.T) {
	folder := t.TempDir()
	path := filepath.Join(folder, themeFileName)
	theme, err := lightByDefault(path)
	if err != nil || theme.Pack != lightPack {
		t.Fatalf("no file: %+v, %v", theme, err)
	}
	if pack, ok := style.LoadTheme(theme.Pack); !ok || pack.Palette != style.ThemeLight {
		t.Fatalf("the default %q is not a light pack", theme.Pack)
	}
	if err := style.SaveThemeOverride(path, style.ThemeOverride{}); err != nil {
		t.Fatal(err)
	}
	if theme, err := lightByDefault(path); err != nil || !theme.Empty() {
		t.Fatalf("the shared theme asked for: %+v, %v", theme, err)
	}
	if err := style.SaveThemeOverride(path, style.ThemeOverride{Pack: "luna"}); err != nil {
		t.Fatal(err)
	}
	if theme, err := lightByDefault(path); err != nil || theme.Pack != "luna" {
		t.Fatalf("luna picked: %+v, %v", theme, err)
	}
	if err := os.WriteFile(path, []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	if theme, err := lightByDefault(path); err == nil || theme.Pack != lightPack {
		t.Fatalf("a broken file: %+v, %v", theme, err)
	}
}

// The window starts light under a look.json that says a dark pack: the
// calculator's own theme is over it.
func TestStartsLight(t *testing.T) {
	theme, _ := lightByDefault("")
	application := ui.New(ui.Options{Headless: true, Scale: 1, DisableLookWatch: true, Look: style.DarkLook(), Theme: theme})
	if got := application.Appearance(); got.Theme != style.ThemeLight {
		t.Fatalf("starts %v (%s)", got.Theme, got.Name)
	}
}

// The frame changing on an open window (the desktop's to desktop-ui's: the
// title bar gains its caption buttons) refits the window, so nothing in
// the title bar is cut.
func TestTheFrameChanging(t *testing.T) {
	application, window, thisRef := startWith(t, false, platform.DecorationsServer, 1)
	settle(t, application, window, thisRef)
	before, _ := window.Size()
	window.SetDecorations(platform.DecorationsClient)
	for range 6 {
		application.PumpOnce()
	}
	settle(t, application, window, thisRef)
	after, _ := window.Size()
	if window.Caption() != nil && after <= before {
		t.Fatalf("the toolkit's frame kept the width %d (was %d)", after, before)
	}
	for _, c := range []widget.Component{thisRef.undo, thisRef.redo, thisRef.showTape, thisRef.advanced, thisRef.grouping, thisRef.settings} {
		if !inside(window, c) {
			t.Fatalf("%s is cut from the title bar after the frame changed", nameOf(c))
		}
	}
}

// On a 1366 by 768 screen, advanced with the tape on the tallest and the
// widest tabs keeps the window on the screen's work area (the pre-try
// gate's find: Programmer asked for 1321 by 810 and its last keys went
// under the screen's edge); every key stays in the window.
func TestASmallScreen(t *testing.T) {
	for _, decorated := range frames {
		application, window, thisRef := startWith(t, false, decorated.deco, 1)
		off, ok := window.Surface().(*platform.Offscreen)
		if !ok {
			t.Skip("not an offscreen surface")
		}
		off.SimulatePopups(platform.FrameRect{W: 1366, H: 768})
		window.Move(400, 300)
		settle(t, application, window, thisRef)
		window.ClickComponent(thisRef.advanced)
		window.ClickComponent(thisRef.showTape)
		wait(t, application, func() bool { return thisRef.state.Settings.Advanced && thisRef.state.Settings.Tape })
		for index, mode := range thisRef.modes {
			alt(thisRef, index+1)
			wait(t, application, func() bool { return thisRef.mode.ID == mode.ID })
			settle(t, application, window, thisRef)
			frame(t, application, window, fmt.Sprintf("gui-small-%d-%s.png", decorated.deco, mode.ID))
			w, h := window.Size()
			x, y, _ := window.Position()
			if w > 1366 || h > 768 || x < 0 || y < 0 || x+w > 1366 || y+h > 768 {
				t.Fatalf("%s %s: the window is %dx%d at %d,%d, off the 1366x768 work area", decorated.name, mode.ID, w, h, x, y)
			}
			pad := widget.DeviceOrigin(thisRef.keypad)
			pb := thisRef.keypad.Bounds()
			for id, key := range thisRef.keys {
				at, b := widget.DeviceOrigin(key), key.Bounds()
				if !inside(window, key) || at.X < pad.X-0.5 || at.Y < pad.Y-0.5 || at.X+b.Dx() > pad.X+pb.Dx()+0.5 || at.Y+b.Dy() > pad.Y+pb.Dy()+0.5 {
					t.Fatalf("%s %s: key %s is out of the window or the keypad (%v at %v)", decorated.name, mode.ID, id, b, at)
				}
			}
		}
	}
}

// The tape's and advanced's toggles are the framework's marks for them,
// and lit while on in Breeze 6, light and night: the pressed face differs
// from the one at rest, and the mark is drawn on it.
func TestTheTogglesLitInBreeze(t *testing.T) {
	for _, pack := range []string{"breeze6", "breeze6-night"} {
		application, window, thisRef := startWith(t, false, platform.DecorationsClient, 1)
		if thisRef.showTape.Icon != style.IconTape || thisRef.advanced.Icon != style.IconMoreFunctions {
			t.Fatalf("the toggles' marks are %v and %v", thisRef.showTape.Icon, thisRef.advanced.Icon)
		}
		application.SetTheme(style.ThemeOverride{Pack: pack})
		settle(t, application, window, thisRef)
		off := crop(t, window, thisRef.showTape)
		window.ClickComponent(thisRef.showTape)
		window.ClickComponent(thisRef.advanced)
		wait(t, application, func() bool { return thisRef.showTape.Checked && thisRef.advanced.Checked })
		settle(t, application, window, thisRef)
		window.RequestFocus(nil)
		for range 6 {
			application.PumpOnce()
		}
		on := crop(t, window, thisRef.showTape)
		if differ(off, on) < 0.05 {
			t.Fatalf("%s: show tape looks the same on and off", pack)
		}
		if inks(on) < 2 {
			t.Fatalf("%s: show tape, on, has no mark on its face", pack)
		}
		if folder := os.Getenv("OFFICE_CALCULATOR_FRAMES"); folder != "" {
			_ = window.WritePNG(filepath.Join(folder, "gui-toggles-on-"+pack+".png"))
		}
	}
}

// crop is c's pixels as the window paints them.
func crop(t *testing.T, window *ui.Window, c widget.Component) image.Image {
	t.Helper()
	path := filepath.Join(t.TempDir(), "w.png")
	if err := window.WritePNG(path); err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	img, err := png.Decode(f)
	if err != nil {
		t.Fatal(err)
	}
	at, b := widget.DeviceOrigin(c), c.Bounds()
	r := image.Rect(int(at.X), int(at.Y), int(at.X+b.Dx()), int(at.Y+b.Dy()))
	out := image.NewRGBA(image.Rect(0, 0, r.Dx(), r.Dy()))
	draw.Draw(out, out.Bounds(), img, r.Min, draw.Src)
	return out
}

// differ is the share of pixels that are not the same in a and b.
func differ(a, b image.Image) float64 {
	n, d := 0, 0
	r := a.Bounds().Intersect(b.Bounds())
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			n++
			if a.At(x, y) != b.At(x, y) {
				d++
			}
		}
	}
	if n == 0 {
		return 0
	}
	return float64(d) / float64(n)
}

// inks counts the colours in img that are far from its commonest one: a
// face with a mark on it has some.
func inks(img image.Image) int {
	count := map[[3]uint32]int{}
	r := img.Bounds()
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			cr, cg, cb, _ := img.At(x, y).RGBA()
			count[[3]uint32{cr >> 8, cg >> 8, cb >> 8}]++
		}
	}
	var face [3]uint32
	best := 0
	for c, k := range count {
		if k > best {
			face, best = c, k
		}
	}
	far := 0
	for c, k := range count {
		dist := absDiff(c[0], face[0]) + absDiff(c[1], face[1]) + absDiff(c[2], face[2])
		if dist > 120 && k > 0 {
			far += k
		}
	}
	return far
}

func absDiff(a, b uint32) uint32 {
	if a > b {
		return a - b
	}
	return b - a
}

// meanOf is img's average colour, on 0..255.
func meanOf(img image.Image) [3]float64 {
	var s [3]float64
	n := 0.0
	r := img.Bounds()
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			cr, cg, cb, _ := img.At(x, y).RGBA()
			s[0] += float64(cr >> 8)
			s[1] += float64(cg >> 8)
			s[2] += float64(cb >> 8)
			n++
		}
	}
	for i := range s {
		s[i] /= max(n, 1)
	}
	return s
}

// "1k sep" (thousands separators), on by default, shows it clearly, under either frame,
// in Breeze 6 light and night and in both high-contrast schemes: on, the
// toggle's face is nearer the look's selection colour than off by a clear margin
// (goframework R288: a latched push face in Breeze was a shade 3 levels
// from off, in High Contrast the same black face).
func TestTheSeparatorsToggleShowsItsState(t *testing.T) {
	for _, decorated := range frames {
		for _, pack := range []string{"breeze6", "breeze6-night", "win-highcontrast", "win-highcontrast-light"} {
			application, window, thisRef := startWith(t, false, decorated.deco, 1)
			application.SetTheme(style.ThemeOverride{Pack: pack})
			settle(t, application, window, thisRef)
			if !thisRef.grouping.Checked {
				t.Fatal("1k sep is off; the daemon says on")
			}
			quiet := func() image.Image {
				window.RequestFocus(nil)
				window.Inject(platform.Event{Kind: platform.EventPointerLeave}) // no hover on it
				for range 6 {
					application.PumpOnce()
				}
				return crop(t, window, thisRef.grouping)
			}
			on := quiet()
			window.ClickComponent(thisRef.grouping)
			wait(t, application, func() bool { return !thisRef.grouping.Checked })
			off := quiet()
			accent := thisRef.grouping.Look().Palette().Selection
			near := func(img image.Image) float64 {
				m := meanOf(img)
				d := 0.0
				for i, a := range []float32{accent.R, accent.G, accent.B} {
					v := m[i] - float64(a*255)
					d += max(v, -v)
				}
				return d
			}
			if near(off)-near(on) < 20 {
				t.Errorf("%s %s: on is %.0f from the accent, off %.0f (on %v, off %v): not clearly on", decorated.name, pack, near(on), near(off), meanOf(on), meanOf(off))
			}
			if folder := os.Getenv("OFFICE_CALCULATOR_FRAMES"); folder != "" {
				for name, img := range map[string]image.Image{"on": on, "off": off} {
					f, err := os.Create(filepath.Join(folder, fmt.Sprintf("gui-separators-%d-%s-%s.png", decorated.deco, pack, name)))
					if err == nil {
						_ = png.Encode(f, img)
						f.Close()
					}
				}
			}
			window.ClickComponent(thisRef.grouping)
			wait(t, application, func() bool { return thisRef.grouping.Checked })
		}
	}
}
