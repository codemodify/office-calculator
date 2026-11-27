# office-calculator: first steps

A desk calculator for everyday sums and office work. Its arithmetic is
exact (0.1 + 0.2 is 0.3), it keeps a tape of what you worked out with a
grand total, and it has tax keys. One calculator is shared by every
window you open: a key pressed in the terminal shows in the window and in
the browser too.

## starting it

- **In a window:** pick **Calculator** in your desktop's menu, or run
  `office-calculator-gui`.
- **In a terminal** (or over SSH): `office-calculator-tui`. `Alt+X`
  quits it, as does the `×` at the end of its top line.
- **In a browser:** run `office-calculator-wui &`, then
  `office-calculator-wui open`, which opens `http://127.0.0.1:50111/`.

Behind them runs `office-calculatord`, the daemon: it holds the
calculator, its memory, tape and settings, and a UI starts it when it is
not running. To have it start at every login: `office-calculatord install`
(`office-calculatord uninstall` undoes it).

## first things to do

1. **Work out a sum.** Type `12.5 * 4 + 10%` and watch the result as you
   go; press `Enter` (or `=`) to finish it. `200 + 10%` is 220, as on a
   desk calculator. A result rounded on screen is marked `≈`.
2. **See the tape.** Turn on **show tape** in the title bar (the top bar
   in the browser, the top line in the terminal). Click a line on the tape
   to put its result back into your sum. The tape's **Clear tape** button
   starts it again.
3. **Use the memory and the grand total.** `Ctrl+P` adds the value to the
   memory, `Ctrl+R` recalls it. The grand total (GT) adds up every result
   since the tape was cleared.
4. **Open the other tabs.** Turn on **advanced** to show all nine tabs at
   the foot: Simple, Office, TAX, Currency, Science, Math, Programmer,
   Financial, Date & units. `Alt+1` … `Alt+9` switch between them
   (`Ctrl+Alt+1` … in a browser). Each key's tooltip names its keyboard
   key.
5. **Pick a theme.** Settings, at the right of the title bar.

## where your data lives

The memory, tape and settings are kept in
`~/.data/office-calculator/calculator.json`, and the settings files in
`~/.config/office-calculator/`.

## keys

The same keys in the window, the terminal and the browser.

| Key | Does |
| --- | --- |
| digits, `.` or `,` | type a number |
| `+` `-` `*` (or `x`) `/` `^` | add, subtract, multiply, divide, power |
| `(` `)` | parentheses; those left open close at `=` |
| `%` | percent |
| `@` `q` `F9` | square root, square, change the sign |
| `Enter` or `=` | work it out, onto the tape |
| `Escape` | clear all |
| `Delete` | clear the entry (Office, Programmer) |
| `Backspace` | delete the last digit |
| `Ctrl+L` `Ctrl+R` `Ctrl+Q` `Ctrl+P` | memory: clear, recall, subtract, add |
| `g` | grand total (Office) |
| `t` `T` | add the tax, take the tax out (Office) |
| `d` | decimal places (Office) |
| `Alt+1` … `Alt+9` | show a tab (`Ctrl+Alt+1` … in a browser) |
| `Ctrl+Tab` `Ctrl+Shift+Tab` | the next tab, the tab before |
| `Ctrl+Z` | undo |
| `Ctrl+Shift+Z` or `Ctrl+Y` | redo |
| `Ctrl+C` | copy the value |
| `Ctrl+V` | type what the clipboard holds |
| `Alt+X` | quit (the terminal UI) |

The other tabs have more keys of their own: hold the pointer over a key
to see its keyboard key. In a terminal without the kitty keyboard
protocol, the keys with `Ctrl+Tab`, `Ctrl+Shift+Tab` and `Ctrl+Shift+Z`
are also on `Alt` with the same key.

## help

- Each program prints its options with `--help`, for example
  `office-calculator-gui --help`.
- [`readme.md`](readme.md) explains every tab and setting in full.
- The source: https://github.com/codemodify/office-calculator
