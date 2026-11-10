package engine

import (
	"math"
	"math/big"
	"strconv"
	"strings"

	"github.com/codemodify/office-calculator/calcapi"
	decimalx "goframework.io/xtend-decimal"
)

// autoPlaces is how many decimals a number shows at most when the settings
// leave it to the number: 1 ÷ 3 is 0.333333333333. It is also the most
// digits written before an exponent: 1.23456789012e+30.
const autoPlaces = 12

// displayWidth is the most characters a whole part is written with, a
// minus being one of them (the calculator's own rule): past it a number is
// written with an exponent, 1.23456789012e+30. A positive exact number has
// 22 digits, a negative one 21 and its minus; a float64, whose digits past
// the 15th mean nothing, 21 either way.
const displayWidth = 22

// display is how the display writes a number: its whole part grouped in
// thousands where the settings say so, and an exponent past displayWidth
// (WholeDigits, set for each number) with at most autoPlaces digits before
// it, trailing zeros left out.
var display = decimalx.Notation{Exponent: "e", ExponentPlus: true, MantissaDigits: autoPlaces}

// thousands groups a number as written or typed, its sign, point, decimals
// and exponent left as they are: "12345." is "12,345.".
var thousands = decimalx.Notation{Group: ","}

// Format writes n for the display: places decimals (rounded half away from
// zero), or with places < 0 as many as it needs up to autoPlaces, trailing
// zeros dropped; grouped in thousands with grouping.
func Format(n Number, places int, grouping bool) string {
	return FormatRounded(n, places, calcapi.RoundHalfUp, grouping)
}

// FormatRounded is Format rounding to places as rounding says
// (calcapi.Round*): half away from zero, away from zero, toward zero, or
// half to even. goframework's decimals round, group the thousands and write
// a whole part wider than displayWidth with an exponent, its digits rounded
// as rounding says.
func FormatRounded(n Number, places int, rounding string, grouping bool) string {
	r, float := n.rat, n.rat == nil
	if float {
		// through the decimal the float stands for
		r = new(big.Rat).SetFloat64(roundTo15(n.float))
	}
	notation := display
	if grouping {
		notation.Group = ","
	}
	notation.WholeDigits = displayWidth
	if float || r.Sign() < 0 {
		notation.WholeDigits--
	}
	if places >= 0 {
		in := decimalx.Places(places, modeOf(rounding))
		d, err := in.FromRat(r)
		if err != nil {
			return beyond(notation, r)
		}
		return notation.Format(d, in)
	}
	d, err := decimalx.Places(autoPlaces, decimalx.HalfUp).FromRat(r)
	if err != nil {
		return beyond(notation, r)
	}
	if d.IsZero() && r.Sign() != 0 || float && n.float != 0 && math.Abs(n.float) < 1e-12 {
		// smaller than the decimals shown: 1e-15 is not 0
		notation.WholeDigits = 0 // every value with an exponent
		return beyond(notation, r)
	}
	// R7: as many decimals as the number needs, up to autoPlaces, is
	// rounding to the places and trimming here: through Digits of the
	// digits left, Format rounds nothing more but an exponent's digits, and
	// those half away from zero as the rest (an "at most n places"
	// Rounding is listed in xtend.md, not built).
	d = d.Trim()
	return notation.Format(d, decimalx.Digits(max(d.Precision(), 1), decimalx.HalfUp))
}

// beyond writes r with an exponent where notation says, rounded to
// autoPlaces digits: a number past the places shown, or past goframework's
// decimals (more than 10,000 digits, typed only: the operations end in
// ErrOverflow first), which it writes as the float it is near.
func beyond(notation decimalx.Notation, r *big.Rat) string {
	in := decimalx.Digits(autoPlaces, decimalx.HalfUp)
	d, err := in.FromRat(r)
	if err != nil {
		f, _ := r.Float64()
		return strconv.FormatFloat(f, 'g', autoPlaces, 64)
	}
	return notation.Format(d, in)
}

// roundingModes are goframework's modes for calcapi.Round*; any other is
// half away from zero.
var roundingModes = map[string]decimalx.Mode{
	calcapi.RoundHalfUp: decimalx.HalfUp,
	calcapi.RoundUp:     decimalx.AwayFromZero,
	calcapi.RoundDown:   decimalx.TowardZero,
	calcapi.RoundEven:   decimalx.HalfEven,
}

func modeOf(rounding string) decimalx.Mode {
	if mode, ok := roundingModes[rounding]; ok {
		return mode
	}
	return decimalx.HalfUp
}

// Round rounds n to places decimals (0 to whole numbers), as rounding says
// (calcapi.Round*; half away from zero for any other); the result is exact.
// A number past goframework's decimals (more than 10,000 digits, typed
// only: the operations end in ErrOverflow first) is left as it is.
func Round(n Number, places int, rounding string) Number {
	r := n.rat
	if r == nil {
		r = new(big.Rat).SetFloat64(roundTo15(n.float))
	}
	d, err := decimalx.Places(max(places, 0), modeOf(rounding)).FromRat(r)
	if err != nil {
		return Number{rat: r}
	}
	return Number{rat: d.Rat()}
}

// decimalText writes r with every decimal it has (12.5, -0.0625), and
// false where they do not end (1/3).
func decimalText(r *big.Rat) (string, bool) {
	d, err := decimalx.Exact.FromRat(r)
	if err != nil {
		return "", false
	}
	return decimalx.Notation{}.Format(d.Trim(), decimalx.Exact), true
}

// roundTo15 keeps the 15 significant digits a float64 holds for certain,
// so √2 × √2 shows 2, not 2.000000000000000444.
func roundTo15(f float64) float64 {
	rounded, err := strconv.ParseFloat(strconv.FormatFloat(f, 'g', 15, 64), 64)
	if err != nil {
		return f
	}
	return rounded
}

// Shown is a number as the display shows it: − for its minus (an
// exponent's stays as written, 1e-15).
func Shown(text string) string {
	if strings.HasPrefix(text, "-") {
		return "−" + text[1:]
	}
	return text
}
