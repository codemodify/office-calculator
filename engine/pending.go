package engine

import (
	"encoding/json"

	"github.com/codemodify/office-calculator/calcapi"
)

// pending is a tab not built yet: a form that says so. Each tab's file
// replaces its maker in pending_<tab>.go.
type pending struct{ info calcapi.Mode }

func (thisRef *pending) Info() calcapi.Mode            { return thisRef.info }
func (thisRef *pending) Press(string) bool             { return false }
func (thisRef *pending) Type(string) bool              { return false }
func (thisRef *pending) SetField(string, string) error { return errNoPanel }
func (thisRef *pending) Act(string, int) error         { return errNoPanel }
func (thisRef *pending) Value() (Number, bool, bool)   { return Number{}, false, false }
func (thisRef *pending) Take(Number)                   {}
func (thisRef *pending) Save() json.RawMessage         { return nil }
func (thisRef *pending) Restore(json.RawMessage)       {}
func (thisRef *pending) Fill(state *calcapi.State) {
	state.Panel = &calcapi.Panel{Sections: []calcapi.Section{{ID: "pending", Title: thisRef.info.Title, Note: "Being built."}}}
}
