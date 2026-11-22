package main

import (
	"slices"
	"strconv"

	"github.com/codemodify/office-calculator/calcapi"
	widgets "goframework.io/desktop-ui-widgets"
	"goframework.io/desktop-ui/layout"
	"goframework.io/desktop-ui/style"
)

// screen is the calculator's display, as a desk calculator's LCD: the
// indicators above (M, GT, DEC 2, 5/4, DEG, HEX, as the daemon gives them,
// and the UIs connected), the expression typed, the value in a large face,
// an error under it, then the readouts (a value in every base, a fraction,
// an item count) as lines of a label and a value.
//
// Its lines are labels in a text field's well (the look's field ground,
// border and corners, R16), the value semibold at 2.6 times the body
// text (Label.Scale, Label.Weight), each line too long cut at its start,
// its end (the latest typed, a number's last digits) kept in sight.
type screen struct {
	*widgets.FieldBox
	state     calcapi.State
	link      string // how the connection stands, "" once connected (link.StatusText)
	linkWrong bool   // and whether that is a problem

	indicators *widgets.FlexBox
	status     *widgets.Label
	expression *widgets.Label
	value      *widgets.Label
	problem    *widgets.Label
	readouts   *widgets.Grid
	shown      []string          // the indicators shown
	lines      []calcapi.Readout // the readouts shown
	values     []*widgets.Label  // their values
}

func newScreen() *screen {
	made := &screen{}
	made.indicators = widgets.NewRow().WithGap(12)
	made.status = widgets.NewLabel("")
	made.status.Tone = widgets.ToneMuted
	// the status at the row's end, whole: a long one ("can't reach the
	// daemon, retrying in 4s") wraps onto a second line in the room the
	// indicators leave, rather than being cut where the faces' words are
	// wider (GoFramework UI's; goframework R179); the window keeps its size
	made.status.Align, made.status.Wrap = style.AlignEnd, true
	top := widgets.NewGrid()
	top.ColGap = 12
	top.Cols = []widgets.Track{widgets.Auto(), widgets.Share(1)}
	top.Place(made.indicators, 0, 0).VAlign = layout.AlignStart
	top.Place(made.status, 0, 1)

	made.expression = endLabel(widgets.ToneMuted)
	made.value = endLabel(widgets.ToneNormal)
	made.value.Scale, made.value.Weight = 2.6, style.WeightSemibold
	made.problem = endLabel(widgets.ToneDanger)
	made.readouts = widgets.NewGrid()
	made.readouts.ColGap, made.readouts.RowGap = 12, 2
	made.readouts.Cols = []widgets.Track{widgets.Auto(), widgets.Flex(1)}

	lines := widgets.NewColumn(top, made.expression, made.value, made.problem, made.readouts).WithGap(4)
	made.link = "connecting…"
	// the well's own room is the look's, for a line of text: the display's
	// lines keep 12 from its edges, as they did in a Box
	room := widgets.NewBox(widgets.BackgroundNone, lines).WithPadding(8, 12, 8, 12)
	made.FieldBox = widgets.NewFieldBox(nil, room, nil)
	made.SetAccessibleName("Display")
	made.showStatus()
	return made
}

// endLabel is a line of the screen: at its right, cut at its start.
func endLabel(tone widgets.LabelTone) *widgets.Label {
	made := widgets.NewLabel("")
	made.Tone, made.Align, made.Truncate = tone, style.AlignEnd, widgets.TruncateStart
	return made
}

func (thisRef *screen) set(state calcapi.State) {
	thisRef.state = state
	thisRef.SetAccessibleName("Display: " + state.Display)
	if !slices.Equal(state.Indicators, thisRef.shown) {
		thisRef.shown = slices.Clone(state.Indicators)
		thisRef.indicators.ClearChildren()
		for _, indicator := range state.Indicators {
			label := widgets.NewLabel(indicator)
			label.Tone = widgets.ToneAccent
			if indicator == "OVF" || indicator == "E" {
				label.Tone = widgets.ToneDanger
			}
			thisRef.indicators.Add(label)
		}
		thisRef.indicators.RequestLayout()
	}
	thisRef.showStatus()
	thisRef.expression.SetText(state.Expression)
	value := state.Display
	if state.Approximate {
		value = "≈ " + value
	}
	thisRef.value.SetText(value)
	thisRef.problem.SetText(state.Error)
	if !sameReadouts(state.Readouts, thisRef.lines) {
		thisRef.readouts.ClearChildren()
		thisRef.readouts.Rows, thisRef.values = nil, nil
		for index, readout := range state.Readouts {
			label, shown := widgets.NewLabel(readout.Label), endLabel(widgets.ToneNormal)
			label.Tone = widgets.ToneMuted
			shown.Mono = readout.Mono
			thisRef.readouts.Rows = append(thisRef.readouts.Rows, widgets.Auto())
			thisRef.readouts.Place(label, index, 0).VAlign = layout.AlignCenter
			thisRef.readouts.Place(shown, index, 1)
			thisRef.values = append(thisRef.values, shown)
		}
		thisRef.readouts.RequestLayout()
	}
	thisRef.lines = slices.Clone(state.Readouts)
	for index, readout := range state.Readouts {
		thisRef.values[index].SetText(readout.Value)
	}
}

// sameReadouts reports whether two states' readouts are the same lines,
// their values aside.
func sameReadouts(a, b []calcapi.Readout) bool {
	return slices.EqualFunc(a, b, func(one, other calcapi.Readout) bool { return one.Label == other.Label && one.Mono == other.Mono })
}

// setLink shows how the connection stands (link.StatusText's words).
func (thisRef *screen) setLink(text string, problem bool) {
	thisRef.link, thisRef.linkWrong = text, problem
	thisRef.showStatus()
}

// showStatus shows the connection on the right of the indicators: how it
// stands until it is made, then the UIs connected.
func (thisRef *screen) showStatus() {
	status, tone := thisRef.link, widgets.ToneMuted
	switch {
	case status != "":
		if thisRef.linkWrong {
			tone = widgets.ToneDanger
		}
	case thisRef.state.Clients > 1:
		status = strconv.Itoa(thisRef.state.Clients) + " UIs"
	}
	thisRef.status.Tone = tone
	thisRef.status.SetText(status)
	thisRef.status.Invalidate()
}
