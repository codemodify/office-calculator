package engine

import (
	"encoding/json"
	"math/big"
	"strings"

	"github.com/codemodify/office-calculator/calcapi"
)

// newMath is exact mathematics: the value as a fraction or a mixed number
// as well as a decimal, number theory (gcd, lcm, mod, prime factors),
// combinations, rounding to whole numbers, and equations solved exactly.
func newMath(core *Core) Tab {
	tab := newExpression(core, calcapi.Mode{
		ID: calcapi.ModeMath, Title: "Math",
		Summary: "Exact fractions, gcd, lcm, mod, prime factors, nCr and nPr, equations solved exactly",
		Keypad: withFunctions([][]calcapi.Key{
			{
				keyOf(calcapi.KeyFraction, "a b/c", "Show the value as a fraction, a mixed number or a decimal, in turn", calcapi.KindControl, "f"),
				keyOf(calcapi.KeyOpen, "(", "Open a parenthesis", calcapi.KindFunction, "("),
				keyOf(calcapi.KeyClose, ")", "Close a parenthesis", calcapi.KindFunction, ")"),
			},
			{
				keyOf(calcapi.KeyGCD, "gcd", "Greatest common divisor: 12 gcd 18 is 6", calcapi.KindOperator, "g"),
				keyOf(calcapi.KeyLCM, "lcm", "Least common multiple: 4 lcm 6 is 12", calcapi.KindOperator, "l"),
				keyOf(calcapi.KeyMod, "mod", "Remainder: 17 mod 5 is 2", calcapi.KindOperator, "m"),
			},
			{
				keyOf(calcapi.KeyNCR, "nCr", "Combinations: 10 C 3 is 120", calcapi.KindOperator, "C"),
				keyOf(calcapi.KeyNPR, "nPr", "Permutations: 10 P 3 is 720", calcapi.KindOperator, "P"),
				keyOf(calcapi.KeyFactorial, "n!", "Factorial", calcapi.KindFunction, "!"),
			},
			{
				keyOf(calcapi.KeyFloor, "⌊x⌋", "Round down to a whole number", calcapi.KindFunction),
				keyOf(calcapi.KeyCeil, "⌈x⌉", "Round up to a whole number", calcapi.KindFunction),
				keyOf(calcapi.KeyRound, "rnd", "Round to the nearest whole number", calcapi.KindFunction),
			},
			{
				keyOf(calcapi.KeySquare, "x²", "Square", calcapi.KindFunction, "q"),
				keyOf(calcapi.KeyPower, "xʸ", "Power", calcapi.KindFunction, "^"),
				keyOf(calcapi.KeySqrt, "√", "Square root", calcapi.KindFunction, "@"),
			},
			{
				keyOf(calcapi.KeyAbs, "|x|", "Absolute value", calcapi.KindFunction),
				keyOf(calcapi.KeyInverse, "1/x", "Reciprocal", calcapi.KindFunction, "r"),
				keyOf(calcapi.KeyPi, "π", "Pi", calcapi.KindFunction, "p"),
			},
		}),
	})
	view := &mathView{core: core, tab: tab}
	tab.keys = view.key
	tab.fill = view.fill
	tab.memo = view.snapshot
	tab.panel = &solver{core: core, equation: "quadratic", values: map[string]string{}}
	return tab
}

// mathView is how Math shows its value: a decimal, a fraction or a mixed
// number, and its readouts.
type mathView struct {
	core *Core
	tab  *Expression
	as   int // 0 a decimal, 1 a fraction, 2 a mixed number
}

func (thisRef *mathView) key(key string) bool {
	if key != calcapi.KeyFraction {
		return false
	}
	thisRef.as = (thisRef.as + 1) % 3
	switch thisRef.as {
	case 0:
		thisRef.tab.show = nil
	case 1:
		thisRef.tab.show = func(n Number) string { return thisRef.fraction(n, false) }
	case 2:
		thisRef.tab.show = func(n Number) string { return thisRef.fraction(n, true) }
	}
	return true
}

// fraction writes n as a fraction (7/2) or a mixed number (3 1/2); a
// number that is not exact as a decimal.
func (thisRef *mathView) fraction(n Number, mixed bool) string {
	if !n.Exact() || n.rat.IsInt() {
		return thisRef.core.Format(n)
	}
	num, den := new(big.Int).Set(n.rat.Num()), n.rat.Denom()
	if mixed && new(big.Int).Abs(num).Cmp(den) > 0 {
		sign := ""
		if num.Sign() < 0 {
			sign = "−"
			num.Neg(num)
		}
		whole, rest := new(big.Int).QuoRem(num, den, new(big.Int))
		return sign + groupInt(whole) + " " + rest.String() + "/" + den.String()
	}
	return Shown(num.String()) + "/" + den.String()
}

func groupInt(n *big.Int) string { return thousands.GroupDigits(n.String()) }

func (thisRef *mathView) fill(state *calcapi.State, value Number, ok bool) {
	state.Indicators = append(state.Indicators, []string{"DECIMAL", "FRACTION", "MIXED"}[thisRef.as])
	if !ok {
		return
	}
	core := thisRef.core
	if value.Exact() && !value.rat.IsInt() {
		state.Readouts = append(state.Readouts,
			calcapi.Readout{Label: "Fraction", Value: thisRef.fraction(value, false)},
			calcapi.Readout{Label: "Mixed", Value: thisRef.fraction(value, true)})
	}
	state.Readouts = append(state.Readouts, calcapi.Readout{Label: "Decimal", Value: Shown(FormatRounded(value, calcapi.Auto, core.settings.Rounding, core.settings.Grouping))})
	if percent, err := Mul(value, Int(100)); err == nil {
		state.Readouts = append(state.Readouts, calcapi.Readout{Label: "Percent", Value: core.Format(percent) + "%"})
	}
	if n, whole := whole(value); whole && n.Sign() > 0 {
		state.Readouts = append(state.Readouts, calcapi.Readout{Label: "Factors", Value: Factors(n)})
		prime := "no"
		if n.ProbablyPrime(20) {
			prime = "yes"
		}
		state.Readouts = append(state.Readouts, calcapi.Readout{Label: "Prime", Value: prime})
	}
}

// Factors is n's prime factorisation, 360 = 2³ · 3² · 5; trial division
// up to a million, a factor left over shown as it is (prime or not, said).
func Factors(n *big.Int) string {
	if n.Cmp(big.NewInt(1)) <= 0 {
		return n.String()
	}
	rest := new(big.Int).Set(n)
	var parts []string
	add := func(p *big.Int, power int) {
		part := p.String()
		if power > 1 {
			part += superscript(power)
		}
		parts = append(parts, part)
	}
	for p := int64(2); p <= 1_000_000; p++ {
		prime := big.NewInt(p)
		if new(big.Int).Mul(prime, prime).Cmp(rest) > 0 {
			break
		}
		power := 0
		for new(big.Int).Mod(rest, prime).Sign() == 0 {
			rest.Quo(rest, prime)
			power++
		}
		if power > 0 {
			add(prime, power)
		}
	}
	if rest.Cmp(big.NewInt(1)) > 0 {
		part := rest.String()
		if len(parts) > 0 || !rest.ProbablyPrime(20) {
			if !rest.ProbablyPrime(20) {
				part += " (not factored)"
			}
		}
		parts = append(parts, part)
	}
	return strings.Join(parts, " · ")
}

func superscript(n int) string {
	digits := []rune("⁰¹²³⁴⁵⁶⁷⁸⁹")
	var out []rune
	for _, d := range itoa(n) {
		out = append(out, digits[d-'0'])
	}
	return string(out)
}

// solver is Math's form: an equation (ax + b = 0, ax² + bx + c = 0, two
// equations in x and y), its coefficients, and its roots, exact where they
// can be (x = 3/4, x = −1 ± √2).
type solver struct {
	core     *Core
	equation string
	values   map[string]string
}

// solverFields are each equation's coefficients.
var solverFields = map[string][]string{
	"linear":    {"a", "b"},
	"quadratic": {"a", "b", "c"},
	"system":    {"a1", "b1", "c1", "a2", "b2", "c2"},
}

func (thisRef *solver) SetField(id, value string) error {
	if id == "equation" {
		if _, ok := solverFields[value]; ok {
			thisRef.equation = value
		}
		return nil
	}
	thisRef.values[id] = strings.TrimSpace(value)
	return nil
}

func (thisRef *solver) Act(id string, _ int) error {
	if id == "clear" {
		thisRef.values = map[string]string{}
	}
	return nil
}

func (thisRef *solver) coefficient(id string) (Number, string) {
	text := thisRef.values[id]
	if text == "" {
		return Int(0), ""
	}
	value, err := Evaluate(text, Options{})
	if err != nil {
		return Number{}, err.Error()
	}
	return value, ""
}

func (thisRef *solver) Panel() *calcapi.Panel {
	section := calcapi.Section{ID: "solve", Title: "Solve", Fields: []calcapi.Field{{
		ID: "equation", Label: "Equation", Kind: calcapi.FieldSelect, Value: thisRef.equation,
		Options: []calcapi.Option{
			{Value: "linear", Label: "ax + b = 0"},
			{Value: "quadratic", Label: "ax² + bx + c = 0"},
			{Value: "system", Label: "a₁x + b₁y = c₁, a₂x + b₂y = c₂"},
		},
	}}, Actions: []calcapi.Action{{ID: "clear", Label: "Clear"}}}
	coefficients := map[string]Number{}
	valid := true
	for _, id := range solverFields[thisRef.equation] {
		value, problem := thisRef.coefficient(id)
		section.Fields = append(section.Fields, calcapi.Field{
			ID: id, Label: strings.NewReplacer("1", "₁", "2", "₂").Replace(id), Kind: calcapi.FieldNumber,
			Value: thisRef.values[id], Placeholder: "0", Error: problem,
		})
		coefficients[id] = value
		valid = valid && problem == ""
	}
	if valid {
		section.Rows = thisRef.solve(coefficients)
	}
	section.Note = "Coefficients may be expressions: 1/3, 2√2, 3π"
	return &calcapi.Panel{Sections: []calcapi.Section{section}}
}

func (thisRef *solver) solve(k map[string]Number) []calcapi.Row {
	core := thisRef.core
	row := func(label string, n Number) calcapi.Row {
		return calcapi.Row{Label: label, Value: core.Format(n), Strong: true, Approximate: core.Rounded(n)}
	}
	text := func(label, value string) calcapi.Row { return calcapi.Row{Label: label, Value: value} }
	switch thisRef.equation {
	case "linear": // x = −b / a
		if k["a"].IsZero() {
			if k["b"].IsZero() {
				return []calcapi.Row{text("x", "any number")}
			}
			return []calcapi.Row{text("x", "no solution")}
		}
		x, _ := Div(Neg(k["b"]), k["a"])
		return []calcapi.Row{row("x", x), text("as a fraction", exactForm(x))}
	case "quadratic":
		a, b, c := k["a"], k["b"], k["c"]
		if a.IsZero() {
			thisRef.equation = "linear"
			defer func() { thisRef.equation = "quadratic" }()
			return thisRef.solve(map[string]Number{"a": b, "b": c})
		}
		bb, _ := Mul(b, b)
		ac, _ := Mul(a, c)
		ac4, _ := Mul(ac, Int(4))
		d, _ := Sub(bb, ac4)
		rows := []calcapi.Row{text("discriminant", core.Format(d))}
		twoA, _ := Mul(a, Int(2))
		vertex, _ := Div(Neg(b), twoA)
		if d.Sign() < 0 {
			root, _ := Sqrt(Neg(d))
			imaginary, _ := Div(root, twoA)
			return append(rows, text("x", "no real roots"),
				text("complex roots", core.Format(vertex)+" ± "+core.Format(imaginary)+"i"))
		}
		root, _ := Sqrt(d)
		share, _ := Div(root, twoA)
		x1, _ := Add(vertex, share)
		x2, _ := Sub(vertex, share)
		if d.IsZero() {
			return append(rows, row("x", x1), text("exactly", "x = "+exactForm(x1)))
		}
		rows = append(rows, row("x₁", x1), row("x₂", x2))
		if form, ok := surdForm(vertex, d, twoA); ok {
			rows = append(rows, text("exactly", "x = "+form))
		}
		return rows
	case "system": // Cramer's rule
		det := func(p, q, r, s Number) Number {
			ps, _ := Mul(p, s)
			qr, _ := Mul(q, r)
			out, _ := Sub(ps, qr)
			return out
		}
		d := det(k["a1"], k["b1"], k["a2"], k["b2"])
		if d.IsZero() {
			return []calcapi.Row{text("x, y", "no single solution: the equations are parallel or the same")}
		}
		x, _ := Div(det(k["c1"], k["b1"], k["c2"], k["b2"]), d)
		y, _ := Div(det(k["a1"], k["c1"], k["a2"], k["c2"]), d)
		return []calcapi.Row{row("x", x), row("y", y), text("exactly", "x = "+exactForm(x)+", y = "+exactForm(y))}
	}
	return nil
}

// exactForm writes an exact number as a fraction (−3/4), else as shown.
func exactForm(n Number) string {
	if !n.Exact() {
		return "≈ " + Shown(Format(n, calcapi.Auto, false))
	}
	if n.rat.IsInt() {
		return Shown(n.rat.Num().String())
	}
	return Shown(n.rat.Num().String()) + "/" + n.rat.Denom().String()
}

// surdForm writes p ± √d ÷ q exactly, the root simplified (x = −1 ± √2,
// x = (3 ± 2√5)/4); false where the coefficients are not exact.
func surdForm(p, d, q Number) (string, bool) {
	if !p.Exact() || !d.Exact() || !q.Exact() {
		return "", false
	}
	// √(n/m) = √(n·m)/m, and √(n·m) = k√r with r square-free
	inside := new(big.Int).Mul(d.rat.Num(), d.rat.Denom())
	k, r := squareOut(inside)
	// the root's share: k / (m · q)
	share := new(big.Rat).SetFrac(k, d.rat.Denom())
	share.Quo(share, q.rat)
	share.Abs(share)
	root := "√" + r.String()
	if r.Cmp(big.NewInt(1)) == 0 {
		return "", false // a rational root: the decimal rows say it
	}
	coefficient := ""
	if !(share.IsInt() && share.Num().Cmp(big.NewInt(1)) == 0) {
		if share.IsInt() {
			coefficient = share.Num().String()
		} else if share.Num().Cmp(big.NewInt(1)) == 0 {
			root = root + "/" + share.Denom().String()
		} else {
			coefficient = share.Num().String()
			root = root + "/" + share.Denom().String()
		}
	}
	if p.IsZero() {
		return "± " + coefficient + root, true
	}
	return exactForm(p) + " ± " + coefficient + root, true
}

// squareOut is n as k²·r, r square-free: k and r.
func squareOut(n *big.Int) (*big.Int, *big.Int) {
	k, r := big.NewInt(1), new(big.Int).Set(n)
	for p := int64(2); p <= 100_000; p++ {
		square := big.NewInt(p * p)
		if square.Cmp(r) > 0 {
			break
		}
		for new(big.Int).Mod(r, square).Sign() == 0 {
			r.Quo(r, square)
			k.Mul(k, big.NewInt(p))
		}
	}
	return k, r
}

// solverSaved is the form's values, kept.
type solverSaved struct {
	Equation string            `json:"equation"`
	Values   map[string]string `json:"values,omitempty"`
}

func (thisRef *solver) Save() json.RawMessage {
	data, _ := json.Marshal(solverSaved{Equation: thisRef.equation, Values: thisRef.values})
	return data
}

func (thisRef *solver) Restore(data json.RawMessage) {
	var saved solverSaved
	if len(data) == 0 || json.Unmarshal(data, &saved) != nil {
		return
	}
	if _, ok := solverFields[saved.Equation]; ok {
		thisRef.equation = saved.Equation
	}
	if saved.Values != nil {
		thisRef.values = saved.Values
	}
}
