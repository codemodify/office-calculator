package engine

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/codemodify/office-calculator/calcapi"
)

// currencyTest is a Currency tab on a core whose clock is 2026-11-03.
func currencyTest(t *testing.T) (*Currency, *Core) {
	t.Helper()
	core := newCore()
	core.now = func() time.Time { return time.Date(2026, 11, 3, 10, 0, 0, 0, time.UTC) }
	return newCurrency(core).(*Currency), core
}

var currencyECB = map[string]string{"USD": "1.0832", "JPY": "162.47", "GBP": "0.83648", "CHF": "0.9418", "ISK": "149.10"}

func currencyFill(tab *Currency) calcapi.State {
	state := calcapi.State{Display: "0"}
	tab.Fill(&state)
	return state
}

func currencyRow(t *testing.T, state calcapi.State, section, label string) calcapi.Row {
	t.Helper()
	for _, s := range state.Panel.Sections {
		if s.ID != section {
			continue
		}
		for _, row := range s.Rows {
			if row.Label == label {
				return row
			}
		}
	}
	t.Fatalf("no row %q in %q: %+v", label, section, state.Panel)
	return calcapi.Row{}
}

func currencySection(t *testing.T, state calcapi.State, id string) calcapi.Section {
	t.Helper()
	for _, s := range state.Panel.Sections {
		if s.ID == id {
			return s
		}
	}
	t.Fatalf("no section %q", id)
	return calcapi.Section{}
}

func currencyField(t *testing.T, state calcapi.State, id string) calcapi.Field {
	t.Helper()
	for _, s := range state.Panel.Sections {
		for _, field := range s.Fields {
			if field.ID == id {
				return field
			}
		}
	}
	t.Fatalf("no field %q", id)
	return calcapi.Field{}
}

func currencyHas(list []string, value string) bool {
	for _, item := range list {
		if item == value {
			return true
		}
	}
	return false
}

func TestCurrencyInfo(t *testing.T) {
	tab, _ := currencyTest(t)
	info := tab.Info()
	if info.ID != calcapi.ModeCurrency || info.Input != calcapi.InputForm || info.Keypad.Columns != 4 {
		t.Fatalf("%+v", info)
	}
	keys := map[string]bool{}
	for _, row := range info.Keypad.Rows {
		if len(row) != info.Keypad.Columns {
			t.Errorf("a row of %d keys", len(row))
		}
		for _, key := range row {
			keys[key.ID] = true
		}
	}
	for _, id := range []string{"0", "9", calcapi.KeyDoubleZero, calcapi.KeyPoint, calcapi.KeyBack, calcapi.KeyClear, currencySwap, calcapi.KeyEquals} {
		if !keys[id] {
			t.Errorf("no key %q", id)
		}
	}
}

func TestCurrencyNoRates(t *testing.T) {
	tab, _ := currencyTest(t)
	tab.Type("1250")
	state := currencyFill(tab)
	if state.Display != "0" || state.Evaluated {
		t.Errorf("display %q", state.Display)
	}
	if state.Notice != "No rates yet: Update rates, or set one by hand" {
		t.Errorf("notice %q", state.Notice)
	}
	if row := currencyRow(t, state, "convert", "Rates"); !strings.HasPrefix(row.Value, "No rates yet") {
		t.Errorf("row %q", row.Value)
	}
	if state = currencyFill(tab); state.Notice != "" {
		t.Errorf("the notice again: %q", state.Notice)
	}
	if value, finished, ok := tab.Value(); !ok || finished || value.Rat().Cmp(Int(1250).Rat()) != 0 {
		t.Errorf("value %v %v %v", value, finished, ok)
	}
	if err := tab.Act("update", 0); !errors.Is(err, ErrNeedsRates) {
		t.Errorf("update: %v", err)
	}
	if err := tab.SetField("to", "GBP"); err == nil {
		t.Error("GBP chosen with no rate")
	}
	if err := tab.SetField("to", "XYZ"); err == nil {
		t.Error("XYZ chosen")
	}
}

func TestCurrencyConvert(t *testing.T) {
	tab, core := currencyTest(t)
	tab.SetRates("2026-11-02", "European Central Bank", currencyECB)
	tab.Type("1250")
	state := currencyFill(tab)
	if state.Notice != "rates of 2026-11-02 (European Central Bank)" {
		t.Errorf("notice %q", state.Notice)
	}
	// 1250 × 1.0832 = 1354 exactly
	if state.Display != "1,354.00" || state.Approximate || !state.Evaluated {
		t.Errorf("display %q approximate %v", state.Display, state.Approximate)
	}
	if state.Expression != "1,250.00 EUR =" {
		t.Errorf("expression %q", state.Expression)
	}
	if !currencyHas(state.Indicators, "EUR→USD") || currencyHas(state.Indicators, "STALE") {
		t.Errorf("indicators %v", state.Indicators)
	}
	if row := currencyRow(t, state, "convert", "Result"); row.Value != "1,354.00 USD" || !row.Strong {
		t.Errorf("result %+v", row)
	}
	if row := currencyRow(t, state, "convert", "Rate"); row.Value != "1 EUR = 1.0832 USD" || row.Approximate {
		t.Errorf("rate %+v", row)
	}
	// 1 ÷ 1.0832 = 0.923190546…
	if row := currencyRow(t, state, "convert", "Inverse"); row.Value != "1 USD = 0.923191 EUR" || !row.Approximate {
		t.Errorf("inverse %+v", row)
	}
	if row := currencyRow(t, state, "convert", "Source"); row.Value != "rates of 2026-11-02 (European Central Bank)" {
		t.Errorf("source %+v", row)
	}
	value, finished, ok := tab.Value()
	if !ok || !finished || value.Rat().Cmp(Int(1354).Rat()) != 0 {
		t.Errorf("value %v %v %v", value, finished, ok)
	}

	// a cross rate, exact: 100 USD in JPY = 100 × 162.47 ÷ 1.0832 = 14,999.0768…; the yen has no decimals
	tab.Press(calcapi.KeyClear)
	tab.Type("100")
	if err := tab.SetField("from", "usd"); err != nil {
		t.Fatal(err)
	}
	if err := tab.SetField("to", "JPY"); err != nil {
		t.Fatal(err)
	}
	state = currencyFill(tab)
	if state.Display != "14,999" || !state.Approximate {
		t.Errorf("JPY %q %v", state.Display, state.Approximate)
	}
	value, _, _ = tab.Value()
	want, _ := Div(Int(16247), currencyNumber(t, "1.0832"))
	if value.Rat().Cmp(want.Rat()) != 0 {
		t.Errorf("cross rate not exact: %v", value.Rat())
	}
	if state.Expression != "100.00 USD =" {
		t.Errorf("expression %q", state.Expression)
	}

	// Enter onto the tape, not into GT; the next digit starts anew
	tab.Press(calcapi.KeyEquals)
	if len(core.tape) != 1 || core.tape[0].expression != "100.00 USD in JPY" || core.tape[0].countsGT {
		t.Fatalf("tape %+v", core.tape)
	}
	tab.Press("5")
	if tab.amount != "5" {
		t.Errorf("after Enter: %q", tab.amount)
	}

	// swap, by key and by action
	tab.Press(currencySwap)
	if tab.from != "JPY" || tab.to != "USD" {
		t.Errorf("swap: %s %s", tab.from, tab.to)
	}
	if err := tab.Act(currencySwap, 0); err != nil || tab.from != "USD" {
		t.Errorf("swap action: %v %s", err, tab.from)
	}
}

func currencyNumber(t *testing.T, text string) Number {
	t.Helper()
	n, ok := ParseNumber(text)
	if !ok {
		t.Fatalf("%q", text)
	}
	return n
}

func TestCurrencyKeypad(t *testing.T) {
	tab, _ := currencyTest(t)
	for _, key := range []string{"0", "0", "1", "2", calcapi.KeyDoubleZero, calcapi.KeyPoint, "5", calcapi.KeyPoint, "0"} {
		tab.Press(key)
	}
	if tab.amount != "1200.50" {
		t.Errorf("%q", tab.amount)
	}
	tab.Press(calcapi.KeyBack)
	tab.Press(calcapi.KeyBack)
	if tab.amount != "1200." {
		t.Errorf("back: %q", tab.amount)
	}
	tab.Press(calcapi.KeyClear)
	tab.Press(calcapi.KeyPoint)
	if tab.amount != "0." {
		t.Errorf("point first: %q", tab.amount)
	}
	if tab.Press(calcapi.KeySin) {
		t.Error("sin taken")
	}
	if tab.Type("12a") || tab.amount != "0." {
		t.Errorf("letters typed: %q", tab.amount)
	}
	tab.Press(calcapi.KeyClear)
	if !tab.Type("1,5") || tab.amount != "1.5" {
		t.Errorf("comma: %q", tab.amount)
	}
}

func TestCurrencyAmountExpression(t *testing.T) {
	tab, _ := currencyTest(t)
	tab.SetRates("2026-11-02", "European Central Bank", currencyECB)
	if err := tab.SetField("amount", "1000 + 25%"); err != nil {
		t.Fatal(err)
	}
	if state := currencyFill(tab); state.Display != "1,354.00" {
		t.Errorf("1000 + 25%%: %q", state.Display)
	}
	// typed digits append to the expression
	tab.SetField("amount", "2*")
	tab.Press("3")
	if state := currencyFill(tab); tab.amount != "2*3" || state.Expression != "6.00 EUR =" {
		t.Errorf("%q %q", tab.amount, state.Expression)
	}
	tab.SetField("amount", "2 ÷ 0")
	state := currencyFill(tab)
	if currencyField(t, state, "amount").Error == "" || state.Display != "0" {
		t.Errorf("no error: %+v %q", currencyField(t, state, "amount"), state.Display)
	}
	if _, _, ok := tab.Value(); ok {
		t.Error("a value from a bad amount")
	}
}

func TestCurrencyManual(t *testing.T) {
	tab, _ := currencyTest(t)
	tab.Type("10")
	tab.SetField("manual-currency", "usd")
	tab.SetField("manual-rate", "1.25")
	if err := tab.Act("set-rate", 0); err != nil {
		t.Fatal(err)
	}
	state := currencyFill(tab)
	if state.Display != "12.50" {
		t.Errorf("manual: %q", state.Display)
	}
	if row := currencyRow(t, state, "convert", "Source"); row.Value != "USD set by hand" {
		t.Errorf("source %q", row.Value)
	}
	manual := currencySection(t, state, "manual")
	if len(manual.Table.Rows) != 1 || manual.Table.Rows[0][0] != "USD" || manual.Table.Rows[0][2] != "1.25" || manual.Table.RowAction == nil {
		t.Errorf("manual table %+v", manual.Table)
	}
	if tab.manualCode != "" || tab.manualRate != "" {
		t.Error("the fields are kept after Set rate")
	}

	// a manual rate overrides the fetched one
	tab.SetRates("2026-11-02", "European Central Bank", currencyECB)
	state = currencyFill(tab)
	if state.Display != "12.50" {
		t.Errorf("override: %q", state.Display)
	}
	rates := currencySection(t, state, "rates").Table
	if len(rates.Rows) != len(currencyECB) {
		t.Errorf("%d rates", len(rates.Rows))
	}
	for _, row := range rates.Rows {
		if row[0] == "USD" && (row[2] != "1.25" || row[3] != "manual" || row[1] != "US dollar") {
			t.Errorf("USD row %v", row)
		}
		if row[0] == "GBP" && (row[2] != "0.83648" || row[3] != "European Central Bank") {
			t.Errorf("GBP row %v", row)
		}
	}

	// bad input shows on the fields
	tab.SetField("manual-currency", "US")
	tab.SetField("manual-rate", "-2")
	tab.Act("set-rate", 0)
	state = currencyFill(tab)
	if currencyField(t, state, "manual-currency").Error == "" || currencyField(t, state, "manual-rate").Error == "" {
		t.Error("no field errors")
	}
	tab.SetField("manual-currency", "EUR")
	tab.SetField("manual-rate", "")
	tab.Act("set-rate", 0)
	if tab.manualCodeErr == "" || tab.manualRateErr == "" {
		t.Error("EUR or an empty rate taken")
	}
	// a new rate, an expression
	tab.SetField("manual-currency", "XAU")
	tab.SetField("manual-rate", "1/2400")
	tab.Act("set-rate", 0)
	if rate, ok := tab.manual["XAU"]; !ok || rate.Rat().String() != "1/2400" {
		t.Errorf("XAU %v", tab.manual)
	}
	if err := tab.SetField("to", "XAU"); err != nil {
		t.Errorf("XAU chosen: %v", err)
	}
	tab.SetField("to", "USD")

	// remove: back to the fetched rate
	if err := tab.Act("remove", 0); err != nil {
		t.Fatal(err)
	}
	if _, ok := tab.manual["USD"]; ok {
		t.Error("USD not removed")
	}
	if state = currencyFill(tab); state.Display != "10.83" || !state.Approximate {
		t.Errorf("after remove: %q", state.Display)
	}
	if err := tab.Act("remove", 5); err == nil {
		t.Error("removed a row not there")
	}
	if err := tab.Act("nothing", 0); err == nil {
		t.Error("an action not known")
	}
	if err := tab.SetField("nothing", ""); err == nil {
		t.Error("a field not known")
	}
}

func TestCurrencyMissingRate(t *testing.T) {
	tab, _ := currencyTest(t)
	tab.manual["GBP"] = Int(1)
	tab.to = "USD"
	state := currencyFill(tab)
	if row := currencyRow(t, state, "convert", "Rates"); row.Value != "No rate for USD: Update rates, or set one by hand" {
		t.Errorf("%q", row.Value)
	}
	if state.Display != "0" {
		t.Errorf("display %q", state.Display)
	}
}

func TestCurrencyStale(t *testing.T) {
	tab, _ := currencyTest(t)
	tab.SetRates("2026-10-31", "European Central Bank", currencyECB) // 3 days: not stale
	if state := currencyFill(tab); currencyHas(state.Indicators, "STALE") {
		t.Error("3 days stale")
	}
	tab.SetRates("2026-10-29", "European Central Bank", currencyECB)
	state := currencyFill(tab)
	if !currencyHas(state.Indicators, "STALE") {
		t.Errorf("indicators %v", state.Indicators)
	}
	if row := currencyRow(t, state, "convert", "Warning"); row.Value != "the rates are 5 days old: Update rates" {
		t.Errorf("warning %q", row.Value)
	}
	tab.SetRates("garbage", "", currencyECB)
	if state := currencyFill(tab); !currencyHas(state.Indicators, "STALE") {
		t.Error("an unknown date is not stale")
	}
}

func TestCurrencySetRatesFilters(t *testing.T) {
	tab, _ := currencyTest(t)
	tab.SetRates("2026-11-02", "European Central Bank", map[string]string{"usd": " 1.0832 ", "EUR": "2", "JPY": "0", "GBP": "-1", "X1Z": "1", "CHF": "abc"})
	if len(tab.fetched) != 1 || tab.fetched["USD"].Rat().Cmp(currencyNumber(t, "1.0832").Rat()) != 0 {
		t.Errorf("%v", tab.fetched)
	}
}

func TestCurrencyTake(t *testing.T) {
	tab, _ := currencyTest(t)
	for _, test := range []struct {
		value Number
		want  string
	}{
		{Int(42), "42"},
		{currencyNumber(t, "12.375"), "12.375"},
		{currencyNumber(t, "-3.5"), "(-3.5)"},
		{func() Number { n, _ := Div(Int(1), Int(3)); return n }(), "1/3"},
	} {
		tab.Take(test.value)
		if tab.amount != test.want {
			t.Errorf("%q, want %q", tab.amount, test.want)
		}
		got, problem := tab.amountValue()
		if problem != "" || got.Rat().Cmp(test.value.Rat()) != 0 {
			t.Errorf("%q read back as %v (%s)", tab.amount, got.Rat(), problem)
		}
	}
	tab.Take(Float(1.5))
	if got, _ := tab.amountValue(); got.Float64() != 1.5 {
		t.Errorf("inexact: %q", tab.amount)
	}
}

func TestCurrencySaveRestore(t *testing.T) {
	tab, core := currencyTest(t)
	tab.SetRates("2026-11-02", "European Central Bank", currencyECB)
	tab.manual["XAU"], _ = Div(Int(1), Int(2400))
	tab.SetField("amount", "99.95")
	tab.SetField("from", "GBP")
	tab.SetField("to", "CHF")
	data := tab.Save()

	again := newCurrency(core).(*Currency)
	again.Restore(data)
	if again.amount != "99.95" || again.from != "GBP" || again.to != "CHF" || again.date != "2026-11-02" || again.source != "European Central Bank" {
		t.Errorf("%+v", again)
	}
	if len(again.fetched) != len(currencyECB) || again.fetched["GBP"].Rat().Cmp(currencyNumber(t, "0.83648").Rat()) != 0 {
		t.Errorf("rates %v", again.fetched)
	}
	if again.manual["XAU"].Rat().String() != "1/2400" {
		t.Errorf("manual %v", again.manual)
	}
	if currencyFill(again).Display != currencyFill(tab).Display {
		t.Error("not the same after Restore")
	}

	// nothing kept, or garbage: a new tab's
	for _, data := range []json.RawMessage{nil, json.RawMessage("not json"), json.RawMessage(`{"from":"lowercase","to":7}`)} {
		fresh := newCurrency(core).(*Currency)
		fresh.Restore(data)
		if fresh.from != "EUR" || fresh.to != "USD" || fresh.hasRates() {
			t.Errorf("%s: %+v", data, fresh)
		}
	}
	bad := newCurrency(core).(*Currency)
	bad.Restore(json.RawMessage(`{"from":"EUR","to":"USD","rates":{"USD":"r:junk","JPY":"r:-5","EUR":"r:2","GBP":"r:4/5"}}`))
	if len(bad.fetched) != 1 {
		t.Errorf("bad rates kept: %v", bad.fetched)
	}
}

func TestCurrencyCalculator(t *testing.T) {
	c := newAdvanced()
	if !c.SetMode(calcapi.ModeCurrency) {
		t.Fatal("no Currency")
	}
	c.SetRates("2026-11-02", "European Central Bank", currencyECB)
	c.Type("1250")
	state := c.State()
	if state.Display != "1,354.00" || state.Panel == nil || len(state.Panel.Sections) != 3 {
		t.Errorf("%q %+v", state.Display, state.Panel)
	}
	if err := c.Act("update", 0); !errors.Is(err, ErrNeedsRates) {
		t.Errorf("update: %v", err)
	}
	// the converted amount goes with the tab shown next
	c.SetMode(calcapi.ModeSimple)
	if value, _, ok := c.tab().Value(); !ok || value.Rat().Cmp(Int(1354).Rat()) != 0 {
		t.Errorf("carried %v", value.Rat())
	}
}

func TestCurrencyNames(t *testing.T) {
	if len(currencies) < 31 {
		t.Errorf("%d currencies", len(currencies))
	}
	for code, info := range currencies {
		if !currencyCode(code) || info.name == "" {
			t.Errorf("%q %+v", code, info)
		}
	}
	if currencyMinor("JPY") != 0 || currencyMinor("KRW") != 0 || currencyMinor("USD") != 2 || currencyMinor("XYZ") != 2 {
		t.Error("minor units")
	}
}
