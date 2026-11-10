package engine

import (
	"encoding/json"
	"errors"
	"math/big"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/codemodify/office-calculator/calcapi"
	timex "goframework.io/xtend-time"
)

// The Date & units tab's calculators, which its first select chooses.
const (
	datesBetween = "between"
	datesAdd     = "add"
	datesTime    = "time"
	datesUnits   = "units"
)

var datesCalculators = []calcapi.Option{
	{Value: datesBetween, Label: "Between dates"},
	{Value: datesAdd, Label: "Add to a date"},
	{Value: datesTime, Label: "Time"},
	{Value: datesUnits, Label: "Units"},
}

// datesFieldDefaults are the tab's fields and their values before they are
// set; a date left empty is today, a number left empty 0.
var datesFieldDefaults = map[string]string{
	"between-from": "", "between-to": "",
	"add-date": "", "add-sign": "add", "add-years": "", "add-months": "", "add-weeks": "", "add-days": "",
	"time-sum": "", "time-start": "", "time-sign": "add", "time-duration": "",
	"units-category": "length", "units-from": "m", "units-to": "ft", "units-value": "1",
}

// datesSigns are the add or subtract selects' options.
var datesSigns = []calcapi.Option{{Value: "add", Label: "add (+)"}, {Value: "subtract", Label: "subtract (−)"}}

// datesDay is a civil day's seconds.
const datesDay = 86400

// datesMaxSpan bounds a number of days, weeks, months or years added, well
// past the years a time.Time date holds (1 to 9999).
const datesMaxSpan = 10_000_000

var errDatesField = errors.New("this tab has no such field")
var errDatesAction = errors.New("this tab has no such action")

// Dates is the Date & units tab, a form: the days between two dates (and
// the working days among them), a date plus or minus years, months, weeks
// and days, sums of durations (7:45 + 8:30) and a time of day plus or minus
// one, and units converted exactly. Dates are civil dates, UTC, with no
// time zones.
type Dates struct {
	core       *Core
	calculator string
	values     map[string]string
}

func newDates(core *Core) Tab {
	return &Dates{core: core, calculator: datesBetween, values: map[string]string{}}
}

// Info is the tab's ID, title, input and (empty) keypad.
func (thisRef *Dates) Info() calcapi.Mode {
	return calcapi.Mode{
		ID: calcapi.ModeDates, Title: "Date & units",
		Summary: "Days and working days between dates, a date plus or minus months and days, time sums, units converted exactly",
		Input:   calcapi.InputForm,
	}
}

// Press: the tab has no keys of its own.
func (thisRef *Dates) Press(string) bool { return false }

// Type: the tab's numbers are typed into its fields.
func (thisRef *Dates) Type(string) bool { return false }

// value is a field's value, its default when it is not set.
func (thisRef *Dates) value(id string) string {
	if value, ok := thisRef.values[id]; ok {
		return value
	}
	return datesFieldDefaults[id]
}

// SetField sets a field; a select's value it does not have is ignored.
func (thisRef *Dates) SetField(id, value string) error {
	value = strings.TrimSpace(value)
	switch id {
	case "calculator":
		for _, option := range datesCalculators {
			if option.Value == value {
				thisRef.calculator = value
			}
		}
		return nil
	case "add-sign", "time-sign":
		if value == "add" || value == "subtract" {
			thisRef.values[id] = value
		}
		return nil
	case "units-category":
		if category := unitCategoryOf(value); category != nil {
			thisRef.values[id] = value
			thisRef.values["units-from"], thisRef.values["units-to"] = category.from, category.to
		}
		return nil
	case "units-from", "units-to":
		if thisRef.category().unit(value) != nil {
			thisRef.values[id] = value
		}
		return nil
	}
	if _, ok := datesFieldDefaults[id]; !ok {
		return errDatesField
	}
	thisRef.values[id] = value
	return nil
}

// Act runs an action: "swap" swaps the units' from and to, "clear" sets
// the calculator shown's fields back to their defaults.
func (thisRef *Dates) Act(id string, _ int) error {
	switch id {
	case "swap":
		category := thisRef.category()
		from, to := thisRef.unitPair(category)
		thisRef.values["units-from"], thisRef.values["units-to"] = to.id, from.id
	case "clear":
		for field := range datesFieldDefaults {
			if strings.HasPrefix(field, thisRef.calculator+"-") && field != "units-category" {
				delete(thisRef.values, field)
			}
		}
		if thisRef.calculator == datesUnits {
			category := thisRef.category()
			thisRef.values["units-from"], thisRef.values["units-to"] = category.from, category.to
		}
	default:
		return errDatesAction
	}
	return nil
}

// datesWork is what the calculator shown comes to.
type datesWork struct {
	section     calcapi.Section
	expression  string
	display     string
	approximate bool
	value       Number
	valueOK     bool
}

func (thisRef *Dates) work() datesWork {
	switch thisRef.calculator {
	case datesAdd:
		return thisRef.add()
	case datesTime:
		return thisRef.time()
	case datesUnits:
		return thisRef.units()
	}
	return thisRef.between()
}

// Fill fills in the panel and the display: the answer of the calculator
// shown.
func (thisRef *Dates) Fill(state *calcapi.State) {
	work := thisRef.work()
	choose := calcapi.Section{ID: "calculator", Fields: []calcapi.Field{{
		ID: "calculator", Label: "Calculator", Kind: calcapi.FieldSelect, Value: thisRef.calculator, Options: datesCalculators,
	}}}
	state.Panel = &calcapi.Panel{Sections: []calcapi.Section{choose, work.section}}
	if work.display != "" {
		state.Display = work.display
		state.Expression = work.expression
		state.Evaluated = true
		state.Approximate = work.approximate
	}
}

// Value is the answer as a number: the days between the dates, the hours
// of the time sum, the converted value; none for a date.
func (thisRef *Dates) Value() (Number, bool, bool) {
	work := thisRef.work()
	return work.value, work.valueOK, work.valueOK
}

// Take puts a value into Units' value where Units is shown, else into the
// days of "Add to a date".
func (thisRef *Dates) Take(value Number) {
	field := "add-days"
	if thisRef.calculator == datesUnits {
		field = "units-value"
	}
	thisRef.values[field] = datesExactText(value)
}

// datesExactText writes a number so that Evaluate reads it back as it is:
// a decimal where it ends, a fraction (1/3) where it does not.
func datesExactText(n Number) string {
	if !n.Exact() {
		return strconv.FormatFloat(n.Float64(), 'g', -1, 64)
	}
	if text, ok := decimalText(n.rat); ok {
		return text
	}
	text := n.rat.Num().String() + "/" + n.rat.Denom().String()
	if n.rat.Sign() < 0 {
		return "(" + text + ")"
	}
	return text
}

// The dates.

// today is the clock's date, as a UTC civil date.
func (thisRef *Dates) today() time.Time {
	now := thisRef.core.now()
	return time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
}

// date reads a date field: YYYY-MM-DD, today when empty; the field to
// show, its error set where the value is not a date.
func (thisRef *Dates) date(id, label string) (time.Time, calcapi.Field, bool) {
	text := thisRef.value(id)
	field := calcapi.Field{ID: id, Label: label, Kind: calcapi.FieldDate, Value: text, Placeholder: "YYYY-MM-DD"}
	if text == "" {
		day := thisRef.today()
		field.Value = day.Format(time.DateOnly)
		return day, field, true
	}
	day, ok := DatesParse(text)
	if !ok {
		field.Error = "a date, YYYY-MM-DD"
	}
	return day, field, ok
}

// DatesParse reads a civil date, YYYY-MM-DD (the month and day may have
// one digit), as UTC midnight.
func DatesParse(text string) (time.Time, bool) {
	parts := strings.Split(strings.TrimSpace(text), "-")
	if len(parts) != 3 || len(parts[0]) != 4 {
		return time.Time{}, false
	}
	var numbers [3]int
	for index, part := range parts {
		n, err := strconv.Atoi(part)
		if err != nil || part == "" || part[0] == '+' || len(part) > 4 {
			return time.Time{}, false
		}
		numbers[index] = n
	}
	year, month, day := numbers[0], numbers[1], numbers[2]
	if year < 1 || month < 1 || month > 12 || day < 1 || day > datesMonthDays(year, time.Month(month)) {
		return time.Time{}, false
	}
	return time.Date(year, time.Month(month), day, 0, 0, 0, 0, time.UTC), true
}

// datesMonthDays is the number of days of a month.
func datesMonthDays(year int, month time.Month) int {
	return time.Date(year, month+1, 0, 0, 0, 0, 0, time.UTC).Day()
}

// datesDays is the number of days from one date to another, negative
// when to is earlier.
func datesDays(from, to time.Time) int64 { return int64(timex.DaysBetween(from, to)) }

// datesInRange says a date is one of years 1 to 9999.
func datesInRange(day time.Time) bool { return day.Year() >= 1 && day.Year() <= 9999 }

// DatesAddMonths is day plus months (negative: minus), its day of the
// month clamped to the month's last: 31 January + 1 month is 28 or 29
// February (goframework's xtend-time).
func DatesAddMonths(day time.Time, months int) time.Time { return timex.AddMonths(day, months) }

// DatesSpan is the time from one date to a later one in whole years,
// months and days, a month being from a day to the same day of the next
// month (or its last day): 2026-01-31 to 2026-02-28 is 1 month.
func DatesSpan(from, to time.Time) (years, months, days int) {
	total := (to.Year()-from.Year())*12 + int(to.Month()) - int(from.Month())
	if DatesAddMonths(from, total).After(to) {
		total--
	}
	days = timex.DaysBetween(DatesAddMonths(from, total), to)
	return total / 12, total % 12, days
}

// datesWorkweek are the workdays.
var datesWorkweek = timex.DaysFrom(time.Monday, time.Friday)

// DatesWorkdays is the number of Mondays to Fridays from one date up to,
// not including, a later one.
func DatesWorkdays(from, to time.Time) int64 {
	days := datesDays(from, to)
	count := days / 7 * 5
	weekday := from.Weekday()
	for rest := days % 7; rest > 0; rest-- {
		if datesWorkweek.Has(weekday) {
			count++
		}
		weekday = (weekday + 1) % 7
	}
	return count
}

func datesPlural(core *Core, n int64, one string) string {
	text := core.Format(Int(n)) + " " + one
	if n != 1 && n != -1 {
		text += "s"
	}
	return text
}

func (thisRef *Dates) between() datesWork {
	core := thisRef.core
	from, fromField, fromOK := thisRef.date("between-from", "From")
	to, toField, toOK := thisRef.date("between-to", "To")
	work := datesWork{section: calcapi.Section{
		ID: datesBetween, Title: "Between dates",
		Note:    "Workdays are Monday to Friday, from the first date up to, not including, the second.",
		Fields:  []calcapi.Field{fromField, toField},
		Actions: []calcapi.Action{{ID: "clear", Label: "Clear"}},
	}}
	if !fromOK || !toOK {
		return work
	}
	sign, start, end := int64(1), from, to
	if to.Before(from) {
		sign, start, end = -1, to, from
	}
	days := datesDays(start, end)
	years, months, rest := DatesSpan(start, end)
	minus := ""
	if sign < 0 {
		minus = "−"
	}
	var parts []string
	if years != 0 {
		parts = append(parts, datesPlural(core, int64(years), "year"))
	}
	if months != 0 {
		parts = append(parts, datesPlural(core, int64(months), "month"))
	}
	if rest != 0 || len(parts) == 0 {
		parts = append(parts, datesPlural(core, int64(rest), "day"))
	}
	weeks := datesPlural(core, sign*(days/7), "week")
	if days%7 != 0 {
		weeks += ", " + datesPlural(core, days%7, "day")
	}
	total := Int(sign * days)
	work.section.Rows = []calcapi.Row{
		{Label: "Difference", Value: minus + strings.Join(parts, ", ")},
		{Label: "Total days", Value: core.Format(total), Strong: true},
		{Label: "Weeks", Value: weeks},
		{Label: "Workdays", Value: core.Format(Int(sign * DatesWorkdays(start, end)))},
		{Label: "Hours", Value: core.Format(Int(sign * days * 24))},
		{Label: "Weekdays", Value: from.Weekday().String() + " to " + to.Weekday().String()},
	}
	work.expression = from.Format(time.DateOnly) + " → " + to.Format(time.DateOnly) + ", days"
	work.display, work.value, work.valueOK = core.Format(total), total, true
	return work
}

// whole reads a field of a whole number (an expression), 0 when empty.
func (thisRef *Dates) whole(id, label string) (int64, calcapi.Field, bool) {
	text := thisRef.value(id)
	field := calcapi.Field{ID: id, Label: label, Kind: calcapi.FieldNumber, Value: text, Placeholder: "0"}
	if text == "" {
		return 0, field, true
	}
	value, err := Evaluate(text, Options{})
	if err != nil {
		field.Error = err.Error()
		return 0, field, false
	}
	n, ok := whole(value)
	if !ok {
		field.Error = "a whole number"
		return 0, field, false
	}
	if !n.IsInt64() || n.Int64() > datesMaxSpan || n.Int64() < -datesMaxSpan {
		field.Error = ErrOverflow.Error()
		return 0, field, false
	}
	return n.Int64(), field, true
}

func (thisRef *Dates) add() datesWork {
	day, dateField, valid := thisRef.date("add-date", "Date")
	work := datesWork{section: calcapi.Section{
		ID: datesAdd, Title: "Add to a date",
		Note:    "Months and years keep the day of the month, or the month's last day: 31 Jan + 1 month is 28 Feb.",
		Fields:  []calcapi.Field{dateField, {ID: "add-sign", Label: "Operation", Kind: calcapi.FieldSelect, Value: thisRef.value("add-sign"), Options: datesSigns}},
		Actions: []calcapi.Action{{ID: "clear", Label: "Clear"}},
	}}
	var spans [4]int64
	for index, part := range []struct{ id, label string }{
		{"add-years", "Years"}, {"add-months", "Months"}, {"add-weeks", "Weeks"}, {"add-days", "Days"},
	} {
		n, field, ok := thisRef.whole(part.id, part.label)
		work.section.Fields = append(work.section.Fields, field)
		spans[index], valid = n, valid && ok
	}
	if !valid {
		return work
	}
	sign, mark := int64(1), " + "
	if thisRef.value("add-sign") == "subtract" {
		sign, mark = -1, " − "
	}
	result := DatesAddMonths(day, int(sign*(spans[0]*12+spans[1])))
	result = result.AddDate(0, 0, int(sign*(spans[2]*7+spans[3])))
	if !datesInRange(result) {
		work.section.Rows = []calcapi.Row{{Label: "Date", Value: "out of range: years 1 to 9999"}}
		return work
	}
	year, week := result.ISOWeek()
	shown := result.Format(time.DateOnly)
	work.section.Rows = []calcapi.Row{
		{Label: "Date", Value: shown + ", " + result.Weekday().String(), Strong: true},
		{Label: "Day of the year", Value: itoa(result.YearDay())},
		{Label: "ISO week", Value: strconv.Itoa(year) + "-W" + datesTwo(week)},
		{Label: "Days from the date", Value: thisRef.core.Format(Int(datesDays(day, result)))},
	}
	var parts []string
	for index, unit := range []string{"y", "m", "w", "d"} {
		if spans[index] != 0 {
			parts = append(parts, strconv.FormatInt(spans[index], 10)+unit)
		}
	}
	if len(parts) == 0 {
		parts = []string{"0d"}
	}
	work.expression = day.Format(time.DateOnly) + mark + strings.Join(parts, " ")
	work.display = shown
	return work
}

func datesTwo(n int) string {
	if n < 10 {
		return "0" + itoa(n)
	}
	return itoa(n)
}

// The times.

var errDatesDuration = errors.New("a duration: 7:45, 1:30:15, 1.5 (hours), 90m, 1h30m")

// DatesDuration reads a sum of durations, in seconds: terms added or taken
// away, each h:mm, h:mm:ss, a number of hours (1.5), or numbers with units
// d h m s (1h30m, 90s, 2d); exact.
func DatesDuration(text string) (Number, error) {
	text = strings.ReplaceAll(strings.TrimSpace(text), "−", "-")
	if text == "" {
		return Number{}, errDatesDuration
	}
	total := Int(0)
	sign := 1
	start := 0
	flush := func(end int) error {
		term, err := datesTerm(strings.TrimSpace(text[start:end]))
		if err != nil {
			return err
		}
		if sign < 0 {
			term = Neg(term)
		}
		total, err = Add(total, term)
		return err
	}
	first := true
	for index := 0; index <= len(text); index++ {
		if index < len(text) && text[index] != '+' && text[index] != '-' {
			continue
		}
		if first && strings.TrimSpace(text[:index]) == "" && index < len(text) {
			// a sign before the first term
			if text[index] == '-' {
				sign = -1
			}
			start, first = index+1, false
			continue
		}
		first = false
		if err := flush(index); err != nil {
			return Number{}, err
		}
		if index < len(text) {
			sign = 1
			if text[index] == '-' {
				sign = -1
			}
			start = index + 1
		}
	}
	return total, nil
}

// datesUnitSeconds are a duration's units.
var datesUnitSeconds = map[string]int64{"d": 86400, "h": 3600, "m": 60, "min": 60, "s": 1, "sec": 1}

// datesTerm reads a term of a duration, in seconds.
func datesTerm(text string) (Number, error) {
	if text == "" {
		return Number{}, errDatesDuration
	}
	if strings.Contains(text, ":") {
		parts := strings.Split(text, ":")
		if len(parts) > 3 {
			return Number{}, errDatesDuration
		}
		total := Int(0)
		for index, part := range parts {
			n, ok := ParseNumber(strings.TrimSpace(part))
			if !ok || n.Sign() < 0 || index > 0 && (strings.TrimSpace(part) == "" || n.Rat().Cmp(big.NewRat(60, 1)) >= 0) {
				return Number{}, errDatesDuration
			}
			if index < len(parts)-1 && !n.Rat().IsInt() {
				return Number{}, errDatesDuration // only the last part has decimals
			}
			scaled, _ := Mul(n, Int([]int64{3600, 60, 1}[index]))
			total, _ = Add(total, scaled)
		}
		return total, nil
	}
	if n, ok := ParseNumber(text); ok {
		return Mul(n, Int(3600)) // a plain number is hours
	}
	total := Int(0)
	rest := strings.ReplaceAll(text, " ", "")
	for rest != "" {
		end := 0
		for end < len(rest) && (rest[end] >= '0' && rest[end] <= '9' || rest[end] == '.') {
			end++
		}
		letters := end
		for letters < len(rest) && unicode.IsLetter(rune(rest[letters])) {
			letters++
		}
		n, ok := ParseNumber(rest[:end])
		seconds, known := datesUnitSeconds[strings.ToLower(rest[end:letters])]
		if !ok || !known {
			return Number{}, errDatesDuration
		}
		scaled, _ := Mul(n, Int(seconds))
		total, _ = Add(total, scaled)
		rest = rest[letters:]
	}
	return total, nil
}

// DatesClock writes seconds as h:mm:ss, − before a negative one, the
// seconds' decimals where they have any.
func DatesClock(seconds Number) string {
	if !seconds.Exact() {
		seconds = Round(seconds, 3, calcapi.RoundHalfUp)
	}
	sign := ""
	r := new(big.Rat).Set(seconds.rat)
	if r.Sign() < 0 {
		sign = "−"
		r.Neg(r)
	}
	whole := new(big.Int).Quo(r.Num(), r.Denom())
	fraction := new(big.Rat).Sub(r, new(big.Rat).SetInt(whole))
	minutes, secs := new(big.Int).QuoRem(whole, big.NewInt(60), new(big.Int))
	hours, mins := new(big.Int).QuoRem(minutes, big.NewInt(60), new(big.Int))
	text := sign + group(hours.String()) + ":" + datesTwo(int(mins.Int64())) + ":" + datesTwo(int(secs.Int64()))
	if fraction.Sign() != 0 {
		decimals := Format(Number{rat: fraction}, calcapi.Auto, false)
		text += strings.TrimPrefix(decimals, "0")
	}
	return text
}

// datesTimeOfDay reads a time of day, hh:mm or hh:mm:ss, in seconds.
func datesTimeOfDay(text string) (Number, bool) {
	if !strings.Contains(text, ":") {
		return Number{}, false
	}
	seconds, err := datesTerm(text)
	if err != nil || seconds.Rat().Cmp(big.NewRat(datesDay, 1)) >= 0 {
		return Number{}, false
	}
	return seconds, true
}

func (thisRef *Dates) time() datesWork {
	core := thisRef.core
	work := datesWork{section: calcapi.Section{
		ID: datesTime, Title: "Time",
		Note:    "Durations: 7:45 + 8:30 − 0:15, 1:30:15, 1.5 (hours), 90m, 1h30m.",
		Actions: []calcapi.Action{{ID: "clear", Label: "Clear"}},
	}}
	sumField := calcapi.Field{ID: "time-sum", Label: "Durations", Kind: calcapi.FieldText, Value: thisRef.value("time-sum"), Placeholder: "7:45 + 8:30"}
	startField := calcapi.Field{ID: "time-start", Label: "Time of day", Kind: calcapi.FieldText, Value: thisRef.value("time-start"), Placeholder: "09:00"}
	signField := calcapi.Field{ID: "time-sign", Label: "Operation", Kind: calcapi.FieldSelect, Value: thisRef.value("time-sign"), Options: datesSigns}
	durationField := calcapi.Field{ID: "time-duration", Label: "Duration", Kind: calcapi.FieldText, Value: thisRef.value("time-duration"), Placeholder: "8:30"}

	if sumField.Value != "" {
		if seconds, err := DatesDuration(sumField.Value); err != nil {
			sumField.Error = err.Error()
		} else {
			hours, _ := Div(seconds, Int(3600))
			minutes, _ := Div(seconds, Int(60))
			work.section.Rows = append(work.section.Rows,
				calcapi.Row{Label: "Total", Value: DatesClock(seconds), Strong: true},
				calcapi.Row{Label: "Hours", Value: core.Format(hours), Approximate: core.Rounded(hours)},
				calcapi.Row{Label: "Minutes", Value: core.Format(minutes), Approximate: core.Rounded(minutes)},
				calcapi.Row{Label: "Seconds", Value: core.Format(seconds), Approximate: core.Rounded(seconds)})
			work.expression, work.display = sumField.Value+" =", DatesClock(seconds)
			work.value, work.valueOK, work.approximate = hours, true, false
		}
	}

	if startField.Value != "" || durationField.Value != "" {
		start, startOK := datesTimeOfDay(startField.Value)
		if !startOK {
			startField.Error = "a time of day, 09:00 or 09:00:30"
		}
		duration, err := Int(0), error(nil)
		if durationField.Value != "" {
			if duration, err = DatesDuration(durationField.Value); err != nil {
				durationField.Error = err.Error()
			}
		}
		if startOK && err == nil {
			mark, durationShown := " + ", DatesClock(duration)
			if signField.Value == "subtract" {
				duration, mark = Neg(duration), " − "
			}
			end, _ := Add(start, duration)
			days := Integral("floor", unitOver(end, Int(datesDay)))
			back, _ := Mul(days, Int(datesDay))
			clock, _ := Sub(end, back)
			shown := DatesClock(clock)
			if shown[1] == ':' {
				shown = "0" + shown
			}
			row := calcapi.Row{Label: "Time of day", Value: shown, Strong: work.display == ""}
			if !days.IsZero() {
				day := "day"
				if n := days.Rat().Num(); n.CmpAbs(big.NewInt(1)) != 0 {
					day = "days"
				}
				prefix := "+"
				if days.Sign() < 0 {
					prefix = ""
				}
				row.Value += " (" + Shown(prefix+days.Rat().Num().String()) + " " + day + ")"
			}
			work.section.Rows = append(work.section.Rows, row)
			if work.display == "" {
				work.expression = startField.Value + mark + durationShown + " ="
				work.display = row.Value
			}
		}
	}
	work.section.Fields = []calcapi.Field{sumField, startField, signField, durationField}
	return work
}

// The units.

// category is the units' category chosen.
func (thisRef *Dates) category() *unitCategory {
	if category := unitCategoryOf(thisRef.value("units-category")); category != nil {
		return category
	}
	return &unitCategories[0]
}

// unitPair is the units chosen to convert from and to, the category's own
// where those chosen are not its.
func (thisRef *Dates) unitPair(category *unitCategory) (*unit, *unit) {
	from, to := category.unit(thisRef.value("units-from")), category.unit(thisRef.value("units-to"))
	if from == nil {
		from = category.unit(category.from)
	}
	if to == nil {
		to = category.unit(category.to)
	}
	return from, to
}

func (thisRef *Dates) units() (work datesWork) {
	core := thisRef.core
	category := thisRef.category()
	from, to := thisRef.unitPair(category)
	categories := make([]calcapi.Option, 0, len(unitCategories))
	for _, each := range unitCategories {
		categories = append(categories, calcapi.Option{Value: each.id, Label: each.label})
	}
	units := make([]calcapi.Option, 0, len(category.units))
	for _, each := range category.units {
		units = append(units, calcapi.Option{Value: each.id, Label: each.label})
	}
	valueField := calcapi.Field{ID: "units-value", Label: "Value", Kind: calcapi.FieldNumber, Value: thisRef.value("units-value"), Placeholder: "0"}
	work = datesWork{section: calcapi.Section{
		ID: datesUnits, Title: "Units", Note: "The value may be an expression: 5 + 1/2, 3 × 12.",
		Actions: []calcapi.Action{{ID: "swap", Label: "Swap", Primary: true}, {ID: "clear", Label: "Clear"}},
	}}
	defer func() {
		work.section.Fields = append([]calcapi.Field{
			{ID: "units-category", Label: "Category", Kind: calcapi.FieldSelect, Value: category.id, Options: categories},
			{ID: "units-from", Label: "From", Kind: calcapi.FieldSelect, Value: from.id, Options: units},
			{ID: "units-to", Label: "To", Kind: calcapi.FieldSelect, Value: to.id, Options: units},
		}, valueField)
	}()
	text := valueField.Value
	if text == "" {
		text = "0"
	}
	value, err := Evaluate(text, Options{Degrees: core.settings.Degrees})
	if err != nil {
		valueField.Error = err.Error()
		return work
	}
	base, err := from.toBase(value)
	var out Number
	if err == nil {
		out, err = to.fromBase(base)
	}
	if err != nil {
		valueField.Error = err.Error()
		return work
	}
	work.section.Rows = []calcapi.Row{{
		Label: core.Format(value) + " " + from.symbol, Value: core.Format(out) + " " + to.symbol,
		Strong: true, Approximate: core.Rounded(out),
	}}
	table := &calcapi.Table{Columns: []calcapi.Column{{Title: "Unit"}, {Title: "Value", Numeric: true}}}
	for index := range category.units {
		each := &category.units[index]
		if each.id == from.id {
			continue
		}
		shown := "—"
		if converted, err := each.fromBase(base); err == nil {
			shown = core.Format(converted)
			if core.Rounded(converted) {
				shown = "≈ " + shown
			}
		}
		table.Rows = append(table.Rows, []string{each.label, shown})
	}
	work.section.Table = table
	work.expression = core.Format(value) + " " + from.symbol + " in " + to.symbol
	work.display, work.approximate = core.Format(out), core.Rounded(out)
	work.value, work.valueOK = out, true
	return work
}

// datesSaved is what the tab keeps between runs: the calculator shown and
// the fields set.
type datesSaved struct {
	Calculator string            `json:"calculator"`
	Values     map[string]string `json:"values,omitempty"`
}

func (thisRef *Dates) Save() json.RawMessage {
	data, _ := json.Marshal(datesSaved{Calculator: thisRef.calculator, Values: thisRef.values})
	return data
}

func (thisRef *Dates) Restore(data json.RawMessage) {
	var saved datesSaved
	if len(data) == 0 || json.Unmarshal(data, &saved) != nil {
		return
	}
	for _, option := range datesCalculators {
		if option.Value == saved.Calculator {
			thisRef.calculator = saved.Calculator
		}
	}
	thisRef.values = map[string]string{}
	for id, value := range saved.Values {
		if _, ok := datesFieldDefaults[id]; ok {
			thisRef.values[id] = value
		}
	}
}
