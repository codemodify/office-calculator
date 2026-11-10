# Modes and tabs: research and recommendation (Nov 2026)

How calculators split their features into modes, and which modes (tabs)
office-calculator should have. This builds on
[`calculators-research.md`](calculators-research.md) (cited below as "CR §n")
and does not repeat its per-app surveys. It covers only modes: what each
mode holds, how users switch between them, what state modes share, and
what that means for the daemon's API.

Starting point (from the code as it is now):

- The engine has **one** input model, expression entry with a live preview
  (`engine/calc.go`, `engine/expr.go`). It already knows `sqrt sin cos tan
  asin acos atan ln log abs`, `!`, `π`, `e`, office `%`, TAX±, GT, DEC and
  one memory register.
- The daemon serves **one** 7 × 5 keypad (`engine.Keypad()`), and every UI
  renders it from `calcapi.Keypad`.
- One session is shared by every UI, so a "mode" belongs to that session.

---

## Screenshots

Reference screenshots of the apps and modes discussed below. Sources and
licences are in [screenshots/sources.md](screenshots/sources.md). Some
images are non-free and are kept for internal reference only.

### Simple / Basic

![Windows Standard](screenshots/windows-standard.png)
*Windows 11 Calculator, Standard mode.*

![macOS Basic](screenshots/macos-basic.png)
*macOS Calculator, Basic mode (pre-2024 design).*

![GNOME Basic](screenshots/gnome-basic.png)
*GNOME Calculator, Basic mode (Catalan UI).*

![GNOME 47](screenshots/gnome-47.png)
*GNOME Calculator 47, Basic mode in the current design.*

![KCalc Simple](screenshots/kcalc-simple.png)
*KCalc, Simple mode.*

![Android Basic](screenshots/android-basic.jpg)
*Google Calculator on Android: basic keypad with a live result preview.*

### Scientific

![Windows Scientific](screenshots/windows-scientific.png)
*Windows 11 Calculator, Scientific mode (German UI).*

![macOS Scientific](screenshots/macos-scientific.png)
*macOS 15+ Calculator, Scientific mode.*

![GNOME Advanced](screenshots/gnome-advanced.png)
*GNOME Calculator, Advanced mode.*

![KCalc Science](screenshots/kcalc-science.png)
*KCalc, Science mode.*

![KCalc Statistic](screenshots/kcalc-statistic.png)
*KCalc, Statistic mode.*

![Qalculate!](screenshots/qalculate-gtk.png)
*Qalculate! (GTK): one expression line, with keypad, history and conversion as panels rather than modes.*

![SpeedCrunch](screenshots/speedcrunch.png)
*SpeedCrunch: expression sessions, keypad, formula book, constants and bitfield docks.*

![iOS Scientific](screenshots/ios-scientific.jpg)
*iOS Calculator, Scientific mode.*

![Android Scientific](screenshots/android-scientific.jpg)
*Google Calculator on Android with the scientific panel open.*

![Windows Graphing](screenshots/windows-graphing.png)
*Windows 11 Calculator, Graphing mode.*

### Programmer

![Windows Programmer](screenshots/windows-programmer.png)
*Windows 11 Calculator, Programmer mode (German UI, maximised).*

![GNOME Programming](screenshots/gnome-programming.png)
*GNOME Calculator, Programming mode.*

![KCalc Numeral System](screenshots/kcalc-numeral-system.png)
*KCalc, Numeral System mode.*

### Financial

![GNOME Financial](screenshots/gnome-financial.png)
*GNOME Calculator, Financial mode.*

![HP 12C](screenshots/hp-12c.jpg)
*HP-12C: one keypad with TVM keys (n, i, PV, PMT, FV) and shifted worksheets.*

![TI BA II Plus](screenshots/ti-ba-ii-plus.jpg)
*TI BA II Plus: TVM row plus `2nd` worksheets (CF, NPV, IRR, AMORT, DATE, ...).*

### Date & converters

![Windows Date calculation](screenshots/windows-date.jpg)
*Windows 11 Calculator, Date calculation (difference between dates).*

![Windows Currency converter](screenshots/windows-converter-currency.jpg)
*Windows 11 Calculator, Currency converter: two value fields, two unit pickers and a small number pad.*

![iOS conversion](screenshots/ios-conversion.jpg)
*iOS Calculator: conversion as a toggle on top of the Basic keypad.*

### Notepad

![Soulver](screenshots/soulver-mac.webp)
*Soulver 3: a notepad where each line is calculated (units, dates, percentages).*

![Numi](screenshots/numi-demo.png)
*Numi: notepad calculator with units, currency and dates.*

![macOS Math Notes](screenshots/macos-math-notes.jpg)
*macOS Sequoia Math Notes, opened from Calculator.*

![iOS Math Notes](screenshots/ios-math-notes.jpg)
*iOS 18 Math Notes: variables and inline results.*

### Office desk

![Sharp EL-1750P](screenshots/sharp-el-1750p.jpg)
*Sharp EL-1750P printing calculator: TAX+/TAX−, MU, decimal (F 3 2 0 A) and rounding (5/4) switches.*

![Casio JS-20WK](screenshots/casio-js-20wk.jpg)
*Casio JS-20WK desk calculator: GT, tax-in/tax-out keys, rounding and decimal switches.*

![Casio MS-300M](screenshots/casio-ms-300m.jpg)
*Casio MS-300M: COST/SELL/MAR margin keys, exchange rate and time (H/M/S).*

---

## 1. How existing calculators organise modes

### 1.1 Mode sets

| App | Modes | Switch UI | Shortcut |
|---|---|---|---|
| Windows Calculator | Standard, Scientific, Graphing, Programmer, Date calculation, plus 13 converters (Currency, Volume, Length, Weight, Temperature, Energy, Area, Speed, Time, Power, Data, Pressure, Angle) | Hamburger nav pane, with calculators and converters in two groups | `Alt+1` Standard, `Alt+2` Scientific, `Alt+3` Graphing, `Alt+4` Programmer, `Alt+5` Date |
| macOS Calculator (15+) | Basic, Scientific, Programmer, plus a Conversion toggle (Basic and Scientific only) and Math Notes | View menu, and a toggle key on the keypad | `⌘1/⌘2/⌘3` |
| GNOME Calculator | Basic, Advanced, Financial, Programming, Keyboard (plus a Conversion view) | Header-bar menu | none by default |
| KCalc | Simple, Science, Statistic, Numeral System | Settings menu | user-assigned only |
| Qalculate! | One expression line. Keypad, history, conversion and RPN are panels, not modes | Toggled panels | panel toggles |
| iOS 18 Calculator | Basic, Scientific, Math Notes, plus unit conversion as a toggle | Calculator-icon menu (no longer only rotation) | n/a |
| Android Google Calculator | Basic, with a scientific panel | Swipe-out drawer, or rotate | n/a |
| Casio/Sharp desk calculators | No modes. Switches select DEC (F 0–4 ADD2), rounding (↑ 5/4 ↓), GT on/off and print/IC | Slide switches | physical |
| HP 12C / TI BA II Plus | One keypad plus **worksheets**: TVM, Amortisation, Cash flow (NPV/IRR), Date, Depreciation, Statistics, Bond, %Δ/compound, Interest conversion, Breakeven, Profit | `2nd` + key opens a worksheet; ↑↓ step through its variables | physical |
| Soulver | No modes. One notepad covers units, dates, currency and percentages | n/a | n/a |

Sources: https://support.microsoft.com/en-us/help/13805 (Alt+1..5),
https://en.wikipedia.org/wiki/Windows_Calculator,
https://support.apple.com/en-euro/guide/calculator/calc2bbb5464/mac,
https://wiki.gnome.org/Apps/Calculator, https://apps.gnome.org/Calculator/,
https://docs.kde.org/trunk_kf6/gl/kcalc/kcalc/settingsmenu.html,
https://bugs.kde.org/show_bug.cgi?id=391629,
https://www.macobserver.com/?p=189265, https://www.macrumors.com/2024/06/11/ios-18-calculator-these-conversions/,
https://www.phonearena.com/news/It-all-adds-up-Google-Calculator-hits-Google-Play-Store_id79789,
https://education.ti.com/-/media/6F43475FAD4C43899B882C2A76CB3110 (BA II Plus guidebook),
https://www.shopcasio.shriro.com.au/blogs/casio-calculators/how-to-use-cost-sell-margin-on-your-casio-calculator

### 1.2 Patterns

1. **Most apps have three to five "keypad" modes.** Simple, Scientific and
   Programmer appear everywhere. Financial (GNOME, BA II Plus, HP 12C) and
   Statistics (KCalc, BA II) are niche.
2. **Converters and date calculators are forms, not keypads.** Windows
   gives each converter its own page: two value fields, two unit pickers
   and a small number pad. It groups them in the nav pane apart from the
   "calculators". macOS turns conversion into a toggle on top of a keypad
   mode, not a mode of its own.
3. **The input model changes between modes, and that confuses people.**
   Windows Standard executes immediately, so `8+6×2 = 28`, while Scientific
   gives 20. Two GitHub issues, one of them with a Reddit thread of
   "thousands" who agree, show how this surprises users. The team's answer
   was "use Scientific" plus "make the distinction clearer".
   (https://github.com/microsoft/calculator/issues/1212,
   https://github.com/microsoft/calculator/issues/1464)
4. **Financial calculators use worksheets, not tabs.** A worksheet is a
   named set of registers (n, I/Y, PV, PMT, FV, P/Y, BGN) that you fill in
   before you compute one of them. This model suits a form-style panel.
5. **Desk calculators have no modes.** Their "settings" (DEC, rounding,
   GT, IC) are always visible on switches. CR §5 already recommends
   showing these as a selector strip.

### 1.3 Shared and per-mode state in existing apps

| App | Current value on switch | Memory | History / tape |
|---|---|---|---|
| Windows | **Cleared to 0** (Wikipedia) | Shared by Standard and Scientific; separate or missing in Programmer (sources disagree) | Per mode, reloaded on switch; **none in Programmer** (commit "hide history button in programmer mode", #327) |
| macOS | Carried over (one display) | One register | One History sidebar for Basic and Scientific |
| GNOME | Carried over (one expression line and one history) | Variables are global | One history list |
| KCalc | Carried over (one display) | One register | One history |
| BA II / HP 12C | Kept (worksheet registers persist) | 10 or 20 registers, shared | none, but registers keep their values while the calculator is off |

Sources: https://mintlify.com/microsoft/calculator/features/history-memory,
https://git.devwiki.net/DevWiki/calculator/src/commit/21e15c426e35083f5f6d203b86cea597a47bcb57

### 1.4 What users complain about

- **Losing the value when switching** (Windows). A modes design should
  carry the value over.
- **Missing features in some modes:** no history or memory in Windows
  Programmer, and no conversion in macOS Programmer. One shared tape and
  memory avoid this.
- **Silent changes to the input model** between modes (Windows Standard
  vs Scientific, above).
- **No quick way to switch:** KCalc needed user-assigned shortcuts (bug
  391629), and GNOME has no default shortcut. Windows' `Alt+n` is the
  de-facto convention.
- **Word-size surprises in programmer modes:** GNOME reports "Overflow"
  when you type a number wider than the word size. Windows silently wraps
  when you change QWORD to BYTE.
  (https://help.gnome.org/gnome-calculator/mode-programming.html)
- **Too many modes hide the common one.** Windows' nav pane lists 18
  entries. Users of the app only want Standard plus one other.

---

## 2. Candidate modes for office-calculator

Each mode is described by its input model, its features, a proposed
keypad, and the extras it adds to the display. Keypads follow the
existing convention: digits in the left block, operators in the right
column, colour from `Kind`.

### 2.1 Simple

The smallest keypad, for quick sums and for people who find the office
keys noisy. It uses the existing **expression** input model with
precedence. That model is already the engine's, and it avoids the Windows
"28 vs 20" trap. **5 rows × 4 columns**, as on macOS and iOS:

```
AC   ⌫    %    ÷
7    8    9    ×
4    5    6    −
1    2    3    +
±    0    .    =
```

- **Display:** expression line, result, and `M`/`GT` indicators only.
- **Keyboard:** every Office binding still works, so `t`, `g` and
  `Ctrl+P` still act even without keys on screen. Simple is a view, not a
  smaller engine.

### 2.2 Office (default)

The product's identity. It is a desk calculator, and the core change is
**adding-machine logic** (CR §5, §10.6):

- `+` and `−` are postfix: `1250 +`, `380.5 +`, `12.99 −` add each entry
  to the running total.
- `◇` prints the subtotal and keeps the batch open. `✱` (`=`/`Enter`)
  prints the total, closes the batch, adds it to GT and resets the item
  count.
- `×` and `÷` stay algebraic (`12 × 3 =`), as on Casio and Sharp desk
  models.
- `#` (non-add) prints the entry with `#` and does not touch the total.
  Use it for invoice numbers and dates.

This replaces CR §10.2's "Calc/Expr toggle". Expression entry lives in
Simple and Science, and adding-machine entry lives in Office. The tab
states the input model, which answers the Windows complaint.

| Feature | Detail |
|---|---|
| Tape | Item count `IC 07`, subtotal `◇`, total `✱`, non-add `#`, TAX lines (net, tax, gross), editable lines (check and correct) |
| GT | Sum of `✱` totals. First press recalls it, second press clears it |
| TAX+ / TAX− | Stored rate (already in the engine). Later, 2–4 presets |
| COST / SELL / MAR | Enter any two to get the third. Show the mark-up on cost too, since users confuse the two |
| MU | Casio margin semantics (`100 ÷ 15 MU = 117.65`) |
| Δ% | Percent change (`old`, `new` gives `+x %`) |
| DEC + rounding | Selector strip: `F 0 1 2 3 4 6 ADD2` and `↑ 5/4 ↓` (plus half-even in settings) |
| 00 / 000 | `00` key, with `000` as a settings option that relabels the key |
| AVG | Batch total ÷ item count, after Casio's "item counter & averages" (DR-120R II) |

**Keypad: 7 rows × 5 columns** (the current 7 × 5 grid, with the business
row taking the place of `( ) √ x² DEC`):

```
MC    MR    M−    M+    GT        memory row (muted)
COST  SELL  MAR   MU    #         business row
AC    CE    ⌫     %     ÷
7     8     9     ±     ×
4     5     6     TAX−  −
1     2     3     TAX+  +
0     00    .     ◇     ✱ =
```

- `Δ%` and `AVG` have no keys of their own. They are typed by name
  (`delta%`, `avg`) or reached by long-pressing `%` and `◇` in the GUI and
  web. `√`, `x²` and parentheses can still be typed.
- **Selector strip** (served data, not keys):
  `DEC [F|0|1|2|3|4|6|ADD2]  ROUND [↑|5/4|↓]  TAX 19%  GT [on|off]`.
- **Display extras:** item count, running subtotal, batch status (open
  or closed), and the tape panel opened by default.

### 2.3 Science

Expression input with precedence, using the existing parser. Most of the
work is the keypad, because the engine already has the functions.
**6 rows × 7 columns** (scientific columns on the left, as on the Google
calculator card, CR §7):

```
2nd   DEG   π     e     (     )     AC
sin   cos   tan   xʸ    x²    %     ÷
ln    log   eˣ    7     8     9     ×
√     ∛     1/x   4     5     6     −
n!    |x|   EE    1     2     3     +
mod   Ans   MR    ±     0     .     =
```

- `2nd` swaps `sin cos tan ln log eˣ` for their inverses (`asin acos
  atan eˣ 10ˣ`, plus `ʸ√x` on `xʸ`), as Windows and iOS do.
  `DEG` cycles DEG/RAD (and later GRAD), using the existing `Degrees`
  setting.
- **Exactness:** `x² xʸ` (integer y), `n!`, `mod`, `|x|`, `1/x` and `EE`
  stay exact. Trig, logs, and roots of non-perfect powers use the float
  fallback with `≈`. Add `∛` and `10ˣ` to the parser.
- **Display extras:** an angle indicator, and `≈`. Optionally a
  "fraction" view of exact results (`1/3`) as a display toggle, which
  `big.Rat` gives at no cost.
- **Later:** a constants list (KCalc C1–C6), nCr/nPr, hyperbolic
  functions, and `EE` as engineering notation in the DEC setting.

### 2.4 Programmer

**Integer semantics on a rational engine.** Of all the modes this one
needs the most design work:

- **Values are integers.** They are a `big.Int` (or a `big.Rat` with
  denominator 1). The mode keeps `width ∈ {8, 16, 32, 64, ∞}` and
  `signed ∈ {true, false}`. `∞` means arbitrary precision, which
  `math/big` makes possible and few calculators offer (Python and
  Qalculate do).
- **Division truncates toward zero** (as Go, C and Windows do). `mod` is
  the remainder. `%` is not percent here, so the key is relabelled `mod`
  to avoid ambiguity.
- **Overflow wraps** modulo 2^width (two's complement when signed), as on
  Windows. A visible `OVF` indicator shows when a result wrapped. Typing a
  digit that would overflow is refused, which is better than GNOME's error
  after the fact.
- **A value coming in from another mode** (via carry-over or MR) is
  truncated toward zero and then masked. The display shows a one-time note
  ("1,250.75 → 1,250").
- **Changing the width** re-masks the current value (as Windows does).
  Changing signedness reinterprets the bits.
- **Shifts:** `«` and `»` follow a shift selector, *arithmetic*,
  *logical*, *rotate* or *rotate-through-carry*, as in Windows. Rotate is
  undefined for width `∞`, so its keys are disabled there.
- **Input base:** HEX, DEC, OCT or BIN. Keys that are not valid in the
  input base are disabled.

**Keypad: 7 rows × 5 columns** (A–F in the left column, as in Windows):

```
AND   OR    XOR   NOT   NAND
A     «     »     AC    ⌫
B     (     )     mod   ÷
C     7     8     9     ×
D     4     5     6     −
E     1     2     3     +
F     ±     0     NOR   =
```

- **Selector strip:** `BASE [HEX|DEC|OCT|BIN]`, `WIDTH [8|16|32|64|∞]`,
  `[signed|unsigned]`, `SHIFT [arith|logic|rot|rcl]`.
- **Display extras:** all four bases shown at once (each clickable to
  make it the input base), grouped in nibbles and bytes (`1111 0000`), and
  a **bit toggler** grid of 4 × 16 bits with bit indices that you can
  click (GUI and web) or move through with the cursor and `Space` (TUI).
  Optionally an ASCII/UTF-8 character view (as in GNOME).
- **Tape and memory:** both stay available, unlike in Windows. Tape lines
  show the result in the input base with a prefix (`0xFF`), and they do
  not count toward GT.

### 2.5 Financial

The question is whether Financial is a separate tab or part of Office.
Split it:

- **Office keeps the "shop-counter" maths:** tax, cost/sell/margin, MU,
  Δ%, AVG and currency rate keys. These are single-step operations on the
  displayed value and fit adding-machine entry.
- **A separate Financial tab** holds TVM and the worksheets. Its model is
  register-based: you set four of `n i PV PMT FV` and **CPT** the fifth.
  That is incompatible with a running tape total, and it needs a register
  panel, as the BA II Plus and HP 12C show (CR §5).

**Features:**

- **TVM:** `n`, `I/Y`, `PV`, `PMT`, `FV`, `P/Y`, `C/Y` and `BGN/END`.
- **Amortisation** for P1..P2: principal, interest and balance. The
  schedule is written to the tape, or exported as CSV.
- **Cash flows:** `CF0`, `CFj` and `Fj`, then NPV, IRR and payback.
- **Interest conversion:** nominal ↔ effective (APR/APY).
- **Simple interest:** day-count 360/365.
- **Depreciation:** straight-line, declining balance and SYD.

**Keypad: 7 rows × 5 columns**, a worksheet row and a register row above
the Simple block:

```
N     I/Y   PV    PMT   FV
CPT   P/Y   BGN   AMRT  CF
AC    CE    ⌫     %     ÷
7     8     9     NPV   ×
4     5     6     IRR   −
1     2     3     ±     +
0     00    .     RCL   =
```

- **Pressing a register key** stores the displayed value in it. `CPT`
  followed by a register key computes that register.
- **Display extras:** a register panel that always shows all registers
  (`N 360  I/Y 4.5  PV 250,000  PMT ?  FV 0  P/Y 12  END`), the cash-flow
  list, and an amortisation table.
- **Exactness:** with an integer `n` and a given `i`, `(1+i)^n` is
  rational, so PV, PMT and FV are **exact**. Solving for `i` (and IRR) is
  iterative (Newton or bisection on `big.Float` or float64), so those
  results get `≈`. Solving for `n` needs a log, so it also gets `≈`.

### 2.6 Date and time

A **form**, not a keypad, as in Windows and the BA II Date worksheet.

- **Features:**
  - The difference between two dates: days, weeks and the
    `y m d` breakdown, plus **working days**, which exclude weekends and
    an optional holiday list.
  - A date plus or minus `n` days, weeks, months or years, and **plus n
    working days**.
  - Day of the week, ISO week number, and day of the year.
  - **Due dates**: invoice date + "net 30", or end of month + 30.
  - Time sums such as `7:45 + 8:30 + 6:15 = 22:30`, and decimal hours
    (`7:45 = 7.75 h`) for timesheets. This is the most office-useful part.
- **Display:** two date fields (`YYYY-MM-DD`, locale-formatted), an
  operation picker, and the result in several forms. Results can go to the
  tape (as non-add `#` lines in Office terms).
- **Exactness:** day counts are integers and hours are rationals
  (7:45 = 31/4 h exactly). Time zones are out of scope.
- **Alternative:** teach the expression parser `2026-11-03 + 30d` and
  `7:45 + 8:30` (Soulver-style). That works in every keypad mode with no
  form at all. A good plan is to do this first and add the form later.

### 2.7 Converters (units, currency)

- **Units:** length, area, volume, mass, temperature, speed, time, data
  (SI and IEC), energy, pressure, angle, power and fuel economy, as on
  Windows. The definitions are exact (1 in = 0.0254 m and 1 lb =
  0.45359237 kg exactly, and temperature is an affine rational map), so
  conversions stay **exact** in `big.Rat`.
- **Form:** a category picker, two value and unit rows (editing either
  one updates the other), and a short keypad (digits, `⌫ CE ±`). Like
  macOS, it could instead be a toggle that adds a "→ unit" line under any
  keypad mode's result.
- **Currency needs rates:**
  - **Online:** the ECB's daily euro reference rates (`eurofxref-daily.xml`)
    are free and need no key. They cover about 30 currencies, are updated
    around 16:00 CET on TARGET working days, and are "for information
    purposes" only, not trading rates.
    (https://www.ecb.europa.eu/stats/policy_and_exchange_rates/euro_reference_exchange_rates/html/index.en.html)
  - **Only the daemon fetches**, so there is one network client, one
    cache and one "rates of 2026-11-02 (ECB)" stamp shown in every UI.
  - **Fetching is opt-in**, because an office calculator that phones home
    surprises people. It is off by default and set in
    `office-calculatord.json`.
  - **Manual rates** (desk calculators' `RATE` key) always work and
    override fetched ones.
  - Rates are stored as rationals parsed from their decimal strings.
    Cross rates go through EUR, are exact in arithmetic, and are labelled
    with their source and date.
- **Placement:** an office user mostly needs one or two currencies. So
  v1.x can give Office a `→CUR`/`←CUR` key pair with a stored rate
  (CR §5), and leave the full converter tab for later.

### 2.8 Statistics, Notepad and Graphing

| Mode | Who has it | Worth a tab? | Instead |
|---|---|---|---|
| Statistics | KCalc, BA II, Casio fx | **No.** It is rare in office work | Office's `AVG` and item count. Later, a "statistics of the tape batch" panel (n, Σ, mean, median, min, max, σ, s), computed exactly from tape lines. One-variable statistics come before any regression. |
| Notepad (Soulver-like) | Soulver, Numi, Math Notes | **Later. Highest value, highest cost** | It is the editable tape grown up. Its cost is a multi-line editor in three toolkits plus **concurrent editing across UIs**, which needs line-level ownership or OT/CRDT in the daemon. Building it on the tape model (line = text + expression + result) keeps the path open. |
| Graphing | Windows, Desmos, Math Notes | **No** | It needs a plotting canvas in all three UIs (braille in the TUI) for little office value. Windows keeps its graphing engine closed-source. Link out to Desmos if anyone asks. |

---

## 3. Recommendation

### 3.1 Tabs and order

| # | Tab | Kind | Input model | Release |
|---|---|---|---|---|
| 1 | Simple | keypad | expression | **v1** |
| 2 | Office (default on first run) | keypad | adding-machine | **v1** |
| 3 | Science | keypad | expression | **v1** |
| 4 | Programmer | keypad + bit panel | integer expression | **v1** (or v1.1 if the bit panel lags in one UI) |
| 5 | Financial | keypad + registers | worksheet / registers | v2 |
| 6 | Date | form (and expression syntax first) | form | v2 |
| 7 | Convert | form | two linked fields | v2 (units). Currency later, opt-in |
| – | Notepad | editor | text lines | later |
| – | Statistics, Graphing | – | – | not tabs (see 2.8) |

- **Why this order:** it rises in specialisation (Simple → Office →
  Science → Programmer), which matches Windows and macOS. The form-style
  tools come after the keypad modes, as Windows groups converters apart.
- **Why Office is the default:** it is the product's identity, and Simple
  sits to its left as an easy escape.
- **v1 cost:** Simple and Science are almost free, since they are new
  keypads over the existing engine. Office is the big piece (the
  adding-machine state machine and tape with IC, ◇, ✱, #). Programmer is
  the second.

### 3.2 Switching in the three UIs

| | TUI (terminal-ui) | GUI (desktop-ui) | Web UI |
|---|---|---|---|
| Tab bar | One line above the display: `1 Simple │ 2 Office │ 3 Science │ 4 Prog`, active tab in reverse video. It collapses to `◂ Office ▸` when narrow | A segmented control or tab bar under the title. It becomes a drop-down below about 360 px | `role="tablist"` buttons with `aria-selected`. They become a `<select>` on narrow screens |
| Direct keys | `Alt+1..7` (sent as ESC+digit, which terminal-ui must tell apart from a bare `Escape` = AC) | `Alt+1..7` | `Alt+1..7`, but Firefox on Linux takes `Alt+1..9` for its own tabs, so also offer `Ctrl+Alt+1..7` and accept that the browser may win |
| Cycle | `Tab` / `Shift+Tab` (free in the TUI, which has no focus traversal) | `Ctrl+Tab` / `Ctrl+Shift+Tab` (keep `Tab` for focus, for accessibility) | `Ctrl+PageDown/Up` inside the page if the browser leaves them, else the tabs' own arrow-key navigation |
| Click | Mouse on the tab label (terminal-ui mouse) | click | click |

- **The hotkeys come from the daemon** (`Mode.Keys`, see 3.5), as key
  bindings already do. The three UIs then cannot drift apart.
- **Help:** `F1` or `?` lists the bindings of the current mode.
- **The window size stays fixed** across modes. Keys scale to fit. A
  keypad wider than the terminal falls back to "keypad hidden" (CR §10.3).
  Programmer's bit grid needs about 80 columns, and it hides below that.

### 3.3 The mode is shared by the whole session

`State.Mode` is part of the session, not of a UI. Switching the mode in
the terminal switches the window and the browser too. Reasons:

- It is the product's promise ("a key pressed in the terminal shows in
  the window and in the browser"). If modes were per UI, the same key
  press would have different meanings, the expression line would mean
  different things in each UI, and the tape would interleave inputs from
  different input models.
- The daemon stays the only state owner. UIs render without any local
  state.
- A user who wants Programmer in one window and Office in another
  really wants **two sessions**. That is a separate feature (named
  sessions or tapes, already on CR §10.2's list), not per-UI modes.

### 3.4 What is shared between tabs

| State | Shared? | Rule |
|---|---|---|
| Tape | **One tape** | Each entry is tagged with its mode (a small badge: `P`, `S`, `F`). Recall from any tab puts the exact value back, converted by the target mode's rules (Programmer truncates). |
| GT | One | Sums Office `✱` totals and Simple and Science `=` results (as now). Programmer, Date and Convert lines are `counts: false`. |
| Memory | **One exact register**, everywhere | Better than Windows, where Programmer has none. In Programmer, MR truncates and masks. |
| Current value | **Carried over** | On a switch, a *finished* value (after `=`/`✱`, or a bare number) becomes the new tab's entry. An *unfinished* expression or open batch stays in its own tab and is still there when you come back. This avoids both Windows complaints: the value is not lost and the work is not lost. |
| Settings | Mostly global | DEC, rounding, grouping, tax rate and angle are global. Programmer's base, width, signed and shift, and Financial's P/Y and BGN, are per mode and persisted. |
| Pending per-mode input | Per mode, persisted | It survives restarts in `calculator.json`. |

### 3.5 Engine and API implications

**calcapi (additive and backward compatible):**

```go
type Mode struct {
    ID     string   `json:"id"`     // "simple", "office", "science", "programmer", ...
    Label  string   `json:"label"`  // "Office"
    Title  string   `json:"title"`  // "Desk calculator: adding machine, tape, GT, tax"
    Keys   []string `json:"keys"`   // ["Alt+2"]
    Kind   string   `json:"kind"`   // "keypad" | "form"
}

// Calculator gains:
Modes(ctx) ([]Mode, error)                  // the tab bar, in order
Keypads(ctx) (map[string]Keypad, error)     // all of them once, for switching with no round trip
SetMode(ctx, mode string) (State, error)    // published to every UI as calculator.state
SetModeSettings(ctx, mode string, s map[string]string) (State, error) // base, width, P/Y...
```

- `Keypad(ctx)` stays, and returns the current mode's keypad, for old
  clients.
- **`Keypad`** gains `Mode string` and `Selectors []Selector`.
  `Selector{ID, Label, Options []Option, Value}` renders as a segmented
  control (GUI and web) or a cycle key (TUI). It covers DEC, ROUND, BASE,
  WIDTH and SHIFT, so the UIs do not hard-code selectors.
- **`Key`** gains an optional `Span` (for a tall `+`) and `Alt` (the
  `2nd` label).
- **`State`** gains:
  - `Mode string`.
  - `Disabled []string`, the key IDs that cannot be pressed now (hex
    digits in DEC, rotate at width ∞).
  - `Notice string`, a one-time note ("truncated to integer").
  - One optional view per mode, filled only for the active one:

    ```go
    Office     *OfficeView     // ItemCount, Subtotal, BatchOpen, Cost/Sell/Margin
    Programmer *ProgrammerView // Hex, Dec, Oct, Bin, Bits string; Width int; Signed, Overflow bool
    Financial  *FinancialView  // registers N, IY, PV, PMT, FV, PY, CY, Begin; CashFlows []string
    Form       *FormView       // generic fields for Date/Convert (below)
    ```

- **`Entry`** gains `Mode`, `Op` (`+ − ✱ ◇ # TAX+ …`), `Count int` (item
  number) and `Counts bool` (adds to GT). The tape can then render desk
  symbols and IC.
- **Forms (v2):** `FormView{Fields []Field, Results []Field}`, where
  `Field{ID, Label, Kind: number|date|time|choice, Options, Value}` is set
  through `SetField(ctx, id, value)`. One generic form renderer per UI
  then serves Date, Convert and the cash-flow list, which is the same idea
  as the served keypad.
- **`Press` and `Type`** are interpreted by the current mode. `Type`
  in Office reads `1250+380.5+12.99-=` as adding-machine keystrokes, and
  in Programmer it reads `0xFF & 0b1010`. `Evaluate` stays a mode-free
  expression evaluator for scripts, with an optional `mode` later.

**engine:**

- Split `Calculator` into a shared **core** (memory, tape, GT, global
  settings, persistence) and a **mode** interface, one implementation per
  tab:

  ```go
  type mode interface {
      press(c *core, key string)
      typ(c *core, text string) bool
      enter(c *core, carried *Number) // carry-over rule of 3.4
      view(c *core, s *calcapi.State)
      keypad() calcapi.Keypad
  }
  ```

  - The current expression machine becomes `exprMode`. Simple and Science
    share it and differ only in their keypads.
  - `officeMode` is the new adding-machine machine (write its tests first,
    using CR §10.6).
  - `programmerMode` wraps `big.Int` with width, sign and base.
  - `financialMode` comes later.
- **`saved.go`:** add `mode`, plus each mode's pending input and
  settings, with a version bump and a migration so that today's files
  load as Office.
- **Keyboard:** the bindings that work in every mode (memory, copy, tab
  switching) live in the core, and the mode's keypad adds its own.
  `KeyFor` then looks up the current mode's keypad plus the global
  bindings. The same key means one thing per mode, so `%` is percent in
  Office and `mod` in Programmer, and `Disabled` explains this in the UI.

### 3.6 Risks and open questions

- Adding-machine semantics vary by vendor (CR §5). Pick Casio's and write
  them down in the key `Title`s.
- Web `Alt+n` conflicts with browsers (Firefox on Linux). Test it and
  document the `Ctrl+Alt+n` fallback.
- Is a carried-over value an *entry* (it replaces what you type) or an
  *operand* (it starts an expression)? The recommendation is entry, as on
  a desk calculator: typing a digit replaces it, and an operator continues
  from it.
- Currency fetching is a network and privacy decision for the user, so it
  needs an explicit opt-in.
- Programmer `∞` width plus `NOT` gives an infinite number of ones. Define
  `NOT` as `-x-1` (as Python does) and show its bit grid for at most 64
  bits.
