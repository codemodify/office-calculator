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
// leave it to the number: 1 ÷ 3 is 0.333333333333.
const autoPlaces = 12

// maxIntegerDigits is the widest whole part written out; past it a number
// is written in scientific notation, 1.23456789012e+30.
const maxIntegerDigits = 21

// Format writes n for the display: places decimals (rounded half away from
// zero), or with places < 0 as many as it needs up to autoPlaces, trailing
// zeros dropped; grouped in thousands with grouping.
func Format(n Number, places int, grouping bool) string {
	return FormatRounded(n, places, calcapi.RoundHalfUp, grouping)
}

// FormatRounded is Format rounding to places as rounding says
// (calcapi.Round*): half away from zero, away from zero, toward zero, or
// half to even. goframework's decimals round, write the places and group
// the thousands; a whole part wider than maxIntegerDigits is written in
// scientific notation, as a float64.
func FormatRounded(n Number, places int, rounding string, grouping bool) string {
	r := n.rat
	if r == nil {
		f := n.float
		if math.Abs(f) >= 1e21 || f != 0 && math.Abs(f) < 1e-12 && places < 0 {
			return scientific(f)
		}
		// through the decimal the float stands for
		r = new(big.Rat).SetFloat64(roundTo15(f))
	}
	if wide(r) {
		return scientific(ratFloat(r))
	}
	notation := decimalx.Notation{}
	if grouping {
		notation.Group = ","
	}
	if places >= 0 {
		d, err := decimalx.Places(places, modeOf(rounding)).FromRat(r)
		if err != nil {
			return scientific(ratFloat(r))
		}
		if rounded := d.Rat(); wide(rounded) {
			return scientific(ratFloat(rounded))
		}
		return notation.Format(d, decimalx.Exact)
	}
	d, err := decimalx.Places(autoPlaces, decimalx.HalfUp).FromRat(r)
	if err != nil || d.IsZero() && r.Sign() != 0 {
		// smaller than the decimals shown: 1e-15 is not 0
		return scientific(ratFloat(r))
	}
	return notation.Format(d.Trim(), decimalx.Exact)
}

// wide says r's whole part, its minus included, is wider than
// maxIntegerDigits + 1 characters.
func wide(r *big.Rat) bool {
	if r.IsInt() {
		return len(r.Num().String()) > maxIntegerDigits+1
	}
	return len(new(big.Int).Quo(r.Num(), r.Denom()).String()) > maxIntegerDigits+1
}

func ratFloat(r *big.Rat) float64 {
	f, _ := r.Float64()
	return f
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

// scientific writes f in at most 12 significant digits and an exponent.
func scientific(f float64) string {
	text := strconv.FormatFloat(f, 'e', 11, 64)
	mantissa, exponent, _ := strings.Cut(text, "e")
	return trim(mantissa) + "e" + exponent
}

// trim drops a decimal part's trailing zeros, and its point when nothing is
// left of it.
func trim(text string) string {
	if !strings.Contains(text, ".") {
		return text
	}
	return strings.TrimSuffix(strings.TrimRight(text, "0"), ".")
}

// group puts thousands separators into a number's whole part.
func group(text string) string {
	sign := ""
	if strings.HasPrefix(text, "-") {
		sign, text = "-", text[1:]
	}
	if strings.ContainsAny(text, "e") {
		return sign + text
	}
	whole, fraction, hasFraction := strings.Cut(text, ".")
	var out strings.Builder
	for index, digit := range whole {
		if index > 0 && (len(whole)-index)%3 == 0 {
			out.WriteByte(',')
		}
		out.WriteRune(digit)
	}
	if hasFraction {
		out.WriteByte('.')
		out.WriteString(fraction)
	}
	return sign + out.String()
}

// Shown is a number as the display shows it: − for its minus (an
// exponent's stays as written, 1e-15).
func Shown(text string) string {
	if strings.HasPrefix(text, "-") {
		return "−" + text[1:]
	}
	return text
}
