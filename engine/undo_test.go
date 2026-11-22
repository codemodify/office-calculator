package engine

import (
	"math/rand/v2"
	"strconv"
	"testing"

	"github.com/codemodify/office-calculator/calcapi"
)

func TestUndoEntriesAndOperations(t *testing.T) {
	c := simple()
	if c.CanUndo() || c.CanRedo() || c.Undo() || c.Redo() {
		t.Fatal("a new calculator has nothing to undo or redo")
	}
	press(c, "1", "2", ".", "5")
	press(c, calcapi.KeyAdd)
	state := press(c, "3", calcapi.KeyEquals)
	if state.Display != "15.5" || !state.CanUndo || state.CanRedo {
		t.Fatalf("12.5 + 3 =: %q, can undo %v, redo %v", state.Display, state.CanUndo, state.CanRedo)
	}
	// = then 3 then + then the entry 12.5, each one step
	for _, want := range []string{"12.5 + 3", "12.5 +", "12.5", ""} {
		if !c.Undo() {
			t.Fatalf("undo to %q: nothing to undo", want)
		}
		if got := c.State().Expression; got != want {
			t.Fatalf("undo: expression %q, want %q", got, want)
		}
	}
	if c.CanUndo() || c.Undo() {
		t.Fatal("undid past the start")
	}
	for range 4 {
		c.Redo()
	}
	if state := c.State(); state.Display != "15.5" || state.CanRedo || !state.CanUndo {
		t.Fatalf("redone: %q, can redo %v", state.Display, state.CanRedo)
	}
}

func TestUndoForgetsRedoOnAChange(t *testing.T) {
	c := simple()
	press(c, "1", calcapi.KeyAdd, "2")
	c.Undo()
	if !c.CanRedo() {
		t.Fatal("nothing to redo after an undo")
	}
	press(c, "5")
	if c.CanRedo() {
		t.Fatal("a change after an undo kept what redo would make again")
	}
	if got := c.State().Expression; got != "1 + 5" {
		t.Fatalf("expression %q", got)
	}
}

func TestUndoSkipsWhatChangesNothing(t *testing.T) {
	c := simple()
	press(c, "7")
	press(c, calcapi.KeyClose) // nothing open: ignored
	c.Undo()
	if got := c.State().Display; got != "0" {
		t.Fatalf("one undo after 7 and an ignored ): display %q, want 0", got)
	}
}

func TestUndoMemoryTapeAndClear(t *testing.T) {
	c := simple()
	press(c, "4", calcapi.KeyEquals, calcapi.KeyMemAdd)
	if c.State().Memory == "" {
		t.Fatal("M+ kept nothing")
	}
	c.Undo()
	if state := c.State(); state.Memory != "" || len(state.Tape) != 1 {
		t.Fatalf("M+ undone: memory %q, tape %d lines", state.Memory, len(state.Tape))
	}
	c.ClearTape()
	if state := c.State(); len(state.Tape) != 0 || state.GrandTotal != "0" {
		t.Fatal("tape not cleared")
	}
	c.Undo()
	if state := c.State(); len(state.Tape) != 1 || state.GrandTotal != "4" {
		t.Fatalf("clear tape undone: %d lines, GT %q", len(state.Tape), state.GrandTotal)
	}
	press(c, calcapi.KeyClear)
	c.Recall(0)
	c.Undo()
	if got := c.State().Display; got != "0" {
		t.Fatalf("recall undone: display %q", got)
	}
}

func TestUndoTabsAndSettings(t *testing.T) {
	c := simple()
	setAdvanced(c, true)
	c.SetMode(calcapi.ModeScience)
	press(c, calcapi.KeyAngle)
	settings := c.Settings()
	settings.Tape = true // a view: no step
	c.SetSettings(settings)
	if !c.Settings().Tape || c.Settings().Degrees == DefaultSettings().Degrees {
		t.Fatal("settings not set")
	}
	c.Undo() // the angle key
	if c.Settings().Degrees != DefaultSettings().Degrees || !c.Settings().Tape {
		t.Fatalf("angle undone: %+v (Show tape must stay)", c.Settings())
	}
	c.Undo() // the tab
	if c.Mode() != calcapi.ModeSimple {
		t.Fatalf("tab undone: %q", c.Mode())
	}
	c.Undo() // Advanced
	if state := c.State(); state.Settings.Advanced || len(state.Modes) != 1 || !state.Settings.Tape {
		t.Fatalf("advanced undone: %+v", state.Settings)
	}
	if c.CanUndo() {
		t.Fatal("more steps than were made")
	}
}

func TestUndoFieldIsOneStep(t *testing.T) {
	c := newAdvanced()
	c.SetMode(calcapi.ModeTax)
	before := c.State()
	for _, typed := range []string{"1", "12", "120"} {
		if err := c.SetField("amount", typed); err != nil {
			t.Fatal(err)
		}
	}
	c.Undo()
	if got, want := fieldValue(c.State(), "amount"), fieldValue(before, "amount"); got != want {
		t.Fatalf("the field's keystrokes undone: %q, want %q", got, want)
	}
}

func TestUndoKeepsTheFetchedRates(t *testing.T) {
	c := newAdvanced()
	c.SetMode(calcapi.ModeCurrency)
	c.SetField("amount", "10")
	c.SetRates("2026-11-02", "ECB", map[string]string{"USD": "1.25"})
	c.Undo() // the amount
	saved := c.Save()
	tab := c.byID[calcapi.ModeCurrency].(*Currency)
	if tab.date != "2026-11-02" || len(tab.fetched) == 0 || saved.Mode != calcapi.ModeCurrency {
		t.Fatal("an undo took back the rates fetched")
	}
}

func TestUndoRatesSetByHand(t *testing.T) {
	c := newAdvanced()
	c.SetMode(calcapi.ModeCurrency)
	c.SetField("manual-currency", "USD")
	c.SetField("manual-rate", "1.25")
	if err := c.Act("set-rate", 0); err != nil {
		t.Fatal(err)
	}
	tab := c.byID[calcapi.ModeCurrency].(*Currency)
	if len(tab.manual) != 1 {
		t.Fatal("no rate set by hand")
	}
	c.Undo()
	if len(tab.manual) != 0 || tab.manualRate != "1.25" {
		t.Fatalf("set rate undone: %d rates, the rate field %q", len(tab.manual), tab.manualRate)
	}
	c.Redo()
	c.Act("remove", 0)
	c.Undo()
	if len(tab.manual) != 1 {
		t.Fatal("removed rate not brought back")
	}
}

func TestUndoIsBounded(t *testing.T) {
	c := simple()
	for range maxUndo + 20 {
		press(c, calcapi.KeyAdd, "1") // + and the entry: two steps
	}
	steps := 0
	for c.Undo() {
		steps++
	}
	if steps != maxUndo {
		t.Fatalf("%d steps undone, want %d", steps, maxUndo)
	}
}

func TestRestoreForgetsTheHistory(t *testing.T) {
	c := simple()
	press(c, "1", calcapi.KeyEquals)
	c.Restore(c.Save())
	if c.CanUndo() {
		t.Fatal("history kept across Restore")
	}
}

func fieldValue(state calcapi.State, id string) string {
	if state.Panel == nil {
		return ""
	}
	for _, section := range state.Panel.Sections {
		for _, field := range section.Fields {
			if field.ID == id {
				return field.Value
			}
		}
	}
	return ""
}

// TestUndoWalksBackEveryTab makes random changes in every tab (keys, text,
// fields, actions, tabs, settings, the memory, the tape) and checks that
// each Undo gives back the calculator exactly as it was at that step, and
// each Redo as it was after it, as a renderer and the saved file see it.
func TestUndoWalksBackEveryTab(t *testing.T) {
	for seed := range uint64(60) {
		random := rand.New(rand.NewPCG(seed, 7))
		c := newAdvanced()
		c.forget()
		modes := c.Modes()
		states := []string{c.fingerprint()} // the calculator at each step, the newest last
		// the history tells a step joined to the one before (an entry going
		// on) through Join, which keeps the step before as nil would
		joined := false
		c.history.steps.Join = func(before, _ func()) func() { joined = true; return before }
		for range 90 {
			joined = false
			was := c.fingerprint()
			randomChange(c, modes, random)
			now := c.fingerprint()
			if now == was || joined {
				states[len(states)-1] = now // nothing changed, or the entry went on
			} else {
				states = append(states, now)
			}
		}
		top := len(states) - 1
		for at := top - 1; at >= 0; at-- {
			if !c.Undo() {
				t.Fatalf("seed %d: no undo at step %d", seed, at)
			}
			if c.fingerprint() != states[at] {
				t.Fatalf("seed %d: undo to step %d differs:\n got %s\nwant %s", seed, at, c.fingerprint(), states[at])
			}
		}
		for at := 1; at <= top; at++ {
			if !c.Redo() || c.fingerprint() != states[at] {
				t.Fatalf("seed %d: redo to step %d differs", seed, at)
			}
		}
	}
}

func randomChange(c *Calculator, modes []calcapi.Mode, random *rand.Rand) {
	state := c.State()
	switch pick := random.IntN(22); {
	case pick >= 20:
		c.SetMode(state.Modes[random.IntN(len(state.Modes))])
	case pick < 11: // a key of the tab's keypad
		for _, mode := range modes {
			if mode.ID != c.Mode() {
				continue
			}
			var keys []string
			for _, row := range mode.Keypad.Rows {
				for _, key := range row {
					keys = append(keys, key.ID)
				}
			}
			if len(keys) > 0 {
				c.Press(keys[random.IntN(len(keys))])
			}
		}
	case pick == 11:
		c.SetMode(state.Modes[random.IntN(len(state.Modes))])
	case pick == 12:
		settings := c.Settings()
		switch random.IntN(4) {
		case 0:
			settings.Advanced = random.IntN(3) != 0
		case 1:
			settings.Places = random.IntN(5) - 1
		case 2:
			settings.Grouping = !settings.Grouping
		case 3:
			settings.Tape = !settings.Tape
		}
		c.SetSettings(settings)
	case pick == 13:
		c.Type([]string{"12*(3+4)=", "1/3", "2^10", "7%"}[random.IntN(4)])
	case pick == 14 && len(state.Tape) > 0:
		c.Recall(random.IntN(len(state.Tape)))
	case pick == 15:
		c.Press([]string{calcapi.KeyMemAdd, calcapi.KeyMemSub, calcapi.KeyMemRecall, calcapi.KeyMemClear, calcapi.KeyGrandTotal}[random.IntN(5)])
	case pick == 16 && random.IntN(4) == 0:
		c.ClearTape()
	case pick >= 17 && state.Panel != nil: // a field or an action of the tab's form
		var fields []calcapi.Field
		var actions []string
		for _, section := range state.Panel.Sections {
			fields = append(fields, section.Fields...)
			for _, action := range section.Actions {
				actions = append(actions, action.ID)
			}
		}
		if pick == 19 && len(actions) > 0 {
			action := actions[random.IntN(len(actions))]
			if action != "update" { // Currency's: the daemon fetches
				c.Act(action, random.IntN(2))
			}
			return
		}
		if len(fields) == 0 {
			return
		}
		field := fields[random.IntN(len(fields))]
		value := strconv.Itoa(random.IntN(500))
		if len(field.Options) > 0 {
			value = field.Options[random.IntN(len(field.Options))].Value
		} else if field.Kind == calcapi.FieldDate {
			value = "2026-0" + strconv.Itoa(1+random.IntN(9)) + "-1" + strconv.Itoa(random.IntN(9))
		}
		c.SetField(field.ID, value)
	}
}
