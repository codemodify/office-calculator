package engine

import (
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/codemodify/office-calculator/calcapi"
)

// Tab is a tab of the calculator: how it takes keys and fields, and what it
// shows. Each tab keeps its own work (what is typed, a form's values); the
// Core holds what every tab shares. A Tab is used from one goroutine at a
// time: the Calculator's caller serialises.
type Tab interface {
	// Info is the tab's ID, title, input and keypad.
	Info() calcapi.Mode
	// Press presses a key; false where the tab has nothing to do with it,
	// which the Calculator then handles itself where it is a key of every
	// tab (the memory, GT, the decimals, the rounding, the angles).
	Press(key string) bool
	// Type types text, as pasted; false where it holds what the tab does
	// not take.
	Type(text string) bool
	// SetField sets a field of the tab's panel; an error the person should
	// read (the field's own errors show on the field instead).
	SetField(id, value string) error
	// Act runs an action of the tab's panel, index being a table row's.
	Act(id string, index int) error
	// Fill fills in what the tab shows: Expression, Display, Error,
	// Evaluated, Approximate, Readouts, Disabled, Panel, and Indicators of
	// its own (appended).
	Fill(state *calcapi.State)
	// Value is the value the tab shows, and whether it is finished (the
	// result of "=", a total): a finished one is carried to the tab shown
	// next, and the memory keys take it.
	Value() (value Number, finished bool, ok bool)
	// Take puts a value into what is typed: the memory recalled, GT, a tape
	// line, a value carried from another tab.
	Take(value Number)
	// Save is the tab's work to keep between runs; Restore takes it back
	// (nil: nothing kept).
	Save() json.RawMessage
	Restore(data json.RawMessage)
	// snapshot is the tab's work as it is now, what is typed included,
	// taken back by calling what it returns (the history's: undo.go).
	snapshot() func()
}

// ErrNeedsRates is what Currency's "update" action ends in: the daemon
// fetches the rates (the engine does no networking) and gives them with
// Calculator.SetRates.
var ErrNeedsRates = errors.New("the rates are fetched by the daemon")

// Core is what every tab shares: the memory, the tape and its grand total,
// the settings, the clock.
type Core struct {
	memory     *Number
	tape       []tapeLine
	grandTotal Number
	settings   calcapi.Settings
	now        func() time.Time
}

type tapeLine struct {
	mode       string
	expression string
	mark       string
	value      Number
	items      int
	countsGT   bool
	at         time.Time
}

func newCore() *Core {
	return &Core{settings: DefaultSettings(), grandTotal: Int(0), now: time.Now}
}

// Settings are the settings in force.
func (thisRef *Core) Settings() calcapi.Settings { return thisRef.settings }

// Format writes a number for a display, with the settings in force: −
// for minus.
func (thisRef *Core) Format(n Number) string {
	return Shown(FormatRounded(n, thisRef.settings.Places, thisRef.settings.Rounding, thisRef.settings.Grouping))
}

// FormatPlaces writes a number with places decimals whatever the settings
// (money: 2), rounded as the settings say, grouped as they say.
func (thisRef *Core) FormatPlaces(n Number, places int) string {
	return Shown(FormatRounded(n, places, thisRef.settings.Rounding, thisRef.settings.Grouping))
}

// Rounded says whether the display rounds n: it is not exact, or has more
// decimals than are shown.
func (thisRef *Core) Rounded(n Number) bool {
	if !n.Exact() {
		return true
	}
	places := thisRef.settings.Places
	if places < 0 {
		places = autoPlaces
	}
	return Round(n, places, calcapi.RoundDown).rat.Cmp(n.rat) != 0
}

// Line is a line for the tape.
type Line struct {
	// Expression is what was worked out; "" for a desk calculator's line.
	Expression string
	// Mark is a desk calculator's mark (calcapi.Entry.Mark).
	Mark  string
	Value Number
	// Items is a total's item count.
	Items int
	// CountsGT adds the value into the grand total.
	CountsGT bool
}

// Record puts a line onto the tape (and into GT where it counts), for the
// tab mode.
func (thisRef *Core) Record(mode string, line Line) {
	thisRef.tape = append(thisRef.tape, tapeLine{
		mode: mode, expression: line.Expression, mark: line.Mark, value: line.Value, items: line.Items,
		countsGT: line.CountsGT, at: thisRef.now().UTC().Truncate(time.Second),
	})
	if len(thisRef.tape) > maxTape {
		thisRef.tape = thisRef.tape[len(thisRef.tape)-maxTape:]
	}
	if line.CountsGT {
		if total, err := Add(thisRef.grandTotal, line.Value); err == nil {
			thisRef.grandTotal = total
		}
	}
}

// GrandTotal is the sum of the results counted since the tape was cleared.
func (thisRef *Core) GrandTotal() Number { return thisRef.grandTotal }

// TaxRate is Office's tax rate, as a number of percent.
func (thisRef *Core) TaxRate() Number {
	rate, ok := ParseNumber(thisRef.settings.TaxRate)
	if !ok {
		return Int(0)
	}
	return rate
}

// DefaultSettings are a new calculator's.
func DefaultSettings() calcapi.Settings {
	return calcapi.Settings{Places: calcapi.Auto, Rounding: calcapi.RoundHalfUp, Grouping: true, TaxRate: "20"}
}

// setSettings changes the settings; a tax rate that is not a number keeps
// the one before, a rounding not known is 5/4.
func (thisRef *Core) setSettings(settings calcapi.Settings) {
	settings.Places = min(max(settings.Places, calcapi.Auto), 10)
	settings.TaxRate = strings.TrimSuffix(strings.TrimSpace(settings.TaxRate), "%")
	if _, ok := ParseNumber(settings.TaxRate); !ok {
		settings.TaxRate = thisRef.settings.TaxRate
	}
	switch settings.Rounding {
	case calcapi.RoundHalfUp, calcapi.RoundUp, calcapi.RoundDown, calcapi.RoundEven:
	default:
		settings.Rounding = calcapi.RoundHalfUp
	}
	thisRef.settings = settings
}

// placesCycle is the decimal selector's positions, as a desk calculator's
// slide switch: F (as many as needed), then fixed places.
var placesCycle = []int{calcapi.Auto, 0, 1, 2, 3, 4, 6}

func nextPlaces(places int) int {
	for index, at := range placesCycle {
		if at == places {
			return placesCycle[(index+1)%len(placesCycle)]
		}
	}
	return calcapi.Auto
}

// roundingCycle is the rounding selector's positions.
var roundingCycle = []string{calcapi.RoundHalfUp, calcapi.RoundUp, calcapi.RoundDown, calcapi.RoundEven}

func nextRounding(rounding string) string {
	for index, at := range roundingCycle {
		if at == rounding {
			return roundingCycle[(index+1)%len(roundingCycle)]
		}
	}
	return calcapi.RoundHalfUp
}

// indicators are the display's marks every tab shows.
func (thisRef *Core) indicators() []string {
	var marks []string
	if thisRef.memory != nil {
		marks = append(marks, "M")
	}
	if !thisRef.grandTotal.IsZero() {
		marks = append(marks, "GT")
	}
	if thisRef.settings.Places >= 0 {
		marks = append(marks, "DEC "+string(rune('0'+thisRef.settings.Places)))
	} else {
		marks = append(marks, "DEC F")
	}
	if thisRef.settings.Places >= 0 {
		marks = append(marks, thisRef.settings.Rounding)
	}
	return marks
}
