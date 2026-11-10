package engine

import (
	"encoding/json"
	"errors"
	"sort"
	"strings"
	"time"

	"github.com/codemodify/office-calculator/calcapi"
)

// Currency converts an amount from one currency to another
// (docs/modes-research.md, 2.7) at the euro reference rates the daemon
// fetched (each currency's units to one euro, the ECB's), or at rates set
// by hand, which override them. The rates are kept exact, as the decimals
// they were published as, and a cross rate goes through the euro exactly:
// 1 USD in JPY is JPY's units ÷ USD's. Its keypad types the amount; the
// display shows it converted, in the currency's minor units (2 decimals,
// 0 for the yen).
type Currency struct {
	core *Core

	amount   string // the amount field, as typed: a number or an expression
	fresh    bool   // the next digit starts a new amount (after Enter)
	from, to string

	date, source string            // the fetched rates'
	fetched      map[string]Number // units per EUR, fetched
	manual       map[string]Number // units per EUR, set by hand

	manualCode, manualRate       string // the manual rate's fields
	manualCodeErr, manualRateErr string
	notice                       string // a remark to show once
	toldNoRates                  bool
}

// currencySwap is the keypad's key (and the panel's action) that swaps the
// currencies.
const currencySwap = "swap"

// currencyStaleDays is how many days old fetched rates may be before they
// are marked STALE: a weekend's and a holiday's.
const currencyStaleDays = 3

// currencyBase is the currency the rates are of.
const currencyBase = "EUR"

// currencyInfo is a currency's name and its minor units (ISO 4217).
type currencyInfo struct {
	name  string
	minor int
}

// currencies are the euro and the currencies the ECB publishes a reference
// rate for (and BGN, published until Bulgaria took the euro).
var currencies = map[string]currencyInfo{
	"EUR": {"Euro", 2},
	"USD": {"US dollar", 2},
	"JPY": {"Japanese yen", 0},
	"BGN": {"Bulgarian lev", 2},
	"CZK": {"Czech koruna", 2},
	"DKK": {"Danish krone", 2},
	"GBP": {"Pound sterling", 2},
	"HUF": {"Hungarian forint", 2},
	"PLN": {"Polish zloty", 2},
	"RON": {"Romanian leu", 2},
	"SEK": {"Swedish krona", 2},
	"CHF": {"Swiss franc", 2},
	"ISK": {"Icelandic krona", 0},
	"NOK": {"Norwegian krone", 2},
	"TRY": {"Turkish lira", 2},
	"AUD": {"Australian dollar", 2},
	"BRL": {"Brazilian real", 2},
	"CAD": {"Canadian dollar", 2},
	"CNY": {"Chinese yuan renminbi", 2},
	"HKD": {"Hong Kong dollar", 2},
	"IDR": {"Indonesian rupiah", 2},
	"ILS": {"Israeli shekel", 2},
	"INR": {"Indian rupee", 2},
	"KRW": {"South Korean won", 0},
	"MXN": {"Mexican peso", 2},
	"MYR": {"Malaysian ringgit", 2},
	"NZD": {"New Zealand dollar", 2},
	"PHP": {"Philippine peso", 2},
	"SGD": {"Singapore dollar", 2},
	"THB": {"Thai baht", 2},
	"ZAR": {"South African rand", 2},
}

// currencyMinor is a currency's decimals: 2 for one not known.
func currencyMinor(code string) int {
	if info, ok := currencies[code]; ok {
		return info.minor
	}
	return 2
}

func currencyName(code string) string { return currencies[code].name }

func newCurrency(core *Core) Tab {
	return &Currency{core: core, from: currencyBase, to: "USD", fetched: map[string]Number{}, manual: map[string]Number{}}
}

// Info is the tab's.
func (thisRef *Currency) Info() calcapi.Mode {
	return calcapi.Mode{
		ID: calcapi.ModeCurrency, Title: "Currency", Input: calcapi.InputForm,
		Summary: "Convert money at the ECB's euro reference rates, or at rates set by hand",
		Keypad:  currencyKeypad(),
	}
}

func currencyKeypad() calcapi.Keypad {
	return calcapi.Keypad{Columns: 4, Rows: [][]calcapi.Key{
		{digitKey("7"), digitKey("8"), digitKey("9"), keyOf(calcapi.KeyClear, "AC", "Clear the amount", calcapi.KindControl, "Escape")},
		{digitKey("4"), digitKey("5"), digitKey("6"), keyOf(calcapi.KeyBack, "⌫", "Delete the last digit", calcapi.KindControl, "Backspace")},
		{digitKey("1"), digitKey("2"), digitKey("3"), keyOf(currencySwap, "⇄", "Swap the currencies", calcapi.KindFunction, "s")},
		{
			digitKey("0"),
			keyOf(calcapi.KeyDoubleZero, "00", "Two zeros", calcapi.KindDigit),
			keyOf(calcapi.KeyPoint, ".", "Decimal point", calcapi.KindDigit, ".", ","),
			keyOf(calcapi.KeyEquals, "=", "Convert, onto the tape", calcapi.KindEquals, "=", "Enter"),
		},
	}}
}

// Press presses a key of the keypad: the digits edit the amount.
func (thisRef *Currency) Press(key string) bool {
	switch {
	case isDigit(key) || key == calcapi.KeyDoubleZero:
		thisRef.startTyping()
		if thisRef.amount == "0" {
			thisRef.amount = ""
		}
		thisRef.amount += key
		if strings.Trim(thisRef.amount, "0") == "" {
			thisRef.amount = "0"
		}
	case key == calcapi.KeyPoint:
		thisRef.startTyping()
		if !strings.Contains(currencyLastNumber(thisRef.amount), ".") {
			if currencyLastNumber(thisRef.amount) == "" {
				thisRef.amount += "0"
			}
			thisRef.amount += "."
		}
	case key == calcapi.KeyBack:
		thisRef.fresh = false
		if thisRef.amount != "" {
			runes := []rune(thisRef.amount)
			thisRef.amount = string(runes[:len(runes)-1])
		}
	case key == calcapi.KeyClear || key == calcapi.KeyClearEntry:
		thisRef.amount, thisRef.fresh = "", false
	case key == currencySwap:
		thisRef.from, thisRef.to = thisRef.to, thisRef.from
	case key == calcapi.KeyEquals:
		thisRef.record()
	default:
		return false
	}
	return true
}

// startTyping starts a new amount after Enter.
func (thisRef *Currency) startTyping() {
	if thisRef.fresh {
		thisRef.amount, thisRef.fresh = "", false
	}
}

// currencyLastNumber is the digits and point at the end of text.
func currencyLastNumber(text string) string {
	end := len(text)
	start := end
	for start > 0 && (text[start-1] == '.' || (text[start-1] >= '0' && text[start-1] <= '9')) {
		start--
	}
	return text[start:end]
}

// record puts the conversion onto the tape; the next digit starts anew.
func (thisRef *Currency) record() {
	amount, problem := thisRef.amountValue()
	if problem != "" {
		return
	}
	converted, ok := thisRef.convert(amount)
	if !ok {
		return
	}
	thisRef.core.Record(calcapi.ModeCurrency, Line{
		Expression: thisRef.money(amount, thisRef.from) + " " + thisRef.from + " in " + thisRef.to, Value: converted,
	})
	thisRef.fresh = true
}

// Type types the amount, as pasted: digits, a point, Enter.
func (thisRef *Currency) Type(text string) bool {
	for _, r := range text {
		if !(r >= '0' && r <= '9') && !strings.ContainsRune(".,=\n\r ", r) {
			return false
		}
	}
	for _, r := range text {
		switch {
		case r >= '0' && r <= '9':
			thisRef.Press(string(r))
		case r == '.' || r == ',':
			thisRef.Press(calcapi.KeyPoint)
		case r == '=' || r == '\n' || r == '\r':
			thisRef.Press(calcapi.KeyEquals)
		}
	}
	return true
}

// SetField sets a field of the form.
func (thisRef *Currency) SetField(id, value string) error {
	value = strings.TrimSpace(value)
	switch id {
	case "amount":
		thisRef.amount, thisRef.fresh = value, false
	case "from", "to":
		code := strings.ToUpper(value)
		if _, ok := thisRef.rate(code); !ok {
			if _, known := currencies[code]; !known {
				return errors.New("not a currency known: " + value)
			}
			return errors.New("no rate for " + code + " yet: Update rates, or set one by hand")
		}
		if id == "from" {
			thisRef.from = code
		} else {
			thisRef.to = code
		}
	case "manual-currency":
		thisRef.manualCode, thisRef.manualCodeErr = strings.ToUpper(value), ""
	case "manual-rate":
		thisRef.manualRate, thisRef.manualRateErr = value, ""
	default:
		return errors.New("no such field: " + id)
	}
	return nil
}

// Act runs an action: update the rates (the daemon fetches them), swap,
// set a rate by hand, remove one.
func (thisRef *Currency) Act(id string, index int) error {
	switch id {
	case "update":
		return ErrNeedsRates
	case currencySwap:
		thisRef.from, thisRef.to = thisRef.to, thisRef.from
	case "set-rate":
		thisRef.setManual()
	case "remove":
		codes := currencySorted(thisRef.manual)
		if index < 0 || index >= len(codes) {
			return errors.New("no such rate")
		}
		delete(thisRef.manual, codes[index])
	default:
		return errors.New("no such action: " + id)
	}
	return nil
}

// setManual sets the rate typed by hand, its errors on its fields.
func (thisRef *Currency) setManual() {
	code := thisRef.manualCode
	thisRef.manualCodeErr, thisRef.manualRateErr = "", ""
	switch {
	case !currencyCode(code):
		thisRef.manualCodeErr = "a currency's three letters: USD"
	case code == currencyBase:
		thisRef.manualCodeErr = "the rates are of the euro: EUR is 1"
	}
	rate, err := Evaluate(thisRef.manualRate, Options{})
	switch {
	case thisRef.manualRate == "":
		thisRef.manualRateErr = "how many of it one euro buys"
	case err != nil:
		thisRef.manualRateErr = err.Error()
	case rate.Sign() <= 0:
		thisRef.manualRateErr = "a rate is more than 0"
	}
	if thisRef.manualCodeErr != "" || thisRef.manualRateErr != "" {
		return
	}
	thisRef.manual[code] = rate
	thisRef.manualCode, thisRef.manualRate = "", ""
}

// currencyCode says code is three letters A to Z.
func currencyCode(code string) bool {
	if len(code) != 3 {
		return false
	}
	for _, r := range code {
		if r < 'A' || r > 'Z' {
			return false
		}
	}
	return true
}

// SetRates takes the rates fetched: each currency's units to one euro, as
// decimal strings, of the date given (YYYY-MM-DD). A rate that is not a
// positive number is left out.
func (thisRef *Currency) SetRates(date, source string, rates map[string]string) {
	fetched := map[string]Number{}
	for code, text := range rates {
		code = strings.ToUpper(strings.TrimSpace(code))
		rate, ok := ParseNumber(strings.TrimSpace(text))
		if !currencyCode(code) || code == currencyBase || !ok || rate.Sign() <= 0 {
			continue
		}
		fetched[code] = rate
	}
	thisRef.date, thisRef.source, thisRef.fetched = date, source, fetched
	thisRef.notice = thisRef.ratesOf()
}

// ratesOf is the fetched rates' stamp: "rates of 2026-11-02 (European
// Central Bank)".
func (thisRef *Currency) ratesOf() string {
	text := "rates of " + thisRef.date
	if thisRef.source != "" {
		text += " (" + thisRef.source + ")"
	}
	return text
}

// rate is a currency's units to one euro: the one set by hand, else the
// one fetched.
func (thisRef *Currency) rate(code string) (Number, bool) {
	if code == currencyBase {
		return Int(1), true
	}
	if rate, ok := thisRef.manual[code]; ok {
		return rate, true
	}
	rate, ok := thisRef.fetched[code]
	return rate, ok
}

// hasRates says some rate is known.
func (thisRef *Currency) hasRates() bool { return len(thisRef.fetched)+len(thisRef.manual) > 0 }

// crossRate is how many units of to one unit of from buys, through the
// euro.
func (thisRef *Currency) crossRate(from, to string) (Number, bool) {
	fromRate, ok := thisRef.rate(from)
	if !ok {
		return Number{}, false
	}
	toRate, ok := thisRef.rate(to)
	if !ok {
		return Number{}, false
	}
	rate, err := Div(toRate, fromRate)
	return rate, err == nil
}

// convert is amount in from as to.
func (thisRef *Currency) convert(amount Number) (Number, bool) {
	rate, ok := thisRef.crossRate(thisRef.from, thisRef.to)
	if !ok {
		return Number{}, false
	}
	converted, err := Mul(amount, rate)
	return converted, err == nil
}

// amountValue is the amount: 0 when empty, else the expression worked out;
// what is wrong with it.
func (thisRef *Currency) amountValue() (Number, string) {
	if thisRef.amount == "" {
		return Int(0), ""
	}
	value, err := Evaluate(thisRef.amount, Options{Lenient: true, Degrees: thisRef.core.settings.Degrees})
	if err != nil {
		return Number{}, err.Error()
	}
	return value, ""
}

// money writes an amount in a currency's minor units.
func (thisRef *Currency) money(n Number, code string) string {
	return thisRef.core.FormatPlaces(n, currencyMinor(code))
}

// moneyRounded says money rounds n.
func currencyRounded(n Number, places int) bool {
	return !n.Exact() || Round(n, places, calcapi.RoundDown).rat.Cmp(n.rat) != 0
}

// ratePlaces is how many decimals a rate shows when it has more than it
// was published with.
const ratePlaces = 6

// rateText writes a rate: exactly when it has at most 6 decimals (as
// published: 1.0832), else rounded to 6, and whether it is rounded.
func (thisRef *Currency) rateText(n Number) (string, bool) {
	settings := thisRef.core.settings
	if !currencyRounded(n, ratePlaces) {
		return Shown(FormatRounded(n, calcapi.Auto, settings.Rounding, settings.Grouping)), false
	}
	return Shown(FormatRounded(n, ratePlaces, settings.Rounding, settings.Grouping)), true
}

// staleDays is how many days old the fetched rates are, and whether that
// is more than currencyStaleDays.
func (thisRef *Currency) staleDays() (int, bool) {
	if len(thisRef.fetched) == 0 {
		return 0, false
	}
	date, err := time.Parse(time.DateOnly, thisRef.date)
	if err != nil {
		return 0, true
	}
	now := thisRef.core.now().UTC()
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	days := int(today.Sub(date).Hours() / 24)
	return days, days > currencyStaleDays
}

// Fill fills in what the tab shows: the amount converted in the display,
// the form.
func (thisRef *Currency) Fill(state *calcapi.State) {
	amount, problem := thisRef.amountValue()
	convert := calcapi.Section{ID: "convert", Title: "Convert", Note: "The amount may be an expression: 1250 + 15%", Fields: []calcapi.Field{
		{ID: "amount", Label: "Amount", Kind: calcapi.FieldNumber, Value: thisRef.amount, Placeholder: "0", Error: problem},
		{ID: "from", Label: "From", Kind: calcapi.FieldSelect, Value: thisRef.from, Options: thisRef.options()},
		{ID: "to", Label: "To", Kind: calcapi.FieldSelect, Value: thisRef.to, Options: thisRef.options()},
	}, Actions: []calcapi.Action{{ID: currencySwap, Label: "Swap"}}}
	state.Indicators = append(state.Indicators, thisRef.from+"→"+thisRef.to)

	if !thisRef.hasRates() {
		convert.Rows = append(convert.Rows, calcapi.Row{Label: "Rates", Value: "No rates yet: Update rates, or set one by hand"})
		if !thisRef.toldNoRates {
			thisRef.toldNoRates = true
			state.Notice = "No rates yet: Update rates, or set one by hand"
		}
	}
	if thisRef.notice != "" {
		state.Notice, thisRef.notice = thisRef.notice, ""
	}

	converted, ok := Number{}, false
	if problem == "" {
		converted, ok = thisRef.convert(amount)
		state.Expression = thisRef.money(amount, thisRef.from) + " " + thisRef.from + " ="
	}
	if ok {
		places := currencyMinor(thisRef.to)
		state.Display = thisRef.money(converted, thisRef.to)
		state.Approximate = currencyRounded(converted, places)
		state.Evaluated = true
		convert.Rows = append(convert.Rows, calcapi.Row{
			Label: "Result", Value: state.Display + " " + thisRef.to, Strong: true, Approximate: state.Approximate,
		})
		for _, pair := range [][2]string{{thisRef.from, thisRef.to}, {thisRef.to, thisRef.from}} {
			rate, _ := thisRef.crossRate(pair[0], pair[1])
			text, rounded := thisRef.rateText(rate)
			label := "Rate"
			if pair[0] == thisRef.to {
				label = "Inverse"
			}
			convert.Rows = append(convert.Rows, calcapi.Row{Label: label, Value: "1 " + pair[0] + " = " + text + " " + pair[1], Approximate: rounded})
		}
		convert.Rows = append(convert.Rows, calcapi.Row{Label: "Source", Value: thisRef.sourceOf(thisRef.from, thisRef.to)})
	} else if thisRef.hasRates() && problem == "" {
		missing := thisRef.to
		if _, known := thisRef.rate(thisRef.from); !known {
			missing = thisRef.from
		}
		convert.Rows = append(convert.Rows, calcapi.Row{Label: "Rates", Value: "No rate for " + missing + ": Update rates, or set one by hand"})
	}
	if days, stale := thisRef.staleDays(); stale {
		state.Indicators = append(state.Indicators, "STALE")
		warning := "the rates are " + itoa(days) + " days old: Update rates"
		if days <= 0 {
			warning = "the rates' date is not known: Update rates"
		}
		convert.Rows = append(convert.Rows, calcapi.Row{Label: "Warning", Value: warning})
	}

	state.Panel = &calcapi.Panel{Sections: []calcapi.Section{convert, thisRef.ratesSection(), thisRef.manualSection()}}
}

// sourceOf says where the rates of a conversion come from.
func (thisRef *Currency) sourceOf(codes ...string) string {
	var parts []string
	fetched := false
	for _, code := range codes {
		if code == currencyBase {
			continue
		}
		if _, ok := thisRef.manual[code]; ok {
			parts = append(parts, code+" set by hand")
		} else {
			fetched = true
		}
	}
	if fetched {
		parts = append([]string{thisRef.ratesOf()}, parts...)
	}
	if len(parts) == 0 {
		return "the same currency"
	}
	return strings.Join(parts, "; ")
}

// options are the currencies to choose from: the euro, those with a rate,
// and those chosen.
func (thisRef *Currency) options() []calcapi.Option {
	codes := map[string]bool{currencyBase: true, thisRef.from: true, thisRef.to: true}
	for code := range thisRef.fetched {
		codes[code] = true
	}
	for code := range thisRef.manual {
		codes[code] = true
	}
	var options []calcapi.Option
	for _, code := range currencySorted(codes) {
		label := code
		if name := currencyName(code); name != "" {
			label += " — " + name
		}
		options = append(options, calcapi.Option{Value: code, Label: label})
	}
	return options
}

// ratesSection is the rates known, and the button that fetches them.
func (thisRef *Currency) ratesSection() calcapi.Section {
	section := calcapi.Section{ID: "rates", Title: "Rates", Actions: []calcapi.Action{{ID: "update", Label: "Update rates"}}}
	if len(thisRef.fetched) > 0 {
		section.Note = thisRef.ratesOf() + "; for information only, not trading rates"
	} else {
		section.Note = "No rates fetched yet"
	}
	all := map[string]bool{}
	for code := range thisRef.fetched {
		all[code] = true
	}
	for code := range thisRef.manual {
		all[code] = true
	}
	table := &calcapi.Table{Columns: []calcapi.Column{
		{Title: "Currency"}, {Title: "Name"}, {Title: "Units per EUR", Numeric: true}, {Title: "Source"},
	}, Rows: [][]string{}}
	for _, code := range currencySorted(all) {
		rate, _ := thisRef.rate(code)
		text, _ := thisRef.rateText(rate)
		source := thisRef.source
		if _, ok := thisRef.manual[code]; ok {
			source = "manual"
		}
		table.Rows = append(table.Rows, []string{code, currencyName(code), text, source})
	}
	section.Table = table
	return section
}

// manualSection is the rates set by hand: a rate to set, and those set,
// each with its Remove.
func (thisRef *Currency) manualSection() calcapi.Section {
	section := calcapi.Section{
		ID: "manual", Title: "Rates set by hand", Note: "A rate set by hand overrides the one fetched",
		Fields: []calcapi.Field{
			{ID: "manual-currency", Label: "Manual currency", Kind: calcapi.FieldText, Value: thisRef.manualCode, Placeholder: "USD", Error: thisRef.manualCodeErr},
			{ID: "manual-rate", Label: "Units per EUR", Kind: calcapi.FieldNumber, Value: thisRef.manualRate, Placeholder: "1.0832", Error: thisRef.manualRateErr},
		},
		Actions: []calcapi.Action{{ID: "set-rate", Label: "Set rate"}},
	}
	table := &calcapi.Table{
		Columns:   []calcapi.Column{{Title: "Currency"}, {Title: "Name"}, {Title: "Units per EUR", Numeric: true}},
		Rows:      [][]string{},
		RowAction: &calcapi.Action{ID: "remove", Label: "Remove"},
	}
	for _, code := range currencySorted(thisRef.manual) {
		text, _ := thisRef.rateText(thisRef.manual[code])
		table.Rows = append(table.Rows, []string{code, currencyName(code), text})
	}
	section.Table = table
	return section
}

// currencySorted is a map's codes in order.
func currencySorted[V any](m map[string]V) []string {
	codes := make([]string, 0, len(m))
	for code := range m {
		codes = append(codes, code)
	}
	sort.Strings(codes)
	return codes
}

// Value is the amount converted; finished when there are rates to convert
// it with.
func (thisRef *Currency) Value() (Number, bool, bool) {
	amount, problem := thisRef.amountValue()
	if problem != "" {
		return Number{}, false, false
	}
	if converted, ok := thisRef.convert(amount); ok {
		return converted, true, true
	}
	return amount, false, true
}

// Take puts a number in as the amount.
func (thisRef *Currency) Take(value Number) {
	thisRef.amount, thisRef.fresh = currencyText(value), false
}

// currencyText writes a number so that the amount field reads it back the
// same: a decimal when it has one, else a fraction ("1/3").
func currencyText(n Number) string {
	var text string
	if !n.Exact() {
		text = FormatRounded(n, calcapi.Auto, calcapi.RoundHalfUp, false)
	} else if decimal, ok := decimalText(n.rat); ok {
		text = decimal
	} else {
		text = n.rat.String()
	}
	if strings.HasPrefix(text, "-") {
		return "(" + text + ")"
	}
	return text
}

// currencySaved is what Currency keeps between runs.
type currencySaved struct {
	Amount string            `json:"amount"`
	From   string            `json:"from"`
	To     string            `json:"to"`
	Date   string            `json:"date,omitempty"`
	Source string            `json:"source,omitempty"`
	Rates  map[string]string `json:"rates,omitempty"`  // Encode's
	Manual map[string]string `json:"manual,omitempty"` // Encode's
}

// Save keeps the form, the rates fetched and those set by hand.
func (thisRef *Currency) Save() json.RawMessage {
	saved := currencySaved{
		Amount: thisRef.amount, From: thisRef.from, To: thisRef.to, Date: thisRef.date, Source: thisRef.source,
		Rates: map[string]string{}, Manual: map[string]string{},
	}
	for code, rate := range thisRef.fetched {
		saved.Rates[code] = Encode(rate)
	}
	for code, rate := range thisRef.manual {
		saved.Manual[code] = Encode(rate)
	}
	data, _ := json.Marshal(saved)
	return data
}

// Restore takes back what Save kept; what is not understood is left out.
func (thisRef *Currency) Restore(data json.RawMessage) {
	var saved currencySaved
	if len(data) == 0 || json.Unmarshal(data, &saved) != nil {
		return
	}
	decode := func(encoded map[string]string) map[string]Number {
		rates := map[string]Number{}
		for code, text := range encoded {
			if rate, ok := Decode(text); ok && currencyCode(code) && code != currencyBase && rate.Sign() > 0 {
				rates[code] = rate
			}
		}
		return rates
	}
	thisRef.amount = saved.Amount
	thisRef.date, thisRef.source = saved.Date, saved.Source
	thisRef.fetched, thisRef.manual = decode(saved.Rates), decode(saved.Manual)
	if currencyCode(saved.From) {
		thisRef.from = saved.From
	}
	if currencyCode(saved.To) {
		thisRef.to = saved.To
	}
}
