package link

import "testing"

// A state older than the one shown is left out: the answer to State taken
// before a renderer connected, after the event that counted it.
func TestLatestLeavesOutOlderStates(t *testing.T) {
	var shown latest
	for _, step := range []struct {
		revision uint64
		shown    bool
	}{
		{10, true},  // the first
		{12, true},  // an event
		{11, false}, // State's answer, taken before it
		{12, true},  // the same state again
		{13, true},
	} {
		if got := shown.newer(step.revision); got != step.shown {
			t.Errorf("revision %d: shown %v, want %v", step.revision, got, step.shown)
		}
	}
}
