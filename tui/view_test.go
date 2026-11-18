package main

import (
	"context"
	"fmt"
	"image"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/codemodify/office-calculator/calcapi"
	"github.com/codemodify/office-calculator/engine"
	"github.com/codemodify/office-calculator/internal/service"
	ui "goframework.io/terminal-ui"
	"goframework.io/terminal-ui-widgets/owntheme"
	"goframework.io/terminal-ui/uitest"
	"goframework.io/terminal/input"
)

// start runs the view against the daemon's calculator in this process, as
// a renderer connected to it, every tab shown (Settings.Advanced), showing
// the tab given; change, when given, changes each state before the view
// is told it.
func start(t *testing.T, mode string, change func(*calcapi.State), options ...uitest.Option) (*uitest.Driver, *view) {
	return startAs(t, true, mode, change, options...)
}

// startAs is start, advanced or basic, as a daemon starts.
func startAs(t *testing.T, advanced bool, mode string, change func(*calcapi.State), options ...uitest.Option) (*uitest.Driver, *view) {
	driver := uitest.NewDriver(t, append([]uitest.Option{uitest.Size(110, 34), uitest.WithOptions(ui.Options{Mouse: ui.MouseAll})}, options...)...)
	thisRef := &view{app: driver.App, ctx: context.Background()}
	calculator := service.New(engine.Saved{}, func(state calcapi.State) {
		if change != nil {
			change(&state)
		}
		driver.App.Do(func() { thisRef.show(state) })
	}, nil)
	thisRef.calculator = calculator
	driver.Start(thisRef.build())
	thisRef.display.setLink("", false) // as link.Start tells it once connected
	thisRef.fetchModes()
	calculator.Connected(+1)
	driver.Wait(func() bool { return thisRef.state.Clients == 1 })
	if advanced {
		settings := thisRef.state.Settings
		settings.Advanced = true
		if _, err := calculator.SetSettings(context.Background(), settings); err != nil {
			t.Fatal(err)
		}
		driver.Wait(func() bool { return len(thisRef.modes) == 9 })
	}
	if _, err := calculator.SetMode(context.Background(), mode); err != nil {
		t.Fatal(err)
	}
	driver.Wait(func() bool { return thisRef.state.Mode == mode && thisRef.mode.ID == mode })
	return driver, thisRef
}

// screenshot keeps the screen as text where SCREENSHOTS names a folder.
func screenshot(t *testing.T, driver *uitest.Driver, name string) {
	if folder := os.Getenv("SCREENSHOTS"); folder != "" {
		if err := os.WriteFile(filepath.Join(folder, name), []byte(driver.Screen()), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// showTape asks for the tape, hidden until then, with a click on the
// "show tape" toggle.
func showTape(t *testing.T, driver *uitest.Driver, thisRef *view) {
	t.Helper()
	if !thisRef.tapeBox.Hidden() || strings.Contains(driver.Screen(), "─ Tape ─") {
		t.Fatalf("the tape is shown before it was asked for:\n%s", driver.Screen())
	}
	click(driver, thisRef.showTape)
	driver.Wait(func() bool { return thisRef.state.Settings.Tape && !thisRef.tapeBox.Hidden() && thisRef.showTape.On() })
}

// click clicks a widget where it is on the screen.
func click(driver *uitest.Driver, widget ui.Widget) {
	driver.Settle()
	at := ui.NodeOf(widget).Bounds()
	driver.Click(at.X+1, at.Y)
}

// TestNothingOfItsOwnBeforeTheDaemon: until the daemon answers, the TUI
// shows no tabs and no keypad of its own (it once showed the engine's), only
// that it is connecting; the daemon's tabs come with the connection.
func TestNothingOfItsOwnBeforeTheDaemon(t *testing.T) {
	driver := uitest.NewDriver(t, uitest.Size(110, 34), uitest.WithOptions(ui.Options{Mouse: ui.MouseAll}))
	thisRef := &view{app: driver.App, ctx: context.Background()}
	driver.Start(thisRef.build())
	driver.Wait(func() bool { return strings.Contains(driver.Screen(), "connecting…") })
	if len(thisRef.modes) != 0 || len(thisRef.all) != 0 || thisRef.tabs.Len() != 0 || thisRef.grid != nil || len(thisRef.buttons) != 0 {
		t.Fatalf("tabs or keys before the daemon answered (%d tabs, %d buttons):\n%s", thisRef.tabs.Len(), len(thisRef.buttons), driver.Screen())
	}
	for _, word := range []string{"Simple", "Office", "Science"} {
		if strings.Contains(driver.Screen(), word) {
			t.Fatalf("%q shown before the daemon answered:\n%s", word, driver.Screen())
		}
	}

	// connected: the daemon's tabs
	calculator := service.New(engine.Saved{}, func(state calcapi.State) { driver.App.Do(func() { thisRef.show(state) }) }, nil)
	thisRef.calculator = calculator
	driver.App.Do(func() { thisRef.display.setLink("", false) })
	thisRef.fetchModes()
	calculator.Connected(+1)
	driver.Wait(func() bool { return thisRef.mode.ID == calcapi.ModeSimple && len(thisRef.buttons) > 0 })
}

func TestTyping(t *testing.T) {
	driver, thisRef := start(t, calcapi.ModeSimple, nil)
	showTape(t, driver, thisRef)
	driver.Type("1250*(3+4")
	driver.Wait(func() bool { return thisRef.state.Display == "8,750" })
	if screen := driver.Screen(); !strings.Contains(screen, "1,250 × (3 + 4") {
		t.Fatalf("the expression is not shown:\n%s", screen)
	}
	driver.Press("enter")
	driver.Wait(func() bool { return thisRef.state.Evaluated })
	driver.Type("2/3")
	driver.Wait(func() bool { return thisRef.state.Expression == "2 ÷ 3" })
	screen := driver.Screen()
	for _, want := range []string{"1,250 × (3 + 4)", "= 8,750", "Tape", "DEC F", "Simple", "Office", "Date"} {
		if !strings.Contains(screen, want) {
			t.Errorf("%q not shown:\n%s", want, screen)
		}
	}
	screenshot(t, driver, "tui-simple.txt")
	t.Logf("\n%s", screen)
}

func TestKeysOfTheKeypad(t *testing.T) {
	driver, thisRef := start(t, calcapi.ModeSimple, nil)
	driver.Type("100")
	driver.Press("ctrl+p") // M+
	driver.Wait(func() bool { return thisRef.state.Memory == "100" })
	driver.Press("escape", "7", "backspace", "ctrl+r")
	driver.Wait(func() bool { return thisRef.state.Display == "100" && thisRef.state.Expression == "100" })
	driver.Press("ctrl+l") // MC, not the redraw
	driver.Wait(func() bool { return thisRef.state.Memory == "" })
}

// TestTabsByKeys switches to Office by Alt+2 and adds a column there, as
// on a desk calculator: its keys are Office's (t is TAX+ there, tan in
// Science).
func TestTabsByKeys(t *testing.T) {
	driver, thisRef := start(t, calcapi.ModeSimple, nil)
	showTape(t, driver, thisRef)
	driver.Press("alt+2")
	driver.Wait(func() bool { return thisRef.mode.ID == calcapi.ModeOffice })
	if _, ok := thisRef.buttons[calcapi.KeyTotal]; !ok {
		t.Fatalf("Office's keypad is not shown: %v", thisRef.buttons)
	}
	driver.Type("1250+")
	driver.Type("254.5+")
	driver.Type("100+")
	driver.Wait(func() bool { return len(thisRef.state.Tape) >= 3 })
	driver.Press("insert") // ∗, the total
	driver.Wait(func() bool {
		tape := thisRef.state.Tape
		return len(tape) > 0 && tape[len(tape)-1].Mark == "*"
	})
	screen := driver.Screen()
	for _, want := range []string{"1,250 +", "254.5 +", "1,604.5 *", "(3 items)", "TAX+"} {
		if !strings.Contains(screen, want) {
			t.Errorf("%q not shown:\n%s", want, screen)
		}
	}
	driver.Type("1250+")
	driver.Wait(func() bool { return thisRef.state.Display == "1,250" })
	screenshot(t, driver, "tui-office.txt")
	t.Logf("\n%s", driver.Screen())

	driver.Press("ctrl+tab") // Office's next: TAX
	driver.Wait(func() bool { return thisRef.mode.ID == calcapi.ModeTax })
	driver.Press("ctrl+shift+tab", "ctrl+shift+tab") // from TAX's field, which has the focus
	driver.Wait(func() bool { return thisRef.mode.ID == calcapi.ModeSimple })
	// the terminal's own keys for the tabs are gone, and the Alt
	// stand-ins in a terminal that sends the window's keys
	// (TestLegacyStandIns): the window's alone
	driver.Press("ctrl+right", "ctrl+pagedown", "alt+tab")
	driver.Settle()
	if thisRef.mode.ID != calcapi.ModeSimple {
		t.Fatalf("a key the window has not stepped the tabs: %s", thisRef.mode.ID)
	}
}

// TestMathSolver fills Math's solver through its panel: the focus goes
// from the keypad to the fields with Tab, what is typed there stays in
// them (digits are not the keypad's), and Enter or leaving a field tells
// it to the daemon.
func TestMathSolver(t *testing.T) {
	driver, thisRef := start(t, calcapi.ModeSimple, nil)
	driver.Press("alt+6")
	driver.Wait(func() bool { return thisRef.mode.ID == calcapi.ModeMath && len(thisRef.panel.fields) == 4 })
	driver.Press("tab") // Office's tax rate, under the keys
	if !thisRef.taxRate.Focused() {
		t.Fatalf("Tab does not reach the tax rate")
	}
	driver.Press("tab") // the equation's select
	if !thisRef.panel.fields[0].choose.Focused() {
		t.Fatalf("the equation does not have the focus")
	}
	driver.Press("tab")
	driver.Type("1")
	driver.Press("tab")
	driver.Type("-3")
	driver.Press("tab")
	driver.Type("2")
	driver.Press("enter")
	driver.Wait(func() bool {
		rows := thisRef.state.Panel.Sections[0].Rows
		return len(rows) >= 3 && rows[1].Value == "2" && rows[2].Value == "1"
	})
	if thisRef.state.Display != "0" || thisRef.state.Expression != "" {
		t.Errorf("what was typed into the fields reached the keypad: %q %q", thisRef.state.Expression, thisRef.state.Display)
	}
	screen := driver.Screen()
	for _, want := range []string{"Solve", "ax² + bx + c = 0", "▾", "discriminant", "x₁", "x₂"} {
		if !strings.Contains(screen, want) {
			t.Errorf("%q not shown:\n%s", want, screen)
		}
	}
	// Escape goes back to the keypad
	driver.Press("escape")
	driver.Type("12/8")
	driver.Wait(func() bool { return thisRef.state.Expression == "12 ÷ 8" })
	screenshot(t, driver, "tui-math.txt")
	t.Logf("\n%s", driver.Screen())

	// the select's menu: the linear equation, two fields
	thisRef.panel.fields[0].focus()
	driver.Press("enter")
	driver.Press("up", "enter") // the menu opens on the equation chosen
	driver.Wait(func() bool { return len(thisRef.panel.fields) == 3 })
	// and SelectField's keys: Right the next equation, a letter the next
	// beginning with it, each told to the daemon as chosen (R3)
	thisRef.panel.fields[0].focus()
	driver.Press("right")
	driver.Wait(func() bool { return len(thisRef.panel.fields) == 4 })
	thisRef.panel.fields[0].focus()
	driver.Press("a")
	driver.Wait(func() bool { return thisRef.state.Panel != nil && len(thisRef.panel.fields) == 7 }) // the two equations in x and y
}

// TestDisabled presses a key the state says does nothing now: neither its
// key nor a click reach the daemon.
func TestDisabled(t *testing.T) {
	driver, thisRef := start(t, calcapi.ModeSimple, func(state *calcapi.State) {
		state.Disabled = append(state.Disabled, "7")
	})
	driver.Type("17")
	driver.Wait(func() bool { return thisRef.state.Display == "1" })
	driver.Type("8")
	driver.Wait(func() bool { return thisRef.state.Display == "18" })
	for y, line := range driver.Lines()[1:] { // under the tabs, whose titles are numbered
		if x := strings.Index(line, " 7 "); x >= 0 && strings.Contains(line, " 8 ") {
			y++
			driver.Click(len([]rune(line[:x]))+1, y)
			break
		}
	}
	driver.Type("9")
	driver.Wait(func() bool { return thisRef.state.Display == "189" })
}

// TestFormTab shows a tab that is a form, its panel where the keypad would
// be.
func TestFormTab(t *testing.T) {
	driver, thisRef := start(t, calcapi.ModeFinancial, nil)
	if thisRef.grid != nil && len(thisRef.mode.Keypad.Rows) == 0 {
		t.Fatalf("a keypad is shown for a form")
	}
	if thisRef.state.Panel == nil {
		t.Fatalf("no panel")
	}
	screen := driver.Screen()
	if title := thisRef.state.Panel.Sections[0].Title; title != "" && !strings.Contains(screen, title) {
		t.Errorf("%q not shown:\n%s", title, screen)
	}
	screenshot(t, driver, "tui-financial.txt")
	t.Logf("\n%s", screen)
}

func TestPasteAndClick(t *testing.T) {
	driver, thisRef := start(t, calcapi.ModeSimple, nil)
	driver.Paste("2*512")
	driver.Wait(func() bool { return thisRef.state.Display == "1,024" })
	// click "=": the keypad's last row's last key
	for y, line := range driver.Lines() {
		if x := strings.Index(line, " = "); x >= 0 && strings.Contains(line, " ± ") {
			driver.Click(len([]rune(line[:x]))+1, y)
			break
		}
	}
	driver.Wait(func() bool { return thisRef.state.Evaluated })
	if len(thisRef.state.Tape) != 1 {
		t.Fatalf("tape: %+v", thisRef.state.Tape)
	}
}

// TestBits flips a bit of Programmer's bit table by a click on its cell,
// and another with the keyboard.
func TestBits(t *testing.T) {
	driver, thisRef := start(t, calcapi.ModeProgrammer, nil)
	driver.Press("f6") // DEC
	driver.Type("5")
	driver.Wait(func() bool { return thisRef.state.Display == "5" })
	table := thisRef.state.Panel.Sections[0].Table
	if table == nil || table.CellAction == nil {
		t.Fatalf("no bit table: %+v", thisRef.state.Panel)
	}
	lines := driver.Lines()
	for y, line := range lines {
		if x := strings.Index(line, " 2 1 0 "); x >= 0 && strings.Contains(line, "15 14") {
			driver.Click(len([]rune(line[:x]))+3, y+len(table.Rows)) // bit 1, in the last row
			break
		}
	}
	driver.Wait(func() bool { return thisRef.state.Display == "7" })
	bits := thisRef.panel.sections[0].table
	last := len(table.Rows) - 1
	if bits.Selected() != last || bits.SelectedColumn() != len(table.Columns)-2 {
		t.Errorf("the cursor is not on the cell clicked: row %d, column %d", bits.Selected(), bits.SelectedColumn())
	}
	// with the keyboard: the cursor on bit 2, Right to bit 1, Space flips it
	bits.Focus()
	bits.SetSelectedCell(last, len(table.Columns)-3)
	driver.Press("right", "space")
	driver.Wait(func() bool { return thisRef.state.Display == "5" })
	driver.Press("left", "enter") // bit 2
	driver.Wait(func() bool { return thisRef.state.Display == "1" })
	screenshot(t, driver, "tui-programmer.txt")
	t.Logf("\n%s", driver.Screen())
}

// TestTabs shows every tab, its screen kept.
func TestTabs(t *testing.T) {
	for _, mode := range []string{calcapi.ModeTax, calcapi.ModeCurrency, calcapi.ModeScience, calcapi.ModeDates} {
		driver, _ := start(t, mode, nil)
		screenshot(t, driver, "tui-"+mode+".txt")
	}
}

// cellOf is where text is on the screen.
func cellOf(t *testing.T, driver *uitest.Driver, text string) ui.Point {
	t.Helper()
	for y, line := range driver.Lines() {
		if at := strings.Index(line, text); at >= 0 {
			return ui.Point{X: len([]rune(line[:at])), Y: y}
		}
	}
	t.Fatalf("%q is not on the screen:\n%s", text, driver.Screen())
	return ui.Point{}
}

// rest moves the mouse to at, and waits there for a tip.
func rest(driver *uitest.Driver, at ui.Point) {
	driver.Feed(input.Mouse{Column: at.X, Row: at.Y, Button: input.MouseNone, Action: input.MouseMotion})
	driver.Advance(600 * time.Millisecond)
}

// TestTabTips rests the mouse on a tab, then on another: each says what it
// is for and its key; the tabs are a bar, a row high, over the calculator.
func TestTabTips(t *testing.T) {
	driver, thisRef := start(t, calcapi.ModeSimple, nil)
	office := thisRef.modes[1]
	if want := office.Summary + " (" + office.Keys[0] + ")"; thisRef.tabs.TabTip(1) != want {
		t.Fatalf("Office's tip: %q, not %q", thisRef.tabs.TabTip(1), want)
	}
	if thisRef.tabs.Page(1) != nil || thisRef.tabs.Content().Height != 1 {
		t.Errorf("the tabs are not a bar a row high: a page %v, %d rows", thisRef.tabs.Page(1), thisRef.tabs.Content().Height)
	}
	at := cellOf(t, driver, " Office   TAX")
	at.X++
	rest(driver, at)
	// the tabs are at the foot (as the window's): the tip shows over them
	if row := lineOf(driver.Screen(), office.Summary[:20]); row < 0 || row >= at.Y || row < at.Y-4 {
		t.Fatalf("Office's tip is not over its tab (line %d):\n%s", at.Y, driver.Screen())
	}
	science := thisRef.modes[4]
	rest(driver, cellOf(t, driver, " Science "))
	screen := driver.Screen()
	if strings.Contains(screen, office.Summary[:20]) || !strings.Contains(screen, science.Summary[:20]) {
		t.Errorf("Science's tip is not shown in place of Office's:\n%s", screen)
	}
	screenshot(t, driver, "tui-tab-tip.txt")
}

// TestKeyTips rests the mouse on a key of the keypad: its tip says what it
// does and its keys.
func TestKeyTips(t *testing.T) {
	driver, thisRef := start(t, calcapi.ModeSimple, nil)
	var equals calcapi.Key
	for _, row := range thisRef.mode.Keypad.Rows {
		for _, key := range row {
			if key.ID == calcapi.KeyEquals {
				equals = key
			}
		}
	}
	at := cellOf(t, driver, " = ")
	at.X++
	rest(driver, at)
	if screen := driver.Screen(); !strings.Contains(screen, tipOf(equals.Title, equals.Keys)) {
		t.Fatalf("no tip %q:\n%s", tipOf(equals.Title, equals.Keys), screen)
	}
}

// TestKeysOfTheTab presses t in Office, TAX+, then in Science, tan: each
// tab's keys are bound while it shows, the others' gone.
func TestKeysOfTheTab(t *testing.T) {
	driver, thisRef := start(t, calcapi.ModeOffice, nil)
	if command, ok := driver.App.Command("key.t"); !ok || command.Title != "TAX+" {
		t.Fatalf("t is not TAX+ in Office: %+v", command)
	}
	driver.Type("100t")
	driver.Wait(func() bool {
		tape := thisRef.state.Tape
		return len(tape) > 0 && strings.HasPrefix(tape[len(tape)-1].Mark, "T")
	})
	driver.Press("alt+1")
	driver.Wait(func() bool { return thisRef.mode.ID == calcapi.ModeSimple })
	if _, ok := driver.App.Command("key.t"); ok {
		t.Errorf("Office's t is still bound in Simple")
	}
	driver.Press("alt+5")
	driver.Wait(func() bool { return thisRef.mode.ID == calcapi.ModeScience })
	if command, ok := driver.App.Command("key.t"); !ok || command.Title != "tan" {
		t.Fatalf("t is not tan in Science: %+v", command)
	}
	driver.Type("t")
	driver.Wait(func() bool { return strings.Contains(thisRef.state.Expression, "tan") })
}

// TestFieldCommitsAsLeft types an amount into TAX's form and leaves the
// field with Tab, Enter not pressed: the daemon has it, as on the
// desktop.
func TestFieldCommitsAsLeft(t *testing.T) {
	driver, thisRef := start(t, calcapi.ModeTax, nil)
	amount := thisRef.panel.fields[1]
	if amount.field.ID != "amount" {
		t.Fatalf("the second field is %q", amount.field.ID)
	}
	amount.focus()
	driver.Type("100")
	if thisRef.panel.fields[1].committed == "100" {
		t.Fatalf("committed before it was left")
	}
	driver.Press("tab")
	driver.Wait(func() bool {
		for _, field := range thisRef.state.Panel.Sections[0].Fields {
			if field.ID == "amount" {
				return field.Value == "100"
			}
		}
		return false
	})
	if !thisRef.panel.fields[2].choose.Focused() {
		t.Errorf("the focus is not on the next field")
	}
}

// A field's problem, the daemon's, shows under it (FormItem.SetError, R3),
// stays while the person types, and goes once the value is put right.
func TestFieldProblem(t *testing.T) {
	driver, thisRef := start(t, calcapi.ModeDates, nil)
	driver.Wait(func() bool { return len(thisRef.panel.fields) >= 3 })
	var from *fieldView
	for _, field := range thisRef.panel.fields {
		if field.field.ID == "between-from" {
			from = field
		}
	}
	if from == nil {
		t.Fatalf("no From field")
	}
	from.focus()
	from.input.SetText("")
	driver.Type("2026-13-01")
	driver.Press("enter")
	driver.Wait(func() bool { return from.item.Err() != nil })
	problem := from.item.Err().Error()
	if screen := driver.Screen(); !strings.Contains(screen, strings.ToUpper(problem[:1])+problem[1:]) {
		t.Fatalf("%q not shown:\n%s", problem, screen)
	}
	screenshot(t, driver, "tui-field-problem.txt")
	from.input.SetText("2026-12-01")
	driver.Press("enter")
	driver.Wait(func() bool { return from.field.Error == "" && from.item.Err() == nil })
}

// Where the terminal scales text (kitty's OSC 66), the value is drawn three
// times as large: the test terminal keeps each character's scale (R11),
// and the display's three rows hold it, right-aligned (R10's Digits).
func TestScaledValue(t *testing.T) {
	driver, thisRef := start(t, calcapi.ModeSimple, nil, uitest.WithCapabilities(input.Capabilities{TextSizing: input.TextSizingScaled}))
	if !driver.App.ScalesText() {
		t.Fatal("the terminal does not scale text")
	}
	driver.Type("1250+3")
	driver.Wait(func() bool { return thisRef.state.Display == "1,253" })
	driver.Settle()
	area := ui.NodeOf(thisRef.display).Bounds()
	var shown strings.Builder
	right := 0
	for x := area.X; x < area.X+area.Width; x++ {
		cell := driver.Cell(x, area.Y+2)
		if cell.Scale == 0 && cell.Text != "" && cell.Text != " " {
			t.Errorf("(%d, %d) %q is not scaled", x, area.Y+2, cell.Text)
		}
		if cell.Scale > 0 {
			if cell.Scale != 3 {
				t.Errorf("(%d, %d) scaled %d times, want 3", x, area.Y+2, cell.Scale)
			}
			if cell.Part == (image.Point{}) {
				shown.WriteString(cell.Text)
			}
			right = x
		}
	}
	if shown.String() != "1,253" {
		t.Errorf("scaled %q, want 1,253:\n%s", shown.String(), driver.Screen())
	}
	if below := driver.Cell(right, area.Y+4); below.Scale != 3 || below.Part.Y != 2 {
		t.Errorf("the value's bottom row: %+v", below)
	}
	// it ends where the status line does, at the display's right
	status := area.X + area.Width - 1
	for status > area.X && strings.TrimSpace(driver.Cell(status, area.Y).Text) == "" {
		status--
	}
	if last := driver.Cell(right, area.Y+2); right != status || last.Part.X != 2 {
		t.Errorf("the value ends at %d (%+v), the status at %d", right, last, status)
	}
}

// The display says how the connection stands until it is made (R9).
func TestConnectionStatus(t *testing.T) {
	driver, thisRef := start(t, calcapi.ModeSimple, nil)
	driver.App.Do(func() { thisRef.display.setLink("can't reach the daemon, retrying in 4s", true) })
	driver.Wait(func() bool { return strings.Contains(driver.Screen(), "● can't reach the daemon, retrying in 4s") })
	driver.App.Do(func() { thisRef.display.setLink("", false) })
	driver.Wait(func() bool { return !strings.Contains(driver.Screen(), "can't reach") })
}

// The terminal starts basic: Simple's keypad, no tab bar, Alt+2 doing
// nothing; the "advanced" toggle on the top line shows every tab, and again
// goes back to Simple, the bar hidden. Ctrl+A and Ctrl+T are no longer the
// boxes' keys (the owner, 2026-11-13): they do nothing, and no hint names
// them; Tab reaches a box, Space turns it, and the keys are typed again.
func TestAdvancedToggle(t *testing.T) {
	driver, thisRef := startAs(t, false, calcapi.ModeSimple, nil)
	screen := driver.Screen()
	if len(thisRef.modes) != 1 || thisRef.tabs.Len() != 1 || !thisRef.tabs.Hidden() || strings.Contains(screen, "Office") {
		t.Fatalf("the tab bar while basic (%d tabs):\n%s", thisRef.tabs.Len(), screen)
	}
	if !strings.Contains(firstLine(screen), "show tape") || !strings.Contains(firstLine(screen), "advanced") || thisRef.showTape.On() || thisRef.advanced.On() ||
		strings.Contains(screen, "^") || strings.Contains(screen, "Quit") {
		t.Fatalf("the top and bottom lines while basic:\n%s", screen)
	}
	if _, ok := thisRef.buttons[calcapi.KeyEquals]; !ok {
		t.Fatalf("Simple's keypad is not shown:\n%s", screen)
	}
	screenshot(t, driver, "tui-basic.txt")
	driver.Press("alt+2")
	driver.Type("7")
	driver.Wait(func() bool { return thisRef.state.Display == "7" })
	if thisRef.state.Mode != calcapi.ModeSimple {
		t.Fatalf("Alt+2 while basic showed %s", thisRef.state.Mode)
	}
	// the keys that were the boxes' do nothing now
	driver.Press("ctrl+a", "ctrl+t")
	driver.Type("2")
	driver.Wait(func() bool { return thisRef.state.Display == "72" })
	if thisRef.state.Settings.Advanced || thisRef.state.Settings.Tape || thisRef.tabs.Len() != 1 || !thisRef.tapeBox.Hidden() {
		t.Fatalf("Ctrl+A or Ctrl+T still turns a box: advanced %v, tape %v", thisRef.state.Settings.Advanced, thisRef.state.Settings.Tape)
	}

	click(driver, thisRef.advanced)
	driver.Wait(func() bool {
		return thisRef.state.Settings.Advanced && thisRef.tabs.Len() == 9 && !thisRef.tabs.Hidden() && thisRef.advanced.On()
	})
	driver.Wait(func() bool {
		return strings.Contains(driver.Screen(), " Office ") && thisRef.advanced.On()
	})
	if thisRef.tabs.Selected() != 0 {
		t.Fatalf("the bar shows tab %d", thisRef.tabs.Selected())
	}
	if !thisRef.display.Focused() {
		t.Fatal("the focus stayed on the box: the keys would not be typed")
	}
	driver.Press("alt+7")
	driver.Wait(func() bool { return thisRef.mode.ID == calcapi.ModeProgrammer && thisRef.tabs.Selected() == 6 })
	screenshot(t, driver, "tui-advanced.txt")

	// with the keyboard: Tab to the toggle, Space
	thisRef.advanced.Focus()
	driver.Press("space")
	driver.Wait(func() bool {
		return !thisRef.state.Settings.Advanced && thisRef.mode.ID == calcapi.ModeSimple && thisRef.tabs.Len() == 1 && thisRef.tabs.Hidden()
	})
	driver.Wait(func() bool { return !strings.Contains(driver.Screen(), "2 Office") && thisRef.display.Focused() })
}

// TestTabReachesTheBoxes: the toggles have no key, so Tab reaches them
// from the keys, and Space turns one.
func TestTabReachesTheBoxes(t *testing.T) {
	driver, thisRef := startAs(t, false, calcapi.ModeSimple, nil)
	for range 6 {
		if thisRef.showTape.Focused() {
			break
		}
		driver.Press("tab")
	}
	if !thisRef.showTape.Focused() {
		t.Fatal("Tab does not reach the show tape toggle")
	}
	driver.Press("space")
	driver.Wait(func() bool {
		return thisRef.state.Settings.Tape && !thisRef.tapeBox.Hidden() && thisRef.display.Focused()
	})
}

// Undo and Redo: Ctrl+Z undoes, Ctrl+Y and Ctrl+Shift+Z redo, the
// daemon's (and Alt+Shift+Z, where a terminal cannot send Ctrl+Shift+Z);
// Ctrl+Z suspends nothing; a field with
// the focus keeps the keys for its own text.
func TestUndoAndRedo(t *testing.T) {
	driver, thisRef := startAs(t, false, calcapi.ModeSimple, nil)
	driver.Type("12+3")
	driver.Press("enter")
	driver.Wait(func() bool { return thisRef.state.Evaluated && thisRef.state.CanUndo })
	driver.Press("ctrl+z")
	driver.Wait(func() bool {
		return !thisRef.state.Evaluated && thisRef.state.Expression == "12 + 3" && thisRef.state.CanRedo
	})
	driver.Press("ctrl+z")
	driver.Wait(func() bool { return thisRef.state.Expression == "12 +" })
	driver.Press("ctrl+y")
	driver.Wait(func() bool { return thisRef.state.Expression == "12 + 3" })
	driver.Press("ctrl+z")
	driver.Wait(func() bool { return thisRef.state.Expression == "12 +" })
	driver.Press("ctrl+shift+z")
	driver.Wait(func() bool { return thisRef.state.Expression == "12 + 3" })
	driver.Press("ctrl+shift+z")
	driver.Wait(func() bool { return thisRef.state.Evaluated && !thisRef.state.CanRedo })

	// Math's coefficient field has the focus: Ctrl+Z is the field's
	driver, thisRef = start(t, calcapi.ModeMath, nil)
	driver.Type("7")
	driver.Wait(func() bool { return thisRef.state.Display == "7" })
	driver.Press("tab", "tab", "tab") // the tax rate, the equation's select, then a
	driver.Settle()
	driver.Press("ctrl+z")
	driver.Settle()
	if state := thisRef.state; state.Display != "7" || !state.Settings.Advanced {
		t.Fatalf("Ctrl+Z in a field undid the calculator's: %q", state.Display)
	}
}

func lastLine(screen string) string {
	lines := strings.Split(strings.TrimRight(screen, "\n"), "\n")
	return lines[len(lines)-1]
}

func firstLine(screen string) string {
	line, _, _ := strings.Cut(screen, "\n")
	return line
}

// lineOf is the screen's line where text is first, -1 for none.
func lineOf(screen, text string) int {
	for index, line := range strings.Split(screen, "\n") {
		if strings.Contains(line, text) {
			return index
		}
	}
	return -1
}

// TestTheWindowsControls: the terminal has what the desktop UI's title
// bar has, in its order, on its top line: show tape, advanced, 1k sep
// (toggles lit as the daemon says), Undo and Redo (greyed while there is
// nothing to take back or make again); the tabs at the foot, under the
// keys; Office's tax rate a field under the keys while advanced; the
// tape's Clear tape button (the GUI signed off, 2026-11-16).
func TestTheWindowsControls(t *testing.T) {
	driver, thisRef := startAs(t, false, calcapi.ModeSimple, nil)
	top := firstLine(driver.Screen())
	order := []string{"show tape", "advanced", "1k sep", "Undo", "Redo", "Settings", "×"}
	at := -1
	for _, word := range order {
		next := strings.Index(top, word)
		if next <= at {
			t.Fatalf("the top line is not %q in that order:\n%s", order, driver.Screen())
		}
		at = next
	}
	if strings.Index(top, "show tape") < 20 {
		t.Fatalf("the top line's start is not free, as the window's:\n%s", top)
	}
	if !thisRef.grouping.On() || thisRef.showTape.On() || thisRef.advanced.On() {
		t.Fatalf("at the start: 1k sep %v, show tape %v, advanced %v", thisRef.grouping.On(), thisRef.showTape.On(), thisRef.advanced.On())
	}
	// Undo greyed, and a click on it does nothing, while there is nothing
	// to take back
	if !thisRef.undo.Disabled() || !thisRef.redo.Disabled() || thisRef.undo.Title() != "Undo" || thisRef.redo.Title() != "Redo" {
		t.Fatalf("at the start: %q disabled %v, %q disabled %v", thisRef.undo.Title(), thisRef.undo.Disabled(), thisRef.redo.Title(), thisRef.redo.Disabled())
	}
	click(driver, thisRef.undo)
	driver.Settle()
	if thisRef.state.CanUndo || thisRef.state.Display != "0" {
		t.Fatalf("Undo did something with nothing to take back: %+v", thisRef.state)
	}
	if !thisRef.taxRow.Hidden() || strings.Contains(driver.Screen(), "Office tax %") {
		t.Fatalf("Office's tax rate while basic:\n%s", driver.Screen())
	}

	// 1k sep turns the separators, in the daemon
	driver.Type("1234567")
	driver.Wait(func() bool { return thisRef.state.Display == "1,234,567" })
	click(driver, thisRef.grouping)
	driver.Wait(func() bool {
		return thisRef.state.Display == "1234567" && !thisRef.grouping.On() && thisRef.display.Focused()
	})
	click(driver, thisRef.grouping)
	driver.Wait(func() bool { return thisRef.state.Display == "1,234,567" && thisRef.grouping.On() })

	// Undo and Redo, clicked; Undo no longer greyed
	driver.Wait(func() bool { return thisRef.state.CanUndo })
	driver.Settle()
	if thisRef.undo.Disabled() || !thisRef.redo.Disabled() {
		t.Fatalf("with something to take back: Undo disabled %v, Redo disabled %v", thisRef.undo.Disabled(), thisRef.redo.Disabled())
	}
	before := thisRef.state
	click(driver, thisRef.undo)
	driver.Wait(func() bool { return thisRef.state.CanRedo })
	driver.Settle()
	if thisRef.redo.Disabled() {
		t.Fatal("Redo disabled with something to make again")
	}
	click(driver, thisRef.redo)
	driver.Wait(func() bool {
		return !thisRef.state.CanRedo && thisRef.state.Display == before.Display && thisRef.state.Settings == before.Settings
	})

	// advanced: the tabs under the keys, the tax rate under the keys
	click(driver, thisRef.advanced)
	driver.Wait(func() bool {
		return thisRef.state.Settings.Advanced && !thisRef.tabs.Hidden() && !thisRef.taxRow.Hidden()
	})
	driver.Wait(func() bool {
		return strings.Contains(driver.Screen(), " Programmer ") && strings.Contains(driver.Screen(), "Office tax %")
	})
	screen := driver.Screen()
	equals := ui.NodeOf(thisRef.buttons[calcapi.KeyEquals]).Bounds()
	if tabs := lineOf(screen, " Programmer "); tabs <= equals.Y || tabs <= lineOf(screen, "Office tax %") {
		t.Fatalf("the tabs (line %d) are not under the keys (= on line %d) and the tax rate:\n%s", tabs, equals.Y, screen)
	}
	screenshot(t, driver, "tui-controls.txt")
	driver.Press("tab") // the tax rate, as in the window (no key of its own)
	driver.Wait(func() bool { return thisRef.taxRate.Focused() })
	driver.Press("ctrl+a") // nothing bound: the field's
	thisRef.taxRate.SetText("")
	driver.Type("7.5")
	driver.Press("enter")
	driver.Wait(func() bool { return thisRef.state.Settings.TaxRate == "7.5" && thisRef.display.Focused() })

	// Ctrl+Tab is the next tab, as in the window (where the terminal tells it)
	driver.Press("ctrl+tab")
	driver.Wait(func() bool { return thisRef.mode.ID == calcapi.ModeOffice })
	driver.Press("ctrl+shift+tab")
	driver.Wait(func() bool { return thisRef.mode.ID == calcapi.ModeSimple })

	// the tape's Clear tape
	showTape(t, driver, thisRef)
	driver.Press("enter")
	driver.Wait(func() bool { return len(thisRef.state.Tape) > 0 && strings.Contains(driver.Screen(), "Clear tape") })
	click(driver, thisRef.clearTape)
	driver.Wait(func() bool { return len(thisRef.state.Tape) == 0 })

	// advanced off: the tax rate goes with the tabs
	click(driver, thisRef.advanced)
	driver.Wait(func() bool {
		return !thisRef.state.Settings.Advanced && thisRef.taxRow.Hidden() && thisRef.tabs.Hidden()
	})
}

// TestEveryKeyOnASmallTerminal: in an 80x24 terminal, advanced (the top
// line, Office's tax rate and the tabs round the keypad), every
// tab's every key is on the screen, inside the calculator's frame (the
// pre-try gate's terminal cut Simple's last row, 2026-11-17).
func TestEveryKeyOnASmallTerminal(t *testing.T) {
	for _, size := range [][2]int{{80, 24}, {110, 34}} {
		driver, thisRef := start(t, calcapi.ModeSimple, nil, uitest.Size(size[0], size[1]))
		for _, mode := range thisRef.modes {
			if len(mode.Keypad.Rows) == 0 {
				continue
			}
			if _, err := thisRef.calculator.SetMode(context.Background(), mode.ID); err != nil {
				t.Fatal(err)
			}
			driver.Wait(func() bool { return thisRef.mode.ID == mode.ID })
			driver.Settle()
			driver.Settle()
			screenshot(t, driver, fmt.Sprintf("tui-%dx%d-%s.txt", size[0], size[1], mode.ID))
			frame := ui.NodeOf(thisRef.frame).Bounds()
			for id, button := range thisRef.buttons {
				at := ui.NodeOf(button).Bounds()
				if at.Height < 1 || at.Y < frame.Y || at.Y+at.Height > frame.Y+frame.Height-1 || at.Y+at.Height > size[1] {
					t.Fatalf("%dx%d, %s: the key %s at %+v is not on the screen inside the frame %+v:\n%s", size[0], size[1], mode.ID, id, at, frame, driver.Screen())
				}
			}
		}
	}
}

// TestTheWindowsKeysAlone: the terminal has the window's keys and no
// other (the owner, 2026-11-18): Ctrl+C copies the value (it quit the
// program before), Ctrl+V types the clipboard's text; Ctrl+K, Ctrl+G,
// Ctrl+E, c and F5, the terminal's own, do nothing; Office's total
// (Ctrl+Enter) is on Alt+Enter too, for a terminal that cannot send it;
// the top line's close ends the program.
func TestTheWindowsKeysAlone(t *testing.T) {
	driver, thisRef := start(t, calcapi.ModeSimple, nil)
	showTape(t, driver, thisRef)
	driver.Type("12+3")
	driver.Press("enter")
	driver.Wait(func() bool { return thisRef.state.Evaluated && len(thisRef.state.Tape) == 1 })
	driver.Press("ctrl+c")
	driver.Wait(func() bool { return driver.App.Clipboard().Paste() == "15" })
	if quit(driver) {
		t.Fatal("Ctrl+C quit the terminal UI")
	}
	for _, name := range []string{"tape.clear", "settings.grouping", "settings.tax", "app.redraw", "app.suspend"} {
		if command, ok := driver.App.Command(name); ok && len(command.Keys) > 0 {
			t.Errorf("%s still has keys %v", name, command.Keys)
		}
	}
	before := thisRef.state
	driver.Press("ctrl+k", "ctrl+g", "ctrl+e", "f5", "ctrl+right", "ctrl+pagedown")
	driver.Type("c")
	driver.Settle()
	if len(thisRef.state.Tape) != 1 || thisRef.state.Settings != before.Settings || thisRef.state.Mode != before.Mode || thisRef.taxRate.Focused() {
		t.Fatalf("a key the window has not did something: %+v", thisRef.state)
	}
	if !thisRef.display.Focused() {
		t.Fatal("the keys left the keypad")
	}
	// Ctrl+V types what the clipboard holds (here the value copied)
	driver.Press("escape")
	driver.Wait(func() bool { return thisRef.state.Display == "0" })
	driver.Press("ctrl+v")
	driver.Wait(func() bool { return thisRef.state.Display == "15" })

	// Office's total, Ctrl+Enter (Alt+Enter only where it cannot be
	// sent: TestLegacyStandIns)
	driver.Press("alt+2")
	driver.Wait(func() bool { return thisRef.mode.ID == calcapi.ModeOffice })
	driver.Type("10+20+")
	driver.Press("ctrl+enter")
	driver.Wait(func() bool {
		tape := thisRef.state.Tape
		return len(tape) > 0 && tape[len(tape)-1].Mark == "*"
	})

	// the close quits, reached from the keys with Shift+Tab (as the
	// window's; Alt+X too, below)
	driver.Press("escape", "shift+tab")
	driver.Wait(thisRef.close.Focused)
	driver.Press("space")
	driver.Wait(func() bool { return quit(driver) })

	// and Alt+X quits, every TUI's quit (the owner, 2026-11-18)
	driver, _ = start(t, calcapi.ModeSimple, nil)
	if command, _ := driver.App.Command("app.quit"); strings.Join(command.Keys, " ") != "alt+x" {
		t.Fatalf("app.quit's keys: %v", command.Keys)
	}
	driver.Press("alt+x")
	driver.Wait(func() bool { return quit(driver) })
}

// TestLegacyStandIns: in a terminal without the kitty keyboard protocol
// the keys it cannot send are on Alt (Alt+Tab, Alt+Shift+Tab,
// Alt+Shift+Z, Alt+Enter); in one with it (TestTabsByKeys) they are not
// bound.
func TestLegacyStandIns(t *testing.T) {
	driver, thisRef := start(t, calcapi.ModeSimple, nil, uitest.WithCapabilities(input.Capabilities{Answered: true}))
	driver.Press("alt+tab")
	driver.Wait(func() bool { return thisRef.mode.ID == calcapi.ModeOffice })
	driver.Press("alt+shift+tab")
	driver.Wait(func() bool { return thisRef.mode.ID == calcapi.ModeSimple })
	driver.Press("alt+2")
	driver.Wait(func() bool { return thisRef.mode.ID == calcapi.ModeOffice })
	driver.Type("10+20+")
	driver.Press("alt+enter")
	driver.Wait(func() bool {
		tape := thisRef.state.Tape
		return len(tape) > 0 && tape[len(tape)-1].Mark == "*"
	})
	driver.Press("ctrl+z")
	driver.Wait(func() bool { return thisRef.state.CanRedo })
	driver.Press("alt+shift+z")
	driver.Wait(func() bool { return !thisRef.state.CanRedo })
	for _, name := range []string{"mode.next", "edit.redo"} {
		if command, _ := driver.App.Command(name); !strings.Contains(strings.Join(command.Keys, " "), "alt+") {
			t.Errorf("%s has no stand-in: %v", name, command.Keys)
		}
	}
	// a terminal with the protocol: none
	driver, _ = start(t, calcapi.ModeSimple, nil)
	for _, name := range []string{"mode.next", "mode.previous", "edit.redo"} {
		if command, _ := driver.App.Command(name); strings.Contains(strings.Join(command.Keys, " "), "alt+") {
			t.Errorf("%s has a stand-in the terminal does not need: %v", name, command.Keys)
		}
	}
}

// quit says whether the app has ended.
func quit(driver *uitest.Driver) bool {
	select {
	case <-driver.App.Done():
		return true
	default:
		return false
	}
}

// TestLegacyKeys: the Alt stand-ins are for the keys an older terminal
// cannot send, and for no other.
func TestLegacyKeys(t *testing.T) {
	for key, want := range map[string]string{
		"ctrl+tab": "alt+tab", "ctrl+shift+tab": "alt+shift+tab", "Ctrl+Enter": "alt+enter", "ctrl+shift+z": "alt+shift+z",
		"ctrl+1": "alt+1", "ctrl+,": "alt+,", "ctrl+m": "alt+m",
		"ctrl+z": "", "ctrl+y": "", "Ctrl+r": "", "Ctrl+Alt+1": "", "Alt+1": "", "Enter": "", "insert": "",
	} {
		if got := legacyKey(key); got != want {
			t.Errorf("legacyKey(%q) = %q, not %q", key, got, want)
		}
		if want != "" {
			if _, err := input.ParseKey(want); err != nil {
				t.Errorf("%q: %v", want, err)
			}
		}
	}
}

// TestSettingsLightOrDark: Settings on the top line offers Light, the
// default, and Dark, the window's Appearance in a terminal; a pick applies
// at once and is kept in the program's own file, read at the next start.
func TestSettingsLightOrDark(t *testing.T) {
	driver, thisRef := startAs(t, false, calcapi.ModeSimple, nil)
	thisRef.themePath = filepath.Join(t.TempDir(), "office-calculator", themeFileName)
	driver.App.Do(func() { owntheme.Apply(driver.App, thisRef.themePath) }) // as run() starts
	if owntheme.Read(thisRef.themePath) != owntheme.Light {
		t.Fatalf("no file: %q, not light", owntheme.Read(thisRef.themePath))
	}
	click(driver, thisRef.settings)
	driver.Wait(func() bool { return thisRef.themes != nil && strings.Contains(driver.Screen(), "Appearance") })
	screen := driver.Screen()
	if !strings.Contains(screen, "Light") || !strings.Contains(screen, "Dark") || strings.Contains(screen, "terminal") || thisRef.themes.Selected() != 0 {
		t.Fatalf("Appearance is not Light (picked) and Dark alone:\n%s", screen)
	}
	screenshot(t, driver, "tui-settings.txt")
	box := ui.NodeOf(thisRef.themes).Bounds()
	blank := ui.Point{X: box.X + 20, Y: box.Y} // right of "Light", inside the dialog
	light := driver.Cell(blank.X, blank.Y)
	if strings.TrimSpace(light.Text) != "" || light.Style.Background == "" {
		t.Fatalf("not a blank cell of the light dialog: %+v", light)
	}
	thisRef.themes.Focus()
	driver.Press("down", "space")
	driver.Wait(func() bool { return owntheme.Read(thisRef.themePath) == owntheme.Dark })
	if driver.App.Theme().Background != ui.DarkTheme().Background {
		t.Errorf("Dark picked, the screen not drawn dark")
	}
	// the open dialog too, its blank cells as well
	driver.Settle()
	if after := driver.Cell(blank.X, blank.Y); after.Style.Background == light.Style.Background {
		t.Errorf("a blank cell of the dialog kept the light surface: %+v", after)
	}
	driver.Press("escape")
	driver.Wait(thisRef.display.Focused)
	if data, _ := os.ReadFile(thisRef.themePath); strings.TrimSpace(string(data)) != `{"theme":"dark"}` {
		t.Errorf("the theme file: %s", data)
	}
	os.WriteFile(thisRef.themePath, []byte(`{"theme":"terminal"}`), 0o600)
	if owntheme.Read(thisRef.themePath) != owntheme.Light {
		t.Errorf("a theme not offered is not light")
	}
}

// TestRowActionUnderTheTable: a table whose rows have an action (Currency's
// rates set by hand) has the window's button under it, greyed while no
// row is selected, and Delete on the
// selected row; no hint line, and
// Enter on a row does nothing (the window's has neither).
func TestRowActionUnderTheTable(t *testing.T) {
	driver, thisRef := start(t, calcapi.ModeCurrency, nil)
	ctx := context.Background()
	for _, field := range []calcapi.FieldValue{{ID: "manual-currency", Value: "USD"}, {ID: "manual-rate", Value: "1.1"}} {
		if _, err := thisRef.calculator.SetField(ctx, field); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := thisRef.calculator.Act(ctx, calcapi.ActionInput{ID: "set-rate"}); err != nil {
		t.Fatal(err)
	}
	var section *sectionView
	driver.Wait(func() bool {
		for _, view := range thisRef.panel.sections {
			if view.remove != nil && view.data != nil && len(view.data.Rows) == 1 {
				section = view
			}
		}
		return section != nil
	})
	if strings.Contains(driver.Screen(), "Enter or Delete") {
		t.Fatalf("the hint line is still there:\n%s", driver.Screen())
	}
	section.table.SetSelected(0)
	section.greyRemove()
	if section.remove.Disabled() {
		t.Fatal("the row's button is greyed with the row selected")
	}
	section.table.Focus()
	driver.Press("enter")
	driver.Settle()
	if len(section.data.Rows) != 1 {
		t.Fatal("Enter on a row removed it")
	}
	click(driver, section.remove)
	driver.Wait(func() bool { return len(section.data.Rows) == 0 && section.remove.Disabled() })
}
