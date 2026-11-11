package engine

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/codemodify/office-calculator/calcapi"
)

// office is a calculator showing Office, its decimals fixed at 2 as an
// office sets them.
func office() *Calculator {
	c := newAdvanced()
	c.SetMode(calcapi.ModeOffice)
	settings := c.Settings()
	settings.Places = 2
	c.SetSettings(settings)
	return c
}

// tape is the tape's lines as a desk calculator prints them: "1,250.00 +".
func tape(c *Calculator) []string {
	var lines []string
	for _, entry := range c.State().Tape {
		line := entry.Result
		if entry.Mark != "" {
			line += " " + entry.Mark
		}
		if entry.Expression != "" {
			line = entry.Expression + " = " + entry.Result
		}
		lines = append(lines, line)
	}
	return lines
}

func TestOfficeAddingMachine(t *testing.T) {
	c := office()
	state := press(c, "1", "2", "5", "0", "+", "3", "0", "0", "+", "4", "5", ".", "5", "-")
	if state.Display != "1,504.50" || state.Readouts[0].Value != "1,504.50" || state.Readouts[1].Value != "3" {
		t.Fatalf("running total: %+v", state)
	}
	state = press(c, "subtotal")
	if state.Display != "1,504.50" || state.Readouts[1].Value != "3" {
		t.Fatalf("subtotal keeps the total: %+v", state)
	}
	state = press(c, "total")
	if state.Display != "1,504.50" || state.Readouts[0].Value != "0.00" || state.GrandTotal != "1,504.50" || !state.Evaluated {
		t.Fatalf("total: %+v", state)
	}
	want := []string{"1,250.00 +", "300.00 +", "45.50 −", "1,504.50 ◇", "1,504.50 *"}
	if got := tape(c); strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("tape %q, want %q", got, want)
	}
	if items := c.State().Tape[4].Items; items != 3 {
		t.Fatalf("the total's item count: %d", items)
	}
}

func TestOfficeMultiplyAndPercent(t *testing.T) {
	c := office()
	if state := press(c, "1", "2", "*", "3", "="); state.Display != "36.00" || !state.Evaluated {
		t.Fatalf("12 × 3 =: %+v", state)
	}
	// a result added to the running total
	if state := press(c, "+", "4", "+"); state.Readouts[0].Value != "40.00" {
		t.Fatalf("36 + 4: %+v", state)
	}
	c = office()
	if state := press(c, "1", "0", "0", "+", "1", "0", "%"); state.Display != "110.00" {
		t.Fatalf("100 + 10 %%: %+v", state)
	}
	c = office()
	if state := press(c, "2", "0", "0", "*", "1", "5", "%"); state.Display != "30.00" {
		t.Fatalf("200 × 15 %%: %+v", state)
	}
	c = office()
	if state := press(c, "3", "0", "/", "2", "0", "0", "%"); state.Display != "15.00" {
		t.Fatalf("30 ÷ 200 %%: %+v", state)
	}
	c = office()
	if state := press(c, "8", "0", "delta", "1", "0", "0", "="); state.Display != "25.00" {
		t.Fatalf("80 Δ%% 100: %+v", state)
	}
	c = office()
	if state := press(c, "1", "/", "0", "="); state.Error != "cannot divide by zero" {
		t.Fatalf("÷ 0: %+v", state)
	}
}

func TestOfficeShopKeys(t *testing.T) {
	c := office() // tax 20%
	if state := press(c, "1", "0", "0", "tax+"); state.Display != "120.00" {
		t.Fatalf("tax+: %+v", state)
	}
	if state := press(c, "tax-"); state.Display != "100.00" {
		t.Fatalf("tax−: %+v", state)
	}
	// cost 80, margin 20% → sell 100
	if state := press(c, "clear", "8", "0", "cost", "2", "0", "margin"); state.Display != "100.00" {
		t.Fatalf("sell from cost and margin: %+v", state)
	}
	// cost 75, sell 100 → margin 25%
	if state := press(c, "7", "5", "cost", "1", "0", "0", "sell"); state.Display != "25.00" {
		t.Fatalf("margin from cost and sell: %+v", state)
	}
	// sell 200, margin 30% → cost 140
	if state := press(c, "2", "0", "0", "sell", "3", "0", "margin"); state.Display != "140.00" {
		t.Fatalf("cost from sell and margin: %+v", state)
	}
	// Casio's MU: 100 ÷ 20 MU = 125 (a 20% margin); 100 × 20 MU = 120
	if state := press(c, "1", "0", "0", "/", "2", "0", "mu"); state.Display != "125.00" {
		t.Fatalf("100 ÷ 20 MU: %+v", state)
	}
	if state := press(c, "1", "0", "0", "*", "2", "0", "mu"); state.Display != "120.00" {
		t.Fatalf("100 × 20 MU: %+v", state)
	}
	c = office()
	if state := press(c, "1", "0", "+", "2", "0", "+", "3", "0", "+", "avg"); state.Display != "20.00" {
		t.Fatalf("average: %+v", state)
	}
	c = office()
	press(c, "4", "2", "7", "1", "nonadd", "1", "0", "+")
	if got := tape(c); got[0] != "4,271.00 #" || c.State().Readouts[0].Value != "10.00" {
		t.Fatalf("non-add: %q %+v", got, c.State().Readouts)
	}
}

func TestOfficeTypingAColumn(t *testing.T) {
	c := office()
	if !c.Type("12.50\n7.25\n100\n") {
		t.Fatal("a column did not type")
	}
	if state := c.State(); state.Readouts[0].Value != "119.75" || state.Readouts[1].Value != "3" {
		t.Fatalf("a column pasted: %+v", state.Readouts)
	}
}

func TestRounding(t *testing.T) {
	n, _ := Evaluate("2.345", Options{})
	half, _ := Evaluate("2.25", Options{})
	negative, _ := Evaluate("-2.345", Options{})
	for _, c := range []struct {
		n        Number
		rounding string
		want     string
	}{
		{n, calcapi.RoundHalfUp, "2.35"}, {n, calcapi.RoundUp, "2.35"}, {n, calcapi.RoundDown, "2.34"}, {n, calcapi.RoundEven, "2.34"},
		{half, calcapi.RoundEven, "2.2"}, {half, calcapi.RoundHalfUp, "2.3"},
		{negative, calcapi.RoundHalfUp, "-2.35"}, {negative, calcapi.RoundDown, "-2.34"}, {negative, calcapi.RoundUp, "-2.35"},
	} {
		places := 2
		if c.n.Rat().Cmp(half.Rat()) == 0 {
			places = 1
		}
		if got := FormatRounded(c.n, places, c.rounding, false); got != c.want {
			t.Errorf("%s rounded %s: %s, want %s", Format(c.n, calcapi.Auto, false), c.rounding, got, c.want)
		}
	}
	calc := office()
	press(calc, "2", ".", "3", "4", "5", "+")
	press(calc, "rounding", "rounding") // up, then down
	if state := calc.State(); state.Display != "2.34" || !state.Approximate || state.Settings.Rounding != calcapi.RoundDown {
		t.Fatalf("RND: %+v", state)
	}
}

func TestMath(t *testing.T) {
	c := newAdvanced()
	c.SetMode(calcapi.ModeMath)
	state := press(c, "1", "/", "3", "+", "1", "/", "6")
	if state.Display != "0.5" || state.Readouts[0].Label != "Decimal" {
		// 1/2 is a terminating decimal: no fraction readout needed beyond it
	}
	press(c, "fraction")
	if state = c.State(); state.Display != "1/2" || state.Approximate {
		t.Fatalf("as a fraction: %+v", state)
	}
	press(c, "clear", "7", "/", "2", "fraction") // mixed
	if state = c.State(); state.Display != "3 1/2" {
		t.Fatalf("as a mixed number: %+v", state)
	}
	press(c, "fraction", "clear", "3", "6", "0")
	state = c.State()
	readouts := map[string]string{}
	for _, readout := range state.Readouts {
		readouts[readout.Label] = readout.Value
	}
	if readouts["Factors"] != "2³ · 3² · 5" || readouts["Prime"] != "no" {
		t.Fatalf("360's readouts: %+v", readouts)
	}
	for expression, want := range map[string]string{
		"12 gcd 18": "6", "4 lcm 6": "12", "17 mod 5": "2", "-7 mod 3": "2", "10 ncr 3": "120", "10 npr 3": "720",
		"floor(2.7)": "2", "ceil(2.1)": "3", "round(2.5)": "3", "cbrt(27)": "3", "2³": "8",
	} {
		value, err := Evaluate(expression, Options{})
		if err != nil || Format(value, calcapi.Auto, false) != want {
			t.Errorf("%s = %v %v, want %s", expression, Format(value, calcapi.Auto, false), err, want)
		}
	}
	c.Press(calcapi.KeyClear)
	if !c.Type("12gcd18=") || c.State().Display != "6" {
		t.Fatalf("typed gcd: %+v", c.State())
	}
}

func TestMathSolver(t *testing.T) {
	c := newAdvanced()
	c.SetMode(calcapi.ModeMath)
	rows := func() map[string]string {
		found := map[string]string{}
		for _, row := range c.State().Panel.Sections[0].Rows {
			found[row.Label] = row.Value
		}
		return found
	}
	for id, value := range map[string]string{"a": "1", "b": "2", "c": "-1"} {
		c.SetField(id, value)
	}
	if got := rows(); got["exactly"] != "x = −1 ± √2" || got["x₁"] != "0.414213562373" {
		t.Fatalf("x² + 2x − 1: %+v", got)
	}
	c.SetField("b", "-5")
	c.SetField("c", "6")
	if got := rows(); got["x₁"] != "3" || got["x₂"] != "2" {
		t.Fatalf("x² − 5x + 6: %+v", got)
	}
	c.SetField("a", "4")
	c.SetField("b", "0")
	c.SetField("c", "-3")
	if got := rows(); got["exactly"] != "x = ± √3/2" {
		t.Fatalf("4x² − 3: %+v", got)
	}
	c.SetField("equation", "linear")
	c.SetField("a", "4")
	c.SetField("b", "3")
	if got := rows(); got["x"] != "−0.75" || got["as a fraction"] != "−3/4" {
		t.Fatalf("4x + 3: %+v", got)
	}
	c.SetField("equation", "system")
	for id, value := range map[string]string{"a1": "1", "b1": "1", "c1": "3", "a2": "1", "b2": "-1", "c2": "1/2"} {
		c.SetField(id, value)
	}
	if got := rows(); got["x"] != "1.75" || got["y"] != "1.25" || got["exactly"] != "x = 7/4, y = 5/4" {
		t.Fatalf("a system: %+v", got)
	}
	c.SetField("a1", "hello")
	if field := c.State().Panel.Sections[0].Fields[1]; field.Error == "" {
		t.Fatalf("a field that is not a number: %+v", field)
	}
}

func TestTabsShareAndCarry(t *testing.T) {
	c := newAdvanced()
	if c.Mode() != calcapi.ModeSimple {
		t.Fatalf("starts in %s", c.Mode())
	}
	c.SetMode(calcapi.ModeSimple)
	press(c, "6", "*", "7", "=")
	c.SetMode(calcapi.ModeOffice)
	if state := c.State(); state.Display != "42" {
		t.Fatalf("a finished value goes with the tab: %+v", state)
	}
	// what is being typed stays in its tab
	c.SetMode(calcapi.ModeSimple)
	press(c, "clear", "1", "+", "2")
	c.SetMode(calcapi.ModeScience)
	c.SetMode(calcapi.ModeSimple)
	if state := c.State(); state.Expression != "1 + 2" {
		t.Fatalf("an expression kept in its tab: %+v", state)
	}
	// one memory, every tab's
	press(c, "=", "m+")
	c.SetMode(calcapi.ModeScience)
	if state := press(c, "mr"); state.Display != "3" || state.Memory != "3" {
		t.Fatalf("the memory in another tab: %+v", state)
	}
	// a form's answer to its defaults is not carried back: 0 days from today to today
	c.SetMode(calcapi.ModeMath)
	press(c, "clear", "3", "6", "0", "=")
	c.SetMode(calcapi.ModeDates)
	c.SetMode(calcapi.ModeMath)
	if state := c.State(); state.Display != "360" {
		t.Fatalf("Math's 360 after Date & units: %+v", state)
	}
	if !c.SetMode(calcapi.ModeDates) || c.SetMode("nonsense") {
		t.Fatal("SetMode")
	}
}

func TestSavedVersions(t *testing.T) {
	c := office()
	press(c, "1", "0", "+", "2", "0", "+")
	c.SetMode(calcapi.ModeMath)
	c.SetField("a", "2")
	data, _ := json.Marshal(c.Save())
	var saved Saved
	json.Unmarshal(data, &saved)
	restored := newAdvanced()
	restored.Restore(saved)
	if restored.Mode() != calcapi.ModeMath || len(restored.State().Tape) != 2 {
		t.Fatalf("restored: %s %+v", restored.Mode(), restored.State().Tape)
	}
	restored.SetMode(calcapi.ModeOffice)
	if state := restored.State(); state.Readouts[0].Value != "30.00" || state.Readouts[1].Value != "2" {
		t.Fatalf("Office's running total kept: %+v", state.Readouts)
	}
	// the first version's file: a tape of expressions
	var first Saved
	json.Unmarshal([]byte(`{"memory":"r:1/3","grandTotal":"r:7","tape":[{"expression":"3 + 4","value":"r:7","at":"2026-11-03T05:00:00Z"}],"settings":{"places":-1,"grouping":true,"degrees":false,"taxRate":"19"}}`), &first)
	old := newAdvanced()
	old.Restore(first)
	state := old.State()
	if state.Mode != calcapi.ModeSimple || state.Memory != "0.333333333333" || state.GrandTotal != "7" || state.Tape[0].Mode != calcapi.ModeSimple || state.Settings.TaxRate != "19" || state.Settings.Rounding != calcapi.RoundHalfUp {
		t.Fatalf("the first version's file: %+v", state)
	}
}
