package engine

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/codemodify/office-calculator/calcapi"
)

// programmer is a calculator showing Programmer, in its defaults: DEC,
// QWORD, signed.
func programmer() *Calculator {
	c := newAdvanced()
	c.SetMode(calcapi.ModeProgrammer)
	return c
}

// progPress presses keys in turn.
func progPress(c *Calculator, keys ...string) {
	for _, key := range keys {
		c.Press(key)
	}
}

func progReadout(state calcapi.State, label string) string {
	for _, readout := range state.Readouts {
		if readout.Label == label {
			return readout.Value
		}
	}
	return "?"
}

func TestProgrammerPrecedence(t *testing.T) {
	cases := []struct{ typed, want string }{
		{"2+3*4=", "14"},
		{"1|6&3=", "3"},      // | below &
		{"12^5&6=", "8"},     // ^ below &
		{"8|5^3=", "14"},     // | below ^
		{"1<<2+1=", "8"},     // shifts below +
		{"3&1<<1=", "2"},     // & below shifts
		{"(1+2)*3=", "9"},    //
		{"2*(3+4=", "14"},    // left open, closed at =
		{"2*-3=", "−6"},      // a minus before a number
		{"-2*3=", "−6"},      //
		{"7/2=", "3"},        // truncated
		{"-7/2=", "−3"},      // toward zero
		{"-7 mod 3=", "−1"},  // the remainder, of the dividend's sign
		{"17%5=", "2"},       //
		{"~0=", "−1"},        //
		{"not 5 + 1=", "−5"}, // NOT binds tightest
		{"5 nand 3=", "−2"},  // NOT (5 AND 3)
		{"5 nor 3=", "−8"},   // NOT (5 OR 3)
		{"5 xor 3=", "6"},    //
		{"1 rol 1=", "2"},    //
		{"1 ror 1=", "−9,223,372,036,854,775,808"},
		{"-8>>1=", "−4"},        // arithmetic when signed
		{"1<<3=", "8"},          // < and << are both shl
		{"1 shl 4 shr 2=", "4"}, //
		{"6 AND 3 OR 8=", "10"}, // names in any case
		{"1,000 + 1=", "1,001"}, // separators skipped
	}
	for _, c := range cases {
		calc := programmer()
		if !calc.Type(c.typed) {
			t.Errorf("%s: not typed", c.typed)
			continue
		}
		state := calc.State()
		if state.Display != c.want || state.Error != "" {
			t.Errorf("%s = %q (%s), want %s", c.typed, state.Display, state.Error, c.want)
		}
		if !state.Evaluated {
			t.Errorf("%s: not evaluated", c.typed)
		}
	}
}

func TestProgrammerErrors(t *testing.T) {
	for _, typed := range []string{"1/0=", "5 mod 0=", "(1+1)/(2-2)="} {
		c := programmer()
		c.Type(typed)
		if state := c.State(); state.Error != "cannot divide by zero" {
			t.Errorf("%s: error %q", typed, state.Error)
		}
	}
	c := programmer()
	c.Type("1 shl -1=")
	if c.State().Error == "" {
		t.Error("a negative shift")
	}
	c.Press("5") // the next key clears the error
	if state := c.State(); state.Error != "" || state.Display != "−15" {
		t.Errorf("after the error: %+v", state)
	}
	c = programmer()
	c.Type("1/0=")
	c.Press(calcapi.KeyBack) // clears the error only
	if state := c.State(); state.Error != "" || state.Expression != "1 ÷ 0" {
		t.Errorf("back after the error: %q %q", state.Error, state.Expression)
	}
}

func TestProgrammerLive(t *testing.T) {
	c := programmer()
	c.Type("5+3*")
	state := c.State()
	if state.Display != "8" || state.Expression != "5 + 3 ×" || state.Evaluated {
		t.Errorf("live: %q %q", state.Display, state.Expression)
	}
	c.Press(calcapi.KeyAdd) // the operator changed
	if state := c.State(); state.Expression != "5 + 3 +" {
		t.Errorf("operator changed: %q", state.Expression)
	}
	c.Type("2=")
	state = c.State()
	if state.Display != "10" || state.Expression != "5 + 3 + 2 =" || !state.Evaluated {
		t.Errorf("=: %q %q", state.Display, state.Expression)
	}
	c.Press(calcapi.KeyMultiply) // the result goes on
	c.Type("2=")
	if state := c.State(); state.Display != "20" {
		t.Errorf("going on from the result: %q", state.Display)
	}
	c.Press("7") // a digit starts anew
	if state := c.State(); state.Display != "7" || state.Expression != "7" {
		t.Errorf("a new number: %q %q", state.Display, state.Expression)
	}
	c.Press(calcapi.KeyAdd) // an operator first: 0 + …
	c.Press(calcapi.KeyClear)
	c.Press(calcapi.KeyAdd)
	if state := c.State(); state.Expression != "0 +" {
		t.Errorf("operator at the start: %q", state.Expression)
	}
}

func TestProgrammerEditing(t *testing.T) {
	c := programmer()
	c.Type("123")
	c.Press(calcapi.KeyBack)
	if state := c.State(); state.Display != "12" {
		t.Errorf("back: %q", state.Display)
	}
	c.Type("+4")
	c.Press(calcapi.KeyBack) // the 4
	c.Press(calcapi.KeyBack) // the +
	c.Press(calcapi.KeyBack) // into the 12: its 2
	if state := c.State(); state.Display != "1" || state.Expression != "1" {
		t.Errorf("back over the operator: %q %q", state.Display, state.Expression)
	}
	c.Type("+5")
	c.Press(calcapi.KeyClearEntry)
	if state := c.State(); state.Expression != "1 +" {
		t.Errorf("CE: %q", state.Expression)
	}
	c.Press(calcapi.KeyClear)
	if state := c.State(); state.Expression != "" || state.Display != "0" {
		t.Errorf("AC: %q %q", state.Expression, state.Display)
	}
	// ± and NOT: on the entry at once, before an operand waiting, after ")" on the parenthesis
	c.Type("5")
	c.Press(calcapi.KeyNegate)
	if state := c.State(); state.Display != "−5" {
		t.Errorf("±: %q", state.Display)
	}
	c.Press("1") // ± keeps typing on
	if state := c.State(); state.Display != "−51" {
		t.Errorf("typing after ±: %q", state.Display)
	}
	c.Press(calcapi.KeyNot)
	if state := c.State(); state.Display != "50" {
		t.Errorf("NOT: %q", state.Display)
	}
	c.Press(calcapi.KeyClear)
	c.Type("(1+2)")
	c.Press(calcapi.KeyNegate)
	if state := c.State(); state.Expression != "−(1 + 2)" || state.Display != "−3" {
		t.Errorf("± after ): %q %q", state.Expression, state.Display)
	}
	c.Press("4") // after ")": an operator first
	c.Press(calcapi.KeyClose)
	if state := c.State(); state.Expression != "−(1 + 2)" {
		t.Errorf("a digit or ) after ): %q", state.Expression)
	}
	c.Press(calcapi.KeyClear)
	c.Press(calcapi.KeyNot)
	c.Type("(6)=")
	if state := c.State(); state.Display != "−7" || state.Expression != "NOT (6) =" {
		t.Errorf("NOT before (: %q %q", state.Display, state.Expression)
	}
}

func TestProgrammerBases(t *testing.T) {
	c := programmer()
	c.Type("65535")
	state := c.State()
	if progReadout(state, "HEX") != "FFFF" || progReadout(state, "DEC") != "65,535" || progReadout(state, "OCT") != "177 777" ||
		progReadout(state, "BIN") != "1111 1111 1111 1111" {
		t.Errorf("readouts: %+v", state.Readouts)
	}
	for _, readout := range state.Readouts {
		if !readout.Mono {
			t.Errorf("%s not mono", readout.Label)
		}
	}
	c.Press(calcapi.KeyHex)
	state = c.State()
	if state.Display != "FFFF" || !slices.Contains(state.Indicators, "HEX") {
		t.Errorf("in hex: %q %v", state.Display, state.Indicators)
	}
	c.Press("A") // typing goes on in the base
	if state := c.State(); state.Display != "F FFFA" || progReadout(state, "DEC") != "1,048,570" {
		t.Errorf("a hex digit: %q", state.Display)
	}
	c.Press(calcapi.KeyClear)
	c.Type("ff + a=")
	if state := c.State(); state.Display != "109" || progReadout(state, "DEC") != "265" {
		t.Errorf("hex sum: %q", state.Display)
	}
	c.Press(calcapi.KeyOct)
	state = c.State()
	for _, key := range []string{"8", "9", "A", "F"} {
		if !slices.Contains(state.Disabled, key) {
			t.Errorf("OCT: %s not disabled: %v", key, state.Disabled)
		}
	}
	if slices.Contains(state.Disabled, "7") {
		t.Error("OCT: 7 disabled")
	}
	c.Press(calcapi.KeyClear)
	c.Press("9") // ignored
	c.Press("7")
	if state := c.State(); state.Display != "7" {
		t.Errorf("OCT digits: %q", state.Display)
	}
	if c.Type("8") || c.Type("g") {
		t.Error("Type took a digit the base has not")
	}
	c.Press(calcapi.KeyBin)
	if state := c.State(); len(state.Disabled) != 14 || state.Display != "111" {
		t.Errorf("BIN: %v %q", state.Disabled, state.Display)
	}
	c.Press(calcapi.KeyDec)
	if state := c.State(); len(state.Disabled) != 6 || slices.Contains(state.Disabled, calcapi.KeyRol) {
		t.Errorf("DEC: %v", state.Disabled)
	}
	// negative numbers: as the word's bits in the other bases
	c.Press(calcapi.KeyClear)
	c.Type("-1=")
	if state := c.State(); progReadout(state, "HEX") != "FFFF FFFF FFFF FFFF" {
		t.Errorf("−1 in hex: %q", progReadout(state, "HEX"))
	}
	// grouping off: decimal not grouped
	c.SetSettings(calcapi.Settings{Places: calcapi.Auto, Rounding: calcapi.RoundHalfUp, TaxRate: "20"})
	c.Type("1000000")
	if state := c.State(); state.Display != "1000000" {
		t.Errorf("no grouping: %q", state.Display)
	}
}

func TestProgrammerWidths(t *testing.T) {
	c := programmer()
	state := c.State()
	if !slices.Contains(state.Indicators, "QWORD") || !slices.Contains(state.Indicators, "SIGNED") || !slices.Contains(state.Indicators, "DEC") {
		t.Errorf("defaults: %v", state.Indicators)
	}
	c.Type("300")
	for _, want := range []string{"DWORD", "WORD", "BYTE"} {
		c.Press(calcapi.KeyWidth)
		if state := c.State(); !slices.Contains(state.Indicators, want) {
			t.Errorf("width: %v, want %s", state.Indicators, want)
		}
	}
	if state := c.State(); state.Display != "44" { // 300 in a byte
		t.Errorf("300 in a byte: %q", state.Display)
	}
	c.Press(calcapi.KeyWidth)
	if state := c.State(); !slices.Contains(state.Indicators, "∞") || !slices.Contains(state.Disabled, calcapi.KeyRol) {
		t.Errorf("unbounded: %v %v", state.Indicators, state.Disabled)
	}
	c.Press(calcapi.KeyClear)
	c.Type("2<<100=")
	if state := c.State(); state.Display != "2,535,301,200,456,458,802,993,406,410,752" || slices.Contains(state.Indicators, "OVF") {
		t.Errorf("unbounded shift: %q", state.Display)
	}
	c.Press(calcapi.KeyClear)
	c.Press("1")
	c.Press(calcapi.KeyRol) // disabled
	if state := c.State(); state.Expression != "1" {
		t.Errorf("rotating unbounded: %q", state.Expression)
	}
	c.Press(calcapi.KeyWidth)
	if state := c.State(); !slices.Contains(state.Indicators, "QWORD") {
		t.Errorf("back to QWORD: %v", state.Indicators)
	}

	// a byte, unsigned: wraps, with OVF; digits that would not fit refused
	c = programmer()
	progPress(c, calcapi.KeyWidth, calcapi.KeyWidth, calcapi.KeyWidth, calcapi.KeySigned)
	c.Type("255+1=")
	state = c.State()
	if state.Display != "0" || !slices.Contains(state.Indicators, "OVF") || !slices.Contains(state.Indicators, "UNSIGNED") {
		t.Errorf("255 + 1 in a byte: %q %v", state.Display, state.Indicators)
	}
	c.Press(calcapi.KeyClear)
	if slices.Contains(c.State().Indicators, "OVF") {
		t.Error("OVF after AC")
	}
	c.Type("300")
	if state := c.State(); state.Display != "30" {
		t.Errorf("300 typed in a byte: %q", state.Display)
	}
	c.Press(calcapi.KeyClear)
	c.Type("-1=")
	if state := c.State(); state.Display != "255" || slices.Contains(state.Indicators, "OVF") {
		t.Errorf("−1 unsigned: %q %v", state.Display, state.Indicators)
	}
	c.Press(calcapi.KeySigned) // the bits read signed
	if state := c.State(); state.Display != "−1" {
		t.Errorf("255 read signed: %q", state.Display)
	}
	c.Press(calcapi.KeyClear)
	c.Type("127+1=")
	if state := c.State(); state.Display != "−128" || !slices.Contains(state.Indicators, "OVF") {
		t.Errorf("127 + 1 in a signed byte: %q %v", state.Display, state.Indicators)
	}
	c.Press(calcapi.KeyClear)
	c.Type("128")
	if state := c.State(); state.Display != "12" {
		t.Errorf("128 typed in a signed byte: %q", state.Display)
	}
	c.Press(calcapi.KeyClear)
	c.Press(calcapi.KeyHex)
	c.Type("FFF") // the bits: FF is −1, a third digit does not fit
	if state := c.State(); state.Display != "FF" || progReadout(state, "DEC") != "−1" {
		t.Errorf("FFF typed in a signed byte: %q %q", state.Display, progReadout(state, "DEC"))
	}
	c.Press(calcapi.KeyBack)
	if state := c.State(); state.Display != "F" {
		t.Errorf("back in hex: %q", state.Display)
	}
	c.Press(calcapi.KeyClear)
	c.Type("80 rol 1=")
	if state := c.State(); state.Display != "1" {
		t.Errorf("rol in a byte: %q", state.Display)
	}
	c.Type("ror 1=")
	if state := c.State(); state.Display != "80" || slices.Contains(state.Indicators, "OVF") {
		t.Errorf("ror in a byte: %q %v", state.Display, state.Indicators)
	}
	c.Type(">>7=") // arithmetic: −128 >> 7 is −1
	if state := c.State(); state.Display != "FF" {
		t.Errorf("shr signed: %q", state.Display)
	}
	c.Press(calcapi.KeySigned)
	c.Press(calcapi.KeyClear)
	c.Type("80>>7=") // logical
	if state := c.State(); state.Display != "1" {
		t.Errorf("shr unsigned: %q", state.Display)
	}
	c.Type("<<8=")
	if state := c.State(); state.Display != "0" || !slices.Contains(state.Indicators, "OVF") {
		t.Errorf("shl out of the byte: %q %v", state.Display, state.Indicators)
	}
	c.Press(calcapi.KeyClear)
	c.Type("0-1")
	if state := c.State(); state.Display != "1" || slices.Contains(state.Indicators, "OVF") {
		t.Errorf("live, before =: %q %v", state.Display, state.Indicators)
	}
	c.Press(calcapi.KeyMultiply)
	if state := c.State(); state.Display != "FF" || !slices.Contains(state.Indicators, "OVF") {
		t.Errorf("live overflow: %q %v", state.Display, state.Indicators)
	}
}

func TestProgrammerBits(t *testing.T) {
	c := programmer()
	c.Type("5")
	state := c.State()
	if state.Panel == nil || len(state.Panel.Sections) != 1 || state.Panel.Sections[0].Title != "Bits" {
		t.Fatalf("panel: %+v", state.Panel)
	}
	table := state.Panel.Sections[0].Table
	if len(table.Columns) != 16 || table.Columns[0].Title != "15" || table.Columns[15].Title != "0" || len(table.Rows) != 4 {
		t.Fatalf("QWORD's table: %+v", table)
	}
	if strings.Join(table.Rows[3], "") != "0000000000000101" || strings.Join(table.Rows[0], "") != strings.Repeat("0", 16) {
		t.Errorf("5's bits: %v", table.Rows)
	}
	if !strings.Contains(state.Panel.Sections[0].Note, "63–48") {
		t.Errorf("note: %q", state.Panel.Sections[0].Note)
	}
	if err := c.Act("bit", 3); err != nil {
		t.Fatal(err)
	}
	if state := c.State(); state.Display != "13" {
		t.Errorf("bit 3 flipped: %q", state.Display)
	}
	c.Press("1") // typing goes on from the bits
	if state := c.State(); state.Display != "131" {
		t.Errorf("typing after a bit: %q", state.Display)
	}
	if err := c.Act("bit", 64); err == nil {
		t.Error("bit 64 of a QWORD")
	}
	if err := c.Act("bit", -1); err == nil {
		t.Error("bit −1")
	}
	if err := c.Act("nothing", 0); err == nil {
		t.Error("an action not known")
	}
	if err := c.SetField("x", "1"); err == nil {
		t.Error("a field")
	}
	c.Press(calcapi.KeyClear)
	c.Act("bit", 63)
	if state := c.State(); state.Display != "−9,223,372,036,854,775,808" {
		t.Errorf("the sign bit: %q", state.Display)
	}
	// after an operator: the bits are the right side's
	c.Press(calcapi.KeyClear)
	c.Type("4+")
	c.Act("bit", 0)
	c.Press(calcapi.KeyEquals)
	if state := c.State(); state.Display != "9" {
		t.Errorf("4 + (4 with bit 0) = %q", state.Display)
	}
	// after =: the result's bits
	c.Act("bit", 1)
	if state := c.State(); state.Display != "11" || state.Evaluated {
		t.Errorf("result's bit: %q", state.Display)
	}
	// a byte: a row of 8
	progPress(c, calcapi.KeyWidth, calcapi.KeyWidth, calcapi.KeyWidth)
	table = c.State().Panel.Sections[0].Table
	if len(table.Columns) != 8 || table.Columns[0].Title != "7" || len(table.Rows) != 1 || strings.Join(table.Rows[0], "") != "00001011" {
		t.Errorf("a byte's table: %+v", table)
	}
	if err := c.Act("bit", 8); err == nil {
		t.Error("bit 8 of a byte")
	}
	c.Act("bit", 7)
	if state := c.State(); state.Display != "−117" {
		t.Errorf("a byte's sign bit: %q", state.Display)
	}
	// unbounded: as many rows as the value needs
	c.Press(calcapi.KeyWidth)
	c.Press(calcapi.KeyClear)
	c.Type("1<<100=")
	if rows := c.State().Panel.Sections[0].Table.Rows; len(rows) != 7 || rows[0][16-5] != "1" {
		t.Errorf("unbounded rows: %d %v", len(rows), rows[0])
	}
}

func TestProgrammerTape(t *testing.T) {
	c := programmer()
	c.Press(calcapi.KeyHex)
	c.Type("FF and F=")
	state := c.State()
	if len(state.Tape) != 1 {
		t.Fatalf("tape: %+v", state.Tape)
	}
	line := state.Tape[0]
	if line.Mode != calcapi.ModeProgrammer || line.Expression != "0xFF AND 0xF" || line.Result != "15" || state.GrandTotal != "0" {
		t.Errorf("tape line: %+v, GT %s", line, state.GrandTotal)
	}
	if state.Expression != "FF AND F =" || state.Display != "F" {
		t.Errorf("after =: %q %q", state.Expression, state.Display)
	}
	c.Press(calcapi.KeyEquals) // again: nothing more
	c.Press(calcapi.KeyClear)
	c.Press(calcapi.KeyBin)
	c.Type("-101 + 1=")
	if tape := c.State().Tape; len(tape) != 2 || tape[1].Expression != "−0b101 + 0b1" || tape[1].Result != "−4" {
		t.Errorf("binary line: %+v", tape)
	}
	c.Press(calcapi.KeyClear)
	c.Press(calcapi.KeyDec)
	c.Type("5=") // nothing worked out
	if tape := c.State().Tape; len(tape) != 2 {
		t.Errorf("a lone number onto the tape: %+v", tape)
	}
}

func TestProgrammerValueAndTake(t *testing.T) {
	c := programmer()
	tab := c.byID[calcapi.ModeProgrammer]
	c.Type("6*7")
	if value, finished, ok := tab.Value(); !ok || finished || Format(value, calcapi.Auto, false) != "7" {
		t.Errorf("value before = (the entry): %v %v", finished, ok)
	}
	c.Press(calcapi.KeyEquals)
	if value, finished, _ := tab.Value(); !finished || !value.Exact() || Format(value, calcapi.Auto, false) != "42" {
		t.Errorf("value after =: %v", finished)
	}
	value, _ := ParseNumber("1250.75")
	tab.Take(value)
	state := c.State()
	if state.Display != "1,250" || state.Notice != "truncated to a whole number" {
		t.Errorf("take 1250.75: %q %q", state.Display, state.Notice)
	}
	c.Press(calcapi.KeyAdd) // the notice once
	if state := c.State(); state.Notice != "" {
		t.Errorf("notice kept: %q", state.Notice)
	}
	value, _ = ParseNumber("-2.9")
	tab.Take(value)
	if state := c.State(); state.Display != "−2" || state.Expression != "1,250 + −2" {
		t.Errorf("take −2.9: %q %q", state.Display, state.Expression)
	}
	tab.Take(Float(3.7))
	if state := c.State(); state.Display != "3" {
		t.Errorf("take 3.7: %q", state.Display)
	}
	progPress(c, calcapi.KeyClear, calcapi.KeyWidth, calcapi.KeyWidth, calcapi.KeyWidth)
	tab.Take(Int(300))
	if state := c.State(); state.Display != "44" || !slices.Contains(state.Indicators, "OVF") || state.Notice != "" {
		t.Errorf("take 300 into a byte: %q %v", state.Display, state.Indicators)
	}
	// the memory, through the calculator
	c = programmer()
	c.Type("12=")
	c.Press(calcapi.KeyMemAdd)
	if state := c.State(); state.Memory != "12" {
		t.Errorf("M+: %q", state.Memory)
	}
	c.Press(calcapi.KeyClear)
	c.Type("3+")
	c.Press(calcapi.KeyMemRecall)
	c.Press(calcapi.KeyEquals)
	if state := c.State(); state.Display != "15" {
		t.Errorf("MR: %q", state.Display)
	}
	c.Press(calcapi.KeyMemClear)
	if state := c.State(); state.Memory != "" {
		t.Errorf("MC: %q", state.Memory)
	}
	// carried from another tab
	c = newAdvanced()
	c.SetMode(calcapi.ModeSimple)
	c.Type("10/4=")
	c.Recall(0)
	c.SetMode(calcapi.ModeProgrammer)
	c.Recall(0)
	if state := c.State(); state.Display != "2" || state.Notice == "" {
		t.Errorf("2.5 recalled: %q %q", state.Display, state.Notice)
	}
}

func TestProgrammerType(t *testing.T) {
	c := programmer()
	if c.Type("2 $ 3") {
		t.Error("$ typed")
	}
	if !c.Type("") {
		t.Error("nothing typed")
	}
	c = programmer()
	c.Press(calcapi.KeyHex)
	if !c.Type("dead\n") {
		t.Fatal("dead")
	}
	if state := c.State(); state.Display != "DEAD" || !state.Evaluated {
		t.Errorf("dead: %q", state.Display)
	}
	c.Press(calcapi.KeyClear)
	c.Type("a and b") // the digit A, the word and
	if state := c.State(); state.Display != "B" || state.Expression != "A AND B" {
		t.Errorf("a and b: %q %q", state.Display, state.Expression)
	}
	c.Press(calcapi.KeyClear)
	c.Type("ab nand ff=")
	if state := c.State(); state.Display != "FFFF FFFF FFFF FF54" {
		t.Errorf("ab nand ff: %q", state.Display)
	}
	c = programmer()
	if c.Type("12 + a") {
		t.Error("a typed in DEC")
	}
}

func TestProgrammerSaveRestore(t *testing.T) {
	c := programmer()
	progPress(c, calcapi.KeyHex, calcapi.KeyWidth, calcapi.KeyWidth, calcapi.KeySigned)
	saved := c.Save()
	var kept programmerSaved
	if err := json.Unmarshal(saved.Tabs[calcapi.ModeProgrammer], &kept); err != nil || kept != (programmerSaved{Base: 16, Width: 16, Signed: false}) {
		t.Fatalf("saved: %s %v", saved.Tabs[calcapi.ModeProgrammer], err)
	}
	restored := newAdvanced()
	restored.Restore(saved)
	restored.SetMode(calcapi.ModeProgrammer)
	state := restored.State()
	for _, want := range []string{"HEX", "WORD", "UNSIGNED"} {
		if !slices.Contains(state.Indicators, want) {
			t.Errorf("restored: %v, want %s", state.Indicators, want)
		}
	}
	for _, garbage := range []string{"", "null", "{", `{"base":7,"width":12,"signed":true}`, `"x"`} {
		tab := newProgrammer(newCore()).(*Programmer)
		tab.Restore(json.RawMessage(garbage))
		if tab.base != 10 || tab.width != 64 || !tab.signed {
			t.Errorf("%s restored: %d %d %v", garbage, tab.base, tab.width, tab.signed)
		}
	}
	tab := newProgrammer(newCore()).(*Programmer)
	tab.Restore(nil)
	if tab.base != 10 {
		t.Error("nil restored")
	}
}

func TestProgrammerKeypad(t *testing.T) {
	info := newProgrammer(newCore()).Info()
	if info.ID != calcapi.ModeProgrammer || info.Input != calcapi.InputInteger || info.Keypad.Columns != 6 || len(info.Keypad.Rows) != 8 {
		t.Fatalf("info: %s %s %d×%d", info.ID, info.Input, info.Keypad.Columns, len(info.Keypad.Rows))
	}
	for keyboard, want := range map[string]string{
		"a": "A", "f": "F", "7": "7", "&": calcapi.KeyAnd, "|": calcapi.KeyOr, "^": calcapi.KeyXor, "~": calcapi.KeyNot,
		"<": calcapi.KeyShl, ">": calcapi.KeyShr, "%": calcapi.KeyMod, "Enter": calcapi.KeyEquals, "=": calcapi.KeyEquals,
		"Backspace": calcapi.KeyBack, "Escape": calcapi.KeyClear, "Delete": calcapi.KeyClearEntry, "F9": calcapi.KeyNegate,
		"F5": calcapi.KeyHex, "F6": calcapi.KeyDec, "F7": calcapi.KeyOct, "F8": calcapi.KeyBin, "Ctrl+r": calcapi.KeyMemRecall,
		"(": calcapi.KeyOpen, ")": calcapi.KeyClose, "*": calcapi.KeyMultiply, "/": calcapi.KeyDivide,
	} {
		if got := KeyFor(info.Keypad, keyboard); got != want {
			t.Errorf("%s presses %q, want %q", keyboard, got, want)
		}
	}
	tab := newProgrammer(newCore())
	for _, key := range []string{calcapi.KeyMemClear, calcapi.KeyMemRecall, calcapi.KeyMemAdd, calcapi.KeyMemSub, calcapi.KeyPlaces} {
		if tab.Press(key) {
			t.Errorf("%s pressed by the tab", key)
		}
	}
}

func TestProgrammerRewrapAndParentheses(t *testing.T) {
	c := programmer()
	c.Type("300+")
	progPress(c, calcapi.KeyWidth, calcapi.KeyWidth, calcapi.KeyWidth) // a byte: the 300 waiting is held in it
	c.Type("1=")
	if state := c.State(); state.Display != "45" {
		t.Errorf("300 + 1 after the byte: %q", state.Display)
	}
	c.Press(calcapi.KeyOpen) // after a result: a new expression
	c.Type("2+3)*2=")
	if state := c.State(); state.Display != "10" || state.Expression != "(2 + 3) × 2 =" {
		t.Errorf("( after a result: %q %q", state.Display, state.Expression)
	}
	c.Press(calcapi.KeyClear)
	c.Type("1+(")
	c.Press(calcapi.KeyClose) // nothing to close yet
	c.Press(calcapi.KeyEquals)
	if state := c.State(); state.Display != "1" || state.Error != "" {
		t.Errorf("1 + ( =: %q %q", state.Display, state.Error)
	}
}
