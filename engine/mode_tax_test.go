package engine

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/codemodify/office-calculator/calcapi"
)

func newTaxTest() (*Core, *Tax) {
	core := newCore()
	return core, newTax(core).(*Tax)
}

func taxFill(tab *Tax) calcapi.State {
	state := calcapi.State{Display: "0"}
	tab.Fill(&state)
	return state
}

func taxSection(t *testing.T, state calcapi.State, id string) calcapi.Section {
	t.Helper()
	if state.Panel == nil {
		t.Fatal("no panel")
	}
	for _, section := range state.Panel.Sections {
		if section.ID == id {
			return section
		}
	}
	t.Fatalf("no section %s", id)
	return calcapi.Section{}
}

func taxRow(t *testing.T, section calcapi.Section, label string) calcapi.Row {
	t.Helper()
	for _, row := range section.Rows {
		if row.Label == label {
			return row
		}
	}
	t.Fatalf("no row %s in %+v", label, section.Rows)
	return calcapi.Row{}
}

func taxFieldOf(t *testing.T, section calcapi.Section, id string) calcapi.Field {
	t.Helper()
	for _, field := range section.Fields {
		if field.ID == id {
			return field
		}
	}
	t.Fatalf("no field %s", id)
	return calcapi.Field{}
}

func mustSet(t *testing.T, tab *Tax, id, value string) {
	t.Helper()
	if err := tab.SetField(id, value); err != nil {
		t.Fatalf("SetField(%s, %s): %v", id, value, err)
	}
}

func mustAct(t *testing.T, tab *Tax, id string, index int) {
	t.Helper()
	if err := tab.Act(id, index); err != nil {
		t.Fatalf("Act(%s, %d): %v", id, index, err)
	}
}

func TestTaxInfo(t *testing.T) {
	_, tab := newTaxTest()
	info := tab.Info()
	if info.ID != calcapi.ModeTax || info.Title != "TAX" || info.Input != calcapi.InputForm {
		t.Errorf("info %+v", info)
	}
	count := 0
	for _, row := range info.Keypad.Rows {
		if len(row) != info.Keypad.Columns {
			t.Errorf("row %v is not %d wide", row, info.Keypad.Columns)
		}
		count += len(row)
	}
	if count != 15 || KeyFor(info.Keypad, "Enter") != calcapi.KeyEquals || KeyFor(info.Keypad, "Backspace") != calcapi.KeyBack {
		t.Errorf("keypad %+v", info.Keypad)
	}
}

func TestTaxSolve(t *testing.T) {
	cases := []struct {
		rate, amount, given      string
		net, tax, gross, display string
		strong, expression       string
		approximate              bool
	}{
		{"", "100", taxNet, "100.00", "20.00", "120.00", "120.00", "Gross", "100.00 net + 20%", false},
		{"Standard", "120", taxGross, "100.00", "20.00", "120.00", "100.00", "Net", "120.00 gross incl. 20%", false},
		{"Standard", "20", taxAmount, "100.00", "20.00", "120.00", "120.00", "Gross", "20.00 tax at 20%", false},
		{"Reduced", "105", taxGross, "100.00", "5.00", "105.00", "100.00", "Net", "105.00 gross incl. 5%", false},
		{"Reduced", "100", taxGross, "95.24", "4.76", "100.00", "95.24", "Net", "100.00 gross incl. 5%", true},
		{"Zero", "50", taxNet, "50.00", "0.00", "50.00", "50.00", "Gross", "50.00 net + 0%", false},
		{"Standard", "3 × 19.99", taxNet, "59.97", "11.99", "71.96", "71.96", "Gross", "59.97 net + 20%", true},
		{"Standard", "0.1 + 0.2", taxNet, "0.30", "0.06", "0.36", "0.36", "Gross", "0.30 net + 20%", false},
	}
	for _, c := range cases {
		_, tab := newTaxTest()
		mustSet(t, tab, "rate", c.rate)
		mustSet(t, tab, "amount", c.amount)
		mustSet(t, tab, "given", c.given)
		state := taxFill(tab)
		section := taxSection(t, state, "solve")
		for label, want := range map[string]string{"Net": c.net, "Tax": c.tax, "Gross": c.gross} {
			row := taxRow(t, section, label)
			if row.Value != want {
				t.Errorf("%s %s %s: %s %s, want %s", c.rate, c.amount, c.given, label, row.Value, want)
			}
			if row.Strong != (label == c.strong) {
				t.Errorf("%s %s %s: %s strong %v", c.rate, c.amount, c.given, label, row.Strong)
			}
		}
		if state.Display != c.display || state.Expression != c.expression || !state.Evaluated || state.Approximate != c.approximate {
			t.Errorf("%s %s %s: display %q expression %q evaluated %v approximate %v", c.rate, c.amount, c.given,
				state.Display, state.Expression, state.Evaluated, state.Approximate)
		}
		value, finished, ok := tab.Value()
		if !ok || !finished || tab.core.FormatPlaces(value, 2) != c.display {
			t.Errorf("%s %s %s: Value %v %v %v", c.rate, c.amount, c.given, value, finished, ok)
		}
	}
}

func TestTaxSolveExact(t *testing.T) {
	_, tab := newTaxTest()
	mustSet(t, tab, "rate", "Reduced")
	mustSet(t, tab, "amount", "100")
	mustSet(t, tab, "given", taxGross)
	value, _, _ := tab.Value()
	if !value.Exact() || value.Rat().String() != "2000/21" {
		t.Errorf("net of 100 gross at 5%% is %v, want 2000/21", value.Rat())
	}
	section := taxSection(t, taxFill(tab), "solve")
	if !taxRow(t, section, "Net").Approximate || !taxRow(t, section, "Tax").Approximate || taxRow(t, section, "Gross").Approximate {
		t.Errorf("approximate marks %+v", section.Rows)
	}
	if taxRow(t, section, "Rate").Value != "Reduced 5%" {
		t.Errorf("rate row %+v", taxRow(t, section, "Rate"))
	}
}

func TestTaxSolveProblems(t *testing.T) {
	_, tab := newTaxTest()
	state := taxFill(tab)
	if state.Display != "0" || state.Evaluated || len(taxSection(t, state, "solve").Rows) != 0 {
		t.Errorf("empty form shows %+v", state)
	}
	if _, _, ok := tab.Value(); ok {
		t.Error("an empty form has a value")
	}
	mustSet(t, tab, "amount", "1 +")
	state = taxFill(tab)
	if field := taxFieldOf(t, taxSection(t, state, "solve"), "amount"); field.Error == "" {
		t.Error("a broken amount shows no error")
	}
	if state.Display != "1 +" || state.Evaluated {
		t.Errorf("a broken amount displays %q", state.Display)
	}
	mustSet(t, tab, "amount", "10")
	mustSet(t, tab, "rate", "Zero")
	mustSet(t, tab, "given", taxAmount)
	if field := taxFieldOf(t, taxSection(t, taxFill(tab), "solve"), "amount"); field.Error == "" {
		t.Error("a tax amount at 0% shows no error")
	}
	if _, _, ok := tab.Value(); ok {
		t.Error("a tax amount at 0% has a value")
	}
	for id, value := range map[string]string{"given": "both", "rate": "Nope", "default": "", "line-rate": "Nope", "nothing": "1"} {
		if tab.SetField(id, value) == nil {
			t.Errorf("SetField(%s, %s) took it", id, value)
		}
	}
	if tab.Act("nothing", 0) == nil {
		t.Error("an unknown action ran")
	}
}

func TestTaxKeypad(t *testing.T) {
	core, tab := newTaxTest()
	for _, key := range []string{"1", "2", "3", ".", "4", ".", "5"} {
		if !tab.Press(key) {
			t.Fatalf("key %s not taken", key)
		}
	}
	if tab.amount != "123.45" {
		t.Errorf("typed %q", tab.amount)
	}
	tab.Press(calcapi.KeyBack)
	tab.Press(calcapi.KeyBack)
	tab.Press(calcapi.KeyBack)
	tab.Press(calcapi.KeyDoubleZero)
	if tab.amount != "12300" {
		t.Errorf("after back and 00: %q", tab.amount)
	}
	tab.Press(calcapi.KeyClear)
	tab.Press(calcapi.KeyPoint)
	tab.Press("5")
	if tab.amount != "0.5" {
		t.Errorf("a leading point: %q", tab.amount)
	}
	if tab.Press(calcapi.KeySin) {
		t.Error("sin taken")
	}
	tab.Press(calcapi.KeyClear)
	tab.Press("5")
	tab.Press("0")
	tab.Press(calcapi.KeyEquals)
	if len(core.tape) != 1 || core.tape[0].expression != "50.00 net + 20%" || core.Format(core.tape[0].value) != "60" || !core.tape[0].countsGT {
		t.Fatalf("tape %+v", core.tape)
	}
	if core.Format(core.GrandTotal()) != "60" {
		t.Errorf("GT %s", core.Format(core.GrandTotal()))
	}
	tab.Press("7") // a new amount after Enter
	if tab.amount != "7" {
		t.Errorf("after Enter: %q", tab.amount)
	}
	tab.Press(calcapi.KeyClear)
	tab.Press(calcapi.KeyEquals) // nothing to put onto the tape
	if len(core.tape) != 1 {
		t.Errorf("an empty amount went onto the tape")
	}
}

func TestTaxType(t *testing.T) {
	core, tab := newTaxTest()
	if !tab.Type("3 × 19.99=") {
		t.Fatal("not typed")
	}
	if tab.amount != "3×19.99" || len(core.tape) != 1 || core.Format(core.tape[0].value) != "71.964" {
		t.Errorf("amount %q tape %+v", tab.amount, core.tape)
	}
	if !tab.Type("+1") || tab.amount != "3×19.99+1" {
		t.Errorf("an operator goes on from the amount: %q", tab.amount)
	}
	if tab.Type("abc") {
		t.Error("letters typed")
	}
}

func TestTaxTake(t *testing.T) {
	_, tab := newTaxTest()
	for _, c := range []struct {
		value Number
		want  string
	}{
		{Int(250), "250"},
		{mustDivTax(Int(25), Int(2)), "12.5"},
		{mustDivTax(Int(1), Int(3)), "1/3"},
		{Neg(mustDivTax(Int(1), Int(8))), "-0.125"},
		{Float(1.5), "1.5"},
	} {
		tab.Take(c.value)
		if tab.amount != c.want {
			t.Errorf("Take %v: %q, want %q", c.value, tab.amount, c.want)
		}
		value, _ := Evaluate(tab.amount, Options{})
		if Format(value, calcapi.Auto, false) != Format(c.value, calcapi.Auto, false) {
			t.Errorf("%q reads back as %v", tab.amount, value)
		}
	}
	tab.Take(Int(10))
	tab.Press("4") // a value taken is typed over
	if tab.amount != "4" {
		t.Errorf("after Take: %q", tab.amount)
	}
}

func mustDivTax(a, b Number) Number {
	n, _ := Div(a, b)
	return n
}

func TestTaxRates(t *testing.T) {
	_, tab := newTaxTest()
	section := taxSection(t, taxFill(tab), "rates")
	if len(section.Table.Rows) != 3 || section.Table.Rows[0][0] != "Standard" || section.Table.Rows[0][1] != "20" || section.Table.RowAction == nil {
		t.Errorf("default rates %+v", section.Table)
	}
	if !strings.Contains(section.Note, "19") {
		t.Errorf("note %q", section.Note)
	}
	if taxFieldOf(t, section, "default").Value != "Standard" {
		t.Error("default is not Standard")
	}
	// errors
	if tab.Act("rate-add", 0) == nil {
		t.Error("a rate with no name added")
	}
	if taxFieldOf(t, taxSection(t, taxFill(tab), "rates"), "rate-name").Error == "" {
		t.Error("no name shows no error")
	}
	mustSet(t, tab, "rate-name", "standard")
	mustSet(t, tab, "rate-value", "19")
	if tab.Act("rate-add", 0) == nil {
		t.Error("a second rate named Standard added")
	}
	mustSet(t, tab, "rate-name", "Germany")
	mustSet(t, tab, "rate-value", "-1")
	if tab.Act("rate-add", 0) == nil {
		t.Error("a negative rate added")
	}
	if taxFieldOf(t, taxSection(t, taxFill(tab), "rates"), "rate-value").Error == "" {
		t.Error("a negative rate shows no error")
	}
	mustSet(t, tab, "rate-value", "19%")
	mustAct(t, tab, "rate-add", 0)
	mustSet(t, tab, "rate-name", "Germany reduced")
	mustSet(t, tab, "rate-value", "7")
	mustAct(t, tab, "rate-add", 0)
	section = taxSection(t, taxFill(tab), "rates")
	if len(section.Table.Rows) != 5 || section.Table.Rows[3][1] != "19" || taxFieldOf(t, section, "rate-name").Value != "" ||
		taxFieldOf(t, section, "rate-value").Error != "" {
		t.Errorf("after adding: %+v", section)
	}
	// the default is what Net · tax · gross and the invoice use unchosen
	mustSet(t, tab, "default", "germany")
	mustSet(t, tab, "amount", "100")
	state := taxFill(tab)
	if state.Display != "119.00" || taxFieldOf(t, taxSection(t, state, "solve"), "rate").Value != "Germany" {
		t.Errorf("default Germany: %s", state.Display)
	}
	if taxFieldOf(t, taxSection(t, state, "invoice"), "line-rate").Value != "Germany" {
		t.Error("the invoice does not take the default")
	}
	// removing the default makes the first the default
	mustSet(t, tab, "rate", "Germany reduced")
	mustAct(t, tab, "rate-remove", 4) // Germany reduced: the chosen rate goes back to the default
	mustAct(t, tab, "rate-remove", 3) // Germany: the default
	if tab.defaultRate != "Standard" || tab.rate != "" || taxFill(tab).Display != "120.00" {
		t.Errorf("after removing: default %s rate %s", tab.defaultRate, tab.rate)
	}
	if tab.Act("rate-remove", 9) == nil {
		t.Error("removed a rate that is not there")
	}
	mustAct(t, tab, "rate-remove", 0)
	mustAct(t, tab, "rate-remove", 0)
	if tab.Act("rate-remove", 0) == nil || len(tab.rates) != 1 {
		t.Error("removed the last rate")
	}
}

func TestTaxInvoice(t *testing.T) {
	core, tab := newTaxTest()
	if section := taxSection(t, taxFill(tab), "invoice"); section.Table != nil || len(section.Rows) != 0 {
		t.Errorf("an empty invoice shows %+v", section)
	}
	if tab.Act("line-add", 0) == nil {
		t.Error("a line with no price added")
	}
	if taxFieldOf(t, taxSection(t, taxFill(tab), "invoice"), "line-unit").Error == "" {
		t.Error("no price shows no error")
	}
	if tab.Act("invoice-tape", 0) == nil {
		t.Error("an empty invoice went onto the tape")
	}
	mustSet(t, tab, "line-description", "Widget")
	mustSet(t, tab, "line-quantity", "3")
	mustSet(t, tab, "line-unit", "10")
	mustAct(t, tab, "line-add", 0)
	if tab.lineQuantity != "1" || tab.lineUnit != "" || tab.lineDescription != "" {
		t.Errorf("the entry is not reset: %q %q %q", tab.lineDescription, tab.lineQuantity, tab.lineUnit)
	}
	mustSet(t, tab, "line-unit", "0.10")
	mustSet(t, tab, "line-rate", "Reduced")
	mustAct(t, tab, "line-add", 0)
	mustSet(t, tab, "line-description", "Pen")
	mustSet(t, tab, "line-quantity", "2")
	mustSet(t, tab, "line-unit", "1/3")
	mustSet(t, tab, "line-rate", "Standard")
	mustAct(t, tab, "line-add", 0)
	mustSet(t, tab, "line-quantity", "x")
	mustSet(t, tab, "line-unit", "1")
	if tab.Act("line-add", 0) == nil || taxFieldOf(t, taxSection(t, taxFill(tab), "invoice"), "line-quantity").Error == "" {
		t.Error("a broken quantity added")
	}
	section := taxSection(t, taxFill(tab), "invoice")
	want := [][]string{
		{"Widget", "3", "10.00", "30.00", "20%", "6.00", "36.00"},
		{"Line 2", "1", "0.10", "0.10", "5%", "≈ 0.01", "≈ 0.11"},
		{"Pen", "2", "≈ 0.33", "≈ 0.67", "20%", "≈ 0.13", "0.80"},
	}
	for index, row := range want {
		if strings.Join(section.Table.Rows[index], "|") != strings.Join(row, "|") {
			t.Errorf("line %d: %v, want %v", index, section.Table.Rows[index], row)
		}
	}
	// 30 + 0.1 + 2/3 net; 6 + 0.005 + 2/15 tax; 36.105 + 0.8 gross
	if footer := strings.Join(section.Table.Footer, "|"); footer != "Total|||≈ 30.77||≈ 6.14|≈ 36.91" {
		t.Errorf("footer %s", footer)
	}
	if row := taxRow(t, section, "Standard 20%"); row.Value != "net 30.67 · tax 6.13 · gross 36.80" || !row.Approximate {
		t.Errorf("Standard's totals %+v", row)
	}
	if row := taxRow(t, section, "Reduced 5%"); row.Value != "net 0.10 · tax 0.01 · gross 0.11" || !row.Approximate {
		t.Errorf("Reduced's totals %+v", row)
	}
	if row := taxRow(t, section, "Gross total"); row.Value != "36.91" || !row.Strong || !row.Approximate {
		t.Errorf("gross total %+v", row)
	}
	net, tax, gross := tab.totals()
	if net.Rat().String() != "923/30" || tax.Rat().String() != "3683/600" || gross.Rat().String() != "7381/200" {
		t.Errorf("exact totals %v %v %v", net.Rat(), tax.Rat(), gross.Rat())
	}
	// a rate edited later leaves the lines as they were
	mustAct(t, tab, "rate-remove", 1)
	if row := taxRow(t, taxSection(t, taxFill(tab), "invoice"), "Reduced 5%"); row.Value == "" {
		t.Error("a line lost its rate")
	}
	mustAct(t, tab, "line-remove", 1)
	if len(tab.lines) != 2 || tab.Act("line-remove", 5) == nil {
		t.Errorf("remove: %d lines", len(tab.lines))
	}
	mustAct(t, tab, "invoice-tape", 0)
	if len(core.tape) != 3 {
		t.Fatalf("tape %+v", core.tape)
	}
	if line := core.tape[0]; line.mark != "+" || line.expression != "Widget: 3 × 10.00 + 20%" || core.Format(line.value) != "36" || line.countsGT {
		t.Errorf("first line %+v", line)
	}
	if line := core.tape[2]; line.mark != "*" || line.items != 2 || !line.countsGT || line.value.Rat().String() != "184/5" ||
		line.expression != "Invoice: net 30.67 + tax 6.13" {
		t.Errorf("total line %+v %v", line, line.value.Rat())
	}
	if core.GrandTotal().Rat().String() != "184/5" {
		t.Errorf("GT %v", core.GrandTotal().Rat())
	}
	mustAct(t, tab, "invoice-clear", 0)
	if len(tab.lines) != 0 {
		t.Error("not cleared")
	}
}

func TestTaxSaveRestore(t *testing.T) {
	_, tab := newTaxTest()
	mustSet(t, tab, "rate-name", "Germany")
	mustSet(t, tab, "rate-value", "19")
	mustAct(t, tab, "rate-add", 0)
	mustSet(t, tab, "default", "Germany")
	mustSet(t, tab, "rate", "Reduced")
	mustSet(t, tab, "amount", "1/3")
	mustSet(t, tab, "given", taxGross)
	mustSet(t, tab, "line-description", "Pen")
	mustSet(t, tab, "line-unit", "1/3")
	mustAct(t, tab, "line-add", 0)
	data := tab.Save()

	_, back := newTaxTest()
	back.Restore(data)
	if len(back.rates) != 4 || back.rates[3].name != "Germany" || back.defaultRate != "Germany" || back.rate != "Reduced" ||
		back.amount != "1/3" || back.given != taxGross || len(back.lines) != 1 {
		t.Fatalf("restored %+v", back)
	}
	if line := back.lines[0]; line.description != "Pen" || line.unit.Rat().String() != "1/3" || line.rateName != "Germany" || line.rate.Rat().String() != "19/1" {
		t.Errorf("line %+v", line)
	}
	if string(back.Save()) != string(data) {
		t.Errorf("round trip:\n%s\n%s", data, back.Save())
	}
	a, b := taxFill(tab), taxFill(back)
	ja, _ := json.Marshal(a)
	jb, _ := json.Marshal(b)
	if string(ja) != string(jb) {
		t.Errorf("restored tab shows otherwise:\n%s\n%s", ja, jb)
	}

	// nothing kept, garbage, and bad parts
	for _, kept := range []string{"", "null", "garbage", `{"rates":[]}`, `{"rates":"x"}`} {
		_, fresh := newTaxTest()
		fresh.Restore(json.RawMessage(kept))
		if len(fresh.rates) != 3 || fresh.defaultRate != "Standard" || fresh.given != taxNet {
			t.Errorf("Restore(%q): %+v", kept, fresh)
		}
	}
	_, odd := newTaxTest()
	odd.Restore(json.RawMessage(`{"rates":[{"name":"A","rate":"r:10"},{"name":"a","rate":"r:5"},{"name":"","rate":"r:1"},{"name":"B","rate":"x"},{"name":"C","rate":"r:-1"}],
		"default":"nope","rate":"nope","given":"nope","lines":[{"quantity":"r:1","unit":"bad","rateName":"A","rate":"r:10"}]}`))
	if len(odd.rates) != 1 || odd.defaultRate != "A" || odd.rate != "" || odd.given != taxNet || len(odd.lines) != 0 {
		t.Errorf("odd restore %+v", odd)
	}
}

func TestTaxInCalculator(t *testing.T) {
	c := newAdvanced()
	if !c.SetMode(calcapi.ModeTax) {
		t.Fatal("no TAX tab")
	}
	c.Type("80")
	state := c.State()
	if state.Display != "96.00" || state.Expression != "80.00 net + 20%" || state.Panel == nil || len(state.Panel.Sections) != 3 {
		t.Errorf("state %q %q", state.Display, state.Expression)
	}
	found := false
	for _, mark := range state.Indicators {
		found = found || mark == "TAX 20%"
	}
	if !found {
		t.Errorf("indicators %v", state.Indicators)
	}
	c.Press(calcapi.KeyEquals)
	if state := c.State(); len(state.Tape) != 1 || state.Tape[0].Result != "96" || state.Tape[0].Mode != calcapi.ModeTax {
		t.Errorf("tape %+v", state.Tape)
	}
}
