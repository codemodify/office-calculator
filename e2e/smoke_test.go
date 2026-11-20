package e2e

// The smoke test's host part (the owner, 2026-11-15: the pre-try gate,
// which is also the app's regression test): the four programs built as
// they ship, in fresh folders, used as a person uses them in a first
// session, each step small and named. The terminal UI runs in a
// pseudo-terminal and is driven by its keys and clicks; the web UI's
// server serves its page and passes its WebSocket on; the desktop UI
// paints a frame of the daemon's state offscreen. What the person does in
// one UI is checked in another, as the calculator is one for every UI.
// The real windows, the real terminal and the browser are the VM part:
// e2e/smoke/vm.py, run by goframework's tools/pretry.py.
//
// After every change: go test ./e2e/ (this and the other end-to-end
// tests). Before a hand-off: python3 ~/go/src/goframework.io/tools/pretry.py office-calculator.

import (
	"context"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/codemodify/office-calculator/calcapi"
	"github.com/codemodify/office-calculator/internal/link"
	"goframework.io/app-plugin/apptest"
	"goframework.io/app-plugin/apptest/terminal"
)

// step runs one named step of the smoke as a subtest, so a failure names
// what broke; the steps after a failed one are skipped (they build on it).
func step(t *testing.T, name string, do func(t *testing.T)) {
	t.Helper()
	if t.Failed() {
		t.Run(name, func(t *testing.T) { t.Skip("an earlier step failed") })
		return
	}
	if !t.Run(name, do) {
		t.Fail()
	}
}

const smokeWait = 10 * time.Second

// The keys' sequences, as xterm sends them, for what apptest/terminal's
// Send writes as it is (its Key encodes names for the program's modes).
const (
	keyEnter     = "\r"
	keyTab       = "\t"
	keyBackspace = "\x7f"
)

// ctrl is Ctrl and a letter.
func ctrl(letter byte) string { return string(rune(letter & 0x1f)) }

func TestSmoke(t *testing.T) {
	top := t // what is started lives for the whole smoke, not for the step that starts it
	daemonBinary := apptest.Build(t, "../daemon")
	tuiBinary := apptest.Build(t, "../tui")
	wuiBinary := apptest.Build(t, "../wui")
	guiBinary := apptest.Build(t, "../gui")
	places, port, page := apptest.NewPlaces(t), apptest.Address(t), apptest.Address(t)
	places.Set("OFFICE_CALCULATOR_WUI_LISTEN", page)
	places.Set("OFFICE_CALCULATOR_WUI_DAEMON", "ws://"+port+"/clients")
	places.Set("GOFRAMEWORK_DESKTOP_UI_BACKEND", "offscreen")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	var socket string
	var web *renderer
	var tui *terminal.Terminal
	state := func() calcapi.State { web.lock.Lock(); defer web.lock.Unlock(); return web.state }

	step(t, "daemon starts in an empty home", func(t *testing.T) {
		socket, _, _ = daemon(top, daemonBinary, places, port)
	})
	step(t, "web UI serves its page", func(t *testing.T) {
		apptest.Start(top, wuiBinary, apptest.Options{Env: places.Environ(), Addresses: []string{page}})
		response, err := http.Get("http://" + page + "/")
		if err != nil {
			t.Fatal(err)
		}
		body, _ := io.ReadAll(response.Body)
		response.Body.Close()
		if response.StatusCode != http.StatusOK || !strings.Contains(string(body), `id="display"`) || !strings.Contains(string(body), "app.js") {
			t.Fatalf("GET /: %d\n%.400s", response.StatusCode, body)
		}
		script, err := http.Get("http://" + page + "/app.js")
		if err != nil || script.StatusCode != http.StatusOK {
			t.Fatalf("GET /app.js: %v %v", script, err)
		}
		script.Body.Close()
	})
	step(t, "web UI's WebSocket reaches the daemon", func(t *testing.T) {
		web = connectWeb(top, ctx, "ws://"+page+"/clients") // as the page does: no token, the server adds the daemon's
		web.wait(t, "the state through the web UI", func(s calcapi.State) bool { return s.Display == "0" && s.Mode == calcapi.ModeSimple })
	})
	step(t, "terminal UI shows its main screen", func(t *testing.T) {
		tui = terminal.Start(top, "tui", tuiBinary, terminal.Options{Env: places.Environ(), Args: []string{"--daemon", socket}})
		// the desktop UI's title bar on the top line, in its order (the GUI
		// signed off, 2026-11-16)
		tui.In(t).WaitFor("main screen", "show tape", "advanced", "1k sep", "Undo", "Redo", "Settings", "×")
		top := strings.SplitN(tui.Text(), "\n", 2)[0]
		if !inOrder(top, "show tape", "advanced", "1k sep", "Undo", "Redo", "Settings", "×") {
			t.Fatalf("the top line is not show tape, advanced, 1k sep, Undo, Redo, Settings, ×:\n%s", top)
		}
		// the window's keys alone: no line of key hints (the owner, 2026-11-18)
		if screen := tui.Text(); strings.Contains(screen, "^") || strings.Contains(screen, "Quit") {
			t.Fatalf("key hints the window has not:\n%s", screen)
		}
		web.wait(t, "two UIs connected", func(s calcapi.State) bool { return s.Clients == 2 })
		tui.Save("main")
	})
	step(t, "terminal: an expression's result as it is typed", func(t *testing.T) {
		tui.In(t).Type("12*(3+4")
		tui.In(t).WaitFor("the expression while typing", "12 × (3 + 4")
		web.wait(t, "the web sees 84", func(s calcapi.State) bool { return s.Display == "84" && !s.Evaluated })
	})
	step(t, "terminal: Enter finishes it onto the tape", func(t *testing.T) {
		tui.In(t).Send(keyEnter)
		tui.In(t).WaitFor("the expression closed", "12 × (3 + 4) =")
		web.wait(t, "evaluated, one tape line, the grand total", func(s calcapi.State) bool {
			return s.Evaluated && s.Display == "84" && len(s.Tape) == 1 && s.GrandTotal == "84"
		})
		tui.Save("result")
	})
	step(t, "terminal: an inexact result is marked ≈", func(t *testing.T) {
		tui.In(t).Type("2/3")
		tui.In(t).Send(keyEnter)
		tui.In(t).WaitFor("≈", "2 ÷ 3 =", "≈")
		web.wait(t, "approximate", func(s calcapi.State) bool { return s.Approximate && len(s.Tape) == 2 })
	})
	step(t, "terminal: Escape clears all", func(t *testing.T) {
		tui.In(t).Key("escape")
		web.wait(t, "the display is 0", func(s calcapi.State) bool { return s.Display == "0" && s.Expression == "" })
	})
	step(t, "terminal: the memory (M+ is Ctrl+P)", func(t *testing.T) {
		tui.In(t).Type("25")
		tui.In(t).Send(ctrl('p'))
		web.wait(t, "the memory holds 25", func(s calcapi.State) bool { return s.Memory == "25" })
	})
	step(t, "terminal: show tape shows the tape in every UI", func(t *testing.T) {
		tui.In(t).Click("show tape")
		web.wait(t, "the setting is on", func(s calcapi.State) bool { return s.Settings.Tape })
		tui.In(t).WaitFor("the tape's lines", "─ Tape ", "= 84", "= 0.666666666667")
		tui.Save("tape")
	})
	step(t, "terminal: advanced shows every tab, at the foot, and Office's tax rate under the keys", func(t *testing.T) {
		tui.In(t).Click("advanced")
		web.wait(t, "nine tabs", func(s calcapi.State) bool { return s.Settings.Advanced && len(s.Modes) == 9 })
		tui.In(t).WaitFor("the tab bar", " Office   TAX", " Programmer ", "Office tax %")
		_, equals, _ := tui.Where("±")
		_, tax, _ := tui.Where("Office tax %")
		_, tabs, _ := tui.Where(" Office   TAX")
		if !(equals < tax && tax < tabs) {
			t.Fatalf("not the keys (row %d), the tax rate (%d), the tabs (%d) down the screen:\n%s", equals, tax, tabs, tui.Text())
		}
		tui.Save("advanced")
	})
	step(t, "terminal: Office's tax rate set in its field (Tab)", func(t *testing.T) {
		tui.In(t).Send("\t")
		time.Sleep(50 * time.Millisecond)
		tui.In(t).Send(strings.Repeat(keyBackspace, 4))
		tui.In(t).Type("19")
		tui.In(t).Send(keyEnter)
		web.wait(t, "the rate", func(s calcapi.State) bool { return s.Settings.TaxRate == "19" })
	})
	step(t, "terminal: Alt+2 switches to Office for every UI", func(t *testing.T) {
		tui.In(t).Send("\x1b2")
		web.wait(t, "Office", func(s calcapi.State) bool { return s.Mode == calcapi.ModeOffice })
		tui.Save("office")
	})
	step(t, "terminal: Office adds a column (10 + 20 + then the total)", func(t *testing.T) {
		tui.In(t).Type("10+20+")
		web.wait(t, "the running total", func(s calcapi.State) bool { return s.Mode == calcapi.ModeOffice && s.Display == "30" })
	})
	step(t, "terminal: Ctrl+Z undoes, Ctrl+Y redoes", func(t *testing.T) {
		tui.In(t).Send(ctrl('z'))
		web.wait(t, "the last key taken back", func(s calcapi.State) bool { return s.CanRedo && s.Display != "30" })
		tui.In(t).Send(ctrl('y'))
		web.wait(t, "made again", func(s calcapi.State) bool { return s.Display == "30" && !s.CanRedo })
	})
	step(t, "terminal: the Undo and Redo buttons", func(t *testing.T) {
		tui.In(t).Click("Undo")
		web.wait(t, "taken back", func(s calcapi.State) bool { return s.CanRedo && s.Display != "30" })
		tui.In(t).Click("Redo")
		web.wait(t, "made again", func(s calcapi.State) bool { return s.Display == "30" && !s.CanRedo })
	})
	step(t, "terminal: 1k sep off and on (a click; Ctrl+G is no key)", func(t *testing.T) {
		tui.In(t).Key("escape")
		tui.In(t).Type("1234567")
		web.wait(t, "grouped", func(s calcapi.State) bool { return s.Display == "1,234,567" })
		tui.In(t).Click("1k sep")
		web.wait(t, "not grouped", func(s calcapi.State) bool { return !s.Settings.Grouping && s.Display == "1234567" })
		tui.In(t).Send(ctrl('g'))
		time.Sleep(100 * time.Millisecond)
		if s := state(); s.Settings.Grouping {
			t.Fatal("Ctrl+G, a key the window has not, turned the separators")
		}
		tui.In(t).Click("1k sep")
		web.wait(t, "grouped again", func(s calcapi.State) bool { return s.Settings.Grouping && s.Display == "1,234,567" })
		tui.In(t).Send("\x1b[<35;1;20M") // the mouse off the toggle: its tip goes
		// Ctrl+C copies the value, as in the window: the program goes on
		tui.In(t).Send(ctrl('c'))
		tui.In(t).WaitFor("the copy's notice", "Copied 1,234,567")
	})
	step(t, "web: what the web types shows in the terminal", func(t *testing.T) {
		if _, err := web.calculator.SetMode(ctx, calcapi.ModeSimple); err != nil {
			t.Fatal(err)
		}
		if _, err := web.calculator.Press(ctx, calcapi.KeyClear); err != nil {
			t.Fatal(err)
		}
		if _, err := web.calculator.Type(ctx, "7*6="); err != nil {
			t.Fatal(err)
		}
		tui.In(t).WaitFor("the web's sum in the terminal", "7 × 6 =")
	})
	step(t, "desktop UI paints the daemon's state offscreen", func(t *testing.T) {
		folder := t.TempDir()
		command := exec.CommandContext(ctx, guiBinary, "--headless", "--daemon", socket)
		command.Dir, command.Env = folder, places.Environ()
		if output, err := command.CombinedOutput(); err != nil {
			t.Fatalf("%v\n%s", err, output)
		}
		picture, err := os.ReadFile(filepath.Join(folder, "office-calculator-gui.png"))
		if err != nil || len(picture) < 1000 {
			t.Fatalf("the frame: %d bytes, %v", len(picture), err)
		}
		if out := os.Getenv("SMOKE_OUT"); out != "" {
			os.MkdirAll(out, 0o755)
			os.WriteFile(filepath.Join(out, "gui-headless.png"), picture, 0o644)
		}
		if s := state(); slices.Contains(s.Modes, "") {
			t.Fatalf("a mode with no name: %v", s.Modes)
		}
	})
	step(t, "terminal: Clear tape on the tape clears it in every UI", func(t *testing.T) {
		web.wait(t, "lines on the tape", func(s calcapi.State) bool { return len(s.Tape) > 0 })
		tui.In(t).Click("Clear tape")
		web.wait(t, "the tape empty", func(s calcapi.State) bool { return len(s.Tape) == 0 })
	})
	step(t, "terminal: advanced off goes back to Simple alone", func(t *testing.T) {
		tui.In(t).Click("advanced")
		web.wait(t, "Simple alone", func(s calcapi.State) bool { return !s.Settings.Advanced && len(s.Modes) == 1 })
	})
	step(t, "terminal: Settings picks Dark, kept in the program's own file", func(t *testing.T) {
		tui.In(t).Click("Settings")
		tui.In(t).WaitFor("Appearance", "Appearance", "Light", "Dark")
		if strings.Contains(tui.Text(), "terminal") {
			t.Fatalf("a theme other than Light and Dark:\n%s", tui.Text())
		}
		tui.Save("settings")
		// a blank cell of the dialog (right of "Dark") and the screen's
		// last cell, light now: both dark once the new frame is drawn
		// whole, the open dialog's ground too (goframework's FillSurface)
		column, row, _ := tui.Where("Dark")
		blank, last := tui.Emulator().Cell(column+15, row), tui.Emulator().Cell(119, 35)
		tui.In(t).Click("Dark")
		file := filepath.Join(places.Config, "office-calculator", "office-calculator-tui-theme.json")
		deadline := time.Now().Add(smokeWait)
		for data, _ := os.ReadFile(file); !strings.Contains(string(data), "dark"); data, _ = os.ReadFile(file) {
			if time.Now().After(deadline) {
				t.Fatalf("no dark in %s: %q\n%s", file, data, tui.Text())
			}
			time.Sleep(50 * time.Millisecond)
		}
		tui.In(t).WaitUntil("the dialog and the screen dark", func(screen string) bool {
			return strings.Contains(screen, "(•) Dark") &&
				tui.Emulator().Cell(column+15, row).Style.Background != blank.Style.Background &&
				tui.Emulator().Cell(119, 35).Style.Background != last.Style.Background
		})
		tui.Save("dark")
		tui.In(t).Key("escape")
	})
	step(t, "terminal: the top line's × quits, the daemon goes on", func(t *testing.T) {
		time.Sleep(100 * time.Millisecond)
		tui.In(t).Click("×")
		select {
		case <-tui.Ended():
		case <-time.After(10 * time.Second):
			t.Fatalf("× did not end the terminal UI:\n%s", tui.Text())
		}
		web.wait(t, "one UI left", func(s calcapi.State) bool { return s.Clients == 1 })
	})
}

// connectWeb connects as the page does, through the web UI's server.
func connectWeb(t *testing.T, ctx context.Context, address string) *renderer {
	made := &renderer{}
	made.calculator = link.Start(ctx, link.Options{
		Address: address, Name: "web", Version: "test",
		State: func(state calcapi.State) {
			made.lock.Lock()
			made.state = state
			made.lock.Unlock()
		},
		Connected: func(bool) {},
		Failed:    func(err error) { t.Logf("web: %v", err) },
	})
	return made
}

// inOrder says each of words is in line, each after the one before.
func inOrder(line string, words ...string) bool {
	at := -1
	for _, word := range words {
		next := strings.Index(line, word)
		if next <= at {
			return false
		}
		at = next
	}
	return true
}
