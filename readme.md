# office-calculator

A desk calculator for the office. Its arithmetic is exact: 0.1 + 0.2 is
0.3, and 1 ÷ 3 × 3 is 1. It has a tape, a grand total, tax keys and a
decimal selector. One calculator is shared by three UIs at once: a key
pressed in the terminal shows in the window and in the browser.

First steps for people using it: [`guide.md`](guide.md).

- `office-calculatord` is the daemon. It owns the calculator: what is
  typed, the memory, the tape and its grand total, the settings. It keeps
  them between runs and serves every UI.
- `office-calculator-tui` is the terminal UI, on goframework's
  `terminal-ui`. It works in a terminal or over SSH.
- `office-calculator-gui` is the desktop UI, on goframework's
  `desktop-ui` (Linux on Wayland and X11, Windows, macOS).
- `office-calculator-wui` is the web UI: a page served on
  `127.0.0.1:50111` that talks to the daemon through it, as commander-wui
  does. It answers only to its own names and passes on only its own page's
  connection, so another site open in the browser cannot reach the
  daemon through it (`hosts` in office-calculator-wui.json adds names;
  the same names go in office-calculatord.json's `wui.hosts`).
- **Sign-in is off by default**: `office-calculator-wui open` opens
  `http://127.0.0.1:50111/` (`link` prints it), and every user account
  on this machine can reach the page, and through it the calculator.
  The checks above (its own names, its own page's connection) stay on
  either way, so other sites' pages are kept out. Turn sign-in on where
  the machine's other accounts are not trusted (a shared machine):
  `"signIn": true` in `~/.config/office-calculator/office-calculator-wui.json`
  (or `OFFICE_CALCULATOR_WUI_SIGNIN=true`, or `office-calculator-wui
  --sign-in`). The page is then for the person given its link:
  office-calculator-wui prints one when started on a terminal,
  `office-calculator-wui link` prints a new one and `office-calculator-wui
  open` opens one in the default browser (give them `--sign-in` too when
  the setting is not in the file). A link is good once, for ten minutes;
  the browser exchanges it for a session cookie
  (`office-calculator-wui-<port>`, HttpOnly, SameSite=Strict), which ends
  after 12 hours unused or 7 days at most (the page has no Sign out, the
  owner's choice of 2026-11-14). When its session ends, by expiry or a
  restart of the web UI, the page stops reconnecting and says "Session
  ended", with the command that opens a new one: `office-calculator-wui
  open`.
- Only the user's own programs reach the daemon: its socket, which only
  the user reaches, without a token; its WebSocket
  (`ws://127.0.0.1:50110/clients`), which every user of the machine
  reaches, with the token in `office-calculatord.token` beside the socket
  (made when missing, only the user may read it) or one of `tokens` in
  office-calculatord.json. office-calculator-wui presents it, never the
  browser's cookie; the GUI and TUI do when given a ws:// address (or
  `--token`).

Each UI is a separate binary that renders what the daemon publishes, so
a machine can run the daemon without any GUI toolkit.

Built on [goframework](https://goframework.io), against the local
workspace. What the framework lacks for office-calculator is tracked in
goframework's one ledger of app requests (`goframework.io/app-requests.md`).
The design draws on a
survey of today's calculators in
[`docs/calculators-research.md`](docs/calculators-research.md).

# tabs

It starts basic: Simple's keypad alone, no tab bar. **Advanced** shows
all nine tabs, in a bar at the foot, under the keys: the "advanced"
toggle beside "show tape" in the GUI's title bar, the same toggle in the
web page's top bar and on the TUI's top line (a click, or Tab to it and
Space). It has no key.
Like the tape, it shows in every UI at
once; unlike it, it is never kept: every start of the daemon is basic
again. Going basic from another tab shows Simple; each tab keeps its work
for when Advanced comes back.

Nine tabs, switched with `Alt+1`…`Alt+9` (`Ctrl+Alt+1`… in a browser) or
the tab bar. The tab shown is shared: switch in the terminal and the
window and the browser switch too. All the tabs share one memory, one
tape and one grand total. A finished result goes with you to the next
tab; something half-typed stays in its tab until you come back.

| Tab | Takes | For |
| --- | --- | --- |
| 1 Simple | expressions | everyday sums: + − × ÷, %, parentheses, √, x², 1/x |
| 2 Office | an adding machine | a desk calculator: + and − add to a running total with its item count, ◇ subtotal, ∗ total onto the tape and into GT, # a number not added, × ÷ with =, `100 + 10 %` = 110, AVG, TAX±, COST/SELL/MARGIN (any two give the third), Casio's MU, Δ%, DEC and RND (5/4, up, down, even) |
| 3 TAX | a form | net ⇄ tax ⇄ gross from any one of them, named rates you edit, and an invoice: lines with their own rates, totals per rate, onto the tape |
| 4 Currency | a form | conversion at the European Central Bank's daily rates (fetched by the daemon only when you press Update rates), or rates set by hand; exact cross rates |
| 5 Science | expressions | sin cos tan and their inverses, sinh cosh tanh, ln log eˣ 10ˣ, x² x³ xʸ √ ∛, π e n!, degrees or radians |
| 6 Math | expressions and a form | exact fractions: 1/3 + 1/6 shows as 1/2 or 0.5 or a mixed number; gcd lcm mod nCr nPr, floor ceil round, prime factors; equations solved exactly (ax + b, ax² + bx + c with roots such as −1 ± √2, two equations in x and y) |
| 7 Programmer | integers | HEX DEC OCT BIN together; 8, 16, 32, 64 bits or unbounded, signed or not, OVF when a result wraps; AND OR XOR NOT NAND NOR, shifts and rotates; a grid of bits to click |
| 8 Financial | a form | loans and savings (N, I/Y, PV, PMT, FV, as the HP 12C), an amortisation schedule, simple and compound interest, NPV, IRR and payback |
| 9 Date & units | a form | days between dates (and workdays), a date plus years, months, weeks and days, durations (1:30 + 2:45), and units of 13 kinds converted exactly (inch, pound, gallon by their definitions) |

# using it

```sh
office-calculatord &              # the daemon (a UI starts it when it does not answer)
office-calculatord install        # or: start it at every login, as your user service (and now)
office-calculatord uninstall      # stop starting it at login
office-calculator-tui             # in a terminal
office-calculator-gui             # in a window
office-calculator-wui &           # then office-calculator-wui open (or the link it printed)
office-calculator-tui --daemon ws://127.0.0.1:50110/clients   # over the WebSocket, with office-calculatord.token's token
office-calculator-tui --daemon ws://calc.lan:50110/clients --token <one of its tokens>   # a daemon elsewhere
```

The keys below are Simple's and Office's; each tab's keypad shows its own,
and a key's tooltip names the keyboard's key for it. In the expression
tabs you type an expression and its result shows as you go; `=` finishes
it onto the tape. `200 + 10%` is 220, as on a desk calculator. Results are
exact: one that is rounded on screen (√2, 1 ÷ 3, or anything the decimal
selector rounds) is marked `≈`.

| Key | Keyboard | Does |
| --- | --- | --- |
| 0–9 . 00 | digits, `.` or `,` | type a number |
| + − × ÷ xʸ | `+ - * / ^` (`x` for ×) | operators, with the usual precedence |
| ( ) | `( )` | parentheses; those left open close at `=` |
| % | `%` | percent: `200 + 10%` is 220, `200 × 10%` is 20 |
| √ x² ± | `@` `q` `F9` | root, square, change the sign |
| = | `Enter` or `=` | work it out, onto the tape and into GT |
| AC CE ⌫ | `Escape` `Delete` `Backspace` | clear all, clear the entry, delete a digit |
| MC MR M− M+ | `Ctrl+L` `Ctrl+R` `Ctrl+Q` `Ctrl+P` | the memory, exact (as in Windows Calculator) |
| GT | `g` | the grand total: every result since the tape was cleared |
| TAX+ TAX− | `t` `T` | add the tax rate, or take it out of a price that holds it |
| DEC | `d` | decimal places: F (as many as needed, up to 12), 0, 1, 2, 3, 4, 6; half away from zero |

You can also type the functions by name (`sqrt sin cos tan ln log`) and
`pi`, or paste a whole expression. Clicking a tape line puts its exact
result back into the expression. Each UI also has:

- undo and redo: `Ctrl+Z`, and `Ctrl+Shift+Z` or `Ctrl+Y`, with the
  Undo and Redo buttons after the toggles (their icons in the GUI's
  title bar), greyed while there is nothing to take back or make again. The daemon keeps one
  history for every UI, while it runs: a key (the digits of a number
  typed one after another are one step), a pasted text, a form's field
  (its keystrokes one step), an action, a tab, Advanced, the memory, a
  recalled tape line, Clear tape, the settings. "Show tape" and the
  rates fetched from the ECB are never taken back. In a text field the
  keys undo its own text. The TUI has no suspend key, since `Ctrl+Z` is
  Undo there;
- copy the value: `Ctrl+C`; type what the clipboard holds: `Ctrl+V`;
- the tape is hidden until you ask for it with the "show tape" toggle
  (no key); it is a setting, so it shows in every UI and stays as you
  left it;
- every tab (Advanced) or Simple's alone: the "advanced" toggle (no
  key); in every UI, for the daemon's run only;
- clear the tape: the tape's "Clear tape" button;
- set Office's tax rate: "Office tax %" under the keys while advanced;
- angles in degrees or radians (`Ctrl+D`);
- thousands separators on or off: the "1k sep" toggle;
- the theme: Settings.

The three UIs have the same controls in the same order, and the same keys
(the GUI's, and no others): the GUI's title bar is the web page's top bar
and the TUI's top line ("show tape", "advanced", "1k sep", Undo, Redo,
Settings, at the right; icons in the page where the GUI has icons, words
in the terminal; the terminal's top line ends with the window's close,
×, which ends the TUI), and the tabs are at the foot in each. The TUI and
the page offer two themes in Settings, Light (the default) and Dark; the
TUI keeps the pick in its own file, the page in the browser. A terminal
without the kitty keyboard protocol cannot send Ctrl+Tab, Ctrl+Shift+Tab,
Ctrl+Shift+Z or Ctrl+Enter: the TUI takes them on Alt with the same key
too.

The GUI's window is the basic calculator's size, with nothing round it,
and its title bar holds, at its right, "show tape" and "advanced" (icons)
and "1k sep" (thousands separators; toggles, lit while on), Undo and Redo
(icons) and Settings. The tape and
Advanced (its tabs, a tab's panel, Office's tax rate) widen or heighten
the window by what they need and give it back when they go; the display
and the keys keep their size. A maximized window keeps its size and the
tape or the panel shares it. Its theme is its own: light (Breeze, breeze6) until
another is picked in Settings › Appearance, whatever the theme every
goframework program shares (look.json) says; "Use the shared theme" there
follows look.json from then on.

All UIs are clients of the same daemon. The status line shows how many
are connected, and while it is away why and for how long they wait,
"can't reach the daemon, retrying in 4s" (the web page too, opened while
it is away). They connect again by themselves when it comes back.

# compared

How office-calculator stands against the calculators people use today,
from the survey in
[`docs/calculators-research.md`](docs/calculators-research.md) (late
2026).

| | **office-calculator** | Windows Calculator | macOS / iOS | GNOME / KCalc | Qalculate! / SpeedCrunch | Android Google | Desk calculator (Casio, Sharp) | Soulver / Numi |
|---|---|---|---|---|---|---|---|---|
| Exact decimals (0.1+0.2=0.3) | ✅ exact fractions | ✅ (~32 digits) | ~16 digits | ✅ high precision | ✅ | ✅ exact | 12–14 digits | ✅ decimal |
| Office keys (GT, TAX±, DEC) | ✅ adding machine, item count, ◇ ∗ #, cost/sell/margin, MU, RND, multi-rate tax and invoices | ❌ | ❌ | ❌ | ❌ | ❌ | ✅ plus MU and cost/sell/margin | partial (totals) |
| Desk-calculator % (`200+10%`=220) | ✅ | ✅ | ✅ | varies | varies | ✅ | ✅ | ✅ |
| Tape / history | ✅ tape, click to reuse, grand total | side panel | sidebar | list | transcript | pull-down | paper or e-tape, **editable**, item count | the document is the tape |
| Live result while typing | ✅ | ❌ | ❌ | ❌ | ✅ | ✅ | ❌ | ✅ |
| `≈` when a result is rounded | ✅ | ❌ | ❌ | ❌ | partial | scrolls digits instead | ❌ | ❌ |
| Keyboard-first | ✅ same keys everywhere | excellent | good | good | excellent | partial | n/a | excellent |
| Terminal / SSH | ✅ | ❌ | ❌ | ❌ | CLI only (`qalc`) | ❌ | ❌ | ❌ |
| Browser | ✅ | ❌ | ❌ | ❌ | ❌ | ❌ | ❌ | ❌ |
| **Several UIs live on one calculator** | ✅ **unique** | ❌ | ❌ | ❌ | ❌ | ❌ | ❌ | ❌ |
| Memory, tape and settings kept across restarts | ✅ | history only | history only | partial | ✅ | ✅ | ❌ (turn off, gone) | ✅ |
| Scientific | ✅ trig, hyperbolic, ln, log, powers, roots; exact fractions and solvers (Math) | ✅ full | ✅ | ✅ | ✅✅ | ✅ | ❌ | partial |
| Units / currency | ✅ 13 kinds, exact; ECB rates on request | ✅ converters | ✅ | ✅ | ✅✅ | ❌ | currency only | ✅✅ |
| Programmer / graphing / dates | ✅ programmer and dates; no graphing | ✅ | partial | ✅ | ✅ | ❌ | ❌ | dates |

Where it is ahead: the desk calculator's office keys, which no other
software calculator has, with exact arithmetic and a `≈` on what is
rounded; one calculator shared live by a terminal, a window and a
browser; and it runs where the others cannot, on a headless machine used
from a browser.

Where it is behind: correcting a line already on the tape (the desk
calculators' check-and-correct); graphing; the notepad calculators'
text, variables and line references; Financial has no keypad of its own
(its registers are a form).

# layout

- [`engine/`](engine): the calculator itself, pure Go with its tests:
  - exact numbers (`math/big.Rat`, a float64 only for irrational results),
    the expression parser, formatting with its roundings (goframework's
    xtend-decimal rounds, groups and reads them; xtend-time works out the
    dates);
  - the core every tab shares (memory, tape, GT, settings) and the
    session that shows one tab at a time (`session.go`, `core.go`);
  - a file a tab: `mode_expression.go` (Simple, Science, and Math with
    `mode_math.go`), `mode_office.go`, `mode_tax.go`, `mode_currency.go`,
    `mode_programmer.go`, `mode_financial.go`, `mode_dates.go` with
    `units.go`; each its keypad, and its form described for the UIs.
- [`internal/rates/`](internal/rates): the ECB's daily rates, fetched with
  goframework's networking-http-client, which asks again with the last
  answer's date so an unchanged file is not downloaded twice.
- [`calcapi/`](calcapi): the contract between the daemon and its UIs: the
  `Calculator` API, its `calculator.state` state (app-spec's states: the
  newest at each connection, then each newer one) and the keypad. The Go
  stub and the web UI's TypeScript stub are generated from it:
  `go generate ./calcapi`.
- [`daemon/`](daemon): `office-calculatord`, on app-as-service-w-plugins'
  clients. It listens on a Unix socket in the user's runtime folder and on
  `ws://127.0.0.1:50110/clients`. Its configuration is
  `~/.config/office-calculator/office-calculatord.json`, with
  `OFFICE_CALCULATORD_*` overriding it. Its state is
  `~/.data/office-calculator/calculator.json` (the same names in the home
  folder on Windows and macOS). `office-calculatord install` makes it the user's
  service (goframework's system-service-all/manage in the user's scope: a
  systemd user unit, a launchd agent, the Windows Run key, a crontab's
  @reboot line), started at every login and after a failure, which the UIs
  start first when the daemon does not answer; `uninstall` removes it. A
  second daemon for the same user ends with 3, which the service is not
  restarted after.
- [`internal/service/`](internal/service): the API over one shared
  calculator, its changes published and saved. The UIs' tests run it
  in-process.
- [`internal/link/`](internal/link): the Go UIs' connection to the daemon,
  reconnecting by itself.
- [`tui/`](tui), [`gui/`](gui): the terminal and desktop UIs; each
  draws any tab's keypad, display and form from what the daemon
  describes (`panel.go`).
- [`wui/`](wui): the web UI:
  - `web/` is the page in TypeScript on app-client-typescript, bundled by
    `web/build.sh` into `internal/frontend`;
  - `internal/server` serves the page and passes its WebSocket on to the
    daemon;
  - its configuration is `office-calculator-wui.json`, with `listen`,
    `daemon`, `hosts` and `token` (for a daemon whose token file is not
    this user's).
- [`e2e/`](e2e): the daemon run as a program, with two UIs' connections
  on one calculator and a restart.

# building

Against the goframework workspace at `~/go/src/goframework.io`, until it
is published:

```sh
python3 ~/go/src/goframework.io/tools/app-workspace.py .   # writes go.work (kept out of git)
./build.sh web                                             # the page (tsc, esbuild), then bin/: the daemon and the three UIs
GOPROXY=off go test -race ./...                            # the engine, the TUI and GUI against the daemon's calculator, e2e
GOPROXY=off go generate ./calcapi                          # after changing the API: the Go and TypeScript stubs
```

The app's icon (the owner's pick, 2026-11-21) is in assets/icon at every size; `go generate ./gui` draws it again.
