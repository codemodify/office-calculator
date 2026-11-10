package main

import (
	"context"
	"strings"

	"github.com/codemodify/office-calculator/calcapi"
	colors "goframework.io/terminal-colors"
	ui "goframework.io/terminal-ui"
	widgets "goframework.io/terminal-ui-widgets"
)

// panel is a tab's form (calcapi.Panel): its sections, each with a title
// and a note, fields (a line of text, or a button opening a menu of a
// select's options), the rows they come to, a table and buttons; scrolled
// when taller than its room. A field is told to the daemon when Enter
// commits it or the focus leaves it, a select when an option is chosen.
//
// The widgets are made again only when the panel's shape changes (other
// sections, fields or buttons); otherwise they are given the new values,
// a field with the focus keeping what is being typed into it.
type panel struct {
	view     *view
	box      *ui.Flex
	scroll   *widgets.ScrollView
	content  *ui.Flex
	shape    string
	sections []*sectionView
	fields   []*fieldView
	primary  string // the action Enter in a field presses after committing it; "" for none
}

// sectionView is a section's widgets.
type sectionView struct {
	title, note *widgets.Label
	rows        *ui.Flex
	table       *widgets.Table
	data        *calcapi.Table
	hint        *widgets.Label
}

// fieldView is a field's widgets: an input, or a select's button.
type fieldView struct {
	panel     *panel
	field     calcapi.Field
	input     *widgets.Input
	choose    *widgets.Button
	problem   *widgets.Label
	committed string // the value last told to the daemon, or given by it
}

func newPanel(view *view) *panel {
	made := &panel{view: view}
	made.content = ui.Column()
	made.content.SetGap(1)
	made.content.AddCommand(ui.Command{Name: "panel.leave", Title: "Keypad", Keys: []string{"escape"}, Handle: func() bool {
		if view.grid == nil {
			return false
		}
		view.display.Focus()
		return true
	}})
	made.content.AddCommand(ui.Command{Name: "panel.primary", Title: "Primary", Keys: []string{"ctrl+enter"}, Hidden: true, Handle: func() bool {
		if made.primary == "" {
			return false
		}
		for _, field := range made.fields {
			if field.input != nil && field.input.Focused() {
				field.commit()
			}
		}
		made.act(made.primary, 0)
		return true
	}})
	made.scroll = widgets.NewScrollView(made.content)
	made.scroll.SetHeight(ui.Fill(1))
	made.box = ui.Column(made.scroll)
	made.box.SetBorder(true, "")
	made.box.SetPadding(ui.Symmetric(0, 1))
	made.box.SetHidden(true)
	return made
}

// widget is what is placed on the screen.
func (thisRef *panel) widget() ui.Widget { return thisRef.box }

// set shows a panel; nil hides it.
func (thisRef *panel) set(given *calcapi.Panel, title string) {
	if given == nil || len(given.Sections) == 0 {
		if !thisRef.box.Hidden() {
			thisRef.box.SetHidden(true)
		}
		if thisRef.shape != "" {
			thisRef.shape = ""
			thisRef.content.Clear()
			thisRef.sections, thisRef.fields = nil, nil
		}
		return
	}
	thisRef.box.SetBorder(true, title)
	if thisRef.box.Hidden() {
		thisRef.box.SetHidden(false)
	}
	if shape := shapeOf(given); shape != thisRef.shape {
		focused := thisRef.focusedField()
		thisRef.shape = shape
		thisRef.make(given)
		for _, field := range thisRef.fields {
			if field.field.ID == focused {
				field.focus()
			}
		}
	}
	thisRef.update(given)
}

// shapeOf is what of a panel its widgets are made from.
func shapeOf(given *calcapi.Panel) string {
	var shape strings.Builder
	for _, section := range given.Sections {
		shape.WriteString("§" + section.ID)
		for _, field := range section.Fields {
			shape.WriteString("|" + field.ID + ":" + field.Kind)
			for _, option := range field.Options {
				shape.WriteString("," + option.Value + "=" + option.Label)
			}
		}
		if table := section.Table; table != nil {
			shape.WriteString("|table")
			for _, column := range table.Columns {
				shape.WriteString("," + column.Title)
			}
			if table.RowAction != nil {
				shape.WriteString("|row:" + table.RowAction.ID + ":" + table.RowAction.Label)
			}
		}
		for _, action := range section.Actions {
			shape.WriteString("|action:" + action.ID + ":" + action.Label)
			if action.Primary {
				shape.WriteString("!")
			}
		}
	}
	return shape.String()
}

// make makes the widgets of a panel's shape.
func (thisRef *panel) make(given *calcapi.Panel) {
	thisRef.content.Clear()
	thisRef.sections, thisRef.fields, thisRef.primary = nil, nil, ""
	for _, section := range given.Sections {
		view := &sectionView{}
		part := ui.Column()
		view.title = widgets.NewLabel("")
		view.title.SetTone(widgets.ToneAccent)
		view.note = widgets.NewLabel("")
		view.note.SetTone(widgets.ToneMuted)
		view.note.SetWrap(true)
		part.Add(view.title, view.note)

		label := 0
		for _, field := range section.Fields {
			label = max(label, ui.NodeOf(thisRef.box).TextWidth(field.Label))
		}
		label = min(label+1, 24)
		for _, field := range section.Fields {
			part.Add(thisRef.makeField(field, label)...)
		}

		view.rows = ui.Column()
		part.Add(view.rows)

		if table := section.Table; table != nil {
			view.data = table
			view.table = thisRef.makeTable(view)
			part.Add(view.table)
			if action := table.RowAction; action != nil {
				view.hint = widgets.NewLabel("Enter or Delete: " + action.Label)
				view.hint.SetTone(widgets.ToneMuted)
				part.Add(view.hint)
			}
		}

		if len(section.Actions) > 0 {
			buttons := ui.Row()
			buttons.SetGap(1)
			buttons.SetWrap(true) // more than fit go on to the next line
			for _, action := range section.Actions {
				id := action.ID
				button := widgets.NewButton(action.Label, func() { thisRef.act(id, 0) })
				button.SetPrimary(action.Primary)
				if action.Primary && thisRef.primary == "" {
					thisRef.primary = id
				}
				buttons.Add(button)
			}
			part.Add(buttons)
		}
		thisRef.sections = append(thisRef.sections, view)
		thisRef.content.Add(part)
	}
}

// makeField makes a field's line, and the line of its problem under it.
func (thisRef *panel) makeField(field calcapi.Field, label int) []ui.Widget {
	view := &fieldView{panel: thisRef, field: field, committed: field.Value}
	thisRef.fields = append(thisRef.fields, view)
	title := widgets.NewLabel(field.Label)
	title.SetWidth(ui.Cells(label))
	title.SetTruncate(widgets.TruncateEnd)
	var control ui.Widget
	if field.Kind == calcapi.FieldSelect {
		view.choose = widgets.NewButton("", view.openChoices)
		control = view.choose
	} else {
		placeholder := field.Placeholder
		if placeholder == "" && field.Kind == calcapi.FieldDate {
			placeholder = "YYYY-MM-DD"
		}
		view.input = widgets.NewInput(placeholder)
		view.input.SetText(field.Value)
		view.input.OnFocusLost(func(string) { view.commit() })
		view.input.SetWidth(ui.Fill(1))
		view.input.OnSubmit(func(string) {
			// Enter commits the field; again, with nothing new to commit, it
			// presses the primary button, as Ctrl+Enter does at once
			if !view.commit() && thisRef.primary != "" {
				thisRef.act(thisRef.primary, 0)
			}
		})
		control = view.input
	}
	line := ui.Row(title, control)
	line.SetGap(1)
	view.problem = widgets.NewLabel("")
	view.problem.SetTone(widgets.ToneDanger)
	view.problem.SetMargin(ui.Edges{Left: label + 1})
	view.problem.SetHidden(true)
	return []ui.Widget{line, view.problem}
}

// makeTable makes a section's table: its rows, and its footer as a last
// row in bold; Enter and Delete run the row's action. A table with a
// CellAction (Programmer's bits) has a cell cursor: a click on a cell runs
// it, and with the keyboard Left and Right choose the cell of the row,
// Enter or Space run it.
func (thisRef *panel) makeTable(view *sectionView) *widgets.Table {
	var columns []widgets.Column
	cells := view.data.CellAction != nil
	for index, column := range view.data.Columns {
		made := widgets.Column{Title: column.Title, Width: ui.Auto()}
		if column.Numeric {
			made.Align = ui.End
		}
		if index == 0 && !column.Numeric && !cells {
			made.Width = ui.Fill(1)
		}
		columns = append(columns, made)
	}
	table := widgets.NewTable(columns, 0, func(row, column int) string {
		cells := view.data.Footer
		if row < len(view.data.Rows) {
			cells = view.data.Rows[row]
		}
		if column < len(cells) {
			return cells[column]
		}
		return ""
	})
	table.SetRowStyle(func(row int, style ui.Style) ui.Style {
		if row >= len(view.data.Rows) {
			style.Attributes |= colors.Bold
		}
		return style
	})
	if cells {
		table.SetSelectCells(true)
		table.OnCellActivate(func(row, column int) {
			data := view.data
			if data.CellAction == nil || row >= len(data.CellIndex) || column >= len(data.CellIndex[row]) {
				return
			}
			if index := data.CellIndex[row][column]; index >= 0 {
				thisRef.act(data.CellAction.ID, index)
			}
		})
		thisRef.view.app.Retitle("table.activateCell", view.data.CellAction.Label)
	} else if action := view.data.RowAction; action != nil {
		id := action.ID
		run := func(row int) {
			if row >= 0 && row < len(view.data.Rows) {
				thisRef.act(id, row)
			}
		}
		table.OnActivate(run)
		table.AddCommand(ui.Command{Name: "panel.rowAction", Title: action.Label, Keys: []string{"delete"}, Run: func() { run(table.Selected()) }})
	}
	return table
}

// update gives the widgets a panel's values.
func (thisRef *panel) update(given *calcapi.Panel) {
	fields := map[string]calcapi.Field{}
	for index, section := range given.Sections {
		if index >= len(thisRef.sections) {
			break
		}
		view := thisRef.sections[index]
		view.title.SetText(section.Title)
		view.title.SetHidden(section.Title == "")
		view.note.SetText(section.Note)
		view.note.SetHidden(section.Note == "")
		for _, field := range section.Fields {
			fields[field.ID] = field
		}
		view.rows.Clear()
		for _, row := range section.Rows {
			view.rows.Add(&rowLine{row: row})
		}
		view.rows.SetHidden(len(section.Rows) == 0)
		if view.table != nil && section.Table != nil {
			view.data = section.Table
			count := len(section.Table.Rows)
			if len(section.Table.Footer) > 0 {
				count++
			}
			view.table.SetCount(count)
			view.table.SetHeight(ui.Cells(min(max(count, 1), 10) + 1))
			view.table.Invalidate()
		}
	}
	for _, view := range thisRef.fields {
		if field, ok := fields[view.field.ID]; ok {
			view.set(field)
		}
	}
}

// focusedField is the ID of the field with the focus; "" for none.
func (thisRef *panel) focusedField() string {
	for _, field := range thisRef.fields {
		if ui.NodeOf(field.control()).HasFocus() {
			return field.field.ID
		}
	}
	return ""
}

// focusFirst gives the first field the focus, and reports whether there
// was one.
func (thisRef *panel) focusFirst() bool {
	if thisRef.box.Hidden() || len(thisRef.fields) == 0 {
		return false
	}
	thisRef.fields[0].focus()
	return true
}

// act runs an action of the panel: a button, or a table row's.
func (thisRef *panel) act(id string, index int) {
	thisRef.view.call(func(ctx context.Context) error {
		_, err := thisRef.view.calculator.Act(ctx, calcapi.ActionInput{ID: id, Index: index})
		return err
	})
}

func (thisRef *fieldView) control() ui.Widget {
	if thisRef.choose != nil {
		return thisRef.choose
	}
	return thisRef.input
}

func (thisRef *fieldView) focus() { ui.NodeOf(thisRef.control()).Focus() }

// set shows the field as the daemon has it; what is being typed into it
// stays while it has the focus.
func (thisRef *fieldView) set(field calcapi.Field) {
	thisRef.field = field
	if thisRef.choose != nil {
		thisRef.committed = field.Value
		title := field.Value
		for _, option := range field.Options {
			if option.Value == field.Value {
				title = option.Label
			}
		}
		if title == "" {
			title = field.Placeholder
		}
		thisRef.choose.SetTitle(title + " ▾")
	} else if !thisRef.input.Focused() && thisRef.input.Text() != field.Value {
		thisRef.input.SetText(field.Value)
		thisRef.committed = field.Value
	} else if !thisRef.input.Focused() {
		thisRef.committed = field.Value
	}
	if thisRef.problem.Text() != field.Error {
		thisRef.problem.SetText(field.Error)
	}
	thisRef.problem.SetHidden(field.Error == "")
}

// commit tells the daemon what the field holds, when it changed, and
// reports whether it did.
func (thisRef *fieldView) commit() bool {
	if thisRef.input == nil {
		return false
	}
	text := strings.TrimSpace(thisRef.input.Text())
	if text == thisRef.committed {
		return false
	}
	thisRef.committed = text
	thisRef.setField(text)
	return true
}

func (thisRef *fieldView) setField(value string) {
	id := thisRef.field.ID
	view := thisRef.panel.view
	view.call(func(ctx context.Context) error {
		_, err := view.calculator.SetField(ctx, calcapi.FieldValue{ID: id, Value: value})
		return err
	})
}

// openChoices opens a select's options under its button.
func (thisRef *fieldView) openChoices() {
	var items []widgets.MenuItem
	for _, option := range thisRef.field.Options {
		value := option.Value
		item := widgets.MenuItem{Title: widgets.EscapeMnemonic(option.Label), Run: func() {
			thisRef.committed = value
			thisRef.setField(value)
			thisRef.choose.Focus()
		}}
		if value == thisRef.field.Value {
			item.Icon = ui.Glyph("✓")
		}
		items = append(items, item)
	}
	widgets.ShowMenu(thisRef.panel.view.app, items, ui.Below(thisRef.choose))
}

// rowLine is a result of a panel: its label at the left, its value at the
// right, dots between; the answer (Strong) in bold, a rounded value after
// ≈.
type rowLine struct {
	ui.Node
	row calcapi.Row
}

func (thisRef *rowLine) Measure(constraints ui.Constraints) ui.Size {
	width := thisRef.TextWidth(thisRef.row.Label) + thisRef.TextWidth(thisRef.row.Value) + 4
	return constraints.Constrain(ui.Size{Width: width, Height: 1})
}

func (thisRef *rowLine) Paint(painter *ui.Painter) {
	theme := painter.Theme()
	width := painter.Size().Width
	label, value := theme.Text, theme.Text
	if thisRef.row.Strong {
		label.Attributes |= colors.Bold
		value = theme.Accent
		value.Attributes |= colors.Bold
	}
	shown := thisRef.row.Value
	if thisRef.row.Approximate {
		shown = "≈" + shown
	}
	end := painter.Text(0, 0, thisRef.row.Label, label)
	room := max(width-end-2, 1)
	if painter.Width(shown) > room {
		shown = painter.Model().TruncateStart(shown, room, "…")
	}
	at := max(width-painter.Width(shown), 0)
	if dots := at - end - 2; dots > 0 {
		painter.Text(end+1, 0, strings.Repeat("·", dots), theme.Muted)
	}
	painter.Text(at, 0, shown, value)
}
