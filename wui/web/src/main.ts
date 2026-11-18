// office-calculator's web UI: the calculator office-calculatord owns, in a
// browser, the same one the terminal and desktop UIs show. The page
// connects to the daemon through the server that serves it (/clients),
// shows the state the daemon publishes (the tabs, the display, the keypad
// and the panel of the tab shown, the tape), and passes on what is done.

import { connect, NotConnectedError, type Connection, type Status } from "app-client-typescript";
import { calculatorStates, newCalculator, StateEvent } from "./calcapi.ts";
import type { Calculator, Entry, Key, Keypad, Mode, Settings, State } from "./calcapi.ts";
import { isField, PanelView } from "./panel.ts";

const $ = <T extends HTMLElement>(id: string) => document.getElementById(id) as T;

let calculator: Calculator | undefined;
let allModes: Mode[] = []; // the daemon's tabs
let modes: Mode[] = []; // those shown (State.modes), in the tab bar
let shownIDs = ""; // their IDs, as the tab bar was built for them
let mode: Mode | undefined; // the tab shown, whose keypad is drawn
let state: State | undefined; // the state shown
let newest: State | undefined; // the daemon's newest, shown once the tabs are here
// how the connection stands, "" once connected, and whether that is a
// problem: the words internal/link's StatusText gives the Go UIs (R9)
let link = { text: "connecting…", problem: false };
let lastNotice = "";
const buttons = new Map<string, HTMLButtonElement>();
const tabs = new Map<string, HTMLButtonElement>();

// calls go to the daemon one at a time, in the order of the keys pressed
let queue: Promise<unknown> = Promise.resolve();
function call(work: (c: Calculator) => Promise<unknown>): void {
	queue = queue.then(async () => {
		if (!calculator) return;
		try {
			await work(calculator);
		} catch (error) {
			toast(error instanceof NotConnectedError ? "not connected to the daemon" : String(error));
		}
	});
}

function press(id: string): void {
	call((c) => c.Press(id));
}

const panel = new PanelView($("panel"), {
	setField: (id, value) => call((c) => c.SetField({ id, value })),
	act: (id, index) => call((c) => c.Act(index === undefined ? { id } : { id, index })),
});

// --- the tabs -----------------------------------------------------------------

// showModes shows the tabs ids names (State.modes), in their order; the
// first alone, Simple, for none. The bar is hidden while there is one.
function showModes(ids: string[] | null | undefined): void {
	const shown = ids?.length ? allModes.filter((m) => ids.includes(m.id)) : allModes.slice(0, 1);
	const key = shown.map((m) => m.id).join(" ");
	if (key === shownIDs) return;
	shownIDs = key;
	modes = shown;
	buildTabs();
	$("tabs").hidden = modes.length < 2;
}

function buildTabs(): void {
	const bar = $("tabs");
	tabs.clear();
	bar.replaceChildren(
		...modes.map((tab) => {
			const button = document.createElement("button");
			button.type = "button";
			button.role = "tab";
			button.id = "tab-" + tab.id;
			button.setAttribute("aria-controls", "calculator");
			button.textContent = tab.title;
			const keys = tab.keys?.length ? ` (${tab.keys.join(" or ")})` : "";
			button.title = tab.summary + keys;
			// a click leaves the focus where it was: digits typed go to the keypad
			button.addEventListener("mousedown", (event) => event.preventDefault());
			button.addEventListener("click", () => showTab(tab.id));
			tabs.set(tab.id, button);
			return button;
		}),
	);
}

function showTab(id: string): void {
	if (id === state?.mode) return;
	panel.commitActive();
	call((c) => c.SetMode(id));
}

// the arrows move along the tab bar when it has the focus
$("tabs").addEventListener("keydown", (event) => {
	const index = modes.findIndex((tab) => tab.id === state?.mode);
	if (index < 0 || modes.length === 0) return;
	let next = -1;
	if (event.key === "ArrowRight") next = (index + 1) % modes.length;
	else if (event.key === "ArrowLeft") next = (index - 1 + modes.length) % modes.length;
	else if (event.key === "Home") next = 0;
	else if (event.key === "End") next = modes.length - 1;
	if (next < 0) return;
	event.preventDefault();
	event.stopPropagation();
	tabs.get(modes[next].id)?.focus();
	showTab(modes[next].id);
});

function renderTabs(current: string): void {
	for (const [id, button] of tabs) {
		const selected = id === current;
		const was = button.getAttribute("aria-selected") === "true";
		button.setAttribute("aria-selected", String(selected));
		button.tabIndex = selected ? 0 : -1;
		// on a narrow screen the bar scrolls: the tab chosen comes into it
		if (selected && !was) button.scrollIntoView({ block: "nearest", inline: "nearest" });
	}
	$("calculator").setAttribute("aria-labelledby", "tab-" + current);
}

// --- the keypad ---------------------------------------------------------------

function buildKeypad(pad: Keypad | undefined): void {
	const grid = $("keypad");
	grid.replaceChildren();
	buttons.clear();
	const rows = pad?.rows ?? [];
	grid.hidden = rows.length === 0;
	grid.style.gridTemplateColumns = `repeat(${pad?.columns || 4}, 1fr)`;
	grid.classList.toggle("wide", (pad?.columns ?? 4) > 5);
	for (const row of rows) {
		for (const key of row ?? []) {
			const button = document.createElement("button");
			button.type = "button";
			button.textContent = key.label;
			button.className = key.kind;
			button.dataset.key = key.id;
			button.title = key.keys?.length ? `${key.title} (${key.keys.join(", ")})` : key.title;
			button.setAttribute("aria-label", key.title);
			button.tabIndex = -1; // the keys are typed: Enter is "=", not the button last clicked
			button.addEventListener("mousedown", (event) => event.preventDefault());
			button.addEventListener("click", () => press(key.id));
			grid.append(button);
			buttons.set(key.id, button);
		}
	}
}

// keyName names a key as calcapi.Key.keys does: "7", "+", "Enter",
// "Ctrl+r", "Ctrl+Enter".
function keyName(event: KeyboardEvent): string {
	if (!(event.ctrlKey || event.metaKey)) return event.key;
	return "Ctrl+" + (event.key.length === 1 ? event.key.toLowerCase() : event.key);
}

// tabKeyName names Alt+digit and Ctrl+Alt+digit as calcapi.Mode.keys does,
// from the key's place (a layout's Alt+1 may type "¡"); "" for another key.
function tabKeyName(event: KeyboardEvent): string {
	if (!event.altKey) return "";
	const digit = /^(?:Digit|Numpad)([0-9])$/.exec(event.code)?.[1] ?? (/^[0-9]$/.test(event.key) ? event.key : "");
	if (!digit) return "";
	return (event.ctrlKey ? "Ctrl+Alt+" : "Alt+") + digit;
}

function keyFor(name: string): Key | undefined {
	for (const row of mode?.keypad.rows ?? []) {
		for (const key of row ?? []) {
			if (key.keys?.includes(name)) return key;
		}
	}
	return undefined;
}

document.addEventListener("keydown", (event) => {
	if (ended) return; // the session is over: no calculator to press
	if (settingsDialog.open) return; // Settings has the keys (Escape closes it)
	const tabKey = tabKeyName(event);
	if (tabKey) {
		const tab = modes.find((m) => m.keys?.includes(tabKey));
		if (tab) {
			event.preventDefault();
			// the keys typed next go to the tab's keypad, not to a tab left focused
			const active = document.activeElement;
			if (active instanceof HTMLElement && $("tabs").contains(active)) active.blur();
			showTab(tab.id);
		}
		return;
	}
	// typing in a field goes to the field (Escape there leaves it: panel.ts);
	// Alt with a letter goes on to the browser (the tape and Advanced have
	// no key, only their boxes: the owner, 2026-11-13)
	if (isField(event.target) || event.altKey) return;
	// Enter and Space press a focused button of the panel or another tab;
	// on the tab shown, Enter is the keypad's
	const target = event.target;
	if (target instanceof HTMLButtonElement && (event.key === "Enter" || event.key === " ")) {
		if (!(target.role === "tab" && target.getAttribute("aria-selected") === "true")) return;
	}
	const name = keyName(event);
	// Undo and Redo, the daemon's (a field keeps them for its own text, above)
	if (name === "Ctrl+z" || name === "Ctrl+y") {
		event.preventDefault();
		if (name === "Ctrl+z" && !event.shiftKey) undo();
		else redo();
		return;
	}
	if (name === "Ctrl+c" && !window.getSelection()?.toString()) {
		copy();
		event.preventDefault();
		return;
	}
	const key = keyFor(name);
	if (!key) return;
	event.preventDefault();
	if (state?.disabled?.includes(key.id)) return;
	press(key.id);
	const button = buttons.get(key.id);
	button?.classList.add("pressed");
	setTimeout(() => button?.classList.remove("pressed"), 90);
});

document.addEventListener("paste", (event) => {
	if (ended) return;
	if (isField(event.target)) return;
	const text = event.clipboardData?.getData("text/plain");
	if (!text) return;
	event.preventDefault();
	call((c) => c.Type(text));
});

function copy(): void {
	if (!state) return;
	const value = state.display.replaceAll("−", "-");
	navigator.clipboard?.writeText(value).then(
		() => toast("Copied " + state?.display),
		() => toast("The browser keeps the clipboard"),
	);
}

// undo and redo ask the daemon to take back the last change and to make it
// again: one history for every renderer.
function undo(): void {
	call((c) => c.Undo());
}

function redo(): void {
	call((c) => c.Redo());
}

// --- the top bar --------------------------------------------------------------

// The top bar is the desktop UI's title bar: show tape, advanced and 1k
// sep, toggles lit while on (aria-pressed, as the daemon says), then Undo,
// Redo and Settings (icons where the window has icons). None of them has a
// key of its own but Undo and Redo; a click leaves the keys with the
// keypad.
const toggles: [string, (settings: Settings) => void][] = [
	["show-tape", (s) => (s.tape = !s.tape)],
	["advanced", (s) => (s.advanced = !s.advanced)],
	["grouping", (s) => (s.grouping = !s.grouping)],
];
for (const [id, run] of [["undo", undo], ["redo", redo], ...toggles.map(([id, turn]) => [id, () => setting(turn)] as const)] as const) {
	const button = $<HTMLButtonElement>(id);
	button.addEventListener("mousedown", (event) => event.preventDefault()); // the keys stay with the keypad
	button.addEventListener("click", run);
}

// --- Settings: the theme ------------------------------------------------------

// The page's theme is its own, as the window's is: Light (the default) or
// Dark (the owner, 2026-11-18: a page offers those two alone), picked in
// Settings › Appearance, applied at once and kept in this browser.
const themeKey = "office-calculator-wui-theme";

function keptTheme(): string {
	try {
		return localStorage.getItem(themeKey) === "dark" ? "dark" : "light";
	} catch {
		return "light"; // storage refused: light, for this visit
	}
}

function applyTheme(id: string): void {
	if (id === "dark") document.documentElement.dataset.theme = "dark";
	else delete document.documentElement.dataset.theme;
}
applyTheme(keptTheme());

const settingsDialog = $<HTMLDialogElement>("settings-dialog");
$("settings").addEventListener("mousedown", (event) => event.preventDefault()); // the keys stay with the keypad
$("settings").addEventListener("click", () => {
	for (const radio of settingsDialog.querySelectorAll<HTMLInputElement>("input[name=theme]")) radio.checked = radio.value === keptTheme();
	settingsDialog.showModal();
	settingsDialog.querySelector<HTMLInputElement>("input[name=theme]:checked")?.focus(); // the pick, not the page's one tab
});
settingsDialog.addEventListener("change", (event) => {
	const radio = event.target;
	if (!(radio instanceof HTMLInputElement) || radio.name !== "theme") return;
	applyTheme(radio.value);
	try {
		localStorage.setItem(themeKey, radio.value);
	} catch {
		toast("Couldn't keep the theme: the browser refused");
	}
});
$("settings-close").addEventListener("click", () => settingsDialog.close());
settingsDialog.addEventListener("close", () => (document.activeElement as HTMLElement | null)?.blur());

function setPressed(id: string, on: boolean): void {
	$(id).setAttribute("aria-pressed", String(on));
}

// --- the settings -------------------------------------------------------------

function setting(change: (settings: Settings) => void): void {
	if (!state) return;
	const settings = { ...state.settings };
	change(settings);
	call((c) => c.SetSettings(settings));
}

const tax = $<HTMLInputElement>("tax");
tax.addEventListener("change", () => setting((s) => (s.taxRate = tax.value.trim().replace(/%$/, ""))));
tax.addEventListener("keydown", (event) => {
	if (event.key === "Enter" || event.key === "Escape") tax.blur();
});
$("clear-tape").addEventListener("click", () => call((c) => c.ClearTape()));

// --- showing the state --------------------------------------------------------

function render(next: State): void {
	state = next;
	showModes(next.modes);
	if (next.mode !== mode?.id) {
		mode = allModes.find((m) => m.id === next.mode);
		buildKeypad(mode?.keypad);
	}
	renderTabs(next.mode);

	// the display: its marks, what is typed, the value, the lines under it
	const indicators = $("indicators");
	indicators.replaceChildren(
		...(next.indicators ?? []).map((mark) => {
			const chip = document.createElement("span");
			chip.className = "chip";
			chip.textContent = mark;
			if (mark === "M" && next.memory) chip.title = "Memory: " + next.memory;
			if (mark === "GT") chip.title = "Grand total: " + next.grandTotal;
			if (mark === "OVF") chip.classList.add("warn");
			return chip;
		}),
	);
	renderStatus();
	$("expression").textContent = next.expression;
	const display = (next.approximate ? "≈ " : "") + next.display;
	$("display").textContent = display;
	const box = $("display-box");
	box.classList.toggle("long", display.length > 14);
	box.classList.toggle("longer", display.length > 22);
	$("error").textContent = next.error ?? "";
	const readouts = $("readouts");
	readouts.replaceChildren(
		...(next.readouts ?? []).flatMap((readout) => {
			const label = document.createElement("dt");
			label.textContent = readout.label;
			const value = document.createElement("dd");
			value.textContent = readout.value;
			if (readout.mono) value.className = "mono";
			return [label, value];
		}),
	);
	readouts.hidden = !next.readouts?.length;

	// the keys that do nothing now
	const disabled = new Set(next.disabled ?? []);
	for (const [id, button] of buttons) button.disabled = disabled.has(id);

	panel.render(next.panel);
	$("calculator").classList.toggle("form", buttons.size === 0);

	if (next.notice && next.notice !== lastNotice) toast(next.notice);
	lastNotice = next.notice ?? "";

	setPressed("grouping", next.settings.grouping);
	$<HTMLButtonElement>("undo").disabled = !next.canUndo;
	$<HTMLButtonElement>("redo").disabled = !next.canRedo;
	setPressed("show-tape", !!next.settings.tape);
	setPressed("advanced", !!next.settings.advanced);
	$("tax-rate").hidden = !next.settings.advanced; // Office's, while it is shown
	document.querySelector("main")?.classList.toggle("no-tape", !next.settings.tape);
	if (document.activeElement !== tax) tax.value = next.settings.taxRate;
	renderTape(next.tape ?? [], next.mode);
}

function renderTape(lines: Entry[], current: string): void {
	const list = $("tape"); // empty, as the window's, until a sum is worked out
	const titles = new Map(allModes.map((m) => [m.id, m.title])); // a tab not shown now's too
	list.replaceChildren(
		...lines.map((line, index) => {
			const item = document.createElement("li");
			const left = document.createElement("span");
			left.className = "expr";
			if (line.mode && line.mode !== current) {
				const tag = document.createElement("span");
				tag.className = "tag";
				tag.textContent = titles.get(line.mode) ?? line.mode;
				left.append(tag);
			}
			const result = document.createElement("span");
			result.className = "result";
			if (line.expression) {
				left.append(line.expression);
				result.textContent = "= " + line.result;
			} else {
				// a desk calculator's printed tape: the number and its mark
				// a total says what it is and how many numbers it adds, its numbers above it
				const name = line.mark === "*" ? "Total" : line.mark === "◇" ? "Subtotal" : "";
				const items = line.items ? `${line.items} item${line.items === 1 ? "" : "s"}` : "";
				left.append([name, items].filter(Boolean).join(", "));
				result.textContent = line.result;
				const mark = document.createElement("span");
				mark.className = "mark";
				mark.textContent = line.mark ?? "";
				result.append(mark);
				if (line.mark === "*" || line.mark === "◇" || line.mark === "=") item.classList.add("total");
			}
			item.append(left, result);
			const at = new Date(line.at).toLocaleString();
			if (line.recallable) {
				item.classList.add("recallable");
				item.title = `${at}: click to use ${line.result}`;
				item.addEventListener("click", () => call((c) => c.Recall(index)));
			} else {
				item.title = at;
			}
			return item;
		}),
	);
	list.scrollTop = list.scrollHeight;
}

// statusText is a connection's status in words for the person, as
// internal/link's StatusText has them: "" once connected.
function statusText(status: Status): { text: string; problem: boolean } {
	switch (status.phase) {
		case "connecting":
			return status.attempt > 1
				? { text: "can't reach the daemon, retrying…", problem: true }
				: { text: "connecting…", problem: false };
		case "waiting": {
			const retry = `retrying in ${Math.ceil((status.retryIn ?? 0) / 1000)}s`;
			return { text: status.attempt === 0 ? `lost the daemon, ${retry}` : `can't reach the daemon, ${retry}`, problem: true };
		}
		case "closed":
			return { text: "not connected to the daemon", problem: status.error !== undefined };
	}
	return { text: "", problem: false };
}

// daemonStatus shows, while the daemon is away, what the web UI says of
// it: "starting office-calculatord…", or why it could not be started
// (GET /daemon; the web UI starts it, R115), in place of the connection's
// words; nothing when it has nothing to say.
async function daemonStatus(): Promise<void> {
	try {
		const response = await fetch("/daemon", { cache: "no-store" });
		if (response.status === 401 || response.status === 403) {
			endSession(); // the session is over, not the daemon away
			return;
		}
		if (!response.ok) return;
		const daemon = (await response.json()) as { text: string; problem: boolean };
		if (daemon.text && link.text !== "" && !ended) {
			link = { text: daemon.text, problem: daemon.problem };
			renderStatus();
		}
	} catch {
		// the web UI itself is away: the connection's words stay
	}
}

function renderStatus(): void {
	if (ended) return;
	const status = $("status");
	status.classList.toggle("offline", link.problem);
	status.textContent = link.text || (state && state.clients > 1 ? `${state.clients} UIs` : "");
}

let toastTimer = 0;
function toast(text: string): void {
	const element = $("toast");
	element.textContent = text;
	element.classList.add("shown");
	clearTimeout(toastTimer);
	toastTimer = window.setTimeout(() => element.classList.remove("shown"), 3000);
}

// --- the session --------------------------------------------------------------

// The page's session (the launch link's cookie, with sign-in on) ends when
// it is not used for its idle time, at its lifetime, or when the web UI
// restarted (the cookie is not known any more); the page has no Sign out
// (the owner, 2026-11-14). The page then says so, in place of
// the calculator, and stops reconnecting: "connecting…" for ever would
// never get anywhere. Sign-in is off by default (GET /sign-in says): no
// session, and nothing ends the page.
let ended = false;
let signIn = false;
const stop = new AbortController(); // the connection's signal: no more dials
let live: Connection | undefined;

function endSession(): void {
	if (ended || !signIn) return;
	ended = true;
	stop.abort();
	void live?.close().catch(() => {});
	link = { text: "", problem: false };
	$("status").textContent = "";
	clearTimeout(toastTimer);
	$("toast").classList.remove("shown");
	document.querySelector("main")!.hidden = true;
	$("session-ended").hidden = false;
}

// checkSession asks for the page itself, as the browser would: 401 or 403,
// or a redirect (to a sign in), is the session ended; anything else is
// the daemon or the connection merely away, which the reconnecting keeps
// waiting for.
async function checkSession(): Promise<void> {
	if (ended || !signIn) return;
	try {
		const response = await fetch("/", { cache: "no-store", redirect: "manual", credentials: "same-origin" });
		if (response.status === 401 || response.status === 403 || response.type === "opaqueredirect") endSession();
	} catch {
		// the web UI itself is away: not known to be over
	}
}

// askSignIn asks the web UI whether sign-in is on; a 401 is a session
// already over.
async function askSignIn(): Promise<void> {
	try {
		const response = await fetch("/sign-in", { cache: "no-store", redirect: "manual", credentials: "same-origin" });
		if (response.status === 401 || response.type === "opaqueredirect") {
			signIn = true;
			endSession();
			return;
		}
		if (!response.ok) return;
		signIn = ((await response.json()) as { on: boolean }).on === true;
	} catch {
		// the web UI itself is away: taken as off
	}
}
void askSignIn();

// --- the connection -----------------------------------------------------------

function start(): void {
	renderStatus();
	const url = `${location.protocol === "https:" ? "wss" : "ws"}://${location.host}/clients`;
	connect({
		url,
		name: "web",
		reconnect: true,
		signal: stop.signal,
		onConnected: (connection) => {
			live = connection;
			calculator ??= newCalculator(connection);
		},
		onStatus: (status) => {
			if (ended) return;
			link = statusText(status);
			renderStatus();
			if (status.phase === "waiting" || status.phase === "closed") void checkSession(); // the session ended, or the daemon away?
			if (status.phase !== "connected") void daemonStatus();
		},
		// at each connection the tabs, read again while the call fails; the
		// state comes on its own (states), shown once the tabs are here
		onReload: async () => {
			if (!calculator) return;
			allModes = (await calculator.Modes()) ?? [];
			mode = undefined;
			shownIDs = ""; // the tab bar built again
			if (newest) render(newest);
		},
		// the newest state at each connection, then each newer one, never an
		// older one after a newer one (R13)
		states: calculatorStates({
			[StateEvent]: (next, _revision, deleted) => {
				if (deleted) return; // the daemon never deletes it
				newest = next;
				if (allModes.length) render(next);
			},
		}),
	}).catch((error) => {
		if (!ended) toast(String(error)); // refused
	});
}

start();
