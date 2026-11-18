package frontend

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

// read is one of the page's files, as embedded.
func read(t *testing.T, name string) string {
	t.Helper()
	data, err := Files.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// The page embedded is the one web/build.sh copies: index.html the same.
func TestThePageIsBuilt(t *testing.T) {
	source, err := os.ReadFile("../../web/index.html")
	if err != nil {
		t.Fatal(err)
	}
	if read(t, "index.html") != string(source) {
		t.Fatal("index.html differs from web/index.html: run wui/web/build.sh")
	}
}

// The tape and Advanced have no key (the owner, 2026-11-13): the page has
// both toggles, no tip names Alt+T or Alt+A, the bundle no longer listens
// for those keys (the code of T or A), and a check box with the focus is
// not a field (isField), so the keys still reach the keypad.
func TestTheBoxesHaveNoKeys(t *testing.T) {
	page := read(t, "index.html")
	for _, want := range []string{`id="show-tape" aria-pressed="false"`, `id="advanced" aria-pressed="false"`} {
		if !strings.Contains(page, want) {
			t.Errorf("the page has no %q", want)
		}
	}
	for _, gone := range []string{"Alt+T", "Alt+A", "Ctrl+T", "Ctrl+A"} {
		if strings.Contains(page, gone) {
			t.Errorf("the page still names %s", gone)
		}
	}
	script := read(t, "app.js")
	for _, gone := range []string{`"KeyT"`, `"KeyA"`} {
		if strings.Contains(script, gone) {
			t.Errorf("app.js still listens for %s", gone)
		}
	}
	// a box clicked keeps the focus but not the keys: they reach the keypad
	if !strings.Contains(script, `!=="checkbox"`) {
		t.Error("app.js takes a check box for a field: the keys typed after clicking one go nowhere")
	}
}

// No Sign out (the owner, 2026-11-14): neither the page nor the bundle has
// one, nor a POST /logout. The notice of a session ended (id
// session-ended, an alert, hidden until then) names the command that opens
// a new one, `office-calculator-wui open`; the bundle shows it on a 401 or
// 403 from the page itself, and gives up reconnecting, only when GET
// /sign-in said sign-in is on: off (the default) nothing ends the page.
func TestNoSignOutAndTheEndedNotice(t *testing.T) {
	page := read(t, "index.html")
	for _, want := range []string{
		`<section class="card ended" id="session-ended" role="alert" hidden>`,
		`<h2>Session ended</h2>`,
		`<p>This page's session has ended. To open a new one, run <code>office-calculator-wui open</code> in a terminal.</p>`,
	} {
		if !strings.Contains(page, want) {
			t.Errorf("the page has no %q", want)
		}
	}
	script := read(t, "app.js")
	for _, unwanted := range []string{"sign-out", "Sign out", "/logout"} {
		if strings.Contains(page, unwanted) || strings.Contains(script, unwanted) {
			t.Errorf("the page or app.js has %q", unwanted)
		}
	}
	for _, want := range []string{`"session-ended"`, `redirect:"manual"`, `"opaqueredirect"`, `.abort()`, `"/sign-in"`, `.on===!0`} {
		if !strings.Contains(script, want) {
			t.Errorf("app.js has no %s", want)
		}
	}
	if !endsOnlySignedIn.MatchString(script) {
		t.Errorf("app.js's endSession is not held back with sign-in off")
	}
}

// endsOnlySignedIn is endSession's start in the minified app.js: nothing
// done when the page has ended already or sign-in is off.
var endsOnlySignedIn = regexp.MustCompile(`function \w+\(\)\{\w+\|\|!\w+\|\|\(\w+=!0,\w+\.abort\(\)`)

// signOutAtOnce is Sign out's click handler in the minified app.js: the
// logout fetched with keepalive, its promise's failure dropped, then a call
// (endSession) right after, nothing chained to the answer.
var signOutAtOnce = regexp.MustCompile(`"sign-out"\)\.addEventListener\("click",\(\)=>\{fetch\("/logout",\{[^}]*keepalive:!0[^}]*\}\)\.catch\(\(\)=>\{\}\),\w+\(\)\}\)`)

// Undo and Redo: two buttons after the toggles in the top bar, as the
// desktop UI's title bar has them, off until the daemon's state says there
// is something to take back or make again; Ctrl+Z, and Ctrl+Shift+Z or
// Ctrl+Y, reach the daemon's Undo and Redo (after the check that leaves a
// field's keys to the field).
func TestUndoAndRedo(t *testing.T) {
	page := read(t, "index.html")
	for _, want := range []string{
		`<button type="button" class="icon" id="undo" aria-label="Undo" title="Undo: take back the last change (Ctrl+Z)" disabled><svg`,
		`<button type="button" class="icon" id="redo" aria-label="Redo" title="Redo: make again what Undo took back (Ctrl+Shift+Z, Ctrl+Y)" disabled><svg`,
	} {
		if !strings.Contains(page, want) {
			t.Errorf("the page has no %q", want)
		}
	}
	bundle := read(t, "app.js")
	for _, want := range []*regexp.Regexp{
		regexp.MustCompile(`if\(\w+==="Ctrl\+z"\|\|\w+==="Ctrl\+y"\)\{\w+\.preventDefault\(\),\w+==="Ctrl\+z"&&!\w+\.shiftKey\?\w+\(\):\w+\(\);return\}`),
		regexp.MustCompile(`function \w+\(\)\{\w+\(\w+=>\w+\.Undo\(\)\)\}function \w+\(\)\{\w+\(\w+=>\w+\.Redo\(\)\)\}`),
		regexp.MustCompile(`\("undo"\)\.disabled=!\w+\.canUndo`),
		regexp.MustCompile(`\("redo"\)\.disabled=!\w+\.canRedo`),
	} {
		if !want.MatchString(bundle) {
			t.Errorf("the bundle has no %s", want)
		}
	}
}

// The page has the desktop UI's controls, signed off (2026-11-16): a top
// bar with show tape, advanced and 1k sep (toggles: aria-pressed, the
// daemon's state; the window's names and tips, icons where the window has
// icons: 2026-11-18), then Undo, Redo and Settings, in that order; Office's tax rate under the keys ("Office tax %", while
// advanced); the tab bar at the foot, after the calculator and the tape.
// The old words ("Show tape", "Advanced", "1,000 separators") are gone.
func TestTheWindowsControls(t *testing.T) {
	page := read(t, "index.html")
	bar := regexp.MustCompile(`(?s)<header class="bar"[^>]*>(.*?)</header>`).FindStringSubmatch(page)
	if bar == nil {
		t.Fatal("the page has no top bar")
	}
	at := -1
	for _, want := range []string{
		`id="show-tape" aria-pressed="false" aria-label="show tape" title="show tape: every sum worked out, beside the keys"><svg`,
		`id="advanced" aria-pressed="false" aria-label="advanced" title="advanced: every tab, Office, TAX, Currency, Science, Math, Programmer, Financial, Date &amp; units"><svg`,
		`id="grouping" aria-pressed="true" title="Thousands separators: group the digits by thousands, 1,234,567">1k sep</button>`,
		`id="undo"`, `id="redo"`, `id="settings" aria-label="Settings" title="Settings: the theme"><svg`,
	} {
		next := strings.Index(bar[1], want)
		if next <= at {
			t.Fatalf("the top bar has no %q after the controls before it:\n%s", want, bar[1])
		}
		at = next
	}
	for _, gone := range []string{"> Show tape", "> Advanced", "1,000 separators", `type="checkbox"`, ">Tax % "} {
		if strings.Contains(page, gone) {
			t.Errorf("the page still has %q", gone)
		}
	}
	keypad, tax, tape, tabs := strings.Index(page, `id="keypad"`), strings.Index(page, `<label>Office tax % <input type="text" id="tax"`), strings.Index(page, `id="tape"`), strings.Index(page, `id="tabs"`)
	if keypad < 0 || tax < keypad || tape < tax || tabs < tape {
		t.Errorf("not keys, tax rate, tape, tabs in that order: %d, %d, %d, %d", keypad, tax, tape, tabs)
	}
	if !strings.Contains(page, `<div class="settings" id="tax-rate" hidden>`) {
		t.Error("Office's tax rate is not hidden until advanced")
	}
	script := read(t, "app.js")
	for _, want := range []string{`"aria-pressed"`, `"show-tape"`, `"grouping"`} {
		if !strings.Contains(script, want) {
			t.Errorf("app.js has no %s", want)
		}
	}
}

// Strict parity (the owner, 2026-11-18): the page shows nothing the
// window's calculator does not: no sentence in the empty tape, no "Grand
// total" footer under it, no tip on Clear tape, no Remove on every row of
// a table (one under it, for the selected row, as the window's).
func TestNothingTheWindowHasNot(t *testing.T) {
	page, script := read(t, "index.html"), read(t, "app.js")
	for _, gone := range []string{"Grand total</span>", `id="grand-total"`, `title="Forget the tape`} {
		if strings.Contains(page, gone) {
			t.Errorf("the page still has %q", gone)
		}
	}
	for _, gone := range []string{"Results show here", `"grand-total"`, ": line "} {
		if strings.Contains(script, gone) {
			t.Errorf("app.js still has %q", gone)
		}
	}
	for _, want := range []string{" the selected line (Delete)", `"row-action-bar"`} {
		if !strings.Contains(script, want) {
			t.Errorf("app.js has no %q", want)
		}
	}
}

// Themes (the owner, 2026-11-18): Light, the default, and Dark alone,
// picked in Settings › Appearance and kept in this browser; the page no
// longer follows the system's colour scheme.
func TestLightOrDark(t *testing.T) {
	page, script := read(t, "index.html"), read(t, "app.js")
	if strings.Contains(page, "prefers-color-scheme") {
		t.Error("the page still follows the system's colour scheme")
	}
	for _, want := range []string{`:root[data-theme="dark"]`, `<dialog class="settings-dialog" id="settings-dialog"`, `value="light" checked> Light</label>`, `value="dark"> Dark</label>`} {
		if !strings.Contains(page, want) {
			t.Errorf("the page has no %q", want)
		}
	}
	if got := strings.Count(page, `name="theme"`); got != 2 {
		t.Errorf("%d themes offered, not 2", got)
	}
	if !strings.Contains(script, `"office-calculator-wui-theme"`) {
		t.Error("app.js keeps no theme")
	}
}
