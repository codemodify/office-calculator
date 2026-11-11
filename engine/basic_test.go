package engine

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/codemodify/office-calculator/calcapi"
)

// newAdvanced is a new calculator with every tab shown.
func newAdvanced() *Calculator {
	c := New()
	setAdvanced(c, true)
	return c
}

func setAdvanced(c *Calculator, on bool) {
	settings := c.Settings()
	settings.Advanced = on
	c.SetSettings(settings)
}

var allTabs = []string{
	calcapi.ModeSimple, calcapi.ModeOffice, calcapi.ModeTax, calcapi.ModeCurrency, calcapi.ModeScience,
	calcapi.ModeMath, calcapi.ModeProgrammer, calcapi.ModeFinancial, calcapi.ModeDates,
}

func TestStartsBasic(t *testing.T) {
	c := New()
	state := c.State()
	if c.Settings().Advanced || state.Settings.Advanced {
		t.Fatal("a new calculator is advanced")
	}
	if state.Mode != calcapi.ModeSimple || !slices.Equal(state.Modes, []string{calcapi.ModeSimple}) {
		t.Fatalf("a new calculator shows %s of %v", state.Mode, state.Modes)
	}
	// every tab is described, so a renderer switches without asking
	if len(c.Modes()) != 9 {
		t.Fatalf("Modes: %d", len(c.Modes()))
	}
	// the tabs not shown are refused, Simple is not
	for _, id := range allTabs[1:] {
		if c.SetMode(id) {
			t.Errorf("%s shown while basic", id)
		}
	}
	if c.Mode() != calcapi.ModeSimple || !c.SetMode(calcapi.ModeSimple) || c.SetMode("nonsense") {
		t.Fatalf("SetMode while basic: %s", c.Mode())
	}
	// the settings' other keys leave it basic
	c.Press(calcapi.KeyPlaces)
	if c.Settings().Advanced {
		t.Fatal("the decimal selector turned advanced on")
	}
}

func TestAdvancedAndBack(t *testing.T) {
	c := New()
	setAdvanced(c, true)
	if state := c.State(); !slices.Equal(state.Modes, allTabs) || state.Mode != calcapi.ModeSimple || !state.Settings.Advanced {
		t.Fatalf("advanced: %s of %v", state.Mode, state.Modes)
	}
	// work in Office and in Math, then go basic from Math
	if !c.SetMode(calcapi.ModeOffice) {
		t.Fatal("Office refused while advanced")
	}
	press(c, "1", "0", "+", "2", "0", "+")
	c.SetMode(calcapi.ModeMath)
	press(c, "clear", "7", "+", "1")
	setAdvanced(c, false)
	state := c.State()
	if state.Mode != calcapi.ModeSimple || !slices.Equal(state.Modes, []string{calcapi.ModeSimple}) {
		t.Fatalf("back to basic: %s of %v", state.Mode, state.Modes)
	}
	if c.SetMode(calcapi.ModeMath) {
		t.Fatal("Math shown after going basic")
	}
	// each tab's work is kept for when advanced comes back
	setAdvanced(c, true)
	if c.Mode() != calcapi.ModeSimple {
		t.Fatalf("advanced again shows %s", c.Mode())
	}
	c.SetMode(calcapi.ModeMath)
	if state := c.State(); state.Expression != "7 + 1" {
		t.Fatalf("Math's expression: %+v", state)
	}
	c.SetMode(calcapi.ModeOffice)
	if state := c.State(); state.Readouts[0].Value != "30" || state.Readouts[1].Value != "2" {
		t.Fatalf("Office's running total: %+v", state.Readouts)
	}
}

func TestAdvancedIsNotKept(t *testing.T) {
	c := New()
	setAdvanced(c, true)
	c.SetMode(calcapi.ModeOffice)
	press(c, "1", "0", "+")
	saved := c.Save()
	if saved.Settings.Advanced {
		t.Fatal("Save keeps Advanced")
	}
	data, _ := json.Marshal(saved)
	if strings.Contains(string(data), "advanced") {
		t.Fatalf("the file has advanced: %s", data)
	}
	// a restart: basic, Simple shown, Office's work kept
	again := New()
	again.Restore(saved)
	if state := again.State(); state.Settings.Advanced || state.Mode != calcapi.ModeSimple || len(state.Modes) != 1 {
		t.Fatalf("after a restart: %s of %v, %+v", state.Mode, state.Modes, state.Settings)
	}
	setAdvanced(again, true)
	again.SetMode(calcapi.ModeOffice)
	if state := again.State(); state.Readouts[0].Value != "10" {
		t.Fatalf("Office's running total after a restart: %+v", state.Readouts)
	}
	// a file that says advanced (written by hand, or by another build) starts basic too
	var old Saved
	if err := json.Unmarshal([]byte(`{"version":2,"mode":"programmer","settings":{"places":-1,"rounding":"5/4","grouping":true,"taxRate":"20","tape":true,"advanced":true}}`), &old); err != nil {
		t.Fatal(err)
	}
	if !old.Settings.Advanced {
		t.Fatal("the file did not read advanced")
	}
	fromOld := New()
	fromOld.Restore(old)
	if state := fromOld.State(); state.Settings.Advanced || state.Mode != calcapi.ModeSimple || len(state.Modes) != 1 || !state.Settings.Tape {
		t.Fatalf("a file with advanced: %s of %v, %+v", state.Mode, state.Modes, state.Settings)
	}
}
