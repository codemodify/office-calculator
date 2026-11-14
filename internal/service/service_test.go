package service

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"sync"
	"testing"

	"github.com/codemodify/office-calculator/calcapi"
	"github.com/codemodify/office-calculator/engine"
)

// restart is what the daemon does across a restart: what Saved gives,
// written as JSON (vfs-statefile), read back into a new Service.
func restart(t *testing.T, before *Service) *Service {
	t.Helper()
	data, err := json.Marshal(before.Saved())
	if err != nil {
		t.Fatal(err)
	}
	var saved engine.Saved
	if err := json.Unmarshal(data, &saved); err != nil {
		t.Fatal(err)
	}
	return New(saved, func(calcapi.State) {}, nil)
}

func TestBasicAndAdvanced(t *testing.T) {
	ctx := context.Background()
	var published []calcapi.State
	calculator := New(engine.Saved{}, func(state calcapi.State) { published = append(published, state) }, nil)
	state, _ := calculator.State(ctx)
	if state.Settings.Advanced || state.Mode != calcapi.ModeSimple || !slices.Equal(state.Modes, []string{calcapi.ModeSimple}) {
		t.Fatalf("starts %s of %v, %+v", state.Mode, state.Modes, state.Settings)
	}
	if _, err := calculator.SetMode(ctx, calcapi.ModeOffice); !errors.Is(err, errHidden) {
		t.Fatalf("a hidden tab: %v", err)
	}
	if _, err := calculator.SetMode(ctx, "nonsense"); !errors.Is(err, errNoMode) {
		t.Fatalf("no such tab: %v", err)
	}
	// Advanced, told to every renderer
	settings := state.Settings
	settings.Advanced = true
	if state, _ = calculator.SetSettings(ctx, settings); len(state.Modes) != 9 || len(published[len(published)-1].Modes) != 9 {
		t.Fatalf("advanced: %v", state.Modes)
	}
	if state, err := calculator.SetMode(ctx, calcapi.ModeProgrammer); err != nil || state.Mode != calcapi.ModeProgrammer {
		t.Fatalf("Programmer while advanced: %v %s", err, state.Mode)
	}
	// a restart starts basic, on Simple
	again := restart(t, calculator)
	if state, _ := again.State(ctx); state.Settings.Advanced || state.Mode != calcapi.ModeSimple || len(state.Modes) != 1 {
		t.Fatalf("after a restart: %s of %v, %+v", state.Mode, state.Modes, state.Settings)
	}
	// and so does a file that says advanced
	var old engine.Saved
	json.Unmarshal([]byte(`{"version":2,"mode":"office","settings":{"places":-1,"rounding":"5/4","grouping":true,"taxRate":"20","advanced":true}}`), &old)
	fromOld := New(old, func(calcapi.State) {}, nil)
	if state, _ := fromOld.State(ctx); state.Settings.Advanced || state.Mode != calcapi.ModeSimple || len(state.Modes) != 1 {
		t.Fatalf("a file with advanced: %s of %v, %+v", state.Mode, state.Modes, state.Settings)
	}
}

// The states are told in the order of the changes, under the service's
// lock (clienthost's SetState, R13): 200 renderers coming at once are told
// 1, 2 ... 200, never a count after a larger one; and Publish tells the
// calculator as it is.
func TestStatesFollowTheChanges(t *testing.T) {
	var told []int
	calculator := New(engine.Saved{}, func(state calcapi.State) { told = append(told, state.Clients) }, nil)
	calculator.Publish()
	var coming sync.WaitGroup
	for range 200 {
		coming.Go(func() { calculator.Connected(+1) })
	}
	coming.Wait()
	if len(told) != 201 {
		t.Fatalf("told %d states, want 201", len(told))
	}
	for i, clients := range told {
		if clients != i {
			t.Fatalf("state %d told %d clients: %v", i, clients, told)
		}
	}
}

// Undo and Redo are the daemon's, one history for every renderer: each
// told, a fetched rate never taken back, nothing kept across a restart.
func TestUndoAndRedo(t *testing.T) {
	ctx := context.Background()
	var told []calcapi.State
	calculator := New(engine.Saved{}, func(state calcapi.State) { told = append(told, state) }, nil)
	if state, _ := calculator.Undo(ctx); state.CanUndo || state.CanRedo || state.Display != "0" {
		t.Fatalf("nothing to undo: %+v", state)
	}
	calculator.Type(ctx, "12+3=") // a text typed is one step
	calculator.Press(ctx, calcapi.KeyMemAdd)
	state, _ := calculator.Undo(ctx)
	if state.Memory != "" || state.Display != "15" || !state.CanUndo || !state.CanRedo || told[len(told)-1].Memory != "" {
		t.Fatalf("M+ undone, told: %+v", state)
	}
	if state, _ = calculator.Undo(ctx); state.Display != "0" || len(state.Tape) != 0 || state.CanUndo {
		t.Fatalf("the text undone whole: %q, %d tape lines", state.Display, len(state.Tape))
	}
	calculator.Redo(ctx)
	state, _ = calculator.Redo(ctx)
	if state.Display != "15" || state.Memory != "15" || state.CanRedo || told[len(told)-1].Memory != "15" {
		t.Fatalf("redone: %+v", state)
	}
	if state, _ := restart(t, calculator).State(ctx); state.CanUndo || state.CanRedo {
		t.Fatal("the history kept across a restart")
	}
}
