package engine

import (
	"encoding/json"
	"testing"

	"github.com/codemodify/office-calculator/calcapi"
)

func TestEvaluate(t *testing.T) {
	cases := []struct{ expression, want string }{
		{"0.1 + 0.2", "0.3"},
		{"1 + 2 × 3", "7"},
		{"(1 + 2) × 3", "9"},
		{"2 × (3 + 4", "14"}, // left open, closed at the end
		{"10 ÷ 4", "2.5"},
		{"1 / 3", "0.333333333333"},
		{"2 / 3", "0.666666666667"},
		{"−2^2", "-4"},
		{"(−2)^2", "4"},
		{"2^−1", "0.5"},
		{"2^3^2", "512"},
		{"2^0.5", "1.414213562373"},
		{"√9", "3"},
		{"√(16/25)", "0.8"},
		{"√2 × √2", "2"},
		{"200 + 10%", "220"},
		{"200 − 10%", "180"},
		{"200 × 10%", "20"},
		{"50%", "0.5"},
		{"5!", "120"},
		{"3²", "9"},
		{"2π", "6.28318530718"},
		{"3(4 + 1)", "15"},
		{"1,234.5 + 1", "1235.5"},
		{"1e3 + 1", "1001"},
		{"sin(30)", "-0.988031624093"},
		{"99999999999999999999 + 1", "100000000000000000000"},
		{"0.000000000000001", "1e-15"},
		{"ln(e)", "1"},
		{"log(1000)", "3"},
	}
	for _, c := range cases {
		value, err := Evaluate(c.expression, Options{})
		if err != nil {
			t.Errorf("%s: %v", c.expression, err)
			continue
		}
		if got := Format(value, calcapi.Auto, false); got != c.want {
			t.Errorf("%s = %s, want %s", c.expression, got, c.want)
		}
	}
}

func TestEvaluateErrors(t *testing.T) {
	cases := []struct {
		expression string
		want       error
	}{
		{"1 ÷ 0", ErrDivisionByZero},
		{"√(−4)", ErrDomain},
		{"ln(0)", ErrDomain},
		{"1 +", ErrSyntax},
		{"2 ) 3", ErrSyntax},
		{"9^9^9", ErrOverflow},
		{"hello", ErrSyntax},
		{"(−1)^0.5", ErrDomain},
	}
	for _, c := range cases {
		if _, err := Evaluate(c.expression, Options{}); err != c.want {
			t.Errorf("%s: %v, want %v", c.expression, err, c.want)
		}
	}
}

func TestDegrees(t *testing.T) {
	for expression, want := range map[string]string{"sin(30)": "0.5", "cos(60)": "0.5", "sin(180)": "0", "tan(45)": "1", "asin(1)": "90"} {
		value, err := Evaluate(expression, Options{Degrees: true})
		if err != nil || Format(value, calcapi.Auto, false) != want {
			t.Errorf("%s in degrees = %v %v, want %s", expression, Format(value, calcapi.Auto, false), err, want)
		}
	}
	if _, err := Evaluate("tan(90)", Options{Degrees: true}); err != ErrDomain {
		t.Errorf("tan(90°): %v", err)
	}
}

func TestFormat(t *testing.T) {
	n, _ := Evaluate("1234567.125", Options{})
	for _, c := range []struct {
		places   int
		grouping bool
		want     string
	}{
		{calcapi.Auto, false, "1234567.125"},
		{calcapi.Auto, true, "1,234,567.125"},
		{2, true, "1,234,567.13"}, // half away from zero
		{0, false, "1234567"},
		{4, false, "1234567.1250"},
	} {
		if got := Format(n, c.places, c.grouping); got != c.want {
			t.Errorf("places %d grouping %v: %s, want %s", c.places, c.grouping, got, c.want)
		}
	}
	negative, _ := Evaluate("-0.004", Options{})
	if got := Format(negative, 2, false); got != "0.00" {
		t.Errorf("−0.004 to 2 places: %s", got)
	}
	if got := Format(Float(1e30), calcapi.Auto, true); got != "1e+30" {
		t.Errorf("1e30: %s", got)
	}
	// 22 characters of whole part at most, a minus one of them; then 12
	// digits and an exponent, rounded as the settings round
	for _, c := range []struct {
		value    string
		places   int
		rounding string
		want     string
	}{
		{"1234567890123456789012", calcapi.Auto, calcapi.RoundHalfUp, "1,234,567,890,123,456,789,012"},
		{"-123456789012345678901", calcapi.Auto, calcapi.RoundHalfUp, "−123,456,789,012,345,678,901"},
		{"-1234567890123456789012", calcapi.Auto, calcapi.RoundHalfUp, "−1.23456789012e+21"},
		{"12345678901234567890123", 2, calcapi.RoundHalfUp, "1.23456789012e+22"},
		{"12345678901234567890123", 2, calcapi.RoundUp, "1.23456789013e+22"},
		{"99999999999999999999999", 0, calcapi.RoundDown, "9.99999999999e+22"},
		{"15000000000000000000000000", 0, calcapi.RoundHalfUp, "1.5e+25"},
		{"-999999999999999999999.9999999999995", calcapi.Auto, calcapi.RoundHalfUp, "−1e+21"}, // carried to 22 digits and its minus
		{"0.0000000000004", calcapi.Auto, calcapi.RoundHalfUp, "4e-13"},
		{"-0.00000000000000012345678901234", calcapi.Auto, calcapi.RoundHalfUp, "−1.23456789012e-16"},
		{"0.0000000000004", 2, calcapi.RoundHalfUp, "0.00"},
	} {
		value, ok := ParseNumber(c.value)
		if !ok {
			t.Fatalf("%s: not a number", c.value)
		}
		if got := Shown(FormatRounded(value, c.places, c.rounding, true)); got != c.want {
			t.Errorf("%s to %d places, %s: %s, want %s", c.value, c.places, c.rounding, got, c.want)
		}
	}
}

// press presses keys, each a key's ID, separated by spaces.
func press(c *Calculator, keys ...string) calcapi.State {
	for _, key := range keys {
		c.Press(key)
	}
	return c.State()
}

func TestKeys(t *testing.T) {
	cases := []struct {
		keys               []string
		expression, result string
	}{
		{[]string{"1", "2", "+", "3", "*", "4"}, "12 + 3 × 4", "24"},
		{[]string{"1", "2", "+", "3", "*", "4", "="}, "12 + 3 × 4 =", "24"},
		{[]string{"0", "0", "7"}, "7", "7"},
		{[]string{".", "5"}, "0.5", "0.5"},
		{[]string{"1", ".", ".", "5"}, "1.5", "1.5"},
		{[]string{"1", "2", "3", "4", "5"}, "12,345", "12,345"},
		{[]string{"5", "+", "*", "2"}, "5 × 2", "10"},   // an operator replaces the one before
		{[]string{"5", "*", "-", "2"}, "5 × −2", "−10"}, // except a minus, which starts a number
		{[]string{"-", "3", "+", "1"}, "−3 + 1", "−2"},  // a minus at the start
		{[]string{"2", "(", "3", ")"}, "2 × (3)", "6"},  // juxtaposed
		{[]string{"2", "pi"}, "2 × π", "6.28318530718"}, // juxtaposed
		{[]string{"9", "sqrt"}, "9 × √(", "9"},          // a function waiting for its argument
		{[]string{"sqrt", "9", ")", "+", "1"}, "√(9) + 1", "4"},
		{[]string{"1", "2", "back"}, "1", "1"},
		{[]string{"1", "+", "back"}, "1", "1"},
		{[]string{"5", "negate"}, "−5", "−5"},
		{[]string{"5", "negate", "negate"}, "5", "5"},
		{[]string{"2", "0", "0", "+", "1", "0", "%", "="}, "200 + 10% =", "220"},
		{[]string{"3", "square"}, "3²", "9"},
		{[]string{"4", "inverse"}, "0.25", "0.25"},
		{[]string{"2", "+", "4", "inverse"}, "2 + 4^−1", "2.25"},
		{[]string{"4", "=", "inverse"}, "0.25", "0.25"},
		{[]string{"1", "00"}, "100", "100"},
		{[]string{"2", "*", "(", "3", "+", "4", "="}, "2 × (3 + 4) =", "14"}, // closed as worked out
		{[]string{")", "1"}, "1", "1"},                                       // nothing open: ignored
		{[]string{"5", "=", "7"}, "7", "7"},                                  // a digit after "=" starts anew
		{[]string{"5", "=", "+", "1"}, "5 + 1", "6"},                         // an operator goes on from the result
		{[]string{"1", "+", "2", "clear-entry"}, "1 +", "1"},
		{[]string{"1", "+", "2", "clear"}, "", "0"},
	}
	for _, c := range cases {
		state := press(simple(), c.keys...)
		if state.Expression != c.expression || state.Display != c.result {
			t.Errorf("%v: %q, %q; want %q, %q", c.keys, state.Expression, state.Display, c.expression, c.result)
		}
	}
}

func TestErrorsAndRecovery(t *testing.T) {
	c := simple()
	state := press(c, "1", "/", "0", "=")
	if state.Error != "cannot divide by zero" || state.Expression != "1 ÷ 0" {
		t.Fatalf("1 ÷ 0 =: %+v", state)
	}
	if state = press(c, "back"); state.Error != "" || state.Expression != "1 ÷ 0" {
		t.Fatalf("back after an error clears it, keeping what was typed: %+v", state)
	}
	if state = press(c, "back", "2", "="); state.Display != "0.5" {
		t.Fatalf("fixed: %+v", state)
	}
}

func TestMemory(t *testing.T) {
	c := simple()
	state := press(c, "1", "0", "m+", "clear", "5", "m+", "2", "m-", "mr")
	if state.Memory != "13" || state.Display != "13" {
		t.Fatalf("memory: %+v", state)
	}
	if state = press(c, "mc"); state.Memory != "" {
		t.Fatalf("mc: %+v", state)
	}
	// the memory keeps what it was given exactly: 1 ÷ 3 three times is 1
	press(c, "clear", "1", "/", "3", "=", "m+", "m+", "m+", "clear", "mr")
	if state = c.State(); state.Display != "1" {
		t.Fatalf("1/3 × 3 in memory: %+v", state)
	}
}

func TestTapeAndGrandTotal(t *testing.T) {
	c := simple()
	press(c, "1", "0", "0", "=", "2", "5", "0", "=", "1", "/", "3", "=")
	state := c.State()
	if len(state.Tape) != 3 || state.Tape[1].Expression != "250" || state.Tape[2].Result != "0.333333333333" {
		t.Fatalf("tape: %+v", state.Tape)
	}
	if state.GrandTotal != "350.333333333333" {
		t.Fatalf("GT: %s", state.GrandTotal)
	}
	if state = press(c, "gt", "+", "1"); state.Display != "351.333333333333" {
		t.Fatalf("GT recalled: %+v", state)
	}
	// the result recalled is exact: 1/3 × 3 is 1
	c.Press(calcapi.KeyClear)
	c.Recall(2)
	if state = press(c, "*", "3", "="); state.Display != "1" {
		t.Fatalf("recalled 1/3 × 3: %+v", state)
	}
	c.ClearTape()
	if state = c.State(); len(state.Tape) != 0 || state.GrandTotal != "0" {
		t.Fatalf("cleared: %+v", state)
	}
}

func TestTax(t *testing.T) {
	c := simple() // 20%
	if state := press(c, "1", "0", "0", "tax+"); state.Display != "120" || state.Expression != "100 + tax 20% =" {
		t.Fatalf("tax+: %+v", state)
	}
	if state := press(c, "tax-"); state.Display != "100" {
		t.Fatalf("tax− of 120: %+v", state)
	}
	c.SetSettings(calcapi.Settings{Places: 2, Grouping: true, TaxRate: "19"})
	if state := press(c, "clear", "1", "0", "0", "tax-"); state.Display != "84.03" || !state.Approximate {
		t.Fatalf("tax− at 19%%, 2 places: %+v", state)
	}
}

func TestPlaces(t *testing.T) {
	c := simple()
	press(c, "2", "/", "3", "=")
	want := []string{"0.666666666667", "1", "0.7", "0.67", "0.667", "0.6667", "0.666667", "0.666666666667"}
	for index, display := range want {
		if index > 0 {
			c.Press(calcapi.KeyPlaces)
		}
		if state := c.State(); state.Display != display {
			t.Fatalf("places step %d: %s, want %s", index, state.Display, display)
		}
	}
}

func TestType(t *testing.T) {
	c := simple()
	if !c.Type("12*(3+4)=") || c.State().Display != "84" {
		t.Fatalf("typed: %+v", c.State())
	}
	c.Press(calcapi.KeyClear)
	if !c.Type("sqrt(16)+π") || c.State().Expression != "√(16) + π" {
		t.Fatalf("typed names: %+v", c.State())
	}
	if c.Type("2 $ 3") {
		t.Fatal("$ typed")
	}
}

func TestSaveRestore(t *testing.T) {
	c := simple()
	press(c, "1", "/", "3", "=", "m+", "sqrt", "2", "=")
	data, err := json.Marshal(c.Save())
	if err != nil {
		t.Fatal(err)
	}
	var saved Saved
	if err := json.Unmarshal(data, &saved); err != nil {
		t.Fatal(err)
	}
	restored := simple()
	restored.Restore(saved)
	if got, want := restored.State(), c.State(); got.Memory != want.Memory || got.GrandTotal != want.GrandTotal || len(got.Tape) != 2 {
		t.Fatalf("restored %+v, want %+v", got, want)
	}
	press(restored, "mr", "*", "3", "=")
	if restored.State().Display != "1" {
		t.Fatalf("the memory restored exactly: %+v", restored.State())
	}
	fresh := simple()
	fresh.Restore(Saved{})
	if fresh.Settings() != DefaultSettings() {
		t.Fatalf("nothing kept: %+v", fresh.Settings())
	}
}

func TestKeypads(t *testing.T) {
	c := newAdvanced()
	modes := c.Modes()
	if len(modes) != 9 || modes[0].ID != calcapi.ModeSimple || modes[1].Keys[0] != "Alt+2" {
		t.Fatalf("modes: %+v", modes)
	}
	for _, mode := range modes {
		seen := map[string]bool{}
		for _, row := range mode.Keypad.Rows {
			if len(row) != mode.Keypad.Columns {
				t.Errorf("%s: a row of %d keys, %d columns", mode.ID, len(row), mode.Keypad.Columns)
			}
			for _, key := range row {
				if seen[key.ID] {
					t.Errorf("%s: %s twice", mode.ID, key.ID)
				}
				seen[key.ID] = true
				c := newAdvanced()
				c.SetMode(mode.ID)
				for _, press := range []string{"1", key.ID, "2", key.ID, calcapi.KeyEquals} {
					c.Press(press) // every key does something, or nothing, without panicking
				}
				_ = c.State()
			}
		}
	}
	if KeyFor(modes[0].Keypad, "Enter") != calcapi.KeyEquals || KeyFor(modes[0].Keypad, "Ctrl+r") != calcapi.KeyMemRecall || KeyFor(modes[0].Keypad, "?") != "" {
		t.Error("KeyFor")
	}
	if ModeFor(modes, "Alt+6") != calcapi.ModeMath {
		t.Error("ModeFor")
	}
}

// simple is a calculator showing Simple, its expressions.
func simple() *Calculator {
	c := New()
	c.SetMode(calcapi.ModeSimple)
	return c
}
