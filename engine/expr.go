package engine

import (
	"math"
	"strings"
	"unicode"
	"unicode/utf8"
)

// lexeme is a piece of an expression.
type lexeme struct {
	kind  lexKind
	text  string // an operator's or a name's ASCII form: "+", "*", "sqrt", "pi"
	value Number // a number's
}

type lexKind int

const (
	lexNumber lexKind = iota
	lexOperator
	lexOpen
	lexClose
	lexName
	lexPostfix
)

// The names an expression may use: functions take what follows them,
// constants stand alone.
var (
	functions = map[string]bool{
		"sqrt": true, "sin": true, "cos": true, "tan": true, "asin": true, "acos": true, "atan": true,
		"sinh": true, "cosh": true, "tanh": true, "ln": true, "log": true, "exp": true, "tenx": true, "cbrt": true,
		"abs": true, "floor": true, "ceil": true, "round": true,
	}
	// wordOperators multiply's precedence: 12 gcd 18, 10 C 3
	wordOperators = map[string]bool{"mod": true, "gcd": true, "lcm": true, "ncr": true, "npr": true}
	constants     = map[string]Number{"pi": Float(math.Pi), "e": Float(math.E)}
)

// symbols are the shown forms of the operators, read as their ASCII ones.
var symbols = map[rune]string{
	'+': "+", '-': "-", '−': "-", '*': "*", '×': "*", '·': "*", '/': "/", '÷': "/", '^': "^",
}

// lex reads an expression as typed or as shown.
func lex(text string) ([]lexeme, error) {
	var out []lexeme
	for index := 0; index < len(text); {
		r, size := utf8.DecodeRuneInString(text[index:])
		switch {
		case unicode.IsSpace(r):
			index += size
		case r >= '0' && r <= '9' || r == '.':
			end := numberEnd(text, index)
			number, ok := ParseNumber(text[index:end])
			if !ok {
				return nil, ErrSyntax
			}
			out = append(out, lexeme{kind: lexNumber, value: number})
			index = end
		case symbols[r] != "":
			out = append(out, lexeme{kind: lexOperator, text: symbols[r]})
			index += size
		case r == '(':
			out = append(out, lexeme{kind: lexOpen})
			index += size
		case r == ')':
			out = append(out, lexeme{kind: lexClose})
			index += size
		case r == '%' || r == '!':
			out = append(out, lexeme{kind: lexPostfix, text: string(r)})
			index += size
		case r == '²' || r == '³':
			out = append(out, lexeme{kind: lexPostfix, text: string(r)})
			index += size
		case r == '∛':
			out = append(out, lexeme{kind: lexName, text: "cbrt"})
			index += size
		case r == '√':
			out = append(out, lexeme{kind: lexName, text: "sqrt"})
			index += size
		case r == 'π':
			out = append(out, lexeme{kind: lexName, text: "pi"})
			index += size
		case unicode.IsLetter(r):
			end := index
			for end < len(text) {
				next, nextSize := utf8.DecodeRuneInString(text[end:])
				if !unicode.IsLetter(next) {
					break
				}
				end += nextSize
			}
			name := strings.ToLower(text[index:end])
			if wordOperators[name] {
				out = append(out, lexeme{kind: lexOperator, text: name})
				index = end
				continue
			}
			if _, constant := constants[name]; !functions[name] && !constant {
				return nil, ErrSyntax
			}
			out = append(out, lexeme{kind: lexName, text: name})
			index = end
		default:
			return nil, ErrSyntax
		}
	}
	return out, nil
}

// numberEnd is where the number starting at index ends: digits, thousands
// separators between digits, a point, an exponent followed by its digits.
func numberEnd(text string, index int) int {
	end := index
	digit := func(at int) bool { return at < len(text) && text[at] >= '0' && text[at] <= '9' }
	for end < len(text) {
		switch c := text[end]; {
		case c >= '0' && c <= '9' || c == '.':
			end++
		case c == ',' && end > index && digit(end-1) && digit(end+1):
			end++
		case (c == 'e' || c == 'E') && (digit(end+1) || (end+2 < len(text) && (text[end+1] == '-' || text[end+1] == '+') && digit(end+2))):
			end += 2
			for digit(end) {
				end++
			}
			return end
		default:
			return end
		}
	}
	return end
}

// Options are how an expression is read.
type Options struct {
	// Degrees reads the trigonometry's angles in degrees.
	Degrees bool
	// Lenient closes the parentheses left open and drops an operator left
	// at the end, as the live preview of an expression being typed does.
	Lenient bool
}

// Evaluate works out an expression: + − × ÷ ^ with the usual precedence,
// unary minus, parentheses, multiplication by juxtaposition (2π, 3(4+1)),
// the postfix % ² !, √ and the functions sqrt sin cos tan asin acos atan
// ln log abs, the constants π and e. A percentage added or taken away is
// one of what it is added to, as on a desk calculator: 200 + 10% is 220.
func Evaluate(expression string, options Options) (Number, error) {
	lexemes, err := lex(expression)
	if err != nil {
		return Number{}, err
	}
	return evaluate(lexemes, options)
}

func evaluate(lexemes []lexeme, options Options) (Number, error) {
	if options.Lenient {
		for len(lexemes) > 0 && (lexemes[len(lexemes)-1].kind == lexOperator || lexemes[len(lexemes)-1].kind == lexName && functions[lexemes[len(lexemes)-1].text] || lexemes[len(lexemes)-1].kind == lexOpen) {
			lexemes = lexemes[:len(lexemes)-1]
		}
	}
	if len(lexemes) == 0 {
		return Number{}, ErrSyntax
	}
	p := &parser{lexemes: lexemes, options: options}
	value, err := p.expression()
	if err != nil {
		return Number{}, err
	}
	if p.at < len(p.lexemes) {
		return Number{}, ErrSyntax
	}
	return value.Number, nil
}

type parser struct {
	lexemes []lexeme
	at      int
	options Options
}

// operand is a value and whether it is a percentage standing alone, which
// + and − take as a share of their left side.
type operand struct {
	Number
	percent bool
}

func (thisRef *parser) peek() (lexeme, bool) {
	if thisRef.at < len(thisRef.lexemes) {
		return thisRef.lexemes[thisRef.at], true
	}
	return lexeme{}, false
}

func (thisRef *parser) operator(ops string) (string, bool) {
	next, ok := thisRef.peek()
	if ok && next.kind == lexOperator && strings.Contains(ops, next.text) {
		thisRef.at++
		return next.text, true
	}
	return "", false
}

func (thisRef *parser) expression() (operand, error) {
	left, err := thisRef.term()
	if err != nil {
		return operand{}, err
	}
	for {
		op, ok := thisRef.operator("+-")
		if !ok {
			return left, nil
		}
		right, err := thisRef.term()
		if err != nil {
			return operand{}, err
		}
		share := right.Number
		if right.percent {
			if share, err = Mul(left.Number, right.Number); err != nil {
				return operand{}, err
			}
		}
		var sum Number
		if op == "+" {
			sum, err = Add(left.Number, share)
		} else {
			sum, err = Sub(left.Number, share)
		}
		if err != nil {
			return operand{}, err
		}
		left = operand{Number: sum}
	}
}

// startsOperand says whether the next lexeme starts an operand, which
// juxtaposed multiplies: 2π, 3(4 + 1), (1)(2), 2√9.
func (thisRef *parser) startsOperand() bool {
	next, ok := thisRef.peek()
	return ok && (next.kind == lexNumber || next.kind == lexOpen || next.kind == lexName)
}

func (thisRef *parser) term() (operand, error) {
	left, err := thisRef.unary()
	if err != nil {
		return operand{}, err
	}
	for {
		op, ok := thisRef.operator("*/")
		if !ok {
			if next, more := thisRef.peek(); more && next.kind == lexOperator && wordOperators[next.text] {
				thisRef.at++
				op, ok = next.text, true
			}
		}
		if !ok && !thisRef.startsOperand() {
			return left, nil
		}
		var right operand
		if ok {
			right, err = thisRef.unary()
		} else {
			op = "*"
			right, err = thisRef.power()
		}
		if err != nil {
			return operand{}, err
		}
		var product Number
		switch op {
		case "*":
			product, err = Mul(left.Number, right.Number)
		case "/":
			product, err = Div(left.Number, right.Number)
		default:
			product, err = applyWord(op, left.Number, right.Number)
		}
		if err != nil {
			return operand{}, err
		}
		left = operand{Number: product}
	}
}

func (thisRef *parser) unary() (operand, error) {
	if op, ok := thisRef.operator("+-"); ok {
		value, err := thisRef.unary()
		if err != nil {
			return operand{}, err
		}
		if op == "-" {
			value.Number = Neg(value.Number)
		}
		return value, nil
	}
	return thisRef.power()
}

// power is right associative and binds tighter than unary minus on its
// left (−2^2 is −4) but takes one on its right (2^−1).
func (thisRef *parser) power() (operand, error) {
	base, err := thisRef.postfix()
	if err != nil {
		return operand{}, err
	}
	if _, ok := thisRef.operator("^"); !ok {
		return base, nil
	}
	exponent, err := thisRef.unary()
	if err != nil {
		return operand{}, err
	}
	value, err := Pow(base.Number, exponent.Number)
	return operand{Number: value}, err
}

func (thisRef *parser) postfix() (operand, error) {
	value, err := thisRef.primary()
	if err != nil {
		return operand{}, err
	}
	for {
		next, ok := thisRef.peek()
		if !ok || next.kind != lexPostfix {
			return value, nil
		}
		thisRef.at++
		switch next.text {
		case "%":
			value = operand{Number: Percent(value.Number), percent: true}
		case "²", "³":
			power := int64(2)
			if next.text == "³" {
				power = 3
			}
			raised, err := Pow(value.Number, Int(power))
			if err != nil {
				return operand{}, err
			}
			value = operand{Number: raised}
		case "!":
			factorial, err := Factorial(value.Number)
			if err != nil {
				return operand{}, err
			}
			value = operand{Number: factorial}
		}
	}
}

func (thisRef *parser) primary() (operand, error) {
	next, ok := thisRef.peek()
	if !ok {
		return operand{}, ErrSyntax
	}
	thisRef.at++
	switch next.kind {
	case lexNumber:
		return operand{Number: next.value}, nil
	case lexOpen:
		inside, err := thisRef.expression()
		if err != nil {
			return operand{}, err
		}
		// a parenthesis left open at the end closes itself, as "=" closes
		// it on every calculator: "2 × (3 + 4" is 14
		if closing, ok := thisRef.peek(); ok && closing.kind == lexClose {
			thisRef.at++
		} else if ok {
			return operand{}, ErrSyntax
		}
		return operand{Number: inside.Number}, nil
	case lexName:
		if constant, ok := constants[next.text]; ok {
			return operand{Number: constant}, nil
		}
		argument, err := thisRef.postfix()
		if err != nil {
			return operand{}, err
		}
		value, err := apply(next.text, argument.Number, thisRef.options)
		return operand{Number: value}, err
	}
	return operand{}, ErrSyntax
}

// apply applies a function.
func apply(name string, x Number, options Options) (Number, error) {
	toRadians := func(f float64) float64 {
		if options.Degrees {
			return f * math.Pi / 180
		}
		return f
	}
	fromRadians := func(f float64) float64 {
		if options.Degrees {
			return f * 180 / math.Pi
		}
		return f
	}
	switch name {
	case "sqrt":
		return Sqrt(x)
	case "abs":
		if x.Sign() < 0 {
			return Neg(x), nil
		}
		return x, nil
	case "sin":
		return trig(x, func(f float64) float64 { return math.Sin(toRadians(f)) })
	case "cos":
		return trig(x, func(f float64) float64 { return math.Cos(toRadians(f)) })
	case "tan":
		if options.Degrees && x.Exact() && new90(x) {
			return Number{}, ErrDomain
		}
		return trig(x, func(f float64) float64 { return math.Tan(toRadians(f)) })
	case "asin", "acos":
		if f := x.Float64(); f < -1 || f > 1 {
			return Number{}, ErrDomain
		}
		if name == "asin" {
			return Inexact(x, func(f float64) float64 { return fromRadians(math.Asin(f)) })
		}
		return Inexact(x, func(f float64) float64 { return fromRadians(math.Acos(f)) })
	case "atan":
		return Inexact(x, func(f float64) float64 { return fromRadians(math.Atan(f)) })
	case "sinh":
		return Inexact(x, math.Sinh)
	case "cosh":
		return Inexact(x, math.Cosh)
	case "tanh":
		return Inexact(x, math.Tanh)
	case "exp":
		return Inexact(x, math.Exp)
	case "tenx":
		return Pow(Int(10), x)
	case "cbrt":
		return Cbrt(x)
	case "floor", "ceil", "round":
		return Integral(name, x), nil
	case "ln", "log":
		if x.Sign() <= 0 {
			return Number{}, ErrDomain
		}
		if name == "ln" {
			return Inexact(x, math.Log)
		}
		return Inexact(x, math.Log10)
	}
	return Number{}, ErrSyntax
}

// trig snaps what the floats leave of a zero to zero: sin(180°) is 0, not
// 1.2e-16.
func trig(x Number, f func(float64) float64) (Number, error) {
	n, err := Inexact(x, f)
	if err == nil && math.Abs(n.float) < 1e-14 {
		return Int(0), nil
	}
	if err == nil && math.Abs(n.float-math.Round(n.float)) < 1e-14 {
		return Int(int64(math.Round(n.float))), nil
	}
	return n, err
}

// new90 says whether x degrees is an odd multiple of 90, where tan has no
// value.
func new90(x Number) bool {
	quotient, _ := Div(x, Int(90))
	return quotient.rat.IsInt() && quotient.rat.Num().Bit(0) == 1
}

// Factorial is n! of a whole n from 0 to 1000.
func Factorial(n Number) (Number, error) {
	if !n.Exact() || !n.rat.IsInt() || n.Sign() < 0 {
		return Number{}, ErrDomain
	}
	if !n.rat.Num().IsInt64() || n.rat.Num().Int64() > 1000 {
		return Number{}, ErrOverflow
	}
	result := Int(1)
	for i := int64(2); i <= n.rat.Num().Int64(); i++ {
		result, _ = Mul(result, Int(i))
	}
	return result, nil
}
