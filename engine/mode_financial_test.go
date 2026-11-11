package engine

import (
	"encoding/json"
	"math"
	"strings"
	"testing"

	"github.com/codemodify/office-calculator/calcapi"
)

func newFinancialTest(t *testing.T) *Financial {
	t.Helper()
	return newFinancial(newCore()).(*Financial)
}

func financialSet(t *testing.T, tab *Financial, fields map[string]string) {
	t.Helper()
	for id, value := range fields {
		if err := tab.SetField(id, value); err != nil {
			t.Fatalf("SetField(%s, %s): %v", id, value, err)
		}
	}
}

func financialFill(tab *Financial) calcapi.State {
	state := calcapi.State{Display: "0"}
	tab.Fill(&state)
	return state
}

func financialRow(t *testing.T, state calcapi.State, label string) calcapi.Row {
	t.Helper()
	for _, section := range state.Panel.Sections {
		for _, row := range section.Rows {
			if row.Label == label {
				return row
			}
		}
	}
	t.Fatalf("no row %q in %+v", label, state.Panel.Sections)
	return calcapi.Row{}
}

func financialField(t *testing.T, state calcapi.State, id string) calcapi.Field {
	t.Helper()
	for _, section := range state.Panel.Sections {
		for _, field := range section.Fields {
			if field.ID == id {
				return field
			}
		}
	}
	t.Fatalf("no field %q", id)
	return calcapi.Field{}
}

func near(t *testing.T, what string, got Number, want, tolerance float64) {
	t.Helper()
	if math.Abs(got.Float64()-want) > tolerance {
		t.Errorf("%s = %v, want %v", what, got.Float64(), want)
	}
}

func TestFinancialInfo(t *testing.T) {
	info := newFinancialTest(t).Info()
	if info.ID != calcapi.ModeFinancial || info.Input != calcapi.InputForm || len(info.Keypad.Rows) != 0 {
		t.Errorf("info %+v", info)
	}
	tab := newFinancialTest(t)
	if tab.Press(calcapi.KeyAdd) || tab.Type("1") {
		t.Error("a form takes no keys")
	}
	if _, _, ok := tab.Value(); ok {
		t.Error("a value before anything is worked out")
	}
}

func TestFinancialPMT(t *testing.T) {
	tab := newFinancialTest(t)
	financialSet(t, tab, map[string]string{"n": "30×12", "iy": "6", "pv": "100000"})
	if err := tab.Act("compute-pmt", 0); err != nil {
		t.Fatal(err)
	}
	value, finished, ok := tab.Value()
	if !ok || !finished {
		t.Fatal("no finished value")
	}
	near(t, "PMT", value, -599.5505251527569, 1e-9)
	if !value.Exact() {
		t.Error("PMT for a whole N and an exact rate is exact")
	}
	state := financialFill(tab)
	if state.Display != "−599.55" || !state.Approximate || !state.Evaluated || state.Expression != "PMT =" {
		t.Errorf("display %q approximate %v expression %q", state.Display, state.Approximate, state.Expression)
	}
	if row := financialRow(t, state, "PMT"); !row.Strong || row.Value != "−599.55" {
		t.Errorf("row %+v", row)
	}
	if got := financialRow(t, state, "Total of payments").Value; got != "215,838.19" {
		t.Errorf("total paid %s", got)
	}
	if got := financialRow(t, state, "Total interest").Value; got != "115,838.19" {
		t.Errorf("total interest %s", got)
	}
	if field := financialField(t, state, "pmt"); field.Value != "-599.55" { // to the cent; the exact value is kept
		t.Errorf("pmt field %q", field.Value)
	}
	// on the tape
	if len(tab.core.tape) != 1 || tab.core.tape[0].expression != "TVM PMT" {
		t.Errorf("tape %+v", tab.core.tape)
	}

	// paid at the beginning of each period
	financialSet(t, tab, map[string]string{"timing": "begin"})
	if err := tab.Act("compute-pmt", 0); err != nil {
		t.Fatal(err)
	}
	value, _, _ = tab.Value()
	near(t, "PMT BGN", value, -596.5676867191612, 1e-9)
	if state := financialFill(tab); !strings.Contains(strings.Join(state.Indicators, " "), "BGN") {
		t.Errorf("indicators %v", state.Indicators)
	}
}

func TestFinancialFVAndPV(t *testing.T) {
	tab := newFinancialTest(t)
	financialSet(t, tab, map[string]string{"n": "120", "iy": "5", "pmt": "-100"})
	if err := tab.Act("compute-fv", 0); err != nil {
		t.Fatal(err)
	}
	value, _, _ := tab.Value()
	near(t, "FV", value, 15528.22794456672, 1e-8)
	if got := financialFill(tab).Display; got != "15,528.23" {
		t.Errorf("display %s", got)
	}

	tab = newFinancialTest(t)
	financialSet(t, tab, map[string]string{"n": "60", "iy": "4", "pmt": "-500"})
	if err := tab.Act("compute-pv", 0); err != nil {
		t.Fatal(err)
	}
	value, _, _ = tab.Value()
	near(t, "PV", value, 27149.534450617477, 1e-8)
}

func TestFinancialZeroInterest(t *testing.T) {
	tab := newFinancialTest(t)
	financialSet(t, tab, map[string]string{"n": "10", "pv": "1000"})
	if err := tab.Act("compute-pmt", 0); err != nil {
		t.Fatal(err)
	}
	if state := financialFill(tab); state.Display != "−100.00" || state.Approximate {
		t.Errorf("display %q approximate %v", state.Display, state.Approximate)
	}
	if err := tab.Act("compute-fv", 0); err != nil {
		t.Fatal(err)
	}
	if value, _, _ := tab.Value(); !value.IsZero() {
		t.Errorf("FV %v", value.Float64())
	}
	if err := tab.Act("compute-n", 0); err != nil {
		t.Fatal(err)
	}
	if state := financialFill(tab); state.Display != "10" || state.Approximate {
		t.Errorf("N %q approximate %v", state.Display, state.Approximate)
	}
	if err := tab.Act("compute-iy", 0); err != nil {
		t.Fatal(err)
	}
	if state := financialFill(tab); state.Display != "0" || state.Approximate {
		t.Errorf("I/Y %q approximate %v", state.Display, state.Approximate)
	}
	if err := tab.Act("compute-pv", 0); err != nil {
		t.Fatal(err)
	}
	if value, _, _ := tab.Value(); value.Float64() != 1000 {
		t.Errorf("PV %v", value.Float64())
	}
}

func TestFinancialNAndIY(t *testing.T) {
	tab := newFinancialTest(t)
	financialSet(t, tab, map[string]string{"iy": "6", "pv": "100000", "pmt": "-599.5505251527569"})
	if err := tab.Act("compute-n", 0); err != nil {
		t.Fatal(err)
	}
	state := financialFill(tab)
	if state.Display != "360" || !state.Approximate {
		t.Errorf("N %q approximate %v", state.Display, state.Approximate)
	}
	if got := financialField(t, state, "n").Value; got != "360" {
		t.Errorf("n field %q", got)
	}

	financialSet(t, tab, map[string]string{"n": "360", "iy": "", "pmt": "-599.55"})
	if err := tab.Act("compute-iy", 0); err != nil {
		t.Fatal(err)
	}
	value, _, _ := tab.Value()
	near(t, "I/Y", value, 6, 1e-4)
	if state := financialFill(tab); !state.Approximate || state.Expression != "I/Y =" {
		t.Errorf("approximate %v expression %q", state.Approximate, state.Expression)
	}

	// a savings plan: 100 a month for 10 years comes to 15,528.23
	tab = newFinancialTest(t)
	financialSet(t, tab, map[string]string{"n": "120", "pmt": "-100", "fv": "15528.22794456672"})
	if err := tab.Act("compute-iy", 0); err != nil {
		t.Fatal(err)
	}
	value, _, _ = tab.Value()
	near(t, "savings I/Y", value, 5, 1e-6)

	// in begin mode too
	tab = newFinancialTest(t)
	financialSet(t, tab, map[string]string{"n": "360", "pv": "100000", "pmt": "-596.5676867191612", "timing": "begin"})
	if err := tab.Act("compute-iy", 0); err != nil {
		t.Fatal(err)
	}
	value, _, _ = tab.Value()
	near(t, "BGN I/Y", value, 6, 1e-6)
	if err := tab.Act("compute-n", 0); err != nil {
		t.Fatal(err)
	}
	value, _, _ = tab.Value()
	near(t, "BGN N", value, 360, 1e-6)
}

func TestFinancialTVMErrors(t *testing.T) {
	tab := newFinancialTest(t)
	// money in with no money out: no rate makes it agree
	financialSet(t, tab, map[string]string{"n": "10", "pv": "1000", "pmt": "100"})
	if err := tab.Act("compute-iy", 0); err == nil {
		t.Error("I/Y with no change of sign")
	}
	if err := tab.Act("compute-n", 0); err == nil {
		t.Error("N with no change of sign")
	}
	if state := financialFill(tab); state.Error == "" {
		t.Error("no error shown")
	}
	financialSet(t, tab, map[string]string{"pv": "1000 +"})
	state := financialFill(tab)
	if state.Error != "" {
		t.Error("the error stays after a field is set")
	}
	if financialField(t, state, "pv").Error == "" {
		t.Error("no field error")
	}
	if err := tab.Act("compute-pmt", 0); err != errFinancialFields {
		t.Errorf("compute with a bad field: %v", err)
	}
	// the field computed may hold anything
	if err := tab.Act("compute-pv", 0); err != nil {
		t.Errorf("compute-pv over a bad pv: %v", err)
	}
	financialSet(t, tab, map[string]string{"py": "0"})
	if err := tab.Act("compute-fv", 0); err == nil {
		t.Error("P/Y 0")
	}
	if err := tab.Act("compute-nothing", 0); err == nil {
		t.Error("an unknown action")
	}
	if err := tab.SetField("nothing", "1"); err == nil {
		t.Error("an unknown field")
	}
	if err := tab.SetField("timing", "sometimes"); err == nil {
		t.Error("an unknown timing")
	}
	if err := tab.SetField("calculator", "bonds"); err == nil {
		t.Error("an unknown calculator")
	}
	if err := tab.Act("clear", 0); err != nil {
		t.Fatal(err)
	}
	if len(tab.values) != 0 || tab.solved != "" {
		t.Errorf("clear left %v %q", tab.values, tab.solved)
	}
}

func TestFinancialAmortisation(t *testing.T) {
	tab := newFinancialTest(t)
	financialSet(t, tab, map[string]string{"calculator": financialAmortise, "pv": "1000", "iy": "12", "n": "12"})
	state := financialFill(tab)
	section := state.Panel.Sections[1]
	if section.Table == nil || len(section.Table.Rows) != 12 {
		t.Fatalf("table %+v", section.Table)
	}
	first := section.Table.Rows[0]
	if strings.Join(first, " ") != "1 88.85 10.00 78.85 921.15" {
		t.Errorf("first row %v", first)
	}
	last := section.Table.Rows[11]
	if last[4] != "0.00" {
		t.Errorf("last row %v", last)
	}
	footer := section.Table.Footer
	if footer[0] != "Total" || footer[3] != "1,000.00" {
		t.Errorf("footer %v", footer)
	}
	if footer[1] != financialRow(t, state, "Total paid").Value || footer[2] != financialRow(t, state, "Total interest").Value {
		t.Errorf("footer %v against rows", footer)
	}
	if state.Display != "88.85" || state.Approximate || state.Expression != "Payment =" {
		t.Errorf("display %q approximate %v expression %q", state.Display, state.Approximate, state.Expression)
	}
	value, finished, ok := tab.Value()
	if !ok || !finished || value.Float64() != 88.85 {
		t.Errorf("value %v %v %v", value.Float64(), finished, ok)
	}

	// the PMT the TVM worked out is the one used
	financialSet(t, tab, map[string]string{"pmt": "-100"})
	if got := financialFill(tab).Panel.Sections[1].Table.Rows[0][1]; got != "100.00" {
		t.Errorf("payment %s", got)
	}

	// at most 360 rows
	financialSet(t, tab, map[string]string{"pmt": "", "n": "480", "pv": "200000", "iy": "5"})
	section = financialFill(tab).Panel.Sections[1]
	if len(section.Table.Rows) != financialMaxRows || !strings.Contains(section.Note, "of 480") {
		t.Errorf("rows %d note %q", len(section.Table.Rows), section.Note)
	}

	// N must be whole
	financialSet(t, tab, map[string]string{"n": "12.5"})
	state = financialFill(tab)
	if financialField(t, state, "n").Error == "" || state.Panel.Sections[1].Table != nil {
		t.Error("a part payment")
	}
	if _, _, ok := tab.Value(); ok {
		t.Error("a value with a bad field")
	}
}

func TestFinancialAmortisationBegin(t *testing.T) {
	tab := newFinancialTest(t)
	financialSet(t, tab, map[string]string{"calculator": financialAmortise, "pv": "1000", "iy": "12", "n": "12", "timing": "begin"})
	section := financialFill(tab).Panel.Sections[1]
	if first := section.Table.Rows[0]; first[2] != "0.00" || first[1] != first[3] {
		t.Errorf("first row %v", first)
	}
	if last := section.Table.Rows[11]; last[4] != "0.00" {
		t.Errorf("last row %v", last)
	}
}

func TestFinancialInterest(t *testing.T) {
	tab := newFinancialTest(t)
	financialSet(t, tab, map[string]string{"calculator": financialInterest, "principal": "1000", "annualRate": "5%", "years": "10", "compounding": "1"})
	state := financialFill(tab)
	if got := financialRow(t, state, "Simple interest"); got.Value != "500.00" || got.Approximate {
		t.Errorf("simple %+v", got)
	}
	if got := financialRow(t, state, "Simple: final amount").Value; got != "1,500.00" {
		t.Errorf("simple amount %s", got)
	}
	if got := financialRow(t, state, "Compound: final amount"); got.Value != "1,628.89" || !got.Strong {
		t.Errorf("compound %+v", got)
	}
	if got := financialRow(t, state, "Compound interest").Value; got != "628.89" {
		t.Errorf("compound interest %s", got)
	}
	if got := financialRow(t, state, "Effective annual rate (APY)").Value; got != "5%" {
		t.Errorf("APY %s", got)
	}
	value, _, _ := tab.Value()
	near(t, "yearly", value, 1628.894626777442, 1e-9)
	if !value.Exact() {
		t.Error("compounding a whole number of times is exact")
	}

	financialSet(t, tab, map[string]string{"compounding": "12"})
	state = financialFill(tab)
	value, _, _ = tab.Value()
	near(t, "monthly", value, 1647.00949769028, 1e-9)
	if got := financialRow(t, state, "Effective annual rate (APY)").Value; got != "5.116189788173%" {
		t.Errorf("APY monthly %s", got)
	}
	if state.Display != "1,647.01" || !state.Approximate {
		t.Errorf("display %q", state.Display)
	}

	financialSet(t, tab, map[string]string{"compounding": "continuous"})
	value, _, _ = tab.Value()
	near(t, "continuous", value, 1648.7212707001281, 1e-9)

	if err := tab.SetField("compounding", "weekly"); err == nil {
		t.Error("an unknown compounding")
	}
	financialSet(t, tab, map[string]string{"years": "ten"})
	if financialField(t, financialFill(tab), "years").Error == "" {
		t.Error("no field error")
	}

	// Take fills the principal
	tab.Take(Int(2000))
	financialSet(t, tab, map[string]string{"years": "1", "compounding": "1"})
	value, _, _ = tab.Value()
	if value.Float64() != 2100 {
		t.Errorf("after Take %v", value.Float64())
	}
}

func TestFinancialCashFlows(t *testing.T) {
	tab := newFinancialTest(t)
	financialSet(t, tab, map[string]string{"calculator": financialCashFlow, "flows": "-1000, 300 400;500", "discount": "10"})
	state := financialFill(tab)
	npv, _, ok := tab.Value()
	if !ok || !npv.Exact() {
		t.Fatal("NPV not exact")
	}
	near(t, "NPV", npv, -21.03681442524413, 1e-9)
	if row := financialRow(t, state, "NPV"); row.Value != "−21.04" || !row.Strong || !row.Approximate {
		t.Errorf("NPV row %+v", row)
	}
	if state.Display != "−21.04" {
		t.Errorf("display %s", state.Display)
	}
	irr := financialRow(t, state, "IRR")
	if !irr.Approximate || !strings.HasPrefix(irr.Value, "8.896") {
		t.Errorf("IRR %+v", irr)
	}
	rate, _ := financialIRR([]Number{Int(-1000), Int(300), Int(400), Int(500)})
	if check, _ := financialNPV([]Number{Int(-1000), Int(300), Int(400), Int(500)}, Percent(rate)); math.Abs(check.Float64()) > 1e-6 {
		t.Errorf("NPV at the IRR %v", check.Float64())
	}
	if got := financialRow(t, state, "Payback period").Value; got != "2.6 periods" {
		t.Errorf("payback %s", got)
	}
	if got := financialRow(t, state, "Net total (undiscounted)").Value; got != "200.00" {
		t.Errorf("net %s", got)
	}

	// no change of sign: no IRR, said on the field
	financialSet(t, tab, map[string]string{"flows": "100 200"})
	state = financialFill(tab)
	if financialField(t, state, "flows").Error == "" {
		t.Error("IRR without a change of sign")
	}
	if got := financialRow(t, state, "Payback period").Value; got != "0 periods" {
		t.Errorf("payback %s", got)
	}
	financialSet(t, tab, map[string]string{"flows": "-100 20"})
	if got := financialRow(t, financialFill(tab), "Payback period").Value; got != "never" {
		t.Errorf("payback %s", got)
	}
	financialSet(t, tab, map[string]string{"flows": "-100 abc"})
	if financialField(t, financialFill(tab), "flows").Error == "" {
		t.Error("a bad flow")
	}

	// Take adds a flow
	financialSet(t, tab, map[string]string{"flows": "-100", "discount": "0"})
	tab.Take(Int(150))
	if got := tab.values["flows"]; got != "-100, 150" {
		t.Errorf("flows %q", got)
	}
	if value, _, _ := tab.Value(); value.Float64() != 50 {
		t.Errorf("NPV at 0 %v", value.Float64())
	}
}

func TestFinancialTakeAndSwitch(t *testing.T) {
	tab := newFinancialTest(t)
	tab.Take(Int(5000))
	if got := tab.values["pv"]; got != "5000" {
		t.Errorf("pv %q", got)
	}
	state := financialFill(tab)
	if state.Panel.Sections[0].Fields[0].ID != "calculator" || len(state.Panel.Sections[0].Fields[0].Options) != 4 {
		t.Errorf("selector %+v", state.Panel.Sections[0])
	}
	if state.Display != "0" || state.Evaluated {
		t.Errorf("display before any result %q", state.Display)
	}
	if len(state.Panel.Sections[1].Actions) != 6 {
		t.Errorf("actions %+v", state.Panel.Sections[1].Actions)
	}
	// carried to the tab through the calculator
	calculator := newAdvanced()
	calculator.SetMode(calcapi.ModeFinancial)
	if err := calculator.SetField("pv", "1000"); err != nil {
		t.Fatal(err)
	}
	if err := calculator.SetField("n", "10"); err != nil {
		t.Fatal(err)
	}
	if err := calculator.Act("compute-pmt", 0); err != nil {
		t.Fatal(err)
	}
	if got := calculator.State().Display; got != "−100.00" {
		t.Errorf("calculator display %s", got)
	}
}

func TestFinancialSaveRestore(t *testing.T) {
	tab := newFinancialTest(t)
	financialSet(t, tab, map[string]string{"n": "360", "iy": "6", "pv": "100000", "timing": "begin", "principal": "1", "flows": "-1, 2"})
	if err := tab.Act("compute-pmt", 0); err != nil {
		t.Fatal(err)
	}
	financialSet(t, tab, map[string]string{"calculator": financialAmortise})
	data := tab.Save()

	restored := newFinancialTest(t)
	restored.Restore(data)
	if restored.calculator != financialAmortise || restored.solved != "pmt" || restored.values["timing"] != "begin" ||
		restored.values["flows"] != "-1, 2" || restored.values["principal"] != "1" {
		t.Errorf("restored %+v", restored)
	}
	if got, want := restored.exact["pmt"], tab.exact["pmt"]; got.Rat() == nil || got.Rat().Cmp(want.Rat()) != 0 {
		t.Error("the PMT is not kept exactly")
	}
	if got, want := restored.answer, tab.answer; got.Rat() == nil || got.Rat().Cmp(want.Rat()) != 0 {
		t.Error("the answer is not kept")
	}
	before, after := financialFill(tab), financialFill(restored)
	a, _ := json.Marshal(before.Panel)
	b, _ := json.Marshal(after.Panel)
	if string(a) != string(b) || before.Display != after.Display {
		t.Error("the restored tab shows otherwise")
	}

	for _, garbage := range []string{"", "null", "{", `{"calculator":"bonds","values":{"nothing":"1","timing":"never"},"exact":{"pv":"x"},"solved":"zz","answer":"r:1"}`} {
		fresh := newFinancialTest(t)
		fresh.Restore(json.RawMessage(garbage))
		if fresh.calculator != financialTVM || len(fresh.values) != 0 || len(fresh.exact) != 0 || fresh.solved != "" {
			t.Errorf("%q restored %+v", garbage, fresh)
		}
		financialFill(fresh)
	}
	newFinancialTest(t).Restore(nil)
}
