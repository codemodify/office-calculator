package engine

import "github.com/codemodify/office-calculator/calcapi"

// keyOf is a key of a keypad.
func keyOf(id, label, title, kind string, keys ...string) calcapi.Key {
	return calcapi.Key{ID: id, Label: label, Title: title, Kind: kind, Keys: keys}
}

func digitKey(d string) calcapi.Key { return keyOf(d, d, d, calcapi.KindDigit, d) }

// The keys every expression keypad has, in its last four columns: the
// memory, the clearing keys and the four operations.
func standardRows(memory bool) [][]calcapi.Key {
	rows := [][]calcapi.Key{
		{
			keyOf(calcapi.KeyClear, "AC", "Clear all", calcapi.KindControl, "Escape"),
			keyOf(calcapi.KeyBack, "⌫", "Delete the last digit", calcapi.KindControl, "Backspace"),
			keyOf(calcapi.KeyPercent, "%", "Percent: 200 + 10% is 220", calcapi.KindOperator, "%"),
			keyOf(calcapi.KeyDivide, "÷", "Divide", calcapi.KindOperator, "/"),
		},
		{digitKey("7"), digitKey("8"), digitKey("9"), keyOf(calcapi.KeyMultiply, "×", "Multiply", calcapi.KindOperator, "*", "x")},
		{digitKey("4"), digitKey("5"), digitKey("6"), keyOf(calcapi.KeySubtract, "−", "Subtract", calcapi.KindOperator, "-")},
		{digitKey("1"), digitKey("2"), digitKey("3"), keyOf(calcapi.KeyAdd, "+", "Add", calcapi.KindOperator, "+")},
		{
			keyOf(calcapi.KeyNegate, "±", "Change the sign", calcapi.KindFunction, "F9"),
			digitKey("0"),
			keyOf(calcapi.KeyPoint, ".", "Decimal point", calcapi.KindDigit, ".", ","),
			keyOf(calcapi.KeyEquals, "=", "Work it out", calcapi.KindEquals, "=", "Enter"),
		},
	}
	if memory {
		rows = append([][]calcapi.Key{{
			keyOf(calcapi.KeyMemClear, "MC", "Clear the memory", calcapi.KindMemory, "Ctrl+l"),
			keyOf(calcapi.KeyMemRecall, "MR", "Recall the memory", calcapi.KindMemory, "Ctrl+r"),
			keyOf(calcapi.KeyMemSub, "M−", "Take the value from the memory", calcapi.KindMemory, "Ctrl+q"),
			keyOf(calcapi.KeyMemAdd, "M+", "Add the value to the memory", calcapi.KindMemory, "Ctrl+p"),
		}}, rows...)
	}
	return rows
}

// withFunctions puts columns of function keys before the standard ones,
// row by row.
func withFunctions(functions [][]calcapi.Key) calcapi.Keypad {
	standard := standardRows(true)
	keypad := calcapi.Keypad{Columns: len(functions[0]) + 4}
	for index, row := range standard {
		keypad.Rows = append(keypad.Rows, append(append([]calcapi.Key{}, functions[index]...), row...))
	}
	return keypad
}

// newSimple is the everyday calculator: the four operations and percent,
// with the memory.
func newSimple(core *Core) Tab {
	return newExpression(core, calcapi.Mode{
		ID: calcapi.ModeSimple, Title: "Simple", Summary: "Everyday sums: + − × ÷, %, parentheses, typed as you would write them",
		Keypad: calcapi.Keypad{Columns: 5, Rows: [][]calcapi.Key{
			{
				keyOf(calcapi.KeyMemClear, "MC", "Clear the memory", calcapi.KindMemory, "Ctrl+l"),
				keyOf(calcapi.KeyMemRecall, "MR", "Recall the memory", calcapi.KindMemory, "Ctrl+r"),
				keyOf(calcapi.KeyMemSub, "M−", "Take the value from the memory", calcapi.KindMemory, "Ctrl+q"),
				keyOf(calcapi.KeyMemAdd, "M+", "Add the value to the memory", calcapi.KindMemory, "Ctrl+p"),
				keyOf(calcapi.KeyBack, "⌫", "Delete the last digit", calcapi.KindControl, "Backspace"),
			},
			{
				keyOf(calcapi.KeyClear, "AC", "Clear all", calcapi.KindControl, "Escape"),
				keyOf(calcapi.KeyOpen, "(", "Open a parenthesis", calcapi.KindFunction, "("),
				keyOf(calcapi.KeyClose, ")", "Close a parenthesis", calcapi.KindFunction, ")"),
				keyOf(calcapi.KeyPercent, "%", "Percent: 200 + 10% is 220", calcapi.KindOperator, "%"),
				keyOf(calcapi.KeyDivide, "÷", "Divide", calcapi.KindOperator, "/"),
			},
			{digitKey("7"), digitKey("8"), digitKey("9"),
				keyOf(calcapi.KeySqrt, "√", "Square root", calcapi.KindFunction, "@"),
				keyOf(calcapi.KeyMultiply, "×", "Multiply", calcapi.KindOperator, "*", "x")},
			{digitKey("4"), digitKey("5"), digitKey("6"),
				keyOf(calcapi.KeySquare, "x²", "Square", calcapi.KindFunction, "q"),
				keyOf(calcapi.KeySubtract, "−", "Subtract", calcapi.KindOperator, "-")},
			{digitKey("1"), digitKey("2"), digitKey("3"),
				keyOf(calcapi.KeyInverse, "1/x", "Reciprocal", calcapi.KindFunction, "r"),
				keyOf(calcapi.KeyAdd, "+", "Add", calcapi.KindOperator, "+")},
			{
				keyOf(calcapi.KeyNegate, "±", "Change the sign", calcapi.KindFunction, "F9"),
				digitKey("0"),
				keyOf(calcapi.KeyDoubleZero, "00", "Two zeros", calcapi.KindDigit),
				keyOf(calcapi.KeyPoint, ".", "Decimal point", calcapi.KindDigit, ".", ","),
				keyOf(calcapi.KeyEquals, "=", "Work it out", calcapi.KindEquals, "=", "Enter"),
			},
		}},
	})
}

// newScience is the scientific calculator: the trigonometry, logarithms,
// powers and roots, the constants.
func newScience(core *Core) Tab {
	tab := newExpression(core, calcapi.Mode{
		ID: calcapi.ModeScience, Title: "Science", Summary: "Trigonometry, logarithms, powers and roots, π and e",
		Keypad: withFunctions([][]calcapi.Key{
			{
				keyOf(calcapi.KeyAngle, "DEG", "Angles in degrees or radians", calcapi.KindControl, "Ctrl+d"),
				keyOf(calcapi.KeyOpen, "(", "Open a parenthesis", calcapi.KindFunction, "("),
				keyOf(calcapi.KeyClose, ")", "Close a parenthesis", calcapi.KindFunction, ")"),
			},
			{
				keyOf(calcapi.KeySin, "sin", "Sine", calcapi.KindFunction, "s"),
				keyOf(calcapi.KeyCos, "cos", "Cosine", calcapi.KindFunction, "o"),
				keyOf(calcapi.KeyTan, "tan", "Tangent", calcapi.KindFunction, "t"),
			},
			{
				keyOf(calcapi.KeyAsin, "sin⁻¹", "Arcsine", calcapi.KindFunction, "S"),
				keyOf(calcapi.KeyAcos, "cos⁻¹", "Arccosine", calcapi.KindFunction, "O"),
				keyOf(calcapi.KeyAtan, "tan⁻¹", "Arctangent", calcapi.KindFunction, "T"),
			},
			{
				keyOf(calcapi.KeySquare, "x²", "Square", calcapi.KindFunction, "q"),
				keyOf(calcapi.KeyCube, "x³", "Cube", calcapi.KindFunction),
				keyOf(calcapi.KeyPower, "xʸ", "Power", calcapi.KindFunction, "^"),
			},
			{
				keyOf(calcapi.KeySqrt, "√", "Square root", calcapi.KindFunction, "@"),
				keyOf(calcapi.KeyCbrt, "∛", "Cube root", calcapi.KindFunction),
				keyOf(calcapi.KeyInverse, "1/x", "Reciprocal", calcapi.KindFunction, "r"),
			},
			{
				keyOf(calcapi.KeyLn, "ln", "Natural logarithm", calcapi.KindFunction, "n"),
				keyOf(calcapi.KeyLog, "log", "Logarithm in base 10", calcapi.KindFunction, "l"),
				keyOf(calcapi.KeyExp, "eˣ", "e to the power", calcapi.KindFunction),
			},
		}),
	})
	// the constants and the rest, in a last row
	tab.info.Keypad.Rows = append(tab.info.Keypad.Rows, []calcapi.Key{
		keyOf(calcapi.KeySinh, "sinh", "Hyperbolic sine", calcapi.KindFunction, "h"),
		keyOf(calcapi.KeyCosh, "cosh", "Hyperbolic cosine", calcapi.KindFunction),
		keyOf(calcapi.KeyTanh, "tanh", "Hyperbolic tangent", calcapi.KindFunction),
		keyOf(calcapi.KeyTenX, "10ˣ", "10 to the power", calcapi.KindFunction),
		keyOf(calcapi.KeyPi, "π", "Pi", calcapi.KindFunction, "p"),
		keyOf(calcapi.KeyE, "e", "Euler's number", calcapi.KindFunction, "e"),
		keyOf(calcapi.KeyFactorial, "n!", "Factorial", calcapi.KindFunction, "!"),
	})
	tab.fill = func(state *calcapi.State, _ Number, _ bool) {
		if core.settings.Degrees {
			state.Indicators = append(state.Indicators, "DEG")
		} else {
			state.Indicators = append(state.Indicators, "RAD")
		}
	}
	return tab
}

// KeyFor is the ID of the key a keyboard's key presses, named as
// calcapi.Key.Keys names them; "" for none.
func KeyFor(keypad calcapi.Keypad, name string) string {
	for _, row := range keypad.Rows {
		for _, key := range row {
			for _, binding := range key.Keys {
				if binding == name {
					return key.ID
				}
			}
		}
	}
	return ""
}

// ModeFor is the ID of the tab a keyboard's key shows; "" for none.
func ModeFor(modes []calcapi.Mode, name string) string {
	for _, mode := range modes {
		for _, binding := range mode.Keys {
			if binding == name {
				return mode.ID
			}
		}
	}
	return ""
}
