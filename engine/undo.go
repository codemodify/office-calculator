package engine

import (
	"encoding/json"
	"maps"
	"slices"

	"github.com/codemodify/office-calculator/calcapi"
)

// maxUndo is how many steps Undo reaches back.
const maxUndo = 100

// history is the calculator's undo and redo: each step is the whole
// calculator as it was before a change (every tab's work, what is typed in
// it included, the tab shown, the memory, the tape and GT, the settings),
// taken back whole.
//
// What is not a step: "Show tape" (Settings.Tape, a view), the rates the
// daemon fetched (Currency's, from outside: never taken back) and a change
// that changes nothing (a key that does nothing where it is pressed).
// Digits typed one after another in a tab are one step, the entry, and so
// are the keystrokes of one field filled in: Undo takes back the number,
// not its last digit (Backspace does that).
//
// The history is not kept between runs (goframework has no undo module:
// ledger R214; this is the smallest one the calculator needs).
type history struct {
	past, future []func() // the calculator as it was, newest last
	// group is the entry or field the newest step is still taking ("" for
	// none): a digit typed after a digit joins its step.
	group string
	// was is the calculator's fingerprint after the last change, "" when
	// not known (after Restore, SetRates).
	was string
}

// do makes a change as a step of the history; group names an entry the
// step may go on taking ("" for a step of its own).
func (thisRef *Calculator) do(group string, change func()) {
	h := &thisRef.history
	before := thisRef.snapshot()
	was := h.was
	if was == "" {
		was = thisRef.fingerprint()
	}
	change()
	now := thisRef.fingerprint()
	h.was = now
	if now == was {
		return
	}
	h.future = nil
	if group != "" && group == h.group && len(h.past) > 0 {
		return // the entry goes on: its step is the one before its first digit
	}
	h.group = group
	h.past = append(h.past, before)
	if len(h.past) > maxUndo {
		h.past = slices.Delete(h.past, 0, len(h.past)-maxUndo)
	}
}

// CanUndo says Undo has a step to take back; CanRedo that Redo has one to
// make again.
func (thisRef *Calculator) CanUndo() bool { return len(thisRef.history.past) > 0 }
func (thisRef *Calculator) CanRedo() bool { return len(thisRef.history.future) > 0 }

// Undo takes back the last step: the calculator as it was before it, "Show
// tape" and the rates fetched as they are. False when there is none.
func (thisRef *Calculator) Undo() bool {
	return thisRef.travel(&thisRef.history.past, &thisRef.history.future)
}

// Redo makes again the step Undo took back. False when there is none: a
// change after an Undo forgets what Redo would have made again.
func (thisRef *Calculator) Redo() bool {
	return thisRef.travel(&thisRef.history.future, &thisRef.history.past)
}

func (thisRef *Calculator) travel(from, to *[]func()) bool {
	h := &thisRef.history
	if len(*from) == 0 {
		return false
	}
	restore := (*from)[len(*from)-1]
	*from = (*from)[:len(*from)-1]
	*to = append(*to, thisRef.snapshot())
	restore()
	h.group, h.was = "", ""
	return true
}

// forget drops the history: what is restored from a file starts anew.
func (thisRef *Calculator) forget() { thisRef.history = history{} }

// snapshot is the calculator as it is now, to be taken back by calling
// what it returns.
func (thisRef *Calculator) snapshot() func() {
	core := thisRef.core.snapshot()
	tabs := make([]func(), len(thisRef.tabs))
	for index, tab := range thisRef.tabs {
		tabs[index] = tab.snapshot()
	}
	current, arrived, arrivedOK := thisRef.current, thisRef.arrived, thisRef.arrivedOK
	return func() {
		core()
		for _, restore := range tabs {
			restore()
		}
		thisRef.current, thisRef.arrived, thisRef.arrivedOK = current, arrived, arrivedOK
	}
}

// fingerprint tells two calculators apart as a renderer and the saved file
// would: State (but the notice, the clients, "Show tape" and the
// history's own CanUndo and CanRedo) and Save.
// Currency's Fill uses up a notice shown once; it is put back. (Not the
// whole snapshot: a snapshot that kept too little would then hide itself
// from TestUndoWalksBackEveryTab.)
func (thisRef *Calculator) fingerprint() string {
	if currency, ok := thisRef.byID[calcapi.ModeCurrency].(*Currency); ok {
		notice, told := currency.notice, currency.toldNoRates
		defer func() { currency.notice, currency.toldNoRates = notice, told }()
	}
	state := thisRef.State()
	state.Notice, state.Clients, state.Settings.Tape = "", 0, false
	state.CanUndo, state.CanRedo = false, false // the history's, not the calculator's
	saved := thisRef.Save()
	saved.Settings.Tape = false
	data, _ := json.Marshal(struct {
		State calcapi.State
		Saved Saved
	}{state, saved})
	return string(data)
}

// entryKey says whether key types a number's digits: a step's entry.
func entryKey(key string) bool {
	switch key {
	case calcapi.KeyPoint, calcapi.KeyDoubleZero, calcapi.KeyTripleZero,
		calcapi.KeyHexA, calcapi.KeyHexB, calcapi.KeyHexC, calcapi.KeyHexD, calcapi.KeyHexE, calcapi.KeyHexF:
		return true
	}
	return isDigit(key)
}

// The snapshots' helpers: Numbers and big.Ints are never changed in place,
// so a copy of the pointer's value is the value kept.

func copyNumber(n *Number) *Number {
	if n == nil {
		return nil
	}
	value := *n
	return &value
}

func (thisRef *Core) snapshot() func() {
	memory, tape, grandTotal, settings := copyNumber(thisRef.memory), slices.Clone(thisRef.tape), thisRef.grandTotal, thisRef.settings
	return func() {
		tapeShown := thisRef.settings.Tape // a view, not a step
		thisRef.memory, thisRef.tape, thisRef.grandTotal, thisRef.settings = copyNumber(memory), slices.Clone(tape), grandTotal, settings
		thisRef.settings.Tape = tapeShown
	}
}

func (thisRef *Expression) snapshot() func() {
	tokens := slices.Clone(thisRef.tokens)
	for index := range tokens {
		tokens[index].value = copyNumber(tokens[index].value)
	}
	evaluated, worked, err, show := thisRef.evaluated, thisRef.worked, thisRef.err, thisRef.show
	var panel, extra func()
	if thisRef.panel != nil {
		panel = thisRef.panel.snapshot()
	}
	if thisRef.memo != nil {
		extra = thisRef.memo()
	}
	return func() {
		thisRef.tokens = slices.Clone(tokens)
		thisRef.evaluated, thisRef.worked, thisRef.err, thisRef.show = evaluated, worked, err, show
		if panel != nil {
			panel()
		}
		if extra != nil {
			extra()
		}
	}
}

func (thisRef *mathView) snapshot() func() {
	as := thisRef.as
	return func() { thisRef.as = as }
}

func (thisRef *solver) snapshot() func() {
	equation, values := thisRef.equation, maps.Clone(thisRef.values)
	return func() { thisRef.equation, thisRef.values = equation, maps.Clone(values) }
}

func (thisRef *Office) snapshot() func() {
	was := *thisRef
	was.entryValue, was.cost, was.sell, was.margin = copyNumber(was.entryValue), copyNumber(was.cost), copyNumber(was.sell), copyNumber(was.margin)
	return func() {
		*thisRef = was
		thisRef.entryValue, thisRef.cost, thisRef.sell, thisRef.margin = copyNumber(was.entryValue), copyNumber(was.cost), copyNumber(was.sell), copyNumber(was.margin)
	}
}

func (thisRef *Tax) snapshot() func() {
	was := *thisRef
	was.rates, was.lines, was.problems = slices.Clone(was.rates), slices.Clone(was.lines), maps.Clone(was.problems)
	return func() {
		*thisRef = was
		thisRef.rates, thisRef.lines, thisRef.problems = slices.Clone(was.rates), slices.Clone(was.lines), maps.Clone(was.problems)
	}
}

// Currency's snapshot leaves out the rates fetched: they come from
// outside, and an Undo never brings back older ones.
func (thisRef *Currency) snapshot() func() {
	was := *thisRef
	was.manual = maps.Clone(was.manual)
	return func() {
		date, source, fetched := thisRef.date, thisRef.source, thisRef.fetched
		*thisRef = was
		thisRef.manual = maps.Clone(was.manual)
		thisRef.date, thisRef.source, thisRef.fetched = date, source, fetched
	}
}

func (thisRef *Programmer) snapshot() func() {
	was := *thisRef
	was.tokens = slices.Clone(was.tokens)
	return func() {
		*thisRef = was
		thisRef.tokens = slices.Clone(was.tokens)
	}
}

func (thisRef *Financial) snapshot() func() {
	was := *thisRef
	was.values, was.exact = maps.Clone(was.values), maps.Clone(was.exact)
	return func() {
		*thisRef = was
		thisRef.values, thisRef.exact = maps.Clone(was.values), maps.Clone(was.exact)
	}
}

func (thisRef *Dates) snapshot() func() {
	was := *thisRef
	was.values = maps.Clone(was.values)
	return func() {
		*thisRef = was
		thisRef.values = maps.Clone(was.values)
	}
}

func (thisRef *pending) snapshot() func() { return func() {} }
