package main

import (
	"context"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/codemodify/office-calculator/calcapi"
	ui "goframework.io/desktop-ui"
	widgets "goframework.io/desktop-ui-widgets"
	"goframework.io/desktop-ui/layout"
	"goframework.io/desktop-ui/platform"
	"goframework.io/desktop-ui/style"
	"goframework.io/desktop-ui/widget"
)

// view is the window's widgets and what they show: the tabs across the
// top; on the left the display, the tab's keypad and its panel (beside the
// keypad, or in its place for a tab that is a form); the tape on the right.
type view struct {
	window     *ui.Window
	calculator calcapi.Calculator
	calls      chan func(ctx context.Context) error

	all      []calcapi.Mode // the daemon's tabs, asked for at each connection
	modes    []calcapi.Mode // those shown (State.Modes), in the tab bar
	mode     calcapi.Mode   // the tab the keypad is built for
	built    string         // the tab and whether it had keys and a panel, as body holds them
	keys     map[string]*widgets.Button
	disabled map[string]bool

	tabs     *widgets.TabBar
	screen   *screen
	body     *widgets.Grid // the display, the keypad, the panel, the tape
	settings widget.Component
	keypad   *widgets.Grid
	panel    *panelView
	tape     *widgets.ListView
	tapeSide widget.Component
	showTape *widgets.Checkbox
	advanced *widgets.Checkbox
	grouping *widgets.Checkbox
	undo     *widgets.Button
	redo     *widgets.Button
	taxRate  *widgets.TextField
	taxRow   widget.Component // Office's tax rate, while Office is shown
	lines    []calcapi.Entry
	notice   string // the last state's notice, shown
	state    calcapi.State
}

func newView(window *ui.Window) *view {
	return &view{window: window, calls: make(chan func(ctx context.Context) error, 256), keys: map[string]*widgets.Button{}, disabled: map[string]bool{}}
}

// start calls the daemon in the order of the keys pressed, one call at a
// time, off the UI's goroutine, until ctx ends; the state comes back as an
// event, to every renderer.
func (thisRef *view) start(ctx context.Context) {
	go func() {
		for {
			select {
			case <-ctx.Done():
				return
			case next := <-thisRef.calls:
				if err := next(ctx); err != nil {
					message := err.Error()
					thisRef.window.App().Post(func() { thisRef.toast(message) })
				}
			}
		}
	}()
}

func (thisRef *view) call(do func(ctx context.Context) error) {
	select {
	case thisRef.calls <- do:
	default: // 256 keys ahead of the daemon: this one is dropped
	}
}

// connected is told of each connection made or ended; at each one the
// tabs are asked for again (a daemon of another build may have others).
func (thisRef *view) connected(connected bool) {
	if !connected {
		return
	}
	thisRef.call(func(ctx context.Context) error {
		modes, err := thisRef.calculator.Modes(ctx)
		if err != nil {
			return err
		}
		thisRef.window.App().Post(func() { thisRef.setModes(modes) })
		return nil
	})
}

// press presses a key of the tab shown, unless it is disabled now.
func (thisRef *view) press(id string) {
	if thisRef.disabled[id] {
		return
	}
	thisRef.call(func(ctx context.Context) error { _, err := thisRef.calculator.Press(ctx, id); return err })
}

// switchTo shows another tab, in every renderer; what is typed in a field
// of the panel is committed first.
func (thisRef *view) switchTo(id string) {
	if id == "" || id == thisRef.state.Mode {
		return
	}
	thisRef.panel.commitFocused()
	thisRef.call(func(ctx context.Context) error { _, err := thisRef.calculator.SetMode(ctx, id); return err })
}

// step shows the next tab (+1) or the previous (−1), round.
func (thisRef *view) step(by int) {
	if len(thisRef.modes) == 0 {
		return
	}
	index := thisRef.modeIndex(thisRef.state.Mode)
	thisRef.switchTo(thisRef.modes[((index+by)%len(thisRef.modes)+len(thisRef.modes))%len(thisRef.modes)].ID)
}

func (thisRef *view) modeIndex(id string) int {
	return slices.IndexFunc(thisRef.modes, func(mode calcapi.Mode) bool { return mode.ID == id })
}

func (thisRef *view) toast(text string) {
	widgets.ShowToast(thisRef.screen, text, widgets.ToastWarning, 4*time.Second)
}

func (thisRef *view) build() widget.Component {
	thisRef.tabs = widgets.NewTabBar()
	thisRef.tabs.SetAccessibleName("Tabs")
	thisRef.tabs.SetFocusOnClick(false) // the keyboard stays with the keypad
	thisRef.tabs.OnSelect = func(index int) {
		if index >= 0 && index < len(thisRef.modes) {
			thisRef.switchTo(thisRef.modes[index].ID)
		}
	}
	thisRef.screen = newScreen()
	thisRef.keypad = widgets.NewGrid()
	thisRef.panel = newPanelView(thisRef)

	thisRef.tape = widgets.NewListView(0, func(index int) string {
		if index < 0 || index >= len(thisRef.lines) {
			return ""
		}
		return thisRef.entryText(thisRef.lines[index])
	}, nil)
	// another tab's line is tagged with its title at its end
	thisRef.tape.ItemDetail = func(index int) string {
		if index < 0 || index >= len(thisRef.lines) {
			return ""
		}
		return thisRef.entryTag(thisRef.lines[index])
	}
	thisRef.tape.OnActivate = func(index int) {
		thisRef.call(func(ctx context.Context) error { _, err := thisRef.calculator.Recall(ctx, index); return err })
	}
	thisRef.tape.DetailTone = widgets.ToneMuted // the tag set back from the sum (R5)
	thisRef.tape.SetAccessibleName("Tape")
	clearTape := widgets.NewButton("Clear tape", func() {
		thisRef.call(func(ctx context.Context) error { _, err := thisRef.calculator.ClearTape(ctx); return err })
	})
	clearTape.SetWantsFocus(false)
	tapeTitle := widgets.NewLabel("Tape")
	tapeTitle.Bold = true
	tapeHeader := widgets.NewRow(tapeTitle, widgets.NewStretch(), clearTape)
	tapeHeader.WithAlign(layout.AlignCenter)
	side := widgets.NewColumn(tapeHeader)
	side.AddFlex(thisRef.tape, 1)
	thisRef.tapeSide = side

	// the settings: the decimals, the rounding and the angles are keys
	thisRef.grouping = widgets.NewCheckbox("1,000 separators", true, nil)
	thisRef.grouping.OnInput = func(on bool) { thisRef.setting(func(settings *calcapi.Settings) { settings.Grouping = on }) }
	thisRef.taxRate = widgets.NewTextField("20", "Tax %", nil)
	thisRef.taxRate.OnSubmit = func(text string) {
		thisRef.setting(func(settings *calcapi.Settings) { settings.TaxRate = strings.TrimSuffix(strings.TrimSpace(text), "%") })
		thisRef.window.RequestFocus(nil) // back to typing numbers
	}
	taxBox := widgets.NewWidthBox(70, thisRef.taxRate)
	// the tape shows when asked for, in every renderer (Settings.Tape): this
	// box, no key (the owner, 2026-11-13)
	thisRef.showTape = widgets.NewCheckbox("Show tape", false, nil)
	thisRef.showTape.OnInput = func(on bool) { thisRef.setting(func(settings *calcapi.Settings) { settings.Tape = on }) }
	// every tab, or Simple's alone (Settings.Advanced: this box, no key), in every
	// renderer, until the daemon stops
	thisRef.advanced = widgets.NewCheckbox("Advanced", false, nil)
	thisRef.advanced.OnInput = func(on bool) { thisRef.setting(func(settings *calcapi.Settings) { settings.Advanced = on }) }
	// Undo and Redo are the daemon's, one history for every renderer
	thisRef.undo = widgets.NewButton("Undo", thisRef.undoLast)
	thisRef.undo.Tip = "Take back the last change (Ctrl+Z)"
	thisRef.redo = widgets.NewButton("Redo", thisRef.redoLast)
	thisRef.redo.Tip = "Make again what Undo took back (Ctrl+Shift+Z, Ctrl+Y)"
	for _, button := range []*widgets.Button{thisRef.undo, thisRef.redo} {
		button.SetWantsFocus(false) // the keyboard stays with the keypad
		button.SetEnabled(false)
	}
	taxRow := widgets.NewRow(widgets.NewLabel("Office tax %"), taxBox)
	taxRow.WithAlign(layout.AlignCenter)
	thisRef.taxRow = taxRow
	settings := widgets.NewRow(thisRef.undo, thisRef.redo, thisRef.showTape, thisRef.advanced, thisRef.grouping, widgets.NewStretch(), taxRow)
	settings.WithAlign(layout.AlignCenter)

	thisRef.settings = settings

	thisRef.body = widgets.NewGrid()
	thisRef.body.ColGap, thisRef.body.RowGap = 16, 10
	thisRef.arrange(false, false, false)
	page := widgets.NewColumn(thisRef.tabs).WithGap(12)
	page.AddFlex(thisRef.body, 1)
	// the window's content: the keys and the characters typed that nobody
	// else took reach it, from the focus or with the keyboard on nothing
	content := widgets.NewBox(widgets.BackgroundWindow, page).WithPadding(16, 16, 16, 16)
	content.OnKey(thisRef.key)
	content.OnText(thisRef.typed)
	return content
}

// setModes takes the daemon's tabs, and shows those shown and the tab
// shown's keypad.
func (thisRef *view) setModes(modes []calcapi.Mode) {
	thisRef.all, thisRef.modes = modes, nil
	thisRef.mode, thisRef.built = calcapi.Mode{}, "" // built again
	thisRef.show(thisRef.state)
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

// showModes puts the tabs shown in the tab bar, which is hidden while
// there is only one.
func (thisRef *view) showModes(ids []string) {
	modes := shownModes(thisRef.all, ids)
	if thisRef.modes != nil && slices.EqualFunc(modes, thisRef.modes, func(a, b calcapi.Mode) bool { return a.ID == b.ID }) {
		return
	}
	thisRef.modes = modes
	thisRef.tabs.Titles = nil
	for _, mode := range modes {
		thisRef.tabs.Titles = append(thisRef.tabs.Titles, mode.Title)
	}
	for index, mode := range modes {
		tip := mode.Summary
		if len(mode.Keys) > 0 {
			tip += " (" + mode.Keys[0] + ")"
		}
		thisRef.tabs.SetTabTip(index, tip)
	}
	thisRef.tabs.Selected = max(thisRef.modeIndex(thisRef.state.Mode), 0)
	thisRef.tabs.SetVisible(len(modes) > 1)
	thisRef.tabs.RequestLayout()
}

// buildKeypad builds the grid of the tab's keys.
func (thisRef *view) buildKeypad(keypad calcapi.Keypad) {
	grid := thisRef.keypad
	grid.ClearChildren()
	grid.ColGap, grid.RowGap = 6, 6
	grid.Cols, grid.Rows = nil, nil
	thisRef.keys = map[string]*widgets.Button{}
	for range keypad.Columns {
		grid.Cols = append(grid.Cols, widgets.Flex(1))
	}
	for y, row := range keypad.Rows {
		grid.Rows = append(grid.Rows, widgets.Flex(1))
		for x, key := range row {
			button := widgets.NewButton(key.Label, func() { thisRef.press(key.ID) })
			if key.Label == "⌫" {
				// the face draws ⌫; the toolkit's mark reads better on a key
				button.Text, button.Icon = "", style.IconBackspace
			}
			button.SetAccessibleName(key.Title)
			button.Tip = key.Title
			if len(key.Keys) > 0 {
				button.Tip += " (" + strings.Join(key.Keys, ", ") + ")"
			}
			button.Primary = key.Kind == calcapi.KindEquals
			// the keys are typed: the keyboard stays with the window, Return
			// is "=" and not the button last clicked
			button.SetWantsFocus(false)
			grid.Place(button, y, x).VAlign = layout.AlignStretch
			thisRef.keys[key.ID] = button
		}
	}
	grid.RequestLayout()
}

// arrange lays the body out: the display over the keypad and the panel,
// side by side (or the one there is), the settings under them, the tape on
// the right.
func (thisRef *view) arrange(keys, panel, tape bool) {
	body := thisRef.body
	body.ClearChildren()
	body.Rows = []widgets.Track{widgets.Auto(), widgets.Flex(1), widgets.Auto()}
	body.Cols = []widgets.Track{{Mode: widgets.TrackFlex, Size: 3, Min: 340}}
	if keys && panel {
		body.Cols = append(body.Cols, widgets.Track{Mode: widgets.TrackFlex, Size: 3, Min: 300})
	}
	left := len(body.Cols) // the columns the calculator takes; the tape the last, when shown
	if tape {
		body.Cols = append(body.Cols, widgets.Track{Mode: widgets.TrackFlex, Size: 2, Min: 220})
	}
	body.PlaceSpan(thisRef.screen, 0, 0, 1, left)
	column := 0
	if keys {
		body.Place(thisRef.keypad, 1, column).VAlign = layout.AlignStretch
		column++
	}
	if panel {
		body.Place(thisRef.panel.scroll, 1, column).VAlign = layout.AlignStretch
	}
	body.PlaceSpan(thisRef.settings, 2, 0, 1, left)
	if tape {
		body.PlaceSpan(thisRef.tapeSide, 0, left, 3, 1).VAlign = layout.AlignStretch
	}
	body.RequestLayout()
	body.Invalidate()
}

func (thisRef *view) setting(change func(*calcapi.Settings)) {
	settings := thisRef.state.Settings
	change(&settings)
	thisRef.call(func(ctx context.Context) error { _, err := thisRef.calculator.SetSettings(ctx, settings); return err })
}

// show shows the calculator as the daemon tells it.
func (thisRef *view) show(state calcapi.State) {
	thisRef.state = state
	thisRef.screen.set(state)
	// a notice once, though a tab may tell it with each state
	notice := state.Notice
	if notice != "" && notice == thisRef.notice {
		notice = ""
	}
	thisRef.notice = state.Notice
	if notice != "" {
		widgets.ShowToast(thisRef.screen, state.Notice, widgets.ToastInfo, 4*time.Second)
	}

	// the tabs shown; the tab: its keypad, its panel
	thisRef.showModes(state.Modes)
	if index := thisRef.modeIndex(state.Mode); index >= 0 {
		thisRef.selectTab(index)
		if thisRef.mode.ID != state.Mode {
			thisRef.mode = thisRef.modes[index]
			thisRef.buildKeypad(thisRef.mode.Keypad)
		}
	}
	thisRef.panel.set(state.Mode, state.Panel)
	keys, panel, tape := len(thisRef.mode.Keypad.Rows) > 0, state.Panel != nil, state.Settings.Tape
	thisRef.showTape.SetChecked(tape)
	thisRef.advanced.SetChecked(state.Settings.Advanced)
	if thisRef.taxRow.Visible() != state.Settings.Advanced {
		thisRef.taxRow.SetVisible(state.Settings.Advanced)
		thisRef.body.RequestLayout()
	}
	if built := state.Mode + "/" + strconv.FormatBool(keys) + strconv.FormatBool(panel) + strconv.FormatBool(tape); built != thisRef.built {
		thisRef.built = built
		thisRef.arrange(keys, panel, tape)
	}
	thisRef.disabled = map[string]bool{}
	for _, id := range state.Disabled {
		thisRef.disabled[id] = true
	}
	for id, button := range thisRef.keys {
		if button.Enabled() == thisRef.disabled[id] {
			button.SetEnabled(!thisRef.disabled[id])
		}
	}

	// the tape, the settings
	grown := len(state.Tape) != len(thisRef.lines)
	thisRef.lines = state.Tape
	thisRef.tape.Count = len(state.Tape)
	if grown && len(state.Tape) > 0 {
		thisRef.tape.Selected = len(state.Tape) - 1
		thisRef.tape.EnsureVisible(thisRef.tape.Selected)
	}
	thisRef.tape.Invalidate()
	thisRef.grouping.SetChecked(state.Settings.Grouping)
	if thisRef.undo.Enabled() != state.CanUndo {
		thisRef.undo.SetEnabled(state.CanUndo)
	}
	if thisRef.redo.Enabled() != state.CanRedo {
		thisRef.redo.SetEnabled(state.CanRedo)
	}
	if !thisRef.taxRate.Focused() {
		thisRef.taxRate.SetText(state.Settings.TaxRate)
	}
}

// entryText is a tape's line as a printed tape has it: "1,250 × 7 =
// 8,750" for an expression, "1,250.00 +" or "1,504.50 * (3 items)" for a
// desk calculator's line.
func (thisRef *view) entryText(line calcapi.Entry) string {
	text := line.Result + " " + line.Mark
	if line.Expression != "" {
		text = line.Expression + " = " + line.Result
	} else if line.Items > 0 {
		text += " (" + strconv.Itoa(line.Items) + " items)"
	}
	return strings.TrimSpace(text)
}

// entryTag is the title of the tab a line is of, where it is not the tab
// shown; "" where it is.
func (thisRef *view) entryTag(line calcapi.Entry) string {
	if line.Mode == "" || line.Mode == thisRef.state.Mode {
		return ""
	}
	// a line of a tab not shown now too
	if index := slices.IndexFunc(thisRef.all, func(mode calcapi.Mode) bool { return mode.ID == line.Mode }); index >= 0 {
		return thisRef.all[index].Title
	}
	return line.Mode
}

// key is a key pressed that nothing in the window took: a tab's keys
// (Alt with a digit, Ctrl+Alt with one) show it, Ctrl+Tab and
// Ctrl+Shift+Tab the next and the previous; Ctrl+C copies the value,
// Ctrl+V types the clipboard's text; Ctrl+Z is Undo, Ctrl+Shift+Z and
// Ctrl+Y Redo (a text field with the focus takes them first, for its own
// text); the rest are the tab's keypad's, as calcapi.Key.Keys writes them.
// The tape and Advanced have no key, only their boxes (the owner,
// 2026-11-13).
func (thisRef *view) key(e widget.KeyEvent) bool {
	for _, mode := range thisRef.modes {
		if slices.ContainsFunc(mode.Keys, e.Matches) {
			thisRef.switchTo(mode.ID)
			return true
		}
	}
	switch {
	case e.Matches("ctrl+tab"):
		thisRef.step(+1)
	case e.Matches("ctrl+shift+tab"):
		thisRef.step(-1)
	case e.Matches("ctrl+c"):
		platform.ClipboardSet(strings.ReplaceAll(thisRef.state.Display, "−", "-"))
		widgets.ShowToast(thisRef.screen, "Copied "+thisRef.state.Display, widgets.ToastInfo, 2*time.Second)
	case e.Matches("ctrl+v"):
		text := platform.ClipboardGet()
		thisRef.call(func(ctx context.Context) error { _, err := thisRef.calculator.Type(ctx, text); return err })
	case e.Matches("ctrl+z"):
		thisRef.undoLast()
	case e.Matches("ctrl+shift+z"), e.Matches("ctrl+y"):
		thisRef.redoLast()
	default:
		return thisRef.pressBound(e.Matches)
	}
	return true
}

// undoLast and redoLast ask the daemon to take back the last change and
// to make it again.
func (thisRef *view) undoLast() {
	thisRef.call(func(ctx context.Context) error { _, err := thisRef.calculator.Undo(ctx); return err })
}

func (thisRef *view) redoLast() {
	thisRef.call(func(ctx context.Context) error { _, err := thisRef.calculator.Redo(ctx); return err })
}

// typed is a character typed that nothing in the window took.
func (thisRef *view) typed(r rune) bool {
	return thisRef.pressBound(func(binding string) bool { return widget.TextMatches(r, binding) })
}

// pressBound presses the tab's key one of whose bindings matches; false
// for none.
func (thisRef *view) pressBound(matches func(binding string) bool) bool {
	for _, row := range thisRef.mode.Keypad.Rows {
		for _, key := range row {
			if slices.ContainsFunc(key.Keys, matches) {
				thisRef.press(key.ID)
				return true
			}
		}
	}
	return false
}

// selectTab shows tab index as selected, without telling OnSelect: the
// daemon chose it.
func (thisRef *view) selectTab(index int) {
	if index >= 0 && index != thisRef.tabs.Selected {
		thisRef.tabs.Selected = index
		thisRef.tabs.Invalidate()
	}
}
