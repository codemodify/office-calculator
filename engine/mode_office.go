package engine

import (
	"encoding/json"
	"strings"

	"github.com/codemodify/office-calculator/calcapi"
)

// Office is a desk calculator's adding machine (docs/modes-research.md):
// + and − add the number typed to a running total and count it, ◇ shows
// the subtotal, * ends the total onto the tape and into GT; × and ÷ are
// worked out with =; and the office keys: TAX±, COST/SELL/MARGIN (any two
// give the third), MU, Δ%, AVG, # (a number onto the tape, not added).
// Every step goes onto the tape with its mark, as a printing calculator
// prints it.
type Office struct {
	core *Core

	entry      string  // the number being typed, as typed ("-12.5")
	entryValue *Number // a number put in (a result, the memory): the entry until a key types over it
	fresh      bool    // the next digit starts a new entry
	shown      Number  // what the display shows when no entry is typed
	finished   bool    // shown is a result

	total    Number // the running total
	items    int    // the numbers added to it
	lastSign int    // +1 or −1: the last of + and −; 0 before either

	pending string // "*", "/" or "delta": the operation waiting for its right side
	left    Number

	cost, sell, margin *Number // the registers: any two give the third
	err                error
}

func newOffice(core *Core) Tab {
	return &Office{core: core, total: Int(0), shown: Int(0)}
}

// Info is the tab's.
func (thisRef *Office) Info() calcapi.Mode {
	return calcapi.Mode{
		ID: calcapi.ModeOffice, Title: "Office", Input: calcapi.InputAdding,
		Summary: "A desk calculator: a running total with its item count, the tape, GT, tax, cost, sell and margin",
		Keypad:  officeKeypad(),
	}
}

func officeKeypad() calcapi.Keypad {
	key := func(id, label, title, kind string, keys ...string) calcapi.Key {
		return calcapi.Key{ID: id, Label: label, Title: title, Kind: kind, Keys: keys}
	}
	digit := func(d string) calcapi.Key { return key(d, d, d, calcapi.KindDigit, d) }
	return calcapi.Keypad{Columns: 6, Rows: [][]calcapi.Key{
		{
			key(calcapi.KeyCost, "COST", "Cost: store the number as the cost (two of cost, sell and margin give the third)", calcapi.KindFunction),
			key(calcapi.KeySell, "SELL", "Sell: store the number as the selling price", calcapi.KindFunction),
			key(calcapi.KeyMargin, "MARGIN", "Margin: store the number as the margin in percent of the selling price", calcapi.KindFunction),
			key(calcapi.KeyMarkUp, "MU", "Mark-up: cost ÷ margin MU is the selling price; cost × rate MU adds the rate", calcapi.KindFunction),
			key(calcapi.KeyDelta, "Δ%", "Change: a Δ% b = is how much b differs from a, in percent", calcapi.KindFunction),
			key(calcapi.KeyPlaces, "DEC", "Decimal places: F (as many as needed), 0, 1, 2, 3, 4, 6", calcapi.KindControl, "d"),
		},
		{
			key(calcapi.KeyMemClear, "MC", "Clear the memory", calcapi.KindMemory, "Ctrl+l"),
			key(calcapi.KeyMemRecall, "MR", "Recall the memory", calcapi.KindMemory, "Ctrl+r"),
			key(calcapi.KeyMemSub, "M−", "Take the number from the memory", calcapi.KindMemory, "Ctrl+q"),
			key(calcapi.KeyMemAdd, "M+", "Add the number to the memory", calcapi.KindMemory, "Ctrl+p"),
			key(calcapi.KeyGrandTotal, "GT", "Grand total: the sum of every total and result on the tape", calcapi.KindMemory, "g"),
			key(calcapi.KeyRounding, "RND", "Rounding: 5/4 (half up), up, down (cut), even", calcapi.KindControl, "r"),
		},
		{
			key(calcapi.KeyClear, "AC", "Clear all: the entry, the running total, the operation", calcapi.KindControl, "Escape"),
			key(calcapi.KeyClearEntry, "CE", "Clear the entry", calcapi.KindControl, "Delete"),
			key(calcapi.KeyBack, "⌫", "Delete the last digit", calcapi.KindControl, "Backspace"),
			key(calcapi.KeyPercent, "%", "Percent: 100 + 10 % adds 10% of the total; 200 × 15 % is 15% of 200", calcapi.KindOperator, "%"),
			key(calcapi.KeyDivide, "÷", "Divide, worked out with =", calcapi.KindOperator, "/"),
			key(calcapi.KeyAverage, "AVG", "Average: the running total over the numbers added", calcapi.KindFunction, "a"),
		},
		{
			digit("7"), digit("8"), digit("9"),
			key(calcapi.KeyNegate, "±", "Change the sign", calcapi.KindFunction, "F9"),
			key(calcapi.KeyMultiply, "×", "Multiply, worked out with =", calcapi.KindOperator, "*", "x"),
			key(calcapi.KeyNonAdd, "#", "Non-add: the number onto the tape, not added (an invoice's, a date)", calcapi.KindFunction, "#"),
		},
		{
			digit("4"), digit("5"), digit("6"),
			key(calcapi.KeyTaxSub, "TAX−", "Take the tax out of a price that holds it", calcapi.KindFunction, "T"),
			key(calcapi.KeySubtract, "−", "Take the number from the running total", calcapi.KindOperator, "-"),
			key(calcapi.KeySubtotal, "◇", "Subtotal: the running total, kept", calcapi.KindEquals, "s"),
		},
		{
			digit("1"), digit("2"), digit("3"),
			key(calcapi.KeyTaxAdd, "TAX+", "Add the tax to a price", calcapi.KindFunction, "t"),
			key(calcapi.KeyAdd, "+", "Add the number to the running total", calcapi.KindOperator, "+"),
			key(calcapi.KeyTotal, "∗", "Total: the running total onto the tape and into GT, then cleared", calcapi.KindEquals, "Ctrl+Enter", "Insert"),
		},
		{
			digit("0"),
			key(calcapi.KeyDoubleZero, "00", "Two zeros", calcapi.KindDigit),
			key(calcapi.KeyTripleZero, "000", "Three zeros", calcapi.KindDigit),
			key(calcapi.KeyPoint, ".", "Decimal point", calcapi.KindDigit, ".", ","),
			key(calcapi.KeySqrt, "√", "Square root of the number", calcapi.KindFunction, "@"),
			key(calcapi.KeyEquals, "=", "Work out × ÷ Δ%", calcapi.KindEquals, "=", "Enter"),
		},
	}}
}

// Press presses a key of the adding machine.
func (thisRef *Office) Press(key string) bool {
	if thisRef.err != nil {
		thisRef.err = nil
		if key == calcapi.KeyBack || key == calcapi.KeyClear || key == calcapi.KeyClearEntry {
			return true
		}
	}
	switch {
	case isDigit(key):
		thisRef.digit(key)
	case key == calcapi.KeyDoubleZero || key == calcapi.KeyTripleZero:
		for range len(key) {
			thisRef.digit("0")
		}
	case key == calcapi.KeyPoint:
		thisRef.point()
	case key == calcapi.KeyBack:
		thisRef.back()
	case key == calcapi.KeyNegate:
		thisRef.negate()
	case key == calcapi.KeyClearEntry:
		thisRef.entry, thisRef.entryValue, thisRef.fresh = "", nil, false
	case key == calcapi.KeyClear:
		*thisRef = Office{core: thisRef.core, total: Int(0), shown: Int(0)}
	case key == calcapi.KeyAdd || key == calcapi.KeySubtract:
		thisRef.add(key == calcapi.KeySubtract)
	case key == calcapi.KeyMultiply || key == calcapi.KeyDivide || key == calcapi.KeyDelta:
		thisRef.operation(key)
	case key == calcapi.KeyEquals:
		thisRef.equals()
	case key == calcapi.KeyPercent:
		thisRef.percent()
	case key == calcapi.KeySubtotal:
		thisRef.core.Record(calcapi.ModeOffice, Line{Mark: "◇", Value: thisRef.total, Items: thisRef.items})
		thisRef.show(thisRef.total, false)
	case key == calcapi.KeyTotal:
		thisRef.core.Record(calcapi.ModeOffice, Line{Mark: "*", Value: thisRef.total, Items: thisRef.items, CountsGT: true})
		total := thisRef.total
		thisRef.total, thisRef.items, thisRef.lastSign = Int(0), 0, 0
		thisRef.show(total, true)
	case key == calcapi.KeyNonAdd:
		if value, ok := thisRef.current(); ok {
			thisRef.core.Record(calcapi.ModeOffice, Line{Mark: "#", Value: value})
			thisRef.entry, thisRef.entryValue, thisRef.fresh = "", nil, true
		}
	case key == calcapi.KeyAverage:
		if thisRef.items > 0 {
			average, _ := Div(thisRef.total, Int(int64(thisRef.items)))
			thisRef.core.Record(calcapi.ModeOffice, Line{Mark: "AVG", Value: average, Items: thisRef.items})
			thisRef.show(average, true)
		}
	case key == calcapi.KeyTaxAdd || key == calcapi.KeyTaxSub:
		thisRef.tax(key == calcapi.KeyTaxSub)
	case key == calcapi.KeyCost || key == calcapi.KeySell || key == calcapi.KeyMargin:
		thisRef.register(key)
	case key == calcapi.KeyMarkUp:
		thisRef.markUp()
	case key == calcapi.KeySqrt:
		if value, ok := thisRef.current(); ok {
			root, err := Sqrt(value)
			if err != nil {
				thisRef.err = err
				return true
			}
			thisRef.show(root, true)
		}
	default:
		return false
	}
	return true
}

// current is the number the next key works on: the entry typed or put in,
// else what is shown.
func (thisRef *Office) current() (Number, bool) {
	if thisRef.entryValue != nil {
		return *thisRef.entryValue, true
	}
	if thisRef.entry != "" {
		text := strings.TrimSuffix(thisRef.entry, ".")
		if strings.Trim(text, "-") == "" {
			return Number{}, false
		}
		return ParseNumber(text)
	}
	return thisRef.shown, true
}

// show shows a value that is no entry: a total, a result.
func (thisRef *Office) show(value Number, finished bool) {
	thisRef.shown, thisRef.finished = value, finished
	thisRef.entry, thisRef.entryValue, thisRef.fresh = "", nil, true
}

func (thisRef *Office) digit(d string) {
	if thisRef.entryValue != nil || thisRef.fresh {
		thisRef.entry, thisRef.entryValue, thisRef.fresh, thisRef.finished = "", nil, false, false
	}
	if len(strings.Trim(thisRef.entry, "-.")) >= maxNumberDigits {
		return
	}
	switch thisRef.entry {
	case "0":
		thisRef.entry = d
	case "-0":
		thisRef.entry = "-" + d
	default:
		thisRef.entry += d
	}
}

func (thisRef *Office) point() {
	if thisRef.entryValue != nil || thisRef.fresh {
		thisRef.entry, thisRef.entryValue, thisRef.fresh, thisRef.finished = "", nil, false, false
	}
	if !strings.Contains(thisRef.entry, ".") {
		if strings.Trim(thisRef.entry, "-") == "" {
			thisRef.entry += "0"
		}
		thisRef.entry += "."
	}
}

func (thisRef *Office) back() {
	if thisRef.entryValue != nil {
		text := Format(*thisRef.entryValue, calcapi.Auto, false)
		thisRef.entryValue = nil
		if !strings.Contains(text, "e") {
			thisRef.entry = text
		}
	}
	if thisRef.entry != "" {
		thisRef.entry = thisRef.entry[:len(thisRef.entry)-1]
		if thisRef.entry == "-" {
			thisRef.entry = ""
		}
	}
}

func (thisRef *Office) negate() {
	switch {
	case thisRef.entryValue != nil:
		negated := Neg(*thisRef.entryValue)
		thisRef.entryValue = &negated
	case thisRef.entry != "":
		if strings.HasPrefix(thisRef.entry, "-") {
			thisRef.entry = thisRef.entry[1:]
		} else {
			thisRef.entry = "-" + thisRef.entry
		}
	default:
		negated := Neg(thisRef.shown)
		thisRef.entryValue = &negated
	}
}

// add adds the entry to the running total (or takes it away), as an item;
// a × or ÷ waiting is worked out first, its result added.
func (thisRef *Office) add(subtract bool) {
	value, ok := thisRef.current()
	if !ok {
		return
	}
	if thisRef.pending != "" {
		result, err := thisRef.workOut(value)
		if err != nil {
			thisRef.err = err
			return
		}
		value = result
	}
	mark, sign := "+", 1
	var err error
	var total Number
	if subtract {
		mark, sign = "−", -1
		total, err = Sub(thisRef.total, value)
	} else {
		total, err = Add(thisRef.total, value)
	}
	if err != nil {
		thisRef.err = err
		return
	}
	thisRef.core.Record(calcapi.ModeOffice, Line{Mark: mark, Value: value})
	thisRef.total, thisRef.items, thisRef.lastSign = total, thisRef.items+1, sign
	thisRef.show(total, false)
}

// operation waits for the right side of × ÷ Δ%.
func (thisRef *Office) operation(key string) {
	value, ok := thisRef.current()
	if !ok {
		return
	}
	if thisRef.pending != "" && !thisRef.fresh { // 2 × 3 × chains: 6 ×
		result, err := thisRef.workOut(value)
		if err != nil {
			thisRef.err = err
			return
		}
		value = result
	}
	thisRef.pending, thisRef.left = key, value
	thisRef.core.Record(calcapi.ModeOffice, Line{Mark: operationMark[key], Value: value})
	thisRef.show(value, false)
}

var operationMark = map[string]string{calcapi.KeyMultiply: "×", calcapi.KeyDivide: "÷", calcapi.KeyDelta: "Δ%"}

// workOut works out the operation waiting with its right side, onto the
// tape: the right side, then nothing waits.
func (thisRef *Office) workOut(right Number) (Number, error) {
	var result Number
	var err error
	switch thisRef.pending {
	case calcapi.KeyMultiply:
		result, err = Mul(thisRef.left, right)
	case calcapi.KeyDivide:
		result, err = Div(thisRef.left, right)
	case calcapi.KeyDelta:
		var change Number
		if change, err = Sub(right, thisRef.left); err == nil {
			if result, err = Div(change, thisRef.left); err == nil {
				result, err = Mul(result, Int(100))
			}
		}
	}
	if err != nil {
		return Number{}, err
	}
	thisRef.core.Record(calcapi.ModeOffice, Line{Mark: "=", Value: right})
	thisRef.pending = ""
	return result, nil
}

func (thisRef *Office) equals() {
	if thisRef.pending == "" {
		return
	}
	value, ok := thisRef.current()
	if !ok {
		return
	}
	delta := thisRef.pending == calcapi.KeyDelta
	result, err := thisRef.workOut(value)
	if err != nil {
		thisRef.err = err
		return
	}
	mark := ""
	if delta {
		mark = "%"
	}
	thisRef.core.Record(calcapi.ModeOffice, Line{Mark: mark, Value: result, CountsGT: !delta})
	thisRef.show(result, true)
}

// percent: after × the share of the left side (200 × 15 % is 30), after ÷
// what the left side is of the right in percent (30 ÷ 200 % is 15); after
// + or − the share of the running total added or taken (100 + 10 % is
// 110); else the number over 100.
func (thisRef *Office) percent() {
	value, ok := thisRef.current()
	if !ok {
		return
	}
	switch {
	case thisRef.pending == calcapi.KeyMultiply || thisRef.pending == calcapi.KeyDivide:
		left := thisRef.left
		var result Number
		var err error
		if thisRef.pending == calcapi.KeyMultiply {
			result, err = Mul(left, Percent(value))
		} else if result, err = Div(left, value); err == nil {
			result, err = Mul(result, Int(100))
		}
		if err != nil {
			thisRef.err = err
			return
		}
		thisRef.pending = ""
		thisRef.core.Record(calcapi.ModeOffice, Line{Mark: "%", Value: value})
		thisRef.core.Record(calcapi.ModeOffice, Line{Value: result, CountsGT: true})
		thisRef.show(result, true)
	case thisRef.lastSign != 0 && thisRef.entry != "" || thisRef.lastSign != 0 && thisRef.entryValue != nil:
		share, err := Mul(thisRef.total, Percent(value))
		if err != nil {
			thisRef.err = err
			return
		}
		mark := "+"
		if thisRef.lastSign < 0 {
			share, mark = Neg(share), "−"
		}
		total, err := Add(thisRef.total, share)
		if err != nil {
			thisRef.err = err
			return
		}
		thisRef.core.Record(calcapi.ModeOffice, Line{Mark: "%", Value: value})
		thisRef.core.Record(calcapi.ModeOffice, Line{Mark: mark, Value: share})
		thisRef.total, thisRef.items = total, thisRef.items+1
		thisRef.show(total, false)
	default:
		percent := Percent(value)
		thisRef.entry, thisRef.entryValue, thisRef.fresh = "", &percent, false
	}
}

// tax adds the tax rate to the number (TAX+), or takes it out of a price
// that holds it (TAX−), onto the tape.
func (thisRef *Office) tax(out bool) {
	value, ok := thisRef.current()
	if !ok {
		return
	}
	factor, _ := Add(Int(1), Percent(thisRef.core.TaxRate()))
	var result Number
	var err error
	mark := "T+"
	if out {
		mark = "T−"
		result, err = Div(value, factor)
	} else {
		result, err = Mul(value, factor)
	}
	if err != nil {
		thisRef.err = err
		return
	}
	thisRef.core.Record(calcapi.ModeOffice, Line{Value: value})
	thisRef.core.Record(calcapi.ModeOffice, Line{Mark: mark, Value: result, CountsGT: true})
	thisRef.show(result, true)
}

// register stores the number as the cost, the selling price or the
// margin; once two are stored the third is worked out, shown and put onto
// the tape, and the registers are cleared.
func (thisRef *Office) register(key string) {
	value, ok := thisRef.current()
	if !ok {
		return
	}
	stored := value
	marks := map[string]string{calcapi.KeyCost: "C", calcapi.KeySell: "S", calcapi.KeyMargin: "M"}
	switch key {
	case calcapi.KeyCost:
		thisRef.cost = &stored
	case calcapi.KeySell:
		thisRef.sell = &stored
	case calcapi.KeyMargin:
		thisRef.margin = &stored
	}
	thisRef.core.Record(calcapi.ModeOffice, Line{Mark: marks[key], Value: value})
	set := 0
	for _, register := range []*Number{thisRef.cost, thisRef.sell, thisRef.margin} {
		if register != nil {
			set++
		}
	}
	if set < 2 {
		thisRef.show(value, false)
		return
	}
	var result Number
	var mark string
	var err error
	switch {
	case thisRef.sell == nil: // sell = cost ÷ (1 − margin)
		mark = "S"
		share, _ := Sub(Int(1), Percent(*thisRef.margin))
		result, err = Div(*thisRef.cost, share)
	case thisRef.cost == nil: // cost = sell × (1 − margin)
		mark = "C"
		share, _ := Sub(Int(1), Percent(*thisRef.margin))
		result, err = Mul(*thisRef.sell, share)
	default: // margin = (sell − cost) ÷ sell, in percent
		mark = "M"
		profit, _ := Sub(*thisRef.sell, *thisRef.cost)
		if result, err = Div(profit, *thisRef.sell); err == nil {
			result, err = Mul(result, Int(100))
		}
	}
	thisRef.cost, thisRef.sell, thisRef.margin = nil, nil, nil
	if err != nil {
		thisRef.err = err
		return
	}
	thisRef.core.Record(calcapi.ModeOffice, Line{Mark: mark, Value: result})
	thisRef.show(result, true)
}

// markUp is Casio's MU: cost ÷ margin MU is the selling price at that
// margin of it (100 ÷ 20 MU is 125); price × rate MU adds the rate to it
// (100 × 20 MU is 120).
func (thisRef *Office) markUp() {
	value, ok := thisRef.current()
	if !ok || thisRef.pending != calcapi.KeyMultiply && thisRef.pending != calcapi.KeyDivide {
		return
	}
	var result Number
	var err error
	if thisRef.pending == calcapi.KeyDivide {
		share, _ := Sub(Int(1), Percent(value))
		result, err = Div(thisRef.left, share)
	} else {
		factor, _ := Add(Int(1), Percent(value))
		result, err = Mul(thisRef.left, factor)
	}
	if err != nil {
		thisRef.err = err
		return
	}
	thisRef.pending = ""
	thisRef.core.Record(calcapi.ModeOffice, Line{Mark: "MU", Value: value})
	thisRef.core.Record(calcapi.ModeOffice, Line{Value: result, CountsGT: true})
	thisRef.show(result, true)
}

// Type types digits, a point and the operators, as pasted: "12+30+7.5" adds
// three items; a line's end is =.
func (thisRef *Office) Type(text string) bool {
	for _, r := range text {
		switch {
		case r >= '0' && r <= '9':
			thisRef.Press(string(r))
		case r == '.':
			thisRef.Press(calcapi.KeyPoint)
		case r == ' ' || r == ',' || r == '_' || r == '\t':
		case r == '\n' || r == '\r':
			// a column of numbers pasted: each line is an item added
			if thisRef.entry != "" {
				thisRef.Press(calcapi.KeyAdd)
			}
		case symbols[r] == "+" || symbols[r] == "-" || symbols[r] == "*" || symbols[r] == "/":
			thisRef.Press(symbols[r])
		case r == '=':
			thisRef.Press(calcapi.KeyEquals)
		case r == '%':
			thisRef.Press(calcapi.KeyPercent)
		default:
			return false
		}
	}
	return true
}

// SetField and Act: Office has no form.
func (thisRef *Office) SetField(string, string) error { return errNoPanel }
func (thisRef *Office) Act(string, int) error         { return errNoPanel }

// Fill fills in what the tab shows.
func (thisRef *Office) Fill(state *calcapi.State) {
	core := thisRef.core
	switch {
	case thisRef.entryValue != nil:
		state.Display = core.Format(*thisRef.entryValue)
		state.Approximate = core.Rounded(*thisRef.entryValue)
	case thisRef.entry != "":
		state.Display = Shown(groupTyped(thisRef.entry, core.settings.Grouping))
	default:
		state.Display = core.Format(thisRef.shown)
		state.Approximate = core.Rounded(thisRef.shown)
		state.Evaluated = thisRef.finished
	}
	if thisRef.pending != "" {
		state.Expression = core.Format(thisRef.left) + " " + operationMark[thisRef.pending]
	}
	if thisRef.err != nil {
		state.Error = thisRef.err.Error()
	}
	state.Readouts = append(state.Readouts,
		calcapi.Readout{Label: "Total", Value: core.Format(thisRef.total)},
		calcapi.Readout{Label: "Items", Value: itoa(thisRef.items)})
	for _, register := range []struct {
		label string
		value *Number
		mark  string
	}{{"Cost", thisRef.cost, "C"}, {"Sell", thisRef.sell, "S"}, {"Margin %", thisRef.margin, "M"}} {
		if register.value != nil {
			state.Readouts = append(state.Readouts, calcapi.Readout{Label: register.label, Value: core.Format(*register.value)})
			state.Indicators = append(state.Indicators, register.mark)
		}
	}
	state.Indicators = append(state.Indicators, "TAX "+core.settings.TaxRate+"%")
}

// groupTyped groups a number as typed ("12345.5") in thousands, its
// decimals as typed.
func groupTyped(text string, grouping bool) string {
	if !grouping {
		return text
	}
	whole, fraction, point := strings.Cut(text, ".")
	if strings.Trim(whole, "-") != "" {
		whole = group(whole)
	}
	if point {
		return whole + "." + fraction
	}
	return whole
}

func itoa(n int) string {
	if n < 0 {
		return "-" + itoa(-n)
	}
	if n < 10 {
		return string(rune('0' + n))
	}
	return itoa(n/10) + string(rune('0'+n%10))
}

// Value is what is shown; finished after =, a total, a tax, a margin.
func (thisRef *Office) Value() (Number, bool, bool) {
	value, ok := thisRef.current()
	return value, thisRef.finished && thisRef.entry == "" && thisRef.entryValue == nil, ok
}

// Take puts a number in as the entry.
func (thisRef *Office) Take(value Number) {
	thisRef.err = nil
	thisRef.entry, thisRef.entryValue, thisRef.fresh, thisRef.finished = "", &value, false, false
}

// officeSaved is what Office keeps between runs: the running total and its
// items (a desk calculator loses them when it is turned off; this one does
// not).
type officeSaved struct {
	Total string `json:"total"`
	Items int    `json:"items"`
	Sign  int    `json:"sign,omitempty"`
}

func (thisRef *Office) Save() json.RawMessage {
	data, _ := json.Marshal(officeSaved{Total: Encode(thisRef.total), Items: thisRef.items, Sign: thisRef.lastSign})
	return data
}

func (thisRef *Office) Restore(data json.RawMessage) {
	var saved officeSaved
	if len(data) == 0 || json.Unmarshal(data, &saved) != nil {
		return
	}
	if total, ok := Decode(saved.Total); ok {
		thisRef.total, thisRef.items, thisRef.lastSign = total, saved.Items, saved.Sign
		thisRef.shown = total
	}
}
