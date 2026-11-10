package engine

import (
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/codemodify/office-calculator/calcapi"
)

// Tax is the TAX tab, a form: net, tax and gross worked out from any one
// of them at a named rate; the named rates, editable (UK-like to start
// with: Standard 20%, Reduced 5%, Zero 0%); and an invoice of lines at
// those rates, totalled per rate and in all, which goes onto the tape. Its
// keypad types into the amount.
//
// Money is kept exact: each line's tax is worked out exactly (quantity ×
// unit price × rate), the totals are the exact sums, and nothing is
// rounded but what is shown, to 2 decimals as the settings round; a value
// the 2 decimals round is marked ≈. So the shown lines may differ by a
// cent from a shown total, where an invoice that rounds each line's tax
// would not.
type Tax struct {
	core *Core

	rates       []taxRate
	defaultRate string // the name of the rate used where none is chosen

	// Net · tax · gross
	rate   string // the rate's name; "" for the default
	amount string // as typed: an expression
	given  string // what the amount is: taxNet, taxGross or taxAmount
	fresh  bool   // the next digit starts a new amount (after Enter, a value taken)

	// the rate being added
	newName, newRate string

	// the invoice line being entered, and the lines
	lineDescription, lineQuantity, lineUnit, lineRate string
	lines                                             []taxLine

	problems map[string]string // a field's error from the last action
}

// taxRate is a named rate, in percent.
type taxRate struct {
	name string
	rate Number
}

// taxLine is an invoice's line; it keeps its rate as it was when added, so
// a rate edited later does not change an invoice made.
type taxLine struct {
	description    string
	quantity, unit Number
	rateName       string
	rate           Number
}

// What the amount is.
const (
	taxNet    = "net"
	taxGross  = "gross"
	taxAmount = "tax"
)

// taxDefaultRates are a new tab's rates.
func taxDefaultRates() []taxRate {
	return []taxRate{{"Standard", Int(20)}, {"Reduced", Int(5)}, {"Zero", Int(0)}}
}

func newTax(core *Core) Tab {
	return &Tax{
		core: core, rates: taxDefaultRates(), defaultRate: "Standard", given: taxNet,
		lineQuantity: "1", problems: map[string]string{},
	}
}

// Info is the tab's.
func (thisRef *Tax) Info() calcapi.Mode {
	return calcapi.Mode{
		ID: calcapi.ModeTax, Title: "TAX", Input: calcapi.InputForm,
		Summary: "Net, tax and gross from any one of them at named rates, and invoices totalled per rate",
		Keypad:  taxKeypad(),
	}
}

func taxKeypad() calcapi.Keypad {
	return calcapi.Keypad{Columns: 3, Rows: [][]calcapi.Key{
		{digitKey("7"), digitKey("8"), digitKey("9")},
		{digitKey("4"), digitKey("5"), digitKey("6")},
		{digitKey("1"), digitKey("2"), digitKey("3")},
		{
			digitKey("0"),
			keyOf(calcapi.KeyDoubleZero, "00", "Two zeros", calcapi.KindDigit),
			keyOf(calcapi.KeyPoint, ".", "Decimal point", calcapi.KindDigit, ".", ","),
		},
		{
			keyOf(calcapi.KeyClear, "AC", "Clear the amount", calcapi.KindControl, "Escape"),
			keyOf(calcapi.KeyBack, "⌫", "Delete the last character of the amount", calcapi.KindControl, "Backspace"),
			keyOf(calcapi.KeyEquals, "=", "Put net, tax and gross onto the tape", calcapi.KindEquals, "=", "Enter"),
		},
	}}
}

// Press types a key into the amount of Net · tax · gross; = puts the
// result onto the tape.
func (thisRef *Tax) Press(key string) bool {
	switch {
	case isDigit(key) || key == calcapi.KeyDoubleZero:
		thisRef.start()
		thisRef.amount += key
	case key == calcapi.KeyPoint:
		thisRef.start()
		number := thisRef.amount[len(strings.TrimRight(thisRef.amount, "0123456789.")):]
		switch {
		case strings.Contains(number, "."):
		case number == "":
			thisRef.amount += "0."
		default:
			thisRef.amount += "."
		}
	case key == calcapi.KeyBack:
		thisRef.fresh = false
		if _, size := utf8.DecodeLastRuneInString(thisRef.amount); size > 0 {
			thisRef.amount = thisRef.amount[:len(thisRef.amount)-size]
		}
	case key == calcapi.KeyClear:
		thisRef.amount, thisRef.fresh = "", false
	case key == calcapi.KeyEquals:
		thisRef.enter()
	default:
		return false
	}
	delete(thisRef.problems, "amount")
	return true
}

// start begins a new amount where the last one was entered.
func (thisRef *Tax) start() {
	if thisRef.fresh {
		thisRef.amount, thisRef.fresh = "", false
	}
}

// enter puts the result onto the tape and into GT: the gross where the net
// or the tax was given, the net where the gross was.
func (thisRef *Tax) enter() {
	result, ok := thisRef.solve()
	if !ok {
		return
	}
	thisRef.core.Record(calcapi.ModeTax, Line{Expression: thisRef.expression(result), Value: result.answer(), CountsGT: true})
	thisRef.fresh = true
}

// Type types the amount, as pasted: digits, a point, the operators and
// parentheses; = or a line's end is Enter.
func (thisRef *Tax) Type(text string) bool {
	for _, r := range text {
		switch {
		case r >= '0' && r <= '9':
			thisRef.Press(string(r))
		case r == '.':
			thisRef.Press(calcapi.KeyPoint)
		case r == ' ' || r == ',' || r == '_' || r == '\t':
		case r == '=' || r == '\n' || r == '\r':
			thisRef.Press(calcapi.KeyEquals)
		case symbols[r] != "" || r == '(' || r == ')' || r == '%':
			thisRef.fresh = false // goes on from the amount
			thisRef.amount += string(r)
			delete(thisRef.problems, "amount")
		default:
			return false
		}
	}
	return true
}

// SetField sets a field of the form.
func (thisRef *Tax) SetField(id, value string) error {
	value = strings.TrimSpace(value)
	pick := func(target *string) error {
		if value != "" {
			rate, ok := thisRef.rateNamed(value)
			if !ok {
				return errors.New("no rate is named " + value)
			}
			value = rate.name
		}
		*target = value
		return nil
	}
	var err error
	switch id {
	case "amount":
		thisRef.amount, thisRef.fresh = value, false
	case "given":
		switch value {
		case taxNet, taxGross, taxAmount:
			thisRef.given = value
		default:
			err = errors.New("the amount is net, gross or tax")
		}
	case "rate":
		err = pick(&thisRef.rate)
	case "default":
		if value == "" {
			return errors.New("choose the default rate")
		}
		err = pick(&thisRef.defaultRate)
	case "rate-name":
		thisRef.newName = value
	case "rate-value":
		thisRef.newRate = value
	case "line-description":
		thisRef.lineDescription = value
	case "line-quantity":
		thisRef.lineQuantity = value
	case "line-unit":
		thisRef.lineUnit = value
	case "line-rate":
		err = pick(&thisRef.lineRate)
	default:
		return errors.New("no field " + id)
	}
	if err == nil {
		delete(thisRef.problems, id)
	}
	return err
}

// Act runs an action of the form.
func (thisRef *Tax) Act(id string, index int) error {
	switch id {
	case "rate-add":
		return thisRef.addRate()
	case "rate-remove":
		return thisRef.removeRate(index)
	case "line-add":
		return thisRef.addLine()
	case "line-remove":
		if index < 0 || index >= len(thisRef.lines) {
			return errors.New("no such line")
		}
		thisRef.lines = append(thisRef.lines[:index], thisRef.lines[index+1:]...)
		return nil
	case "invoice-clear":
		thisRef.lines = nil
		return nil
	case "invoice-tape":
		return thisRef.toTape()
	}
	return errors.New("no action " + id)
}

// fail is an action's error, shown on the field it is about too.
func (thisRef *Tax) fail(field, problem string) error {
	thisRef.problems[field] = problem
	return errors.New(problem)
}

func (thisRef *Tax) addRate() error {
	name := thisRef.newName
	if name == "" {
		return thisRef.fail("rate-name", "name the rate")
	}
	if _, ok := thisRef.rateNamed(name); ok {
		return thisRef.fail("rate-name", "there is a rate named "+name+" already")
	}
	if thisRef.newRate == "" {
		return thisRef.fail("rate-value", "enter the rate in percent")
	}
	rate, problem := taxPercent(thisRef.newRate)
	if problem != "" {
		return thisRef.fail("rate-value", problem)
	}
	thisRef.rates = append(thisRef.rates, taxRate{name: name, rate: rate})
	thisRef.newName, thisRef.newRate = "", ""
	delete(thisRef.problems, "rate-name")
	delete(thisRef.problems, "rate-value")
	return nil
}

func (thisRef *Tax) removeRate(index int) error {
	if index < 0 || index >= len(thisRef.rates) {
		return errors.New("no such rate")
	}
	if len(thisRef.rates) == 1 {
		return errors.New("keep at least one rate")
	}
	name := thisRef.rates[index].name
	thisRef.rates = append(thisRef.rates[:index], thisRef.rates[index+1:]...)
	if thisRef.defaultRate == name {
		thisRef.defaultRate = thisRef.rates[0].name
	}
	// the forms that chose it take the default; the invoice's lines keep it
	for _, chosen := range []*string{&thisRef.rate, &thisRef.lineRate} {
		if *chosen == name {
			*chosen = ""
		}
	}
	return nil
}

// taxPercent reads a rate in percent ("19", "7.5", "20%"); a rate is not
// negative.
func taxPercent(text string) (Number, string) {
	rate, err := Evaluate(strings.TrimSuffix(strings.TrimSpace(text), "%"), Options{})
	if err != nil {
		return Number{}, err.Error()
	}
	if rate.Sign() < 0 {
		return Number{}, "a rate is not negative"
	}
	return rate, ""
}

// taxEvaluate reads a field that takes an expression; "" when it is empty.
func taxEvaluate(text string) (Number, string) {
	value, err := Evaluate(text, Options{})
	if err != nil {
		return Number{}, err.Error()
	}
	return value, ""
}

func (thisRef *Tax) addLine() error {
	quantity := Int(1)
	if thisRef.lineQuantity != "" {
		var problem string
		if quantity, problem = taxEvaluate(thisRef.lineQuantity); problem != "" {
			return thisRef.fail("line-quantity", "quantity: "+problem)
		}
	}
	if thisRef.lineUnit == "" {
		return thisRef.fail("line-unit", "enter the unit price")
	}
	unit, problem := taxEvaluate(thisRef.lineUnit)
	if problem != "" {
		return thisRef.fail("line-unit", "unit price: "+problem)
	}
	rate := thisRef.chosen(thisRef.lineRate)
	thisRef.lines = append(thisRef.lines, taxLine{
		description: thisRef.lineDescription, quantity: quantity, unit: unit, rateName: rate.name, rate: rate.rate,
	})
	thisRef.lineDescription, thisRef.lineQuantity, thisRef.lineUnit = "", "1", ""
	delete(thisRef.problems, "line-quantity")
	delete(thisRef.problems, "line-unit")
	return nil
}

// toTape puts the invoice onto the tape: each line's gross marked +, then
// the gross total marked *, with the item count, into GT.
func (thisRef *Tax) toTape() error {
	if len(thisRef.lines) == 0 {
		return errors.New("the invoice has no lines")
	}
	core := thisRef.core
	for index, line := range thisRef.lines {
		_, _, gross := line.amounts()
		core.Record(calcapi.ModeTax, Line{
			Expression: line.title(index) + ": " + core.Format(line.quantity) + " × " + core.FormatPlaces(line.unit, 2) + " + " + taxShownRate(line.rate),
			Mark:       "+", Value: gross,
		})
	}
	net, tax, gross := thisRef.totals()
	core.Record(calcapi.ModeTax, Line{
		Expression: "Invoice: net " + core.FormatPlaces(net, 2) + " + tax " + core.FormatPlaces(tax, 2),
		Mark:       "*", Value: gross, Items: len(thisRef.lines), CountsGT: true,
	})
	return nil
}

// title is the line's description, or its number.
func (thisRef taxLine) title(index int) string {
	if thisRef.description != "" {
		return thisRef.description
	}
	return "Line " + itoa(index+1)
}

// amounts are the line's net, tax and gross, exact.
func (thisRef taxLine) amounts() (Number, Number, Number) {
	net, _ := Mul(thisRef.quantity, thisRef.unit)
	tax, _ := Mul(net, Percent(thisRef.rate))
	gross, _ := Add(net, tax)
	return net, tax, gross
}

// totals are the invoice's net, tax and gross, exact.
func (thisRef *Tax) totals() (Number, Number, Number) {
	net, tax, gross := Int(0), Int(0), Int(0)
	for _, line := range thisRef.lines {
		n, t, g := line.amounts()
		net, _ = Add(net, n)
		tax, _ = Add(tax, t)
		gross, _ = Add(gross, g)
	}
	return net, tax, gross
}

// rateNamed is the rate of that name, its case aside.
func (thisRef *Tax) rateNamed(name string) (taxRate, bool) {
	for _, rate := range thisRef.rates {
		if strings.EqualFold(rate.name, name) {
			return rate, true
		}
	}
	return taxRate{}, false
}

// chosen is the rate of that name, else the default, else the first.
func (thisRef *Tax) chosen(name string) taxRate {
	if rate, ok := thisRef.rateNamed(name); ok && name != "" {
		return rate
	}
	if rate, ok := thisRef.rateNamed(thisRef.defaultRate); ok {
		return rate
	}
	return thisRef.rates[0]
}

// taxShownRate writes a rate: "20%", "7.5%", as many decimals as it has.
func taxShownRate(rate Number) string {
	return Shown(Format(rate, calcapi.Auto, false)) + "%"
}

func (thisRef taxRate) label() string { return thisRef.name + " " + taxShownRate(thisRef.rate) }

// taxResult is Net · tax · gross worked out.
type taxResult struct {
	net, tax, gross Number
	given           string
	rate            taxRate
	amount          Number
}

// answer is the one of the three not given that matters: the gross, or
// the net where the gross was given.
func (thisRef taxResult) answer() Number {
	if thisRef.given == taxGross {
		return thisRef.net
	}
	return thisRef.gross
}

// solve works out net, tax and gross from the amount; false where the
// amount is empty or wrong (solved says why).
func (thisRef *Tax) solve() (taxResult, bool) {
	result, problem := thisRef.solved()
	return result, problem == "" && thisRef.amount != ""
}

func (thisRef *Tax) solved() (taxResult, string) {
	result := taxResult{given: thisRef.given, rate: thisRef.chosen(thisRef.rate)}
	if thisRef.amount == "" {
		return result, ""
	}
	amount, problem := taxEvaluate(thisRef.amount)
	if problem != "" {
		return result, problem
	}
	result.amount = amount
	share := Percent(result.rate.rate) // 0.2 for 20%
	switch thisRef.given {
	case taxGross: // net = gross ÷ (1 + rate)
		result.gross = amount
		result.net, _ = Div(amount, mustAdd(Int(1), share))
		result.tax, _ = Sub(amount, result.net)
	case taxAmount: // net = tax ÷ rate
		if share.IsZero() {
			return result, "at 0% there is no tax to work the net out from"
		}
		result.tax = amount
		result.net, _ = Div(amount, share)
		result.gross, _ = Add(result.net, amount)
	default:
		result.net = amount
		result.tax, _ = Mul(amount, share)
		result.gross, _ = Add(amount, result.tax)
	}
	return result, ""
}

func mustAdd(a, b Number) Number {
	n, _ := Add(a, b)
	return n
}

// expression is the line above the display: "100.00 net + 20%".
func (thisRef *Tax) expression(result taxResult) string {
	amount := thisRef.core.FormatPlaces(result.amount, 2)
	rate := taxShownRate(result.rate.rate)
	switch result.given {
	case taxGross:
		return amount + " gross incl. " + rate
	case taxAmount:
		return amount + " tax at " + rate
	}
	return amount + " net + " + rate
}

// taxRounds says whether 2 decimals round n.
func taxRounds(n Number) bool {
	return !n.Exact() || Round(n, 2, calcapi.RoundDown).rat.Cmp(n.rat) != 0
}

// money is a money row: 2 decimals, ≈ where they round.
func (thisRef *Tax) money(label string, n Number, strong bool) calcapi.Row {
	return calcapi.Row{Label: label, Value: thisRef.core.FormatPlaces(n, 2), Strong: strong, Approximate: taxRounds(n)}
}

// cell is a money table cell: a table's cells have no ≈ of their own, so
// it is written.
func (thisRef *Tax) cell(n Number) string {
	if taxRounds(n) {
		return "≈ " + thisRef.core.FormatPlaces(n, 2)
	}
	return thisRef.core.FormatPlaces(n, 2)
}

// field is a field with its error: what is wrong with its value, else the
// last action's.
func (thisRef *Tax) field(field calcapi.Field, problem string) calcapi.Field {
	if problem == "" {
		problem = thisRef.problems[field.ID]
	}
	field.Error = problem
	return field
}

func (thisRef *Tax) rateOptions() []calcapi.Option {
	var options []calcapi.Option
	for _, rate := range thisRef.rates {
		options = append(options, calcapi.Option{Value: rate.name, Label: rate.label()})
	}
	return options
}

// Fill fills in what the tab shows: the answer of Net · tax · gross on
// the display, and the form.
func (thisRef *Tax) Fill(state *calcapi.State) {
	core := thisRef.core
	result, problem := thisRef.solved()
	if problem == "" && thisRef.amount != "" {
		answer := result.answer()
		state.Display = core.FormatPlaces(answer, 2)
		state.Approximate = taxRounds(answer)
		state.Evaluated = true
		state.Expression = thisRef.expression(result)
		for _, part := range []struct {
			label, given string
			value        Number
		}{{"Net", taxNet, result.net}, {"Tax", taxAmount, result.tax}, {"Gross", taxGross, result.gross}} {
			if part.given != result.given {
				state.Readouts = append(state.Readouts, calcapi.Readout{Label: part.label, Value: core.FormatPlaces(part.value, 2)})
			}
		}
	} else if thisRef.amount != "" {
		state.Display = Shown(thisRef.amount)
	}
	if len(thisRef.lines) > 0 {
		_, _, gross := thisRef.totals()
		state.Readouts = append(state.Readouts, calcapi.Readout{Label: "Invoice", Value: core.FormatPlaces(gross, 2)})
	}
	state.Indicators = append(state.Indicators, "TAX "+taxShownRate(result.rate.rate))
	state.Panel = &calcapi.Panel{Sections: []calcapi.Section{
		thisRef.solveSection(result, problem), thisRef.ratesSection(), thisRef.invoiceSection(),
	}}
}

func (thisRef *Tax) solveSection(result taxResult, problem string) calcapi.Section {
	section := calcapi.Section{
		ID: "solve", Title: "Net · tax · gross",
		Note: "From any one of the three; the amount may be an expression: 3 × 19.99",
		Fields: []calcapi.Field{
			{ID: "rate", Label: "Rate", Kind: calcapi.FieldSelect, Value: result.rate.name, Options: thisRef.rateOptions()},
			thisRef.field(calcapi.Field{ID: "amount", Label: "Amount", Kind: calcapi.FieldNumber, Value: thisRef.amount, Placeholder: "0.00"}, problem),
			{ID: "given", Label: "Amount is", Kind: calcapi.FieldSelect, Value: thisRef.given, Options: []calcapi.Option{
				{Value: taxNet, Label: "Net"}, {Value: taxGross, Label: "Gross"}, {Value: taxAmount, Label: "Tax amount"},
			}},
		},
	}
	if problem == "" && thisRef.amount != "" {
		section.Rows = []calcapi.Row{
			thisRef.money("Net", result.net, result.given == taxGross),
			thisRef.money("Tax", result.tax, false),
			thisRef.money("Gross", result.gross, result.given != taxGross),
			{Label: "Rate", Value: result.rate.label()},
		}
	}
	return section
}

func (thisRef *Tax) ratesSection() calcapi.Section {
	table := &calcapi.Table{
		Columns:   []calcapi.Column{{Title: "Name"}, {Title: "Rate %", Numeric: true}},
		RowAction: &calcapi.Action{ID: "rate-remove", Label: "Remove"},
	}
	for _, rate := range thisRef.rates {
		table.Rows = append(table.Rows, []string{rate.name, Shown(Format(rate.rate, calcapi.Auto, false))})
	}
	var rateProblem string
	if thisRef.newRate != "" {
		_, rateProblem = taxPercent(thisRef.newRate)
	}
	return calcapi.Section{
		ID: "rates", Title: "Rates",
		Note: "UK-like to start with; edit them for yours: Germany 19% and 7%, a US state's sales tax",
		Fields: []calcapi.Field{
			thisRef.field(calcapi.Field{ID: "rate-name", Label: "New rate's name", Kind: calcapi.FieldText, Value: thisRef.newName, Placeholder: "Standard"}, ""),
			thisRef.field(calcapi.Field{ID: "rate-value", Label: "New rate %", Kind: calcapi.FieldNumber, Value: thisRef.newRate, Placeholder: "19"}, rateProblem),
			{ID: "default", Label: "Default", Kind: calcapi.FieldSelect, Value: thisRef.chosen("").name, Options: thisRef.rateOptions()},
		},
		Table:   table,
		Actions: []calcapi.Action{{ID: "rate-add", Label: "Add rate"}},
	}
}

func (thisRef *Tax) invoiceSection() calcapi.Section {
	core := thisRef.core
	var quantityProblem, unitProblem string
	if thisRef.lineQuantity != "" {
		_, quantityProblem = taxEvaluate(thisRef.lineQuantity)
	}
	if thisRef.lineUnit != "" {
		_, unitProblem = taxEvaluate(thisRef.lineUnit)
	}
	section := calcapi.Section{
		ID: "invoice", Title: "Invoice",
		Note: "Each line's tax is worked out exactly and rounded only where shown (≈), so shown lines may differ by a cent from the totals",
		Fields: []calcapi.Field{
			{ID: "line-description", Label: "Description", Kind: calcapi.FieldText, Value: thisRef.lineDescription},
			thisRef.field(calcapi.Field{ID: "line-quantity", Label: "Quantity", Kind: calcapi.FieldNumber, Value: thisRef.lineQuantity, Placeholder: "1"}, quantityProblem),
			thisRef.field(calcapi.Field{ID: "line-unit", Label: "Unit price (net)", Kind: calcapi.FieldNumber, Value: thisRef.lineUnit, Placeholder: "0.00"}, unitProblem),
			{ID: "line-rate", Label: "Rate", Kind: calcapi.FieldSelect, Value: thisRef.chosen(thisRef.lineRate).name, Options: thisRef.rateOptions()},
		},
		Actions: []calcapi.Action{{ID: "line-add", Label: "Add line"}},
	}
	if len(thisRef.lines) == 0 {
		return section
	}
	table := &calcapi.Table{
		Columns: []calcapi.Column{
			{Title: "Description"}, {Title: "Qty", Numeric: true}, {Title: "Unit", Numeric: true}, {Title: "Net", Numeric: true},
			{Title: "Rate", Numeric: true}, {Title: "Tax", Numeric: true}, {Title: "Gross", Numeric: true},
		},
		RowAction: &calcapi.Action{ID: "line-remove", Label: "Remove"},
	}
	// the totals per rate, in the order the rates first come
	type perRate struct {
		label           string
		net, tax, gross Number
	}
	var rates []*perRate
	byRate := map[string]*perRate{}
	for index, line := range thisRef.lines {
		net, tax, gross := line.amounts()
		table.Rows = append(table.Rows, []string{
			line.title(index), core.Format(line.quantity), thisRef.cell(line.unit), thisRef.cell(net),
			taxShownRate(line.rate), thisRef.cell(tax), thisRef.cell(gross),
		})
		key := line.rateName + " " + Encode(line.rate)
		at := byRate[key]
		if at == nil {
			at = &perRate{label: taxRate{line.rateName, line.rate}.label(), net: Int(0), tax: Int(0), gross: Int(0)}
			byRate[key] = at
			rates = append(rates, at)
		}
		at.net, _ = Add(at.net, net)
		at.tax, _ = Add(at.tax, tax)
		at.gross, _ = Add(at.gross, gross)
	}
	net, tax, gross := thisRef.totals()
	table.Footer = []string{"Total", "", "", thisRef.cell(net), "", thisRef.cell(tax), thisRef.cell(gross)}
	section.Table = table
	for _, at := range rates {
		section.Rows = append(section.Rows, calcapi.Row{
			Label:       at.label,
			Value:       "net " + core.FormatPlaces(at.net, 2) + " · tax " + core.FormatPlaces(at.tax, 2) + " · gross " + core.FormatPlaces(at.gross, 2),
			Approximate: taxRounds(at.net) || taxRounds(at.tax) || taxRounds(at.gross),
		})
	}
	section.Rows = append(section.Rows, thisRef.money("Net total", net, false), thisRef.money("Tax total", tax, false), thisRef.money("Gross total", gross, true))
	section.Actions = append(section.Actions, calcapi.Action{ID: "invoice-clear", Label: "Clear invoice"}, calcapi.Action{ID: "invoice-tape", Label: "To tape"})
	return section
}

// Value is the answer of Net · tax · gross.
func (thisRef *Tax) Value() (Number, bool, bool) {
	result, ok := thisRef.solve()
	if !ok {
		return Number{}, false, false
	}
	return result.answer(), true, true
}

// Take puts a value in as the amount of Net · tax · gross.
func (thisRef *Tax) Take(value Number) {
	thisRef.amount, thisRef.fresh = taxText(value), true
	delete(thisRef.problems, "amount")
}

// taxText writes a number exactly as the amount field reads it: a decimal
// where it has one ("12.5"), else a fraction ("1/3").
func taxText(n Number) string {
	if !n.Exact() {
		return strconv.FormatFloat(n.Float64(), 'f', -1, 64)
	}
	if text, ok := decimalText(n.rat); ok {
		return text
	}
	return n.rat.Num().String() + "/" + n.rat.Denom().String()
}

// taxSaved is what TAX keeps between runs: the rates, the default, Net ·
// tax · gross's fields and the invoice's lines; numbers exact.
type taxSaved struct {
	Rates   []taxSavedRate `json:"rates,omitempty"`
	Default string         `json:"default,omitempty"`
	Rate    string         `json:"rate,omitempty"`
	Amount  string         `json:"amount,omitempty"`
	Given   string         `json:"given,omitempty"`
	Lines   []taxSavedLine `json:"lines,omitempty"`
}

type taxSavedRate struct {
	Name string `json:"name"`
	Rate string `json:"rate"`
}

type taxSavedLine struct {
	Description string `json:"description,omitempty"`
	Quantity    string `json:"quantity"`
	Unit        string `json:"unit"`
	RateName    string `json:"rateName"`
	Rate        string `json:"rate"`
}

func (thisRef *Tax) Save() json.RawMessage {
	saved := taxSaved{Default: thisRef.defaultRate, Rate: thisRef.rate, Amount: thisRef.amount, Given: thisRef.given}
	for _, rate := range thisRef.rates {
		saved.Rates = append(saved.Rates, taxSavedRate{Name: rate.name, Rate: Encode(rate.rate)})
	}
	for _, line := range thisRef.lines {
		saved.Lines = append(saved.Lines, taxSavedLine{
			Description: line.description, Quantity: Encode(line.quantity), Unit: Encode(line.unit),
			RateName: line.rateName, Rate: Encode(line.rate),
		})
	}
	data, _ := json.Marshal(saved)
	return data
}

func (thisRef *Tax) Restore(data json.RawMessage) {
	var saved taxSaved
	if len(data) == 0 || json.Unmarshal(data, &saved) != nil {
		return
	}
	var rates []taxRate
	names := map[string]bool{}
	for _, kept := range saved.Rates {
		rate, ok := Decode(kept.Rate)
		folded := strings.ToLower(strings.TrimSpace(kept.Name))
		if !ok || folded == "" || names[folded] || rate.Sign() < 0 {
			continue
		}
		names[folded] = true
		rates = append(rates, taxRate{name: strings.TrimSpace(kept.Name), rate: rate})
	}
	if len(rates) > 0 {
		thisRef.rates = rates
	}
	thisRef.defaultRate = thisRef.rates[0].name
	if rate, ok := thisRef.rateNamed(saved.Default); ok {
		thisRef.defaultRate = rate.name
	}
	thisRef.rate = ""
	if rate, ok := thisRef.rateNamed(saved.Rate); ok {
		thisRef.rate = rate.name
	}
	thisRef.amount, thisRef.fresh = saved.Amount, false
	switch saved.Given {
	case taxNet, taxGross, taxAmount:
		thisRef.given = saved.Given
	}
	thisRef.lines = nil
	for _, kept := range saved.Lines {
		quantity, ok1 := Decode(kept.Quantity)
		unit, ok2 := Decode(kept.Unit)
		rate, ok3 := Decode(kept.Rate)
		if ok1 && ok2 && ok3 {
			thisRef.lines = append(thisRef.lines, taxLine{description: kept.Description, quantity: quantity, unit: unit, rateName: kept.RateName, rate: rate})
		}
	}
}
