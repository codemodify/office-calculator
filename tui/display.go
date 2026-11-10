package main

import (
	"strconv"
	"strings"

	"github.com/codemodify/office-calculator/calcapi"
	"goframework.io/terminal-colors"
	ui "goframework.io/terminal-ui"
)

// display is the calculator's screen: the status (M, GT, the tab's
// indicators, the renderers connected), the expression typed, the value
// three rows high (scaled by the terminal, or in big digits), or in a line
// of text where it does not fit, and the tab's readouts under it. It
// takes the focus, so that text pasted into the terminal is typed into the
// calculator, and holds the keypad's keys (view.bindKeys).
type display struct {
	ui.Node
	state     calcapi.State
	connected bool
	known     bool // a connection was made, or ended: before, it is being made
	paste     func(text string)
}

func newDisplay(paste func(string)) *display {
	made := &display{paste: paste}
	made.SetFocusable(true)
	made.SetTabStop(true)
	made.SetSelectable(true)
	return made
}

func (thisRef *display) set(state calcapi.State) {
	grown := len(state.Readouts) != len(thisRef.state.Readouts)
	thisRef.state = state
	if grown {
		thisRef.Relayout()
	}
	thisRef.Invalidate()
}

func (thisRef *display) setConnected(connected bool) {
	thisRef.connected, thisRef.known = connected, true
	thisRef.Invalidate()
}

// The display's rows: the status, the expression, three of big digits, the
// error's; the readouts under them.
const displayRows = 6

func (thisRef *display) Measure(constraints ui.Constraints) ui.Size {
	return constraints.Constrain(ui.Size{Width: 34, Height: displayRows + len(thisRef.state.Readouts)})
}

func (thisRef *display) Paint(painter *ui.Painter) {
	theme := painter.Theme()
	width := painter.Size().Width
	state := thisRef.state
	muted, accent, text := theme.Muted, theme.Accent, theme.Text

	// the status: what a desk calculator's LCD shows in its top row, the
	// memory's and GT's values at the left, the other marks at the right
	var left, right []string
	if state.Memory != "" {
		left = append(left, "M "+state.Memory)
	}
	if state.GrandTotal != "" && state.GrandTotal != "0" {
		left = append(left, "GT "+state.GrandTotal)
	}
	for _, mark := range state.Indicators {
		if mark != "M" && mark != "GT" {
			right = append(right, mark)
		}
	}
	painter.Text(0, 0, strings.Join(left, "  "), accent)
	status := strings.Join(right, "  ")
	switch {
	case !thisRef.known:
		status = "connecting…"
		painter.Text(max(width-painter.Width(status), 0), 0, status, muted)
	case !thisRef.connected:
		status = "● office-calculatord is not running"
		painter.Text(max(width-painter.Width(status), 0), 0, status, theme.Error)
	default:
		if state.Clients > 1 {
			status = "● " + strconv.Itoa(state.Clients) + " UIs  " + status
		}
		painter.Text(max(width-painter.Width(status), 0), 0, status, muted)
	}

	// the expression, its end in sight
	expression := state.Expression
	if w := painter.Width(expression); w > width {
		expression = painter.Model().TruncateStart(expression, width, "…")
	}
	painter.Text(max(width-painter.Width(expression), 0), 1, expression, muted)

	// the value: three rows high where the terminal scales text (kitty)
	// and it fits; else in big digits where they have its characters and
	// it fits; else in a line of bold text (a base's letters, an
	// exponent's e)
	value := state.Display
	if state.Approximate {
		value = "≈" + value
	}
	style := text
	style.Attributes |= colors.Bold
	if scaled := painter.Width(value) * 3; painter.ScalesText() && scaled <= width {
		painter.ScaledText(width-scaled, 2, value, style, 3)
	} else if rows, ok := big(value); ok && painter.Width(rows[0]) <= width {
		for y, row := range rows {
			painter.Text(width-painter.Width(row), 2+y, row, style)
		}
	} else {
		if w := painter.Width(value); w > width {
			value = painter.Model().TruncateStart(value, width, "…")
		}
		painter.Text(max(width-painter.Width(value), 0), 3, value, style)
	}
	if state.Error != "" {
		painter.Text(max(width-painter.Width(state.Error), 0), 5, state.Error, theme.Error)
	}

	// the readouts: a label at the left, its value at the right
	for index, readout := range state.Readouts {
		y := displayRows + index
		label := readout.Label
		value := readout.Value
		room := max(width-painter.Width(label)-2, 1)
		if painter.Width(value) > room {
			value = painter.Model().TruncateStart(value, room, "…")
		}
		painter.Text(0, y, label, muted)
		painter.Text(max(width-painter.Width(value), 0), y, value, text)
	}
}

func (thisRef *display) Handle(event ui.Event) bool {
	if paste, ok := event.(ui.Paste); ok {
		thisRef.paste(paste.Text)
		return true
	}
	return false
}

// glyphs are the big digits, three rows each, drawn with the box lines.
var glyphs = map[rune][3]string{
	'0': {"┌─┐", "│ │", "└─┘"},
	'1': {" ╶┐", "  │", "  ╵"},
	'2': {"╶─┐", "┌─┘", "└─╴"},
	'3': {"╶─┐", " ─┤", "╶─┘"},
	'4': {"╷ ╷", "└─┤", "  ╵"},
	'5': {"┌─╴", "└─┐", "╶─┘"},
	'6': {"┌─╴", "├─┐", "└─┘"},
	'7': {"╶─┐", "  │", "  ╵"},
	'8': {"┌─┐", "├─┤", "└─┘"},
	'9': {"┌─┐", "└─┤", "╶─┘"},
	'.': {" ", " ", "."},
	',': {" ", " ", ","},
	'−': {"   ", "╶─╴", "   "},
	'≈': {"   ", "≈  ", "   "},
}

// big is text in the big digits; false where it holds a character they
// have none for (an exponent's e).
func big(text string) ([3]string, bool) {
	var rows [3]string
	for _, r := range text {
		glyph, ok := glyphs[r]
		if !ok {
			return rows, false
		}
		for y := range rows {
			rows[y] += glyph[y]
		}
	}
	return rows, true
}
