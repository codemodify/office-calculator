package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/codemodify/office-calculator/calcapi"
	"github.com/codemodify/office-calculator/engine"
	"github.com/codemodify/office-calculator/internal/service"
	ui "goframework.io/desktop-ui"
	widgets "goframework.io/desktop-ui-widgets"
	"goframework.io/desktop-ui/layout"
	"goframework.io/desktop-ui/platform"
	"goframework.io/desktop-ui/style"
	"goframework.io/desktop-ui/widget"
)

// start runs the view in an offscreen window against the daemon's
// calculator in this process, as a renderer connected to it, every tab
// shown (Settings.Advanced).
func start(t *testing.T) (*ui.Application, *ui.Window, *view) {
	return startAs(t, true)
}

// startAs is start, advanced or basic, as a daemon starts.
func startAs(t *testing.T, advanced bool) (*ui.Application, *ui.Window, *view) {
	return startWith(t, advanced, platform.DecorationsAuto, 1)
}

// startWith is startAs under a frame (the desktop's, the toolkit's) and
// at a display scale.
func startWith(t *testing.T, advanced bool, decorations platform.Decorations, scale float32) (*ui.Application, *ui.Window, *view) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	theme, _ := lightByDefault("") // the calculator's own, as it starts
	application := ui.New(ui.Options{Headless: true, Scale: scale, DisableLookWatch: true, Theme: theme})
	window, err := application.NewWindow(platform.WindowOptions{Title: "office-calculator", Width: 480, Height: 560, Headless: true, Decorations: decorations})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(window.Close)
	thisRef := newView(window)
	calculator := service.New(engine.Saved{}, func(state calcapi.State) {
		application.Post(func() { thisRef.show(state) })
	}, nil)
	thisRef.calculator = calculator
	if advanced {
		state, _ := calculator.State(context.Background())
		state.Settings.Advanced = true
		calculator.SetSettings(context.Background(), state.Settings)
	}
	shown := 1
	if advanced {
		shown = 9
	}
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	thisRef.start(ctx)
	thisRef.attach()
	thisRef.screen.setLink("", false) // as link.Start tells it once connected
	thisRef.connected(true)
	calculator.Connected(+1)
	wait(t, application, func() bool {
		return thisRef.state.Clients == 1 && len(thisRef.all) == 9 && len(thisRef.modes) == shown && thisRef.mode.ID != ""
	})
	return application, window, thisRef
}

func wait(t *testing.T, application *ui.Application, condition func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for !condition() {
		if time.Now().After(deadline) {
			t.Fatal("the condition did not come true")
		}
		application.PumpOnce()
		time.Sleep(5 * time.Millisecond)
	}
	application.PumpOnce()
}

// typeText types text with the window's keyboard on nothing: the keys and
// the characters reach the window's content.
func typeText(thisRef *view, text string) {
	thisRef.window.RequestFocus(nil)
	thisRef.window.Type(text)
}

// alt presses Alt with a digit, to the root.
func alt(thisRef *view, digit int) bool {
	return thisRef.key(widget.KeyEvent{Key: platform.Key0 + platform.Key(digit), Rune: rune('0' + digit), Mods: platform.ModAlt})
}

// frame writes the window into OFFICE_CALCULATOR_FRAMES, where it is set.
func frame(t *testing.T, application *ui.Application, window *ui.Window, name string) {
	t.Helper()
	folder := os.Getenv("OFFICE_CALCULATOR_FRAMES")
	if folder == "" {
		return
	}
	for range 10 {
		application.PumpOnce()
	}
	if err := window.WritePNG(filepath.Join(folder, name)); err != nil {
		t.Fatal(err)
	}
}

func TestTypingAndKeys(t *testing.T) {
	application, window, thisRef := start(t)
	alt(thisRef, 1)
	wait(t, application, func() bool { return thisRef.state.Mode == calcapi.ModeSimple && thisRef.mode.ID == calcapi.ModeSimple })
	if thisRef.tabs.Selected != 0 {
		t.Fatalf("the tab bar shows tab %d", thisRef.tabs.Selected)
	}
	typeText(thisRef, "1250*(3+4")
	wait(t, application, func() bool { return thisRef.state.Display == "8,750" })
	thisRef.key(widget.KeyEvent{Key: platform.KeyReturn})
	wait(t, application, func() bool { return thisRef.state.Evaluated })
	typeText(thisRef, "120")
	thisRef.key(widget.KeyEvent{Key: platform.KeyP, Rune: 'p', Mods: platform.ModCtrl}) // M+
	wait(t, application, func() bool { return thisRef.state.Memory == "120" })
	typeText(thisRef, "2/3=")
	wait(t, application, func() bool { return thisRef.state.Approximate && len(thisRef.state.Tape) == 2 })
	if thisRef.tape.Count != 2 {
		t.Fatalf("the tape shows %d lines", thisRef.tape.Count)
	}
	if line := thisRef.entryText(thisRef.lines[0]); line != "1,250 × (3 + 4) = 8,750" {
		t.Errorf("the tape's line is %q", line)
	}
	frame(t, application, window, "gui-simple.png")
}

func TestBackspaceAndEscape(t *testing.T) {
	application, _, thisRef := start(t)
	alt(thisRef, 1)
	wait(t, application, func() bool { return thisRef.mode.ID == calcapi.ModeSimple })
	typeText(thisRef, "123")
	wait(t, application, func() bool { return thisRef.state.Display == "123" })
	thisRef.key(widget.KeyEvent{Key: platform.KeyBackspace})
	wait(t, application, func() bool { return thisRef.state.Display == "12" })
	thisRef.key(widget.KeyEvent{Key: platform.KeyEscape})
	wait(t, application, func() bool { return thisRef.state.Expression == "" && thisRef.state.Display == "0" })
}

func TestTabsByKeys(t *testing.T) {
	application, _, thisRef := start(t)
	alt(thisRef, 5)
	wait(t, application, func() bool { return thisRef.mode.ID == calcapi.ModeScience })
	thisRef.key(widget.KeyEvent{Key: platform.KeyTab, Mods: platform.ModCtrl})
	wait(t, application, func() bool { return thisRef.mode.ID == calcapi.ModeMath })
	thisRef.key(widget.KeyEvent{Key: platform.KeyTab, Mods: platform.ModCtrl | platform.ModShift})
	thisRef.key(widget.KeyEvent{Key: platform.Key9, Rune: '9', Mods: platform.ModCtrl | platform.ModAlt})
	wait(t, application, func() bool { return thisRef.mode.ID == calcapi.ModeDates })
	if thisRef.tabs.Selected != 8 || len(thisRef.keys) != len(flatten(thisRef.mode.Keypad)) {
		t.Fatalf("tab %d, %d keys", thisRef.tabs.Selected, len(thisRef.keys))
	}
	if tip := thisRef.tabs.TabTip(8); !strings.HasSuffix(tip, "(Alt+9)") {
		t.Errorf("the tab's tip is %q", tip)
	}
}

func flatten(keypad calcapi.Keypad) []calcapi.Key {
	var keys []calcapi.Key
	for _, row := range keypad.Rows {
		keys = append(keys, row...)
	}
	return keys
}

// Office is a desk calculator: a column of numbers added, its total onto
// the tape with the item count.
func TestOfficeColumn(t *testing.T) {
	application, window, thisRef := start(t)
	alt(thisRef, 1)
	wait(t, application, func() bool { return thisRef.mode.ID == calcapi.ModeSimple })
	if !alt(thisRef, 2) {
		t.Fatal("Alt+2 was not taken")
	}
	wait(t, application, func() bool { return thisRef.mode.ID == calcapi.ModeOffice && thisRef.tabs.Selected == 1 })
	typeText(thisRef, "1250+254.50+")
	wait(t, application, func() bool { return len(thisRef.state.Tape) == 2 })
	typeText(thisRef, "99.5-")
	wait(t, application, func() bool { return len(thisRef.state.Tape) == 3 })
	thisRef.key(widget.KeyEvent{Key: platform.KeyInsert}) // the total
	wait(t, application, func() bool { return len(thisRef.state.Tape) == 4 })
	total := thisRef.lines[3]
	if total.Mark != "*" && total.Mark != "∗" || total.Items != 3 {
		t.Fatalf("the total is %+v", total)
	}
	if text := thisRef.entryText(total); !strings.Contains(text, "1,405") || !strings.Contains(text, "(3 items)") {
		t.Errorf("the total reads %q", text)
	}
	if thisRef.state.Panel != nil && len(thisRef.panel.sections) == 0 {
		t.Error("the panel is not shown")
	}
	frame(t, application, window, "gui-office.png")
}

// Math's solver is a panel: its fields typed in, the roots in its rows; the
// fields are not built again as the state comes, so the one typed in keeps
// the focus.
func TestMathSolver(t *testing.T) {
	application, window, thisRef := start(t)
	alt(thisRef, 6)
	wait(t, application, func() bool { return thisRef.mode.ID == calcapi.ModeMath && thisRef.panel.fields["a"] != nil })
	a := thisRef.panel.fields["a"]
	fill := func(id, text string) {
		field := thisRef.panel.fields[id]
		window.RequestFocus(field.text)
		window.Type(text)
		window.Press(platform.KeyReturn)
		wait(t, application, func() bool { return thisRef.panel.sections[0].section.Fields != nil && value(thisRef, id) == text })
	}
	fill("a", "1")
	fill("b", "-3")
	fill("c", "2")
	if thisRef.panel.fields["a"] != a {
		t.Error("the panel was built again")
	}
	if !thisRef.panel.fields["c"].text.Focused() {
		t.Error("the field lost the focus")
	}
	rows := thisRef.panel.sections[0].section.Rows
	if !slices.ContainsFunc(rows, func(row calcapi.Row) bool { return row.Value == "2" && row.Strong }) ||
		!slices.ContainsFunc(rows, func(row calcapi.Row) bool { return row.Value == "1" && row.Strong }) {
		t.Fatalf("the rows are %+v", rows)
	}
	if len(thisRef.panel.sections[0].rows.Children()) != len(rows) {
		t.Errorf("%d rows shown of %d", len(thisRef.panel.sections[0].rows.Children()), len(rows))
	}
	// a digit typed in a field is the field's, not the keypad's
	display := thisRef.state.Display
	thisRef.panel.fields["c"].text.TextInput('7')
	application.PumpOnce()
	if thisRef.state.Display != display {
		t.Error("the keypad took the field's digit")
	}
	thisRef.panel.fields["c"].text.KeyPress(widget.KeyEvent{Key: platform.KeyBackspace})
	frame(t, application, window, "gui-math.png")

	// the select set as the daemon has it tells the daemon nothing
	combo := thisRef.panel.fields["equation"].combo
	linear := slices.IndexFunc(thisRef.panel.fields["equation"].field.Options, func(option calcapi.Option) bool { return option.Value == "linear" })
	if linear != 0 || combo.Selected == linear {
		t.Fatalf("linear is option %d, %d selected", linear, combo.Selected)
	}
	shown := combo.Selected
	combo.Select(linear)
	combo.Select(shown)
	wait(t, application, func() bool { return len(thisRef.calls) == 0 })
	if value(thisRef, "equation") == "linear" {
		t.Fatal("the daemon was told a choice the window made")
	}
	// the person's choice of the select builds the fields of another
	// equation
	window.RequestFocus(combo)
	window.Press(platform.KeyHome)
	wait(t, application, func() bool { return thisRef.panel.fields["c"] == nil && thisRef.panel.fields["a"] != nil })
}

func value(thisRef *view, id string) string {
	for _, section := range thisRef.state.Panel.Sections {
		for _, field := range section.Fields {
			if field.ID == id {
				return field.Value
			}
		}
	}
	return ""
}

// A key the tab disables (Programmer's digits a base has not) is greyed out
// and does nothing, from the keyboard or the button.
func TestDisabledKey(t *testing.T) {
	application, _, thisRef := start(t)
	alt(thisRef, 7)
	wait(t, application, func() bool { return thisRef.mode.ID == calcapi.ModeProgrammer && len(thisRef.disabled) > 0 })
	if !thisRef.disabled["A"] || thisRef.keys["A"].Enabled() {
		t.Fatalf("A is not disabled in DEC: %v", thisRef.state.Disabled)
	}
	typeText(thisRef, "7")
	wait(t, application, func() bool { return thisRef.state.Display == "7" })
	thisRef.press("A")
	typeText(thisRef, "A")
	typeText(thisRef, "1")
	wait(t, application, func() bool { return thisRef.state.Display == "71" })
	thisRef.key(widget.KeyEvent{Key: platform.KeyF5}) // HEX: A is a digit now
	wait(t, application, func() bool { return !thisRef.disabled["A"] })
	if !thisRef.keys["A"].Enabled() {
		t.Error("A is still greyed out in HEX")
	}
}

// Programmer's bits are a table whose cells flip a bit each.
func TestBitCell(t *testing.T) {
	application, window, thisRef := start(t)
	alt(thisRef, 7)
	wait(t, application, func() bool { return thisRef.mode.ID == calcapi.ModeProgrammer && len(thisRef.panel.sections) > 0 })
	section := thisRef.panel.sections[0]
	if section.table == nil || section.section.Table.CellAction == nil {
		t.Skip("no bit table")
	}
	table := section.table
	rows := len(section.section.Table.Rows)
	cols := len(section.section.Table.Columns)
	window.RequestFocus(table)
	table.SelectCell(rows-1, cols-1) // bit 0
	window.Press(platform.KeyReturn)
	wait(t, application, func() bool { return thisRef.state.Display == "1" })
	window.Press(platform.KeyLeft) // bit 1
	window.Press(platform.KeySpace)
	wait(t, application, func() bool { return thisRef.state.Display == "3" })
	if widget.TooltipText(table) == "" {
		t.Error("the bits have no tip")
	}
	frame(t, application, window, "gui-programmer.png")
}

// TestFrames writes each tab, for looking at (OFFICE_CALCULATOR_FRAMES).
func TestFrames(t *testing.T) {
	if os.Getenv("OFFICE_CALCULATOR_FRAMES") == "" {
		t.Skip("OFFICE_CALCULATOR_FRAMES is not set")
	}
	application, window, thisRef := start(t)
	for index, mode := range thisRef.modes {
		alt(thisRef, index+1)
		wait(t, application, func() bool { return thisRef.mode.ID == mode.ID })
		frame(t, application, window, "gui-tab-"+mode.ID+".png")
	}
	alt(thisRef, 8)
	wait(t, application, func() bool { return thisRef.mode.ID == calcapi.ModeFinancial })
	frame(t, application, window, "gui-financial.png")
}

// acts counts the panel's actions run, as the daemon hears them.
type acts struct {
	calcapi.Calculator
	lock sync.Mutex
	ran  []string
}

func (thisRef *acts) Act(ctx context.Context, action calcapi.ActionInput) (calcapi.State, error) {
	thisRef.lock.Lock()
	thisRef.ran = append(thisRef.ran, action.ID)
	thisRef.lock.Unlock()
	return thisRef.Calculator.Act(ctx, action)
}

func (thisRef *acts) count() []string {
	thisRef.lock.Lock()
	defer thisRef.lock.Unlock()
	return slices.Clone(thisRef.ran)
}

// Return in a panel's field commits it; a second Return, or Ctrl+Return,
// presses the section's primary button (Financial's Compute PMT).
func TestFieldReturn(t *testing.T) {
	application, window, thisRef := start(t)
	counted := &acts{Calculator: thisRef.calculator}
	thisRef.calculator = counted
	alt(thisRef, 8)
	wait(t, application, func() bool { return thisRef.mode.ID == calcapi.ModeFinancial && thisRef.panel.fields["n"] != nil })
	field := thisRef.panel.fields["n"]
	window.RequestFocus(field.text)
	window.Type("360")
	window.Press(platform.KeyReturn)
	wait(t, application, func() bool { return value(thisRef, "n") == "360" })
	if ran := counted.count(); len(ran) != 0 {
		t.Fatalf("the first Return ran %v", ran)
	}
	window.Press(platform.KeyReturn)
	wait(t, application, func() bool { return len(thisRef.calls) == 0 })
	window.Type("0")
	window.Press(platform.KeyReturn, platform.ModCtrl)
	wait(t, application, func() bool { return value(thisRef, "n") == "3600" && len(counted.count()) == 2 })
	if ran := counted.count(); ran[0] != "compute-pmt" || ran[1] != "compute-pmt" {
		t.Errorf("ran %v", ran)
	}
}

// The tape is hidden until asked for: the "show tape" toggle shows it, in
// every renderer (Settings.Tape), and again hides it. Ctrl+T is no longer
// its key (the owner, 2026-11-13): it does nothing, nor presses a key of
// Science's (t is tan there).
func TestTapeToggle(t *testing.T) {
	application, window, thisRef := start(t)
	if thisRef.state.Settings.Tape || strings.Contains(thisRef.built, "true/") && strings.HasSuffix(thisRef.built, "true") {
		t.Fatalf("the tape is shown before it was asked for: %q", thisRef.built)
	}
	frame(t, application, window, "gui-tape-hidden.png")
	if !window.ClickComponent(thisRef.showTape) {
		t.Fatal("no Show tape box to click")
	}
	wait(t, application, func() bool {
		return thisRef.state.Settings.Tape && strings.HasSuffix(thisRef.built, "true") && thisRef.showTape.Checked
	})
	frame(t, application, window, "gui-tape-shown.png")
	window.ClickComponent(thisRef.showTape)
	wait(t, application, func() bool { return !thisRef.state.Settings.Tape && strings.HasSuffix(thisRef.built, "false") })

	alt(thisRef, 5) // Science: t is tan
	wait(t, application, func() bool { return thisRef.mode.ID == calcapi.ModeScience })
	typeText(thisRef, "2")
	wait(t, application, func() bool { return thisRef.state.Display == "2" })
	before := thisRef.state.Expression
	thisRef.window.RequestFocus(nil)
	window.Press(platform.KeyT, platform.ModCtrl)
	if thisRef.key(widget.KeyEvent{Key: platform.KeyT, Rune: 't', Mods: platform.ModCtrl}) {
		t.Fatal("Ctrl+T is still taken")
	}
	for range 20 {
		application.PumpOnce()
		time.Sleep(5 * time.Millisecond)
	}
	if thisRef.state.Settings.Tape || thisRef.state.Expression != before || thisRef.state.Display != "2" {
		t.Fatalf("Ctrl+T did something: tape %v, %q, %q", thisRef.state.Settings.Tape, thisRef.state.Expression, thisRef.state.Display)
	}
}

// The window starts basic: Simple's keypad, no tab bar; the advanced toggle
// shows every tab, and back to basic shows Simple again. Ctrl+A is no
// longer its key (the owner, 2026-11-13): it does nothing.
func TestAdvancedToggle(t *testing.T) {
	application, window, thisRef := startAs(t, false)
	if thisRef.state.Mode != calcapi.ModeSimple || thisRef.mode.ID != calcapi.ModeSimple || len(thisRef.modes) != 1 {
		t.Fatalf("starts on %s with %d tabs", thisRef.state.Mode, len(thisRef.modes))
	}
	if thisRef.tabs.Visible() || thisRef.advanced.Checked || thisRef.taxRow.Visible() {
		t.Fatal("the tab bar, Office's tax rate, or Advanced checked, while basic")
	}
	if _, ok := thisRef.keys[calcapi.KeyEquals]; !ok {
		t.Fatal("Simple's keypad is not shown")
	}
	// the other tabs' keys do nothing while basic
	if alt(thisRef, 2) {
		t.Fatal("Alt+2 taken while basic")
	}
	frame(t, application, window, "gui-basic.png")

	thisRef.window.RequestFocus(nil)
	window.Press(platform.KeyA, platform.ModCtrl)
	if thisRef.key(widget.KeyEvent{Key: platform.KeyA, Rune: 'a', Mods: platform.ModCtrl}) {
		t.Fatal("Ctrl+A is still taken")
	}
	for range 20 {
		application.PumpOnce()
		time.Sleep(5 * time.Millisecond)
	}
	if thisRef.state.Settings.Advanced || len(thisRef.modes) != 1 {
		t.Fatal("Ctrl+A showed every tab")
	}

	if !window.ClickComponent(thisRef.advanced) {
		t.Fatal("no Advanced box to click")
	}
	wait(t, application, func() bool {
		return thisRef.state.Settings.Advanced && len(thisRef.modes) == 9 && thisRef.tabs.Visible() && thisRef.advanced.Checked && thisRef.taxRow.Visible()
	})
	if len(thisRef.tabs.Titles) != 9 || thisRef.tabs.Selected != 0 {
		t.Fatalf("the tab bar: %v, %d", thisRef.tabs.Titles, thisRef.tabs.Selected)
	}
	alt(thisRef, 7)
	wait(t, application, func() bool { return thisRef.mode.ID == calcapi.ModeProgrammer && thisRef.tabs.Selected == 6 })
	frame(t, application, window, "gui-advanced.png")

	// the box, as another renderer would: back to Simple, the bar hidden
	thisRef.setAdvanced(false)
	wait(t, application, func() bool {
		return !thisRef.state.Settings.Advanced && thisRef.mode.ID == calcapi.ModeSimple && !thisRef.tabs.Visible() && len(thisRef.tabs.Titles) == 1
	})
	if thisRef.tabs.Selected != 0 || thisRef.advanced.Checked {
		t.Fatalf("basic again: tab %d, checked %v", thisRef.tabs.Selected, thisRef.advanced.Checked)
	}
}

// The connection's status shows on the display, in full as it grows and
// shrinks: Label.SetText lays the row out again (R1), and the display says
// why it waits rather than "connecting…" for ever (R9). The longest status
// shows whole at the approved size, under either frame, at 1x and 1.75x,
// with the host's faces and (a child run) with the bundled faces alone: it
// wraps in the room the indicators leave (goframework R179: with
// GoFramework UI's metrics it was cut, 287 of 291 pixels).
func TestConnectionStatus(t *testing.T) {
	if os.Getenv(style.SystemFontsEnv) != "0" {
		t.Run("bundled faces", func(t *testing.T) {
			run := exec.Command(os.Args[0], "-test.run=^TestConnectionStatus$", "-test.count=1")
			run.Env = append(os.Environ(), style.SystemFontsEnv+"=0")
			if out, err := run.CombinedOutput(); err != nil {
				t.Fatalf("with the bundled faces alone: %v\n%s", err, out)
			}
		})
	}
	for _, f := range frames {
		for _, scale := range []float32{1, 1.75} {
			application, window, thisRef := startWith(t, true, f.deco, scale)
			settle(t, application, window, thisRef)
			status := thisRef.screen.status
			for _, step := range []struct {
				text    string
				problem bool
				tone    widgets.LabelTone
			}{
				{"connecting…", false, widgets.ToneMuted},
				{"can't reach the daemon, retrying in 4s", true, widgets.ToneDanger},
				{"connecting…", false, widgets.ToneMuted},
			} {
				thisRef.screen.setLink(step.text, step.problem)
				for range 3 {
					application.PumpOnce()
				}
				// whole: one line within its width, or its wrapped lines
				// within its height
				b := status.Bounds()
				need := status.Measure(layout.Unbounded())
				if status.Wrap {
					need = status.Measure(layout.Loose(b.Dx(), -1))
				}
				if status.Text != step.text || status.Tone != step.tone || need.X > b.Dx()+0.5 || need.Y > b.Dy()+0.5 {
					t.Errorf("%s at %gx, %q: shown %q, tone %v, in %.1fx%.1f, its lines %.1fx%.1f", f.name, scale, step.text, status.Text, status.Tone, b.Dx(), b.Dy(), need.X, need.Y)
				}
			}
			thisRef.screen.setLink("", false)
			wait(t, application, func() bool { return status.Text == "" })
		}
	}
}

// Undo and Redo: the buttons follow State.CanUndo and CanRedo; Ctrl+Z
// undoes, Ctrl+Y and Ctrl+Shift+Z redo, with the keyboard on the keypad; a
// text field with the focus keeps the keys for its own text.
func TestUndoAndRedo(t *testing.T) {
	application, window, thisRef := startAs(t, false)
	if thisRef.undo.Enabled() || thisRef.redo.Enabled() {
		t.Fatal("Undo or Redo enabled with nothing to undo")
	}
	typeText(thisRef, "12+3")
	thisRef.key(widget.KeyEvent{Key: platform.KeyReturn})
	wait(t, application, func() bool { return thisRef.state.Evaluated && thisRef.undo.Enabled() && !thisRef.redo.Enabled() })

	thisRef.window.RequestFocus(nil)
	window.Press(platform.KeyZ, platform.ModCtrl)
	wait(t, application, func() bool {
		return !thisRef.state.Evaluated && thisRef.state.Expression == "12 + 3" && thisRef.redo.Enabled()
	})
	if !window.ClickComponent(thisRef.undo) {
		t.Fatal("no Undo button to click")
	}
	wait(t, application, func() bool { return thisRef.state.Expression == "12 +" })
	window.Press(platform.KeyY, platform.ModCtrl)
	wait(t, application, func() bool { return thisRef.state.Expression == "12 + 3" })
	window.Press(platform.KeyZ, platform.ModCtrl|platform.ModShift)
	wait(t, application, func() bool { return thisRef.state.Evaluated && !thisRef.redo.Enabled() })

	// Office's tax rate field has the focus: Ctrl+Z is the field's
	window.ClickComponent(thisRef.advanced)
	wait(t, application, func() bool { return thisRef.taxRow.Visible() })
	alt(thisRef, 1)
	wait(t, application, func() bool { return thisRef.state.Mode == calcapi.ModeSimple })
	expression := thisRef.state.Expression
	thisRef.window.RequestFocus(thisRef.taxRate)
	window.Press(platform.KeyZ, platform.ModCtrl)
	for range 20 {
		application.PumpOnce()
		time.Sleep(5 * time.Millisecond)
	}
	if !thisRef.state.Settings.Advanced || thisRef.state.Expression != expression {
		t.Fatalf("Ctrl+Z in the tax rate field undid the calculator's: advanced %v, %q", thisRef.state.Settings.Advanced, thisRef.state.Expression)
	}
}
