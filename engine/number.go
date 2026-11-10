package engine

import (
	"errors"
	"math"
	"math/big"

	decimalx "goframework.io/xtend-decimal"
)

// The errors an evaluation ends in; their texts are what the display shows.
var (
	ErrDivisionByZero = errors.New("cannot divide by zero")
	ErrDomain         = errors.New("not a real number")
	ErrOverflow       = errors.New("too large")
	ErrSyntax         = errors.New("incomplete expression")
)

// Number is a value of the calculator: exact, a fraction of two integers,
// for as long as the operations on it keep it so (+ − × ÷ %, whole powers,
// the root of a perfect square), so that 0.1 + 0.2 is 0.3 as on a desk
// calculator; a float64 once an operation leaves the rationals (√2, 2^0.5).
//
// goframework's decimals (xtend-decimal) read numbers and round and write
// them (format.go); the value stays a fraction, which a decimal cannot
// keep (1 ÷ 3 × 3 is 1, 1/3 + 1/6 is 1/2): goframework-gaps.md #1.
type Number struct {
	rat   *big.Rat // nil when inexact
	float float64
}

// maxDigits bounds the size of an exact number's parts, so that 9^9^9 ends
// in ErrOverflow instead of using all the memory.
const maxDigits = 4096

// Int makes the exact integer n.
func Int(n int64) Number { return Number{rat: new(big.Rat).SetInt64(n)} }

// Float makes an inexact number.
func Float(f float64) Number { return Number{float: f} }

// ParseNumber reads a number as typed: digits with at most one point, a
// leading point allowed (".5"), commas between the whole part's digits
// (1,234.5), an exponent (1e3, 2.5E-4); goframework's decimals read it.
func ParseNumber(text string) (Number, bool) {
	d, err := decimalx.Notation{Group: ","}.Parse(text)
	if err != nil {
		return Number{}, false
	}
	return Number{rat: d.Rat()}, true
}

// Exact reports whether the number is held exactly.
func (thisRef Number) Exact() bool { return thisRef.rat != nil }

// Float64 is the number as a float64.
func (thisRef Number) Float64() float64 {
	if thisRef.rat != nil {
		f, _ := thisRef.rat.Float64()
		return f
	}
	return thisRef.float
}

// Rat is the exact value, nil when inexact.
func (thisRef Number) Rat() *big.Rat { return thisRef.rat }

// IsZero reports whether the number is 0.
func (thisRef Number) IsZero() bool {
	if thisRef.rat != nil {
		return thisRef.rat.Sign() == 0
	}
	return thisRef.float == 0
}

// Sign is -1, 0 or +1.
func (thisRef Number) Sign() int {
	if thisRef.rat != nil {
		return thisRef.rat.Sign()
	}
	switch {
	case thisRef.float < 0:
		return -1
	case thisRef.float > 0:
		return 1
	}
	return 0
}

func checked(n Number) (Number, error) {
	if n.rat != nil {
		if len(n.rat.Num().Bits())*64 > maxDigits*4 || len(n.rat.Denom().Bits())*64 > maxDigits*4 {
			return Number{}, ErrOverflow
		}
		return n, nil
	}
	if math.IsInf(n.float, 0) {
		return Number{}, ErrOverflow
	}
	if math.IsNaN(n.float) {
		return Number{}, ErrDomain
	}
	return n, nil
}

func both(a, b Number, exact func(x, y *big.Rat) *big.Rat, inexact func(x, y float64) float64) (Number, error) {
	if a.rat != nil && b.rat != nil {
		return checked(Number{rat: exact(a.rat, b.rat)})
	}
	return checked(Float(inexact(a.Float64(), b.Float64())))
}

// Add is a + b.
func Add(a, b Number) (Number, error) {
	return both(a, b, func(x, y *big.Rat) *big.Rat { return new(big.Rat).Add(x, y) }, func(x, y float64) float64 { return x + y })
}

// Sub is a − b.
func Sub(a, b Number) (Number, error) {
	return both(a, b, func(x, y *big.Rat) *big.Rat { return new(big.Rat).Sub(x, y) }, func(x, y float64) float64 { return x - y })
}

// Mul is a × b.
func Mul(a, b Number) (Number, error) {
	return both(a, b, func(x, y *big.Rat) *big.Rat { return new(big.Rat).Mul(x, y) }, func(x, y float64) float64 { return x * y })
}

// Div is a ÷ b.
func Div(a, b Number) (Number, error) {
	if b.IsZero() {
		return Number{}, ErrDivisionByZero
	}
	return both(a, b, func(x, y *big.Rat) *big.Rat { return new(big.Rat).Quo(x, y) }, func(x, y float64) float64 { return x / y })
}

// Neg is −a.
func Neg(a Number) Number {
	if a.rat != nil {
		return Number{rat: new(big.Rat).Neg(a.rat)}
	}
	return Float(-a.float)
}

// Percent is a ÷ 100.
func Percent(a Number) Number {
	n, _ := Div(a, Int(100))
	return n
}

// Pow is a ^ b: exact for an exact base and a whole exponent.
func Pow(a, b Number) (Number, error) {
	if a.rat != nil && b.rat != nil && b.rat.IsInt() {
		exponent := b.rat.Num()
		if !exponent.IsInt64() || exponent.Int64() > 1<<20 || exponent.Int64() < -(1<<20) {
			return Number{}, ErrOverflow
		}
		e := exponent.Int64()
		if a.rat.Sign() == 0 && e < 0 {
			return Number{}, ErrDivisionByZero
		}
		// a cheap bound before the work: the result's bits are about e times the base's
		bits := int64(max(a.rat.Num().BitLen(), a.rat.Denom().BitLen()))
		if bits > 1 && abs64(e)*bits > maxDigits*4*64 {
			return Number{}, ErrOverflow
		}
		power := big.NewInt(abs64(e))
		num := new(big.Int).Exp(a.rat.Num(), power, nil)
		den := new(big.Int).Exp(a.rat.Denom(), power, nil)
		if e < 0 {
			num, den = den, num
		}
		return checked(Number{rat: new(big.Rat).SetFrac(num, den)})
	}
	base, exponent := a.Float64(), b.Float64()
	if base < 0 && exponent != math.Trunc(exponent) {
		return Number{}, ErrDomain
	}
	if base == 0 && exponent < 0 {
		return Number{}, ErrDivisionByZero
	}
	return checked(Float(math.Pow(base, exponent)))
}

// Sqrt is √a: exact where a is the square of a rational.
func Sqrt(a Number) (Number, error) {
	if a.Sign() < 0 {
		return Number{}, ErrDomain
	}
	if a.rat != nil {
		num, numExact := isqrt(a.rat.Num())
		den, denExact := isqrt(a.rat.Denom())
		if numExact && denExact {
			return Number{rat: new(big.Rat).SetFrac(num, den)}, nil
		}
	}
	return checked(Float(math.Sqrt(a.Float64())))
}

// isqrt is the integer root of n and whether it is exact.
func isqrt(n *big.Int) (*big.Int, bool) {
	root := new(big.Int).Sqrt(n)
	return root, new(big.Int).Mul(root, root).Cmp(n) == 0
}

func abs64(n int64) int64 {
	if n < 0 {
		return -n
	}
	return n
}

// Inexact applies a function of the reals (the trigonometry, logarithms).
func Inexact(a Number, f func(float64) float64) (Number, error) {
	return checked(Float(f(a.Float64())))
}

// Cbrt is ∛a: exact where a is the cube of a rational.
func Cbrt(a Number) (Number, error) {
	if a.rat != nil {
		num, numExact := icbrt(a.rat.Num())
		den, denExact := icbrt(a.rat.Denom())
		if numExact && denExact {
			return Number{rat: new(big.Rat).SetFrac(num, den)}, nil
		}
	}
	return checked(Float(math.Cbrt(a.Float64())))
}

// icbrt is the integer cube root of n (of either sign) and whether it is
// exact.
func icbrt(n *big.Int) (*big.Int, bool) {
	negative := n.Sign() < 0
	abs := new(big.Int).Abs(n)
	guess := big.NewInt(int64(math.Round(math.Cbrt(func() float64 { f, _ := new(big.Float).SetInt(abs).Float64(); return f }()))))
	for _, delta := range []int64{0, -1, 1} {
		root := new(big.Int).Add(guess, big.NewInt(delta))
		if new(big.Int).Exp(root, big.NewInt(3), nil).Cmp(abs) == 0 {
			if negative {
				root.Neg(root)
			}
			return root, true
		}
	}
	return nil, false
}

// Integral is a rounded to a whole number: "floor" down, "ceil" up, "round"
// half away from zero.
func Integral(how string, a Number) Number {
	if a.rat == nil {
		switch how {
		case "floor":
			return Float(math.Floor(a.float))
		case "ceil":
			return Float(math.Ceil(a.float))
		}
		return Float(math.Round(a.float))
	}
	mode := decimalx.HalfUp
	switch how {
	case "floor":
		mode = decimalx.Floor
	case "ceil":
		mode = decimalx.Ceiling
	}
	d, err := decimalx.Places(0, mode).FromRat(a.rat)
	if err != nil {
		return a // past 10,000 digits: a whole number typed
	}
	return Number{rat: d.Rat()}
}

// whole is n as an integer, where it is one.
func whole(n Number) (*big.Int, bool) {
	if n.rat == nil || !n.rat.IsInt() {
		return nil, false
	}
	return new(big.Int).Set(n.rat.Num()), true
}

// applyWord applies a word operator: a mod b (the remainder of the
// division rounded down, of any rationals), a gcd b and a lcm b (of whole
// numbers), a ncr b and a npr b (combinations and permutations of whole
// numbers, 0 ≤ b ≤ a ≤ 100000).
func applyWord(op string, a, b Number) (Number, error) {
	if op == "mod" {
		if b.IsZero() {
			return Number{}, ErrDivisionByZero
		}
		if a.rat == nil || b.rat == nil {
			return checked(Float(a.Float64() - b.Float64()*math.Floor(a.Float64()/b.Float64())))
		}
		quotient, _ := Div(a, b)
		floor := Integral("floor", quotient)
		product, _ := Mul(b, floor)
		return Sub(a, product)
	}
	x, xWhole := whole(a)
	y, yWhole := whole(b)
	if !xWhole || !yWhole {
		return Number{}, ErrDomain
	}
	switch op {
	case "gcd":
		return Number{rat: new(big.Rat).SetInt(new(big.Int).GCD(nil, nil, new(big.Int).Abs(x), new(big.Int).Abs(y)))}, nil
	case "lcm":
		if x.Sign() == 0 || y.Sign() == 0 {
			return Int(0), nil
		}
		gcd := new(big.Int).GCD(nil, nil, new(big.Int).Abs(x), new(big.Int).Abs(y))
		lcm := new(big.Int).Abs(new(big.Int).Mul(x, y))
		return Number{rat: new(big.Rat).SetInt(lcm.Quo(lcm, gcd))}, nil
	case "ncr", "npr":
		if x.Sign() < 0 || y.Sign() < 0 || y.Cmp(x) > 0 {
			return Number{}, ErrDomain
		}
		if !x.IsInt64() || x.Int64() > 100000 {
			return Number{}, ErrOverflow
		}
		n, k := x.Int64(), y.Int64()
		if op == "ncr" {
			return checked(Number{rat: new(big.Rat).SetInt(new(big.Int).Binomial(n, k))})
		}
		result := big.NewInt(1)
		for i := n - k + 1; i <= n; i++ {
			result.Mul(result, big.NewInt(i))
		}
		return checked(Number{rat: new(big.Rat).SetInt(result)})
	}
	return Number{}, ErrSyntax
}
