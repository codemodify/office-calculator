package main

import (
	"strconv"
	"strings"

	"github.com/codemodify/office-calculator/calcapi"
	ui "goframework.io/terminal-ui"
	widgets "goframework.io/terminal-ui-widgets"
)

// display is the calculator's screen: the status (M, GT, the tab's
// indicators, how the connection stands or the renderers connected), the
// expression typed, the value three rows high (widgets.Digits: scaled by
// the terminal, or in its font of box-drawing lines), or in a line of text
// where it does not fit, and the tab's readouts under it. It
// takes the focus, so that text pasted into the terminal is typed into the
// calculator, and holds the keypad's keys (view.bindKeys).
type display struct {
	ui.Node
	state     calcapi.State
	value     *widgets.Digits
	link      string // how the connection stands, "" once connected (link.StatusText)
	linkWrong bool   // and whether that is a problem
	paste     func(text string)
}

func newDisplay(paste func(string)) *display {
	made := &display{paste: paste, link: "connecting…"}
	made.value = widgets.NewDigits("")
	made.value.SetAlign(ui.End)
	made.value.SetBold(true)
	made.Add(made.value)
	made.SetFocusable(true)
	made.SetTabStop(true)
	made.SetSelectable(true)
	return made
}

func (thisRef *display) set(state calcapi.State) {
	grown := len(state.Readouts) != len(thisRef.state.Readouts)
	thisRef.state = state
	value := state.Display
	if state.Approximate {
		value = "≈" + value
	}
	thisRef.value.SetText(value)
	if grown {
		thisRef.Relayout()
	}
	thisRef.Invalidate()
}

// setLink shows how the connection stands (link.StatusText's words).
func (thisRef *display) setLink(text string, problem bool) {
	thisRef.link, thisRef.linkWrong = text, problem
	thisRef.Invalidate()
}

// The display's rows: the status, the expression, three of big digits, the
// error's; the readouts under them.
const displayRows = 6

func (thisRef *display) Measure(constraints ui.Constraints) ui.Size {
	return constraints.Constrain(ui.Size{Width: 34, Height: displayRows + len(thisRef.state.Readouts)})
}

// Arrange puts the value in its three rows, under the status and the
// expression.
func (thisRef *display) Arrange(content ui.Rect) {
	ui.Place(thisRef.value, ui.Rect{X: content.X, Y: content.Y + 2, Width: content.Width, Height: min(3, max(content.Height-2, 0))})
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
	case thisRef.link != "" && thisRef.linkWrong:
		status = "● " + thisRef.link
		if painter.Width(status) > width {
			status = painter.Model().Truncate(thisRef.link, width, "…")
		}
		painter.Text(max(width-painter.Width(status), 0), 0, status, theme.Error)
	case thisRef.link != "":
		painter.Text(max(width-painter.Width(thisRef.link), 0), 0, thisRef.link, muted)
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
