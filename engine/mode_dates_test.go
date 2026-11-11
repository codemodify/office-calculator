package engine

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/codemodify/office-calculator/calcapi"
	timex "goframework.io/xtend-time"
)

// newDatesTest is the tab with the clock at 2026-11-03 (a Tuesday).
func newDatesTest() (*Dates, *Core) {
	core := newCore()
	core.now = func() time.Time { return time.Date(2026, 11, 3, 15, 4, 5, 0, time.Local) }
	return newDates(core).(*Dates), core
}

func datesFill(tab *Dates) calcapi.State {
	state := calcapi.State{Display: "0"}
	tab.Fill(&state)
	return state
}

// datesRow is a row's value of the panel's second section, by label.
func datesRow(t *testing.T, state calcapi.State, label string) calcapi.Row {
	t.Helper()
	for _, row := range state.Panel.Sections[1].Rows {
		if row.Label == label {
			return row
		}
	}
	t.Fatalf("no row %q in %+v", label, state.Panel.Sections[1].Rows)
	return calcapi.Row{}
}

func datesField(t *testing.T, state calcapi.State, id string) calcapi.Field {
	t.Helper()
	for _, section := range state.Panel.Sections {
		for _, field := range section.Fields {
			if field.ID == id {
				return field
			}
		}
	}
	t.Fatalf("no field %q", id)
	return calcapi.Field{}
}

func datesSet(t *testing.T, tab *Dates, pairs ...string) {
	t.Helper()
	for index := 0; index < len(pairs); index += 2 {
		if err := tab.SetField(pairs[index], pairs[index+1]); err != nil {
			t.Fatalf("SetField %s: %v", pairs[index], err)
		}
	}
}

func mustDate(t *testing.T, text string) time.Time {
	t.Helper()
	day, ok := DatesParse(text)
	if !ok {
		t.Fatalf("not a date: %s", text)
	}
	return day
}

func TestDatesInfo(t *testing.T) {
	tab, _ := newDatesTest()
	info := tab.Info()
	if info.ID != calcapi.ModeDates || info.Title != "Date & units" || info.Input != calcapi.InputForm || len(info.Keypad.Rows) != 0 {
		t.Errorf("info %+v", info)
	}
	if tab.Press(calcapi.KeyAdd) || tab.Type("12") {
		t.Error("the tab takes no keys")
	}
	if tab.SetField("nothing", "1") == nil || tab.Act("nothing", 0) == nil {
		t.Error("an unknown field or action is an error")
	}
}

func TestDatesParse(t *testing.T) {
	// time.Parse("2006-1-2") reads them (R17)
	for _, text := range []string{"2024-02-29", "2026-1-5", " 2026-11-03 ", "9999-12-31", "0001-01-01", "2026-01-5"} {
		if _, ok := DatesParse(text); !ok {
			t.Errorf("%q: not read", text)
		}
	}
	for _, text := range []string{"", "2023-02-29", "2026-13-01", "2026-00-10", "26-01-01", "2026/01/01", "2026-01-+1", "0000-01-01", "x", "2026-001-05", "2026-1-0005", "20260-01-01", "2026-1-5x", "2026-02-30"} {
		if _, ok := DatesParse(text); ok {
			t.Errorf("%q: read", text)
		}
	}
}

func TestDatesAddMonths(t *testing.T) {
	cases := []struct {
		from   string
		months int
		want   string
	}{
		{"2026-01-31", 1, "2026-02-28"},
		{"2024-01-31", 1, "2024-02-29"},
		{"2026-03-31", -1, "2026-02-28"},
		{"2026-01-15", 12, "2027-01-15"},
		{"2026-01-15", -13, "2024-12-15"},
		{"2024-02-29", 12, "2025-02-28"},
		{"2026-11-30", 3, "2027-02-28"},
	}
	for _, c := range cases {
		if got := DatesAddMonths(mustDate(t, c.from), c.months).Format(time.DateOnly); got != c.want {
			t.Errorf("%s + %d months = %s, want %s", c.from, c.months, got, c.want)
		}
	}
}

// workdays is the Workdays row's count, as between() asks xtend-time for it.
func workdays(from, to time.Time) int64 {
	return int64(timex.Workdays(timex.DateOf(from), timex.DateOf(to), datesWorkweek))
}

// trim drops a decimal part's trailing zeros, and its point when nothing is
// left of it.
func trim(text string) string {
	if !strings.Contains(text, ".") {
		return text
	}
	return strings.TrimSuffix(strings.TrimRight(text, "0"), ".")
}

func TestDatesSpanAndWorkdays(t *testing.T) {
	cases := []struct {
		from, to          string
		years, months, ds int
		workdays          int64
	}{
		{"2026-01-01", "2026-11-03", 0, 10, 2, 218},
		{"2026-01-31", "2026-02-28", 0, 1, 0, 20},
		{"2026-01-31", "2026-03-01", 0, 1, 1, 20},
		{"2000-02-29", "2026-11-03", 26, 8, 5, 6960},
		{"2026-11-02", "2026-11-09", 0, 0, 7, 5}, // Monday to Monday
		{"2026-11-07", "2026-11-09", 0, 0, 2, 0}, // Saturday to Monday
		{"2026-11-06", "2026-11-07", 0, 0, 1, 1}, // Friday to Saturday
		{"2026-11-03", "2026-11-03", 0, 0, 0, 0},
	}
	for _, c := range cases {
		from, to := mustDate(t, c.from), mustDate(t, c.to)
		span := timex.PeriodBetween(from, to)
		if span.Years != c.years || span.Months != c.months || span.Days != c.ds {
			t.Errorf("%s to %s: %+v, want %d %d %d", c.from, c.to, span, c.years, c.months, c.ds)
		}
		if got := workdays(from, to); got != c.workdays {
			t.Errorf("%s to %s: %d workdays, want %d", c.from, c.to, got, c.workdays)
		}
	}
	// workdays against counting day by day
	from := mustDate(t, "2025-12-17")
	for n := 0; n < 40; n++ {
		to := from.AddDate(0, 0, n)
		var want int64
		for day := from; day.Before(to); day = day.AddDate(0, 0, 1) {
			if day.Weekday() != time.Saturday && day.Weekday() != time.Sunday {
				want++
			}
		}
		if got := workdays(from, to); got != want {
			t.Errorf("%d days: %d workdays, want %d", n, got, want)
		}
	}
}

func TestDatesBetween(t *testing.T) {
	tab, _ := newDatesTest()
	state := datesFill(tab)
	if len(state.Panel.Sections) != 2 || state.Panel.Sections[0].Fields[0].ID != "calculator" || state.Panel.Sections[1].ID != datesBetween {
		t.Fatalf("panel %+v", state.Panel)
	}
	if from := datesField(t, state, "between-from"); from.Value != "2026-11-03" || from.Kind != calcapi.FieldDate {
		t.Errorf("from defaults to today: %+v", from)
	}
	if state.Display != "0" || !state.Evaluated {
		t.Errorf("today to today: %q", state.Display)
	}
	datesSet(t, tab, "between-from", "2026-01-01")
	state = datesFill(tab)
	if state.Display != "306" || state.Expression != "2026-01-01 → 2026-11-03, days" {
		t.Errorf("display %q expression %q", state.Display, state.Expression)
	}
	for label, want := range map[string]string{
		"Difference": "10 months, 2 days", "Total days": "306", "Weeks": "43 weeks, 5 days",
		"Workdays": "218", "Hours": "7,344", "Weekdays": "Thursday to Tuesday",
	} {
		if got := datesRow(t, state, label).Value; got != want {
			t.Errorf("%s: %q, want %q", label, got, want)
		}
	}
	if !datesRow(t, state, "Total days").Strong {
		t.Error("total days is the answer")
	}
	value, finished, ok := tab.Value()
	if !ok || !finished || core0(value) != "306" {
		t.Errorf("value %v %v %v", value, finished, ok)
	}

	// backwards
	datesSet(t, tab, "between-from", "2027-11-04", "between-to", "2026-11-03")
	state = datesFill(tab)
	if state.Display != "−366" || datesRow(t, state, "Difference").Value != "−1 year, 1 day" || datesRow(t, state, "Weeks").Value != "−52 weeks, 2 days" {
		t.Errorf("backwards: %q %+v", state.Display, state.Panel.Sections[1].Rows)
	}

	// a date that is not one
	datesSet(t, tab, "between-to", "2026-02-30")
	state = datesFill(tab)
	if datesField(t, state, "between-to").Error == "" || len(state.Panel.Sections[1].Rows) != 0 || state.Display != "0" {
		t.Errorf("bad date: %+v", state.Panel.Sections[1])
	}
	if _, _, ok := tab.Value(); ok {
		t.Error("no value for a bad date")
	}

	// clear: today to today again
	if err := tab.Act("clear", 0); err != nil {
		t.Fatal(err)
	}
	if state = datesFill(tab); state.Display != "0" {
		t.Errorf("cleared: %q", state.Display)
	}
}

func core0(n Number) string { return Format(n, calcapi.Auto, false) }

func TestDatesAdd(t *testing.T) {
	tab, _ := newDatesTest()
	datesSet(t, tab, "calculator", datesAdd)
	state := datesFill(tab)
	if state.Panel.Sections[1].ID != datesAdd || state.Display != "2026-11-03" {
		t.Fatalf("add: %q %+v", state.Display, state.Panel.Sections[1])
	}
	cases := []struct {
		date, sign, years, months, weeks, days string
		want, weekday                          string
	}{
		{"2026-01-31", "add", "", "1", "", "", "2026-02-28", "Saturday"},
		{"2024-01-31", "add", "", "1", "", "", "2024-02-29", "Thursday"},
		{"2026-11-03", "add", "", "", "", "30", "2026-12-03", "Thursday"},
		{"2026-11-03", "add", "1", "2", "3", "4", "2028-01-28", "Friday"},
		{"2026-03-31", "subtract", "", "1", "", "", "2026-02-28", "Saturday"},
		{"2026-01-01", "subtract", "", "", "1", "1", "2025-12-24", "Wednesday"},
		{"2026-11-03", "add", "", "", "", "10 × 3", "2026-12-03", "Thursday"},
	}
	for _, c := range cases {
		datesSet(t, tab, "add-date", c.date, "add-sign", c.sign, "add-years", c.years, "add-months", c.months, "add-weeks", c.weeks, "add-days", c.days)
		state = datesFill(tab)
		if state.Display != c.want {
			t.Errorf("%+v: %q", c, state.Display)
			continue
		}
		if got := datesRow(t, state, "Date").Value; got != c.want+", "+c.weekday {
			t.Errorf("%+v: row %q", c, got)
		}
	}
	datesSet(t, tab, "add-date", "2026-11-03", "add-sign", "add", "add-years", "", "add-months", "", "add-weeks", "", "add-days", "30")
	state = datesFill(tab)
	if state.Expression != "2026-11-03 + 30d" || datesRow(t, state, "Day of the year").Value != "337" ||
		datesRow(t, state, "ISO week").Value != "2026-W49" || datesRow(t, state, "Days from the date").Value != "30" {
		t.Errorf("rows %q %+v", state.Expression, state.Panel.Sections[1].Rows)
	}
	if _, _, ok := tab.Value(); ok {
		t.Error("a date is not a number to carry")
	}
	// errors
	datesSet(t, tab, "add-days", "1.5")
	if state = datesFill(tab); datesField(t, state, "add-days").Error != "a whole number" {
		t.Error("1.5 days")
	}
	datesSet(t, tab, "add-days", "", "add-years", "9000")
	if state = datesFill(tab); !strings.Contains(datesRow(t, state, "Date").Value, "out of range") {
		t.Error("year 11026")
	}
	datesSet(t, tab, "add-years", "1e100")
	if state = datesFill(tab); datesField(t, state, "add-years").Error == "" {
		t.Error("1e100 years")
	}
	// a sign that is not one is ignored
	datesSet(t, tab, "add-sign", "times")
	if datesField(t, datesFill(tab), "add-sign").Value != "add" {
		t.Error("sign")
	}
	// Take puts the number into the days
	datesSet(t, tab, "add-years", "")
	tab.Take(Int(7))
	if state = datesFill(tab); state.Display != "2026-11-10" {
		t.Errorf("take: %q", state.Display)
	}
}

func TestDatesDuration(t *testing.T) {
	cases := []struct{ text, clock, hours string }{
		{"7:45 + 8:30 + 6:15", "22:30:00", "22.5"},
		{"1:30 + 2:45:10", "4:15:10", "4.252777777778"},
		{"7:45", "7:45:00", "7.75"},
		{"1.5", "1:30:00", "1.5"},
		{"90m", "1:30:00", "1.5"},
		{"1h30m + 30s", "1:30:30", "1.508333333333"},
		{"2d", "48:00:00", "48"},
		{"8:00 − 0:15", "7:45:00", "7.75"},
		{"1:00 - 2:30", "−1:30:00", "-1.5"},
		{"-1:00 + 3:00", "2:00:00", "2"},
		{"0:00:01.5", "0:00:01.5", "0.000416666667"},
	}
	for _, c := range cases {
		seconds, err := DatesDuration(c.text)
		if err != nil {
			t.Errorf("%q: %v", c.text, err)
			continue
		}
		if got := DatesClock(seconds); got != c.clock {
			t.Errorf("%q: %s, want %s", c.text, got, c.clock)
		}
		hours, _ := Div(seconds, Int(3600))
		if got := core0(hours); got != c.hours {
			t.Errorf("%q: %s h, want %s", c.text, got, c.hours)
		}
	}
	for _, text := range []string{"", "1:60", "1:2:3:4", "abc", "1x", "1:+", "1.5:30", "+", "1 +"} {
		if _, err := DatesDuration(text); err == nil {
			t.Errorf("%q: read", text)
		}
	}
	// exact: 7:45 is 31/4 hours
	seconds, _ := DatesDuration("7:45")
	hours, _ := Div(seconds, Int(3600))
	if hours.Rat().String() != "31/4" {
		t.Errorf("7:45 = %s h", hours.Rat())
	}
}

func TestDatesTime(t *testing.T) {
	tab, _ := newDatesTest()
	datesSet(t, tab, "calculator", datesTime, "time-sum", "7:45 + 8:30 + 6:15")
	state := datesFill(tab)
	if state.Display != "22:30:00" || state.Expression != "7:45 + 8:30 + 6:15 =" {
		t.Errorf("sum: %q %q", state.Display, state.Expression)
	}
	if datesRow(t, state, "Hours").Value != "22.5" || datesRow(t, state, "Minutes").Value != "1,350" || datesRow(t, state, "Seconds").Value != "81,000" {
		t.Errorf("rows %+v", state.Panel.Sections[1].Rows)
	}
	if value, finished, ok := tab.Value(); !ok || !finished || core0(value) != "22.5" {
		t.Errorf("value %v", value)
	}
	row := datesRow(t, state, "Hours")
	if row.Approximate {
		t.Error("22.5 is exact")
	}
	datesSet(t, tab, "time-sum", "1:30 + 2:45:10")
	if row = datesRow(t, datesFill(tab), "Hours"); !row.Approximate {
		t.Error("4.2527… is rounded")
	}

	// a time of day plus a duration
	datesSet(t, tab, "time-sum", "", "time-start", "22:30", "time-duration", "2:45")
	state = datesFill(tab)
	if state.Display != "01:15:00 (+1 day)" || state.Expression != "22:30 + 2:45:00 =" {
		t.Errorf("time of day: %q %q", state.Display, state.Expression)
	}
	datesSet(t, tab, "time-start", "09:00", "time-sign", "subtract", "time-duration", "1:30")
	if state = datesFill(tab); state.Display != "07:30:00" || state.Expression != "09:00 − 1:30:00 =" {
		t.Errorf("minus: %q %q", state.Display, state.Expression)
	}
	datesSet(t, tab, "time-duration", "50h")
	if state = datesFill(tab); state.Display != "07:00:00 (−2 days)" {
		t.Errorf("days back: %q", state.Display)
	}
	if _, _, ok := tab.Value(); ok {
		t.Error("a time of day is not carried")
	}
	// both: the sum is the answer, the time of day a row
	datesSet(t, tab, "time-sum", "1:00")
	if state = datesFill(tab); state.Display != "1:00:00" || datesRow(t, state, "Time of day").Value != "07:00:00 (−2 days)" {
		t.Errorf("both: %q", state.Display)
	}
	// errors
	datesSet(t, tab, "time-sum", "1:75", "time-start", "25:00")
	state = datesFill(tab)
	if datesField(t, state, "time-sum").Error == "" || datesField(t, state, "time-start").Error == "" || state.Display != "0" {
		t.Errorf("errors: %+v", state.Panel.Sections[1].Fields)
	}
	if err := tab.Act("clear", 0); err != nil {
		t.Fatal(err)
	}
	if state = datesFill(tab); len(state.Panel.Sections[1].Rows) != 0 || datesField(t, state, "time-sign").Value != "add" {
		t.Errorf("cleared: %+v", state.Panel.Sections[1])
	}
}

func TestConvertUnit(t *testing.T) {
	cases := []struct {
		category, from, to, value, want string
		exact                           bool
	}{
		{"length", "in", "cm", "1", "2.54", true},
		{"length", "mi", "km", "1", "1.609344", true},
		{"length", "ft", "in", "1", "12", true},
		{"length", "nmi", "m", "1", "1852", true},
		{"area", "acre", "m2", "1", "4046.8564224", true},
		{"area", "ha", "acre", "1", "2.471053814672", false},
		{"volume", "galus", "l", "1", "3.785411784", true},
		{"volume", "galus", "in3", "1", "231", true},
		{"volume", "galuk", "ptuk", "1", "8", true},
		{"volume", "cupus", "flozus", "1", "8", true},
		{"mass", "lb", "kg", "1", "0.45359237", true},
		{"mass", "st", "lb", "1", "14", true},
		{"mass", "lb", "oz", "1", "16", true},
		{"temperature", "c", "f", "100", "212", true},
		{"temperature", "f", "c", "-40", "-40", true},
		{"temperature", "c", "k", "0", "273.15", true},
		{"temperature", "f", "r", "32", "491.67", true},
		{"temperature", "k", "f", "0", "-459.67", true},
		{"speed", "kmh", "ms", "36", "10", true},
		{"speed", "mph", "kmh", "1", "1.609344", true},
		{"speed", "kn", "kmh", "1", "1.852", true},
		{"time", "h", "min", "1.5", "90", true},
		{"time", "wk", "d", "1", "7", true},
		{"time", "yr", "d", "1", "365.2425", true},
		{"data", "gib", "mib", "1", "1024", true},
		{"data", "gb", "mb", "1", "1000", true},
		{"data", "byte", "bit", "1", "8", true},
		{"data", "tb", "gib", "1", "931.322574615479", false}, // 10^12 / 2^30 ends, past 12 places
		{"energy", "kwh", "mj", "1", "3.6", true},
		{"energy", "kcal", "kj", "1", "4.184", true},
		{"energy", "btu", "j", "1", "1055.05585262", true},
		{"energy", "ftlbf", "j", "1", "1.3558179483314004", true},
		{"pressure", "atm", "pa", "1", "101325", true},
		{"pressure", "atm", "torr", "1", "760", true},
		{"pressure", "psi", "pa", "1", "6894.757293168361", false},
		{"pressure", "bar", "mbar", "1", "1000", true},
		{"power", "hp", "w", "1", "745.69987158227022", true},
		{"power", "ps", "w", "1", "735.49875", true},
		{"angle", "turn", "deg", "1", "360", true},
		{"angle", "grad", "deg", "100", "90", true},
		{"angle", "deg", "arcsec", "1", "3600", true},
		{"angle", "rad", "deg", "1", "57.295779513082", false},
		{"fuel", "l100km", "kml", "5", "20", true},
		{"fuel", "kml", "l100km", "20", "5", true},
		{"fuel", "mpgus", "l100km", "30", "7.840486111111", false},
		{"fuel", "mpguk", "mpgus", "1", "0.832674184629", false},
	}
	for _, c := range cases {
		value, _ := ParseNumber(c.value)
		got, ok, err := ConvertUnit(c.category, c.from, c.to, value)
		if !ok || err != nil {
			t.Errorf("%+v: %v %v", c, ok, err)
			continue
		}
		places := calcapi.Auto
		if c.exact {
			places = 20
		}
		shown := Format(got, places, false)
		if c.exact {
			shown = trim(shown)
			if !got.Exact() || !terminates(got.Rat()) {
				t.Errorf("%+v: not exact", c)
			}
		}
		if shown != c.want {
			t.Errorf("%s %s → %s: %s, want %s", c.value, c.from, c.to, shown, c.want)
		}
	}
	// round trips stay exact
	for _, category := range unitCategories {
		for _, from := range category.units {
			for _, to := range category.units {
				value := unitRat("37/3")
				there, _, err := ConvertUnit(category.id, from.id, to.id, value)
				if err != nil {
					t.Fatalf("%s %s→%s: %v", category.id, from.id, to.id, err)
				}
				back, _, _ := ConvertUnit(category.id, to.id, from.id, there)
				if from.factor.Exact() && to.factor.Exact() && back.Rat().Cmp(value.Rat()) != 0 {
					t.Errorf("%s %s→%s→%s: %s", category.id, from.id, to.id, from.id, back.Rat())
				}
			}
		}
		if category.unit(category.from) == nil || category.unit(category.to) == nil {
			t.Errorf("%s: its defaults are not its units", category.id)
		}
	}
	if _, ok, _ := ConvertUnit("length", "m", "kg", Int(1)); ok {
		t.Error("m to kg")
	}
	if _, ok, _ := ConvertUnit("colour", "m", "m", Int(1)); ok {
		t.Error("colour")
	}
	if _, _, err := ConvertUnit("fuel", "mpgus", "l100km", Int(0)); err != ErrDivisionByZero {
		t.Errorf("0 mpg: %v", err)
	}
}

func TestDatesUnits(t *testing.T) {
	tab, _ := newDatesTest()
	datesSet(t, tab, "calculator", datesUnits)
	state := datesFill(tab)
	section := state.Panel.Sections[1]
	if section.ID != datesUnits || len(section.Fields) != 4 {
		t.Fatalf("units: %+v", section)
	}
	if state.Display != "3.280839895013" || !state.Approximate || state.Expression != "1 m in ft" {
		t.Errorf("1 m in ft: %q %v %q", state.Display, state.Approximate, state.Expression)
	}
	if row := section.Rows[0]; row.Value != "3.280839895013 ft" || !row.Strong || !row.Approximate {
		t.Errorf("row %+v", row)
	}
	if len(section.Table.Rows) != len(unitCategoryOf("length").units)-1 {
		t.Errorf("every other unit: %d rows", len(section.Table.Rows))
	}
	for _, row := range section.Table.Rows {
		if row[0] == "metre (m)" {
			t.Error("the unit converted from is not in the table")
		}
		if row[0] == "centimetre (cm)" && row[1] != "100" {
			t.Errorf("cm: %q", row[1])
		}
		if row[0] == "inch (in)" && !strings.HasPrefix(row[1], "≈ ") {
			t.Errorf("in: %q", row[1])
		}
	}
	// an expression
	datesSet(t, tab, "units-from", "ft", "units-to", "in", "units-value", "5 + 1/2")
	if state = datesFill(tab); state.Display != "66" || state.Approximate {
		t.Errorf("5½ ft: %q", state.Display)
	}
	if value, finished, ok := tab.Value(); !ok || !finished || core0(value) != "66" {
		t.Errorf("value %v", value)
	}
	// swap
	if err := tab.Act("swap", 0); err != nil {
		t.Fatal(err)
	}
	if state = datesFill(tab); state.Display != "0.458333333333" || datesField(t, state, "units-from").Value != "in" {
		t.Errorf("swapped: %q", state.Display)
	}
	// a category: its own units
	datesSet(t, tab, "units-category", "temperature", "units-value", "100")
	if state = datesFill(tab); state.Display != "212" || datesField(t, state, "units-to").Value != "f" {
		t.Errorf("temperature: %q", state.Display)
	}
	datesSet(t, tab, "units-from", "m") // not a temperature: ignored
	if datesField(t, datesFill(tab), "units-from").Value != "c" {
		t.Error("m is not a temperature")
	}
	datesSet(t, tab, "units-category", "nothing")
	if datesField(t, datesFill(tab), "units-category").Value != "temperature" {
		t.Error("an unknown category")
	}
	// errors
	datesSet(t, tab, "units-value", "1 +* 2")
	if state = datesFill(tab); datesField(t, state, "units-value").Error == "" || len(state.Panel.Sections[1].Rows) != 0 {
		t.Error("a bad value")
	}
	datesSet(t, tab, "units-category", "fuel", "units-from", "mpgus", "units-value", "0")
	if state = datesFill(tab); datesField(t, state, "units-value").Error != ErrDivisionByZero.Error() {
		t.Error("0 mpg")
	}
	// Take: into the value, exactly
	tab.Take(unitRat("1/3"))
	datesSet(t, tab, "units-category", "length", "units-from", "ft", "units-to", "in")
	if state = datesFill(tab); state.Display != "4" || datesField(t, state, "units-value").Value != "1/3" {
		t.Errorf("take 1/3: %q", state.Display)
	}
	tab.Take(unitRat("-1/3"))
	if state = datesFill(tab); state.Display != "−4" {
		t.Errorf("take −1/3: %q", state.Display)
	}
	tab.Take(unitRat("2.25"))
	if datesField(t, datesFill(tab), "units-value").Value != "2.25" {
		t.Error("take 2.25")
	}
	tab.Take(Float(0.1))
	if datesField(t, datesFill(tab), "units-value").Value != "0.1" {
		t.Error("take a float")
	}
	// clear: the category's own pair, value 1
	if err := tab.Act("clear", 0); err != nil {
		t.Fatal(err)
	}
	if state = datesFill(tab); datesField(t, state, "units-from").Value != "m" || state.Display != "3.280839895013" {
		t.Errorf("cleared: %q", state.Display)
	}
}

func TestDatesSaveRestore(t *testing.T) {
	tab, core := newDatesTest()
	datesSet(t, tab, "calculator", datesUnits, "units-category", "mass", "units-from", "lb", "units-to", "kg", "units-value", "2",
		"between-from", "2026-01-01", "time-sum", "7:45")
	data := tab.Save()
	other := newDates(core).(*Dates)
	other.Restore(data)
	if a, b := datesFill(tab), datesFill(other); a.Display != "0.90718474" || a.Display != b.Display || other.calculator != datesUnits {
		t.Errorf("restored: %q %q", a.Display, b.Display)
	}
	datesSet(t, other, "calculator", datesBetween)
	if state := datesFill(other); state.Display != "306" {
		t.Errorf("between restored: %q", state.Display)
	}
	// garbage and nothing leave it as it is
	for _, junk := range []json.RawMessage{nil, json.RawMessage(`{`), json.RawMessage(`[1]`)} {
		fresh := newDates(core).(*Dates)
		fresh.Restore(junk)
		if fresh.calculator != datesBetween || datesFill(fresh).Display != "0" {
			t.Errorf("junk %s", junk)
		}
	}
	fresh := newDates(core).(*Dates)
	fresh.Restore(json.RawMessage(`{"calculator":"nope","values":{"nope":"1","units-category":"colour","add-days":"3"}}`))
	if fresh.calculator != datesBetween || fresh.values["nope"] != "" || fresh.values["add-days"] != "3" {
		t.Errorf("partial: %+v", fresh)
	}
	datesSet(t, fresh, "calculator", datesUnits)
	if datesFill(fresh).Display != "3.280839895013" {
		t.Error("an unknown category is the first")
	}
}

func TestDatesInCalculator(t *testing.T) {
	c := newAdvanced()
	if !c.SetMode(calcapi.ModeDates) {
		t.Fatal("no Date & units tab")
	}
	if err := c.SetField("calculator", datesUnits); err != nil {
		t.Fatal(err)
	}
	if err := c.SetField("units-value", "2"); err != nil {
		t.Fatal(err)
	}
	if err := c.Act("swap", 0); err != nil {
		t.Fatal(err)
	}
	state := c.State()
	if state.Mode != calcapi.ModeDates || state.Display != "0.6096" || state.Panel == nil {
		t.Errorf("state %q", state.Display)
	}
	// carried to Simple
	c.SetMode(calcapi.ModeSimple)
	if state = c.State(); state.Display != "0.6096" {
		t.Errorf("carried: %q", state.Display)
	}
	saved := c.Save()
	again := newAdvanced()
	again.Restore(saved)
	again.SetMode(calcapi.ModeDates)
	if state = again.State(); state.Display != "0.6096" {
		t.Errorf("saved: %q", state.Display)
	}
}
