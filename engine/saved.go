package engine

import (
	"encoding/json"
	"math/big"
	"strconv"
	"strings"
	"time"

	"github.com/codemodify/office-calculator/calcapi"
)

// savedVersion is the version of what Save writes; 0 is the first
// version's, of the calculator before its tabs, which reads as the tape of
// expressions it was.
const savedVersion = 2

// Saved is what the calculator keeps between runs: the tab shown, the
// memory, the tape, the grand total, the settings but Advanced (each run
// starts basic), and each tab's work; its numbers exact ("r:1/3",
// "f:1.4142…").
type Saved struct {
	Version    int                        `json:"version,omitempty"`
	Mode       string                     `json:"mode,omitempty"`
	Memory     string                     `json:"memory,omitempty"`
	GrandTotal string                     `json:"grandTotal,omitempty"`
	Tape       []SavedLine                `json:"tape,omitempty"`
	Settings   calcapi.Settings           `json:"settings"`
	Tabs       map[string]json.RawMessage `json:"tabs,omitempty"`
}

// SavedLine is a line of the tape, kept.
type SavedLine struct {
	Mode       string    `json:"mode,omitempty"`
	Expression string    `json:"expression"`
	Mark       string    `json:"mark,omitempty"`
	Value      string    `json:"value"`
	Items      int       `json:"items,omitempty"`
	CountsGT   bool      `json:"countsGT,omitempty"`
	At         time.Time `json:"at"`
}

// Save is what to keep of the calculator.
func (thisRef *Calculator) Save() Saved {
	core := thisRef.core
	saved := Saved{Version: savedVersion, Mode: thisRef.current, GrandTotal: Encode(core.grandTotal), Settings: core.settings, Tabs: map[string]json.RawMessage{}}
	saved.Settings.Advanced = false // lasts for the run only
	if core.memory != nil {
		saved.Memory = Encode(*core.memory)
	}
	for _, line := range core.tape {
		saved.Tape = append(saved.Tape, SavedLine{
			Mode: line.mode, Expression: line.expression, Mark: line.mark, Value: Encode(line.value),
			Items: line.items, CountsGT: line.countsGT, At: line.at,
		})
	}
	for _, tab := range thisRef.tabs {
		if data := tab.Save(); len(data) > 0 {
			saved.Tabs[tab.Info().ID] = data
		}
	}
	return saved
}

// Restore takes back what was kept; what cannot be read is left out.
// Advanced stays as it is, whatever was kept (a file written before it was
// left out): a run starts basic.
func (thisRef *Calculator) Restore(saved Saved) {
	core := thisRef.core
	advanced := core.settings.Advanced
	if saved.Settings.TaxRate == "" {
		core.settings = DefaultSettings() // nothing was kept
	} else {
		core.setSettings(saved.Settings)
	}
	core.settings.Advanced = advanced
	if memory, ok := Decode(saved.Memory); ok {
		core.memory = &memory
	}
	if total, ok := Decode(saved.GrandTotal); ok {
		core.grandTotal = total
	}
	core.tape = nil
	for _, line := range saved.Tape {
		value, ok := Decode(line.Value)
		if !ok {
			continue
		}
		if saved.Version == 0 {
			line.Mode, line.CountsGT = calcapi.ModeSimple, true // the expressions' tape of the first version
		}
		core.tape = append(core.tape, tapeLine{
			mode: line.Mode, expression: line.Expression, mark: line.Mark, value: value,
			items: line.Items, countsGT: line.CountsGT, at: line.At,
		})
	}
	for _, tab := range thisRef.tabs {
		tab.Restore(saved.Tabs[tab.Info().ID])
	}
	if thisRef.shown(saved.Mode) {
		thisRef.current = saved.Mode
	}
	thisRef.forget() // a calculator restored starts its history anew
}

// Encode writes a number exactly, for keeping: "r:1/3", "f:1.4142135623730951".
func Encode(n Number) string {
	if n.rat != nil {
		return "r:" + n.rat.String()
	}
	return "f:" + strconv.FormatFloat(n.float, 'g', -1, 64)
}

// Decode reads what Encode wrote.
func Decode(text string) (Number, bool) {
	kind, value, ok := strings.Cut(text, ":")
	if !ok {
		return Number{}, false
	}
	switch kind {
	case "r":
		r, ok := new(big.Rat).SetString(value)
		return Number{rat: r}, ok
	case "f":
		f, err := strconv.ParseFloat(value, 64)
		return Float(f), err == nil
	}
	return Number{}, false
}
