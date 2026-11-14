// Package e2e runs office-calculatord as a program, in folders of its own,
// and drives it as its renderers do: two at once, through internal/link.
package e2e

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/codemodify/office-calculator/calcapi"
	"github.com/codemodify/office-calculator/internal/link"
	"goframework.io/app-plugin/apptest"
)

// daemon starts office-calculatord (built by apptest.Build) in the test's
// folders, its WebSocket on the port given there, and returns once it
// listens (READY=1); it is stopped at the test's end. It returns its Unix
// socket's and WebSocket's addresses.
func daemon(t *testing.T, binary string, places *apptest.Places, port string) (socket, websocket string, process *apptest.Process) {
	t.Helper()
	socket = "unix://" + filepath.ToSlash(filepath.Join(places.Runtime, "calc.sock"))
	websocket = "ws://" + port + "/clients"
	places.Set("OFFICE_CALCULATORD_LISTEN", socket+","+websocket)
	process = apptest.Start(t, binary, apptest.Options{Env: places.Environ(), Addresses: []string{socket, port}})
	return socket, websocket, process
}

// readToken reads office-calculatord.token, which the daemon made in the
// test's runtime folder: the token its WebSocket's clients present.
func readToken(t *testing.T, places *apptest.Places) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(places.Runtime, "office-calculator", calcapi.TokenFile))
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(string(data))
}

// renderer is a renderer's side: the calculator's API and the last state
// the daemon told it.
type renderer struct {
	calculator calcapi.Calculator
	lock       sync.Mutex
	state      calcapi.State
}

func connect(t *testing.T, ctx context.Context, address, token, name string) *renderer {
	made := &renderer{}
	made.calculator = link.Start(ctx, link.Options{
		Address: address, Name: name, Version: "test", Token: token,
		State: func(state calcapi.State) {
			made.lock.Lock()
			made.state = state
			made.lock.Unlock()
		},
		Connected: func(bool) {},
		Failed:    func(err error) { t.Errorf("%s: %v", name, err) },
	})
	return made
}

// wait waits for the state a renderer was told to come true.
func (thisRef *renderer) wait(t *testing.T, what string, condition func(calcapi.State) bool) {
	t.Helper()
	deadline := time.Now().Add(15 * time.Second)
	for {
		thisRef.lock.Lock()
		state := thisRef.state
		thisRef.lock.Unlock()
		if condition(state) {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("%s did not come true: %+v", what, state)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func TestTwoRenderersOneCalculator(t *testing.T) {
	binary, places, port := apptest.Build(t, "../daemon"), apptest.NewPlaces(t), apptest.Address(t)
	socket, websocket, first := daemon(t, binary, places, port)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	terminal := connect(t, ctx, socket, "", "terminal")            // as the TUI and the GUI dial it: no token
	web := connect(t, ctx, websocket, readToken(t, places), "web") // as the web UI's server passes the page on
	terminal.wait(t, "two renderers", func(s calcapi.State) bool { return s.Clients == 2 })

	// a tab chosen in one shows in the other
	if _, err := web.calculator.SetMode(ctx, calcapi.ModeSimple); err != nil {
		t.Fatal(err)
	}
	terminal.wait(t, "the terminal shows Simple", func(s calcapi.State) bool { return s.Mode == calcapi.ModeSimple })
	// a key pressed in one shows in the other
	for _, key := range []string{"1", "2", "5", "0", "*", "(", "3", "+", "4"} {
		if _, err := terminal.calculator.Press(ctx, key); err != nil {
			t.Fatal(err)
		}
	}
	web.wait(t, "the web sees the terminal's keys", func(s calcapi.State) bool { return s.Display == "8,750" && s.Expression == "1,250 × (3 + 4" })
	if _, err := web.calculator.Type(ctx, "=\n0.1+0.2="); err != nil {
		t.Fatal(err)
	}
	terminal.wait(t, "the terminal sees the web's", func(s calcapi.State) bool {
		return s.Display == "0.3" && len(s.Tape) == 2 && s.GrandTotal == "8,750.3"
	})
	if _, err := web.calculator.Press(ctx, calcapi.KeyMemAdd); err != nil {
		t.Fatal(err)
	}
	terminal.wait(t, "the memory", func(s calcapi.State) bool { return s.Memory == "0.3" })
	result, err := terminal.calculator.Evaluate(ctx, "200 + 10%")
	if err != nil || result.Value != "220" || !result.Exact {
		t.Fatalf("Evaluate: %+v %v", result, err)
	}

	// basic, as every run starts: Simple alone; Advanced set in one shows
	// every tab in the other
	if state, _ := terminal.calculator.State(ctx); state.Settings.Advanced || len(state.Modes) != 1 {
		t.Fatalf("a daemon starts advanced: %v %+v", state.Modes, state.Settings)
	}
	if _, err := terminal.calculator.SetMode(ctx, calcapi.ModeOffice); err == nil {
		t.Fatal("Office shown while basic")
	}
	state, err := web.calculator.State(ctx)
	if err != nil {
		t.Fatal(err)
	}
	state.Settings.Advanced = true
	if _, err := web.calculator.SetSettings(ctx, state.Settings); err != nil {
		t.Fatal(err)
	}
	terminal.wait(t, "the terminal sees every tab", func(s calcapi.State) bool { return s.Settings.Advanced && len(s.Modes) == 9 })

	// the Office tab, an adding machine: a column typed in one shows in the other
	if _, err := terminal.calculator.SetMode(ctx, calcapi.ModeOffice); err != nil {
		t.Fatal(err)
	}
	if _, err := terminal.calculator.Press(ctx, calcapi.KeyClear); err != nil {
		t.Fatal(err)
	}
	if _, err := terminal.calculator.Type(ctx, "10\n20\n"); err != nil {
		t.Fatal(err)
	}
	if _, err := terminal.calculator.Press(ctx, calcapi.KeyTotal); err != nil {
		t.Fatal(err)
	}
	web.wait(t, "the web sees Office's total", func(s calcapi.State) bool {
		return s.Mode == calcapi.ModeOffice && s.Display == "30" && s.GrandTotal == "8,780.3" && s.Tape[len(s.Tape)-1].Mark == "*"
	})
	modes, err := web.calculator.Modes(ctx)
	if err != nil || len(modes) != 9 {
		t.Fatalf("Modes: %d %v", len(modes), err)
	}

	// what is kept, kept across a restart, but Advanced: it starts basic, on
	// Simple; the renderers connect again by themselves
	if err := first.Stop(); err != nil {
		t.Fatalf("stopping the daemon: %v", err)
	}
	terminal.wait(t, "the terminal's connection ends", func(calcapi.State) bool {
		_, err := terminal.calculator.State(ctx)
		return err != nil
	})
	daemon(t, binary, places, port) // the same folders, the same port
	deadline := time.Now().Add(30 * time.Second)
	for {
		state, err := web.calculator.State(ctx) // through the new daemon, once the web connected again
		if err == nil {
			if len(state.Tape) != 5 || state.Memory != "0.3" || state.GrandTotal != "8,780.3" || state.Mode != calcapi.ModeSimple ||
				state.Settings.Advanced || len(state.Modes) != 1 {
				t.Fatalf("after the restart: %+v", state)
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("the web did not connect again: %v", err)
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// TestOneHistoryForEveryRenderer: Undo and Redo are office-calculatord's,
// so a key pressed in one renderer is taken back from another, and each
// sees it; the history ends with the daemon.
func TestOneHistoryForEveryRenderer(t *testing.T) {
	binary, places, port := apptest.Build(t, "../daemon"), apptest.NewPlaces(t), apptest.Address(t)
	socket, websocket, first := daemon(t, binary, places, port)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	terminal := connect(t, ctx, socket, "", "terminal")
	web := connect(t, ctx, websocket, readToken(t, places), "web")
	terminal.wait(t, "two renderers", func(s calcapi.State) bool { return s.Clients == 2 })

	for _, key := range []string{"4", "2", "+", "8", "="} {
		if _, err := terminal.calculator.Press(ctx, key); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := terminal.calculator.Press(ctx, calcapi.KeyMemAdd); err != nil {
		t.Fatal(err)
	}
	web.wait(t, "the web sees 50 in the memory", func(s calcapi.State) bool { return s.Memory == "50" && s.CanUndo && !s.CanRedo })
	// the web takes back M+ and =, the terminal sees it
	for range 2 {
		if _, err := web.calculator.Undo(ctx); err != nil {
			t.Fatal(err)
		}
	}
	terminal.wait(t, "the terminal sees the undo", func(s calcapi.State) bool {
		return s.Memory == "" && !s.Evaluated && s.Expression == "42 + 8" && len(s.Tape) == 0 && s.CanRedo
	})
	// the terminal makes = again
	if _, err := terminal.calculator.Redo(ctx); err != nil {
		t.Fatal(err)
	}
	web.wait(t, "the web sees the redo", func(s calcapi.State) bool { return s.Evaluated && s.Display == "50" && len(s.Tape) == 1 && s.CanRedo })
	// a change forgets what Redo would have made again
	if _, err := web.calculator.Press(ctx, calcapi.KeyClear); err != nil {
		t.Fatal(err)
	}
	terminal.wait(t, "the redo forgotten", func(s calcapi.State) bool { return !s.CanRedo && s.Display == "0" })

	// the history is the run's: a new daemon has none
	if err := first.Stop(); err != nil {
		t.Fatalf("stopping the daemon: %v", err)
	}
	terminal.wait(t, "the terminal's connection ends", func(calcapi.State) bool {
		_, err := terminal.calculator.State(ctx)
		return err != nil
	})
	daemon(t, binary, places, port)
	deadline := time.Now().Add(30 * time.Second)
	for {
		state, err := web.calculator.State(ctx)
		if err == nil {
			if state.CanUndo || state.CanRedo || len(state.Tape) != 1 {
				t.Fatalf("after the restart: can undo %v, redo %v, %d tape lines", state.CanUndo, state.CanRedo, len(state.Tape))
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("the web did not connect again: %v", err)
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// TestASecondDaemonEndsWith3: a second office-calculatord for the same user
// says so and ends with 3 (app-plugin's ensure.ExitAnother), which the
// renderers' ensure waits on and the user service is not restarted after
// (RestartPreventExitStatus=3 in the unit `office-calculatord install`
// writes); the first goes on.
func TestASecondDaemonEndsWith3(t *testing.T) {
	binary, places, port := apptest.Build(t, "../daemon"), apptest.NewPlaces(t), apptest.Address(t)
	socket, _, _ := daemon(t, binary, places, port)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	second := exec.CommandContext(ctx, binary)
	second.Env = places.Environ()
	out, err := second.CombinedOutput()
	var exit *exec.ExitError
	if !errors.As(err, &exit) || exit.ExitCode() != 3 || !strings.Contains(string(out), "another office-calculatord runs for this user") {
		t.Fatalf("the second: %v, %q", err, out)
	}
	first := connect(t, ctx, socket, "", "after")
	first.wait(t, "the first still serving", func(state calcapi.State) bool { return state.Clients >= 1 })
}
