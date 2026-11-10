package engine

import (
	"encoding/json"
	"errors"
	"math"
	"strings"

	"github.com/codemodify/office-calculator/calcapi"
)

// The Financial tab's calculators, its worksheets as a BA II Plus or an
// HP-12C has them.
const (
	financialTVM      = "tvm"
	financialAmortise = "amortisation"
	financialInterest = "interest"
	financialCashFlow = "cashflows"
)

// financialMaxRows is the most rows an amortisation schedule shows: 30
// years of monthly payments.
const financialMaxRows = 360

// The Financial tab's errors.
var (
	errFinancialFields   = errors.New("correct the fields marked first")
	errFinancialNoAnswer = errors.New("no solution: check the signs (money paid out is negative, money received positive)")
	errFinancialPerYear  = errors.New("P/Y must be more than 0")
)

// newFinancial is the money worksheets: time value of money (a loan, a
// savings plan), a loan's amortisation schedule, simple and compound
// interest, and a series of cash flows' NPV, IRR and payback.
func newFinancial(core *Core) Tab {
	return &Financial{core: core, calculator: financialTVM, values: map[string]string{}, exact: map[string]Number{}}
}

// Financial is the Financial tab: a form, one calculator shown at a time.
type Financial struct {
	core       *Core
	calculator string
	// values are the fields as typed, by ID; the TVM fields are shared by
	// the TVM and the amortisation calculators
	values map[string]string
	// exact are the fields' values written by the tab (a result, a value
	// taken), kept exactly; a field typed in loses its own
	exact map[string]Number
	// solved is the TVM field last worked out, "" for none
	solved string
	// answer is the TVM's last result, and whether it is approximate
	answer      Number
	approximate bool
	err         string
}

// financialAnswer is what a calculator comes to, for the display.
type financialAnswer struct {
	label       string
	value       Number
	text        string
	approximate bool
	ok          bool
}

// financialCalculators are the calculators, in the selector's order.
var financialCalculators = []calcapi.Option{
	{Value: financialTVM, Label: "Loan & savings (TVM)"},
	{Value: financialAmortise, Label: "Amortisation"},
	{Value: financialInterest, Label: "Interest"},
	{Value: financialCashFlow, Label: "Cash flows (NPV / IRR)"},
}

// financialFieldsOf are each calculator's fields, by ID: what its Clear
// empties.
var financialFieldsOf = map[string][]string{
	financialTVM:      {"n", "iy", "pv", "pmt", "fv", "py", "timing"},
	financialAmortise: {"n", "iy", "pv", "pmt", "fv", "py", "timing"},
	financialInterest: {"principal", "annualRate", "years", "compounding"},
	financialCashFlow: {"flows", "discount"},
}

// financialTVMFields are the TVM's number fields: their labels, and what
// computing each is called.
var financialTVMFields = []struct{ id, label, short string }{
	{"n", "N (number of payments)", "N"},
	{"iy", "I/Y (interest, % a year)", "I/Y"},
	{"pv", "PV (present value)", "PV"},
	{"pmt", "PMT (payment)", "PMT"},
	{"fv", "FV (future value)", "FV"},
}

// financialCompounding are the interest's compoundings a year.
var financialCompounding = []calcapi.Option{
	{Value: "1", Label: "yearly"},
	{Value: "2", Label: "half-yearly"},
	{Value: "4", Label: "quarterly"},
	{Value: "12", Label: "monthly"},
	{Value: "365", Label: "daily"},
	{Value: "continuous", Label: "continuously"},
}

var financialTiming = []calcapi.Option{
	{Value: "end", Label: "end of each period"},
	{Value: "begin", Label: "beginning of each period (BGN)"},
}

// Info is the tab.
func (thisRef *Financial) Info() calcapi.Mode {
	return calcapi.Mode{
		ID: calcapi.ModeFinancial, Title: "Financial", Input: calcapi.InputForm,
		Summary: "Loans and savings (N, I/Y, PV, PMT, FV), amortisation schedules, compound interest, NPV and IRR",
	}
}

// Press and Type: the tab is a form, with no keys of its own.
func (thisRef *Financial) Press(string) bool { return false }
func (thisRef *Financial) Type(string) bool  { return false }

// SetField sets a field; a select's value it has not is an error.
func (thisRef *Financial) SetField(id, value string) error {
	thisRef.err = ""
	value = strings.TrimSpace(value)
	switch id {
	case "calculator":
		if !financialHas(financialCalculators, value) {
			return errors.New("no such calculator: " + value)
		}
		thisRef.calculator = value
		return nil
	case "timing":
		if value != "" && !financialHas(financialTiming, value) {
			return errors.New("payments are at the end or the beginning of a period")
		}
	case "compounding":
		if value != "" && !financialHas(financialCompounding, value) {
			return errors.New("no such compounding: " + value)
		}
	case "n", "iy", "pv", "pmt", "fv", "py", "principal", "annualRate", "years", "flows", "discount":
	default:
		return errors.New("no such field: " + id)
	}
	thisRef.values[id] = value
	delete(thisRef.exact, id)
	if id == thisRef.solved {
		thisRef.solved = ""
	}
	return nil
}

func financialHas(options []calcapi.Option, value string) bool {
	for _, option := range options {
		if option.Value == value {
			return true
		}
	}
	return false
}

// Act runs a button: compute a TVM field, or clear the calculator shown.
func (thisRef *Financial) Act(id string, _ int) error {
	thisRef.err = ""
	if id == "clear" {
		for _, field := range financialFieldsOf[thisRef.calculator] {
			delete(thisRef.values, field)
			delete(thisRef.exact, field)
		}
		if thisRef.calculator == financialTVM || thisRef.calculator == financialAmortise {
			thisRef.solved = ""
		}
		return nil
	}
	target, ok := strings.CutPrefix(id, "compute-")
	if !ok || thisRef.calculator != financialTVM {
		return errors.New("no such action: " + id)
	}
	short := ""
	for _, field := range financialTVMFields {
		if field.id == target {
			short = field.short
		}
	}
	if short == "" {
		return errors.New("no such action: " + id)
	}
	tvm, problems := thisRef.tvm()
	for field, problem := range problems {
		if field != target && problem != "" {
			return thisRef.fail(errFinancialFields)
		}
	}
	value, approximate, err := tvm.solve(target)
	if err != nil {
		return thisRef.fail(err)
	}
	thisRef.put(target, value)
	thisRef.solved, thisRef.answer, thisRef.approximate = target, value, approximate
	// onto the tape as the field shows it: a payment is paid in cents
	thisRef.core.Record(calcapi.ModeFinancial, Line{Expression: "TVM " + short, Value: financialShown(target, value)})
	return nil
}

func (thisRef *Financial) fail(err error) error {
	thisRef.err = err.Error()
	return err
}

// put writes a value into a field, kept exactly; the field shows money to
// the cent, a rate to 6 decimals and a count to 4, as a person reads them.
func (thisRef *Financial) put(id string, value Number) {
	thisRef.values[id] = Format(financialShown(id, value), calcapi.Auto, false)
	thisRef.exact[id] = value
}

// financialShown is a field's value rounded as the field shows it.
func financialShown(id string, value Number) Number {
	switch id {
	case "iy", "annualRate", "discount":
		return Round(value, 6, calcapi.RoundHalfUp)
	case "n", "years":
		return Round(value, 4, calcapi.RoundHalfUp)
	}
	return Round(value, 2, calcapi.RoundHalfUp)
}

// number is a field's value: what the tab wrote, else what was typed
// worked out as an expression (a trailing % dropped from a rate), else
// fallback for an empty field; and what is wrong with it.
func (thisRef *Financial) number(id string, fallback Number) (Number, string) {
	if value, ok := thisRef.exact[id]; ok {
		return value, ""
	}
	text := strings.TrimSpace(thisRef.values[id])
	switch id {
	case "iy", "annualRate", "discount":
		text = strings.TrimSpace(strings.TrimSuffix(text, "%"))
	}
	if text == "" {
		return fallback, ""
	}
	value, err := Evaluate(text, Options{Degrees: thisRef.core.settings.Degrees})
	if err != nil {
		return Number{}, err.Error()
	}
	return value, ""
}

// tvm is the TVM fields' values, and their problems by field ID.
func (thisRef *Financial) tvm() (financialTVMValues, map[string]string) {
	problems := map[string]string{}
	read := func(id string, fallback Number) Number {
		value, problem := thisRef.number(id, fallback)
		problems[id] = problem
		return value
	}
	tvm := financialTVMValues{
		n: read("n", Int(0)), rate: read("iy", Int(0)), pv: read("pv", Int(0)), pmt: read("pmt", Int(0)),
		fv: read("fv", Int(0)), perYear: read("py", Int(12)), begin: thisRef.values["timing"] == "begin",
	}
	if problems["py"] == "" && tvm.perYear.Sign() <= 0 {
		problems["py"] = errFinancialPerYear.Error()
	}
	return tvm, problems
}

// Fill shows the selector, the calculator chosen and its answer.
func (thisRef *Financial) Fill(state *calcapi.State) {
	selector := calcapi.Section{ID: "calculator", Fields: []calcapi.Field{{
		ID: "calculator", Label: "Calculator", Kind: calcapi.FieldSelect, Value: thisRef.calculator, Options: financialCalculators,
	}}}
	section, answer := thisRef.section()
	state.Panel = &calcapi.Panel{Sections: []calcapi.Section{selector, section}}
	if answer.ok {
		state.Expression = answer.label + " ="
		state.Display = answer.text
		state.Evaluated = true
		state.Approximate = answer.approximate
	}
	state.Error = thisRef.err
	if (thisRef.calculator == financialTVM || thisRef.calculator == financialAmortise) && thisRef.values["timing"] == "begin" {
		state.Indicators = append(state.Indicators, "BGN")
	}
}

// section is the calculator shown's section and its answer.
func (thisRef *Financial) section() (calcapi.Section, financialAnswer) {
	switch thisRef.calculator {
	case financialAmortise:
		return thisRef.amortisation()
	case financialInterest:
		return thisRef.interest()
	case financialCashFlow:
		return thisRef.cashFlows()
	}
	return thisRef.tvmSection()
}

// Value is the calculator shown's answer: the TVM's last result, the
// payment, the final amount, the NPV.
func (thisRef *Financial) Value() (Number, bool, bool) {
	_, answer := thisRef.section()
	return answer.value, answer.ok, answer.ok
}

// Take puts a value into the main amount: the PV of a loan, the interest's
// principal; a cash flow onto the end of the cash flows.
func (thisRef *Financial) Take(value Number) {
	thisRef.err = ""
	switch thisRef.calculator {
	case financialInterest:
		thisRef.put("principal", value)
	case financialCashFlow:
		flows := strings.TrimSpace(thisRef.values["flows"])
		if flows != "" {
			flows += ", "
		}
		thisRef.values["flows"] = flows + Format(value, calcapi.Auto, false)
	default:
		thisRef.put("pv", value)
		if thisRef.solved == "pv" {
			thisRef.solved = ""
		}
	}
}

// field is a number field of the form, with the problem of its value.
func (thisRef *Financial) field(id, label, placeholder string, problems map[string]string) calcapi.Field {
	return calcapi.Field{ID: id, Label: label, Kind: calcapi.FieldNumber, Value: thisRef.values[id], Placeholder: placeholder, Error: problems[id]}
}

// timingField is when the payments are made.
func (thisRef *Financial) timingField() calcapi.Field {
	value := thisRef.values["timing"]
	if value == "" {
		value = "end"
	}
	return calcapi.Field{ID: "timing", Label: "Payments at", Kind: calcapi.FieldSelect, Value: value, Options: financialTiming}
}

// money is a row of an amount of money, in cents.
func (thisRef *Financial) money(label string, n Number, strong bool) calcapi.Row {
	return calcapi.Row{Label: label, Value: thisRef.core.FormatPlaces(n, 2), Strong: strong, Approximate: financialRounds(n, 2)}
}

// moneyAnswer is an amount of money for the display.
func (thisRef *Financial) moneyAnswer(label string, n Number) financialAnswer {
	return financialAnswer{label: label, value: n, text: thisRef.core.FormatPlaces(n, 2), approximate: financialRounds(n, 2), ok: true}
}

// financialRounds says whether n shown with places decimals is rounded.
func financialRounds(n Number, places int) bool {
	return !n.Exact() || Round(n, places, calcapi.RoundDown).rat.Cmp(n.rat) != 0
}

// financialMoneyField says whether a TVM field is an amount of money.
func financialMoneyField(id string) bool { return id == "pv" || id == "pmt" || id == "fv" }

func (thisRef *Financial) tvmSection() (calcapi.Section, financialAnswer) {
	tvm, problems := thisRef.tvm()
	section := calcapi.Section{
		ID: financialTVM, Title: "Loan & savings (TVM)",
		Note: "Fill in four of N, I/Y, PV, PMT, FV and compute the fifth. Money paid out is negative: a loan's PV is positive, its PMT negative. Fields take expressions: 30×12.",
	}
	for _, field := range financialTVMFields {
		section.Fields = append(section.Fields, thisRef.field(field.id, field.label, "0", problems))
		section.Actions = append(section.Actions, calcapi.Action{ID: "compute-" + field.id, Label: "Compute " + field.short, Primary: field.id == "pmt"})
	}
	section.Fields = append(section.Fields, thisRef.field("py", "P/Y (payments a year)", "12", problems), thisRef.timingField())
	section.Actions = append(section.Actions, calcapi.Action{ID: "clear", Label: "Clear"})
	var answer financialAnswer
	if thisRef.solved != "" {
		short := ""
		for _, field := range financialTVMFields {
			if field.id == thisRef.solved {
				short = field.short
			}
		}
		if financialMoneyField(thisRef.solved) {
			answer = thisRef.moneyAnswer(short, thisRef.answer)
			answer.approximate = answer.approximate || thisRef.approximate
		} else {
			answer = financialAnswer{label: short, value: thisRef.answer, text: thisRef.core.Format(thisRef.answer),
				approximate: thisRef.approximate || thisRef.core.Rounded(thisRef.answer), ok: true}
		}
		section.Rows = append(section.Rows, calcapi.Row{Label: short, Value: answer.text, Strong: true, Approximate: answer.approximate})
	}
	valid := true
	for _, problem := range problems {
		valid = valid && problem == ""
	}
	if valid {
		o := &financialOps{}
		paid := o.abs(o.mul(tvm.n, tvm.pmt))
		interest := o.abs(o.add(o.add(tvm.pv, o.mul(tvm.n, tvm.pmt)), tvm.fv))
		if o.err == nil && !tvm.pmt.IsZero() {
			section.Rows = append(section.Rows, thisRef.money("Total of payments", paid, false), thisRef.money("Total interest", interest, false))
		}
	}
	return section, answer
}

func (thisRef *Financial) amortisation() (calcapi.Section, financialAnswer) {
	tvm, problems := thisRef.tvm()
	section := calcapi.Section{
		ID: financialAmortise, Title: "Amortisation",
		Note: "The TVM's loan, payment by payment, each interest rounded to the cent. PMT left empty is worked out; FV is a balloon left to pay.",
		Fields: []calcapi.Field{
			thisRef.field("pv", "Loan (PV)", "0", problems),
			thisRef.field("iy", "I/Y (interest, % a year)", "0", problems),
			thisRef.field("n", "N (number of payments)", "0", problems),
			thisRef.field("pmt", "PMT (payment)", "worked out", problems),
			thisRef.field("fv", "FV (balloon)", "0", problems),
			thisRef.field("py", "P/Y (payments a year)", "12", problems),
			thisRef.timingField(),
		},
		Actions: []calcapi.Action{{ID: "clear", Label: "Clear"}},
	}
	if problems["n"] == "" {
		if whole, ok := whole(tvm.n); !ok || whole.Sign() <= 0 {
			problems["n"] = "a whole number of payments, 1 or more"
		}
	}
	if problems["pv"] == "" && tvm.pv.IsZero() {
		problems["pv"] = "the amount borrowed"
	}
	for index := range section.Fields {
		section.Fields[index].Error = problems[section.Fields[index].ID]
	}
	for _, problem := range problems {
		if problem != "" {
			return section, financialAnswer{}
		}
	}
	if strings.TrimSpace(thisRef.values["pmt"]) == "" {
		if _, ok := thisRef.exact["pmt"]; !ok {
			pmt, _, err := tvm.solve("pmt")
			if err != nil {
				section.Fields[3].Error = err.Error()
				return section, financialAnswer{}
			}
			tvm.pmt = pmt
		}
	}
	schedule, err := tvm.schedule()
	if err != nil {
		section.Note += " " + err.Error()
		return section, financialAnswer{}
	}
	core := thisRef.core
	section.Table = &calcapi.Table{Columns: []calcapi.Column{
		{Title: "Period", Numeric: true}, {Title: "Payment", Numeric: true}, {Title: "Interest", Numeric: true},
		{Title: "Principal", Numeric: true}, {Title: "Balance", Numeric: true},
	}}
	for index, line := range schedule.lines {
		section.Table.Rows = append(section.Table.Rows, []string{
			itoa(index + 1), core.FormatPlaces(line.payment, 2), core.FormatPlaces(line.interest, 2),
			core.FormatPlaces(line.principal, 2), core.FormatPlaces(line.balance, 2),
		})
	}
	section.Table.Footer = []string{"Total", core.FormatPlaces(schedule.paid, 2), core.FormatPlaces(schedule.interest, 2), core.FormatPlaces(schedule.principal, 2), ""}
	if schedule.more > 0 {
		section.Note += " The first " + itoa(financialMaxRows) + " payments shown, of " + core.Format(tvm.n) + "."
	}
	first := schedule.lines[0].payment
	section.Rows = append(section.Rows, thisRef.money("Payment", first, true))
	if last := schedule.lines[len(schedule.lines)-1]; schedule.more == 0 && last.payment.Rat().Cmp(first.Rat()) != 0 {
		section.Rows = append(section.Rows, thisRef.money("Last payment", last.payment, false))
	}
	section.Rows = append(section.Rows,
		thisRef.money("Total paid", schedule.paid, false),
		thisRef.money("Total interest", schedule.interest, false))
	if last := schedule.lines[len(schedule.lines)-1]; !last.balance.IsZero() {
		section.Rows = append(section.Rows, thisRef.money("Balance left", last.balance, false))
	}
	return section, thisRef.moneyAnswer("Payment", first)
}

func (thisRef *Financial) interest() (calcapi.Section, financialAnswer) {
	problems := map[string]string{}
	read := func(id string) Number {
		value, problem := thisRef.number(id, Int(0))
		problems[id] = problem
		return value
	}
	principal, rate, years := read("principal"), read("annualRate"), read("years")
	compounding := thisRef.values["compounding"]
	if compounding == "" {
		compounding = "12"
	}
	section := calcapi.Section{
		ID: financialInterest, Title: "Interest",
		Note: "Simple interest, and compound interest at the rate given a year (APR) with the effective annual rate it comes to (APY).",
		Fields: []calcapi.Field{
			thisRef.field("principal", "Principal", "0", problems),
			thisRef.field("annualRate", "Rate (% a year)", "0", problems),
			thisRef.field("years", "Years", "0", problems),
			{ID: "compounding", Label: "Compounded", Kind: calcapi.FieldSelect, Value: compounding, Options: financialCompounding},
		},
		Actions: []calcapi.Action{{ID: "clear", Label: "Clear"}},
	}
	for _, problem := range problems {
		if problem != "" {
			return section, financialAnswer{}
		}
	}
	o := &financialOps{}
	r := Percent(rate)
	simple := o.mul(o.mul(principal, r), years)
	var growth, effective Number
	if compounding == "continuous" {
		growth = o.keep(Inexact(o.mul(r, years), math.Exp))
		effective = o.keep(Inexact(r, math.Expm1))
	} else {
		perYear, _ := ParseNumber(compounding)
		step := o.add(Int(1), o.div(r, perYear))
		growth = o.pow(step, o.mul(perYear, years))
		effective = o.sub(o.pow(step, perYear), Int(1))
	}
	amount := o.mul(principal, growth)
	compound := o.sub(amount, principal)
	simpleAmount := o.add(principal, simple)
	effectivePercent := o.mul(effective, Int(100))
	if o.err != nil {
		section.Note += " " + o.err.Error()
		return section, financialAnswer{}
	}
	core := thisRef.core
	section.Rows = []calcapi.Row{
		thisRef.money("Simple interest", simple, false),
		thisRef.money("Simple: final amount", simpleAmount, false),
		thisRef.money("Compound interest", compound, false),
		thisRef.money("Compound: final amount", amount, true),
		{Label: "Effective annual rate (APY)", Value: core.Format(effectivePercent) + "%", Approximate: core.Rounded(effectivePercent)},
	}
	return section, thisRef.moneyAnswer("Final amount", amount)
}

func (thisRef *Financial) cashFlows() (calcapi.Section, financialAnswer) {
	problems := map[string]string{}
	flows, problem := financialParseFlows(thisRef.values["flows"], thisRef.core.settings.Degrees)
	problems["flows"] = problem
	rate, problem := thisRef.number("discount", Int(0))
	problems["discount"] = problem
	if problem == "" && rate.Float64() <= -100 {
		problems["discount"] = "more than −100%"
	}
	section := calcapi.Section{
		ID: financialCashFlow, Title: "Cash flows (NPV / IRR)",
		Note: "Cash flows, one a period, separated by commas or spaces: the first is now (usually an outlay, negative): −1000, 300, 400, 500.",
		Fields: []calcapi.Field{
			{ID: "flows", Label: "Cash flows", Kind: calcapi.FieldText, Value: thisRef.values["flows"], Placeholder: "−1000, 300, 400, 500", Error: problems["flows"]},
			thisRef.field("discount", "Discount rate (% a period)", "0", problems),
		},
		Actions: []calcapi.Action{{ID: "clear", Label: "Clear"}},
	}
	if problems["flows"] != "" || problems["discount"] != "" || len(flows) == 0 {
		return section, financialAnswer{}
	}
	core := thisRef.core
	npv, err := financialNPV(flows, Percent(rate))
	if err != nil {
		section.Note += " " + err.Error()
		return section, financialAnswer{}
	}
	total := Int(0)
	for _, flow := range flows {
		total, _ = Add(total, flow)
	}
	section.Rows = append(section.Rows, thisRef.money("NPV", npv, true), thisRef.money("Net total (undiscounted)", total, false))
	if irr, err := financialIRR(flows); err != nil {
		section.Fields[0].Error = err.Error()
	} else {
		section.Rows = append(section.Rows, calcapi.Row{Label: "IRR", Value: core.Format(irr) + "%", Approximate: true})
	}
	payback := "never"
	approximate := false
	if periods, ok := financialPayback(flows); ok {
		payback = core.Format(periods) + " periods"
		approximate = core.Rounded(periods)
	}
	section.Rows = append(section.Rows, calcapi.Row{Label: "Payback period", Value: payback, Approximate: approximate})
	return section, thisRef.moneyAnswer("NPV", npv)
}

// financialParseFlows reads cash flows separated by commas, semicolons or
// spaces, each an expression; the problem with them.
func financialParseFlows(text string, degrees bool) ([]Number, string) {
	parts := strings.FieldsFunc(text, func(r rune) bool { return r == ',' || r == ';' || r == ' ' || r == '\t' || r == '\n' })
	flows := make([]Number, 0, len(parts))
	for _, part := range parts {
		value, err := Evaluate(part, Options{Degrees: degrees})
		if err != nil {
			return nil, "“" + part + "”: " + err.Error()
		}
		flows = append(flows, value)
	}
	return flows, ""
}

// financialNPV is the flows' value now, each discounted by rate a period:
// Σ flowₖ ÷ (1 + rate)ᵏ, exact for an exact rate.
func financialNPV(flows []Number, rate Number) (Number, error) {
	o := &financialOps{}
	step := o.add(Int(1), rate)
	npv := Int(0)
	for period, flow := range flows {
		npv = o.add(npv, o.div(flow, o.pow(step, Int(int64(period)))))
	}
	return npv, o.err
}

// financialIRR is the discount rate, in percent, at which the flows' NPV
// is 0; an error where the flows do not change sign.
func financialIRR(flows []Number) (Number, error) {
	negative, positive := false, false
	values := make([]float64, len(flows))
	for index, flow := range flows {
		negative = negative || flow.Sign() < 0
		positive = positive || flow.Sign() > 0
		values[index] = flow.Float64()
	}
	if !negative || !positive {
		return Number{}, errors.New("IRR needs the cash flows to change sign: an outlay (negative) and a return (positive)")
	}
	npv := func(rate float64) float64 {
		sum := 0.0
		for period, value := range values {
			sum += value * math.Pow(1+rate, -float64(period))
		}
		return sum
	}
	rate, ok := financialRoot(npv)
	if !ok {
		return Number{}, errors.New("no IRR found")
	}
	return Float(rate * 100), nil
}

// financialPayback is the periods (a fraction of the last one, as earned
// through it) until the flows added up are no longer negative; false where
// they never are.
func financialPayback(flows []Number) (Number, bool) {
	total := Int(0)
	for period, flow := range flows {
		next, err := Add(total, flow)
		if err != nil {
			return Number{}, false
		}
		if next.Sign() >= 0 {
			if period == 0 || total.Sign() >= 0 {
				return Int(int64(period)), true
			}
			share, err := Div(Neg(total), flow)
			if err != nil {
				return Number{}, false
			}
			periods, err := Add(Int(int64(period-1)), share)
			return periods, err == nil
		}
		total = next
	}
	return Number{}, false
}

// financialRoot finds a root of f between −99% and 100,000% a period, the
// one nearest 0 from above where there are several: a scan for a change of
// sign, then bisection.
func financialRoot(f func(float64) float64) (float64, bool) {
	grid := []float64{
		-0.99, -0.9, -0.75, -0.5, -0.3, -0.2, -0.1, -0.05, -0.02, -0.01, -0.005, -0.001, -1e-4, -1e-6, 0,
		1e-6, 1e-4, 0.001, 0.002, 0.005, 0.01, 0.015, 0.02, 0.03, 0.05, 0.075, 0.1, 0.15, 0.2, 0.3, 0.5, 0.75,
		1, 1.5, 2, 3, 5, 10, 100, 1000,
	}
	type bracket struct{ low, high float64 }
	var brackets []bracket
	previous, previousValue, have := 0.0, 0.0, false
	for _, at := range grid {
		value := f(at)
		if math.IsNaN(value) || math.IsInf(value, 0) {
			have = false
			continue
		}
		if value == 0 {
			return at, true
		}
		if have && (previousValue < 0) != (value < 0) {
			brackets = append(brackets, bracket{previous, at})
		}
		previous, previousValue, have = at, value, true
	}
	if len(brackets) == 0 {
		return 0, false
	}
	chosen := brackets[len(brackets)-1]
	for _, candidate := range brackets {
		if candidate.low >= 0 {
			chosen = candidate
			break
		}
		chosen = candidate // the nearest below 0 so far
	}
	low, high := chosen.low, chosen.high
	lowValue := f(low)
	for range 200 {
		middle := (low + high) / 2
		value := f(middle)
		if value == 0 || high-low < 1e-16 {
			return middle, true
		}
		if (value < 0) == (lowValue < 0) {
			low, lowValue = middle, value
		} else {
			high = middle
		}
	}
	return (low + high) / 2, true
}

// financialTVMValues are a TVM's registers, as on an HP-12C: N payments,
// I/Y percent a year, PV, PMT, FV (money received positive, paid out
// negative), P/Y payments a year, at the beginning of a period or its end.
type financialTVMValues struct {
	n, rate, pv, pmt, fv, perYear Number
	begin                         bool
}

// periodic is the rate a period, as a fraction: I/Y ÷ 100 ÷ P/Y.
func (thisRef financialTVMValues) periodic(o *financialOps) Number {
	if thisRef.perYear.Sign() <= 0 {
		o.fail(errFinancialPerYear)
		return Int(0)
	}
	return o.div(Percent(thisRef.rate), thisRef.perYear)
}

// residual is the TVM equation's left side at the rate i a period, in
// float64: PV·(1+i)ⁿ + PMT·(1+i·t)·((1+i)ⁿ − 1)/i + FV, which is 0 for
// the registers that agree.
func (thisRef financialTVMValues) residual(i float64) float64 {
	n, pv, pmt, fv := thisRef.n.Float64(), thisRef.pv.Float64(), thisRef.pmt.Float64(), thisRef.fv.Float64()
	if i <= -1 {
		return math.NaN()
	}
	if i == 0 {
		return pv + pmt*n + fv
	}
	growthLess1 := math.Expm1(n * math.Log1p(i))
	timing := 1.0
	if thisRef.begin {
		timing = 1 + i
	}
	return pv*(growthLess1+1) + pmt*timing*growthLess1/i + fv
}

// solve works out the register target from the others: PV, PMT and FV
// in closed form (exact for a whole N and an exact rate), N by logarithms
// and I/Y by a search, both approximate.
func (thisRef financialTVMValues) solve(target string) (Number, bool, error) {
	o := &financialOps{}
	i := thisRef.periodic(o)
	if o.err != nil {
		return Number{}, false, o.err
	}
	n, pv, pmt, fv := thisRef.n, thisRef.pv, thisRef.pmt, thisRef.fv
	timing := Int(1)
	if thisRef.begin {
		timing = o.add(Int(1), i)
	}
	var result Number
	approximate := false
	switch target {
	case "pv", "pmt", "fv":
		if i.IsZero() {
			payments := o.mul(n, pmt)
			switch target {
			case "pv":
				result = Neg(o.add(fv, payments))
			case "fv":
				result = Neg(o.add(pv, payments))
			default:
				if n.IsZero() {
					return Number{}, false, errors.New("N is 0: no payments to work out")
				}
				result = Neg(o.div(o.add(pv, fv), n))
			}
			break
		}
		growth := o.pow(o.add(Int(1), i), n)
		annuity := o.mul(o.div(o.sub(growth, Int(1)), i), timing)
		switch target {
		case "pv":
			result = Neg(o.div(o.add(fv, o.mul(pmt, annuity)), growth))
		case "fv":
			result = Neg(o.add(o.mul(pv, growth), o.mul(pmt, annuity)))
		default:
			if annuity.IsZero() {
				return Number{}, false, errors.New("N is 0: no payments to work out")
			}
			result = Neg(o.div(o.add(o.mul(pv, growth), fv), annuity))
		}
	case "n":
		approximate = true
		if i.IsZero() {
			if pmt.IsZero() {
				return Number{}, false, errFinancialNoAnswer
			}
			result = Neg(o.div(o.add(pv, fv), pmt))
			if result.Sign() < 0 {
				return Number{}, false, errFinancialNoAnswer
			}
			approximate = false
			break
		}
		// PV·g + A·(g − 1) + FV = 0, A = PMT·(1+i·t)/i: g = (A − FV)/(PV + A)
		share := o.div(o.mul(pmt, timing), i)
		base := o.add(pv, share)
		if o.err != nil || base.IsZero() {
			return Number{}, false, errFinancialNoAnswer
		}
		growth := o.div(o.sub(share, fv), base)
		step := o.add(Int(1), i)
		if growth.Sign() <= 0 || step.Sign() <= 0 {
			return Number{}, false, errFinancialNoAnswer
		}
		periods := math.Log(growth.Float64()) / math.Log1p(i.Float64())
		if math.IsNaN(periods) || math.IsInf(periods, 0) || periods < 0 {
			return Number{}, false, errFinancialNoAnswer
		}
		if rounded := math.Round(periods); math.Abs(periods-rounded) < 1e-7 {
			result = Int(int64(rounded)) // the whole number it is, as near as a float tells
		} else {
			result = Float(periods)
		}
	case "iy":
		if n.Sign() <= 0 {
			return Number{}, false, errors.New("N must be more than 0")
		}
		if exact := o.add(o.add(pv, o.mul(n, pmt)), fv); o.err == nil && exact.Exact() && exact.IsZero() {
			return Int(0), false, nil
		}
		if pv.IsZero() && pmt.IsZero() || pmt.IsZero() && fv.IsZero() {
			return Number{}, false, errFinancialNoAnswer
		}
		rate, ok := financialRoot(thisRef.residual)
		if !ok {
			return Number{}, false, errFinancialNoAnswer
		}
		result = o.mul(Float(rate*100), thisRef.perYear)
		approximate = true
	default:
		return Number{}, false, errors.New("no such field: " + target)
	}
	if o.err != nil {
		return Number{}, false, o.err
	}
	return result, approximate || !result.Exact(), nil
}

// financialLine is a line of an amortisation schedule.
type financialLine struct{ payment, interest, principal, balance Number }

// financialSchedule is a loan's schedule, at most financialMaxRows lines,
// with the totals of those, and how many payments are not shown.
type financialSchedule struct {
	lines                     []financialLine
	paid, interest, principal Number
	more                      int64
}

// schedule is the loan paid off a payment at a time: each period's
// interest on the balance rounded to the cent (half away from zero), the
// rest of the payment repaying the loan; the last payment clears what is
// left, where no balloon (FV) is left to pay. Amounts as the borrower's:
// positive.
func (thisRef financialTVMValues) schedule() (financialSchedule, error) {
	o := &financialOps{}
	i := thisRef.periodic(o)
	sign := Int(1)
	if thisRef.pv.Sign() < 0 {
		sign = Int(-1)
	}
	balance := o.abs(thisRef.pv)
	payment := Round(o.mul(Neg(thisRef.pmt), sign), 2, calcapi.RoundHalfUp)
	count, _ := whole(thisRef.n)
	periods := count.Int64()
	if !count.IsInt64() {
		periods = math.MaxInt64
	}
	shown := min(periods, financialMaxRows)
	schedule := financialSchedule{paid: Int(0), interest: Int(0), principal: Int(0), more: periods - shown}
	for period := int64(1); period <= shown; period++ {
		interest := Int(0)
		if !thisRef.begin || period > 1 {
			interest = Round(o.mul(balance, i), 2, calcapi.RoundHalfUp)
		}
		paid := payment
		if period == periods && thisRef.fv.IsZero() {
			paid = o.add(balance, interest)
		}
		principal := o.sub(paid, interest)
		balance = o.sub(balance, principal)
		if o.err != nil {
			return financialSchedule{}, o.err
		}
		schedule.lines = append(schedule.lines, financialLine{payment: paid, interest: interest, principal: principal, balance: balance})
		schedule.paid = o.add(schedule.paid, paid)
		schedule.interest = o.add(schedule.interest, interest)
		schedule.principal = o.add(schedule.principal, principal)
	}
	return schedule, o.err
}

// financialOps chains the operations on Numbers, keeping the first error.
type financialOps struct{ err error }

func (thisRef *financialOps) fail(err error) {
	if thisRef.err == nil {
		thisRef.err = err
	}
}

func (thisRef *financialOps) keep(n Number, err error) Number {
	if err != nil {
		thisRef.fail(err)
		return Int(0)
	}
	return n
}

func (thisRef *financialOps) add(a, b Number) Number { return thisRef.keep(Add(a, b)) }
func (thisRef *financialOps) sub(a, b Number) Number { return thisRef.keep(Sub(a, b)) }
func (thisRef *financialOps) mul(a, b Number) Number { return thisRef.keep(Mul(a, b)) }
func (thisRef *financialOps) div(a, b Number) Number { return thisRef.keep(Div(a, b)) }
func (thisRef *financialOps) pow(a, b Number) Number { return thisRef.keep(Pow(a, b)) }

func (thisRef *financialOps) abs(a Number) Number {
	if a.Sign() < 0 {
		return Neg(a)
	}
	return a
}

// financialSaved is what Financial keeps between runs: the calculator
// shown, the fields as typed, those the tab wrote exactly, and the TVM's
// last result.
type financialSaved struct {
	Calculator  string            `json:"calculator"`
	Values      map[string]string `json:"values,omitempty"`
	Exact       map[string]string `json:"exact,omitempty"`
	Solved      string            `json:"solved,omitempty"`
	Answer      string            `json:"answer,omitempty"`
	Approximate bool              `json:"approximate,omitempty"`
}

func (thisRef *Financial) Save() json.RawMessage {
	saved := financialSaved{Calculator: thisRef.calculator, Values: thisRef.values, Exact: map[string]string{},
		Solved: thisRef.solved, Approximate: thisRef.approximate}
	for id, value := range thisRef.exact {
		saved.Exact[id] = Encode(value)
	}
	if thisRef.solved != "" {
		saved.Answer = Encode(thisRef.answer)
	}
	data, _ := json.Marshal(saved)
	return data
}

func (thisRef *Financial) Restore(data json.RawMessage) {
	var saved financialSaved
	if len(data) == 0 || json.Unmarshal(data, &saved) != nil {
		return
	}
	if financialHas(financialCalculators, saved.Calculator) {
		thisRef.calculator = saved.Calculator
	}
	thisRef.values, thisRef.exact = map[string]string{}, map[string]Number{}
	for id, value := range saved.Values {
		if thisRef.SetField(id, value) != nil {
			delete(thisRef.values, id)
		}
	}
	for id, text := range saved.Exact {
		if value, ok := Decode(text); ok {
			if _, typed := thisRef.values[id]; typed {
				thisRef.exact[id] = value
			}
		}
	}
	thisRef.solved = ""
	if answer, ok := Decode(saved.Answer); ok && saved.Solved != "" {
		for _, field := range financialTVMFields {
			if field.id == saved.Solved {
				thisRef.solved, thisRef.answer, thisRef.approximate = saved.Solved, answer, saved.Approximate
			}
		}
	}
}
