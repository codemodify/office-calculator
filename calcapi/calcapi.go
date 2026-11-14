// Package calcapi is the contract between office-calculatord, which owns
// the calculator (its tabs, what is typed in each, the memory, the tape,
// the forms' values), and its renderers (the terminal, desktop and web
// UIs), which show it and pass on what the person does. Every renderer
// connected shows the same calculator: a key pressed, a tab chosen, a field
// filled in one shows in all of them (StateEvent).
//
// The daemon describes everything a renderer shows, so the three UIs stay
// alike and need no knowledge of what a tab does: the tabs (Modes), each
// with its keypad, the display and its readouts, and a tab's panel (a form:
// fields, result rows, tables and actions) for the tabs that are forms
// (TAX, Currency, Financial, Date & units, Math's solvers).
//
// The stubs are generated, the Go one beside this file and the web UI's
// TypeScript one into wui/web/src:
//
//	go generate ./calcapi
package calcapi

import (
	"context"
	"time"

	"goframework.io/app-spec/protocol"
)

//go:generate go run goframework.io/app-plugin/stub Calculator
//go:generate go run goframework.io/app-plugin/stub -typescript ../wui/web/src/calcapi.ts -client app-client-typescript -states Calculator=CalculatorStates Calculator

// Version is the API's version.
const Version = "2.3.0"

// SocketName is the daemon's Unix socket's name in the user's runtime
// folder (goframework.io/vfs-source-disk's UserPlaces for
// "office-calculator"), where the renderers on this machine dial it.
const SocketName = "office-calculatord.sock"

// TokenFile is the token file's name beside the socket: the token the
// user's programs present when they reach the daemon over its WebSocket,
// which every user of the machine reaches (goframework.io/app-spec's
// transport.TokenFile: made when missing, only the user may read it).
const TokenFile = "office-calculatord.token"

// Calculator is offered by the daemon to its renderers.
type Calculator interface {
	// State is the calculator as it is now.
	State(ctx context.Context) (State, error)
	// Modes are the tabs, in their order, each with its keypad: all of
	// them at once, so a renderer switches tabs without asking. Which of
	// them are shown now is State.Modes.
	Modes(ctx context.Context) ([]Mode, error)
	// SetMode shows another tab (Mode.ID), in every renderer; an error for
	// a tab not shown now (not in State.Modes).
	SetMode(ctx context.Context, mode string) (State, error)
	// Press presses a key of the tab shown (Key.ID).
	Press(ctx context.Context, key string) (State, error)
	// Type presses the keys of text, as pasted: "12*(3+4)=".
	Type(ctx context.Context, text string) (State, error)
	// SetField sets a field of the tab shown's panel, as the person typed
	// or chose it.
	SetField(ctx context.Context, field FieldValue) (State, error)
	// Act runs an action of the tab shown's panel: a button, or a table
	// row's button.
	Act(ctx context.Context, action ActionInput) (State, error)
	// Recall puts the result of the tape's line at index into what is
	// typed in the tab shown, as a number.
	Recall(ctx context.Context, index int) (State, error)
	// ClearTape forgets the tape and the grand total.
	ClearTape(ctx context.Context) (State, error)
	// SetSettings changes how numbers are shown and angles read.
	SetSettings(ctx context.Context, settings Settings) (State, error)
	// Undo takes back the last change, in every renderer: a key (the
	// digits of a number typed one after another are one change), a text
	// typed, a field (its keystrokes one change), an action, a tab shown,
	// the memory, a tape line recalled, the tape cleared, the settings
	// (but "Show tape", a view). The rates the daemon fetched are never
	// taken back. Nothing happens when there is nothing to undo
	// (State.CanUndo). The history lasts as long as the daemon runs.
	Undo(ctx context.Context) (State, error)
	// Redo makes again the change Undo took back; nothing when there is
	// none (State.CanRedo): a change after an Undo forgets what Redo would
	// have made again.
	Redo(ctx context.Context) (State, error)
	// Evaluate works out an expression on its own, leaving the calculator
	// as it is: for scripts.
	Evaluate(ctx context.Context, expression string) (Result, error)
}

// StateEvent is the daemon's state (app-spec's states, R13): every
// renderer is given the newest State at each connection, then each newer
// one, never an older one after a newer one.
const StateEvent = "calculator.state"

// CalculatorStates are the states the daemon keeps.
var CalculatorStates = protocol.States{StateEvent: State{}}

// The tabs' IDs, in their order.
const (
	ModeSimple     = "simple"
	ModeOffice     = "office"
	ModeTax        = "tax"
	ModeCurrency   = "currency"
	ModeScience    = "science"
	ModeMath       = "math"
	ModeProgrammer = "programmer"
	ModeFinancial  = "financial"
	ModeDates      = "dates"
)

// Mode is a tab.
type Mode struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	// Summary says what the tab is for, for a tooltip.
	Summary string `json:"summary"`
	// Keys switch to it, as the web names keys: "Alt+1", and "Ctrl+Alt+1"
	// for the browsers that keep Alt with a digit for their own tabs.
	Keys []string `json:"keys,omitempty"`
	// Input is how the tab takes numbers: "expression" (typed with
	// precedence, worked out live), "adding" (a desk calculator's adding
	// machine: + and − add to a running total), "integer" (whole numbers in
	// a base) or "form" (a panel of fields).
	Input string `json:"input"`
	// Keypad is the tab's keys; empty for a form with none.
	Keypad Keypad `json:"keypad"`
}

// The tabs' inputs.
const (
	InputExpression = "expression"
	InputAdding     = "adding"
	InputInteger    = "integer"
	InputForm       = "form"
)

// State is what a renderer shows.
type State struct {
	// Mode is the tab shown (Mode.ID).
	Mode string `json:"mode"`
	// Modes are the tabs a renderer shows (Mode.ID), in their order: only
	// Simple until Settings.Advanced shows them all. A renderer hides its
	// tab bar while there is one.
	Modes []string `json:"modes"`
	// Expression is the line above the display: what is typed ("1,250 ×
	// (3 + 4"), after "=" what was worked out (ending in " ="), in Office
	// the operation waiting ("1,250 ×").
	Expression string `json:"expression"`
	// Display is the big line: the result, else what is typed comes to so
	// far, else "0".
	Display string `json:"display"`
	// Error is why the last key failed ("cannot divide by zero"); "" when
	// none. The next key clears it.
	Error string `json:"error,omitempty"`
	// Notice is a passing remark worth reading once ("rates of
	// 2026-11-02"); "" when none.
	Notice string `json:"notice,omitempty"`
	// Evaluated says Display is a result.
	Evaluated bool `json:"evaluated,omitempty"`
	// Approximate says Display is rounded from a value the calculator could
	// not hold exactly (√2, π, 1 ÷ 3) or that the decimals shown round:
	// shown with ≈.
	Approximate bool `json:"approximate,omitempty"`
	// Indicators are the display's marks, as a desk calculator's LCD has
	// them: "M", "GT", "DEC 2", "5/4", "DEG", "HEX", "QWORD", "OVF".
	Indicators []string `json:"indicators,omitempty"`
	// Readouts are lines of the display under the big one: Programmer's
	// value in every base, Math's fraction and factors, Office's item
	// count and total.
	Readouts []Readout `json:"readouts,omitempty"`
	// Disabled are the keys of the tab's keypad that do nothing now (the
	// digits a base has not, in Programmer).
	Disabled []string `json:"disabled,omitempty"`
	// Panel is the tab's form; nil for a tab with none.
	Panel *Panel `json:"panel,omitempty"`
	// Memory is the memory's value as shown; "" when it is empty. One
	// memory, every tab's.
	Memory string `json:"memory,omitempty"`
	// GrandTotal is the sum of every result since the tape was cleared, as
	// shown (a desk calculator's GT).
	GrandTotal string `json:"grandTotal"`
	// Tape is the results worked out in every tab, oldest first.
	Tape []Entry `json:"tape"`
	// Settings are the settings in force.
	Settings Settings `json:"settings"`
	// CanUndo says Undo has a change to take back, CanRedo that Redo has
	// one to make again: for a renderer's Undo and Redo controls.
	CanUndo bool `json:"canUndo,omitempty"`
	CanRedo bool `json:"canRedo,omitempty"`
	// Clients is how many renderers show this calculator now.
	Clients int `json:"clients"`
}

// Readout is a line under the display.
type Readout struct {
	Label string `json:"label"`
	Value string `json:"value"`
	// Mono asks for a monospaced face: digits of a base, bits.
	Mono bool `json:"mono,omitempty"`
}

// Entry is a line of the tape.
type Entry struct {
	// Mode is the tab it was worked out in.
	Mode string `json:"mode"`
	// Expression is what was worked out; "" for a line of a desk
	// calculator's tape, which is a number and its Mark.
	Expression string `json:"expression"`
	Result     string `json:"result"`
	// Mark is a desk calculator's tape's mark after the number: "+", "−",
	// "×", "÷", "=", "*" (a total), "◇" (a subtotal), "#" (a number that
	// is not added: an invoice's), "%", "T+" "T−" (tax), "C" "S" "M" (cost,
	// sell, margin); "" for an expression's line.
	Mark string `json:"mark,omitempty"`
	// Items is a total's count of the numbers added (a desk calculator's
	// item count); 0 for other lines.
	Items int `json:"items,omitempty"`
	// Recallable says Recall takes its result.
	Recallable bool      `json:"recallable,omitempty"`
	At         time.Time `json:"at"`
}

// Settings are how numbers are shown and angles read: every tab's.
type Settings struct {
	// Places is the number of decimals shown: -1 (Auto) as many as the
	// number needs, up to 12; 0 to 10 rounds as Rounding says, as a desk
	// calculator's decimal selector.
	Places int `json:"places"`
	// Rounding is how a number is rounded to Places: "5/4" (half away from
	// zero, the default), "up" (away from zero), "down" (toward zero, a
	// desk calculator's CUT), "even" (half to even, a banker's).
	Rounding string `json:"rounding"`
	// Grouping writes thousands separators: 1,234,567.
	Grouping bool `json:"grouping"`
	// Degrees reads the trigonometry's angles in degrees, else radians.
	Degrees bool `json:"degrees"`
	// TaxRate is Office's TAX+ and TAX− keys' rate in percent.
	TaxRate string `json:"taxRate"`
	// Tape shows the tape beside the calculator, in every renderer; hidden
	// until the person asks for it.
	Tape bool `json:"tape,omitempty"`
	// Advanced shows every tab, in every renderer; without it only Simple
	// is shown (State.Modes). Each run of the daemon starts without it: it
	// lasts until the daemon stops, and is never kept.
	Advanced bool `json:"advanced,omitempty"`
}

// Auto is Settings.Places for as many decimals as a number needs.
const Auto = -1

// The roundings.
const (
	RoundHalfUp = "5/4"
	RoundUp     = "up"
	RoundDown   = "down"
	RoundEven   = "even"
)

// Result is an expression worked out on its own.
type Result struct {
	// Value is the result as shown, with the settings in force.
	Value string `json:"value"`
	// Exact says the value is exact, not rounded.
	Exact bool `json:"exact"`
	// Error is why it could not be worked out; "" when it was.
	Error string `json:"error,omitempty"`
}

// Keypad is the keys a renderer shows: Rows of Keys, every row Columns
// wide.
type Keypad struct {
	Columns int     `json:"columns"`
	Rows    [][]Key `json:"rows"`
}

// Key is a key of a keypad.
type Key struct {
	// ID is what Press takes.
	ID string `json:"id"`
	// Label is what the key shows.
	Label string `json:"label"`
	// Title says what it does, for a tooltip and a screen reader.
	Title string `json:"title"`
	// Kind groups keys for their colour: digit, operator, function,
	// memory, control, equals.
	Kind string `json:"kind"`
	// Keys are the keyboard's keys that press it, named as the web's
	// KeyboardEvent.key names them ("7", "+", "Enter", "Backspace",
	// "Escape", "Delete", "Ctrl+r"), each renderer reading its own
	// keyboard's so.
	Keys []string `json:"keys,omitempty"`
}

// The kinds of keys.
const (
	KindDigit    = "digit"
	KindOperator = "operator"
	KindFunction = "function"
	KindMemory   = "memory"
	KindControl  = "control"
	KindEquals   = "equals"
)

// Panel is a tab's form: what the person fills in, and what comes of it.
type Panel struct {
	// Sections are the form's parts, top to bottom.
	Sections []Section `json:"sections"`
}

// Section is a part of a panel: a titled group of fields, the rows they
// come to, a table, and buttons.
type Section struct {
	ID    string `json:"id"`
	Title string `json:"title,omitempty"`
	// Note is a line of help under the title.
	Note    string   `json:"note,omitempty"`
	Fields  []Field  `json:"fields,omitempty"`
	Rows    []Row    `json:"rows,omitempty"`
	Table   *Table   `json:"table,omitempty"`
	Actions []Action `json:"actions,omitempty"`
}

// Field is a field of a panel.
type Field struct {
	// ID is what SetField takes; unique in the panel.
	ID    string `json:"id"`
	Label string `json:"label"`
	// Kind is "number", "text", "date" (YYYY-MM-DD) or "select" (one of
	// Options).
	Kind  string `json:"kind"`
	Value string `json:"value"`
	// Options are a select's choices.
	Options []Option `json:"options,omitempty"`
	// Placeholder is what an empty field shows.
	Placeholder string `json:"placeholder,omitempty"`
	// Error is what is wrong with the value; "" when nothing is.
	Error string `json:"error,omitempty"`
}

// The kinds of fields.
const (
	FieldNumber = "number"
	FieldText   = "text"
	FieldDate   = "date"
	FieldSelect = "select"
)

// Option is a select's choice.
type Option struct {
	Value string `json:"value"`
	Label string `json:"label"`
}

// Row is a result: a label and its value.
type Row struct {
	Label string `json:"label"`
	Value string `json:"value"`
	// Strong marks the row that is the answer.
	Strong bool `json:"strong,omitempty"`
	// Approximate says the value is rounded: shown with ≈.
	Approximate bool `json:"approximate,omitempty"`
}

// Table is a table of a panel: an invoice's lines, a loan's schedule, the
// rates.
type Table struct {
	Columns []Column   `json:"columns"`
	Rows    [][]string `json:"rows"`
	// RowAction is an action each row has (Act with the row's Index):
	// remove a line; nil for none.
	RowAction *Action `json:"rowAction,omitempty"`
	// Footer is a last row set apart: the totals.
	Footer []string `json:"footer,omitempty"`
	// CellAction is an action each cell has, a click on it (Act with the
	// cell's index in CellIndex): a bit flipped; nil for none.
	CellAction *Action `json:"cellAction,omitempty"`
	// CellIndex is each cell's Index for CellAction, as Rows are laid out;
	// -1 for a cell with none.
	CellIndex [][]int `json:"cellIndex,omitempty"`
}

// Column is a table's column.
type Column struct {
	Title string `json:"title"`
	// Numeric aligns it at the end.
	Numeric bool `json:"numeric,omitempty"`
}

// Action is a button of a panel.
type Action struct {
	// ID is what Act takes; unique in the panel.
	ID    string `json:"id"`
	Label string `json:"label"`
	// Primary marks the button Enter presses.
	Primary bool `json:"primary,omitempty"`
}

// FieldValue is SetField's input.
type FieldValue struct {
	ID    string `json:"id"`
	Value string `json:"value"`
}

// ActionInput is Act's input.
type ActionInput struct {
	ID string `json:"id"`
	// Index is the table row a row action is for.
	Index int `json:"index,omitempty"`
}

// The keys' IDs, every tab's; a tab has those its keypad shows.
const (
	KeyPoint      = "."
	KeyDoubleZero = "00"
	KeyTripleZero = "000"
	KeyAdd        = "+"
	KeySubtract   = "-"
	KeyMultiply   = "*"
	KeyDivide     = "/"
	KeyPower      = "^"
	KeyPercent    = "%"
	KeySquare     = "square"
	KeySqrt       = "sqrt"
	KeyOpen       = "("
	KeyClose      = ")"
	KeyPi         = "pi"
	KeyE          = "e"
	KeyNegate     = "negate"
	KeyEquals     = "="
	KeyBack       = "back"
	KeyClear      = "clear"
	KeyClearEntry = "clear-entry"
	KeyMemClear   = "mc"
	KeyMemRecall  = "mr"
	KeyMemAdd     = "m+"
	KeyMemSub     = "m-"
	KeyTaxAdd     = "tax+"
	KeyTaxSub     = "tax-"
	KeyGrandTotal = "gt"
	KeyFactorial  = "!"
	KeyInverse    = "inverse"
	KeyPlaces     = "places"   // the decimal selector: F (as many as needed), 0, 1, 2, 3, 4, 6
	KeyRounding   = "rounding" // the rounding selector: 5/4, up, down, even
	KeyAngle      = "angle"    // degrees or radians

	// Science's functions, typed as names
	KeySin   = "sin"
	KeyCos   = "cos"
	KeyTan   = "tan"
	KeyAsin  = "asin"
	KeyAcos  = "acos"
	KeyAtan  = "atan"
	KeySinh  = "sinh"
	KeyCosh  = "cosh"
	KeyTanh  = "tanh"
	KeyLn    = "ln"
	KeyLog   = "log"
	KeyExp   = "exp"  // eˣ
	KeyTenX  = "tenx" // 10ˣ
	KeyCbrt  = "cbrt" // ∛
	KeyCube  = "cube" // x³
	KeyAbs   = "abs"  // |x|
	KeyTimes = "ee"   // ×10ʸ: a number's exponent

	// Math's
	KeyGCD      = "gcd"
	KeyLCM      = "lcm"
	KeyMod      = "mod"
	KeyNCR      = "ncr"
	KeyNPR      = "npr"
	KeyFloor    = "floor"
	KeyCeil     = "ceil"
	KeyRound    = "round"
	KeyFraction = "fraction" // shows the value as a fraction, a mixed number or a decimal, in turn

	// Office's adding machine
	KeySubtotal = "subtotal" // ◇: the running total, kept
	KeyTotal    = "total"    // *: the running total, onto the tape and into GT, then cleared
	KeyNonAdd   = "nonadd"   // #: a number onto the tape, not added (an invoice's)
	KeyCost     = "cost"
	KeySell     = "sell"
	KeyMargin   = "margin"
	KeyMarkUp   = "mu"
	KeyDelta    = "delta" // Δ%: the change from one number to the next, in percent
	KeyAverage  = "avg"   // the running total over the item count

	// Programmer's
	KeyHexA   = "A"
	KeyHexB   = "B"
	KeyHexC   = "C"
	KeyHexD   = "D"
	KeyHexE   = "E"
	KeyHexF   = "F"
	KeyAnd    = "and"
	KeyOr     = "or"
	KeyXor    = "xor"
	KeyNot    = "not"
	KeyNand   = "nand"
	KeyNor    = "nor"
	KeyShl    = "shl"
	KeyShr    = "shr"
	KeyRol    = "rol"
	KeyRor    = "ror"
	KeyHex    = "hex"
	KeyDec    = "dec"
	KeyOct    = "oct"
	KeyBin    = "bin"
	KeyWidth  = "width"  // cycles the word: QWORD, DWORD, WORD, BYTE, unbounded
	KeySigned = "signed" // signed or unsigned
)
