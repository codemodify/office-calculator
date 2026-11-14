package engine

import (
	"encoding/json"
	"errors"
	"math/big"
	"strings"
	"unicode/utf8"

	"github.com/codemodify/office-calculator/calcapi"
)

// maxNumberDigits is the longest number a key types.
const maxNumberDigits = 32

// Expression is a tab that takes expressions, as a phone's or the
// desktops' calculators do, worked out live as they are typed: Simple,
// Science and Math, each with a keypad of its own (and Math with its
// fractions and solvers).
type Expression struct {
	core      *Core
	info      calcapi.Mode
	tokens    []token
	evaluated bool   // the tokens are the result of "="
	worked    string // after "=": the expression that was worked out
	err       error
	// fill adds what the tab shows beyond the expression and its value
	// (Math's readouts, Science's angles); nil for none.
	fill func(state *calcapi.State, value Number, ok bool)
	// show writes the display's value; nil for the core's Format.
	show func(value Number) string
	// panel is the tab's form (Math's solvers); nil for none.
	panel formTab
	// keys takes the tab's own keys first (Math's fraction key); nil for
	// none.
	keys func(key string) bool
	// memo is the snapshot of what keys and fill keep of their own (Math's
	// fraction view); nil for none.
	memo func() func()
}

// formTab is a form of a tab: its fields and actions, what it shows.
type formTab interface {
	SetField(id, value string) error
	Act(id string, index int) error
	Panel() *calcapi.Panel
	Save() json.RawMessage
	Restore(data json.RawMessage)
	snapshot() func()
}

// token is a piece of what is typed.
type token struct {
	kind  tokenKind
	text  string  // a number as typed ("12.5", "-3"), an operator's or a name's ASCII form
	value *Number // a number that was not typed: a result, the memory, a tape line
}

type tokenKind int

const (
	tokenNumber tokenKind = iota
	tokenOperator
	tokenOpen
	tokenFunction // a function and its opening parenthesis: "√(", "sin("
	tokenClose
	tokenPostfix
	tokenConstant
)

func newExpression(core *Core, info calcapi.Mode) *Expression {
	info.Input = calcapi.InputExpression
	return &Expression{core: core, info: info}
}

// Info is the tab's.
func (thisRef *Expression) Info() calcapi.Mode { return thisRef.info }

// Press presses a key, by its ID (calcapi.Key*, or a digit). A key that
// does nothing where it is pressed (")" with nothing open) is ignored; one
// that is not the tab's (the memory's) is the Calculator's, false.
func (thisRef *Expression) Press(key string) bool {
	if thisRef.keys != nil && thisRef.keys(key) {
		return true
	}
	if !expressionKeys[key] && !isDigit(key) {
		return false
	}
	if thisRef.err != nil && key != calcapi.KeyBack {
		thisRef.err = nil
		if key == calcapi.KeyClear || key == calcapi.KeyClearEntry {
			return true
		}
	} else if thisRef.err != nil {
		thisRef.err = nil
		return true
	}
	switch key {
	case "0", "1", "2", "3", "4", "5", "6", "7", "8", "9":
		thisRef.digit(key)
	case calcapi.KeyDoubleZero, calcapi.KeyTripleZero:
		for range len(key) {
			thisRef.digit("0")
		}
	case calcapi.KeyPoint:
		thisRef.point()
	case calcapi.KeyAdd, calcapi.KeySubtract, calcapi.KeyMultiply, calcapi.KeyDivide, calcapi.KeyPower:
		thisRef.operator(key)
	case calcapi.KeyPercent, calcapi.KeyFactorial:
		thisRef.postfix(key)
	case calcapi.KeySquare:
		thisRef.postfix("²")
	case calcapi.KeyOpen:
		thisRef.operand(token{kind: tokenOpen})
	case calcapi.KeyClose:
		thisRef.close()
	case calcapi.KeySqrt, calcapi.KeySin, calcapi.KeyCos, calcapi.KeyTan, calcapi.KeyAsin, calcapi.KeyAcos, calcapi.KeyAtan,
		calcapi.KeySinh, calcapi.KeyCosh, calcapi.KeyTanh, calcapi.KeyLn, calcapi.KeyLog, calcapi.KeyExp, calcapi.KeyTenX,
		calcapi.KeyCbrt, calcapi.KeyAbs, calcapi.KeyFloor, calcapi.KeyCeil, calcapi.KeyRound:
		thisRef.operand(token{kind: tokenFunction, text: key})
	case calcapi.KeyCube:
		thisRef.postfix("³")
	case calcapi.KeyE:
		thisRef.operand(token{kind: tokenConstant, text: "e"})
	case calcapi.KeyTimes:
		if thisRef.ends() {
			thisRef.operator(calcapi.KeyMultiply)
			thisRef.tokens = append(thisRef.tokens, token{kind: tokenNumber, text: "10"}, token{kind: tokenOperator, text: "^"})
		}
	case calcapi.KeyGCD, calcapi.KeyLCM, calcapi.KeyMod, calcapi.KeyNCR, calcapi.KeyNPR:
		thisRef.operator(key)
	case calcapi.KeyInverse:
		thisRef.inverse()
	case calcapi.KeyPi:
		thisRef.operand(token{kind: tokenConstant, text: "pi"})
	case calcapi.KeyNegate:
		thisRef.negate()
	case calcapi.KeyEquals:
		thisRef.equals()
	case calcapi.KeyBack:
		thisRef.back()
	case calcapi.KeyClear:
		thisRef.tokens, thisRef.evaluated, thisRef.worked = nil, false, ""
	case calcapi.KeyClearEntry:
		thisRef.clearEntry()
	case calcapi.KeyTaxAdd, calcapi.KeyTaxSub:
		thisRef.tax(key == calcapi.KeyTaxSub)
	}
	return true
}

// expressionKeys are the keys an expression tab takes, the digits aside.
var expressionKeys = map[string]bool{}

func init() {
	for _, key := range []string{
		calcapi.KeyDoubleZero, calcapi.KeyTripleZero, calcapi.KeyPoint, calcapi.KeyAdd, calcapi.KeySubtract, calcapi.KeyMultiply,
		calcapi.KeyDivide, calcapi.KeyPower, calcapi.KeyPercent, calcapi.KeyFactorial, calcapi.KeySquare, calcapi.KeyCube,
		calcapi.KeyOpen, calcapi.KeyClose, calcapi.KeySqrt, calcapi.KeySin, calcapi.KeyCos, calcapi.KeyTan, calcapi.KeyAsin,
		calcapi.KeyAcos, calcapi.KeyAtan, calcapi.KeySinh, calcapi.KeyCosh, calcapi.KeyTanh, calcapi.KeyLn, calcapi.KeyLog,
		calcapi.KeyExp, calcapi.KeyTenX, calcapi.KeyCbrt, calcapi.KeyAbs, calcapi.KeyFloor, calcapi.KeyCeil, calcapi.KeyRound,
		calcapi.KeyE, calcapi.KeyTimes, calcapi.KeyGCD, calcapi.KeyLCM, calcapi.KeyMod, calcapi.KeyNCR, calcapi.KeyNPR,
		calcapi.KeyInverse, calcapi.KeyPi, calcapi.KeyNegate, calcapi.KeyEquals, calcapi.KeyBack, calcapi.KeyClear,
		calcapi.KeyClearEntry, calcapi.KeyTaxAdd, calcapi.KeyTaxSub,
	} {
		expressionKeys[key] = true
	}
}

func isDigit(key string) bool { return len(key) == 1 && key[0] >= '0' && key[0] <= '9' }

// Type presses the keys text stands for, as pasted or typed in a line:
// digits, a point, the operators (as shown or in ASCII), parentheses, % ² !
// ^ √ π, the functions by name, "=" or a line's end. Spaces and thousands
// separators are skipped; anything else ends it, false.
func (thisRef *Expression) Type(text string) bool {
	for index := 0; index < len(text); {
		r, size := utf8.DecodeRuneInString(text[index:])
		if name := nameAt(text[index:]); name != "" {
			thisRef.Press(name)
			index += len(name)
			if index < len(text) && text[index] == '(' && functions[name] {
				index++ // the function's parenthesis is its own
			}
			continue
		}
		index += size
		switch {
		case r >= '0' && r <= '9':
			thisRef.Press(string(r))
		case r == ' ' || r == '\t' || r == ',' || r == '_':
		case r == '\n' || r == '\r' || r == '=':
			thisRef.Press(calcapi.KeyEquals)
		case symbols[r] != "":
			thisRef.Press(symbols[r])
		case r == '.' || r == '(' || r == ')' || r == '%' || r == '!':
			thisRef.Press(string(r))
		case r == '²':
			thisRef.Press(calcapi.KeySquare)
		case r == '√':
			thisRef.Press(calcapi.KeySqrt)
		case r == 'π':
			thisRef.Press(calcapi.KeyPi)
		default:
			return false
		}
	}
	return true
}

// typedNames are the names Type reads, the longest first where one starts
// another (sinh before sin).
var typedNames = []string{
	calcapi.KeySqrt, calcapi.KeySinh, calcapi.KeyCosh, calcapi.KeyTanh, calcapi.KeyAsin, calcapi.KeyAcos, calcapi.KeyAtan,
	calcapi.KeySin, calcapi.KeyCos, calcapi.KeyTan, calcapi.KeyLn, calcapi.KeyLog, calcapi.KeyExp, calcapi.KeyCbrt,
	calcapi.KeyAbs, calcapi.KeyFloor, calcapi.KeyCeil, calcapi.KeyRound, calcapi.KeyPi,
	calcapi.KeyMod, calcapi.KeyGCD, calcapi.KeyLCM, calcapi.KeyNCR, calcapi.KeyNPR,
}

func nameAt(text string) string {
	for _, name := range typedNames {
		if len(text) >= len(name) && strings.EqualFold(text[:len(name)], name) {
			return name
		}
	}
	return ""
}

func (thisRef *Expression) last() *token {
	if len(thisRef.tokens) == 0 {
		return nil
	}
	return &thisRef.tokens[len(thisRef.tokens)-1]
}

// ends says whether what is typed ends in a value, after which an operand
// multiplies (2π) and an operator or a postfix may come.
func (thisRef *Expression) ends() bool {
	last := thisRef.last()
	if last == nil {
		return false
	}
	switch last.kind {
	case tokenNumber:
		return last.value != nil || strings.Trim(last.text, "-.") != ""
	case tokenClose, tokenPostfix, tokenConstant:
		return true
	}
	return false
}

// fresh starts anew after "=" for a key that starts a number.
func (thisRef *Expression) fresh() {
	if thisRef.evaluated {
		thisRef.tokens, thisRef.evaluated, thisRef.worked = nil, false, ""
	}
}

// continued goes on from a result after "=" for a key that takes it.
func (thisRef *Expression) continued() {
	thisRef.evaluated, thisRef.worked = false, ""
}

func (thisRef *Expression) digit(digit string) {
	thisRef.fresh()
	last := thisRef.last()
	switch {
	case last != nil && last.kind == tokenNumber && last.value == nil:
		if len(strings.Trim(last.text, "-.")) >= maxNumberDigits {
			return
		}
		switch last.text {
		case "0":
			last.text = digit
		case "-0":
			last.text = "-" + digit
		default:
			last.text += digit
		}
	case last != nil && last.kind == tokenNumber:
		last.value, last.text = nil, digit // a recalled number is replaced by what is typed
	default:
		thisRef.implicitTimes()
		thisRef.tokens = append(thisRef.tokens, token{kind: tokenNumber, text: digit})
	}
}

func (thisRef *Expression) point() {
	thisRef.fresh()
	last := thisRef.last()
	switch {
	case last != nil && last.kind == tokenNumber && last.value == nil:
		if !strings.Contains(last.text, ".") {
			if strings.Trim(last.text, "-") == "" {
				last.text += "0"
			}
			last.text += "."
		}
	case last != nil && last.kind == tokenNumber:
		last.value, last.text = nil, "0."
	default:
		thisRef.implicitTimes()
		thisRef.tokens = append(thisRef.tokens, token{kind: tokenNumber, text: "0."})
	}
}

// implicitTimes puts × between a value and an operand typed after it.
func (thisRef *Expression) implicitTimes() {
	if thisRef.ends() {
		thisRef.tokens = append(thisRef.tokens, token{kind: tokenOperator, text: "*"})
	}
}

func (thisRef *Expression) operator(op string) {
	thisRef.continued()
	last := thisRef.last()
	switch {
	case last == nil:
		if op == calcapi.KeySubtract {
			thisRef.tokens = append(thisRef.tokens, token{kind: tokenNumber, text: "-"})
			return
		}
		thisRef.tokens = append(thisRef.tokens, token{kind: tokenNumber, text: "0"})
	case last.kind == tokenOperator:
		if op == calcapi.KeySubtract && last.text != "+" && last.text != "-" {
			thisRef.tokens = append(thisRef.tokens, token{kind: tokenNumber, text: "-"}) // 3 × −
			return
		}
		last.text = op
		return
	case last.kind == tokenOpen || last.kind == tokenFunction:
		if op == calcapi.KeySubtract {
			thisRef.tokens = append(thisRef.tokens, token{kind: tokenNumber, text: "-"})
		}
		return
	case !thisRef.ends():
		// a minus with no digits after it yet: an operator replaces the
		// operator before it
		thisRef.tokens = thisRef.tokens[:len(thisRef.tokens)-1]
		if previous := thisRef.last(); previous != nil && previous.kind == tokenOperator {
			previous.text = op
		}
		return
	}
	thisRef.tokens = append(thisRef.tokens, token{kind: tokenOperator, text: op})
}

func (thisRef *Expression) postfix(op string) {
	thisRef.continued()
	if thisRef.ends() {
		thisRef.tokens = append(thisRef.tokens, token{kind: tokenPostfix, text: op})
	}
}

// operand types the start of an operand: "(", a function, a constant.
func (thisRef *Expression) operand(next token) {
	thisRef.fresh()
	if last := thisRef.last(); last != nil && last.kind == tokenNumber && !thisRef.ends() {
		// "−" then "(" or "π": the minus applies to it
		last.text = ""
		thisRef.tokens[len(thisRef.tokens)-1] = token{kind: tokenOperator, text: "-"}
		if len(thisRef.tokens) == 1 {
			thisRef.tokens = append([]token{{kind: tokenNumber, text: "0"}}, thisRef.tokens...)
		}
	}
	thisRef.implicitTimes()
	thisRef.tokens = append(thisRef.tokens, next)
}

func (thisRef *Expression) close() {
	if thisRef.evaluated || thisRef.open() == 0 || !thisRef.ends() {
		return
	}
	thisRef.tokens = append(thisRef.tokens, token{kind: tokenClose})
}

// open is how many parentheses are open.
func (thisRef *Expression) open() int {
	depth := 0
	for _, t := range thisRef.tokens {
		switch t.kind {
		case tokenOpen, tokenFunction:
			depth++
		case tokenClose:
			depth--
		}
	}
	return depth
}

// inverse is 1/x of the value typed last: the whole result after "=".
func (thisRef *Expression) inverse() {
	if thisRef.evaluated || len(thisRef.tokens) == 1 && thisRef.ends() {
		value, err := thisRef.value(false)
		if err != nil {
			thisRef.err = err
			return
		}
		inverse, err := Div(Int(1), value)
		if err != nil {
			thisRef.err = err
			return
		}
		thisRef.continued()
		thisRef.tokens = []token{{kind: tokenNumber, value: &inverse}}
		return
	}
	if thisRef.ends() {
		thisRef.tokens = append(thisRef.tokens, token{kind: tokenOperator, text: "^"}, token{kind: tokenNumber, text: "-1"})
	}
}

// negate changes the sign of the number typed last; after "=", of the
// result.
func (thisRef *Expression) negate() {
	thisRef.continued()
	last := thisRef.last()
	switch {
	case last != nil && last.kind == tokenNumber && last.value != nil:
		negated := Neg(*last.value)
		last.value = &negated
	case last != nil && last.kind == tokenNumber:
		if strings.HasPrefix(last.text, "-") {
			last.text = last.text[1:]
			if last.text == "" {
				thisRef.tokens = thisRef.tokens[:len(thisRef.tokens)-1]
			}
		} else {
			last.text = "-" + last.text
		}
	case last == nil || last.kind == tokenOperator || last.kind == tokenOpen || last.kind == tokenFunction:
		thisRef.tokens = append(thisRef.tokens, token{kind: tokenNumber, text: "-"})
	}
}

func (thisRef *Expression) back() {
	if thisRef.evaluated {
		thisRef.continued()
	}
	last := thisRef.last()
	if last == nil {
		return
	}
	if last.kind == tokenNumber {
		if last.value != nil {
			last.text = Format(*last.value, calcapi.Auto, false)
			last.value = nil
			if strings.Contains(last.text, "e") {
				thisRef.tokens = thisRef.tokens[:len(thisRef.tokens)-1]
				return
			}
		}
		_, size := utf8.DecodeLastRuneInString(last.text)
		last.text = last.text[:len(last.text)-size]
		if last.text != "" && last.text != "-" {
			return
		}
	}
	thisRef.tokens = thisRef.tokens[:len(thisRef.tokens)-1]
}

// clearEntry takes back the number being typed, or everything after "=".
func (thisRef *Expression) clearEntry() {
	if thisRef.evaluated {
		thisRef.Press(calcapi.KeyClear)
		return
	}
	if last := thisRef.last(); last != nil && last.kind == tokenNumber {
		thisRef.tokens = thisRef.tokens[:len(thisRef.tokens)-1]
	}
}

// number puts a value into what is typed as an operand: in place of the
// number being typed, else after an operator, else anew.
func (thisRef *Expression) number(value Number) {
	thisRef.fresh()
	if last := thisRef.last(); last != nil && last.kind == tokenNumber {
		if strings.HasPrefix(last.text, "-") && last.value == nil {
			value = Neg(value)
		}
		*last = token{kind: tokenNumber, value: &value}
		return
	}
	thisRef.implicitTimes()
	thisRef.tokens = append(thisRef.tokens, token{kind: tokenNumber, value: &value})
}

// tax adds the tax rate to the value (TAX+), or takes it out of a value
// that holds it (TAX−), as "=" does, onto the tape.
func (thisRef *Expression) tax(out bool) {
	value, err := thisRef.value(false)
	if err != nil {
		thisRef.err = err
		return
	}
	rate := thisRef.core.TaxRate()
	factor, _ := Add(Int(1), Percent(rate))
	var result Number
	label := thisRef.shown() + " + tax " + Shown(Format(rate, calcapi.Auto, false)) + "%"
	if out {
		result, err = Div(value, factor)
		label = thisRef.shown() + " − tax " + Shown(Format(rate, calcapi.Auto, false)) + "%"
	} else {
		result, err = Mul(value, factor)
	}
	if err != nil {
		thisRef.err = err
		return
	}
	thisRef.result(label, result)
}

func (thisRef *Expression) equals() {
	if len(thisRef.tokens) == 0 || thisRef.evaluated {
		return
	}
	value, err := thisRef.value(false)
	if err != nil {
		thisRef.err = err
		return
	}
	for range thisRef.open() {
		thisRef.tokens = append(thisRef.tokens, token{kind: tokenClose}) // as it was worked out
	}
	thisRef.result(thisRef.shown(), value)
}

// result ends a calculation: onto the tape and into the grand total, and
// the result is what is typed, for the next one to go on from.
func (thisRef *Expression) result(expression string, value Number) {
	thisRef.core.Record(thisRef.info.ID, Line{Expression: expression, Value: value, CountsGT: true})
	thisRef.tokens = []token{{kind: tokenNumber, value: &value}}
	thisRef.evaluated, thisRef.worked = true, expression
}

// value works out what is typed; lenient for the live preview and the
// memory keys, which take an expression as far as it goes.
func (thisRef *Expression) value(lenient bool) (Number, error) {
	var lexemes []lexeme
	for _, t := range thisRef.tokens {
		switch t.kind {
		case tokenNumber:
			if t.value != nil {
				lexemes = append(lexemes, lexeme{kind: lexNumber, value: *t.value})
				continue
			}
			text := strings.TrimSuffix(t.text, ".")
			if strings.Trim(text, "-") == "" {
				if lenient {
					continue
				}
				return Number{}, ErrSyntax
			}
			n, ok := ParseNumber(text)
			if !ok {
				return Number{}, ErrSyntax
			}
			lexemes = append(lexemes, lexeme{kind: lexNumber, value: n})
		case tokenOperator:
			lexemes = append(lexemes, lexeme{kind: lexOperator, text: t.text})
		case tokenOpen:
			lexemes = append(lexemes, lexeme{kind: lexOpen})
		case tokenFunction:
			lexemes = append(lexemes, lexeme{kind: lexName, text: t.text}, lexeme{kind: lexOpen})
		case tokenClose:
			lexemes = append(lexemes, lexeme{kind: lexClose})
		case tokenPostfix:
			lexemes = append(lexemes, lexeme{kind: lexPostfix, text: t.text})
		case tokenConstant:
			lexemes = append(lexemes, lexeme{kind: lexName, text: t.text})
		}
	}
	if lenient {
		lexemes = trimEnd(lexemes)
	}
	return evaluate(lexemes, Options{Degrees: thisRef.core.settings.Degrees, Lenient: lenient})
}

// trimEnd drops what is left hanging at the end of an expression being
// typed, until it ends in a value: "2 × (3 +" is worked out as "2 × (3".
func trimEnd(lexemes []lexeme) []lexeme {
	for len(lexemes) > 0 {
		switch last := lexemes[len(lexemes)-1]; {
		case last.kind == lexOperator, last.kind == lexOpen, last.kind == lexName && functions[last.text]:
			lexemes = lexemes[:len(lexemes)-1]
		default:
			return lexemes
		}
	}
	return lexemes
}

// format writes a number with the settings in force.
func (thisRef *Expression) format(n Number) string { return thisRef.core.Format(n) }

// shown is what is typed, as the expression line shows it.
func (thisRef *Expression) shown() string {
	var out strings.Builder
	for _, t := range thisRef.tokens {
		switch t.kind {
		case tokenNumber:
			if t.value != nil {
				text := thisRef.format(*t.value)
				if t.value.Sign() < 0 && out.Len() > 0 {
					text = "(" + text + ")"
				}
				out.WriteString(text)
				continue
			}
			text := t.text
			if thisRef.core.settings.Grouping {
				text = thousands.GroupDigits(text) // 1,234.5 and 12,345e3 as typed
			}
			out.WriteString(Shown(text))
		case tokenOperator:
			out.WriteString(operatorShown[t.text])
		case tokenOpen:
			out.WriteString("(")
		case tokenFunction:
			if shown, ok := functionShown[t.text]; ok {
				out.WriteString(shown)
			} else {
				out.WriteString(t.text + "(")
			}
		case tokenClose:
			out.WriteString(")")
		case tokenPostfix:
			out.WriteString(t.text)
		case tokenConstant:
			out.WriteString(map[string]string{"pi": "π", "e": "e"}[t.text])
		}
	}
	return strings.TrimSpace(out.String())
}

// terminates says whether r is a decimal that ends: its denominator has no
// prime factors but 2 and 5.
func terminates(r *big.Rat) bool {
	d := new(big.Int).Set(r.Denom())
	for _, p := range []int64{2, 5} {
		prime := big.NewInt(p)
		for new(big.Int).Mod(d, prime).Sign() == 0 {
			d.Quo(d, prime)
		}
	}
	return d.Cmp(big.NewInt(1)) == 0
}

// operatorShown and functionShown are how the expression line writes the
// operators and the functions.
var (
	operatorShown = map[string]string{
		"+": " + ", "-": " − ", "*": " × ", "/": " ÷ ", "^": "^",
		"mod": " mod ", "gcd": " gcd ", "lcm": " lcm ", "ncr": " C ", "npr": " P ",
	}
	functionShown = map[string]string{
		calcapi.KeySqrt: "√(", calcapi.KeyCbrt: "∛(", calcapi.KeyTenX: "10^(", calcapi.KeyExp: "e^(",
	}
)

// Fill fills in what the tab shows.
func (thisRef *Expression) Fill(state *calcapi.State) {
	state.Expression = thisRef.shown()
	state.Evaluated = thisRef.evaluated
	if thisRef.evaluated {
		state.Expression = thisRef.worked + " ="
	}
	value, err := thisRef.value(true)
	ok := len(thisRef.tokens) > 0 && err == nil
	if ok {
		state.Display = thisRef.display(value)
		state.Approximate = thisRef.core.Rounded(value)
		if thisRef.show != nil {
			state.Approximate = !value.Exact()
		}
	} else if last := thisRef.last(); last != nil && last.kind == tokenNumber && last.value == nil {
		state.Display = Shown(last.text) // a lone "−" being typed
	}
	if thisRef.err != nil {
		state.Error = thisRef.err.Error()
	}
	if thisRef.fill != nil {
		thisRef.fill(state, value, ok)
	}
	if thisRef.panel != nil {
		state.Panel = thisRef.panel.Panel()
	}
}

func (thisRef *Expression) display(value Number) string {
	if thisRef.show != nil {
		return thisRef.show(value)
	}
	return thisRef.format(value)
}

// Value is what the tab shows, finished after "=".
func (thisRef *Expression) Value() (Number, bool, bool) {
	if len(thisRef.tokens) == 0 {
		return Number{}, false, false
	}
	value, err := thisRef.value(true)
	return value, thisRef.evaluated, err == nil
}

// Take puts a value into what is typed, as an operand; one taken after
// "=" or in place of the number being typed replaces it.
func (thisRef *Expression) Take(value Number) {
	thisRef.err = nil
	thisRef.number(value)
}

// SetField and Act are the panel's (Math's solvers).
func (thisRef *Expression) SetField(id, value string) error {
	if thisRef.panel == nil {
		return errNoPanel
	}
	return thisRef.panel.SetField(id, value)
}

func (thisRef *Expression) Act(id string, index int) error {
	if thisRef.panel == nil {
		return errNoPanel
	}
	return thisRef.panel.Act(id, index)
}

// errNoPanel is SetField's and Act's error in a tab with no panel.
var errNoPanel = errors.New("this tab has no form")

// Save keeps the panel's values (what is typed is not kept between runs).
func (thisRef *Expression) Save() json.RawMessage {
	if thisRef.panel == nil {
		return nil
	}
	return thisRef.panel.Save()
}

func (thisRef *Expression) Restore(data json.RawMessage) {
	if thisRef.panel != nil {
		thisRef.panel.Restore(data)
	}
}
