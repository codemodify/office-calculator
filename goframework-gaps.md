# goframework.io gaps found building office-calculator

Gaps in goframework.io found while building office-calculator (the
daemon, office-calculatord, and its terminal, desktop and web UIs) on the
framework, for the framework's maintainers. Each entry says where it was
met, what office-calculator does meanwhile and what would fix it. New
findings are appended under **Open** as they turn up; numbers are never
reused, so a number always means the same gap. An entry moves to **Fixed**
once the fix holds in office-calculator's use, not only once the framework
has it.

Checked against the **goframework.io workspace at f2e08a1** (2026-11-09),
building offline (`GOPROXY=off`, go1.27.3, the go.work that
tools/app-workspace.py writes). The first seven entries were filed
against 44aadd3 (2026-11-02), #8 to #16 against 3faf093 (2026-11-03).

What office-calculator uses: the daemon on app-as-service-w-plugins
(`NewClients`, `Implement`, events to every client), config-json and
config-source-file, vfs-source-disk's `UserPlaces`, `Single` and
`MkdirAll`; the API's Go and TypeScript stubs from app-plugin/stub; the
renderers dial it with app-plugin/client (and app-spec's WebSocket
transport); the terminal UI on terminal-ui and terminal-ui-widgets, the
desktop UI on desktop-ui, desktop-ui-widgets and desktop-ui-platform-all,
the web UI on app-client-typescript with its server on app-as-service and
networking-http-server, as commander-wui's; vfs-statefile keeps the
daemon's state, networking-http-client fetches the currency rates, and
the engine rounds and writes its numbers with xtend-decimal and works out
dates with xtend-time.

## Open

Filed 2026-11-09 against f2e08a1, while taking up the fixes for #1, #4,
#5 and #7–#16.

### 17. terminal-ui-widgets: a SelectField tells its choice only to a Form

A panel's select (TAX's rate, Math's equation) tells the daemon each
choice as it is made. `SelectField` (form_fields.go, `choose` →
`fieldHooks.after`) reports a choice only through the unexported hooks a
`FormItem` sets, so on its own it says nothing; so do `TextField`,
`NumberField` and `ChoiceField`.

Meanwhile: tui/panel.go shows a `widgets.Button` titled "value ▾" that
opens `ShowMenu` with the options (`fieldView.openChoices`), without
SelectField's Left/Right and first-letter keys.

What would fix it: `SelectField.OnChange(func(index int, value
string))`, told the person's choice only and not `SetValue`'s, as
desktop-ui's OnInput rule (#13).

### 18. terminal-ui/uitest: scaled text (OSC 66) is not drawn on the test terminal

The TUI's display draws its value with `Painter.ScaledText` where
`App.ScalesText()`. Under `uitest.WithCapabilities(input.Capabilities{
TextSizing: input.TextSizingScaled})` ScalesText is true, but
terminal/terminaltest drops the OSC 66 text: those cells read empty and
`Screen()` shows nothing there. terminal-ui's own `multicell`
(render_scaled_test.go) draws it, but it is internal.

Meanwhile: the scaled display has no test.

What would fix it: terminaltest draws a scaled character as `multicell`
does (its text in the top-left cell, its scale in `Cell`), or uitest
exports a multicell-backed terminal.

### 19. terminal-ui: no large text where the terminal does not scale text

A calculator's value should be large in any terminal. `Painter.ScaledText`
(painter.go) falls back to one row where the terminal lacks OSC 66, which
is most terminals.

Meanwhile: tui/display.go keeps its three-row box-drawing digits
(`glyphs`, `big`) for digits, point, comma, − and ≈; anything else (hex
letters, an exponent's e) is one bold row.

What would fix it: `Painter.LargeText(x, y, text, style, rows)`, scaled
where the terminal can and otherwise drawn in a built-in block font for
at least 0-9 A-F . , − + e ≈, with a measure so a widget can choose it or
plain text.

### 20. terminal-ui-widgets: a form field cannot show an error the application found

The panel's fields are checked by the daemon: `calcapi.Field.Error`
comes with the next state. `widgets.Form` would fit the panel otherwise
(labels, Tab between fields, scrolling, `OnFocusLost`), but a
`FormItem`'s message comes only from its own checks (`validate` →
`setError`, unexported), and `form.next` on Enter and `form.cancel` on
Escape are fixed.

Meanwhile: tui/panel.go lays out its own label, field and problem line
(`makeField`, `fieldView.problem`).

What would fix it: `FormItem.SetError(err error)`, shown until the next
SetError or edit; and a form without buttons letting a field's
`OnSubmit` take Enter before `form.next`.

### 21. terminal-ui-widgets: no label…value row

The panel's results ("Net ········ 84.03", the answer in bold, a rounded
value after ≈) are a label at the left, a value at the right and leader
dots between them, the value cut at its start when narrow. `Label` and
`Table` draw no leaders.

Meanwhile: tui/panel.go keeps `rowLine` (about 40 lines).

What would fix it: a `KeyValue` (or `Leader`) widget: label, value, an
optional leader rune, a style each, the value truncated at its start.

### 22. desktop-ui-widgets: a ListView's ItemDetail has no tone

The tape tags a line from another tab with that tab's title at its end,
dimmed: it is secondary to the sum. `ListView.ItemDetail` (list.go,
`drawRow`) draws the detail as a second `DrawTableCell` in the row's
normal ink, with the look's column rule between.

Meanwhile: none; the tag is drawn in full ink (it was muted by a
RowPainter of our own before).

What would fix it: `ListView.DetailTone LabelTone` (or `DetailMuted`),
drawn in TextMuted (a selected row keeping the selected ink), and no
column rule for a list that is not a table.

### 23. desktop-ui: a Label has Bold but no other weight

The calculator's value was semibold at 2.6 times the body text: regular
reads thin at that size and Bold too heavy. `chrome.Label` picks the
regular or the bold face; `style.ScaledFontOf` takes any `style.Weight`,
but a label cannot ask for one (desktop-ui.md's #4: "a weight of the
label's own", not taken).

Meanwhile: none; gui/screen.go draws the value in regular.

What would fix it: `Label.Weight style.Weight`, 0 meaning today's (Bold,
else regular), for the body-size face and the scaled one.

### 24. desktop-ui-widgets: a Box cannot be a rounded field well

The calculator's display is a well: the field's ground, a rounded corner
and the field's border, as the text fields have. `widgets.Box` (box.go)
fills a square with a palette background and draws square rules in
Divider, or in a literal `RuleColor` that does not follow the look;
`FieldBox` draws the well but is made to hold a TextField.

Meanwhile: gui/screen.go uses `Box{BackgroundField}` with Divider rules:
the display lost its rounded corners and field border.

What would fix it: `Box.Radius` (or a look token such as the field's
corner) and `Box.RuleRole` naming a palette role (FieldBorder, Divider);
or a `BackgroundWell` drawing the look's field frame without a focus
state.

### 25. desktop-ui: Label.SetText does not ask for layout

The display's status ("connecting…", "office-calculatord is not
running", "2 UIs", nothing) ends a row of indicators after a Stretch; as
its text changes width the row must be laid out again, or the label
keeps its old width and cuts its text. `chrome.Label.SetText` only calls
`Invalidate`; Qt's `QLabel::setText` and GTK's `gtk_label_set_text`
measure again.

Meanwhile: gui/screen.go's `showStatus` calls `status.RequestLayout()`
when the text changes.

What would fix it: SetText asks for layout when a label's measured size
changes (a wrapping label's height, another's width).

### 26. app-spec / app-plugin: no "newest state" event; a snapshot and the events after it are not ordered

The daemon publishes its whole state as one event that replaces the one
before; a renderer reads `State` as it connects (now in the client's
`Reload`) and then takes events. The answer to State can come after a
newer event, and the service publishes outside its lock, so two changes'
events can arrive out of order: a renderer showed 0 clients where there
were 2 (found by e2e's TestTwoRenderersOneCalculator under load). Kept
events (`ClientsConfig.Kept`, `PublishKept`, `Reload` returning a
`protocol.Cursor`; app-spec/protocol/kept.go, follower.go) keep and
replay every event, where a state needs only the newest (app.md's kept
events, "not done", names office-calculator's state), and avoid replaying
older events only if the cursor travels inside the API's own State type,
read under the lock that guards PublishKept: a contract change to every
state API.

Meanwhile: `calcapi.State.Revision`, counted in internal/service from
the start's time in microseconds (exact in a browser's number); `latest`
in internal/link and a check in the page's `render` show a state only if
it is not older than the one shown.

What would fix it: on the host, `Clients.SetState(event, payload)`
keeping one current value per name with a revision assigned under the
host's lock; on the client, `client.OnState[T](event, func(ctx, T))` and
TypeScript's `states: { [event]: handler }`: the newest value at each
connection, then only newer ones, a slow client's queue coalesced to the
newest. The snapshot is then the protocol's, with no State call nor
Revision field in the API.

### 27. networking-http-server: no Host allowlist (DNS rebinding)

The web UI must answer only to its own names, or a site whose name
points at 127.0.0.1 reaches the daemon through it: the Listen host and,
on loopback, localhost, 127.0.0.1 and [::1] at its port, plus names
configured; anything else 421. app-spec's readme for `Clients.Handler`
says "the server checks Host for what it serves", but
networking-http-server has `CORS` and `ClientAddress` and nothing that
compares Host.

Meanwhile: `hosts` and the Host half of `guard` in
wui/internal/server/server.go.

What would fix it: `httpserver.Hosts(names ...string) Middleware`
answering 421, and `httpserver.LoopbackNames(listen string) []string`.

### 28. networking-http-server / networking-websocket: no WebSocket pass-through with an Origin check

The web UI passes its page's WebSocket on to the daemon, its own page's
origin alone (Origin's host the request's Host, else 403), Origin taken
out upstream as the daemon then sees a client that is not a browser.
networking-websocket checks Origin only where it ends the connection
itself (`Accept`, `Origins`, `CheckOrigin`); `httputil.ReverseProxy`
upgrades with no check, and the framework has no proxy.

Meanwhile: the Origin half of `guard` and `proxy` in
wui/internal/server/server.go, the same as commander-wui's.

What would fix it: `httpserver.WebSocketProxy(target,
WebSocketProxySettings{Origins []string /* default: the request's Host
*/, KeepOrigin bool, OnError func(error)}) http.Handler`, or at least
`websocket.SameOrigin(r) bool`.

### 29. networking-http-server: no handler for an embedded page

The page is index.html, app.js and its map in an `embed.FS`; index.html
must not be cached, the bundle revalidated. `http.FileServerFS` sends no
validators for an embed.FS (its files have no time), and the framework
offers only the readme's `Mount("/static", http.FileServerFS(files))`.

Meanwhile: the routes in wui/internal/server's `New`; commander-wui
writes more (`serveFile`, ranges, types).

What would fix it: `httpserver.Page(fsys, PageSettings{Index:
"index.html"})`: the index at `/` with no-store, other files with an
ETag of their content, ranges and types.

### 30. app-client-typescript: nothing tells a page that a connection attempt failed

With `reconnect: true`, `connect` waits silently for the first
connection: `onConnected` and `onDisconnected` hear only connections
made, and only a refusal rejects. A page whose server is up and whose
application is not cannot say so; ours said "connecting…" for ever.
`report` (client.ts, `run`) is told "…; connecting again" among every
other problem.

Meanwhile: wui/web/src/main.ts counts a `report` while not connected as
a failed try and says "office-calculatord is not running".

What would fix it: `onStatus(status: "connecting" | "connected" |
"away", error?, retryInMs?)`, or `onAttemptFailed(error, retryInMs)`.

### 31. tools: no build for a TypeScript page embedded in a Go program

commander-wui and office-calculator carry the same web/build.sh: tsc,
esbuild with `--alias:app-client-typescript=<workspace>/app-client-typescript/src/index.ts`,
index.html copied into the Go package that embeds it.

Meanwhile: wui/web/build.sh, called from build.sh.

What would fix it: a tool for `go generate`, e.g. `go run
goframework.io/tools/webpage -entry src/main.ts -html index.html -out
../internal/frontend`, finding app-client-typescript in the workspace or
a published copy.

### 32. xtend-decimal: Notation groups a Decimal, not a number as typed

While a number is typed the calculator shows it grouped as typed:
"12,345." with its point, "-0" after ± then 0, "0.50" with its zero.
Through a Decimal all three go (Parse drops the point and zero's sign).
`Notation.Format`/`Append` take a Decimal only.

Meanwhile: `group()` in engine/format.go, for what is typed (Office's
`groupTyped`, the expression's `shown`) and the big.Int writers of Math,
Programmer and Dates.

What would fix it: `Notation.Group(digits string) string` (and
`AppendGroup`): the separator put in the whole part of a digit string,
the sign, point and fraction left as given.

### 33. xtend-decimal: no scientific notation for people

A desk calculator writes a number too wide for its display, or too small
for its places, as 1.23456789012e+30 (12 significant digits at most,
trailing zeros dropped). `Notation.Format` never writes an exponent;
`String` and `%e` write the specification's or strconv's form.

Meanwhile: `scientific()` in engine/format.go goes through a float64
(strconv's 'e'), inexact past 22 digits.

What would fix it: `Notation{Exponent: "e"}.FormatScientific(d,
Digits(12, HalfUp))` with trailing zeros trimmed, or a threshold where
Format switches by itself. A `Notation.FormatRat(*big.Rat, Rounding)`
would also spare the engine its `FromRat` → `Rat` round trip: its values
are fractions (1 ÷ 3 × 3 = 1, Math's 1/3 + 1/6 = 1/2), so decimalx is
the rounding and notation over them, not the value.

### 34. xtend-time: no count of workdays between two dates

The Date tab counts Mondays to Fridays from one date up to another.
xtend-time has `Weekdays`, `DaysBetween` and `Schedule`, no count
(xtend.md: business days, later); `Recurrence.Between` would walk up to
ten million days.

Meanwhile: `DatesWorkdays` in engine/mode_dates.go, on
`timex.DaysBetween` and `DaysFrom(Monday, Friday)`.

What would fix it: `Workdays(from, to Date, week Weekdays, closed
...Days) int`, half-open, negative backwards, constant time without
holidays.

### 35. xtend-time: no period between two dates

"Between dates" says "1 year, 2 months, 3 days", a month running to the
same day of the next or that month's last day (2026-01-31 to 2026-02-28
is a month): `AddMonths`'s clamping, backwards. `Period` is listed as
later.

Meanwhile: `DatesSpan` in engine/mode_dates.go, on `timex.AddMonths` and
`DaysBetween`.

What would fix it: `PeriodBetween(a, b) Period{Years, Months, Days}`,
consistent with AddMonths: `AddMonths(a, 12*Y+M)` plus D days is b.

### 36. xtend-time: ParseDate refuses dates as people type them

People type 2026-1-5, with spaces round it. `timex.ParseDate` is
`time.DateOnly` or RFC 5545's 20060102.

Meanwhile: `DatesParse` in engine/mode_dates.go: a four-digit year, a
month and day of one or two digits, years 1 to 9999, the day checked
against its month.

What would fix it: `ParseDateLoose(text)` (or an option) taking
one-digit months and days and spaces round, still refusing signs and
impossible days.

## Fixed

| # | Gap | Fixed in | Checked in office-calculator's use |
| --- | --- | --- | --- |
| 1 | no decimal numbers | xtend-decimal fabb14c (new) | the rounding and notation over the engine's exact fractions: `FormatRounded` and `Round` round with `decimalx.Places(n, mode).FromRat` in all four of the calculator's modes, `Integral` with Floor/Ceiling/HalfUp, `Notation{Group: ","}` groups and reads (`ParseNumber`), `Exact.FromRat` writes a field's exact decimals; every money and rate rounding of Financial, TAX and Currency goes through it. Checked equal to the old code on about 4.8 million values (places −1 to 10, every mode, ties, the 22-digit edges) before it was taken out; the engine's and e2e's tests unchanged. Not the value itself: 1 ÷ 3 × 3 = 1 and Math's fractions need a big.Rat; what is left by hand is #32 and #33 |
| 2 | no atomic, debounced state-file writer | vfs-statefile dbfbc1e (new), vfs-source-disk 042818b | the daemon opens its state folder (`disk.Create(places.State, 0o700)`), loads with `statefile.Load[engine.Saved]` (a file that does not decode moved aside, `ErrDamaged` logged, the calculator starting anew) and keeps it with `statefile.NewSaver(folder, "calculator.json", calculator.Saved, Delay(300ms), Indent, OnError)`, `Changed` at each change, `Close` in Stop; internal/service's own Saver and Load gone. The end-to-end test's restart reads back the tape, the memory, GT and the tab; the web UI's run read calculator.json written by it (2026-11-03) |
| 3 | client.Connect blocked until a first connection; renderers need a caller at once | app-plugin d868817 | internal/link makes the connection with `client.New`, the calculator's stub from it, then `Start`: calls fail with ErrNotConnected until office-calculatord is up, Connected runs at each connection, Close stops the dialling; `lateCaller` gone (115 lines to 85); the TUI's and GUI's tests and the end-to-end test (two renderers, the daemon restarted under them) pass |
| 4 | a Label has no size of its own | desktop-ui f83d0ac | gui/screen.go's value is a `Label` with `Scale` 2.6, `AlignEnd`, `TruncateStart`; its face baking, measuring and cutting gone (175 to 141 lines); its weight is #23 |
| 5 | no backspace mark; the face lacked calculator signs | desktop-ui f9fdcd0, 60c3d91 | gui/icons.go deleted (its ◇ and Δ drawings, the relabelling and the replacer); every sign drawn from the face in the Office, Math and Science frames; ⌫ is `style.IconBackspace`, which reads better on a key than the face's |
| 6 | NewClients refused to start without credentials, even on a user's own socket and the loopback interface | app-spec 873d35f | the daemon says `Local: true` where an Admit let everyone in as "owner": the renderers on the runtime folder's socket and on `ws://127.0.0.1:50110/clients` come in as "local" (the end-to-end test dials both); the web UI's page through its server. Found with it, by goframework's review: the web UI's server took the Origin out and checked none, so any page in the browser could drive the daemon through it; it now answers only to its own names (421) and passes on only its own page's WebSocket (403), wui/internal/server's TestOnlyItsOwnPage |
| 7 | no key notation that reads every key, no match for a key event | desktop-ui 17bbee8, desktop-ui-widgets daa2624 | gui/view.go matches each tab's and key's `Keys` with `e.Matches` and `widget.TextMatches`, its map of named keys and engine.KeyFor gone; the tests type "1250*(3+4" and press Ctrl+P, Insert, F5, Alt+digit, Ctrl+Tab through the window |
| 8 | no "fetch this URL", no conditional GET | networking-http-client f65eec7 | internal/rates sends through `httpclient.Do` (1 MiB, `ErrTooLarge`, `StatusError`), `Client()` is `httpclient.Client(…, Revalidate(cache))` with one cache for every client the daemon makes; TestFetchFromRevalidates: two updates, one document and one 304, the same 29 rates |
| 9 | tabs without tips of their own | desktop-ui-widgets 9b4958e; terminal-ui 28f6a13, terminal-ui-widgets 415a46b | GUI: gui/tabs.go deleted, `TabBar.SetTabTip`; TUI: tabs without pages (`AddTab(title, nil)`), `SetTabTip`, `AddTooltips`; TestTabsByKeys, TestTabTips |
| 10 | tables select rows only | desktop-ui-widgets 9b4958e; terminal-ui-widgets 415a46b | the programmer bits in both: `SelectCells`/`SetSelectCells` and `OnCellActivate`, our column arithmetic and cursors gone; TestBitCell, TestBits (a click and the keys) |
| 11 | a Toast's mark over its text | desktop-ui 6a1a7ab | nothing of ours to change; the Financial frame's "No rates yet" starts after its mark |
| 12 | TextField's OnSubmit took Return with any modifier | desktop-ui-widgets 9b4958e | gui/panel.go's field wrapper gone, the section's grid takes Ctrl+Return with `OnKey`; TestFieldReturn: Return, Return, Ctrl+Return through the window |
| 13 | a ComboBox set told OnChange | desktop-ui-widgets 9b4958e | selects listen to `OnInput` and follow the daemon with `Select`; TestMathSolver: Select tells nothing, a Home pick tells the daemon |
| 14 | a Grid's flex column with a ScrollView sized at one line | desktop-ui-widgets 9b4958e | the keyBox and its cap gone; the Dates and Math forms beside the tape stay inside the 1240 px window |
| 15 | a terminal-ui command could not be removed | terminal-ui a4032a8 | the TUI adds the shown tab's keys and removes the last tab's (`RemoveCommand`), `engine.KeyFor` and the declining gone; TestKeysOfTheTab: t is TAX+ in Office, nothing in Simple, tan in Science |
| 16 | a terminal-ui Input did not say it lost the focus | terminal-ui b02a09e, terminal-ui-widgets e1fa330 | the panel's fields are plain Inputs with `OnFocusLost`, the wrapper gone; TestFieldCommitsAsLeft: 100 and Tab reach the daemon |
