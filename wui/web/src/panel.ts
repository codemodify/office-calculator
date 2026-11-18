// The panel: a tab's form (calcapi.Panel), drawn from what the daemon
// publishes. A state event redraws it in place, keyed by the sections' and
// fields' IDs, so a field being edited keeps its focus and what is typed in
// it; a field is committed (SetField) on Enter, on leaving it and when a
// select is changed.

import type { Action, Field, Panel, Row, Section, Table } from "./calcapi.ts";

// PanelHandlers are what the panel asks of the calculator.
export interface PanelHandlers {
	setField(id: string, value: string): void;
	act(id: string, index?: number): void;
}

// isField says an element is one of the panel's fields (or any field):
// the keypad's keys do not fire while one has the focus. A check box is
// not one: it takes no text, so the keys typed after clicking one still
// reach the keypad, and Space still turns the box. (The top bar's toggles
// are buttons, which keep no focus from a click.)
export function isField(target: EventTarget | null): boolean {
	return (target instanceof HTMLInputElement && target.type !== "checkbox") || target instanceof HTMLSelectElement || target instanceof HTMLTextAreaElement;
}

type Control = HTMLInputElement | HTMLSelectElement;

interface FieldView {
	element: HTMLElement;
	control: Control;
	error: HTMLElement;
	shape: string; // the kind and the options: a change rebuilds the field
	sent: string; // the value last committed or shown
}

interface SectionView {
	element: HTMLElement;
	title: HTMLElement;
	note: HTMLElement;
	fields: HTMLElement;
	rows: HTMLElement;
	table: HTMLElement;
	actions: HTMLElement;
	fieldViews: Map<string, FieldView>;
	actionViews: Map<string, HTMLButtonElement>;
}

// PanelView draws a panel into its container.
export class PanelView {
	private sections = new Map<string, SectionView>();
	private primary: Action | undefined;
	// the row selected in each table with a row action (-1 for none)
	private selected = new WeakMap<HTMLElement, number>();

	constructor(
		private container: HTMLElement,
		private handlers: PanelHandlers,
	) {}

	// render draws panel; null or none empties the container.
	render(panel: Panel | null | undefined): void {
		const sections = panel?.sections ?? [];
		this.container.hidden = sections.length === 0;
		this.primary = undefined;
		const seen = new Set<string>();
		sections.forEach((section, index) => {
			const key = section.id || String(index);
			seen.add(key);
			let view = this.sections.get(key);
			if (!view) {
				view = this.newSection();
				this.sections.set(key, view);
			}
			this.renderSection(view, section);
			place(this.container, view.element, index);
		});
		for (const [key, view] of this.sections) {
			if (!seen.has(key)) {
				view.element.remove();
				this.sections.delete(key);
			}
		}
	}

	// commitActive commits the field that has the focus, before the tab
	// changes under it.
	commitActive(): void {
		const active = document.activeElement;
		if (active instanceof HTMLElement && this.container.contains(active) && isField(active)) active.blur();
	}

	private newSection(): SectionView {
		const element = document.createElement("section");
		element.className = "panel-section";
		const title = document.createElement("h3");
		const note = document.createElement("p");
		note.className = "note";
		const fields = document.createElement("div");
		fields.className = "fields";
		const rows = document.createElement("dl");
		rows.className = "rows";
		const table = document.createElement("div");
		table.className = "table";
		const actions = document.createElement("div");
		actions.className = "actions";
		element.append(title, note, fields, rows, table, actions);
		return { element, title, note, fields, rows, table, actions, fieldViews: new Map(), actionViews: new Map() };
	}

	private renderSection(view: SectionView, section: Section): void {
		view.title.textContent = section.title ?? "";
		view.title.hidden = !section.title;
		view.note.textContent = section.note ?? "";
		view.note.hidden = !section.note;

		// the fields, kept while their shape is the same
		const fields = section.fields ?? [];
		view.fields.hidden = fields.length === 0;
		const seen = new Set<string>();
		fields.forEach((field, index) => {
			seen.add(field.id);
			const shape = field.kind + "|" + JSON.stringify(field.options ?? []);
			let fieldView = view.fieldViews.get(field.id);
			if (fieldView && fieldView.shape !== shape && document.activeElement !== fieldView.control) {
				fieldView.element.remove();
				fieldView = undefined;
			}
			if (!fieldView) {
				fieldView = this.newField(field, shape);
				view.fieldViews.set(field.id, fieldView);
			}
			this.updateField(fieldView, field);
			place(view.fields, fieldView.element, index);
		});
		for (const [id, fieldView] of view.fieldViews) {
			if (!seen.has(id)) {
				fieldView.element.remove();
				view.fieldViews.delete(id);
			}
		}

		renderRows(view.rows, section.rows ?? []);
		this.renderTable(view.table, section.table);

		// the buttons, kept so one keeps the focus
		const actions = section.actions ?? [];
		view.actions.hidden = actions.length === 0;
		const seenActions = new Set<string>();
		actions.forEach((action, index) => {
			seenActions.add(action.id);
			if (action.primary && !this.primary) this.primary = action;
			let button = view.actionViews.get(action.id);
			if (!button) {
				button = document.createElement("button");
				button.type = "button";
				button.addEventListener("click", () => this.handlers.act(action.id));
				view.actionViews.set(action.id, button);
			}
			button.textContent = action.label;
			button.classList.toggle("primary", !!action.primary);
			place(view.actions, button, index);
		});
		for (const [id, button] of view.actionViews) {
			if (!seenActions.has(id)) {
				button.remove();
				view.actionViews.delete(id);
			}
		}
	}

	private newField(field: Field, shape: string): FieldView {
		const element = document.createElement("label");
		element.className = "field";
		const label = document.createElement("span");
		label.className = "label";
		let control: Control;
		if (field.kind === "select") {
			const select = document.createElement("select");
			for (const option of field.options ?? []) {
				const item = document.createElement("option");
				item.value = option.value;
				item.textContent = option.label;
				select.append(item);
			}
			control = select;
			element.classList.add("wide"); // its choices read whole
		} else {
			const input = document.createElement("input");
			if (field.kind === "date") {
				input.type = "date";
			} else {
				// a number may be an expression: 1/3, 2√2
				input.type = "text";
				if (field.kind === "number") {
					input.inputMode = "decimal";
					input.classList.add("number");
				}
				input.autocomplete = "off";
				input.spellcheck = false;
			}
			control = input;
		}
		control.name = field.id;
		const error = document.createElement("span");
		error.className = "field-error";
		element.append(label, control, error);
		const view: FieldView = { element, control, error, shape, sent: field.value };
		// commit sends the value when it changed, and says whether it did
		const commit = () => {
			if (control.value === view.sent) return false;
			view.sent = control.value;
			this.handlers.setField(field.id, control.value);
			return true;
		};
		control.addEventListener("change", commit);
		control.addEventListener("blur", commit);
		control.addEventListener("keydown", (event) => {
			const key = (event as KeyboardEvent).key;
			if (key === "Enter") {
				// Enter sends what was typed; on a value already sent, or with
				// Ctrl, it presses the primary button too (a field at a time
				// would otherwise work it out, onto the tape, at each one)
				event.preventDefault();
				const changed = commit();
				const ctrl = (event as KeyboardEvent).ctrlKey || (event as KeyboardEvent).metaKey;
				if (this.primary && (ctrl || !changed)) this.handlers.act(this.primary.id);
			} else if (key === "Escape") {
				event.preventDefault();
				control.blur();
			}
		});
		return view;
	}

	private updateField(view: FieldView, field: Field): void {
		(view.element.firstChild as HTMLElement).textContent = field.label;
		if (view.control instanceof HTMLInputElement) view.control.placeholder = field.placeholder ?? "";
		// what the person is typing stays as it is
		if (document.activeElement !== view.control) {
			view.control.value = field.value;
			view.sent = field.value;
		}
		view.error.textContent = field.error ?? "";
		view.error.hidden = !field.error;
		view.control.classList.toggle("invalid", !!field.error);
		view.control.setAttribute("aria-invalid", field.error ? "true" : "false");
	}

	private renderTable(container: HTMLElement, table: Table | null | undefined): void {
		container.hidden = !table;
		if (!table) {
			container.replaceChildren();
			return;
		}
		const columns = table.columns ?? [];
		const element = document.createElement("table");
		const head = element.createTHead().insertRow();
		columns.forEach((column) => {
			const cell = document.createElement("th");
			cell.textContent = column.title;
			if (column.numeric) cell.className = "numeric";
			head.append(cell);
		});
		const body = element.createTBody();
		const action = table.rowAction;
		const count = (table.rows ?? []).length;
		let selected = Math.min(this.selected.get(container) ?? -1, count - 1);
		this.selected.set(container, selected);
		(table.rows ?? []).forEach((row, index) => {
			const line = body.insertRow();
			if (action) {
				// a row is selected by a click, as in the window's table
				line.classList.add("selectable");
				line.setAttribute("aria-selected", String(index === selected));
				line.addEventListener("click", () => select(index));
			}
			(row ?? []).forEach((value, column) => {
				const cell = line.insertCell();
				if (columns[column]?.numeric) cell.className = "numeric";
				// a cell with an action is a button: a bit flipped
				const cellAction = table.cellAction;
				const cellIndex = table.cellIndex?.[index]?.[column] ?? -1;
				if (!cellAction || cellIndex < 0) {
					cell.textContent = value;
					return;
				}
				cell.classList.add("cell-action");
				const button = document.createElement("button");
				button.type = "button";
				button.textContent = value;
				button.dataset.cell = String(cellIndex);
				button.classList.toggle("on", value === "1"); // a bit set
				const title = columns[column]?.title;
				button.title = title ? `${cellAction.label}: ${title}` : cellAction.label;
				button.addEventListener("click", () => this.handlers.act(cellAction.id, cellIndex));
				cell.append(button);
			});
		});
		if (table.footer?.length) {
			const foot = element.createTFoot().insertRow();
			table.footer.forEach((value, column) => {
				const cell = foot.insertCell();
				cell.textContent = value;
				if (columns[column]?.numeric) cell.className = "numeric";
			});
		}
		// the cell clicked keeps the focus, for the next key
		const active = document.activeElement;
		const focused = active instanceof HTMLElement && container.contains(active) ? active.dataset.cell : undefined;
		const tableFocused = active === container.querySelector("table");
		if (!action) {
			container.replaceChildren(element);
			if (focused !== undefined) element.querySelector<HTMLElement>(`[data-cell="${focused}"]`)?.focus();
			return;
		}
		// the row's action, as the window's: a button under the table at the
		// right for the selected row, greyed while none is, and Delete on the
		// table; Up and Down move the selection
		const remove = document.createElement("button");
		remove.type = "button";
		remove.className = "row-action";
		remove.textContent = action.label;
		remove.title = `${action.label} the selected line (Delete)`;
		remove.disabled = selected < 0;
		remove.addEventListener("mousedown", (event) => event.preventDefault());
		remove.addEventListener("click", () => {
			if (selected >= 0) this.handlers.act(action.id, selected);
		});
		const select = (index: number): void => {
			selected = index;
			this.selected.set(container, index);
			body.querySelectorAll("tr").forEach((line, at) => line.setAttribute("aria-selected", String(at === index)));
			remove.disabled = index < 0;
			element.focus();
		};
		element.tabIndex = 0;
		element.setAttribute("aria-label", action.label + ": select a line");
		element.addEventListener("keydown", (event) => {
			if (event.key === "Delete" && selected >= 0) this.handlers.act(action.id, selected);
			else if (event.key === "ArrowDown" && count > 0) select(Math.min(selected + 1, count - 1));
			else if (event.key === "ArrowUp" && count > 0) select(Math.max(selected - 1, 0));
			else return;
			event.preventDefault();
			event.stopPropagation(); // not the keypad's Delete (CE)
		});
		const under = document.createElement("div");
		under.className = "row-action-bar";
		under.append(remove);
		container.replaceChildren(element, under);
		if (tableFocused) element.focus();
	}
}

// renderRows draws a section's results as a definition list.
export function renderRows(list: HTMLElement, rows: Row[]): void {
	list.hidden = rows.length === 0;
	list.replaceChildren(
		...rows.flatMap((row) => {
			const term = document.createElement("dt");
			term.textContent = row.label;
			const value = document.createElement("dd");
			value.textContent = (row.approximate ? "≈ " : "") + row.value;
			if (row.strong) {
				term.className = "strong";
				value.className = "strong";
			}
			return [term, value];
		}),
	);
}

// place puts child at index in parent, moving it only when it is not there
// (a move would take the focus from a field in it).
function place(parent: HTMLElement, child: HTMLElement, index: number): void {
	if (parent.children[index] === child) return;
	parent.insertBefore(child, parent.children[index] ?? null);
}
