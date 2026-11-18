// Command office-calculator-tui is office-calculator's terminal UI, on
// goframework's terminal-ui: the calculator office-calculatord owns, in a
// terminal or over SSH, the same one the desktop and web UIs show.
//
//	office-calculator-tui                                 the daemon on this machine
//	office-calculator-tui --daemon ws://host:50110/clients
//
// The top line is the desktop UI's title bar: at its end "show tape",
// "advanced" and "1k sep", toggles lit while on, then Undo and Redo (the
// owner's order for the window, 2026-11-16). The tabs are the daemon's
// (calcapi.Mode), in a bar at the foot as the window has them: Alt+1 to
// Alt+9 show one, Ctrl+Tab and Ctrl+Shift+Tab (where the terminal tells
// them), Ctrl+Left and Ctrl+Right (or Ctrl+Page Up and Ctrl+Page Down) the
// one before and after, a click on its title too. It starts basic, Simple
// alone and no tab bar; "advanced" shows every tab or Simple's alone
// again, and "show tape" the tape, in every renderer (a click, or Tab to
// the toggle and Space; neither has a key of its own). While advanced,
// Office's tax rate is a field under the keys (Ctrl+E goes to it).
// The keys are the tab's
// keypad's (calcapi.Keypad): the digits and operators as typed, Enter for
// =, Backspace, Escape for AC, Delete for CE, Ctrl+R, Ctrl+P, Ctrl+Q,
// Ctrl+L for the memory, and the tab's own; text pasted is typed in.
// Ctrl+Z is Undo, Ctrl+Y (or Ctrl+Shift+Z) Redo, the daemon's, for every
// renderer (in a field, its own text's; no key suspends the program). A
// tab's form (calcapi.Panel) is reached with Tab, its fields committed by
// Enter or by leaving them (a second Enter, or Ctrl+Enter, presses the
// section's primary button), Escape going back to the keypad; a table's
// row has Enter and Delete for its action, a bit table's cell Left, Right,
// Enter, Space and a click. The mouse clicks the keys, and a line of the
// tape recalls its result; resting on a tab or a key shows what it does.
package main

import (
	"context"
	"fmt"
	"os"
	"slices"
	"strconv"
	"strings"

	"github.com/codemodify/office-calculator/calcapi"
	"github.com/codemodify/office-calculator/internal/link"
	"goframework.io/cliflags"
	"goframework.io/terminal"
	ui "goframework.io/terminal-ui"
	widgets "goframework.io/terminal-ui-widgets"
	"goframework.io/terminal/input"
)

// Version is office-calculator-tui's; a release may set it with
// -ldflags "-X main.Version=...".
var Version = "0.0.1"

type flags struct {
	Daemon string `flagName:"daemon" flagDescription:"office-calculatord's address: unix://… (its socket in the user's runtime folder by default) or ws://…"`
	Token  string `flagName:"token" flagDescription:"the token office-calculatord admits a ws:// renderer by; by default the one in office-calculatord.token in the user's runtime folder"`
}

func main() {
	width := 0
	if size, err := terminal.SizeOf(os.Stdout); err == nil {
		width = size.Columns
	}
	if err := cliflags.Execute(command, cliflags.HelpWidth(width)); err != nil {
		fmt.Fprintln(os.Stderr, "office-calculator-tui:", err)
		os.Exit(1)
	}
}

func command() (*cliflags.Command, error) {
	return &cliflags.Command{
		Name:        "office-calculator-tui",
		Version:     Version, // --version (goframework R105)
		Description: "office-calculator in a terminal: the calculator office-calculatord owns",
		Flags:       &flags{},
		Examples:    []string{"office-calculator-tui", "office-calculator-tui --daemon ws://127.0.0.1:50110/clients"},
		Handler:     func(invocation *cliflags.Invocation) error { return run(invocation.Flags.(*flags)) },
	}, nil
}

func run(given *flags) error {
	address := given.Daemon
	if address == "" {
		var err error
		if address, err = link.DefaultAddress(); err != nil {
			return err
		}
	}
	// the socket needs no token (only the user reaches it); a WebSocket,
	// which every user of the machine reaches, the one the user's programs
	// share (office-calculatord.token), unless one is given
	token, err := link.Token(address, given.Token)
	if err != nil {
		return err
	}
	ctx, quit := context.WithCancel(context.Background())
	defer quit()

	app := ui.New(ui.Options{Mouse: ui.MouseAll, Title: "office-calculator"})
	view := &view{app: app, ctx: ctx}
	view.calculator = link.Start(ctx, link.Options{
		Address: address, Name: "terminal", Version: Version, Token: token,
		Ensure: given.Daemon == "", // the default address: started when it does not answer (R115)
		State:  func(state calcapi.State) { app.Do(func() { view.show(state) }) },
		Connected: func(connected bool) {
			if connected {
				app.Do(view.fetchModes)
			}
		},
		Status: func(text string, problem bool) { app.Do(func() { view.display.setLink(text, problem) }) },
		Failed: func(err error) { app.Do(func() { widgets.Notify(app, err.Error(), widgets.Failure) }) },
	})
	return app.Run(view.build())
}

// view is the window's widgets and what they show.
type view struct {
	app        *ui.App
	ctx        context.Context
	calculator calcapi.Calculator

	calls chan func(ctx context.Context) error

	all      []calcapi.Mode // the daemon's tabs
	modes    []calcapi.Mode // those shown (State.Modes), in the tab bar
	mode     calcapi.Mode   // the tab shown, its keypad
	target   string         // the tab asked for last, which the next step steps from
	disabled map[string]bool
	state    calcapi.State
	lines    []calcapi.Entry
	tabKeys  []string // the app's commands of the tabs' keys (Alt+1…), by name
	keyKeys  []string // the display's and the tape's commands of the tab shown's keys, by name

	tips  *widgets.Tooltips
	hints *widgets.KeyHints
	// the top line, the window's title bar: the toggles, Undo and Redo
	showTape *widgets.Button // Settings.Tape
	advanced *widgets.Button // Settings.Advanced
	grouping *widgets.Button // Settings.Grouping, "1k sep"
	undo     *widgets.Button
	redo     *widgets.Button
	taxRow   *ui.Flex       // Office's tax rate, under the keys while advanced
	taxRate  *widgets.Input // its field
	tabs     *widgets.Tabs
	choosing bool // the tabs are being set to the daemon's, not chosen
	display  *display
	keys     *ui.Flex // the keypad, or a form tab's panel
	grid     *ui.Grid
	buttons  map[string]*widgets.Button
	frame    *ui.Flex // the display and the keypad
	side     *ui.Flex // the panel beside the keypad, over the tape
	panel    *panel
	tape     *widgets.List
	tapeBox  *ui.Flex
	// the tape's head: Clear tape
	clearTape *widgets.Button
}

func (thisRef *view) build() ui.Widget {
	thisRef.display = newDisplay(func(text string) {
		thisRef.call(func(ctx context.Context) error { _, err := thisRef.calculator.Type(ctx, text); return err })
	})
	thisRef.display.SetPadding(ui.Symmetric(0, 1))
	thisRef.tips = widgets.AddTooltips(thisRef.app)
	thisRef.hints = widgets.NewKeyHints()

	// the tabs are a bar: what a tab shows is below it, the same widgets
	// for every tab
	thisRef.tabs = widgets.NewTabs()
	thisRef.tabs.SetFocusable(false) // the focus stays on the keys; the tabs are clicked, or switched by their keys
	thisRef.tabs.OnChange(func(index int) {
		if !thisRef.choosing && index < len(thisRef.modes) {
			thisRef.setMode(thisRef.modes[index].ID)
		}
	})

	thisRef.keys = ui.Column()
	thisRef.keys.SetHeight(ui.Fill(1))
	// Office's tax rate, under the keys while advanced, as the window's
	// "Office tax %": Enter sets it, Escape goes back to the keys
	thisRef.taxRate = widgets.NewInput("20")
	thisRef.taxRate.SetWidth(ui.Cells(8))
	thisRef.taxRate.SetTabStop(false) // Tab goes from the keys to the tab's form; Ctrl+E or a click comes here
	thisRef.taxRate.OnSubmit(func(text string) {
		thisRef.setting(func(settings *calcapi.Settings) { settings.TaxRate = strings.TrimSuffix(strings.TrimSpace(text), "%") })
		thisRef.display.Focus()
	})
	thisRef.taxRate.AddCommand(ui.Command{Name: "tax.leave", Title: "Keypad", Keys: []string{"escape"}, Hidden: true, Run: func() {
		thisRef.taxRate.SetText(thisRef.state.Settings.TaxRate)
		thisRef.display.Focus()
	}})
	thisRef.taxRow = ui.Row(widgets.NewLabel("Office tax %"), thisRef.taxRate)
	thisRef.taxRow.SetGap(1)
	thisRef.taxRow.SetPadding(ui.Symmetric(0, 1))
	thisRef.taxRow.SetHidden(true)
	thisRef.frame = ui.Column(thisRef.display, thisRef.keys, thisRef.taxRow)
	thisRef.frame.SetBorder(true, "office-calculator")

	thisRef.panel = newPanel(thisRef)

	thisRef.tape = widgets.NewList(0, thisRef.paintLine)
	thisRef.tape.OnActivate(func(index int) {
		if index < len(thisRef.lines) && thisRef.lines[index].Recallable {
			thisRef.call(func(ctx context.Context) error { _, err := thisRef.calculator.Recall(ctx, index); return err })
		}
		thisRef.display.Focus()
	})
	thisRef.tape.SetHeight(ui.Fill(1))
	// the tape's head, as the window's: a button that clears it
	thisRef.clearTape = widgets.NewButton("Clear tape", func() {
		thisRef.call(func(ctx context.Context) error { _, err := thisRef.calculator.ClearTape(ctx); return err })
	})
	thisRef.clearTape.SetFocusable(false)
	thisRef.tips.Set(thisRef.clearTape, "Clear tape: forget the tape and the grand total (Ctrl+K)")
	tapeHead := ui.Row(ui.NewSpacer(), thisRef.clearTape)
	tapeHead.SetHeight(ui.Cells(1))
	thisRef.tapeBox = ui.Column(tapeHead, thisRef.tape)
	thisRef.tapeBox.SetBorder(true, "Tape")
	thisRef.tapeBox.SetHeight(ui.Fill(1))
	thisRef.tapeBox.SetHidden(true) // until asked for
	thisRef.side = ui.Column(thisRef.tapeBox)
	thisRef.side.SetWidth(ui.Fill(1))
	thisRef.side.SetHeight(ui.Fill(1))

	thisRef.app.Bind("app.redraw", "f5") // Ctrl+L is MC, as in Windows Calculator
	// Ctrl+Tab and Ctrl+Shift+Tab are the window's (a terminal that speaks
	// the kitty keyboard protocol tells them); the arrows and the pages
	// are the terminal's own
	thisRef.app.AddCommand(ui.Command{Name: "mode.next", Title: "Next tab", Keys: []string{"ctrl+right", "ctrl+pagedown", "ctrl+tab"}, Run: func() { thisRef.stepMode(+1) }})
	thisRef.app.AddCommand(ui.Command{Name: "mode.previous", Title: "Tab before", Keys: []string{"ctrl+left", "ctrl+pageup", "ctrl+shift+tab"}, Run: func() { thisRef.stepMode(-1) }})
	// the tape shows when asked for, in every renderer (Settings.Tape), and
	// every tab or Simple's alone (Settings.Advanced): toggles on the top
	// line, as the window's title bar has them, with no key of their own
	// (the owner, 2026-11-13); the focus goes back to the keys once one is
	// turned. Their words and tips are the window's (its show tape and
	// advanced are icons, their words the names)
	thisRef.showTape = thisRef.toggle("show tape", "show tape: every sum worked out, beside the keys", func(settings *calcapi.Settings) { settings.Tape = !settings.Tape })
	thisRef.advanced = thisRef.toggle("advanced", "advanced: every tab, Office, TAX, Currency, Science, Math, Programmer, Financial, Date & units", func(settings *calcapi.Settings) {
		settings.Advanced = !settings.Advanced
	})
	thisRef.grouping = thisRef.toggle("1k sep", "Thousands separators: group the digits by thousands, 1,234,567 (Ctrl+G)", func(settings *calcapi.Settings) { settings.Grouping = !settings.Grouping })
	thisRef.grouping.SetOn(true)
	// Undo and Redo are the daemon's, one history for every renderer;
	// Ctrl+Z is Undo here, not terminal-ui's suspend (app.suspend has no
	// key); a field with the focus keeps the keys for its own text
	thisRef.app.Bind("app.suspend")
	thisRef.app.AddCommand(ui.Command{Name: "edit.undo", Title: "Undo", Keys: []string{"ctrl+z"}, Run: func() {
		thisRef.call(func(ctx context.Context) error { _, err := thisRef.calculator.Undo(ctx); return err })
	}})
	thisRef.app.AddCommand(ui.Command{Name: "edit.redo", Title: "Redo", Keys: []string{"ctrl+y", "ctrl+shift+z"}, Run: func() {
		thisRef.call(func(ctx context.Context) error { _, err := thisRef.calculator.Redo(ctx); return err })
	}})
	// and as buttons after the toggles, as the window's: greyed while there
	// is nothing to take back or make again (State.CanUndo, CanRedo); they
	// have keys, so they leave the focus where it is
	thisRef.undo = widgets.NewButton("Undo", func() { thisRef.app.RunCommand("edit.undo") })
	thisRef.redo = widgets.NewButton("Redo", func() { thisRef.app.RunCommand("edit.redo") })
	thisRef.tips.Set(thisRef.undo, "Undo: take back the last change (Ctrl+Z)")
	thisRef.tips.Set(thisRef.redo, "Redo: make again what Undo took back (Ctrl+Shift+Z, Ctrl+Y)")
	for _, button := range []*widgets.Button{thisRef.undo, thisRef.redo} {
		button.SetFocusable(false)
		button.SetDisabled(true)
	}
	thisRef.app.AddCommand(ui.Command{Name: "tape.clear", Title: "Clear tape", Keys: []string{"ctrl+k"}, Run: func() {
		thisRef.call(func(ctx context.Context) error { _, err := thisRef.calculator.ClearTape(ctx); return err })
	}})
	thisRef.app.AddCommand(ui.Command{Name: "value.copy", Title: "Copy", Keys: []string{"c"}, Run: thisRef.copy})
	thisRef.app.AddCommand(ui.Command{Name: "settings.grouping", Title: "1k sep", Keys: []string{"ctrl+g"}, Run: func() {
		thisRef.setting(func(settings *calcapi.Settings) { settings.Grouping = !settings.Grouping })
	}})
	thisRef.app.AddCommand(ui.Command{Name: "settings.tax", Title: "Tax rate", Keys: []string{"ctrl+e"}, Run: thisRef.toTaxRate})

	// the tabs are the daemon's (fetchModes, once connected): until it
	// answers there are none, no keypad, and the display says how the
	// connection stands ("connecting…"), as the GUI and the page do
	// the top line, the window's title bar: the room at its start, then the
	// toggles, Undo and Redo; the tabs at the foot, under the keys and the
	// tape (the owner, 2026-11-15), over the key hints
	top := ui.Row(ui.NewSpacer(), thisRef.showTape, thisRef.advanced, thisRef.grouping, thisRef.undo, thisRef.redo)
	top.SetGap(1)
	top.SetHeight(ui.Cells(1))
	body := ui.Row(thisRef.frame, thisRef.side)
	body.SetHeight(ui.Fill(1))
	root := ui.Column(top, body, thisRef.tabs, thisRef.hints)
	// the keys from the start, not the first toggle on the top line (a
	// widget not yet in the app takes no focus: once it is)
	thisRef.app.Do(thisRef.display.Focus)
	return root
}

// fetchModes asks the daemon for its tabs, once a connection is made.
func (thisRef *view) fetchModes() {
	thisRef.call(func(ctx context.Context) error {
		modes, err := thisRef.calculator.Modes(ctx)
		if err == nil {
			thisRef.app.Do(func() { thisRef.setModes(modes) })
		}
		return err
	})
}

// setModes takes the daemon's tabs, and shows those shown.
func (thisRef *view) setModes(modes []calcapi.Mode) {
	thisRef.all, thisRef.modes = modes, nil
	thisRef.showModes(thisRef.state.Modes)
	shown := thisRef.state.Mode
	if shown == "" && len(modes) > 0 {
		shown = calcapi.ModeSimple // the daemon's first tab, until it tells
	}
	thisRef.mode = calcapi.Mode{} // the keypad made again: it may have changed
	thisRef.showMode(shown)
}

// shownModes are the daemon's tabs that ids names (State.Modes), in their
// order; the first alone, Simple, for none (a state not come yet).
func shownModes(all []calcapi.Mode, ids []string) []calcapi.Mode {
	if len(ids) == 0 {
		return all[:min(len(all), 1)]
	}
	var shown []calcapi.Mode
	for _, mode := range all {
		if slices.Contains(ids, mode.ID) {
			shown = append(shown, mode)
		}
	}
	return shown
}

// showModes shows the tabs ids names, each with its tip (what it is for,
// and its key), and binds their keys; the tab bar is hidden while there
// is only one.
func (thisRef *view) showModes(ids []string) {
	modes := shownModes(thisRef.all, ids)
	if thisRef.modes != nil && slices.EqualFunc(modes, thisRef.modes, func(a, b calcapi.Mode) bool { return a.ID == b.ID }) {
		return
	}
	thisRef.modes = modes
	thisRef.choosing = true
	for thisRef.tabs.Len() > 0 {
		thisRef.tabs.RemoveTab(thisRef.tabs.Len() - 1)
	}
	for _, name := range thisRef.tabKeys {
		thisRef.app.RemoveCommand(name)
	}
	thisRef.tabKeys = nil
	for index, mode := range modes {
		title := mode.Title
		if at := slices.IndexFunc(thisRef.all, func(m calcapi.Mode) bool { return m.ID == mode.ID }); at < 9 {
			title = strconv.Itoa(at+1) + " " + title // as its key, Alt+1…
		}
		thisRef.tabs.AddTab(title, nil)
		thisRef.tabs.SetTabTip(index, tipOf(mode.Summary, mode.Keys[:min(len(mode.Keys), 1)]))
		id := mode.ID
		name := "mode." + id
		thisRef.app.AddCommand(ui.Command{Name: name, Title: mode.Title, Keys: parsed(mode.Keys), Hidden: true, Run: func() { thisRef.setMode(id) }})
		thisRef.tabKeys = append(thisRef.tabKeys, name)
	}
	if index := slices.IndexFunc(modes, func(m calcapi.Mode) bool { return m.ID == thisRef.mode.ID }); index >= 0 {
		thisRef.tabs.Select(index)
	}
	thisRef.choosing = false
	thisRef.tabs.SetHidden(len(modes) < 2)
	// the tabs' and Office's tax rate's keys, while they are shown
	if len(modes) < 2 {
		thisRef.hints.SetCommands("value.copy", "tape.clear", "settings.grouping", "app.quit", "edit.undo", "edit.redo")
	} else {
		// Undo and Redo last: where the line is too short they go first
		thisRef.hints.SetCommands("mode.next", "value.copy", "tape.clear", "settings.tax", "settings.grouping", "app.quit", "edit.undo", "edit.redo")
	}
}

// parsed are the bindings terminal-ui reads, of those given: it reads the
// web's names as they are ("Enter", "Ctrl+r", "+", "Alt+1").
func parsed(bindings []string) []string {
	var keys []string
	for _, binding := range bindings {
		if _, err := input.ParseKey(binding); err == nil {
			keys = append(keys, binding)
		}
	}
	return keys
}

// bindKeys makes the keyboard's keys of the tab shown's keypad commands of
// the display and the tape, and so not of a panel's field, whose keys are
// typed into it; the tab before's go, so each tab's keys are its own (t is
// TAX+ in Office, tan in Science). A key bound twice presses the first.
func (thisRef *view) bindKeys(keypad calcapi.Keypad) {
	for _, name := range thisRef.keyKeys {
		thisRef.display.RemoveCommand(name)
		thisRef.tape.RemoveCommand(name)
	}
	thisRef.keyKeys = nil
	bound := map[string]bool{}
	for _, row := range keypad.Rows {
		for _, key := range row {
			for _, binding := range parsed(key.Keys) {
				if bound[binding] {
					continue
				}
				bound[binding] = true
				command := ui.Command{Name: "key." + binding, Title: key.Label, Keys: []string{binding}, Hidden: true, Run: thisRef.presser(key.ID)}
				thisRef.display.AddCommand(command)
				thisRef.tape.AddCommand(command)
				thisRef.keyKeys = append(thisRef.keyKeys, command.Name)
			}
		}
	}
}

// setMode asks the daemon to show a tab, in every renderer.
func (thisRef *view) setMode(id string) {
	thisRef.target = id
	thisRef.call(func(ctx context.Context) error { _, err := thisRef.calculator.SetMode(ctx, id); return err })
}

// stepMode shows the tab after the one shown, or before.
func (thisRef *view) stepMode(step int) {
	if len(thisRef.modes) == 0 {
		return
	}
	at, from := 0, thisRef.target
	if from == "" {
		from = thisRef.mode.ID
	}
	for index, mode := range thisRef.modes {
		if mode.ID == from {
			at = index
		}
	}
	thisRef.setMode(thisRef.modes[((at+step)%len(thisRef.modes)+len(thisRef.modes))%len(thisRef.modes)].ID)
}

// showMode shows a tab: its title chosen in the bar, its keypad, and where
// its panel goes.
func (thisRef *view) showMode(id string) {
	if id == thisRef.mode.ID {
		return
	}
	index := -1
	for at, mode := range thisRef.modes {
		if mode.ID == id {
			index = at
		}
	}
	if index < 0 {
		return
	}
	thisRef.mode = thisRef.modes[index]
	thisRef.choosing = true
	thisRef.tabs.Select(index)
	thisRef.choosing = false

	keypad := thisRef.mode.Keypad
	thisRef.bindKeys(keypad)
	thisRef.keys.Clear()
	for _, button := range thisRef.buttons {
		thisRef.tips.Set(button, "") // gone with the keypad
	}
	thisRef.buttons = map[string]*widgets.Button{}
	thisRef.grid = nil
	if len(keypad.Rows) > 0 && keypad.Columns > 0 {
		thisRef.grid = thisRef.keypadGrid(keypad)
		thisRef.keys.Add(newKeypadBox(thisRef.grid, len(keypad.Rows)))
	}
	thisRef.frame.SetBorder(true, "office-calculator · "+thisRef.mode.Title)
	thisRef.placePanel()
	thisRef.applyDisabled()
	if thisRef.grid != nil || !thisRef.panel.focusFirst() {
		thisRef.display.Focus()
	}
}

// keypadGrid lays the keys out as the keypad has them.
func (thisRef *view) keypadGrid(keypad calcapi.Keypad) *ui.Grid {
	columns := make([]ui.Dimension, keypad.Columns)
	for index := range columns {
		columns[index] = ui.Fill(1)
	}
	var keys []ui.Widget
	for _, row := range keypad.Rows {
		for _, key := range row {
			button := widgets.NewButton(key.Label, thisRef.presser(key.ID))
			button.SetFocusable(false) // the keys are typed: Enter is "=", not the button with the focus
			button.SetPrimary(key.Kind == calcapi.KindEquals)
			thisRef.tips.Set(button, tipOf(key.Title, key.Keys))
			thisRef.buttons[key.ID] = button
			keys = append(keys, button)
		}
		for range keypad.Columns - len(row) {
			keys = append(keys, ui.NewSpacer())
		}
	}
	rows := make([]ui.Dimension, len(keypad.Rows))
	for index := range rows {
		rows[index] = ui.Auto()
	}
	grid := ui.NewGrid(columns, rows, keys...)
	grid.SetGap(ui.Size{Width: 1, Height: 1}) // keypadBox closes the rows up where they do not fit
	grid.SetPadding(ui.Symmetric(1, 1))
	return grid
}

// keypadBox holds the keypad in the room under the display: a line
// between its rows where the room has them, its rows together where it
// has not (a tall keypad, or a short terminal: an 80x24 one with the
// top line, Office's tax rate, the tabs and the hints), so every key is
// on the screen.
type keypadBox struct {
	ui.Node
	grid *ui.Grid
	rows int
	gap  int // the room given: 2, 1 or 0 (Arrange)
}

func newKeypadBox(grid *ui.Grid, rows int) *keypadBox {
	made := &keypadBox{grid: grid, rows: rows, gap: 2}
	made.SetWidth(ui.Fill(1))
	made.SetHeight(ui.Fill(1))
	made.Add(grid)
	return made
}

func (thisRef *keypadBox) Measure(constraints ui.Constraints) ui.Size {
	return constraints.Constrain(ui.Size{Height: thisRef.rows + 2})
}

func (thisRef *keypadBox) Arrange(content ui.Rect) {
	// the lines between the rows go last: first the line over and under
	// the keypad (2: the rows and the lines between them and round them;
	// 1: no line round them; 0: the rows together)
	room := 0
	switch {
	case content.Height >= 2*thisRef.rows+1:
		room = 2
	case content.Height >= 2*thisRef.rows-1:
		room = 1
	}
	if room != thisRef.gap {
		thisRef.gap = room
		thisRef.grid.SetGap(ui.Size{Width: 1, Height: min(room, 1)})
		thisRef.grid.SetPadding(ui.Symmetric(room/2, 1))
	}
	ui.Place(thisRef.grid, content)
}

func (thisRef *keypadBox) Paint(*ui.Painter) {}

// tipOf is a tab's or a key's tip: what it does, and its keys, as the
// desktop UI writes them ("Everyday sums… (Alt+1)").
func tipOf(text string, keys []string) string {
	if len(keys) == 0 {
		return text
	}
	return strings.TrimSpace(text + " (" + strings.Join(keys, ", ") + ")")
}

// width is the calculator's width for a keypad of so many columns.
func keypadWidth(columns int) int { return max(40, columns*8+4) }

// placePanel puts the panel beside the keypad, over the tape, or where the
// keypad would be for a tab that is a form, and sizes the calculator.
func (thisRef *view) placePanel() {
	widget := thisRef.panel.widget()
	if thisRef.grid == nil {
		thisRef.frame.SetWidth(ui.Percent(60))
		ui.NodeOf(widget).SetHeight(ui.Fill(1))
		thisRef.panel.scroll.SetHeight(ui.Fill(1))
		if ui.NodeOf(widget).Parent() != ui.Widget(thisRef.keys) {
			thisRef.keys.Add(widget)
		}
		return
	}
	thisRef.frame.SetWidth(ui.Cells(keypadWidth(thisRef.mode.Keypad.Columns)))
	ui.NodeOf(widget).SetHeight(ui.Fill(1))
	thisRef.panel.scroll.SetHeight(ui.Fill(1))
	if ui.NodeOf(widget).Parent() != ui.Widget(thisRef.side) {
		thisRef.side.Insert(0, widget)
	}
}

// sizeTape gives the tape the room beside the keypad, or a few lines of
// it under a panel shown there, which scrolls.
func (thisRef *view) sizeTape() {
	height := ui.Fill(1)
	if thisRef.grid != nil && !ui.NodeOf(thisRef.panel.widget()).Hidden() {
		height = ui.Cells(9)
	}
	if thisRef.tapeBox.Box().Height != height {
		thisRef.tapeBox.SetHeight(height)
	}
}

// applyDisabled greys out the keys the state says do nothing now.
func (thisRef *view) applyDisabled() {
	for id, button := range thisRef.buttons {
		button.SetDisabled(thisRef.disabled[id])
	}
}

func (thisRef *view) presser(id string) func() {
	return func() {
		if !thisRef.disabled[id] {
			thisRef.press(id)
		}
	}
}

func (thisRef *view) press(id string) {
	thisRef.call(func(ctx context.Context) error { _, err := thisRef.calculator.Press(ctx, id); return err })
}

// call calls the daemon off the UI goroutine, in the order of the keys
// pressed, one call at a time; the state comes back as an event, to every
// renderer.
func (thisRef *view) call(do func(ctx context.Context) error) {
	if thisRef.calls == nil {
		thisRef.calls = make(chan func(ctx context.Context) error, 256)
		thisRef.app.Go(func(ctx context.Context) {
			for {
				select {
				case <-ctx.Done():
					return
				case next := <-thisRef.calls:
					if err := next(ctx); err != nil {
						thisRef.app.Do(func() { widgets.Notify(thisRef.app, err.Error(), widgets.Warning) })
					}
				}
			}
		})
	}
	select {
	case thisRef.calls <- do:
	default: // 256 keys ahead of the daemon: this one is dropped
	}
}

func (thisRef *view) setting(change func(*calcapi.Settings)) {
	settings := thisRef.state.Settings
	change(&settings)
	thisRef.call(func(ctx context.Context) error { _, err := thisRef.calculator.SetSettings(ctx, settings); return err })
}

// toggle is a toggle of the top line, as the window's title bar has them:
// a button lit while on (the daemon's state, show), its tip the window's;
// a press asks the daemon to turn the setting and gives the keys back.
func (thisRef *view) toggle(title, tip string, turn func(*calcapi.Settings)) *widgets.Button {
	made := widgets.NewButton(title, func() {
		thisRef.setting(turn)
		thisRef.display.Focus()
	})
	made.SetOn(false)
	thisRef.tips.Set(made, tip)
	return made
}

// toTaxRate goes to Office's tax rate, while it is shown (advanced).
func (thisRef *view) toTaxRate() {
	if !thisRef.taxRow.Hidden() {
		thisRef.taxRate.Focus()
	}
}

func (thisRef *view) copy() {
	value := strings.ReplaceAll(thisRef.state.Display, "−", "-")
	thisRef.app.Clipboard().Copy(value)
	widgets.Notify(thisRef.app, "Copied "+value, widgets.Info)
}

// show shows the calculator as the daemon tells it.
func (thisRef *view) show(state calcapi.State) {
	if state.Mode != thisRef.state.Mode {
		thisRef.target = state.Mode // another renderer's choice, or ours come back
	}
	thisRef.state = state
	thisRef.disabled = map[string]bool{}
	for _, id := range state.Disabled {
		thisRef.disabled[id] = true
	}
	thisRef.panel.set(state.Panel, thisRef.modeTitle(state.Mode))
	thisRef.showModes(state.Modes)
	thisRef.showMode(state.Mode)
	setOn(thisRef.showTape, state.Settings.Tape)
	setOn(thisRef.advanced, state.Settings.Advanced)
	setOn(thisRef.grouping, state.Settings.Grouping)
	thisRef.undo.SetDisabled(!state.CanUndo)
	thisRef.redo.SetDisabled(!state.CanRedo)
	if thisRef.taxRow.Hidden() == state.Settings.Advanced {
		thisRef.taxRow.SetHidden(!state.Settings.Advanced)
		if !state.Settings.Advanced && thisRef.taxRate.Focused() {
			thisRef.display.Focus()
		}
	}
	if !thisRef.taxRate.Focused() && thisRef.taxRate.Text() != state.Settings.TaxRate {
		thisRef.taxRate.SetText(state.Settings.TaxRate)
	}
	if thisRef.tapeBox.Hidden() == state.Settings.Tape {
		thisRef.tapeBox.SetHidden(!state.Settings.Tape)
	}
	thisRef.sizeTape()
	thisRef.applyDisabled()
	thisRef.display.set(state)
	if state.Notice != "" {
		widgets.Notify(thisRef.app, state.Notice, widgets.Info)
	}
	grown := len(state.Tape) != len(thisRef.lines)
	thisRef.lines = state.Tape
	thisRef.tape.SetCount(len(state.Tape))
	if grown && len(state.Tape) > 0 {
		thisRef.tape.SetSelected(len(state.Tape) - 1) // the newest in sight
	}
	thisRef.tape.Invalidate()
}

// setOn lights a toggle, or not, as the daemon says.
func setOn(button *widgets.Button, on bool) {
	if button.On() != on {
		button.SetOn(on)
	}
}

// modeTitle is a tab's title, by its ID: a tab not shown now's too.
func (thisRef *view) modeTitle(id string) string {
	for _, mode := range thisRef.all {
		if mode.ID == id {
			return mode.Title
		}
	}
	return id
}

// paintLine draws a line of the tape: an expression and its result at the
// right, or a desk calculator's number and its mark; a line of another
// tab than the one shown begins with that tab's name, muted.
func (thisRef *view) paintLine(painter *ui.Painter, index int, style ui.Style) {
	if index >= len(thisRef.lines) {
		return
	}
	line := thisRef.lines[index]
	muted := painter.Theme().Muted
	muted.Background = style.Background
	width := painter.Size().Width
	painter.Fill(ui.Rect{Width: width, Height: 1}, style)
	x := 1
	if line.Mode != "" && line.Mode != thisRef.mode.ID {
		x += painter.Text(x, 0, thisRef.modeTitle(line.Mode), muted) + 1
	}
	var left, right string
	if line.Expression != "" {
		left, right = line.Expression, "= "+line.Result
	} else {
		right = line.Result
		if line.Mark != "" {
			right += " " + line.Mark
		} else {
			right += "  "
		}
		if line.Items > 0 {
			left = "(" + strconv.Itoa(line.Items) + " items)"
		}
	}
	room := max(width-painter.Width(right)-x-2, 0)
	if painter.Width(left) > room {
		left = painter.Model().Truncate(left, room, "…")
	}
	if line.Expression != "" {
		painter.Text(x, 0, left, style)
	} else {
		painter.Text(x, 0, left, muted)
	}
	painter.Text(max(width-painter.Width(right)-1, 0), 0, right, style)
}
