package main

import (
	"context"
	"strings"

	"github.com/codemodify/office-calculator/calcapi"
	widgets "goframework.io/desktop-ui-widgets"
	"goframework.io/desktop-ui/layout"
	"goframework.io/desktop-ui/style"
	"goframework.io/desktop-ui/widget"
)

// panelView is a tab's panel (calcapi.Panel), a form: its sections one
// under the other in a scroll view, each a group box of fields, the rows
// they come to, a table and buttons.
//
// It is built again only when the panel's structure changes (its sections,
// their fields, columns and buttons); otherwise each state updates it in
// place, so a field being typed in keeps its focus, its caret and its text.
type panelView struct {
	view   *view
	scroll *widgets.ScrollView
	body   *widgets.FlexBox

	mode      string // the tab the panel is of
	structure string // what it was built for (signature)
	fields    map[string]*fieldView
	sections  []*sectionView
}

// fieldView is a field of the panel and what the daemon last said of it.
type fieldView struct {
	field calcapi.Field
	text  *widgets.TextField // a number, a text, a date
	combo *widgets.ComboBox  // a select
	error *widgets.Label
	grid  *widgets.Grid
}

// sectionView is a section's parts that change in place.
type sectionView struct {
	section calcapi.Section
	note    *widgets.Label
	rows    *widgets.FlexBox
	table   *widgets.TableView
	remove  *widgets.Button
}

func newPanelView(view *view) *panelView {
	made := &panelView{view: view, fields: map[string]*fieldView{}}
	made.body = widgets.NewColumn().WithGap(12)
	made.scroll = widgets.NewScrollView(made.body)
	made.scroll.SetWantsFocus(false) // the keys stay the keypad's
	made.scroll.SetAccessibleName("Form")
	return made
}

// signature is what the panel's widgets are built of: the sections, their
// fields with their kinds and choices, a table's columns, the buttons. The
// values, the errors, the notes, the rows and a table's rows are not: they
// change in place.
func signature(mode string, panel *calcapi.Panel) string {
	if panel == nil {
		return ""
	}
	var out strings.Builder
	out.WriteString(mode)
	for _, section := range panel.Sections {
		out.WriteString("\x00s" + section.ID + "\x01" + section.Title)
		if section.Note != "" {
			out.WriteString("\x01n")
		}
		for _, field := range section.Fields {
			out.WriteString("\x00f" + field.ID + "\x01" + field.Label + "\x01" + field.Kind + "\x01" + field.Placeholder)
			for _, option := range field.Options {
				out.WriteString("\x01" + option.Value + "\x02" + option.Label)
			}
		}
		if section.Table != nil {
			out.WriteString("\x00t")
			for _, column := range section.Table.Columns {
				out.WriteString("\x01" + column.Title)
			}
			if action := section.Table.RowAction; action != nil {
				out.WriteString("\x01r" + action.ID + "\x02" + action.Label)
			}
		}
		for _, action := range section.Actions {
			out.WriteString("\x00a" + action.ID + "\x01" + action.Label)
		}
	}
	return out.String()
}

// set shows the tab's panel: built again where its structure changed,
// updated in place where it did not. It reports whether it was built.
func (thisRef *panelView) set(mode string, panel *calcapi.Panel) bool {
	structure := signature(mode, panel)
	built := structure != thisRef.structure
	if built {
		thisRef.build(mode, panel)
		thisRef.structure = structure
	}
	if panel != nil {
		for index, section := range panel.Sections {
			thisRef.update(thisRef.sections[index], section)
		}
	}
	return built
}

func (thisRef *panelView) build(mode string, panel *calcapi.Panel) {
	thisRef.mode = mode
	thisRef.body.ClearChildren()
	thisRef.fields = map[string]*fieldView{}
	thisRef.sections = nil
	thisRef.scroll.OffsetY = 0
	if panel == nil {
		return
	}
	for _, section := range panel.Sections {
		made := &sectionView{section: section}
		group := widgets.NewPanel(section.Title)
		made.note = widgets.NewLabel("")
		made.note.Tone, made.note.Wrap = widgets.ToneMuted, true
		if section.Note != "" {
			group.Add(made.note)
		}
		if len(section.Fields) > 0 {
			form := widgets.NewGrid()
			form.ColGap, form.RowGap = 10, 4
			form.Cols = []widgets.Track{widgets.Auto(), widgets.Flex(1)}
			primary := primaryOf(section)
			for index, field := range section.Fields {
				thisRef.fields[field.ID] = thisRef.newField(form, index*2, field, primary)
			}
			// Ctrl+Return in a field commits it and presses the section's
			// primary button at once (as the web UI)
			form.OnKey(func(e widget.KeyEvent) bool {
				if !e.Matches("ctrl+enter") {
					return false
				}
				thisRef.commitFocused()
				if primary != "" {
					thisRef.act(primary, 0)
				}
				return true
			})
			group.Add(form)
		}
		made.rows = widgets.NewColumn().WithGap(2)
		group.Add(made.rows)
		if section.Table != nil {
			group.Add(thisRef.newTable(made, *section.Table))
		}
		if len(section.Actions) > 0 {
			buttons := widgets.NewWrap() // folds where the panel is narrow
			for _, action := range section.Actions {
				button := widgets.NewButton(action.Label, func() { thisRef.act(action.ID, 0) })
				button.Primary = action.Primary
				button.SetFocusOnClick(false)
				buttons.Add(button)
			}
			group.Add(buttons)
		}
		thisRef.sections = append(thisRef.sections, made)
		thisRef.body.Add(group)
	}
	thisRef.body.RequestLayout()
}

// primaryOf is the ID of a section's Primary action; "" for none.
func primaryOf(section calcapi.Section) string {
	for _, action := range section.Actions {
		if action.Primary {
			return action.ID
		}
	}
	return ""
}

// newField places a field in form's rows at and at+1 (its error under it).
// Return commits a text field's value, and a second Return (on a value the
// daemon has) presses the section's primary button.
func (thisRef *panelView) newField(form *widgets.Grid, at int, field calcapi.Field, primary string) *fieldView {
	made := &fieldView{field: field, grid: form}
	caption := widgets.NewLabel(field.Label)
	form.Place(caption, at, 0)
	if field.Kind == calcapi.FieldSelect {
		var items []string
		for _, option := range field.Options {
			items = append(items, option.Label)
		}
		made.combo = widgets.NewComboBox(items, optionIndex(field), nil)
		made.combo.OnInput = func(index int) {
			if index >= 0 && index < len(made.field.Options) {
				thisRef.setField(made.field.ID, made.field.Options[index].Value)
			}
		}
		made.combo.SetAccessibleName(field.Label)
		form.Place(made.combo, at, 1)
	} else {
		made.text = widgets.NewTextField(field.Value, field.Placeholder, nil)
		made.text.SetAccessibleName(field.Label)
		made.text.OnSubmit = func(string) {
			if !thisRef.commit(made) && primary != "" {
				thisRef.act(primary, 0)
			}
		}
		made.text.OnFocusLost = func() { thisRef.commit(made) }
		made.text.OnEscape = func() {
			// back to what the field holds, and to the keypad
			made.text.SetText(made.field.Value)
			thisRef.view.window.RequestFocus(nil)
		}
		form.Place(made.text, at, 1)
	}
	made.error = widgets.NewLabel("")
	made.error.Tone, made.error.Wrap = widgets.ToneDanger, true
	form.Place(made.error, at+1, 1)
	return made
}

func optionIndex(field calcapi.Field) int {
	for index, option := range field.Options {
		if option.Value == field.Value {
			return index
		}
	}
	return -1
}

// newTable is a table with its row's button (a Remove) under it, and the
// Delete key on a row for the same.
func (thisRef *panelView) newTable(made *sectionView, table calcapi.Table) widget.Component {
	var columns []widgets.TableColumn
	for _, column := range table.Columns {
		align := style.AlignStart
		if column.Numeric {
			align = style.AlignEnd
		}
		columns = append(columns, widgets.TableColumn{Title: column.Title, Align: align, MinWidth: 24})
	}
	made.table = widgets.NewTableView(columns, 0, func(row, col int) string {
		cells := made.cells(row)
		if col < 0 || col >= len(cells) {
			return ""
		}
		return cells[col]
	}, nil)
	made.table.CellBold = func(row, _ int) bool { return made.footer(row) }
	made.table.Selectable = func(row int) bool { return !made.footer(row) }
	made.table.SetAccessibleName(made.section.Title)
	if table.CellAction != nil {
		// each cell acts: a bit flipped, by a click or by Return or Space on
		// the cell cursor
		action := *table.CellAction
		made.table.SelectCells = true
		made.table.OnCellActivate = func(row, col int) {
			indexes := made.section.Table.CellIndex
			if row >= 0 && row < len(indexes) && col >= 0 && col < len(indexes[row]) && indexes[row][col] >= 0 {
				thisRef.act(action.ID, indexes[row][col])
			}
		}
		return widgets.NewTip(action.Label, made.table)
	}
	if table.RowAction == nil {
		return made.table
	}
	action := *table.RowAction
	removeRow := func() bool {
		row := made.table.Selected
		if row < 0 || row >= len(made.section.Table.Rows) {
			return false
		}
		thisRef.act(action.ID, row)
		return true
	}
	made.remove = widgets.NewButton(action.Label, func() { removeRow() })
	made.remove.Tip = action.Label + " the selected line (Delete)"
	made.remove.SetFocusOnClick(false)
	made.table.OnSelect = func(int) { made.remove.SetEnabled(made.table.Selected >= 0) }
	made.table.OnKey(func(e widget.KeyEvent) bool { return e.Matches("delete") && removeRow() })
	buttons := widgets.NewRow(widgets.NewStretch(), made.remove)
	return widgets.NewColumn(made.table, buttons).WithGap(6)
}

// cells are row's cells: the table's rows, then its footer.
func (thisRef *sectionView) cells(row int) []string {
	table := thisRef.section.Table
	if table == nil {
		return nil
	}
	if row < len(table.Rows) {
		return table.Rows[row]
	}
	if thisRef.footer(row) {
		return table.Footer
	}
	return nil
}

func (thisRef *sectionView) footer(row int) bool {
	table := thisRef.section.Table
	return table != nil && len(table.Footer) > 0 && row == len(table.Rows)
}

// update shows a section's values, errors, note, rows and table rows on the
// widgets built for it; a field with the focus keeps what is typed in it.
func (thisRef *panelView) update(made *sectionView, section calcapi.Section) {
	made.section = section
	made.note.SetText(section.Note)
	for _, field := range section.Fields {
		shown := thisRef.fields[field.ID]
		if shown == nil {
			continue
		}
		shown.field = field
		switch {
		case shown.combo != nil:
			if index := optionIndex(field); index != shown.combo.Selected && !shown.combo.Opened() {
				shown.combo.Select(index) // not the person's choice: OnInput is not told
			}
		case !shown.text.Focused() && shown.text.Text != field.Value:
			shown.text.SetText(field.Value)
		}
		if shown.error.Text != field.Error || shown.error.Visible() != (field.Error != "") {
			shown.error.SetText(field.Error)
			shown.error.SetVisible(field.Error != "")
			shown.grid.RequestLayout()
		}
	}

	made.rows.ClearChildren()
	for _, row := range section.Rows {
		value := row.Value
		if row.Approximate {
			value = "≈ " + value
		}
		label, shown := widgets.NewLabel(row.Label), widgets.NewLabel(value)
		label.Tone = widgets.ToneMuted
		shown.Align = style.AlignEnd
		label.Bold, shown.Bold = row.Strong, row.Strong
		if row.Strong {
			label.Tone = widgets.ToneNormal
		}
		line := widgets.NewRow(label, widgets.NewStretch(), shown)
		line.WithAlign(layout.AlignCenter)
		made.rows.Add(line)
	}
	made.rows.SetVisible(len(section.Rows) > 0)
	made.rows.RequestLayout()

	if made.table != nil && section.Table != nil {
		count := len(section.Table.Rows)
		if len(section.Table.Footer) > 0 {
			count++
		}
		if made.table.RowCount != count {
			made.table.RowCount = count
			if made.table.Selected >= len(section.Table.Rows) {
				made.table.Selected = len(section.Table.Rows) - 1
			}
			made.table.RequestLayout()
		}
		made.table.Invalidate()
		if made.remove != nil {
			made.remove.SetEnabled(made.table.Selected >= 0 && made.table.Selected < len(section.Table.Rows))
		}
	}
}

// commit tells the daemon a field's text, where it changed, and only while
// its tab is shown; false where there was nothing to tell.
func (thisRef *panelView) commit(field *fieldView) bool {
	text := field.text.Text
	if text == field.field.Value || thisRef.view.state.Mode != thisRef.mode {
		return false
	}
	field.field.Value = text // not again on the focus leaving
	thisRef.setField(field.field.ID, text)
	return true
}

// commitFocused commits the field being typed in: before the tab changes.
func (thisRef *panelView) commitFocused() {
	for _, field := range thisRef.fields {
		if field.text != nil && field.text.Focused() {
			thisRef.commit(field)
		}
	}
}

func (thisRef *panelView) setField(id, value string) {
	thisRef.view.call(func(ctx context.Context) error {
		_, err := thisRef.view.calculator.SetField(ctx, calcapi.FieldValue{ID: id, Value: value})
		return err
	})
}

func (thisRef *panelView) act(id string, index int) {
	thisRef.commitFocused()
	thisRef.view.call(func(ctx context.Context) error {
		_, err := thisRef.view.calculator.Act(ctx, calcapi.ActionInput{ID: id, Index: index})
		return err
	})
}
