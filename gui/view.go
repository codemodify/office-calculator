package main

import (
	"context"
	"fmt"
	"github.com/codemodify/office-calculator/internal/appicon"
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

// view is the window's widgets and what they show: in the title bar Undo,
// Redo, the toggles and Settings; the tabs across the top while advanced;
// on the left the display, the tab's keypad and its panel (beside the
// keypad, or in its place for a tab that is a form); the tape on the
// right (deskLayout).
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
	desk     *deskLayout // the display, the keypad, the panel, the tape
	keypad   *keyGrid
	panel    *panelView
	tape     *widgets.ListView
	tapeSide widget.Component
	// the title bar: Undo, Redo; the toggles; Settings
	head     *widgets.HeaderBar
	showTape *widgets.IconButton
	advanced *widgets.IconButton
	grouping *widgets.ToolButton
	undo     *widgets.IconButton
	redo     *widgets.IconButton
	settings *widgets.IconButton
	taxRate  *widgets.TextField
	taxRow   widget.Component // Office's tax rate, while advanced
	fitW     int              // the window's size fitted to the content last (refit)
	fitH     int
	fitted   string // what the content was fitted for

	themePath     string // where the theme picked is kept (themeFile)
	closeSettings func() // closes Settings' window, while open
	lines         []calcapi.Entry
	notice        string // the last state's notice, shown
	state         calcapi.State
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
	// under the keys (the owner, 2026-11-15): the look's tabs turned over,
	// their faces toward the keys above them (goframework R263)
	thisRef.tabs.Edge = widgets.TabEdgeBottom
	thisRef.tabs.OnSelect = func(index int) {
		if index >= 0 && index < len(thisRef.modes) {
			thisRef.switchTo(thisRef.modes[index].ID)
		}
	}
	thisRef.screen = newScreen()
	thisRef.keypad = newKeyGrid()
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
	thisRef.taxRate = widgets.NewTextField("20", "Tax %", nil)
	thisRef.taxRate.OnSubmit = func(text string) {
		thisRef.setting(func(settings *calcapi.Settings) { settings.TaxRate = strings.TrimSuffix(strings.TrimSpace(text), "%") })
		thisRef.window.RequestFocus(nil) // back to typing numbers
	}
	taxBox := widgets.NewWidthBox(70, thisRef.taxRate)
	taxRow := widgets.NewRow(widgets.NewLabel("Office tax %"), taxBox)
	taxRow.WithAlign(layout.AlignCenter)
	taxRow.SetVisible(false)
	thisRef.taxRow = taxRow

	thisRef.head = thisRef.titleBar()
	thisRef.desk = newDeskLayout(thisRef.tabs, thisRef.screen, thisRef.keypad, thisRef.panel.scroll, taxRow, thisRef.tapeSide)
	thisRef.desk.titleWidth = func() float32 {
		if thisRef.head.Host() == nil {
			return 0 // not in the window: under a desktop frame without one
		}
		return thisRef.head.Measure(layout.Unbounded()).X
	}
	thisRef.desk.titleChanged = func() { thisRef.refitSoon() }
	thisRef.tabs.SetVisible(false)
	thisRef.arrange(false, false, false)
	// the window's content: the keys and the characters typed that nobody
	// else took reach it, from the focus or with the keyboard on nothing
	content := widgets.NewBox(widgets.BackgroundWindow, thisRef.desk)
	content.OnKey(thisRef.key)
	content.OnText(thisRef.typed)
	return content
}

// attach puts the view in its window: the content, and the title bar as
// the window's caption (desktop-ui's own frame, the caption buttons at
// the desktop's sides; under the desktop's frame, the window's first
// row). The caption is merged under every pack, as comms-mail's: an era
// that draws its own title strip would otherwise put the toggles in a
// second row under it. The window is fitted to the content at once.
func (thisRef *view) attach() {
	content := thisRef.build()
	thisRef.window.SetTitleBar(thisRef.head)
	thisRef.window.SetCaptionStyle(style.CaptionMerged)
	// no window menu button in the title bar (as comms-mail and
	// comms-chat-lan; the owner, 2026-11-15)
	thisRef.window.App().SetHideWindowMenu(true)
	// the calculator's icon, the owner's pick (2026-11-21): Σ on slate
	thisRef.window.App().SetIcon(appicon.Images()...)
	thisRef.window.SetContent(content)
	// a theme picked, a text scale changed: the keys' size follows
	thisRef.window.App().OnLookChange(func() { thisRef.fitted = ""; thisRef.refitSoon() })
	thisRef.refit()
}

// titleBar is the window's title bar: the free space, which moves the
// window; then "show tape" and "advanced" (icons) and "1k sep" (words),
// toggles lit while on, Undo and Redo (icons), and Settings (the theme),
// at its end (the owner, 2026-11-16). None of them takes the keyboard
// from the keypad.
func (thisRef *view) titleBar() *widgets.HeaderBar {
	// Undo and Redo are the daemon's, one history for every renderer
	thisRef.undo = widgets.NewIconButton(style.IconUndo, "Undo", thisRef.undoLast)
	thisRef.undo.Tip = "Undo: take back the last change (Ctrl+Z)"
	thisRef.redo = widgets.NewIconButton(style.IconRedo, "Redo", thisRef.redoLast)
	thisRef.redo.Tip = "Redo: make again what Undo took back (Ctrl+Shift+Z, Ctrl+Y)"
	for _, button := range []*widgets.IconButton{thisRef.undo, thisRef.redo} {
		button.SetWantsFocus(false) // the keyboard stays with the keypad
		button.SetEnabled(false)
	}
	// the tape shows when asked for, in every renderer (Settings.Tape): this
	// toggle, no key (the owner, 2026-11-13)
	thisRef.showTape = iconToggle(style.IconTape, "show tape", "show tape: every sum worked out, beside the keys", func(on bool) {
		thisRef.setting(func(settings *calcapi.Settings) { settings.Tape = on })
	})
	// every tab, or Simple's alone (Settings.Advanced: this toggle, no key),
	// in every renderer, until the daemon stops
	thisRef.advanced = iconToggle(style.IconMoreFunctions, "advanced", "advanced: every tab, Office, TAX, Currency, Science, Math, Programmer, Financial, Date & units", thisRef.setAdvanced)
	thisRef.grouping = toggle("1k sep", "Thousands separators: group the digits by thousands, 1,234,567", func(on bool) {
		thisRef.setting(func(settings *calcapi.Settings) { settings.Grouping = on })
	})
	thisRef.grouping.Checked = true
	thisRef.settings = widgets.NewIconButton(style.IconSettings, "Settings", thisRef.openSettings)
	thisRef.settings.Tip = "Settings: the theme"
	thisRef.settings.SetWantsFocus(false)
	// Undo and Redo just before Settings, after the toggles (the owner,
	// 2026-11-16); the free space at the start moves the window
	end := widgets.NewRow(thisRef.showTape, thisRef.advanced, thisRef.grouping, thisRef.undo, thisRef.redo, thisRef.settings).WithGap(4).WithAlign(layout.AlignCenter)
	return widgets.NewHeaderBar(nil, nil, []widget.Component{end})
}

// toggle is a title bar's toggle in words: a tool button, drawn pressed
// while on in every pack (goframework R225), sized as the caption's
// controls in a merged caption and at least a push button's width under
// the desktop's frame (R353), said to be a toggle to a screen reader,
// leaving the keyboard where it is. A click asks the daemon; the state that
// comes back lights it (setTool).
func toggle(label, tip string, changed func(on bool)) *widgets.ToolButton {
	made := widgets.NewToolButton(label, style.IconNone, nil)
	made.Toggle, made.Tip = true, tip
	made.SetAccessibleName(label)
	made.SetWantsFocus(false)
	// a toggle tool button turns itself over before OnClick: the state
	// asked for is the one it shows now (the daemon's answer confirms it)
	made.OnClick = func() { changed(made.Checked) }
	return made
}

// iconToggle is a title bar's toggle as an icon (the owner, 2026-11-15):
// its words the accessible name (name) and the tooltip (tip), lit while on
// (R234 sizes it as the caption's buttons), leaving the keyboard where it
// is. The marks are the framework's own for them (goframework R262,
// desktop-ui 36e4df8): IconTape and IconMoreFunctions.
func iconToggle(icon style.ToolIcon, name, tip string, changed func(on bool)) *widgets.IconButton {
	made := widgets.NewIconButton(icon, name, nil)
	made.Toggle, made.Tip = true, tip
	made.SetWantsFocus(false)
	made.OnClick = func() { changed(!made.Checked) }
	return made
}

// setChecked lights a toggle, or not, as the daemon says.
func setChecked(button *widgets.Button, on bool) {
	if button.Checked != on {
		button.Checked = on
		button.Invalidate()
	}
}

// setTool lights a tool button's toggle, or not, as the daemon says.
func setTool(button *widgets.ToolButton, on bool) {
	if button.Checked != on {
		button.Checked = on
		button.Invalidate()
	}
}

// setAdvanced shows every tab, or Simple's alone, in every renderer.
func (thisRef *view) setAdvanced(on bool) {
	thisRef.setting(func(settings *calcapi.Settings) { settings.Advanced = on })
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
	grid.reset(keypad.Columns, len(keypad.Rows))
	thisRef.keys = map[string]*widgets.Button{}
	for y, row := range keypad.Rows {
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
			grid.place(button, y, x)
			thisRef.keys[key.ID] = button
		}
	}
	grid.RequestLayout()
}

// arrange says what shows round the main area (deskLayout): the keypad,
// the panel, the tape.
func (thisRef *view) arrange(keys, panel, tape bool) {
	desk := thisRef.desk
	desk.keys, desk.panelOn, desk.tapeOn = keys, panel, tape
	thisRef.keypad.SetVisible(keys)
	thisRef.panel.scroll.SetVisible(panel)
	thisRef.tapeSide.SetVisible(tape)
	desk.RequestLayout()
	desk.Invalidate()
}

// refitSoon fits the window to the content once this turn's changes are
// in.
func (thisRef *view) refitSoon() {
	thisRef.window.App().Post(thisRef.refit)
}

// refit fits the window to the content as it is now: what shows round the
// main area grows the window by what it needs and shrinks it back when it
// goes (desktop-ui's ContentFitSize), and the window's minimum is that
// size, so the main area keeps its size (the owner, 2026-11-14). A window
// the person made larger is fitted again at the next change; a maximized,
// full-screen or tiled one keeps the size the desktop gave it, and the
// content shares it (deskLayout). The window never grows past the monitor's work area
// (desktop-ui clamps the fit there, R238): on a small screen the tape
// gives up width first, then the panel, then the keys, and the keypad's
// rows share the height left. A desktop that gives less (a Wayland
// compositor may hold the size) gets a layout in what it gave.
func (thisRef *view) refit() {
	w, h, ok := thisRef.window.ContentFitSize()
	if !ok || w == thisRef.fitW && h == thisRef.fitH {
		return
	}
	state := thisRef.window.WindowState()
	free := !state.Maximized && !state.Fullscreen && state.Tiled == 0
	if free {
		// the fitted size exactly: a difference between the size the window
		// has and the last fit is not taken for the person's (a desktop
		// adds a pixel or two of its own, which then stayed)
		width, height := w, h
		// never past the screen's work area (ContentFitSize stops there
		// too, R238): the layout's own fallback takes what is short
		if aw, ah, ok := thisRef.window.WorkAreaSize(); ok {
			width, height = min(width, aw), min(height, ah)
		}
		// the minimum first where the window shrinks, so a window manager
		// holding it to the old minimum lets it go
		thisRef.window.SetMinSize(float32(w), float32(h))
		thisRef.window.SetSize(width, height)
		// and grown past the screen's edge, back on it where the desktop
		// lets a program place its window (X11, Windows, macOS)
		thisRef.window.KeepInWorkArea()
	} else {
		thisRef.window.SetMinSize(float32(w), float32(h))
	}
	thisRef.fitW, thisRef.fitH = w, h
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
	setChecked(&thisRef.showTape.Button, tape)
	setChecked(&thisRef.advanced.Button, state.Settings.Advanced)
	if thisRef.taxRow.Visible() != state.Settings.Advanced {
		thisRef.taxRow.SetVisible(state.Settings.Advanced)
		thisRef.desk.RequestLayout()
	}
	if thisRef.desk.advanced != state.Settings.Advanced {
		thisRef.desk.advanced = state.Settings.Advanced
		thisRef.desk.RequestLayout()
	}
	if built := state.Mode + "/" + strconv.FormatBool(keys) + strconv.FormatBool(panel) + strconv.FormatBool(tape); built != thisRef.built {
		thisRef.built = built
		thisRef.arrange(keys, panel, tape)
	}
	// what the window's size depends on: the window is fitted again when
	// it changes (the display's lines too: an error, a tab's readouts)
	if fitted := fmt.Sprint(thisRef.built, state.Settings.Advanced, len(state.Readouts), state.Error != "", len(state.Indicators) > 0); fitted != thisRef.fitted {
		thisRef.fitted = fitted
		// posted, once this turn's changes are in: a function posted from
		// a posted one runs in the same turn (goframework R264; it waited
		// for the next X11 event before)
		thisRef.refitSoon()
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
	setTool(thisRef.grouping, state.Settings.Grouping)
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
