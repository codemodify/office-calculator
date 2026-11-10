# Calculator landscape research (late 2026)

Purpose: decide which features and which look **office-calculator** adopts. Office-calculator is a Go
daemon that owns the calculator state, plus a TUI, a desktop GUI and a web UI that all show the same
session. Its engine uses exact decimal arithmetic (`big.Rat`) and falls back to floats.

Sources are listed at the end of each section. Some details come from the vendors' own
documentation or code, and some from third-party guides. Where sources disagree or a detail could
not be confirmed, the text says so.

---

## 1. Input models at a glance

| Model | How it works | Representative apps | Strengths | Weaknesses |
|---|---|---|---|---|
| **Immediate execution** | Each operator applies to the running value, with no precedence (`2+3×4 = 20`). | Windows Standard, macOS Basic, all desk/printing calculators | Matches office adding machines and works for chained totals and tapes | Surprises users who expect precedence |
| **Adding-machine logic** | `+` and `−` work as "+=" and "−=", and a separate `*` (Total) or `◇` (Subtotal) key ends the run. | Printing calculators (Casio HR/DR, Sharp EL-17xx/18xx, Canon P/MP) | Fast column totals and natural tape output | Unfamiliar to people who have not used an adding machine |
| **Expression entry** | You type a whole formula with precedence and parentheses, then evaluate it. | Windows Scientific, GNOME, KCalc, Google, iOS/Android, Google search | Shows the formula and is easy to edit | Running totals feel less natural |
| **Live expression** | Like expression entry, but the result updates as you type, often greyed out. | Android Google Calculator, SpeedCrunch, Qalculate!, tui-apps/calc, Desmos | Instant feedback, so fewer mistakes | Needs a clear way to show which result is final |
| **RPN / stack** | Operands go onto a stack, then the operator acts on them (`2 ENTER 3 +`). | HP 12C/15C, macOS (RPN mode), Qalculate! (RPN mode), orpie, vectro, `dc` | Fewer keystrokes and no parentheses | Steep learning curve for office users |
| **Notepad / natural language** | Free text, with one result per line, line references, totals and units. | Soulver, Numi, Apple Math Notes, Qalculate!/qalc to a lesser degree | Records the reasoning, and you can mix text and numbers | Not keypad-friendly |

---

## 2. Desktop OS calculators

### 2.1 Windows Calculator (Windows 10/11, MIT-licensed, `microsoft/calculator`)

- **Modes:** Standard, Scientific, Programmer, Graphing and Date Calculation. Converters cover
  currency (live rates), volume, length, weight, temperature, energy, area, speed, time, power,
  data, pressure and angle. The proprietary graphing engine is not in the open-source repo, so
  developer builds use a mock for graphing and for currency data.
- **Input model:**
  - Standard mode uses immediate execution, so `2+3×4` gives 20.
  - Scientific mode respects precedence and parentheses.
  - Programmer mode adds HEX/DEC/OCT/BIN shown together, QWORD/DWORD/WORD/BYTE word sizes, a bit-toggle keypad and shifts.
- **Look:** Fluent design with Mica/acrylic and light/dark themes that follow the system.
  - A hamburger menu switches modes.
  - A small grey **expression line** (for example `12 × 3 =`) sits above a large right-aligned result.
  - The result font shrinks to fit long numbers.
  - Standard keypad is **6 rows × 4 columns**:
    `% CE C ⌫ / 1/x x² √x ÷ / 7 8 9 × / 4 5 6 − / 1 2 3 + / ± 0 . =`
  - A memory row `MC MR M+ M− MS M▾` sits above the keypad.
  - The `=` key is accent-coloured, digits are lighter, and functions are darker.
- **Notable UX touches:**
  - Widening the window opens a side panel with History and Memory tabs.
  - "Keep on top" switches to a compact mini mode, which drops the memory buttons.
  - You can copy and paste formatted numbers, and paste drops thousands separators.
  - Clicking a history item restores both the expression and the result.
- **Keyboard:** Full support.
  - Digits, operators, Enter for `=`, Esc for C, Del for CE and Backspace for ⌫.
  - `F9` for ±, `R` for 1/x, `@` for √ and `%`.
  - Memory: `Ctrl+M` stores, `Ctrl+R` recalls, `Ctrl+P` adds and `Ctrl+Q` subtracts.
  - `Ctrl+L` clears memory, `Ctrl+H` toggles history and `Alt+1..5` switches modes.
- **History and memory:**
  - History is a per-mode list and is not available in Programmer mode.
  - Memory is a stack of values: M+ and M− act on the top item, and each item has its own MC/M+/M− buttons on hover.
  - Memory is shared between Standard and Scientific, and it does not persist across sessions.
- **Precision:** Uses the "ratpak" arbitrary-precision **rational** engine internally. The display
  shows about 32 significant digits, and irrational functions are approximated at high precision.
  This is the closest mainstream match to a `big.Rat` design.

Sources: https://github.com/microsoft/calculator, https://en.wikipedia.org/wiki/Windows_Calculator,
https://mintlify.com/microsoft/calculator/features/history-memory,
https://www.makeuseof.com/windows-calculator-keyboard-shortcuts/

### 2.2 macOS Calculator (2024+ redesign: Sequoia 15 and later; iPadOS 18 got its first Calculator)

- **Modes:** Basic, Scientific and Programmer. Unit **Conversion** can be toggled on in Basic and
  Scientific, but not in Programmer. It covers length, weight, area, volume, temperature, time,
  speed, energy, data and other categories, plus currency, which needs internet access for rates.
  **Math Notes** is shared with the Notes app.
- **Input model:**
  - Basic mode now shows the whole expression as you type (`12 × 3 + 4`) and evaluates it on `=`.
  - Classic **RPN mode** has been available in the View menu.
  - Math Notes is a notepad: typing `=` after an expression fills in the answer, and you can define variables (`rent = 1450`) and reuse them.
- **Look:**
  - A dark rounded window.
  - Round or squircle keys: the top row is light grey (`⌫/AC ± %`), digits are dark grey, and the right operator column is **orange** (`÷ × − + =`).
  - Basic keypad is **5 rows × 4 columns**, with the bottom-left key replaced by the conversion/mode toggle icon.
  - The expression line sits above the result.
  - In conversion mode the display splits into two rows (source unit and target unit) with unit pickers.
- **History:** Replaces the old "Paper Tape" window with a **History sidebar** (View > Show History)
  that lists past calculations, which you can re-use.
- **Keyboard:**
  - Full support for digits, operators, Enter/= and Esc to clear.
  - `⌘C` / `⌘V` copy and paste the value.
  - `⌘1/2/3` switch modes.
  - Earlier versions offered "Speak button pressed" and could print the tape.
- **Precision:** Displays about 16 significant digits, and Scientific mode lets you set the number of
  displayed decimal places. Apple does not publish the internal number format.

Sources: https://support.apple.com/en-euro/guide/calculator/calc2bbb5464/mac,
https://allthings.how/how-to-use-the-redesigned-calculator-app-in-macos-sequoia,
https://appleinsider.com/articles/24/06/11/ipad-finally-has-a-calculator-app---heres-everything-it-can-do,
https://macmost.com/34-notes-about-math-notes.html, https://www.macrumors.com/2024/04/19/macos-15-revamped-calculator-app/

### 2.3 GNOME Calculator (GTK4/libadwaita)

- **Modes:** Basic, Advanced, Financial, Programming and Keyboard. Newer releases also have a
  Conversion view for units, currencies and number bases.
  - Advanced adds scientific functions, variables, complex numbers, factorisation and random numbers.
  - Financial covers compound term, double-declining and straight-line depreciation, future value,
    present value, periodic interest rate, payment and so on, plus currency conversion.
  - Programming covers bases, bitwise operations, two's complement and character codes.
  - Keyboard mode is listed but barely documented: it is a minimal, keypad-less view.
- **Input model:** Expression entry with precedence. You can type freely, for example
  `sqrt(2)*3 in cm`, and results and variables (`ans`, `x=5`) are kept.
- **Look:**
  - Adwaita styling with a header-bar mode switcher.
  - A scrollable **history list** above an editable entry line, then the keypad.
  - The Basic keypad is about **5×6**, with digits, operators, parentheses, `%`, `√`, `x²`, memory/variables and undo.
  - Follows the system light/dark setting.
- **Preferences:**
  - Number format: automatic, fixed, scientific or engineering.
  - Number of decimal places.
  - Show trailing zeros and show thousands separators.
  - Angle units, word size and the refresh interval for exchange rates.
- **Precision:** Arbitrary precision through MPFR/MPC-backed numbers. It shows exact results where possible.

Sources: https://apps.gnome.org/Calculator/, https://en.wikipedia.org/wiki/GNOME_Calculator,
https://flathub.org/apps/org.gnome.Calculator

### 2.4 KDE KCalc

- **Modes:** Simple, Science, Statistics (data entry, mean, median, standard deviation and so on) and
  Numeral System (HEX/DEC/OCT/BIN with logic operations). It also has customisable constant buttons
  (C1–C6) and a science-constants library.
- **Input model:** Classic button-calculator logic with precedence. Recent versions (22.x+) show the
  typed expression. RPN was requested in the bug tracker but has never been confirmed as a feature.
- **History:**
  - A results stack lets you step through previous results.
  - A **history/"paper tape" panel** arrived in 21.12, closing a 2008 bug request.
  - It has a single memory register (MS/MR/M+/MC).
- **Look:**
  - A Qt grid with keys grouped by colour (numbers, operations, functions, memory, statistics, logic), and the colours are user-configurable.
  - An LCD-style display with a configurable font and colour.
  - About 5–6 rows × 4–8 columns depending on mode.
- **Keyboard:** Full keyboard support with documented shortcuts.
- **Precision:** Arbitrary precision through the KNumber class (GMP/MPFR), with a configurable precision setting.

Sources: https://apps.kde.org/kcalc, https://docs.kde.org/stable5/en/kcalc/kcalc/introduction.html,
https://en.wikipedia.org/wiki/KCalc, https://bugs.kde.org/show_bug.cgi?id=61685

---

## 3. Power-user desktop calculators

### 3.1 Qalculate! (GTK/Qt GUIs, `qalc` CLI, libqalculate)

- **Features:**
  - Over 400 units with automatic and explicit conversion (`to`), and currencies with exchange rates you can update.
  - Physical constants, symbolic algebra (simplify, factor, solve, derivatives and integrals), matrices and vectors.
  - Interval arithmetic and uncertainty propagation, date and time arithmetic, number bases, and roman numerals.
  - Plotting through gnuplot, and user-defined variables and functions.
- **Input model:**
  - Expression entry with as-you-type result preview, plus an optional RPN mode with a visible stack.
  - Also accepts natural-ish phrases such as `6 feet to cm` and `1 bitcoin to USD`.
  - `qalc` is a REPL with history and tab completion, and also runs one-shot from the command line (`-t` prints the terse result only).
- **Look:**
  - A single expression field on top with a result area below.
  - A collapsible keypad and a history/stack panel.
  - Dense but customisable.
- **Precision:**
  - Arbitrary-precision rationals plus MPFR floats.
  - Shows **exact** results (`1/3`, `√2`) or approximate ones, depending on the mode you choose.
  - `prec` sets the number of significant digits.
- **Relevance:** This is the best reference for exact-vs-approximate presentation and for unit and
  currency handling.

Sources: https://qalculate.github.io/, https://github.com/Qalculate/libqalculate, https://man.archlinux.org/man/qalc.1.en.txt

### 3.2 SpeedCrunch

- **Features:**
  - Keyboard-first scientific calculator with about 80 built-in functions, user variables and functions, and a constants library.
  - Unit support (development builds), base conversion and a "formula book".
  - **Syntax highlighting** of the expression, and **auto-completion** of functions and variables.
- **Input model:** Expression entry. The result is **previewed live** while you type, and you can
  evaluate a selected part of the expression.
- **Look:**
  - The **result window is the history**: a scrolling session transcript of expression → result.
  - An input line below the history, with an optional on-screen keypad.
  - Optional docks for functions, variables, constants and bitfield.
  - Several colour themes (Sublime-like dark, Solarized and others).
- **Keyboard:**
  - Everything works from the keyboard.
  - `Alt+D` and `Alt+R` switch degrees and radians.
  - `Ctrl+R` copies the last result.
- **Precision:** Up to 50 significant digits in the display, with high-precision internal floats.
  The last stable release is 0.12 (2016), and the project continues as development builds.

Sources: https://speedcrunch.org, https://github.com/ruphy/speedcrunch, https://www.debugpoint.com/?p=2997

---

## 4. Mobile calculators

### 4.1 iOS / iPadOS 18+ Calculator

- **Features:**
  - Basic and Scientific modes; Scientific is available in portrait from the calculator-icon menu, so you no longer have to rotate the device.
  - Unit and currency conversion, Math Notes, and a **history** list.
  - A **backspace key**: swiping the display also deletes the last digit.
- **Input model:** Expression entry. The full expression is shown, and Math Notes is a notepad.
- **Look:**
  - The original Braun-inspired design: dark background with round keys.
  - Light-grey top row (`⌫/AC ± %`), dark-grey digits and an **orange** operator column.
  - **5×4 grid**, with the bottom-left key used for the mode/converter icon.
  - The result is right-aligned in a large thin font, and the font shrinks automatically for long numbers.
- **Precision:** About 9 displayed digits in portrait and more in landscape/Scientific.

Sources: https://appleinsider.com/articles/24/06/11/ipad-finally-has-a-calculator-app---heres-everything-it-can-do,
https://9to5google.com/2024/01/26/calculating-calculator-critiques-android-iphone/

### 4.2 Android Google Calculator (Pixel and Play Store, v9 "Material 3 Expressive")

- **Features:**
  - Basic and scientific functions: trig, inv, ln, log, `√`, `π`, `e`, `xʸ`, `!` and `%`.
  - History (since v7.2): drag the display down to open it, then tap an entry to reinsert it.
  - On tablets, the history log stays on the left with the keypad on the right.
- **Input model:** Expression entry with a **live greyed preview** of the result, and `=` promotes
  the preview to the main line.
- **Look:**
  - Material You dynamic colour.
  - Pill-shaped and rounded keys, digits in a **4×4/5×4** block with an operator column.
  - The scientific row folds in or out with a small chevron.
  - Big expression text with the result below.
- **Precision (notable):** Uses Hans Boehm's **constructive/recursive real** arithmetic, so results
  are exact to any requested digit. You can **scroll the result horizontally to reveal more digits**,
  and `1/3×3` shows exactly 1. This is the gold standard for "never show a wrong digit", and it
  matches office-calculator's exact `big.Rat` approach.

Sources: https://9to5google.com/guides/google-calculator/,
https://www.phonearena.com/news/google-calculator-material-3-expressive-redesign_id173502,
https://9to5google.com/2017/01/23/latest-google-calculator-update-introduces-calculation-history/,
https://cacm.acm.org/research/small-data-computing/ (Boehm, "Small-data computing: correct calculator arithmetic", CACM 2017)

---

## 5. Physical office / desk calculators (Casio, Sharp, Canon, HP, TI)

These define the "office" feature set that software calculators mostly lack.

| Feature | What it does | Typical keys / switches | Notes |
|---|---|---|---|
| **Printing / paper tape** | Prints every entry with its operator symbol. Totals are marked `*`, subtotals `◇`, and non-add numbers (invoice or date) `#`. | `PRINT/NON-PRINT/IC` slide switch, `FEED`, `#/◇` | Paperless "check and correct" models (Casio DR-xxRE, Sharp EL-DP9001) keep an electronic tape of 150–300 steps that you can review and correct, and the totals recompute automatically. |
| **Item count (IC)** | Counts the number of `+` and `−` entries and prints the count with the total. | `IC` position on the print switch | Useful for checking a column against a list of invoices. |
| **GT – grand total** | Each `=` or `*` result is added to the GT memory. Pressing `GT` recalls it, and pressing it twice clears it. | `GT` key and a `GT` slide switch | This is a "sum of subtotals" for multi-batch work. |
| **MU – mark-up** | Casio: `cost ÷ margin% MU` gives the selling price on a *margin* basis (`100 ÷ 15 MU = 117.65`). `× rate% MU` gives mark-up on cost on some models. | `MU` | The semantics differ between vendors and models, and they are a common source of user confusion. |
| **Cost / Sell / Margin** | Enter any two of cost, sell and margin %, and the third is computed. | `COST`, `SELL`, `MARGIN` (Sharp EL-1750V/EL-2630/EL-2901, Canon) | Clearer than MU, so this is the better software model. |
| **Tax+ / Tax−** | Adds tax to, or removes it from, the displayed value at a stored rate. Prints the net, tax and gross parts. | `TAX+`, `TAX−`, `RATE` / `SET` (hold to store the rate) | Some models store 2–4 rates, and some print the tax amount as a separate line. |
| **Decimal selector** | Fixes the number of displayed and printed decimals. | `F 4 3 2 1 0 ADD2` slide switch, or a `DEC` key that cycles F, 0–6 | `F` means floating. `ADD2` (Add mode) inserts the decimal point automatically, so typing `1234` enters 12.34. |
| **Rounding selector** | Chooses how values are rounded to the selected number of decimals. | `↑ 5/4 ↓` (up, half-up, down) or `CUT 5/4 UP` | It applies to results, not to entries. |
| **00 / 000 keys** | Fast entry of zeros. | `00` | Standard on office models. |
| **Currency conversion** | Stored exchange rates. | `RATE`, `→`, `←` | |
| **Correction** | Removes the last digit, and on check-and-correct models also fixes a past entry. | `→` (shift), `CORRECT`, `AUDIT` | |
| **Memory** | A single independent memory. | `MC/MR` (often combined as `MRC`), `M+`, `M−` | `MRC` recalls on the first press and clears on the second. |
| **Adding-machine logic** | `+` and `−` add to the running total, `*` prints the total and clears it, and `◇` prints the subtotal and keeps it. | `+`, `−`, `*`/`T`, `◇`/`S` | The core of tape work. |
| **% key semantics** | `100 + 10 %` gives 110 and `100 − 10 %` gives 90. `A ÷ B %` gives a ratio. Δ% is available on some models. | `%`, `Δ%` | Match this behaviour exactly, because users rely on it. |

**Look:**
- 12-digit LCD (14 on some models) with indicator icons: `M`, `GT`, `E` (error), `−`, the decimal
  setting and `TAX`.
- Large `+` and often a large `=` or `0` key.
- Coloured `C/CE` key (red or orange).
- Slide switches above the keypad for decimals and rounding.
- Typical layout is **5–6 rows × 5–6 columns**, with the `+` key two rows tall.

**Financial (HP 12C, TI BA II Plus):** RPN (HP) or algebraic entry (TI), with time-value-of-money
keys `n i PV PMT FV`, NPV/IRR cash flows, amortisation and date arithmetic. These sit outside the
office-calculator v1 scope, but TVM is a sensible later module.

Sources: https://archive.org/download/manualsonline-id-cc8cefa6-8754-456c-819b-05023b7f2c7e/cc8cefa6-8754-456c-819b-05023b7f2c7e.pdf (Casio, 5/4 + DEC + GT + MU),
https://manualsnet.com/casio/hr-100rc, https://manualsnet.com/casio/dr-320re,
https://www.notice-facile.com/en/manual/1042698/casio+sp-100usnu (DEC cycles F,0–6),
https://manualmachine.com/sharp/el2901rh/1242837-owner-manual (Cost/Sell/Margin),
https://www.manualsdir.com/manuals/142702/sharp-el-1750v.html?page=2,
https://manuals.online/canon/calculator/mp27d/user-manual/1ml4z (Tax±, item count),
https://forum.videohelp.com/showthread.php?p=1380000 (MU example)

---

## 6. Notepad calculators

### 6.1 Soulver 3 (macOS/iOS)

- **Features:**
  - Each line is free text plus maths, and the answer appears in a right-hand column.
  - **Line references** work like spreadsheet cells, either by name or with `line1`-style references.
  - A line starting with `+` continues from the line above.
  - **Running total** at the bottom, with **subtotals** over line blocks.
  - `#tag` totals.
  - Variables, units, percentages (`20% off $50`, `$30 is what % of $120`), dates and times, time zones.
  - Live currency and crypto rates.
  - Multiple sheets with a sidebar, and a Raycast/Alfred mini-calculator.
- **Look:**
  - A two-column notepad: text on the left, coloured answers right-aligned in a gutter.
  - Syntax colouring for numbers, units, variables and comments.
  - Themes in light and dark.
- **Precision:** Decimal arithmetic with a configurable number of decimal places and rounding.
- **Relevance:** Soulver's "answers gutter + total footer" layout is a natural fit for an editable tape.

### 6.2 Numi (macOS)

- **Features:** Similar notepad model, with units, currency, variables, `sum`/`total` keywords and
  JavaScript extensions. There is a free tier limited to a single note, and it is Mac-only.
- **Look:** Minimal dark notepad with answers on the right, plus an Alfred integration.

### 6.3 Apple Math Notes (Notes and Calculator, 2024+)

- **Features:**
  - Typing `=` fills in results in place, inside ordinary notes.
  - Variables, and on iPad handwriting recognition.
  - Results update when inputs change, and a graph can be inserted for equations.

Sources: https://soulver.app, https://documentation.soulver.app/llms.txt,
https://makerstack.co/reviews/soulver-review/, https://numi.app, https://macmost.com/34-notes-about-math-notes.html

---

## 7. Web calculators

| App | Features | Input model | Look | Precision / notes |
|---|---|---|---|---|
| **Google search calculator** (search "calculator" or type any expression) | Basic and scientific functions: `Rad/Deg`, `x!`, `( )`, `%`, `AC/CE`, `Inv`, `sin cos tan ln log`, `π e`, `√`, `Ans`, `EXP`, `xʸ`. Has a history dropdown (clock icon). | Expression entry with precedence. The answer replaces the input line and the expression moves above it. | Compact card with a **5-row × 7-column** grid: scientific functions in the left 3 columns, digits and operators on the right. Blue `=` key. | About 12 significant digits, double-based. Unit and currency conversion are separate cards. |
| **Desmos** (desmos.com/calculator, /scientific, /fourfunction, /matrix) | Graphing, sliders, regressions, tables, lists, statistics, matrices and geometry. | A list of expressions on the left. Each row evaluates live, and results appear inline. | Clean white UI with a keypad drawer that slides up (`123 / abc / func`) and coloured series. | Double-precision floats. Its accessibility (audio trace, screen readers) is notable. |
| **calculator.net** | A scientific calculator plus hundreds of single-purpose calculators: percentage, loan, mortgage, tax, date, BMI and others. | Button/expression hybrid with `Ans`, `M+ M− MR` and `RND`. | Dated grey keypad. Its value is the library of calculators. | Doubles. Shows how valuable dedicated "percentage of", "percentage change" and "date difference" helpers are. |

Sources: https://www.google.com/search?q=calculator, https://www.desmos.com/calculator,
https://www.desmos.com/scientific, https://www.calculator.net/

---

## 8. Terminal calculators

| Tool | Language | Input model | Highlights | Precision |
|---|---|---|---|---|
| **bc** (POSIX/GNU) | C | Expression REPL and scripting language | `scale=` sets the number of decimals, `-l` loads the math library, with functions and loops. `dc` is its RPN sibling. | Arbitrary-precision decimal. Truncates (does not round) to `scale`. |
| **qalc** (Qalculate!) | C++ | Expression REPL or one-shot command | Units, currencies, exact results, `to` conversion, history and tab completion. RPN mode available. | Exact rationals plus MPFR |
| **kalker** (`kalk`) | Rust | Expression REPL; also WASM, web and npm | Maths-like syntax with implicit multiplication (`2sin(x)`), user functions, ∑/∏, derivatives (`f'(2)`), integrals, complex numbers, base notation (`0b`, `_16`). Syntax-highlighted prompt. | f64 or rug (GMP) arbitrary precision |
| **insect → Numbat** (sharkdp) | PureScript → Rust | Expression REPL and browser | Physical units as first-class types, with dimension checking and custom units. The author recommends Numbat over insect. | Floats with unit-aware checking |
| **fend** | Rust | Expression REPL | Units, exact fractions, dates, and `to` base/unit conversion. Lightweight. | Arbitrary precision (exact rationals) |
| **orpie** | OCaml/curses | RPN TUI | HP-style visible stack, units, base conversion, configurable keys | GSL floats and arbitrary-precision integers |
| **vectro** | Go + Bubble Tea | RPN TUI | Stack persisted across sessions, undo and yank/paste. A modern-looking Go TUI. | float64 |
| **tui-apps/calc** | Go + Bubble Tea | Live infix TUI (no `=`) | The result updates on every keystroke | float64 |

Takeaways for our TUI:
- Show a visible tape/stack that scrolls.
- Put a single input line at the bottom.
- Update the result live.
- Show a status bar with modes.
- Provide yank/paste, undo and persistence.

Bubble Tea plus Lip Gloss is the established Go stack for this, as `vectro` shows.

Sources: https://www.gnu.org/software/bc/manual/html_mono/bc.html, https://man.archlinux.org/man/qalc.1.en.txt,
https://github.com/PaddiM8/kalker, https://github.com/sharkdp/insect, https://github.com/sharkdp/numbat,
https://github.com/printfn/fend, https://www.linuxlinks.com/orpie-curses-based-rpn-calculator/,
https://github.com/gurgeous/vectro, https://github.com/tui-apps/calc

---

## 9. Cross-cutting comparison

| App | Entry model | History / tape | Memory | Office keys (GT/Tax/MU) | Precision | Keyboard |
|---|---|---|---|---|---|---|
| Windows Calculator | Immediate (Standard) / expression (Scientific) | Side panel per mode | Multi-slot stack | No | Rational (ratpak), about 32 digits | Excellent |
| macOS Calculator | Expression; RPN option | History sidebar (old Paper Tape) | M+ M− MR MC | No | About 16 digits | Good |
| GNOME Calculator | Expression | Inline history list | Variables | No (Financial mode instead) | MPFR | Good |
| KCalc | Button/expression | Results stack, tape (21.12+) | 1 register + constants | No | GMP/MPFR | Good |
| Qalculate! | Expression + live; RPN | History panel | Variables | No | Exact + MPFR | Excellent |
| SpeedCrunch | Live expression | Session transcript | Variables | No | 50 digits | Excellent |
| iOS 18 | Expression | History | M± (Scientific) | No | Limited | n/a |
| Android Google | Live expression | Pull-down history | None | No | Exact constructive reals | Partial |
| Printing desk calc | Adding-machine | Paper/e-tape, editable | M±, GT | **Yes** | 12–14 digits, fixed decimals | n/a |
| Soulver / Numi | Notepad | The document is the tape | Variables and line references | Totals and subtotals | Decimal | Excellent |
| Google search | Expression | Dropdown | Ans | No | Double | Good |
| Desmos | Live expression list | Expression list | Variables | No | Double | Good |
| bc / qalc / kalker / fend | REPL | Shell history | Variables | No | Arbitrary | Native |

**Gap in the market:** None of the software calculators combines a **desk-calculator office feature set**
(tape with item count, GT, tax±, cost/sell/margin, decimal/rounding selectors) with **exact arithmetic**,
**modern keyboard-first UX**, and **multiple synchronised front-ends**. That gap is office-calculator's
niche.

---

## 10. Recommendations for office-calculator

### 10.1 Guiding principles

1. **The daemon is the single source of truth.** Every key press is a command (`Key{Digit 7}` or
   `Key{TaxPlus}`) sent to the daemon. The daemon broadcasts a full state snapshot or diff: display,
   expression, indicators, tape and memory. UIs only render, so the TUI, GUI and web UI can never
   drift apart.
2. **Exact by default.** Keep `big.Rat` for `+ − × ÷ %`, tax, margin and GT. Fall back to float only
   for irrational functions (`√`, trig, `xʸ` with non-integer y), and mark the value as
   approximate (`≈`) in the display. This follows Qalculate! and Android.
3. **Rounding applies at presentation and at defined commit points, never silently in the middle of
   a chain.** This matches desk calculators: the decimal and rounding selectors affect displayed and
   printed results, and an option controls whether rounded values are carried into the next step.
4. **Office semantics first, scientific second.** Default to adding-machine and immediate-execution
   behaviour that matches Casio and Sharp, with expression mode as a toggle.

### 10.2 Prioritised feature list

**Must-have (v1)**

| # | Feature | Notes |
|---|---|---|
| 1 | Basic arithmetic `+ − × ÷`, `±`, `%`, `√`, `00`, `⌫`, `CE`, `AC` | `%` follows desk semantics: `100+10%=110`, `100−10%=90`, `100×10%=10`, `50÷200%=25`. |
| 2 | Two entry modes: **Calculator** (immediate execution, the default) and **Expression** (precedence and parentheses, live preview) | A single toggle, shown in the status bar |
| 3 | **Tape** with operator symbols, totals `*`, subtotals `◇`, item count and running total | Shared by all three UIs and persisted by the daemon |
| 4 | **Editable tape** ("check and correct"): select an entry, change it, and every later line and total recomputes | The biggest advantage over paper. `big.Rat` makes the recomputation exact. |
| 5 | **GT** grand total (accumulates on `=`/`*`; first `GT` recalls it, second clears it) | `GT` indicator in the status bar |
| 6 | Memory `MC MR M+ M−` (single register), with an `M` indicator | Matches desk calculators. A multi-slot memory can come later. |
| 7 | **TAX+ / TAX−** with a stored rate (hold or long-press, or `Shift+T`, to set it), and net/tax/gross lines on the tape | Supports 1 rate in v1 |
| 8 | **Decimal selector** `F 0 1 2 3 4 6 ADD2` and **rounding selector** `↑ 5/4 ↓`, plus "half-even" in settings | Shown as segmented controls (GUI/web) or a status-bar cycle key (TUI) |
| 9 | **Thousands separators** and locale-aware decimal mark (`1,234.56` / `1.234,56` / `1 234,56`) | Separators are display-only; paste accepts any of these forms |
| 10 | **Copy and paste**: copy the result (raw or formatted), copy the whole tape as text/CSV, and paste numbers or whole expressions | Pasted text goes to the daemon to be parsed |
| 11 | Full keyboard support (see 10.5) | Identical in all UIs |
| 12 | Undo/redo of the last action | Simple to build because state lives in the daemon |
| 13 | Persistent session (tape, GT, memory and settings survive restarts) and a "New tape" action | |

**Nice-to-have (v1.x)**

- **COST / SELL / MARGIN** keys (enter any two to get the third), plus `MU` as a shortcut in Casio-compatible
  margin semantics. Make the semantics explicit in the tape (`MARGIN 15% → SELL 117.65`).
- Multiple tax rates (2–4 presets), and printing the tax amount on its own line.
- Tape annotations (a text label per line, Soulver-style), a non-add `#` entry for invoice numbers,
  and printing or exporting the tape to PDF/CSV.
- Named tapes (several sheets) with a list sidebar.
- Δ% (percent change) and `x²`/`1/x`.
- Multi-slot memory (as in Windows).
- Light, dark and "classic LCD" themes, plus accent colour.
- Always-on-top compact mode for the GUI, with a mini keypad and no tape.
- Currency conversion with stored rates (manual entry first, online fetch later).

**Later**

- Scientific panel (trig, log, `xʸ`, `π`, `e`, parentheses) with the float fallback.
- Notepad mode (Soulver-like): each line is text plus maths, with line references and totals, built
  on the same tape model.
- Units, date arithmetic, programmer (bases and bits) and TVM financial (`n i PV PMT FV`).
- Multi-user and remote web sessions with authentication, and history search.
- Showing results exactly as fractions or repeating decimals (`0.(3)`) when exactness matters.

### 10.3 Recommended keypad layout (office mode): 6 rows × 5 columns

```
┌──────┬──────┬──────┬──────┬──────┐
│  MC  │  MR  │  M−  │  M+  │  GT  │   memory / grand-total row (muted)
├──────┼──────┼──────┼──────┼──────┤
│  AC  │  CE  │  ⌫   │  %   │  ÷   │   clear keys red/orange, ops accent
├──────┼──────┼──────┼──────┼──────┤
│  7   │  8   │  9   │  ±   │  ×   │
├──────┼──────┼──────┼──────┼──────┤
│  4   │  5   │  6   │ TAX− │  −   │
├──────┼──────┼──────┼──────┼──────┤
│  1   │  2   │  3   │ TAX+ │  +   │
├──────┼──────┼──────┼──────┼──────┤
│  0   │  00  │  .   │  ◇   │  =   │   ◇ = subtotal; = acts as total (*)
└──────┴──────┴──────┴──────┴──────┘
```

- **Why this layout:**
  - The digit block in the left 3 columns and the operator column on the right match every
    mainstream calculator and desk model.
  - The 4th column holds the office keys, so they can be reached without leaving the keypad.
- **Optional business row** (toggled, sitting above the memory row, 5 keys):
  `COST  SELL  MARGIN  MU  √`
- **Selector strip** above the keypad, shaped like the slide switches on desk models:
  `DEC [F|0|1|2|3|4|ADD2]   ROUND [↑|5/4|↓]   TAX [rate 19%]   MODE [Calc|Expr]`
- **Scientific extension (later):** add 3–4 columns on the left (`( ) xʸ √ / sin cos tan π / ln log e 1/x`),
  as the Google search card does.
- **TUI:** render the same 6×5 grid in a compact box-drawing style. Also allow hiding the keypad,
  because keyboard users don't need it.

### 10.4 Display layout recommendation

```
┌────────────────────────────────────────────┬───────────────────────────┐
│ M  GT  DEC 2  5/4  TAX 19%  CALC   IC 07   │ TAPE  (Office • 2026-11-03)│
│                                            │          1,250.00  +      │
│                       1,250.00 + 380.50 +  │            380.50  +      │  ← expression line (small, grey)
│                                            │             12.99  −      │
│                               1,617.51     │ ────────────────────────  │  ← main result (large, right-aligned,
│                                            │   07     1,617.51  ◇      │     thousands separators, ≈ if approx)
│                                            │            19 %   TAX+    │
│                                            │            307.33  TAX    │
│                                            │          1,924.84  *      │
│                                            │ GT       5,410.20         │
└────────────────────────────────────────────┴───────────────────────────┘
           keypad below the display                tape: right panel (GUI/web), toggle/side pane (TUI)
```

- **Status bar** at the top: `M`, `GT`, decimal setting, rounding mode, tax rate, entry mode, item
  count and an `E` error indicator. On desk calculators these indicators are what users check first.
- **Expression line:** small and muted. It shows the pending operation or the full expression, and
  in Expression mode it also shows a greyed live preview of the result.
- **Main result:**
  - Large, right-aligned and in a monospace or tabular-figures font, so digits line up with the tape.
  - The font shrinks automatically to fit, then scrolls horizontally for more digits (Android).
  - Thousands separators are applied.
  - An `≈` prefix marks float-fallback values.
  - Click or `Ctrl+C` copies the value.
- **Tape panel:**
  - Columns are line number or item count, amount (right-aligned with a decimal tab) and operator symbol.
  - Totals are bold, with `*`. Subtotals use `◇`. GT has its own row.
  - Each line can be selected to edit or annotate it.
  - The footer shows the running total and GT.
  - Wide GUI/web windows put the tape on the right (Windows-style side panel); narrow windows and
    the TUI use a toggle (`Ctrl+T`).
- **Themes:**
  - Default is a modern neutral palette (light/dark) with **one accent colour** for operators and `=`.
  - Clear keys are red/orange, and the memory and GT row is muted.
  - An optional "Classic LCD" theme uses a green-grey display, a segment-style font and a beige keypad.
- **Sync cues:** a small session indicator, such as "● 3 clients", so users understand that the TUI,
  GUI and web UI are the same live calculator.

### 10.5 Keyboard map (identical in all UIs)

| Key | Action | Key | Action |
|---|---|---|---|
| `0–9`, `.`/`,` | Digits and decimal mark (locale-aware) | `Enter`, `=` | Equals / total `*` |
| `+ − * /` | Operators | `Shift+Enter` or `S` | Subtotal `◇` |
| `%` | Percent (desk semantics) | `Backspace` | ⌫ delete digit |
| `Esc` | AC (twice: also clear GT prompt) | `Delete` | CE |
| `F9` or `_` | ± | `Ctrl+M / Ctrl+R / Ctrl+P / Ctrl+Q / Ctrl+L` | MS / MR / M+ / M− / MC (Windows-compatible) |
| `G` | GT recall (twice clears) | `T` / `Shift+T` | TAX+ / TAX− |
| `D` | Cycle decimal setting | `R` | Cycle rounding mode |
| `Ctrl+C` / `Ctrl+Shift+C` | Copy result / copy tape | `Ctrl+V` | Paste number or expression |
| `Ctrl+Z` / `Ctrl+Y` | Undo / redo | `Ctrl+T` | Toggle tape |
| `Ctrl+E` | Toggle Calc/Expr mode | `↑/↓` in tape | Select line → `Enter` to edit |

### 10.6 Office-specific semantics to pin down (write tests first)

- **Tape with running total:**
  - Every committed entry appends `{amount, op, runningTotal, itemCount, note}`.
  - `=` or `*` closes the batch, adds it to GT and resets the item count.
  - `◇` shows the subtotal without closing the batch.
  - Editing line *k* recomputes lines *k..n* exactly.
- **GT:** The sum of all batch totals since GT was last cleared. If the GT setting is off, totals
  don't accumulate.
- **Tax:**
  - `TAX+` gives `net × (1 + r)`, and `TAX−` gives `gross ÷ (1 + r)`. Both print the net, tax and
    gross lines.
  - The rate is stored as a `big.Rat` from its decimal string, so 19% is exactly 19/100.
- **Cost, sell and margin:**
  - `sell = cost ÷ (1 − m)`
  - `cost = sell × (1 − m)`
  - `m = (sell − cost) ÷ sell`
  - Also show the mark-up on cost, `(sell − cost) ÷ cost`, because users mix up margin and mark-up.
  - `MU` follows the Casio definition: `cost ÷ m% MU`.
- **Decimal selector:**
  - `F` shows the exact value up to a configured maximum of significant digits. A repeating decimal
    gets an ellipsis or `≈`.
  - `0–6` fix the number of decimals.
  - `ADD2` auto-inserts the decimal point so that `1234` enters 12.34, for money entry.
- **Rounding modes:**
  - Up (away from zero) and half-up (5/4).
  - Down (truncate, also called CUT).
  - Half-even as an option in settings, for banker's rounding.
  - Implement all of them on `big.Rat`: never round through float.
- **Thousands separators:** On by default. The grouping style follows the locale or settings, and
  the Indian `12,34,567` style is optional.
- **Copy and paste:**
  - Copy gives the plain number by default, or the formatted number as an option.
  - Tape export writes TSV/CSV that pastes cleanly into spreadsheets.
  - Paste strips separators and currency symbols and accepts either decimal mark.
  - Pasting a multi-line list of numbers (for example a column copied from Excel) enters each one
    as a `+` tape item. Spreadsheet users want this, and few calculators offer it.
