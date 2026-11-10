package engine

import (
	"encoding/json"
	"errors"
	"math/big"
	"strings"
	"unicode/utf8"

	"github.com/codemodify/office-calculator/calcapi"
)

// Programmer is the programmer's calculator (docs/modes-research.md 2.4):
// whole numbers typed in a base (HEX, DEC, OCT, BIN) into an expression
// worked out with precedence, as Windows' Programmer has it, from the
// lowest: OR and NOR, XOR, AND and NAND, the shifts and rotates, + −, ×
// ÷ mod; NOT and ± bind tightest. The numbers are big.Ints held in a word
// (QWORD, DWORD, WORD, BYTE or unbounded), signed (two's complement) or
// unsigned: a result that does not fit wraps and shows OVF; a digit that
// would not fit is refused. Division truncates toward zero; mod is the
// remainder, of the dividend's sign. The panel is the bit toggler.
type Programmer struct {
	core *Core

	base   int  // 16, 10, 8 or 2
	width  int  // 64, 32, 16, 8, or 0 for unbounded
	signed bool // two's complement; unbounded numbers may always be negative

	tokens   []progToken // what is typed, the number being typed excepted
	entry    *big.Int    // the number being typed or put in; nil for none
	typed    bool        // entry was typed digit by digit: the next digit goes on it
	finished bool        // entry is the result of =
	worked   string      // what = worked out, as shown
	overflow bool        // the last result wrapped
	notice   string
	err      error
}

// progToken is a part of what is typed: a number, an operator, NOT or ±
// before an operand, a parenthesis.
type progToken struct {
	kind  int
	op    string // the operator's key ID
	value *big.Int
}

const (
	progNumber = iota
	progBinary
	progUnary
	progOpen
	progClose
)

// progPrecedence is how tightly each operator binds, as in Windows.
var progPrecedence = map[string]int{
	calcapi.KeyOr: 1, calcapi.KeyNor: 1,
	calcapi.KeyXor: 2,
	calcapi.KeyAnd: 3, calcapi.KeyNand: 3,
	calcapi.KeyShl: 4, calcapi.KeyShr: 4, calcapi.KeyRol: 4, calcapi.KeyRor: 4,
	calcapi.KeyAdd: 5, calcapi.KeySubtract: 5,
	calcapi.KeyMultiply: 6, calcapi.KeyDivide: 6, calcapi.KeyMod: 6,
}

// progSymbol is how an operator is shown in the expression.
var progSymbol = map[string]string{
	calcapi.KeyOr: "OR", calcapi.KeyNor: "NOR", calcapi.KeyXor: "XOR", calcapi.KeyAnd: "AND", calcapi.KeyNand: "NAND",
	calcapi.KeyShl: "<<", calcapi.KeyShr: ">>", calcapi.KeyRol: "ROL", calcapi.KeyRor: "ROR",
	calcapi.KeyAdd: "+", calcapi.KeySubtract: "−", calcapi.KeyMultiply: "×", calcapi.KeyDivide: "÷", calcapi.KeyMod: "mod",
	calcapi.KeyNot: "NOT ", calcapi.KeyNegate: "−",
}

// progWidths are the words KeyWidth cycles through; 0 is unbounded.
var progWidths = []int{64, 32, 16, 8, 0}

var progWidthNames = map[int]string{64: "QWORD", 32: "DWORD", 16: "WORD", 8: "BYTE", 0: "∞"}

var progBaseNames = map[int]string{16: "HEX", 10: "DEC", 8: "OCT", 2: "BIN"}

var progBaseKeys = map[string]int{calcapi.KeyHex: 16, calcapi.KeyDec: 10, calcapi.KeyOct: 8, calcapi.KeyBin: 2}

// progMaxBits bounds an unbounded number, as maxDigits bounds a Number.
const progMaxBits = maxDigits * 4

// The errors of the Programmer tab.
var (
	errProgrammerRotate = errors.New("rotating needs a word: choose a width")
	errProgrammerShift  = errors.New("cannot shift by a negative amount")
	errProgrammerBit    = errors.New("no such bit")
	errProgrammerAction = errors.New("no such action")
	errProgrammerField  = errors.New("no such field")
)

func newProgrammer(core *Core) Tab {
	return &Programmer{core: core, base: 10, width: 64, signed: true}
}

// Info is the tab's.
func (thisRef *Programmer) Info() calcapi.Mode {
	return calcapi.Mode{
		ID: calcapi.ModeProgrammer, Title: "Programmer", Input: calcapi.InputInteger,
		Summary: "Whole numbers in hex, decimal, octal and binary: AND, OR, XOR, NOT, shifts and rotates, in a word of 8 to 64 bits or unbounded",
		Keypad:  programmerKeypad(),
	}
}

func programmerKeypad() calcapi.Keypad {
	hex := func(d string) calcapi.Key {
		return keyOf(d, d, "The hex digit "+d, calcapi.KindDigit, strings.ToLower(d), d)
	}
	operator := func(id, label, title string, keys ...string) calcapi.Key {
		return keyOf(id, label, title, calcapi.KindOperator, keys...)
	}
	return calcapi.Keypad{Columns: 6, Rows: [][]calcapi.Key{
		{
			keyOf(calcapi.KeyHex, "HEX", "Type and show numbers in hexadecimal", calcapi.KindControl, "F5"),
			keyOf(calcapi.KeyDec, "DEC", "Type and show numbers in decimal", calcapi.KindControl, "F6"),
			keyOf(calcapi.KeyOct, "OCT", "Type and show numbers in octal", calcapi.KindControl, "F7"),
			keyOf(calcapi.KeyBin, "BIN", "Type and show numbers in binary", calcapi.KindControl, "F8"),
			keyOf(calcapi.KeyWidth, "WIDTH", "The word: QWORD (64 bits), DWORD (32), WORD (16), BYTE (8), unbounded", calcapi.KindControl, "F3"),
			keyOf(calcapi.KeySigned, "SIGN", "Signed (two's complement) or unsigned", calcapi.KindControl, "F4"),
		},
		{
			keyOf(calcapi.KeyMemClear, "MC", "Clear the memory", calcapi.KindMemory, "Ctrl+l"),
			keyOf(calcapi.KeyMemRecall, "MR", "Recall the memory", calcapi.KindMemory, "Ctrl+r"),
			keyOf(calcapi.KeyMemSub, "M−", "Take the value from the memory", calcapi.KindMemory, "Ctrl+q"),
			keyOf(calcapi.KeyMemAdd, "M+", "Add the value to the memory", calcapi.KindMemory, "Ctrl+p"),
			keyOf(calcapi.KeyClear, "AC", "Clear all", calcapi.KindControl, "Escape"),
			keyOf(calcapi.KeyBack, "⌫", "Delete the last digit", calcapi.KindControl, "Backspace"),
		},
		{
			hex("A"),
			operator(calcapi.KeyAnd, "AND", "Bitwise and", "&"),
			operator(calcapi.KeyOr, "OR", "Bitwise or", "|"),
			operator(calcapi.KeyXor, "XOR", "Bitwise exclusive or", "^"),
			keyOf(calcapi.KeyNot, "NOT", "Bitwise not: every bit flipped", calcapi.KindFunction, "~"),
			operator(calcapi.KeyNand, "NAND", "Not and: a NAND b is NOT (a AND b)"),
		},
		{
			hex("B"),
			operator(calcapi.KeyNor, "NOR", "Not or: a NOR b is NOT (a OR b)"),
			operator(calcapi.KeyShl, "«", "Shift left by a number of bits", "<"),
			operator(calcapi.KeyShr, "»", "Shift right by a number of bits: arithmetic when signed, logical when unsigned", ">"),
			operator(calcapi.KeyRol, "ROL", "Rotate left by a number of bits, in the word"),
			operator(calcapi.KeyRor, "ROR", "Rotate right by a number of bits, in the word"),
		},
		{
			hex("C"), digitKey("7"), digitKey("8"), digitKey("9"),
			keyOf(calcapi.KeyOpen, "(", "Open a parenthesis", calcapi.KindFunction, "("),
			keyOf(calcapi.KeyClose, ")", "Close a parenthesis", calcapi.KindFunction, ")"),
		},
		{
			hex("D"), digitKey("4"), digitKey("5"), digitKey("6"),
			operator(calcapi.KeyMultiply, "×", "Multiply", "*"),
			operator(calcapi.KeyDivide, "÷", "Divide, the quotient truncated toward zero", "/"),
		},
		{
			hex("E"), digitKey("1"), digitKey("2"), digitKey("3"),
			operator(calcapi.KeyAdd, "+", "Add", "+"),
			operator(calcapi.KeySubtract, "−", "Subtract", "-"),
		},
		{
			hex("F"),
			keyOf(calcapi.KeyNegate, "±", "Change the sign (two's complement)", calcapi.KindFunction, "F9"),
			digitKey("0"),
			keyOf(calcapi.KeyClearEntry, "CE", "Clear the entry", calcapi.KindControl, "Delete"),
			operator(calcapi.KeyMod, "mod", "Remainder of the division: 17 mod 5 is 2", "%"),
			keyOf(calcapi.KeyEquals, "=", "Work it out", calcapi.KindEquals, "=", "Enter"),
		},
	}}
}

// progDigit is the value of a digit key (0-9, A-F), -1 for another key.
func progDigit(key string) int {
	if len(key) != 1 {
		return -1
	}
	switch c := key[0]; {
	case c >= '0' && c <= '9':
		return int(c - '0')
	case c >= 'A' && c <= 'F':
		return int(c-'A') + 10
	}
	return -1
}

// Press presses a key of the tab.
func (thisRef *Programmer) Press(key string) bool {
	thisRef.notice = ""
	if thisRef.err != nil {
		thisRef.err = nil
		if key == calcapi.KeyBack || key == calcapi.KeyClear || key == calcapi.KeyClearEntry {
			return true
		}
	}
	if base, ok := progBaseKeys[key]; ok {
		thisRef.base = base
		return true
	}
	switch key {
	case calcapi.KeyWidth:
		for index, width := range progWidths {
			if width == thisRef.width {
				thisRef.width = progWidths[(index+1)%len(progWidths)]
				break
			}
		}
		thisRef.rewrap()
		return true
	case calcapi.KeySigned:
		thisRef.signed = !thisRef.signed
		thisRef.rewrap()
		return true
	case calcapi.KeyMemClear, calcapi.KeyMemRecall, calcapi.KeyMemAdd, calcapi.KeyMemSub:
		return false
	}
	thisRef.overflow = false
	if d := progDigit(key); d >= 0 {
		if d < thisRef.base {
			thisRef.digit(d)
		}
		return true // a digit the base has not is ignored
	}
	switch key {
	case calcapi.KeyBack:
		thisRef.back()
	case calcapi.KeyClear:
		thisRef.tokens, thisRef.entry, thisRef.typed, thisRef.finished, thisRef.worked = nil, nil, false, false, ""
	case calcapi.KeyClearEntry:
		thisRef.entry, thisRef.typed, thisRef.finished = nil, false, false
	case calcapi.KeyNot, calcapi.KeyNegate:
		thisRef.unary(key)
	case calcapi.KeyOpen:
		thisRef.open()
	case calcapi.KeyClose:
		thisRef.close()
	case calcapi.KeyEquals:
		thisRef.equals()
	default:
		if _, ok := progPrecedence[key]; !ok {
			return false
		}
		if (key == calcapi.KeyRol || key == calcapi.KeyRor) && thisRef.width == 0 {
			return true // disabled
		}
		thisRef.binary(key)
	}
	return true
}

// rewrap holds every number in a word changed, or read with its sign
// changed.
func (thisRef *Programmer) rewrap() {
	if thisRef.entry != nil {
		thisRef.entry = thisRef.interpret(thisRef.entry)
	}
	for index := range thisRef.tokens {
		if thisRef.tokens[index].value != nil {
			thisRef.tokens[index].value = thisRef.interpret(thisRef.tokens[index].value)
		}
	}
}

// modulus is 2^width.
func (thisRef *Programmer) modulus() *big.Int {
	return new(big.Int).Lsh(big.NewInt(1), uint(thisRef.width))
}

// wrap holds x in the word, and says whether it had to.
func (thisRef *Programmer) wrap(x *big.Int) (*big.Int, bool) {
	if thisRef.width == 0 {
		return x, false
	}
	wrapped := thisRef.pattern(x)
	if thisRef.signed && wrapped.Bit(thisRef.width-1) == 1 {
		wrapped.Sub(wrapped, thisRef.modulus())
	}
	return wrapped, wrapped.Cmp(x) != 0
}

// interpret is the word's bits of x read as the word holds them.
func (thisRef *Programmer) interpret(x *big.Int) *big.Int {
	wrapped, _ := thisRef.wrap(x)
	return wrapped
}

// pattern is the word's bits of x as an unsigned number; x itself
// unbounded.
func (thisRef *Programmer) pattern(x *big.Int) *big.Int {
	if thisRef.width == 0 {
		return new(big.Int).Set(x)
	}
	return new(big.Int).Mod(x, thisRef.modulus())
}

// expectsOperand says whether the next thing typed is an operand: at the
// start, after an operator, NOT, ± or "(".
func (thisRef *Programmer) expectsOperand() bool {
	if thisRef.entry != nil {
		return false
	}
	if len(thisRef.tokens) == 0 {
		return true
	}
	kind := thisRef.tokens[len(thisRef.tokens)-1].kind
	return kind == progBinary || kind == progUnary || kind == progOpen
}

// put puts a value in as the operand: in place of the entry, or of all
// that is typed where it is complete (after ")" or "=").
func (thisRef *Programmer) put(value *big.Int, typed bool) {
	if thisRef.entry == nil && !thisRef.expectsOperand() {
		thisRef.tokens = nil
	}
	thisRef.entry, thisRef.typed, thisRef.finished = value, typed, false
}

// digit types a digit onto what the display shows of the entry, refused
// where the word cannot hold it.
func (thisRef *Programmer) digit(d int) {
	if thisRef.entry != nil && !thisRef.typed {
		thisRef.entry, thisRef.finished = nil, false
	}
	if thisRef.entry == nil {
		if !thisRef.expectsOperand() {
			return // after ")": an operator first
		}
		thisRef.entry, thisRef.typed = new(big.Int), true
	}
	base := big.NewInt(int64(thisRef.base))
	digit := big.NewInt(int64(d))
	if thisRef.width != 0 && thisRef.base != 10 {
		// the digits shown are the word's bits
		next := new(big.Int).Mul(thisRef.pattern(thisRef.entry), base)
		next.Add(next, digit)
		if next.Cmp(thisRef.modulus()) >= 0 {
			return
		}
		thisRef.entry = thisRef.interpret(next)
		return
	}
	next := new(big.Int).Mul(new(big.Int).Abs(thisRef.entry), base)
	next.Add(next, digit)
	if thisRef.entry.Sign() < 0 {
		next.Neg(next)
	}
	if !thisRef.holds(next) {
		return
	}
	thisRef.entry = next
}

// holds says whether the word holds x as it is.
func (thisRef *Programmer) holds(x *big.Int) bool {
	if thisRef.width == 0 {
		return x.BitLen() <= progMaxBits
	}
	_, wrapped := thisRef.wrap(x)
	return !wrapped
}

// back deletes the last digit, or else the last of what is typed.
func (thisRef *Programmer) back() {
	if thisRef.finished {
		return
	}
	if thisRef.entry == nil {
		if len(thisRef.tokens) == 0 {
			return
		}
		last := thisRef.tokens[len(thisRef.tokens)-1]
		thisRef.tokens = thisRef.tokens[:len(thisRef.tokens)-1]
		if last.kind != progNumber {
			return
		}
		thisRef.entry = last.value // its last digit goes
	}
	thisRef.typed = true
	base := big.NewInt(int64(thisRef.base))
	if thisRef.width != 0 && thisRef.base != 10 {
		thisRef.entry = thisRef.interpret(new(big.Int).Quo(thisRef.pattern(thisRef.entry), base))
	} else {
		thisRef.entry = new(big.Int).Quo(thisRef.entry, base)
	}
	if thisRef.entry.Sign() == 0 {
		thisRef.entry = nil // no digit left
	}
}

// unary applies NOT or ± to the entry or the result shown at once; before
// an operand it waits for it; after ")" it applies to the parenthesis.
func (thisRef *Programmer) unary(key string) {
	switch {
	case thisRef.entry != nil:
		value, overflow := thisRef.applyUnary(key, thisRef.entry)
		thisRef.entry, thisRef.overflow, thisRef.finished = value, overflow, false
		thisRef.typed = thisRef.typed && key == calcapi.KeyNegate
	case thisRef.expectsOperand():
		thisRef.tokens = append(thisRef.tokens, progToken{kind: progUnary, op: key})
	default: // after ")": before its "("
		depth := 0
		for index := len(thisRef.tokens) - 1; index >= 0; index-- {
			switch thisRef.tokens[index].kind {
			case progClose:
				depth++
			case progOpen:
				depth--
			}
			if depth == 0 {
				thisRef.tokens = append(thisRef.tokens[:index], append([]progToken{{kind: progUnary, op: key}}, thisRef.tokens[index:]...)...)
				return
			}
		}
	}
}

// applyUnary is NOT x or −x in the word, and whether it wrapped (only −
// of a signed word's least number does: NOT is the word's own, and − of
// an unsigned number is its two's complement).
func (thisRef *Programmer) applyUnary(key string, x *big.Int) (*big.Int, bool) {
	if key == calcapi.KeyNot {
		return thisRef.interpret(new(big.Int).Not(x)), false
	}
	value, wrapped := thisRef.wrap(new(big.Int).Neg(x))
	return value, wrapped && thisRef.signed
}

// commit makes the entry a number of what is typed.
func (thisRef *Programmer) commit() {
	if thisRef.entry != nil {
		thisRef.tokens = append(thisRef.tokens, progToken{kind: progNumber, value: thisRef.entry})
		thisRef.entry, thisRef.typed, thisRef.finished = nil, false, false
	}
}

func (thisRef *Programmer) binary(key string) {
	if thisRef.entry == nil && len(thisRef.tokens) == 0 {
		thisRef.entry = new(big.Int) // 0 + …
	}
	thisRef.commit()
	last := thisRef.tokens[len(thisRef.tokens)-1]
	switch last.kind {
	case progBinary:
		thisRef.tokens[len(thisRef.tokens)-1].op = key // the operator changed
	case progNumber, progClose:
		thisRef.tokens = append(thisRef.tokens, progToken{kind: progBinary, op: key})
	}
}

func (thisRef *Programmer) open() {
	if thisRef.entry != nil && !thisRef.typed {
		thisRef.tokens, thisRef.entry, thisRef.finished = nil, nil, false // a new expression after a result
	}
	if thisRef.expectsOperand() {
		thisRef.tokens = append(thisRef.tokens, progToken{kind: progOpen})
	}
}

func (thisRef *Programmer) close() {
	if thisRef.expectsOperand() || thisRef.depth() <= 0 {
		return
	}
	thisRef.commit()
	thisRef.tokens = append(thisRef.tokens, progToken{kind: progClose})
}

// depth is how many parentheses are open.
func (thisRef *Programmer) depth() int {
	depth := 0
	for _, token := range thisRef.tokens {
		switch token.kind {
		case progOpen:
			depth++
		case progClose:
			depth--
		}
	}
	return depth
}

// complete is what is typed, the entry with it, made complete: what
// waits for an operand dropped, the parentheses closed.
func (thisRef *Programmer) complete() []progToken {
	tokens := append([]progToken{}, thisRef.tokens...)
	if thisRef.entry != nil {
		tokens = append(tokens, progToken{kind: progNumber, value: thisRef.entry})
	}
	for len(tokens) > 0 {
		kind := tokens[len(tokens)-1].kind
		if kind != progBinary && kind != progUnary && kind != progOpen {
			break
		}
		tokens = tokens[:len(tokens)-1]
	}
	depth := 0
	for _, token := range tokens {
		switch token.kind {
		case progOpen:
			depth++
		case progClose:
			depth--
		}
	}
	for range depth {
		tokens = append(tokens, progToken{kind: progClose})
	}
	return tokens
}

// evaluate works out tokens in the word: the value and whether a step
// wrapped.
func (thisRef *Programmer) evaluate(tokens []progToken) (*big.Int, bool, error) {
	if len(tokens) == 0 {
		return new(big.Int), false, nil
	}
	e := &progEval{tab: thisRef, tokens: tokens}
	value, err := e.expression(1)
	if err == nil && e.at < len(tokens) {
		err = ErrSyntax
	}
	if err != nil {
		return nil, false, err
	}
	return value, e.overflow, nil
}

// equals works out what is typed: onto the tape (not into GT), and the
// result is the entry for the next calculation.
func (thisRef *Programmer) equals() {
	if thisRef.finished {
		return
	}
	tokens := thisRef.complete()
	if len(tokens) <= 1 {
		thisRef.finished = thisRef.entry != nil
		thisRef.typed = false
		return
	}
	value, overflow, err := thisRef.evaluate(tokens)
	if err != nil {
		thisRef.err = err
		return
	}
	thisRef.core.Record(calcapi.ModeProgrammer, Line{Expression: thisRef.write(tokens, true), Value: progNumberOf(value)})
	thisRef.worked = thisRef.write(tokens, false)
	thisRef.tokens, thisRef.entry, thisRef.typed, thisRef.finished, thisRef.overflow = nil, value, false, true, overflow
}

// progNumberOf is an integer as a Number.
func progNumberOf(x *big.Int) Number { return Number{rat: new(big.Rat).SetInt(x)} }

// progEval works out an expression by precedence climbing.
type progEval struct {
	tab      *Programmer
	tokens   []progToken
	at       int
	overflow bool
}

func (thisRef *progEval) expression(least int) (*big.Int, error) {
	left, err := thisRef.operand()
	if err != nil {
		return nil, err
	}
	for thisRef.at < len(thisRef.tokens) {
		token := thisRef.tokens[thisRef.at]
		if token.kind != progBinary || progPrecedence[token.op] < least {
			break
		}
		thisRef.at++
		right, err := thisRef.expression(progPrecedence[token.op] + 1)
		if err != nil {
			return nil, err
		}
		if left, err = thisRef.apply(token.op, left, right); err != nil {
			return nil, err
		}
	}
	return left, nil
}

func (thisRef *progEval) operand() (*big.Int, error) {
	if thisRef.at >= len(thisRef.tokens) {
		return nil, ErrSyntax
	}
	token := thisRef.tokens[thisRef.at]
	thisRef.at++
	switch token.kind {
	case progNumber:
		return token.value, nil
	case progUnary:
		value, err := thisRef.operand()
		if err != nil {
			return nil, err
		}
		value, overflow := thisRef.tab.applyUnary(token.op, value)
		thisRef.overflow = thisRef.overflow || overflow
		return value, nil
	case progOpen:
		value, err := thisRef.expression(1)
		if err != nil {
			return nil, err
		}
		if thisRef.at >= len(thisRef.tokens) || thisRef.tokens[thisRef.at].kind != progClose {
			return nil, ErrSyntax
		}
		thisRef.at++
		return value, nil
	}
	return nil, ErrSyntax
}

// apply is a op b in the word.
func (thisRef *progEval) apply(op string, a, b *big.Int) (*big.Int, error) {
	tab := thisRef.tab
	result := new(big.Int)
	wraps := true // whether a result out of the word is an overflow
	switch op {
	case calcapi.KeyAdd:
		result.Add(a, b)
	case calcapi.KeySubtract:
		result.Sub(a, b)
	case calcapi.KeyMultiply:
		if a.BitLen()+b.BitLen() > progMaxBits+1 && tab.width == 0 {
			return nil, ErrOverflow
		}
		result.Mul(a, b)
	case calcapi.KeyDivide, calcapi.KeyMod:
		if b.Sign() == 0 {
			return nil, ErrDivisionByZero
		}
		if op == calcapi.KeyDivide {
			result.Quo(a, b)
		} else {
			result.Rem(a, b)
		}
	case calcapi.KeyAnd, calcapi.KeyNand:
		result.And(a, b)
	case calcapi.KeyOr, calcapi.KeyNor:
		result.Or(a, b)
	case calcapi.KeyXor:
		result.Xor(a, b)
	case calcapi.KeyShl, calcapi.KeyShr:
		if b.Sign() < 0 {
			return nil, errProgrammerShift
		}
		limit := progMaxBits
		if tab.width != 0 {
			limit = tab.width
		}
		shift := uint(limit)
		if b.IsInt64() && b.Int64() < int64(limit) {
			shift = uint(b.Int64())
		}
		if op == calcapi.KeyShr {
			result.Rsh(a, shift) // arithmetic: a signed number keeps its sign; an unsigned one is not negative
			break
		}
		if tab.width == 0 && a.Sign() != 0 && (shift >= uint(limit) || a.BitLen()+int(shift) > progMaxBits) {
			return nil, ErrOverflow
		}
		result.Lsh(a, shift)
	case calcapi.KeyRol, calcapi.KeyRor:
		if tab.width == 0 {
			return nil, errProgrammerRotate
		}
		width := big.NewInt(int64(tab.width))
		shift := uint(new(big.Int).Mod(b, width).Int64())
		if op == calcapi.KeyRor {
			shift = (uint(tab.width) - shift) % uint(tab.width)
		}
		bits := tab.pattern(a)
		result.Or(new(big.Int).Lsh(bits, shift), new(big.Int).Rsh(bits, uint(tab.width)-shift))
		wraps = false
	}
	if op == calcapi.KeyNand || op == calcapi.KeyNor {
		result.Not(result)
	}
	if tab.width == 0 && result.BitLen() > progMaxBits {
		return nil, ErrOverflow
	}
	value, wrapped := tab.wrap(result)
	if wraps && wrapped {
		thisRef.overflow = true
	}
	return value, nil
}

// Type types digits valid in the base, the operators (as symbols: & | ^ ~
// << >> % + − × ÷, or by name: and, or, xor, not, nand, nor, shl, shr,
// rol, ror, mod), parentheses, "=" or a line's end; spaces and digit
// separators are skipped. Anything else ends it, false.
func (thisRef *Programmer) Type(text string) bool {
	names := []string{calcapi.KeyNand, calcapi.KeyNor, calcapi.KeyNot, calcapi.KeyXor, calcapi.KeyAnd, calcapi.KeyOr,
		calcapi.KeyShl, calcapi.KeyShr, calcapi.KeyRol, calcapi.KeyRor, calcapi.KeyMod}
	symbols := map[rune]string{
		'&': calcapi.KeyAnd, '|': calcapi.KeyOr, '^': calcapi.KeyXor, '~': calcapi.KeyNot, '%': calcapi.KeyMod,
		'+': calcapi.KeyAdd, '-': calcapi.KeySubtract, '−': calcapi.KeySubtract, '*': calcapi.KeyMultiply, '×': calcapi.KeyMultiply,
		'/': calcapi.KeyDivide, '÷': calcapi.KeyDivide, '(': calcapi.KeyOpen, ')': calcapi.KeyClose,
		'<': calcapi.KeyShl, '>': calcapi.KeyShr, '«': calcapi.KeyShl, '»': calcapi.KeyShr,
		'=': calcapi.KeyEquals, '\n': calcapi.KeyEquals, '\r': calcapi.KeyEquals,
	}
next:
	for index := 0; index < len(text); {
		rest := text[index:]
		for _, name := range names {
			if len(rest) >= len(name) && strings.EqualFold(rest[:len(name)], name) &&
				(len(rest) == len(name) || !isProgLetter(rest[len(name)])) {
				thisRef.Press(name)
				index += len(name)
				continue next
			}
		}
		r, size := utf8.DecodeRuneInString(rest)
		index += size
		switch {
		case r == ' ' || r == '\t' || r == '_' || r == ',' || r == '\'':
		case r == '<' && strings.HasPrefix(rest, "<<") || r == '>' && strings.HasPrefix(rest, ">>"):
			thisRef.Press(symbols[r])
			index++
		case r == '\r' && strings.HasPrefix(rest, "\r\n"):
			thisRef.Press(calcapi.KeyEquals)
			index++
		case symbols[r] == calcapi.KeySubtract && thisRef.expectsOperand():
			thisRef.Press(calcapi.KeyNegate) // a minus before a number: −5, 2 × −3
		case symbols[r] != "":
			thisRef.Press(symbols[r])
		default:
			d := progDigit(strings.ToUpper(string(r)))
			if d < 0 || d >= thisRef.base {
				return false
			}
			thisRef.Press(strings.ToUpper(string(r)))
		}
	}
	return true
}

func isProgLetter(c byte) bool { return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' }

// SetField: the bits are a table, with no fields.
func (thisRef *Programmer) SetField(string, string) error { return errProgrammerField }

// Act runs the bit toggler's action: "bit" flips bit index (the bit's
// number: 0 is the lowest) of the value shown, which becomes the entry.
func (thisRef *Programmer) Act(id string, index int) error {
	thisRef.notice, thisRef.err = "", nil
	if id != "bit" {
		return errProgrammerAction
	}
	limit := thisRef.width
	if limit == 0 {
		limit = progMaxBits
	}
	if index < 0 || index >= limit {
		return errProgrammerBit
	}
	flipped := new(big.Int).Xor(thisRef.current(), new(big.Int).Lsh(big.NewInt(1), uint(index)))
	if thisRef.entry != nil {
		// the NOT and ± waiting are in the value flipped
		for len(thisRef.tokens) > 0 && thisRef.tokens[len(thisRef.tokens)-1].kind == progUnary {
			thisRef.tokens = thisRef.tokens[:len(thisRef.tokens)-1]
		}
	}
	thisRef.overflow = false
	thisRef.put(thisRef.interpret(flipped), true)
	return nil
}

// current is the value shown: the entry, else what is typed comes to so
// far, else 0.
func (thisRef *Programmer) current() *big.Int {
	value, _ := thisRef.shown()
	return value
}

// shown is the value shown, and whether working it out wrapped: the entry
// with the NOT and ± waiting before it, else what is typed comes to so
// far, else the last number typed.
func (thisRef *Programmer) shown() (*big.Int, bool) {
	if thisRef.entry != nil {
		value, overflow := thisRef.entry, false
		for index := len(thisRef.tokens) - 1; index >= 0 && thisRef.tokens[index].kind == progUnary; index-- {
			var wrapped bool
			value, wrapped = thisRef.applyUnary(thisRef.tokens[index].op, value)
			overflow = overflow || wrapped
		}
		return value, overflow
	}
	value, overflow, err := thisRef.evaluate(thisRef.complete())
	if err != nil {
		for index := len(thisRef.tokens) - 1; index >= 0; index-- {
			if thisRef.tokens[index].kind == progNumber {
				return thisRef.tokens[index].value, false
			}
		}
		return new(big.Int), false
	}
	return value, overflow
}

// show writes x in base for the display: hex and binary in groups of 4
// digits, octal of 3, decimal in thousands as the settings say; a word's
// negative number as its bits, except in decimal.
func (thisRef *Programmer) show(x *big.Int, base int) string {
	return thisRef.digits(x, base, true)
}

// digits writes x in base, grouped as show groups it or not grouped (for
// the expression, where a space would part numbers).
func (thisRef *Programmer) digits(x *big.Int, base int, grouped bool) string {
	if base == 10 {
		text := x.String()
		if thisRef.core.settings.Grouping {
			text = thousands.GroupDigits(text)
		}
		return Shown(text)
	}
	sign, bits := "", thisRef.pattern(x)
	if bits.Sign() < 0 {
		sign, bits = "−", bits.Neg(bits)
	}
	size := 4
	if base == 8 {
		size = 3
	}
	text := strings.ToUpper(bits.Text(base))
	if grouped {
		text = progGroup(text, size)
	}
	return sign + text
}

// progGroup puts a space between each size digits, from the right.
func progGroup(digits string, size int) string {
	var out strings.Builder
	for index, digit := range digits {
		if index > 0 && (len(digits)-index)%size == 0 {
			out.WriteByte(' ')
		}
		out.WriteRune(digit)
	}
	return out.String()
}

// prefixed writes x in the base with its prefix, for the tape: 0xFF,
// 0o17, 0b101, decimal as it is.
func (thisRef *Programmer) prefixed(x *big.Int) string {
	if thisRef.base == 10 {
		return Shown(x.String())
	}
	sign, bits := "", thisRef.pattern(x)
	if bits.Sign() < 0 {
		sign, bits = "−", bits.Neg(bits)
	}
	prefix := map[int]string{16: "0x", 8: "0o", 2: "0b"}[thisRef.base]
	return sign + prefix + strings.ToUpper(bits.Text(thisRef.base))
}

// write writes tokens as shown, the numbers with their prefixes for the
// tape.
func (thisRef *Programmer) write(tokens []progToken, prefixes bool) string {
	var out strings.Builder
	for index, token := range tokens {
		if index > 0 && out.Len() > 0 {
			previous := tokens[index-1].kind
			if previous != progUnary && previous != progOpen && token.kind != progClose {
				out.WriteByte(' ')
			}
		}
		switch token.kind {
		case progNumber:
			if prefixes {
				out.WriteString(thisRef.prefixed(token.value))
			} else {
				out.WriteString(thisRef.digits(token.value, thisRef.base, false))
			}
		case progBinary, progUnary:
			out.WriteString(progSymbol[token.op])
		case progOpen:
			out.WriteByte('(')
		case progClose:
			out.WriteByte(')')
		}
	}
	return out.String()
}

// Fill fills in what the tab shows.
func (thisRef *Programmer) Fill(state *calcapi.State) {
	tokens := append([]progToken{}, thisRef.tokens...)
	if thisRef.entry != nil {
		tokens = append(tokens, progToken{kind: progNumber, value: thisRef.entry})
	}
	state.Expression = thisRef.write(tokens, false)
	state.Evaluated = thisRef.finished
	if thisRef.finished && thisRef.worked != "" {
		state.Expression = thisRef.worked + " ="
	}
	value, live := thisRef.shown()
	overflow := thisRef.overflow || live
	state.Display = thisRef.show(value, thisRef.base)
	if thisRef.err != nil {
		state.Error = thisRef.err.Error()
	}
	state.Notice = thisRef.notice
	for _, base := range []int{16, 10, 8, 2} {
		state.Readouts = append(state.Readouts, calcapi.Readout{Label: progBaseNames[base], Value: thisRef.show(value, base), Mono: true})
	}
	state.Indicators = append(state.Indicators, progBaseNames[thisRef.base], progWidthNames[thisRef.width])
	if thisRef.signed {
		state.Indicators = append(state.Indicators, "SIGNED")
	} else {
		state.Indicators = append(state.Indicators, "UNSIGNED")
	}
	if overflow {
		state.Indicators = append(state.Indicators, "OVF")
	}
	for d := thisRef.base; d < 16; d++ {
		state.Disabled = append(state.Disabled, string("0123456789ABCDEF"[d]))
	}
	if thisRef.width == 0 {
		state.Disabled = append(state.Disabled, calcapi.KeyRol, calcapi.KeyRor)
	}
	state.Panel = &calcapi.Panel{Sections: []calcapi.Section{thisRef.bits(value)}}
}

// bits is the bit toggler: the word's bits, 16 a row, the highest first;
// unbounded, as many as the value needs, 64 at least.
func (thisRef *Programmer) bits(value *big.Int) calcapi.Section {
	count := thisRef.width
	bits := thisRef.pattern(value)
	if count == 0 {
		need := bits.BitLen() + 1 // the sign bit
		if bits.Sign() < 0 {
			need = new(big.Int).Not(bits).BitLen() + 1
		}
		count = max(64, (need+15)/16*16)
	}
	columns := min(count, 16)
	table := &calcapi.Table{CellAction: &calcapi.Action{ID: "bit", Label: "Flip the bit"}}
	for column := columns - 1; column >= 0; column-- {
		table.Columns = append(table.Columns, calcapi.Column{Title: itoa(column)})
	}
	var ranges []string
	for top := count - 1; top >= 0; top -= columns {
		row := make([]string, 0, columns)
		indexes := make([]int, 0, columns)
		for bit := top; bit > top-columns; bit-- {
			row = append(row, string(rune('0'+bits.Bit(bit))))
			indexes = append(indexes, bit)
		}
		table.Rows = append(table.Rows, row)
		table.CellIndex = append(table.CellIndex, indexes)
		ranges = append(ranges, itoa(top)+"–"+itoa(top-columns+1))
	}
	return calcapi.Section{
		ID: "bits", Title: "Bits",
		Note:  "Click a bit to flip it; the rows, from the top, are bits " + strings.Join(ranges, ", "),
		Table: table,
	}
}

// Value is the value shown, finished after =.
func (thisRef *Programmer) Value() (Number, bool, bool) {
	return progNumberOf(thisRef.current()), thisRef.finished && !thisRef.typed, true
}

// Take puts a number in as the operand: truncated toward zero to a whole
// number (with a notice), held in the word (OVF when it had to wrap).
func (thisRef *Programmer) Take(value Number) {
	thisRef.err, thisRef.notice = nil, ""
	r := value.Rat()
	if r == nil {
		r = new(big.Rat).SetFloat64(value.Float64())
		if r == nil {
			thisRef.err = ErrDomain
			return
		}
	}
	whole, remainder := new(big.Int).QuoRem(r.Num(), r.Denom(), new(big.Int))
	if remainder.Sign() != 0 {
		thisRef.notice = "truncated to a whole number"
	}
	if thisRef.width == 0 && whole.BitLen() > progMaxBits {
		thisRef.err = ErrOverflow
		return
	}
	wrapped, overflow := thisRef.wrap(whole)
	thisRef.put(wrapped, false)
	thisRef.overflow = overflow
}

// programmerSaved is what Programmer keeps between runs: its base and
// word (what is typed is not kept).
type programmerSaved struct {
	Base   int  `json:"base"`
	Width  int  `json:"width"`
	Signed bool `json:"signed"`
}

func (thisRef *Programmer) Save() json.RawMessage {
	data, _ := json.Marshal(programmerSaved{Base: thisRef.base, Width: thisRef.width, Signed: thisRef.signed})
	return data
}

func (thisRef *Programmer) Restore(data json.RawMessage) {
	saved := programmerSaved{Base: thisRef.base, Width: thisRef.width, Signed: thisRef.signed}
	if len(data) == 0 || json.Unmarshal(data, &saved) != nil {
		return
	}
	if _, ok := progBaseNames[saved.Base]; ok {
		thisRef.base = saved.Base
	}
	if _, ok := progWidthNames[saved.Width]; ok {
		thisRef.width = saved.Width
	}
	thisRef.signed = saved.Signed
	thisRef.rewrap()
}
