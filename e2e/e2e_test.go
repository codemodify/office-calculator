// Package e2e runs office-calculatord as a program, in folders of its own,
// and drives it as its renderers do: two at once, through internal/link.
package e2e

import (
	"context"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/codemodify/office-calculator/calcapi"
	"github.com/codemodify/office-calculator/internal/link"
)

// ports are the daemons' WebSocket ports, by their home.
var ports = map[string]int{}

// daemon builds office-calculatord and starts it with its folders in a
// temporary one and its WebSocket on a free port; it is stopped at the
// test's end. It returns its Unix socket's and WebSocket's addresses.
// R27: the folders by hand and the dialling until it listens, until the
// framework's test harness (per-test folders, NOTIFY_SOCKET readiness).
func daemon(t *testing.T, home string) (socket, websocket string, stop func()) {
	t.Helper()
	binary := filepath.Join(t.TempDir(), "office-calculatord")
	build := exec.Command("go", "build", "-o", binary, "../daemon")
	build.Env = append(os.Environ(), "GOPROXY=off")
	if output, err := build.CombinedOutput(); err != nil {
		t.Fatalf("building the daemon: %v\n%s", err, output)
	}
	port := ports[home]
	if port == 0 { // the same port again for a daemon started again
		listener, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		port = listener.Addr().(*net.TCPAddr).Port
		listener.Close()
		ports[home] = port
	}
	runtime := filepath.Join(home, "runtime")
	os.MkdirAll(runtime, 0o700)
	socket = "unix://" + filepath.ToSlash(filepath.Join(runtime, "calc.sock"))
	websocket = fmt.Sprintf("ws://127.0.0.1:%d/clients", port)
	config := filepath.Join(home, "config", "office-calculator")
	os.MkdirAll(config, 0o700)
	os.WriteFile(filepath.Join(config, "office-calculatord.json"), []byte(fmt.Sprintf(`{"listen": [%q, %q]}`, socket, websocket)), 0o600)

	command := exec.Command(binary)
	command.Env = append(os.Environ(),
		"XDG_CONFIG_HOME="+filepath.Join(home, "config"), "XDG_STATE_HOME="+filepath.Join(home, "state"),
		"XDG_DATA_HOME="+filepath.Join(home, "data"), "XDG_CACHE_HOME="+filepath.Join(home, "cache"),
		"XDG_RUNTIME_DIR="+runtime)
	command.Stdout, command.Stderr = os.Stderr, os.Stderr
	if err := command.Start(); err != nil {
		t.Fatal(err)
	}
	// R27: listening before the renderers dial: one that dials too early waits
	// out the client's backoff (1 s, 2 s, 4 s...), past the test's deadlines
	// on a busy machine
	for deadline := time.Now().Add(15 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		unix, errUnix := net.Dial("unix", strings.TrimPrefix(socket, "unix://"))
		tcp, errTCP := net.Dial("tcp", fmt.Sprintf("127.0.0.1:%d", port))
		if errUnix == nil {
			unix.Close()
		}
		if errTCP == nil {
			tcp.Close()
		}
		if errUnix == nil && errTCP == nil {
			break
		}
		if time.Now().After(deadline) {
			command.Process.Kill()
			t.Fatalf("the daemon is not listening: %v, %v", errUnix, errTCP)
		}
	}
	stopped := false
	stop = func() {
		if !stopped {
			stopped = true
			command.Process.Signal(os.Interrupt)
			command.Wait()
		}
	}
	t.Cleanup(stop)
	return socket, websocket, stop
}

// renderer is a renderer's side: the calculator's API and the last state
// the daemon told it.
type renderer struct {
	calculator calcapi.Calculator
	lock       sync.Mutex
	state      calcapi.State
}

func connect(t *testing.T, ctx context.Context, address, name string) *renderer {
	made := &renderer{}
	made.calculator = link.Start(ctx, link.Options{
		Address: address, Name: name, Version: "test",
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
	home := t.TempDir()
	socket, websocket, stop := daemon(t, home)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	terminal := connect(t, ctx, socket, "terminal") // as the TUI and the GUI dial it
	web := connect(t, ctx, websocket, "web")        // as the web UI's server passes the page on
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
	stop()
	terminal.wait(t, "the terminal's connection ends", func(calcapi.State) bool {
		_, err := terminal.calculator.State(ctx)
		return err != nil
	})
	daemon(t, home)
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
