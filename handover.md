# handover

Where office-calculator stands, for whoever picks it up next (a new
Claude session included). Written 2026-11-09. Read readme.md for what the
calculator is and how it is laid out, and this app's rows in goframework's
ledger (`/home/user/go/src/goframework.io/app-requests.md`) for what the
framework lacks; this file is what neither says.

> **Since 2026-11-09 goframework-gaps.md is retired** (its last version is at
> 7eb47db; a "goframework-gaps.md #N" in the code or the docs means that file).
> What office-calculator needs from the framework, and what it still has to adopt,
> is in the framework's one ledger, `/home/user/go/src/goframework.io/app-requests.md`.
> New needs go by message to the framework session, with a row added
> there (../CLAUDE.md, "The loop"). Read every "log a gap in
> goframework-gaps.md" below that way.

## 2026-11-27: webui, socket folders

- The owner, 2026-11-27: the WUI's open and link are goframework's app-plugin/client/ensure/webui (R408), its own serve.go and open-page code gone; checked on desk offline: with nothing running, link printed the address, open started the server and the page answered; the daemon's Unix socket is in disk.SocketFolder(runtime, len(name)) (R411), the same rule for the daemon, its is-it-running check and the UIs, so a deep %TEMP% or $TMPDIR no longer breaks bind.

## 2026-11-26: Run

- The owner, 2026-11-26: the ui roles (gui, tui, wui) in appkatalog-app.json; the WUI's `open` starts its server when nothing answers (serve.go, the suite's one shape: app-plugin/client/ensure at the page's address, this program, under a lock in the runtime folder, 10 s), then opens the signed link (test: TestOpenStartsTheServerFirst).

## 2026-11-26: the release's platforms

- This release's platforms (the owner, 2026-11-26): linux/amd64, linux/arm64, windows/amd64, windows/arm64, freebsd/amd64, darwin/amd64 and darwin/arm64 (an unsigned preview) in appkatalog-app.json, each command's path per system (.exe on Windows, zip there); `./build-all.sh` (PLATFORMS= for some) builds every release program into dist/<os>-<arch>/bin from goframework.io tools/footprint-apps.json's list (tags, -H windowsgui, cgo). Checked: every program built for all seven, offline against the workspace.

## the project in one paragraph

A desk calculator in Go on goframework.io. office-calculatord, the daemon,
owns one calculator shared by every UI. The UIs are separate binaries
that only draw what the daemon describes: tui/ (terminal-ui), gui/
(desktop-ui) and wui/ (a TypeScript page on app-client-typescript, served
by a small Go server that passes its WebSocket on to the daemon, as
commander-wui does). The daemon describes everything a UI shows: the
tabs, each tab's keypad, the display, and a form for tabs that have one.
There are nine tabs: Simple, Office, TAX, Currency, Science, Math,
Programmer, Financial, Date & units. The contract is calcapi/calcapi.go,
and its Go and TypeScript stubs are generated from it.

## the owner's rules

- Git: never add Claude as an author or contributor. No `Co-Authored-By:
  Claude` trailer, no "Generated with Claude Code" line, no footer, in
  commits, PRs or tags. Commits are the owner's alone. This is in
  ~/.claude/CLAUDE.md and overrides any default attribution.
- Commit locally when asked; push nothing until the owner says so. The
  repository is on `dev`, committed.
- Develop against the **local** goframework at ~/go/src/goframework.io,
  never a published copy. The point is to find what the framework lacks
  and report it fast.
- Use the framework for everything it offers. Where it falls short, keep
  the smallest workaround and add a row to the ledger (and message the
  framework session): what we need and why, what the framework does today,
  the workaround we keep (with its file), and a suggested API. A row moves
  to Closed only once the fix holds in our own use, with a line on how
  that was checked.
- Asked for "run them so I can try": start the daemon and all three UIs
  (see below).

## building, testing, running

```sh
python3 ~/go/src/goframework.io/tools/app-workspace.py .   # go.work (not in git)
./build.sh web                                             # the page, then bin/
GOPROXY=off go test -race -count=1 ./...
for os in linux windows darwin freebsd; do GOOS=$os GOPROXY=off go vet ./...; done
GOPROXY=off go generate ./calcapi                          # after changing calcapi
```

Running, as done for the owner:

```sh
setsid nohup bin/office-calculatord &        # first; socket in $XDG_RUNTIME_DIR, ws://127.0.0.1:50110/clients
setsid nohup bin/office-calculator-wui &     # http://127.0.0.1:50111/: needs a session
bin/office-calculator-wui open               # opens http://127.0.0.1:50111/ (sign-in off, the default; `link` prints it)
setsid nohup bin/office-calculator-gui &
setsid nohup konsole --hide-menubar -e "$PWD/bin/office-calculator-tui" &
```

- **Stopping:** stop processes by pid (`pgrep -af office-calculator`, then
  `kill <pid>`). Never `pkill -f "bin/office-calculator"`: it once killed
  the shell running it.
- **State:** the daemon keeps it in
  ~/.data/office-calculator/calculator.json (settings in
  ~/.config/office-calculator; the socket and token in
  /run/user/<uid>/office-calculator), the same names in the home folder on
  Windows and macOS (UserPlaces since 2026-11-13, the owner's decision).
- **Scratch runs:** use a temporary HOME (the XDG base variables no longer
  move UserPlaces' folders) and other ports (e.g. 50410/50411), as e2e/
  does.

## 2026-11-18: goframework R298, R301, R303 adopted

- R298: tui/view_test.go reads the buttons' state (`Button.Disabled()`, `Title()`) where it compared painted cells: Undo and Redo greyed while the daemon has nothing to take back or make again, the row action's button while no row is.
- R301: tui/settings.go keeps no theme code of its own: terminal-ui-widgets/owntheme's page (its note set to the calculator's words), the same file office-calculator-tui-theme.json; tui/main.go starts with `owntheme.Apply`.
- R303: the dialog re-fill after a theme change is gone; TestSettingsLightOrDark (which failed without it) passes without it.
- Checks: go test -race ./...; vet on linux, windows, darwin, freebsd; the full pre-try gate.

## 2026-11-18: parity round 3 (the owner's answers to round 2's questions)

- **Alt+X quits the TUI** (answer 1, every TUI): app.quit is Alt+X alone; the top line's × stays; Ctrl+Q stays M− (answer 2); the window has no Alt+X. Tests TestTheWindowsKeysAlone; e2e/smoke/vm.py starts a second TUI and ends it with Alt+X.
- **Alt stand-ins only where needed** (answer 6, rule 3): the Alt+Tab, Alt+Shift+Tab, Alt+Shift+Z, Alt+Enter and Alt+mark stand-ins are bound only where the terminal lacks the kitty keyboard protocol (`App.Terminal().Capabilities.KittyKeyboard`, which terminal-ui had all along: goframework R302 closed, no framework change); tui/main.go `legacy`, `withLegacy`, `bindLegacy` (the commands made before the terminal is known, rebound in `App.After(0)`). Test TestLegacyStandIns (both kinds of terminal).
- Terminal-only keys: none bound already (Ctrl+L, Ctrl+C quit, Ctrl+Z suspend).
- Checks: go test -race ./...; vet on linux, windows, darwin, freebsd. Pre-try gate (office-r3c): PASS.

## 2026-11-18: parity round 2 (the owner's answers to round 1's questions)

The owner's rules: TUIs and pages take the GUI's keys and no other; Light
(default) and Dark the only themes; nothing the GUI does not show. Table:
the session's scratchpad parity/office-calculator.md, "Round 2".

- **Keys (TUI):** dropped Ctrl+K (clear tape), Ctrl+G (1k sep), Ctrl+E
  (tax rate), `c` (copy), F5 (redraw), Ctrl+Left/Right, Ctrl+PgUp/PgDn;
  terminal-ui's own Ctrl+L (redraw) and Ctrl+C (quit) unbound. **Ctrl+C
  copies** the value and **Ctrl+V types the clipboard** (OSC 52's answer,
  else the last copied), as the GUI. The GUI has no quit key (its title
  bar's close): the TUI's top line ends with **"×"**, which quits (a
  click, or Shift+Tab from the keys and Space). No line of key hints any
  more (the GUI has none; tips say the keys). Tabs titled as the GUI's
  (no "1 " prefix); the frame has no title.
- **Older terminals (rule 3):** Ctrl+Tab, Ctrl+Shift+Tab, Ctrl+Shift+Z
  and Ctrl+Enter (Office's total, a form's primary button) are also on
  Alt with the same key (`withLegacy`/`legacyKey` in tui/main.go), bound
  always: terminal-ui cannot tell whether the kitty protocol is on
  (**goframework R302**, filed), so the tips name the GUI's keys alone.
- **Themes:** TUI Settings (top line, after Redo): Appearance, Light
  (default) or Dark, applied at once, kept in
  ~/.config/office-calculator/office-calculator-tui-theme.json
  (tui/settings.go, on terminal-ui-widgets/owntheme since R301 landed,
  2026-11-18; the open dialog follows the theme by itself, R303).
  Page: a gear opens a dialog, Light (default) or Dark, kept in
  localStorage `office-calculator-wui-theme`; prefers-color-scheme is no
  longer followed.
- **Page:** show tape, advanced, Undo, Redo and Settings are SVG icons
  (the framework's IconTape, IconMoreFunctions, IconUndo, IconRedo,
  IconSettings shapes; names in aria-label, the GUI's tips); 1k sep stays
  words. The empty tape's sentence, the "Grand total" footer and Clear
  tape's tip are gone.
- **Tables with a row action (Currency's, TAX's):** as the GUI's, one
  Remove under the table for the selected row, greyed while none, and
  Delete (TUI: Enter on a row and the "Enter or Delete" hint gone; page:
  rows selected by a click or Up/Down, no Remove on every row).
- **Office tax %** is a Tab stop in the TUI now (Ctrl+E gone): after the
  keys, before a side panel's fields (terminal-ui's focus is tree order;
  the GUI has it after the panel).
- **Tests:** tui TestTheWindowsKeysAlone, TestLegacyKeys,
  TestSettingsLightOrDark, TestRowActionUnderTheTable (and the old ones
  moved to the GUI's keys); wui/internal/frontend TestNothingTheWindowHasNot,
  TestLightOrDark; e2e TestSmoke (no hints, Ctrl+G does nothing, Ctrl+C
  copies, Settings › Dark kept in the file, × quits); vm.py (the page's
  icons and order, light under a dark system scheme, Settings › Dark kept
  over a reload, then Light; TUI Ctrl+C copies, Shift+Tab + Space quits).
- **Checks:** go test -race ./...; vet on linux, windows, darwin, freebsd;
  pretry PASS (2026-11-18; TUI and page shots looked at).
- **The GUI is unchanged** (no file under gui/ touched).
- **For the owner:** the TUI's quit is the "×" on its top line (no key,
  as the GUI); the TUI's toggles, Settings and × take the focus with Tab
  (the GUI's title bar buttons do not), so a keyboard reaches them; the
  TUI keeps words where the GUI has icons.

## 2026-11-17: the TUI and the WUI in step with the signed-off GUI

The owner signed off the GUI (rounds 1-2, Undo/Redo before Settings,
"1k sep", Office XP). The terminal and the page now have the same
controls, in the same order and places, each in its own medium. The
three-way table: the session's scratchpad parity/office-calculator.md
(summarised here).

- **The top line / top bar is the GUI's title bar:** the room at its
  start, then "show tape", "advanced", "1k sep" (toggles lit while on:
  terminal-ui Button.SetOn in the TUI, `aria-pressed` buttons in the page),
  then Undo and Redo (greyed while State.CanUndo/CanRedo say nothing to
  do). Words and tips are the GUI's (its show tape and advanced are icons
  whose words are their names). The TUI's toggles stay in Tab order (no
  key of their own; 2026-11-13); its Undo/Redo are not (they have keys).
  The old "Show tape"/"Advanced" boxes on the TUI's bottom line and the
  page's settings row are gone, and "1,000 separators" is "1k sep".
- **The tabs are at the foot** in both, under the keys and the tape
  (the page's nav after the tape card; the TUI's bar over the key hints).
- **Office's tax rate** is "Office tax %" under the keys while advanced
  in both. In the TUI it is a field (Enter sets it, Escape goes back; not
  a Tab stop, so Tab still goes from the keys to a tab's form); Ctrl+E
  goes to it (was a dialog).
- **The TUI's tape** has the GUI's "Clear tape" button at its head.
- **Ctrl+Tab / Ctrl+Shift+Tab** (the GUI's) step the TUI's tabs too,
  where the terminal reports them (kitty keyboard protocol); the TUI's
  Ctrl+Left/Right and Ctrl+PgUp/PgDn stay.
- **Kept, for the owner (not decided here):** Settings › Appearance has
  no TUI/WUI counterpart (the terminal's colours; the page follows
  prefers-color-scheme); the TUI's own keys Ctrl+K (clear tape), Ctrl+G
  (1k sep), Ctrl+E (tax rate), `c` (copy: Ctrl+C quits a TUI), F5
  (redraw) have no GUI twin; the page's tape keeps its empty text and
  "Grand total" footer, which the GUI's has not; the TUI and page use
  words where the GUI has icons.
- **Tests:** tui TestTheWindowsControls (order, toggles, Undo greyed and
  clicked, tabs under the keys and the tax rate, Ctrl+E, Ctrl+Tab, Clear
  tape); wui/internal/frontend TestTheWindowsControls; e2e TestSmoke's
  terminal steps (the top line's order, advanced's tabs at the foot and
  the tax field, Ctrl+E, Undo/Redo buttons, 1k sep clicked, Clear tape);
  e2e/smoke/vm.py's page steps (the top bar's order and place, the tabs
  under the keys and the tax rate, the page's 1k sep, Undo and Redo,
  advanced with the rate typed in the page and seen in the terminal).
- **The TUI's keypad closes its rows up where the room is short**
  (`keypadBox`: the line over and under the keypad goes first, then the
  lines between its rows; was: rows together only for keypads over 6
  rows). Found by the gate: in desk's 80x24 terminal,
  advanced, the top line, the tax rate, the tabs and the hints cut
  Simple's last row. TestEveryKeyOnASmallTerminal (80x24 and 110x34,
  every tab: failed before), and vm.py waits for that row.
- **The TUI focuses the keys from the start** (`app.Do(display.Focus)`:
  the first toggle on the top line took it before the daemon answered).
- **The gate's first GUI step (pre-existing, not this round's change):**
  with the GUI untouched (checked with this round's changes stashed) the
  gate failed twice, "gui's window grew from 337x517 to 347x524": the
  sway frame turn (R266) now comes after pretry's settle. vm.py focuses
  the window and takes the size it settles at then (noted in the report),
  as it already did after the first tape toggle. Worth a look by whoever
  owns gui/ or R266.
- **Checks:** go test -race ./...; vet on linux, windows, darwin,
  freebsd; the pre-try gate PASSES (2026-11-17, 26 VM steps; the TUI's
  and the page's shots looked at).
- **Framework:** R298 closed 2026-11-18: the tests read
  `Button.Disabled()`/`Title()` (TestTheWindowsControls,
  TestRowActionUnderTheTable).
- **The GUI is unchanged** (no file under gui/ touched).

## 2026-11-15: the smoke tests, the pre-try gate (the owner's decision)

**After every change run `go test ./e2e/`** (about 10 s: the smoke's host
part with the other end-to-end tests). **Before telling anyone the app is
ready to try, run the full gate:**
`python3 ~/go/src/goframework.io/tools/pretry.py office-calculator`
(the race suite, the build as the try folder's build.sh does it, and the
VM smoke; screenshots, report and verdict in ./pretry-<date>/; its
docstring is the manual). The smoke is the app's regression test too:
when a feature lands or a bug is fixed, add its step.
The gate's default includes **w11** (2026-11-20; `--steps w11` alone):
`e2e/smoke/w11.py` (smoke.json's "w11"): the daemon, the GUI (fits,
12+34 makes 46; no destructive question to ask), the TUI in Windows
Terminal, the page in Edge. PASS.

- `e2e/smoke_test.go` (TestSmoke, host, no display): the four programs
  built as they ship (apptest.Build), fresh folders; the daemon, the web
  UI's server (its page, app.js, and its /clients WebSocket reaching the
  daemon as the page's does), the TUI in a pseudo-terminal
  (`e2e/tty_test.go`: terminal-pty and terminaltest; a copy of
  comms-chat-lan's, goframework R236 asks apptest for it), the GUI's
  `--headless` frame. 19 named steps: an expression's result while
  typing, Enter onto the tape, ≈, Escape, M+, Show tape and Advanced by a
  click on the TUI's boxes, Alt+2, Office's column, Ctrl+Z/Ctrl+Y,
  Ctrl+G, the web's keys seen in the TUI, Advanced off, Ctrl+C. Each step
  is checked in another UI (the web side's state). With SMOKE_OUT set
  (pretry.py sets it) the TUI's screens are kept as HTML and text, and
  pretry renders them to PNG in desk's Chromium.
- `e2e/smoke/smoke.json` (what to build and test) and `e2e/smoke/vm.py`
  (desk, sway headless at 1366x768, the programs pushed): daemon, GUI in a
  real window (driven by AT-SPI's names "show tape", "advanced",
  "1,000 separators", "Undo", "Redo", "Settings", and wtype's keys), TUI
  in desktop-ui-sample-terminal, WUI in Chromium; 24 steps, every GUI
  picture checked to fit the screen and not to grow past its first size
  unless the step grows it on purpose.
- **Found by the first run (not fixed, for whoever owns gui/):** advanced
  with the tape on the Programmer tab makes the window **1321x810 on a
  1366x768 screen** (the keypad's last rows below the screen's edge;
  vm/gui-tab-7.png); TAX is 875x758, Currency and Science 1311x708. The
  refit (gui/view.go `refit`, gui/layout.go) does not bound the size by
  the screen (`Window.Screen` gives it); under sway nothing else does.
- Times (2026-11-15): go test -race ./... 27-33 s, build 5 s, the VM part
  about 55 s with desk's start and stop; about 90 s in all.

## 2026-11-14: the GUI's look, size and title bar (the owner, after using it)

What changed, all in gui/ (the TUI and the web page keep their "Show
tape" and "Advanced" boxes and Undo/Redo buttons):

- **Light by default, its own theme (goframework R218, owntheme):**
  gui/settings.go. Until a theme is picked the window's own level of the
  cascade (`ui.Options.Theme`) is Breeze 6's light pack, breeze6
  (`lightPack`; the owner's light default for every app, 2026-11-15, was
  Adwaita for a day; breeze, then the framework's light starter, where a
  build has neither), whatever look.json says
  (hangar, the owner's, today). Settings is a gear in the title bar that
  opens a window of its own (`Window.OpenDialogWindow`: the calculator is
  too small for the page) with Appearance (`owntheme.New`); the pick is
  kept in ~/.config/office-calculator/office-calculator-gui-theme.json.
  "Use the shared theme" writes `{}`, and look.json rules from then on
  (no file: light; a file: what it says; an unreadable one: light, said
  on stderr). The GUI links desktop-ui-themes-all (as comms-chat-lan,
  comms-mail and media-player-podcast do), so every look.json theme draws
  and the page lists every pack: office-calculator-gui 15.96 -> 23.45 MB
  (footprint baseline updated).
- **The size (gui/layout.go, `deskLayout`; view.go `refit`):** the main
  area (display over keys) is the basic calculator's 5 by 6 keys, a key
  1.9 by 1.45 control heights (so it follows the text scale), never
  narrower than the title bar, and the same for every tab (a tab with
  more keys has smaller ones). The window is fitted to it before it shows
  (`Window.ContentFitSize`, goframework R227, built for this) and its
  minimum is that size: about 680 by 590 logical pixels at 1x under
  desktop-ui's frame (the title bar decides the width), was 1240 by 760.
- **Tape and advanced grow the window, never squeeze the keys:** the tape
  adds a column on the right, advanced the tab bar over the display,
  Office's tax rate under the keys and, for a tab with keys and a panel,
  the panel's column right of the keys (a form-only tab has its form in
  the keys' place). The window grows by what they need and shrinks back;
  the minimum follows (lowered first when shrinking). A window the person
  made larger keeps what they added (the difference between two fits is
  added). Maximized, full screen or tiled: the size is the desktop's and
  the content shares it (the main area and the panel take extra width,
  the keypad extra height; the tape keeps its width). Given less than it
  needs (a small screen, a compositor holding the size) the tape gives up
  width first, then the panel, then the main area; both scroll. The
  window refits when the shown parts, the display's lines (an error, a
  tab's readouts), the look (a theme, the text scale) or the title bar's
  width (the frame changing) change. In advanced the window changes width
  between tabs with and without a panel, and the nine tabs' titles are
  cut short ("Sim…") where only the main area is under them.
- **Title bar (comms-mail's shape):** `widgets.NewHeaderBar` with
  `win.SetTitleBar` and `style.CaptionMerged`: Undo and Redo as icons at
  its start (`widgets.NewIconButton(style.IconUndo/IconRedo)`, names
  "Undo"/"Redo", tips with their keys); free space (moves the window);
  then "show tape", "advanced", "1,000 separators" as toggle push buttons
  (`Toggle`, `Checked`; lit while on, pressed where a pack has no on
  face), and the Settings gear. None takes the keyboard. Push buttons, not
  tool buttons: most packs draw a checked tool button as an unchecked one
  (goframework R225). Under the desktop's frame the bar is the window's
  first row. Keys unchanged (Ctrl+Z, Ctrl+Shift+Z, Ctrl+Y still await the
  owner's review).
- **Checked:** gui/size_test.go (first size under both frames at 1x and
  2x; tape and advanced grow and shrink with the display and keypad the
  same size; every tab in advanced; the person's own size kept; maximized
  kept; title bar icons, names, toggles; every pack in the build: nothing
  cut, keys at size; light by default and the file's cases; the frame
  changing refits); `go test -race ./...`; vet on linux, windows, darwin,
  freebsd. desk VM with real windows (scratchpad driver on goframework's
  desktop-e2e-rig.py: KWin Wayland, KWin with the X11 backend, sway
  Wayland, sway X11; look.json hangar): first size 682x587 (KWin), the
  window's minimum KWin reports equal to it, show tape 682 -> 988 and
  back, advanced 587 -> 681 tall and back, both together, maximized keeps
  1600x1200 and restores to the first size; sway shots (then Adwaita) show the light theme over
  hangar, the toggles lit, the undo icon's tooltip. Found and fixed in
  the VM: under sway the frame gave the title bar caption buttons after
  the first fit and the gear was cut (now the title bar's width is
  watched). Not run: Windows and macOS windows (their backends' Resize
  and size limits exist: SetWindowPos, setContentSize; untested here);
  KWin's own screenshots (its nested session has no ScreenShot2 here).
- **2026-11-15, Breeze light (the owner, by the coordinator):** the
  default is breeze6. Under it, with the machine's faces on (the
  default), √ and ∛ draw as boxes: Breeze asks for Noto Sans, which the
  machine has and which lacks U+221A and U+221B, and nothing lends them
  (goframework R226; with GOFRAMEWORK_DESKTOP_UI_SYSTEM_FONTS=0 they draw,
  from GoFramework UI). Every other key label draws. Not worked round in
  the app: pinning the face (the theme's FontUI) would take Breeze's own
  face away; the owner's call, or R226's fix. Also found: Science's seven
  columns of Breeze-sized labels did not fit the main area under the
  desktop's frame (the right column cut); the main area now widens to
  what a tab's keys need while that tab shows (layout.go), and
  TestAdvancedGrowsTheWindow checks no key is cut, under the desktop's
  frame (it failed before the change).
- **2026-11-15, a small screen (the pre-try gate's find):** on a
  1366x768 screen advanced, the tape and Programmer asked for 1321x810
  and the last keys went under the screen's edge. desktop-ui now stops a
  content fit at the monitor's work area and slides a grown window back
  onto the screen where the desktop lets it (goframework R238:
  `Window.WorkAreaSize`, `KeepInWorkArea`); `refit` clamps the person's
  extra to it too and asks KeepInWorkArea. The keypad is now gui/layout.go's
  `keyGrid` (equal cells, keys smaller than their natural height when the
  box is shorter), since a widgets.Grid row never goes below its content
  and the last row was cut. TestASmallScreen: a 1366x768 work area, both
  frames, advanced and the tape on every tab: the window on the work area,
  every key inside the keypad.
  The gate then saw the window come back 11 pixels narrower than its
  first size after the tabs (a key's natural width, the look's button
  floor, changed under it in desk): the main area now widens only for
  what the labels need (`keyGrid.need`: the widest label plus a margin
  per cell), never for a push button's own least width.
  The pre-try gate passes (2026-11-15, after 5ef0a8c).
- **2026-11-15, round 2 (the owner tried it again):**
  - no window menu button: `Application.SetHideWindowMenu(true)` (as
    comms-mail and comms-chat-lan).
  - "show tape" and "advanced" are icon toggles (`iconToggle`:
    `widgets.NewIconButton`, Toggle, lit while on; the words are the
    accessible name, "show tape"/"advanced", and the tooltip). Icons: the
    framework's own since 2026-11-16, `style.IconTape` and
    `style.IconMoreFunctions` (goframework R262, desktop-ui 36e4df8, R282);
    TestTheTogglesLitInBreeze checks both are lit (the accent face, the
    mark on it) in breeze6 and breeze6-night.
  - "1,000 separators" (a text toggle, on by default) did not look on: the
    calculator set Checked (the daemon's state, right), but the framework
    drew it faintly: in a merged caption a text toggle wore the push face,
    which Breeze latches with a shade 3 levels from off, and High Contrast
    not at all. Fixed in goframework (R288): a text toggle in a merged
    caption wears the caption control's face, as the icon toggles beside
    it do (desktop-ui-widgets); Breeze draws a latched push button in the
    highlight (desktop-ui themekit); Windows 95's family draws it pushed
    over the dithered well, High Contrast over the selection
    (desktop-ui-themes-win95). TestTheSeparatorsToggleShowsItsState: under
    both frames, in breeze6, breeze6-night and both high-contrast schemes,
    on is nearer the selection colour than off by a clear margin (all 8
    failed before the fix). "1,000 separators" stays words (no mark
    says it better).
  - the window keeps its top left when the tape or advanced shows: the
    toolkit asks for a size only. Measured in desk (frames, x,y w,h):
    KWin Wayland 593,301 413x598 -> tape 737 wide -> 413; advanced
    844x694 -> 413x598, the top left 593,301 throughout; KWin X11 the same
    (593,301; 737; 844x694); sway Wayland 594,300 throughout. sway with an
    X11 window centres it on every configure request (sway's
    xwayland handle_request_configure): 572,279 455 wide -> 410,279 779
    wide. Tried: moving it back after the resize; sway centres the move
    request too, and with the old width (it undid the resize), so it was
    taken out. That one is the compositor's. Found on the way: under X11
    the refit posted from a posted state ran a step late (the window grew
    on the next press); `show` now refits at once. And R248's first-size
    hold put the window back to the 480x560 it was made with under KWin
    Wayland (goframework desktop-ui ebe951e, R260: a program's SetSize
    ends the hold).
  - advanced's tabs are at the foot, under the keys and the tax rate,
    across the tape too; the window is widened to show every title in
    full (`TabBar.NaturalWidth`, goframework desktop-ui-widgets 56139f0,
    R261), the room over going to the tape or left empty, never into the
    keys. The tab bar is drawn as the look's top tabs (no look draws tabs
    hanging down; goframework R263 asks for it).
  - the window is fitted exactly at each change: the size the person gave
    it is no longer kept over a toggle (sway gave the window 2 pixels more
    than asked, and that "extra" stayed: the gate's first size never came
    back). It is also fitted again when the look's control height changes.
  - under sway the frame turns the toolkit's once the window is first
    active (the log says "asked client decorations, got server", then the
    toolkit's frame comes), its border takes 2 pixels of the content, and
    the window is fitted again 2 pixels wider (17c66d1: refit when the
    content's box changes). It happens at the first size the window asks
    for after it maps (the first toggle). The gate's smoke shows and hides
    the tape once before taking the size it comes back to (goframework
    R266 asks why the frame changes after the window shows). The pre-try
    gate passes (2026-11-15, 24 steps, after 0ab7782 and the smoke's
    change).
- **2026-11-16 (the owner):** Undo and Redo moved to the title bar's
  right, just before Settings, after the toggles (the start of the bar is
  free space); "1,000 separators" is "1k sep" (label and accessible name;
  the tooltip "Thousands separators: …").
- **Commits:** this app 0b4766a (and this note); goframework desktop-ui
  6da51e6, ledger 92b8720.
- **Framework:** desktop-ui `Window.ContentFitSize`, `FitToContentSize`
  (R227). Filed: R225 (checked tool buttons not drawn), R226 (√ drawn as
  a box by packs whose machine face lacks it: lumen, fluent, hangar, with
  system fonts on).

## where it stands (2026-11-11)

- All nine tabs work in all three UIs. All tests pass under `-race`, and
  vet is clean on four systems.
- The tape is hidden by default. Show it with the "Show tape" box (GUI,
  WUI, and the TUI's bottom line); it has no key since 2026-11-13. It is
  a saved setting (Settings.Tape), shared by every UI.
- **Framework fixes:** every gap goframework fixed is in use (Fixed table:
  #1–#16). #1, xtend-decimal, is only the rounding, grouping and parsing
  layer: values stay `big.Rat`, so 1 ÷ 3 × 3 = 1 and the Math tab's
  fractions stay exact.
- **Open gaps:** #17–#36 were filed 2026-11-09 against workspace f2e08a1;
  goframework built them in round 2, and R39 (below) adopts them.
- **The state (R13, 2026-11-11):** the daemon keeps `calculator.state`
  as app-spec's newest-state channel: the service calls
  `clients.SetState` in `change`, **under its lock** (the `publish`
  callback must not wait), and `Publish()` once as the daemon starts
  (states are not kept across a restart). The Go renderers take
  `client.OnState` (internal/link), the page `states:` (stub `-states`,
  `CalculatorStates`, calcapi 2.2.0). Each renderer gets the newest state
  at each connection, then each newer one, never an older one, so
  `State.Revision`, link's `latest`, the page's check in render and the
  Reload of State are gone. The page's `onReload` still reads the tabs
  (Modes) at each connection; a state that comes before them is held in
  `newest` and shown once they are here. Test: service's
  TestStatesFollowTheChanges.
- **WUI security:** the web UI's server answers only to its own host
  names (421 Misdirected Request otherwise) and passes on only its own
  page's WebSocket (403 otherwise). The tests are wui/internal/server's
  TestOnlyItsOwnPage, TestOnlyThePagesOriginReachesTheDaemon and
  TestTheDaemonChecksTheOriginToo. Keep this.
- **R25 (c542d86):** the WUI's proxy keeps the page's Origin;
  office-calculatord checks it again against its `origins`.
- **R38 (8ab4220):** the WUI is on networking-http-server's
  helpers (7f4a37f), its own `hosts()` and `guard()` gone:
  `Hosts(LoopbackNames(listen) + hosts)`, `SecurityHeaders("")`
  (PagePolicy; the page has no inline script, only an inline style, which
  PagePolicy allows), `Recover`, the page through `Page` (no-cache with a
  content ETag, 304 on revalidation, instead of no-store; app.js is not
  hashed, so nothing is immutable), and the proxy on `GET /clients` behind
  `Origins(OriginsOf(listen, hosts...))`. office-calculatord's default
  `origins` are `OriginsOf(wui.listen, wui.hosts...)`, from a new `wui`
  object in office-calculatord.json (`{"listen": "127.0.0.1:50111",
  "hosts": []}` by default), so both sides keep one rule: **a name added
  to the WUI's `hosts` goes into office-calculatord.json's `wui.hosts`**
  (an explicit `origins` still replaces the default whole). A WUI
  listening off the loopback interface must name itself in `hosts` (New
  fails otherwise); a bad name is an error at start, not a panic. Tests
  added: TestThePage, TestNamesThatAreNot, daemon's
  TestTheDefaultOriginsAreTheWebUIs. Ledger R38 can move to Closed: it is
  committed.
- **R47:** the WUI's proxy sets the Forwarded header for each browser
  (networking-http-server's `Forward`), and office-calculatord takes it
  from the loopback interface (clienthost's `Proxies`), so
  `Client.Address` is the browser's, the WUI's in `Via`. Nothing reads
  it yet; `Local` still lets every client through the WUI in as local.
  Test: wui/internal/server's TestTheDaemonIsToldTheBrowsersAddress.

- **R39 and R16 (2026-11-10, uncommitted):** round 2 of the framework
  adopted, every UI checked:
  - engine: the display's numbers are xtend-decimal's exponent form,
    `Notation{Group, Exponent: "e", ExponentPlus: true, WholeDigits,
    MantissaDigits: 12}`; `scientific()`, `wide()` and the float64 detour
    are gone, and `group()` is `Notation{Group: ","}.GroupDigits`
    (`thousands`). The calculator's own rule stays here: a whole part has
    at most 22 characters, a minus one of them (`displayWidth`;
    WholeDigits 22 for a positive exact number, 21 for a negative one or
    a float64). Auto mode still rounds to 12 places and trims; through
    `Digits(Precision())` its exponent's digits round half up (`// R7`:
    an "at most n places" Rounding would replace that). What changed,
    checked against the old code over 139,904 cases: the exponent's 12
    digits now round as the settings round (Up, Down; before always
    through float64), and a negative auto value carried to 22 digits is
    written with an exponent (before, 23 characters). Typed numbers with
    an exponent are now grouped before the e (12,345e3), as 12,345.5e3
    already was. Dates: `timex.PeriodBetween` and `timex.Workdays(DateOf,
    DateOf, DaysFrom(Monday, Friday))` in place of DatesSpan and
    DatesWorkdays: the same over 2.4 million date pairs.
  - gui: the display is a `widgets.FieldBox` (the look's well: rounded in
    Adwaita, Breeze and Fluent, checked offscreen), the value
    `style.WeightSemibold`, the tape's tag `DetailTone = ToneMuted`, no
    RequestLayout before the status's SetText (TestConnectionStatus
    checks the label follows its text).
  - tui: the panel's fields are a `widgets.Form` per section (no buttons;
    form.next, form.cancel and form.submit removed, so Enter and Escape
    stay the panel's), `TextField`s and `SelectField`s told through
    OnChange (Left, Right and first letters choose again), the daemon's
    problems through `FormItem.SetError`; results are `LeaderRow`s; the
    value is `widgets.Digits` (hexadecimal and an exponent now large too,
    in heavy lines). TestScaledValue reads OSC 66 cells through
    terminaltest's Cell.Scale/Part. Cost, to ask the framework for (see
    the report of 2026-11-10): a Form puts a blank row between fields and
    its own ScrollView takes a column inside the panel's.
  - all three UIs: the connection's status from app-plugin's
    `client.Options.Status` and app-client-typescript's `onStatus`,
    in words from internal/link's `StatusText` (the page has the same in
    `statusText`): "connecting…", "can't reach the daemon, retrying in
    4s", "lost the daemon, retrying in 1s". The page rebuilt with
    wui/web/build.sh (offline).

- **Basic and Advanced (2026-11-11, the owner's request):** every run of
  the daemon starts basic: Simple alone, no tab bar. `Settings.Advanced`
  (calcapi 2.1.0) shows all nine tabs, in every UI at once, like
  `Settings.Tape`; it is **never kept**: `engine.Save` writes it false and
  `Restore` leaves the calculator's own (so an old calculator.json with
  `"advanced": true` still starts basic), and a kept tab other than
  Simple is not restored while basic (each tab's work is). The daemon
  says which tabs show in `State.Modes` (IDs); `Modes()` still gives all
  nine with their keypads, so a UI switches without asking. Going basic
  from another tab shows Simple (a finished value carried, as SetMode
  does); `SetMode` of a hidden tab is refused ("that tab shows in
  advanced mode only", service's `errHidden`). The UIs: an "Advanced" box
  beside "Show tape" in all three (the TUI's on its bottom line, since
  2026-11-13); no key since 2026-11-13 (it was Ctrl+A, Alt+A in the
  browser: see "keys removed" below). The tab bar is
  hidden while one tab shows; only the shown tabs' Alt+digit keys work.
  While basic, Office's tax rate is hidden too (GUI box, WUI field, TUI's
  ^E and Ctrl+Right hints). Office is no longer the start tab: Simple is.
  Tests: engine's TestStartsBasic, TestAdvancedAndBack,
  TestAdvancedIsNotKept; service's TestBasicAndAdvanced; gui's and tui's
  TestAdvancedToggle; e2e checks it across two renderers and a restart.
  The engine's, gui's and tui's older tests start advanced
  (`newAdvanced`, `start`); `startAs(t, false, …)` starts basic.

## framework changes that concern the app (2026-11-11)

- **R67, a behaviour change, nothing to adopt:** clienthost's Local now
  stops at a client the trusted proxy (office-calculator-wui, R47) says is
  on another machine. office-calculatord sets `Local: true` and trusts the
  loopback interface, so a browser reaching the wui from this machine
  (127.0.0.1, ::1, one of the machine's own addresses) still comes in as
  local; a browser on another machine, which reaches the daemon only when
  office-calculator-wui's `listen` is set off the loopback interface, is
  now refused (the daemon gives no tokens), where it came in as local
  before (app-spec 5947295). Checked against the workspace: build, the
  race tests but e2e (which starts the daemon, not run on the host), vet
  on four systems, all pass.
- **Adopted 2026-11-11:** R13 (adb7ded, above), R17 (73fa90d:
  `DatesParse` is `time.Parse("2006-1-2", …)` within years 1 to 9999; a
  month or day of three or four digits, 2026-001-05, is now refused, the
  only difference over 7.3 million strings), R33 (nothing here), R34
  (1226ba8: the one workaround left, e2e's per-test folders and dialling
  until the daemon listens, tagged `R27`). Ledger 811a15e. Open rows that
  name office-calculator: R14 (decided: build.sh stays); R27 was adopted
  since (below). Checked: race tests (e2e 10 runs),
  vet on linux, windows, darwin and freebsd, the page rebuilt offline,
  footprint --check in goframework.io.

- **R27 adopted (498bb5f, 2026-11-11):** e2e runs on goframework's
  test harness, app-plugin's `apptest` (f07b956): `NewPlaces` gives the
  test its own HOME, XDG_* and a short runtime folder (no bus, no
  display), `Build` builds the daemon, `Start` starts it and returns once
  it says READY=1 on its notification socket (app-as-service does when
  Start returned; on systems other than Linux it dials the listeners
  instead), and stops it at the test's end. The listeners go in
  `OFFICE_CALCULATORD_LISTEN` (comma-separated), not a config file. The
  folders by hand and the dialling until it listens are gone; no `R27`
  left in the tree. Checked: e2e under -race 5 runs, every race test, vet
  on linux, windows, darwin and freebsd. The new apps' template is
  goframework's app-samples/three-uis (cc3d8d2), built on the same.

## checking for framework changes

The owner asks "check for framework changes" from time to time. Do this:

1. Read this app's rows in app-requests.md ("Apps to adopt" first), and
   look at what changed since the last round:
   - `git log` in ~/go/src/goframework.io (its notes);
   - `git log --since=…` in each module folder (each module is its own
     repo).
   - Grep the notes for "office-calculator". desktop-ui.md,
     terminal-ui.md, networking.md, xtend.md and app.md each have a
     section on our gaps, with a "For callers" line saying what of ours
     can go.
2. Rebuild and run the whole suite against the new workspace.
3. Report what is ready to adopt. Adopt it when asked, then move the
   ledger row to Closed (how it was checked) and update the readme.

For large rounds, splitting the work by folder worked well: gui/, tui/,
engine/ with internal/rates/, and daemon/ with wui/, internal/link/ and
internal/service/. Each part reports its gaps, and one place merges them
into the ledger.

## next, when the owner wants it

- **Correct a tape line** and have totals and GT recompute (a desk
  calculator's check-and-correct): the main thing the readme's
  comparison says we lack.
- **A keypad for Financial** (N, I/Y, PV, PMT, FV, as the HP 12C).
  Today it has only a form.
- **Adopt framework fixes** as the ledger's rows for this app land.
- The release list is in ../release-gaps.md (office-calculator's "must"
  rows): first run (F1), undo/redo in the daemon (done 2026-11-14), one key table, a
  user guide and screenshots from VMs, measurements.

## research done

- docs/calculators-research.md: today's calculators, what they allow and
  how they look.
- docs/modes-research.md: which specialised tabs make sense, captions
  only: no screenshot of another calculator is in the repository or its
  history (the 12 non-free ones left on 2026-11-13, the 20 Commons ones
  that came back after it left again the same day, the owner's decision:
  "History rewrite, second pass" below). docs/screenshots/sources.md says
  where the Commons ones can be viewed.
- The readme's "# compared" table came out of both.

## R93 adopted, 2026-11-12 (goframework app-spec fcff154, app-plugin 0d0a3ed)
- calcapi's stub regenerated: it registers Calculator's method table (protocol.RegisterMethods), checked by calculator_stub_test.go; protocol no longer looks methods up by name, so office-calculatord (stripped, linux/amd64) went 12.33 -> 10.82 MB (-12.2%), no <ReflectMethod> in -dumpdep. After a change to calcapi.go, `go generate ./calcapi` as before.

## the cheap sweep, 2026-11-12 (release-gaps.md)
- Version 0.0.1 in all four programs (`var Version`, so a release can set it with `-ldflags "-X main.Version=..."`); `--version` prints it (the GUI and TUI through cliflags, the daemon and WUI before their config). No UI has an About. calcapi.Version (2.2.0) is the API's, unchanged. go.mod untouched (release time).
- The TUI no longer shows tabs and a keypad of its own (engine.New().Modes()) before the daemon answers: no tabs, no keys, the display says "connecting…" until fetchModes brings the daemon's. tui no longer imports engine. Test: TestNothingOfItsOwnBeforeTheDaemon.
- Handover's goframework-gaps.md lines pointed at the ledger.
- Checked: vet on linux, windows, darwin, freebsd; `go test -race` of tui, gui, daemon (one package at a time).
- Left for the owner: the 12 non-free images (history rewrite, the owner's); one key table across the UIs (the Ctrl+A/Alt+A, Ctrl+T/Alt+T question is gone: those keys were removed 2026-11-13).

## R112 (F2) adopted, 2026-11-13: only the owner's user comes in
- Framework: networking-http-server fdde763 (`Launch`), app-spec f90326d (`transport.TokenFile`). Done the commander way (commanderd 9d5579a, commander-wui 2a06314).
- office-calculatord: `Local: true` is gone. `LocalSockets: true` (the unix socket admits the user's programs without a token; a wrong token there is refused); ws:// needs a token: the one in `<runtime>/office-calculator/office-calculatord.token` (`calcapi.TokenFile`, made by `transport.TokenFile`, 0600; identity `owner`) or one of the new `tokens` setting (office-calculatord.json, token -> name). Origins and R47's Proxies unchanged.
- office-calculator-wui: every path needs a session (`launch.Require` on the whole mux, after Hosts, SecurityHeaders, Recover; Hosts still answers 421 first); cookie `office-calculator-wui-<port>`; `POST /logout` behind Origins. The proxy drops the browser's Cookie and Authorization and presents the daemon's token in `Authorization` (read at each connection; `token` / OFFICE_CALCULATOR_WUI_TOKEN overrides the file). The link is printed at start only when stdout is a terminal; `office-calculator-wui link` prints one, `office-calculator-wui open` opens one through system-open by a 0600 page in the runtime folder (`office-calculator-wui-open.html`, no token on a command line); links signed with `<runtime>/office-calculator/office-calculator-wui.key`. No browser is opened at start (as commander).
- GUI, TUI: unchanged on the socket (the default); with `--daemon ws://...` they present `--token` or office-calculatord.token's (`link.Token`).
- The page (wui/web) is unchanged: it never held a token. When a session ends the page shows its connection status ("lost the daemon, retrying"); a reload shows the 401 text. (Since 2026-11-13 it has Sign out and a "Session ended" notice instead: the round's section at the end.)
- Tests: e2e TestOnlyTheUserComesIn (socket without a token admitted, with a wrong one refused; ws:// without or with a wrong token refused, the file's and a configured one admitted; the file 0600), TestTwoRenderersOneCalculator's web renderer presents the file's token; wui/internal/server TestTheSession (401 on every path and the WebSocket without a session, the daemon not reached; a link once, another key's refused; cookie name and flags; cross-origin WebSocket 403 with a session; the daemon gets `Authorization: Bearer <token>`, not the browser's, and no Cookie; cross-site logout 403, logout ends it), TestTheDaemonWantsItsToken (no or a wrong token: 401; the browser's Authorization never reaches the daemon); the older server tests sign in first; wui main_test.go (pageAddress, the link command's key, the open page 0600 and escaped). Mutations caught: Require taken out (7 failures), Cookie kept, Authorization not set, Authorization not dropped; daemon Local in place of LocalSockets.
- Checks: vet linux, windows, darwin, freebsd; `go test -race` one package at a time (wui, wui/internal/server, internal/link, e2e, calcapi, daemon, internal/service, gui, tui).

## R115 (F1, first run) adopted, 2026-11-12: a renderer starts office-calculatord
- Framework: app-plugin 44d30b7 (`client/ensure`, `client/ensure/userservice`). Commit fe062f6.
- GUI, TUI (internal/link): `Options.Ensure` (gui/main.go:89, tui/main.go:94), only on the default socket (not with `--daemon`). link.go:140 calls `ensure.Daemon` before dialling (link.go:231): the user's service first (`userservice.Starter("office-calculatord")`; none is installed today), else office-calculatord next to the renderer or on PATH, detached, its output appended to `<logs>/office-calculatord.log` (UserPlaces("office-calculator").Logs). The display says "starting office-calculatord…"; when it cannot be started it keeps why, short enough for the TUI's 34 cells ("office-calculatord not found" / "failed to start" / "did not start"), in place of the dialling's words (link.go:150), and the whole sentence (with the log's last line and path) goes to `Failed`: a 4 s toast in the GUI, a notice in the TUI. The client dials all the same (a daemon started by hand is found) and the start is tried again at most every 30 s while the connection waits.
- WUI: on the default `ws://127.0.0.1:50110/clients` (`DefaultDaemon`), wui/daemon.go's starter runs ensure at start (wui/main.go:132) and again when a page cannot reach the daemon (the proxy's 502, server.go:177; at most every 30 s), under the renderers' lock (ensure's default since app-plugin d628d46: `start.lock` in `UserPlaces("office-calculatord").Runtime`, by the daemon's name whatever the address), so a WUI and a GUI starting together start one. `GET /daemon` (behind the session) is `{"text","problem"}`: the page (web/src/main.ts:400) shows it in place of "can't reach the daemon" while the daemon is away. The WUI never exits for it. The page was rebuilt with build.sh's tsc and esbuild commands (the committed app.js was first checked to rebuild byte for byte).
- Tests (ensure replaced: no daemon of the user's is ever started): internal/link TestEnsureSaysWhy, TestNoEnsureStartsNothing, TestStartProblem; wui TestStarter; wui/internal/server TestTheDaemonAway. e2e unchanged (explicit addresses, no Ensure).
- Checks: vet linux, windows, darwin, freebsd; `go test -race` one package at a time (calcapi, daemon, e2e, engine, gui, internal/link, internal/rates, internal/service, tui, wui, wui/internal/server): all ok. No UI or daemon launched on the host.
- Open: office-calculatord has no `install` command for a user service (system-service-all's manage could give one; the owner's call whether the daemon should start at login): done 2026-11-13, see the round's section at the end. The GUI's full reason is a 4 s toast; a persistent banner would need a widget of the GUI's own.

## the first browser round, 2026-11-12 (desk VM)
- Headless Chromium 156 in the desk VM (Debian 13), driven over the DevTools protocol from Node 24 (the round's scripts: the coordinating session's scratchpad, wuib/); the programs built for linux/amd64 into that scratchpad, never into bin/; run as an unprivileged user with its own HOME and XDG_RUNTIME_DIR. Collected: console errors, exceptions, failed loads and CSP violations (a securitypolicyviolation listener and Chromium's own log entries).
- Before goframework app-spec 5ed414d no web UI connected: the page's WebSocket opened (the proxy presents the daemon's token at the handshake) and its plugin.connect, which carries none, was refused "no token or certificate"; clienthost now admits it by the handshake's token (R132). Rebuild the daemon against the workspace.
- office-calculator-wui passes: launch link (good once, gone from the address bar,
  the cookie HttpOnly and SameSite=Strict), keypad from the daemon's state, 12+30
  Enter = 42, Alt+T the tape, Alt+A the tabs, a key clicked, POST /logout then the
  page refused; no console error, no CSP violation. The page has no logout control
  (POST /logout from the page): whether it should have one is the owner's (decided: Sign out, 2026-11-13; Alt+T/Alt+A are gone, the drive script clicks the boxes).

## History rewrite, 2026-11-13 (the owner: "Yes, now, with backups")
- **Removed from every commit** (all branches and refs, git-filter-repo
  `--invert-paths`): the 32 research screenshots in docs/screenshots/ (every image docs/screenshots/sources.md listed: the 12 non-free "reference only" ones and the 20 freely licensed ones).
- **Backup** of the whole history before it: `/tmp/claude-1000/-home-user-go-src-github-com-codemodify/7b809a20-a0ed-4fba-a142-31a73b50fbf4/scratchpad/history-backup/office-calculator.bundle`
  (`git bundle create --all`, verified with `git bundle verify` and a
  mirror clone's fsck; checksums in bundles.sha256; the refs before in
  office-calculator-refs-before.txt). `git clone office-calculator.bundle` restores it.
  The folder is under /tmp: copy it somewhere kept before tmp cleaning.
  A kept copy (same checksums, with the commit map): ~/history-backup-2026-11-13/.
- **Every commit ID changed** (dev was b11c9fc, is 3d42e71 before this
  section's commit). Commit IDs quoted above this section, in
  suite-handover.md and in goframework.io's app-requests.md predate the
  rewrite: translate them with `/tmp/claude-1000/-home-user-go-src-github-com-codemodify/7b809a20-a0ed-4fba-a142-31a73b50fbf4/scratchpad/history-backup/office-calculator-commit-map.txt`
  (old new, one commit a line; filter-repo's own map).
- origin re-added with its URL as it was; the remote-tracking refs are
  gone (filter-repo drops them).
- .git: 5.3 MB -> 0.4 MB (after `git gc --prune=now`).
- **The 20 freely licensed images restored** (the owner, after the rewrite):
  the Commons screenshots (MIT, public domain, GPL, CC0, CC BY-SA) are back
  in docs/screenshots/ under their old names, byte for byte from the bundle's
  old dev (b11c9fc, `git hash-object` equal to its blobs); sources.md lists
  exactly those 20 with source, licence and author, plus the licence texts'
  links; modes-research.md's captions show them again where they were. The
  12 non-free ones (Microsoft Store, App Store, Google Play, Apple Newsroom,
  en.wikipedia fair use, speedcrunch.org, soulver.app, numi.app) stay out:
  no file, no row, no link (checked by name). They come back as new
  objects in a new commit; the history before it still has none of the 32.
- The rewrite section's own commit: docs/screenshots/sources.md is a short note (its table is in b20be12), docs/modes-research.md keeps its captions without the images. Checked: `git log --all -- <path>` empty for every removed path, no object of theirs reachable; go build and go vet on linux, windows, darwin, freebsd pass (only documents were removed; no Go file names them).

## The 2026-11-13 apps round (the owner's queue)
- **Keys removed: the tape and Advanced have no keyboard shortcut.** Gone: Ctrl+T and Ctrl+A in the GUI (view.key) and the TUI (its `view.tape` and `view.advanced` commands, and their ^T/^A hints), Alt+T and Alt+A in the page (main.ts's keydown, the boxes' tips). The toggles stay as boxes: "Show tape" and "Advanced" in the GUI's settings row and the page's header as before, and new in the TUI on its bottom line, before the key hints (`widgets.Checkbox`: a click, or Tab to it and Space; the focus goes back to the display after, so the keys are typed again). The freed keys go nowhere: no keypad binds Ctrl+A/Ctrl+T, the GUI's view.key returns false for them, the TUI has no command for them, the page leaves Alt+letter and Ctrl+A to the browser (select all). Tests: gui TestTapeToggle and TestAdvancedToggle (the boxes clicked through the window; Ctrl+T in Science, where t is tan, and Ctrl+A press nothing and change nothing), tui TestAdvancedToggle (no ^A/^T hint, both keys do nothing, the box clicked, Space on it, the focus back on the display), TestTabReachesTheBoxes, and showTape clicks the box; wui/internal/frontend TestTheBoxesHaveNoKeys (the boxes, no Alt+/Ctrl+ T or A in the page, no "KeyT"/"KeyA" in app.js), TestThePageIsBuilt (index.html is web/index.html). The page rebuilt with wui/web/build.sh: the committed app.js was first checked to rebuild byte for byte (with app-client-typescript at fed14c0, the client of that build; the new bundle also carries the client's 9f36d67, R129's wait for plugin.ready). docs/calculators-research.md's section 10.5 (a keyboard map proposed before the build, Ctrl+T in it) is left as the research it is.
- **`office-calculatord install` / `uninstall`** (daemon/install.go), comms-maild's shape: two lone subcommands (main.go checks them right after `--version`, before the configuration), a sentence on success, `office-calculatord: <why>` and exit 1 on failure. Unlike comms-maild (which writes its systemd unit or an XDG autostart entry by hand and runs systemctl), it goes through goframework's system-service-all/manage in the user's scope: `spec.Service{Name: "office-calculatord", Executable: <os.Executable, symlinks resolved>, Scope: ScopeUser, StartAtBoot: true, Restart: RestartOnFailure, RestartDelaySec: 5, Extras systemd Service.RestartPreventExitStatus=3}`, Install, then Start unless a daemon answers on the default socket already ("Installed <unit file>; office-calculatord starts at every login. Started it now." or "... is running now, so the service was not started; it takes over at the next login, or when a UI starts after that one stopped."). The name is the one the renderers' ensure starts first (`userservice.Starter("office-calculatord")`, R115), so a UI after install starts the service, not a detached copy. A manager that refuses Restart for user services (the Windows Run key; `manage.Supports` is not per scope) gets the service without it. `uninstall`: manage.Open in the user scope, Uninstall ("Removed <unit file>. office-calculatord no longer starts at login."; none: "office-calculatord was not set to start at login."); unlike comms-maild's, it stops a daemon the service ran (spec's Uninstall stops first). Also: a second office-calculatord for the user now ends with 3 (`ensure.ExitAnother`, was 1), so ensure waits for the first (R133) and systemd does not restart into the clash. Tests: daemon TestInstallService, TestInstallServiceWithADaemonRunning, TestInstallServiceWithoutRestarts, TestUninstallServiceNotInstalled (stand-ins for manage.New/Open and the socket check: the user's service manager is never reached), TestTheSystemdUnit (systemd's Render, nothing written: ExecStart quoted, Restart=on-failure, RestartSec=5s, RestartPreventExitStatus=3, WantedBy=default.target), TestCommandsAreOnlyThose; e2e TestASecondDaemonEndsWith3. Size: office-calculatord stripped linux/amd64 10.85 -> 11.17 MB (+323 kB, manage's systemd/OpenRC/SysV). Not run: a real install against a service manager (no user manager is touched on the host; a VM round could).
- **office-calculator-wui: Sign out and the session-ended notice.** A `<button id="sign-out">Sign out</button>` at the end of the settings row (beside "Show tape", "Advanced", "1,000 separators", Office's tax rate), no key: a click POSTs /logout (same origin, credentials same-origin, redirect manual), then shows the notice whatever the answer. The notice: `<section id="session-ended" role="alert">` (hidden until then; the page's `<main>` is hidden in its place, so it is in the flow: offsetParent set), "Session ended" and "This page's session has ended. To open a new one, run `office-calculator-wui open` in a terminal." (the program's real subcommand, wui/main.go). Detection (web/src/main.ts, "the session"): when the client's status goes to "waiting" or "closed" (the WebSocket ended or a dial failed), the page probes `fetch("/", {cache: "no-store", redirect: "manual"})`: 401, 403 or an opaque redirect is the session ended; anything else (the daemon away, the web UI away) keeps the reconnecting and its words. A 401/403 from `GET /daemon` (asked while the daemon is away) ends it too. On ended: the connection's AbortSignal (app-client-typescript `signal`) is aborted and the connection closed, so no more dials; later statuses are ignored; the "connecting…"/"lost the daemon" text is cleared; keys and pastes are ignored. Also: a check box is no longer a field to the keydown handler (panel.ts isField), so keys typed after clicking "Show tape" or "Advanced" (now the only way) still reach the keypad, Space still turns the box. Tests: wui/internal/frontend TestSignOutAndTheEndedNotice (the control, the notice's text and `office-calculator-wui open`, the bundle's POST /logout, the probe, the abort), wui/internal/server TestSignOut (the real page served through a session has both; another site's Sign out 403 and the session goes on; Sign out 303; then `/`, `/daemon` and `/clients` 401, what the page reads as ended); TestTheSession unchanged (logout ends the WebSocket). The page rebuilt with build.sh (checked byte for byte before, as above). Browser round prep: the coordinator's drive script calc.mjs clicks `#show-tape` and `#advanced` instead of Alt+T/Alt+A, checks Alt+T/Alt+A now change nothing and a key typed with a box focused reaches the keypad, and ends with `signout(b, "office-calculator-wui")` (no menu); `node --check` passes. Not run: a browser (the coordinator's desk VM round).
- **Next:** the coordinator's browser round (calc.mjs); a real `office-calculatord install` in a VM (systemd user session, launchd, the Windows Run key); comms-maild's hand-written unit and autostart entry could move onto system-service-all/manage as office-calculatord's did.

## browser round, 2026-11-13 (apps round: Sign out)
- office-calculator-wui: 17/17 checks, no console/CSP problem: the tape and Advanced boxes clicked, Alt+T/Alt+A change nothing, a key typed with a box focused reaches the keypad, Sign out shows "Session ended" naming `office-calculator-wui open`, no "connecting…", the page refused after it.
- How: headless Chromium in the desk VM (Debian 13, Node 22.23 restored there: the VM had lost /opt/wuib-node), each app at HEAD (git archive, built on the host with GOPROXY=off); the drive scripts and shots: the coordinating session's scratchpad, wuib/drive and wuib/shots/<app>.
- Ledger: the install command's workaround (daemon/install.go:72, the retry without restart on a manager whose user services refuse it) is R173 (goframework 6c19c35): `manage.SupportsIn(scope, feature)`.

## Sign out at once, 2026-11-13 (suite item 6b)
- **Sign out shows "Session ended" on the click** (suite item 6b, the owner 2026-11-13): the click handler fires POST /logout (`keepalive: true`, so it outlives a tab closed right after; not awaited; its failure dropped) and ends the page's session in the same task; it used to wait for the answer. A logout that fails leaves the page ended all the same: the person asked to leave and the page has given up its connection; the session then lives on at the server until it expires or the program restarts (the page cannot clear its HttpOnly cookie), so a reload of that tab would get back in.
- Where: wui/web/src/main.ts. The bundle rebuilt with web/build.sh's own tsc and esbuild commands (offline, not build.sh itself), after the committed source was checked to rebuild the committed bundle byte for byte (app-client-typescript 9f36d67).
- Tests: wui/internal/frontend TestSignOutAndTheEndedNotice also matches the minified handler (the logout with keepalive, `.catch`, then the end call; no `await fetch("/logout"`).
- Browser check (desk VM, headless Chromium, office-calculator-wui built from the change): 19/19, the /logout held by the DevTools Fetch domain: the notice is up in the click's own task and while the request is unanswered; let go, the page is refused after (401); failed on the way (ConnectionRefused), the page stays ended and the server still answers 200 (the case above). keepalive with redirect "manual" works in Chromium. Script: the coordinating scratchpad's wuib/drive/signnow.mjs.
- Checks: vet linux, windows, darwin, freebsd; go test -race on the touched package; goframework's footprint --check unchanged by this (its one regression, desktop-ui-text-complex, is the framework's own work in flight).

## the folders, 2026-11-13 (suite-handover 6c, the owner's decision)
goframework's UserPlaces (vfs-source-disk 8ca9fc0) puts office-calculator
in ~/.config/office-calculator and ~/.data/office-calculator on every
system (the runtime folder unchanged); no code change here, the daemon's
comment, the readme and this handover name the folders. No migration.

## 2026-11-13: goframework fonts (fonts.md 2.3), step A
- **WUI fonts (step A):** the web UI serves goframework's graphics-fonts/webfonts under /fonts/ (wui/internal/server/server.go): each face of `webfonts.Default()` (GoFrameworkUI-* and GoFrameworkCode-*, Regular, Italic, Bold, Bold Italic; font/woff2, cached a year) and `/fonts/fonts.css`, the `webfonts.CSS("/fonts/", faces)` @font-face rules (no-cache). The page links it (`<link rel="stylesheet" href="/fonts/fonts.css">`) and names "GoFramework UI" first in its UI stacks and "GoFramework Code" first in its monospaced ones (wui/web/index.html; the copy under the embedded frontend folder is the same file, as build.sh copies it: no bundle rebuilt). The page's CSP is unchanged (its own origin's fonts and styles are allowed). Test: wui/internal/server TestThePagesFonts.
- Checked: vet on linux, windows, darwin, freebsd (./...); `go test -race`, one package at a time, of every package the change reaches and the handover calls safe: all pass; no font-only failures.

## History rewrite, second pass, 2026-11-13 (the owner: the rival screenshots go, release-readiness.md blocker 2)
- **Removed from every commit:** the 20 Wikimedia Commons screenshots of other calculators that came back after the first pass (docs/screenshots/*.png, *.jpg: Windows, macOS, GNOME, KCalc, Qalculate!, HP 12C, TI BA II Plus, Sharp, Casio). With the first pass, no screenshot of another calculator is in any commit. 1aae4d4 deletes them from the tree; docs/modes-research.md keeps the captions without images, docs/screenshots/sources.md says where each can be viewed on Commons (licence, author), with no file of it here.
- **Never pushed (checked before):** no refs/remotes or their logs, FETCH_HEAD empty (0 bytes, 2026-11-09 22:41), the reflog has no push, fetch, pull or clone; the first pass's refs-before list held only refs/heads/dev.
- **How:** git-filter-repo `--invert-paths --paths-from-file` (the 20 paths), `--preserve-commit-hashes` (messages unchanged; authors, dates and messages checked identical against the backup). The first pass's .git/filter-repo folder (its already_ran mark) was moved beside the backup. origin re-set to https://github.com/codemodify/office-calculator.git.
- **Proof:** 35 commits; trees with any of the 20 paths: 0; `git log --all -- <paths>`: 0 commits; image files of any kind in any commit: 0; the 20 blob hashes (every version of those paths, listed before) in the object store: 0; the 31 distinct image blobs of the first pass's bundle: 0. reflog expired, `gc --prune=now --aggressive`; fsck clean; .git 4.3 MB -> 0.6 MB.
- **Backup:** `/tmp/claude-1000/-home-user-go-src-github-com-codemodify/7b809a20-a0ed-4fba-a142-31a73b50fbf4/scratchpad/history-backup-2026-11-13b/office-calculator.bundle` (`git bundle create --all`, verified, a mirror clone fsck'd; sha256 beside it; office-calculator-commit-map.txt). The first pass's bundle and ~/history-backup-2026-11-13 still hold the images too.
- **Commit IDs changed** from the restore commit on (the commits before it keep their IDs): 0e6bb9d -> 8fd62f7, 1b7f713 -> 8c557cc, 2d1f72f -> 97498cd, 4369e27 -> 3aed242, 8476826 -> df16f2e, c651708 -> 2f7adbc, cd8212d -> a5df8a1, d13268d -> 9bea01c, eef9011 -> 1aae4d4, fb45b7e -> c79a676. Translated in place in suite-handover.md and goframework.io's app-requests.md; the commit messages still quote the old ones.
- Checks: vet linux, windows, darwin, freebsd; `go test -race` one package at a time (calcapi, daemon, e2e, engine, gui, internal/link, internal/rates, internal/service, tui, wui, wui/internal/frontend, wui/internal/server): all pass.

## Release cleanups, 2026-11-13 (the owner's D6, D7, D8)
- D8: the WUI embeds no source map. web/build.sh bundles without
  `--sourcemap`, app.js.map is gone from the embed and the tree, and
  sourcemap_test.go checks that no .map is embedded and no script names
  one. The bundle is otherwise byte for byte the same. The stripped
  linux/amd64 WUI is 216 KB smaller.

## Undo and redo in the daemon, 2026-11-14 (release item, the owner's 0.0.1 list of 2026-11-13)
- **Where:** engine/undo.go. The engine's Calculator keeps the history, so office-calculatord holds one for every renderer. calcapi 2.3.0 adds `Undo` and `Redo` (`go generate ./calcapi`: the Go and TypeScript stubs) and `State.CanUndo` and `State.CanRedo`. The service's Undo and Redo are ordinary changes: told to every renderer and saved. Nothing happens when there is nothing to take back, and no error comes back.
- **What a step is:** every public mutator of the engine (Press, Type, SetField, Act, SetMode, Recall, ClearTape, SetSettings) runs through `do`.
  - A step is recorded only when the calculator changed: the fingerprint is State (but Notice, Clients, Settings.Tape, CanUndo and CanRedo) plus Save, as JSON. The fingerprint after each change is cached.
  - Digits, `.`, `00`, `000` and A-F typed one after another in a tab are one step (the entry). One field's keystrokes are one step: the TUI tells every keystroke through OnChange. A pasted text is one step.
  - Not steps: "Show tape" (a view, kept as it is when a step is undone) and the rates the daemon fetched (Currency's snapshot leaves out date, source and fetched). SetRates and Restore don't record a step; they drop the cached fingerprint, and Restore forgets the history.
  - Advanced and the tab shown are steps: they are the calculator's mode.
  - A change after an Undo forgets the redo. At most 100 steps (`maxUndo`). The history is not kept across a restart.
- **How:** a step is a snapshot closure: each tab's `snapshot() func()` (a new method of the Tab and formTab interfaces) copies its mutable fields, with slices and maps cloned. Numbers and big.Ints are never changed in place, so a copy of the pointer's value is enough. Expression's `memo` hook carries Math's fraction view (`mathView.as`).
  - Save was not enough to build snapshots from: it leaves out what is typed.
  - Replaying the operations was rejected: tape times come from the clock, and rates are fetched.
  - The fingerprint puts back only Currency's notice and toldNoRates: Fill uses them up. A full snapshot/restore there would hide a lossy snapshot from the walk test (found by mutation).
- **Framework:** goframework has no undo module. The text widgets' histories are private, and office-shared, media-player-image and comms-mail each wrote their own. Ledger R214 asks for a small generic `History[T]`; engine/undo.go is tagged R214.
- **Keys (for the owner's review; the app had none for undo):**
  - Undo: Ctrl+Z. Redo: Ctrl+Shift+Z and Ctrl+Y, in all three UIs.
  - The same keys already undo and redo text in goframework's TextField, TextArea and the terminal's Input (R104), which the calculator's panels and the tax rate field use. A field with the focus keeps them for its own text (the GUI's and TUI's widgets keep the keys even with nothing to undo; the page leaves a field's keys to the browser).
  - TUI: `app.Bind("app.suspend")`, so Ctrl+Z is Undo and the TUI has no suspend key, as commander-tui. The commands are `edit.undo` and `edit.redo`, put last in the key hints: at 110 columns with Advanced on they don't fit and are the ones cut, not Quit or 1,000.
  - GUI: Undo and Redo buttons start the settings row, no focus, enabled from CanUndo and CanRedo, with tips that name the keys. The keys are in view.key, which hears only keys nothing else took.
  - WUI: `#undo` and `#redo` buttons start the settings row (disabled until the state allows), and the keys are in the document keydown after the isField check. The committed bundle was first checked to rebuild byte for byte (esbuild, app-client-typescript 9f36d67), then rebuilt with web/build.sh (tsc passes).
- **Tests:**
  - engine: TestUndoEntriesAndOperations, -ForgetsRedoOnAChange, -SkipsWhatChangesNothing, -MemoryTapeAndClear, -TabsAndSettings, -FieldIsOneStep, -KeepsTheFetchedRates, -RatesSetByHand, -IsBounded, TestRestoreForgetsTheHistory, and TestUndoWalksBackEveryTab: 60 seeds × 90 random changes in every tab, then every step undone and redone, each compared with the fingerprint recorded at that step.
  - Mutations caught: Programmer's tokens, Tax's lines, Financial's values, Dates' map aliased, Office's whole struct, Math's view, the solver's values, the current tab, Currency's manual map aliased.
  - service: TestUndoAndRedo (told to every renderer, a text one step, none after a restart).
  - e2e: TestOneHistoryForEveryRenderer, the contract across two renderers on the real daemon. The web renderer undoes what the terminal typed, the terminal redoes, a change forgets the redo, a restarted daemon has no history.
  - gui and tui: TestUndoAndRedo (keys, buttons and hints; Ctrl+Z in a field leaves the calculator alone; Quit still on the TUI's line).
  - wui/internal/frontend: TestUndoAndRedo (the buttons, and in the bundle the keys, the calls and the disabled state).
- **Checks:** `go test -race ./...` all pass; vet on linux, windows, darwin and freebsd is clean. Size (footprint-apps --update): daemon 11.20 MB (+33 kB), GUI 15.96 (+4 kB), TUI 9.57, WUI 9.41 (+4 kB).
- **Not run:** a browser round of the page's buttons and keys (the coordinator's desk VM; calc.mjs could click #undo and #redo and press Ctrl+Z, Ctrl+Y). The GUI and TUI were only driven headless; no UI was launched.

## Sign-in off by default, 2026-11-14 (the owner; goframework R216)
- **The web UI's launch-link sign-in is off by default.** `office-calculator-wui open` opens `http://127.0.0.1:50111/`, `link` prints it, the start line on a terminal prints it; no key file is made. Any user account on the machine reaches the page; Hosts (421) and Origins (403) stay on, on or off.
- **Turning it on:** `"signIn": true` in `~/.config/office-calculator/office-calculator-wui.json`, `OFFICE_CALCULATOR_WUI_SIGNIN=true`, or `--sign-in` on the command line (anywhere; `link`/`open` take it too, needed when the setting is not in the file). On, behaviour is exactly as before (R112): launch links, the session cookie, Sign out, "Session ended".
- **How:** wui/main.go (`Config.SignIn`, `signInFlag`, `giveLink` plain address with off, `openAddress` through system-open's URI); wui/internal/server/server.go (`Config.SignIn` → `LaunchSettings.Off: !SignIn`, networking-http-server 0ab4307; `GET /sign-in` answers `{"on": bool}`, no-store, behind Require, so 401 when on without a session). The page (wui/web/src/main.ts): `#sign-out` is `hidden` in index.html; `askSignIn()` fetches /sign-in at start and shows it only when on; `endSession` and `checkSession` do nothing unless sign-in is on (a 401 from /sign-in is a session already over). Page rebuilt with wui/web/build.sh (no sourcemap).
- **Tests:** wui/internal/server TestSignInOff (every path 200 without a cookie, /sign-in off, the link plain, the WebSocket reaches the daemon with its token and no cookie, logout harmless, another name 421, another site's WebSocket 403 and the daemon unreached), TestSignInOnTellsThePage (/sign-in 401 without a session, on with one); every older server test now sets `SignIn: true` (exactly the old behaviour); wui TestSignInFlag, TestTheLinkCommandsBothWays (off: plain address printed and opened, nothing made in the runtime folder; on: a launch link and the key); frontend TestSignOutAndTheEndedNotice (the button `hidden`, the bundle's `/sign-in` and the guarded endSession). Checks: `go test -race ./...` all ok; vet linux, windows, darwin, freebsd. Size: office-calculator-wui 9.42 MB (+8 kB), baseline recorded.
- **Not run:** a browser (the coordinator's desk VM round: the page with sign-in off has no Sign out; with `--sign-in` as before).

## No Sign out, 2026-11-14 (the owner: no Sign out button in any web UI, in either mode)
- The settings row's `#sign-out` button and its click handler are gone (wui/web/index.html, src/main.ts); page rebuilt (no sourcemap). With sign-in on, a session ends by idle (12 h) or lifetime (7 days) or a restart, and the "Session ended" notice still shows then; `askSignIn` still asks GET /sign-in, only to hold the ending back when off.
- **Kept:** the server's `POST /logout` (behind Origins, linked from nothing, harmless): tested by wui/internal/server TestLogoutUnlinked (was signout_test.go's TestSignOut; also checks the real page has no Sign out). frontend TestNoSignOutAndTheEndedNotice: neither index.html nor app.js has `sign-out`, `Sign out` or `/logout`; the notice and the guarded endSession are there.
- The coordinator's drive script calc.mjs (its scratchpad, not this repo) ends with `signout(b, "office-calculator-wui")`: it needs another way to end a session (a `POST /logout` from the script, or a restart of the web UI).

## 2026-11-16: Office XP is the default look (goframework R290)
- The owner found the office apps' look unimpressive and chose Office XP (2001), with an original full-colour icon set used only with it. goframework's new pack `officexp` (desktop-ui-themes-officexp 564cfd3, Luna's controls and caption with Office XP's command bars, menus, tabs, combos and icons) is the light default: office-shared ui/look/light `LightPack` (fc1381f) for documents, sheets and present; the calculator's `lightPack` (1908e33). A theme the person picked in Settings › Appearance still wins. The ribbon reads as a menu bar over a docked command bar; its File button stays the accent fill (drawn here, not by the look).
- The smoke drivers expect Office XP in Settings › Appearance; the four pre-try gates pass (2026-11-16).

## 2026-11-20: R236
- e2e drives the TUI through `apptest/terminal` with `In(t)` per step (R236, R343; 175d9b3); tty_test.go gone. pretry.py office-calculator PASS (the VM part on a second run: once "wider: not within 10 s" on show tape, not reproduced).
- R211: no destructive question in the calculator.
- Flake seen once (2026-11-20), no cause found: "wider: not within 10 s" on the first show tape. The step now waits 20 s and, failing, says the window's size, the button's and the page's state; two gate runs PASS. If it repeats, file it with those.

## 2026-11-20: goframework R225 adopted (with R353); R256 checked
- **"1k sep" is a tool button again** (gui/view.go `toggle`): R225 (desktop-ui 6be53f5, desktop-ui-widgets be35742) draws a checked ToolButton pressed in every pack, and R353 (desktop-ui 5b5b2c2, desktop-ui-widgets f1a4e4c) made it a caption control, sized and drawn as the caption's controls in a merged caption and at least a push button's width under the desktop's frame. Words, tooltip, order, no key: unchanged. A toggle ToolButton turns itself over before OnClick, so the click asks the daemon for the state it now shows (`changed(made.Checked)`; the push button's `!Checked` sent the old state back). show tape and advanced stay IconButtons (the caption's held face while on, the owner's 2026-11-15).
- Sizes, the push button's exactly (TestTheSeparatorsToolKeepsItsSize): under the desktop's frame height/width/gap officexp 30/84/4, breeze6 36/89/4, win95 28/84/4, win31 28/86/4, motif 32/84/4, kde1 28/84/4; under desktop-ui's frame officexp 22/84/2, breeze6 26/89/4, win95 22/84/0, win31 18/71/0, motif 18/75/0, kde1 20/84/1, the gap the icons' (R234; where the words need a line, taller than Undo, as approved).
- On and off drawn apart: TestTheSeparatorsToolShowsOnAndOff (Office XP, Breeze 6, Windows 95, both frames; crops looked at: XP's framed tint and its caption held face, 95's sunken bevel), TestTheSeparatorsToggleShowsItsState (R288's Breeze and High Contrast) still passes. Gate: "GUI: 1k sep off and on" now checks the accessible on state both ways and shoots it on again (gui-no-separators, gui-separators-again: XP's held face visible, modest at that size). A note: in Breeze 6 under desktop-ui's frame the tests' crop sits a few pixels left of the button, as it did for the push button (the crop, not the button).
- **R256** (a shared menu letter goes to the first item not dimmed): no test here relied on the old rule; nothing changed.
- Checked: go test -race ./...; vet on linux, windows, darwin, freebsd; pre-try gate (calc-r225) PASS.

## 2026-11-20: goframework R263, R264 adopted; R266's frame logged; R267 checked
- **R263** (desktop-ui-widgets 5402305): the advanced tabs under the keys are `TabBar.Edge = widgets.TabEdgeBottom`, the look's tabs turned over toward the keys. Test TestTheTabsAreTurnedTowardTheKeys. Gate: a step picks Breeze (Plasma 6) light in Settings and shoots the advanced tabs (gui-advanced-breeze); Office XP's are gui-advanced. **The owner has not seen the look:** the pictures are in the gate's out (calc-r264).
- **R264** (desktop-ui bc42956): `show` posts its refit again (`refitSoon`); the at-once call kept for X11 is gone.
- **R266:** the gate logs the window's frame for the framework (e2e/smoke/vm.py `sway_frame`, `kwin_frames`; every run appends out/r266-frames.jsonl): under sway at mapping, focused and around the first toggle (sway's border, rects, geometry); then a nested KWin in desk (desktop-e2e-rig's KWin) runs the GUI from a fresh home on Wayland and on X11, joined to the run's daemon, its frame logged when it maps, settled and after the page turns the tape on and off. First result (2026-11-20): sway maps it with border `csd` while the GUI logs "asked client decorations, got server" and draws no frame; at the first focus the toolkit's frame comes, 337x517 -> 347x524; KWin keeps one frame (347x524) from mapping on both backends. Sent to the framework agent and in R266's row.
- **R267** (a label in a merged caption takes the caption's ink): no workaround here or in office-shared's title bar (the search box draws its own veil and words in the caption's ink, a custom widget, not a Label); nothing to drop.
- Checked: go test -race ./...; vet on linux, windows, darwin, freebsd; pre-try gate (calc-r264) PASS. The run before it (r263-gate) failed once at the first "show tape" (the window not wider within 20 s, button and page on), with the refit still called at once; with R264 and the frame logging the gate passed.

## 2026-11-20: goframework R266 and R357 adopted (the gate's hard checks)
- **R266** (desktop-ui-platform-wayland bf8eed5, desktop-ui 98c5201: before the map a server-side answer to a request for the client's own frame is provisional): the window maps with its own frame under sway, so the gate's tolerance is a hard check: focused, the window is the size it mapped at (`gui.first` no longer taken again); no decoration warning in the GUI's log; under the nested KWin (Wayland, X11) the settled size is the mapped one and the tape off gives it back. The tape shown and hidden once to settle the size is gone: the size the later steps come back to is asserted to be the mapped one. The frame log (out/r266-frames.jsonl) stays.
- **R357** (desktop-ui-platform-wayland 5f8ee0c: a frame held for a frame callback no longer waits for the next event): the first "show tape" waits 10 s again (it was 20 s, the flake "wider: not within 20 s").
- Checked: pre-try gate (calc-r266hard) PASS: sway 347x524 mapped and focused, 617x524 0.3 s after the first toggle; KWin 347x524 from mapping on both backends.

## 2026-11-20: the owner's answers (the icons)
- the app icon (the owner asked for proposals, 2026-11-20): drawn for review, not shipped, in the session scratchpad's office-icons/ (contact.png; a white mark of desktop-ui's refined-hand tool icons on a rounded tile of the app's colour, the suite's appicon style; two candidates per app, src/main.go the generator); the owner picks.

## 2026-11-21: goframework R370 (a dialog wears its owner's frame) checked
- Settings (gui/settings.go, OpenDialogWindow) now has a caption: the owner's (the calculator's) frame, Office XP's, on every OS; before, under sway, it had none. On w11 a close button alone, no system menu. The w11 smoke has a step for it (`owned_dialog`: the frame round the client as the main window's, no system menu bar or item, no minimize or maximize, one title bar; shots gui-settings-1, -2). Under sway its caption shows maximize and close.
- Seen, not new: in Settings › Appearance under sway the "Use the shared theme (Classic 95 Light)" button is cut at its right edge, the same before R370 (the framework's Appearance page in a 560-wide window; on w11 it fits).
- Checked: pre-try gate, desk and w11 (r370-gate) PASS; the w11 step (calc-w11-r370b) PASS.

## 2026-11-21: goframework R374 and R375 checked (Settings)
- R374 (desktop-ui-widgets f862547): the Appearance page's top row wraps; under sway at 560 wide "Use the shared theme (Classic 95 Light)" goes onto a line of its own, whole (it was squeezed beside the filter, its words cut); on w11 it fits beside the filter. R375 (desktop-ui 5061bf9): the dialog's caption has close alone under sway too (it had maximize).
- The desk gate checks both through AT-SPI in "GUI: Settings opens a window of its own": no Maximize, Minimize or Restore among the Settings window's buttons; the shared theme's button below the filter and within the page (its box alone cannot tell it was squeezed: before R374 it lay within the page too).
- Checked: pre-try gate, desk and w11 (calc-r374b) PASS; shots vm/gui-settings-2, w11/gui-settings-2.

## 2026-11-21: the app's icon (the owner's pick: sum (Σ) on slate #4b5a6a)
- Drawn by internal/appicon: desktop-ui's tool icon in the refined hand (style's classic set), white on a rounded tile of the app's colour, lit from the top (the suite's appicon style). The GUI sets it as every window's icon at run time (`SetIcon`, window sizes 16 to 128). `go generate ./gui` (gui/icon.go) writes assets/icon/office-calculator-<size>.png at 16, 22, 24, 32, 48, 64, 96, 128, 256 and 512 (the desktop entry's and packaging's: appkatalog's manifest names them later), and the page's favicon (wui/internal/server/favicon.png, 64 px, embedded; it was a hand-drawn SVG). The TUI has no icon of its own (its window is the terminal's).
- The generator was the scratchpad's office-icons/src; it lives here now, nothing depends on the scratchpad.
- Checked: go test -race ./... (TestIcons/TestIcon; the page servers' favicon tests take the PNG); vet on linux, windows, darwin, freebsd; pre-try gate desk and w11 (icons-gate), the w11 smoke's screen-icon shot shows the taskbar's icon.

## 2026-11-21: goframework R179 (the owner's approval, 2026-11-21)
- go test -race ./... passes with the host's fonts. With the bundled faces alone (GOFRAMEWORK_DESKTOP_UI_SYSTEM_FONTS=0) two GUI tests failed:
  - TestTheSeparatorsToolKeepsItsSize pinned the pixel sizes measured with the host's faces (R225's test); with GoFramework UI a period pack's words are taller than its tiny caption, so "1k sep" takes its line (24 high, R234's rule) and its width follows the words: metrics, not a regression. The test now checks the relations the owner approved (the icons' gap; Undo's height under the desktop's frame, at least it under the toolkit's; a width of words), passing either way. No golden re-recorded (0).
  - **Refused as a bug, not changed:** TestConnectionStatus: "can't reach the daemon, retrying in 4s" gets 287 px of the 291 its words need on the display's status row with the bundled faces: the status is clipped. The display's top row (DEC F, the status) does not make room for the longest status in GoFramework UI; to fix in the app (elide or wrap the status, or give the row its width).
- Gates: pre-try gate desk and w11 PASS (icons-gate; the test change since only in gui's tests).

## 2026-11-21: the display's status shows whole (the R179 bug, fixed)
- gui/screen.go: the display's top row is a grid, the indicators then the status in a Share column, the status aligned to the end and wrapping: a long status ("can't reach the daemon, retrying in 4s") takes a second line in the room the indicators leave instead of being cut (287 of 291 px with GoFramework UI). The window keeps its approved size (the status does not refit it).
- TestConnectionStatus: the statuses shown whole (one line within the label's width, or its wrapped lines within its height) under both frames at 1x and 1.75x, and in a child run with the bundled faces alone (GOFRAMEWORK_DESKTOP_UI_SYSTEM_FONTS=0); it fails on the code before (at 1x under both frames, 1.75x under the toolkit's). Picture: the session scratchpad's calc-status/peek-status.png.
- Checked: go test -race ./... with the host's fonts and the bundled faces alone; vet on linux, windows, darwin, freebsd; pre-try gate desk and w11 (calc-status-gate) PASS.

## 2026-11-22: goframework R214, R183 and R173 adopted
- **R214** (engine/undo.go): the history's steps are `hist.History[func()]{Limit: maxUndo}`: `do` calls `PushGrouped(group, before)` after its no-change check (an entry's keystrokes one step, the snapshot before its first kept: no Join); Undo and Redo restore what `Undo(snapshot())`/`Redo(snapshot())` hand back; `forget` is the zero value again. The calculator's own fingerprint (was) stays. TestUndoWalksBackEveryTab tells a joined step through a test Join (the module has no length).
- **R173** (daemon/install.go): `userService` asks `manage.SupportsIn(ScopeUser, FeatureRestartOnFailure)` before Install: a manager whose user services cannot restart (the Windows Run key, cron's @reboot) gets RestartNever at once; the retry after a refusal is gone.
- **R183**: where `SupportsIn(ScopeUser, FeatureRestartPreventExitStatus)` (systemd), `RestartPreventExitStatus: []int{ensure.ExitAnother}` (3) in place of systemd's Extras; elsewhere none (launchd restarts on failure without it).
- Tests TestInstallService (the fields), TestInstallServiceWithoutRestarts (no restart: one request, RestartNever; restart without exit statuses: none set), TestTheSystemdUnit (RestartPreventExitStatus=3 rendered). go test -race ./...; vet on linux, windows, darwin, freebsd; pre-try gate desk and w11 (r214-gate).

## Start at login, 2026-11-26 (the owner: every daemon)

- `office-calculatord install` aligned with the suite's standard (daemon/install.go: restart only where the manager has both RestartOnFailure and RestartPreventExitStatus, so none on launchd; systemd Extras and the retry gone): system-service-all/manage at user scope (systemd user unit, launchd agent, Run key, cron @reboot), started now unless one answers. `office-calculatord --help` lists it. Checked: vet linux/windows/darwin/freebsd, `go test -race` of the package; desk offline (systemd user unit written, enabled, active; removed on uninstall), w11 offline (HKCU Run value written, StartupApproved enabled, the daemon started; value gone and the daemon stopped on uninstall).
