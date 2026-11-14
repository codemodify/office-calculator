package engine

import (
	"strconv"

	"github.com/codemodify/office-calculator/calcapi"
)

// maxTape is how many lines the tape keeps; the oldest go first.
const maxTape = 500

// Calculator is the calculator a person works with: its tabs (Simple,
// Office, TAX, Currency, Science, Math, Programmer, Financial, Date &
// units), the one shown, and what they share (the memory, the tape, the
// grand total, the settings). It starts basic, Simple its only tab shown,
// until Settings.Advanced shows them all. It is not safe for use from
// several goroutines: the daemon serialises.
type Calculator struct {
	core    *Core
	tabs    []Tab
	byID    map[string]Tab
	current string
	// arrived is the value the tab shown showed when it was shown: a
	// value carries to the next tab only once the person changed it.
	arrived   Number
	arrivedOK bool
	// history is Undo's and Redo's (undo.go).
	history history
}

// tabMakers make the tabs, in their order.
var tabMakers = []func(*Core) Tab{
	newSimple, newOffice, newTax, newCurrency, newScience, newMath, newProgrammer, newFinancial, newDates,
}

// New is a calculator with nothing typed, basic: showing Simple, its only
// tab shown.
func New() *Calculator {
	c := &Calculator{core: newCore(), byID: map[string]Tab{}, current: calcapi.ModeSimple}
	for _, make := range tabMakers {
		tab := make(c.core)
		c.tabs = append(c.tabs, tab)
		c.byID[tab.Info().ID] = tab
	}
	return c
}

func (thisRef *Calculator) tab() Tab { return thisRef.byID[thisRef.current] }

// Modes are the tabs, in their order, each with its keys: Alt with its
// number, and Ctrl+Alt with it for the browsers that keep Alt with a
// digit.
func (thisRef *Calculator) Modes() []calcapi.Mode {
	var modes []calcapi.Mode
	for index, tab := range thisRef.tabs {
		mode := tab.Info()
		if index < 9 {
			digit := strconv.Itoa(index + 1)
			mode.Keys = []string{"Alt+" + digit, "Ctrl+Alt+" + digit}
		}
		modes = append(modes, mode)
	}
	return modes
}

// Mode is the tab shown.
func (thisRef *Calculator) Mode() string { return thisRef.current }

// Shown are the IDs of the tabs shown, in their order: Simple alone until
// Settings.Advanced shows every tab.
func (thisRef *Calculator) Shown() []string {
	if !thisRef.core.settings.Advanced {
		return []string{calcapi.ModeSimple}
	}
	ids := make([]string, 0, len(thisRef.tabs))
	for _, tab := range thisRef.tabs {
		ids = append(ids, tab.Info().ID)
	}
	return ids
}

// shown says whether the tab id is shown now.
func (thisRef *Calculator) shown(id string) bool {
	_, ok := thisRef.byID[id]
	return ok && (thisRef.core.settings.Advanced || id == calcapi.ModeSimple)
}

// SetMode shows another tab; a finished value (a result, a total) goes
// with it, what is being typed stays in its tab for when it is shown
// again. False for a tab that is not, or is not shown now (Shown). A step
// of the history.
func (thisRef *Calculator) SetMode(id string) bool {
	shown := false
	thisRef.do("", func() { shown = thisRef.setMode(id) })
	return shown
}

func (thisRef *Calculator) setMode(id string) bool {
	if !thisRef.shown(id) {
		return false
	}
	next := thisRef.byID[id]
	if id == thisRef.current {
		return true
	}
	if value, finished, ok := thisRef.tab().Value(); ok && finished && !thisRef.unchanged(value) {
		next.Take(value)
	}
	thisRef.current = id
	thisRef.arrived, _, thisRef.arrivedOK = next.Value()
	return true
}

// unchanged says whether value is what the tab showed when it was shown:
// a form's answer to its defaults (0 days from today to today), which is
// not carried.
func (thisRef *Calculator) unchanged(value Number) bool {
	if !thisRef.arrivedOK || value.Exact() != thisRef.arrived.Exact() {
		return false
	}
	if value.Exact() {
		return value.Rat().Cmp(thisRef.arrived.Rat()) == 0
	}
	return value.Float64() == thisRef.arrived.Float64()
}

// Press presses a key of the tab shown, or of every tab's (the memory, GT,
// the decimals, the rounding, the angles). A key that does nothing where
// it is pressed is ignored. A step of the history; the digits of a number
// typed one after another are one.
func (thisRef *Calculator) Press(key string) {
	group := ""
	if entryKey(key) {
		group = "entry:" + thisRef.current
	}
	thisRef.do(group, func() { thisRef.press(key) })
}

func (thisRef *Calculator) press(key string) {
	tab := thisRef.tab()
	if tab.Press(key) {
		return
	}
	core := thisRef.core
	switch key {
	case calcapi.KeyMemClear:
		core.memory = nil
	case calcapi.KeyMemRecall:
		if core.memory != nil {
			tab.Take(*core.memory)
		}
	case calcapi.KeyMemAdd, calcapi.KeyMemSub:
		value, _, ok := tab.Value()
		if !ok {
			return
		}
		memory := Int(0)
		if core.memory != nil {
			memory = *core.memory
		}
		var err error
		if key == calcapi.KeyMemSub {
			memory, err = Sub(memory, value)
		} else {
			memory, err = Add(memory, value)
		}
		if err == nil {
			core.memory = &memory
			// the entry is done, as on a desk calculator: the next digit starts anew
			tab.Take(value)
		}
	case calcapi.KeyGrandTotal:
		tab.Take(core.grandTotal)
	case calcapi.KeyPlaces:
		core.settings.Places = nextPlaces(core.settings.Places)
	case calcapi.KeyRounding:
		core.settings.Rounding = nextRounding(core.settings.Rounding)
	case calcapi.KeyAngle:
		core.settings.Degrees = !core.settings.Degrees
	}
}

// Type types text into the tab shown, as pasted; false where it holds what
// the tab does not take. A step of the history, the whole text one.
func (thisRef *Calculator) Type(text string) bool {
	typed := false
	thisRef.do("", func() { typed = thisRef.tab().Type(text) })
	return typed
}

// SetField sets a field of the tab shown's panel. A step of the history;
// one field set again and again (as it is typed) is one.
func (thisRef *Calculator) SetField(id, value string) error {
	var err error
	thisRef.do("field:"+thisRef.current+":"+id, func() { err = thisRef.tab().SetField(id, value) })
	return err
}

// Act runs an action of the tab shown's panel. A step of the history.
func (thisRef *Calculator) Act(id string, index int) error {
	var err error
	thisRef.do("", func() { err = thisRef.tab().Act(id, index) })
	return err
}

// SetRates gives Currency the rates the daemon fetched: each currency's
// units to the euro (the ECB's reference rates), of the date given.
func (thisRef *Calculator) SetRates(date, source string, rates map[string]string) {
	if taker, ok := thisRef.byID[calcapi.ModeCurrency].(interface {
		SetRates(date, source string, rates map[string]string)
	}); ok {
		taker.SetRates(date, source, rates)
		thisRef.history.was = "" // no step: the rates come from outside
	}
}

// Recall puts a tape line's result into what is typed in the tab shown.
// A step of the history.
func (thisRef *Calculator) Recall(index int) bool {
	if index < 0 || index >= len(thisRef.core.tape) {
		return false
	}
	thisRef.do("", func() { thisRef.tab().Take(thisRef.core.tape[index].value) })
	return true
}

// ClearTape forgets the tape, and the grand total with it. A step of the
// history: Undo brings them back.
func (thisRef *Calculator) ClearTape() {
	thisRef.do("", func() { thisRef.core.tape, thisRef.core.grandTotal = nil, Int(0) })
}

// SetSettings changes the settings. Advanced turned off shows Simple, as
// SetMode would (each tab's work kept for when it is shown again). A step
// of the history, but for "Show tape" alone (a view).
func (thisRef *Calculator) SetSettings(settings calcapi.Settings) {
	thisRef.do("", func() {
		thisRef.core.setSettings(settings)
		if !thisRef.shown(thisRef.current) {
			thisRef.setMode(calcapi.ModeSimple)
		}
	})
}

// Settings are the settings in force.
func (thisRef *Calculator) Settings() calcapi.Settings { return thisRef.core.settings }

// State is the calculator for its renderers: the tab shown, and what every
// tab shares.
func (thisRef *Calculator) State() calcapi.State {
	core := thisRef.core
	state := calcapi.State{
		Mode:       thisRef.current,
		Modes:      thisRef.Shown(),
		Display:    "0",
		Indicators: core.indicators(),
		GrandTotal: core.Format(core.grandTotal),
		CanUndo:    thisRef.CanUndo(),
		CanRedo:    thisRef.CanRedo(),
		Tape:       make([]calcapi.Entry, 0, len(core.tape)),
		Settings:   core.settings,
	}
	if core.memory != nil {
		state.Memory = core.Format(*core.memory)
	}
	for _, line := range core.tape {
		state.Tape = append(state.Tape, calcapi.Entry{
			Mode: line.mode, Expression: line.expression, Result: core.Format(line.value), Mark: line.mark,
			Items: line.items, Recallable: true, At: line.at,
		})
	}
	thisRef.tab().Fill(&state)
	return state
}

// EvaluateText works out an expression on its own with the calculator's
// settings.
func (thisRef *Calculator) EvaluateText(expression string) calcapi.Result {
	value, err := Evaluate(expression, Options{Degrees: thisRef.core.settings.Degrees})
	if err != nil {
		return calcapi.Result{Error: err.Error()}
	}
	return calcapi.Result{Value: thisRef.core.Format(value), Exact: value.Exact() && terminates(value.rat)}
}
