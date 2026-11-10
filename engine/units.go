package engine

import (
	"math"
	"math/big"
)

// unit is a unit of measure of a category: how a value in it is the
// category's base unit. A linear unit is base = value × factor + offset
// (the offset is temperature's); a reciprocal one is base = factor ÷ value
// (fuel economy: miles per gallon against litres per 100 km).
type unit struct {
	id         string
	label      string // in the pickers: "foot (ft)"
	symbol     string // after a number: "ft"
	factor     Number
	offset     Number
	reciprocal bool
}

// unitCategory is a kind of quantity, its units, and the pair a converter
// opens with.
type unitCategory struct {
	id, label string
	units     []unit
	from, to  string
}

// unitRat is an exact factor written as big.Rat reads it ("254/10000",
// "0.45359237", "1e-9"); the table's, so a typo panics at start.
func unitRat(text string) Number {
	r, ok := new(big.Rat).SetString(text)
	if !ok {
		panic("units: bad factor " + text)
	}
	return Number{rat: r}
}

// unitTimes is the product of factors, exact where they are.
func unitTimes(factors ...Number) Number {
	out := Int(1)
	for _, factor := range factors {
		out, _ = Mul(out, factor)
	}
	return out
}

// unitOver is a ÷ b, for the table.
func unitOver(a, b Number) Number {
	out, _ := Div(a, b)
	return out
}

func linear(id, label, symbol string, factor Number) unit {
	return unit{id: id, label: label, symbol: symbol, factor: factor, offset: Int(0)}
}

// The definitions the others are made of, exact by international
// agreement: the inch (1959), the pound (1959), the standard gravity
// (1901), the US gallon (231 in³), the imperial gallon (1985), the IT
// British thermal unit, the conventional millimetre of mercury.
var (
	unitInch                 = unitRat("254/10000")                                                       // m
	unitFoot                 = unitRat("3048/10000")                                                      // m
	unitYard                 = unitRat("9144/10000")                                                      // m
	unitMile                 = unitRat("1609344/1000")                                                    // m
	unitPound                = unitRat("45359237/100000000")                                              // kg
	unitGravity              = unitRat("9.80665")                                                         // m/s²
	unitGallonUS             = unitRat("3.785411784")                                                     // L
	unitGallonUK             = unitRat("4.54609")                                                         // L
	unitBTU                  = unitRat("1055.05585262")                                                   // J
	unitMmHg                 = unitRat("133.322387415")                                                   // Pa
	unitFootPound            = unitTimes(unitFoot, unitPound, unitGravity)                                // J: a foot-pound-force
	unitPoundForceSquareInch = unitOver(unitTimes(unitPound, unitGravity), unitTimes(unitInch, unitInch)) // Pa
)

// unitCategories are the converter's categories, in the picker's order.
var unitCategories = []unitCategory{
	{id: "length", label: "Length", from: "m", to: "ft", units: []unit{
		linear("nm", "nanometre (nm)", "nm", unitRat("1e-9")),
		linear("um", "micrometre (µm)", "µm", unitRat("1e-6")),
		linear("mm", "millimetre (mm)", "mm", unitRat("1/1000")),
		linear("cm", "centimetre (cm)", "cm", unitRat("1/100")),
		linear("m", "metre (m)", "m", Int(1)),
		linear("km", "kilometre (km)", "km", Int(1000)),
		linear("mil", "thou (mil)", "mil", unitOver(unitInch, Int(1000))),
		linear("in", "inch (in)", "in", unitInch),
		linear("ft", "foot (ft)", "ft", unitFoot),
		linear("yd", "yard (yd)", "yd", unitYard),
		linear("mi", "mile (mi)", "mi", unitMile),
		linear("nmi", "nautical mile (nmi)", "nmi", Int(1852)),
	}},
	{id: "area", label: "Area", from: "m2", to: "ft2", units: []unit{
		linear("mm2", "square millimetre (mm²)", "mm²", unitRat("1e-6")),
		linear("cm2", "square centimetre (cm²)", "cm²", unitRat("1e-4")),
		linear("m2", "square metre (m²)", "m²", Int(1)),
		linear("ha", "hectare (ha)", "ha", Int(10000)),
		linear("km2", "square kilometre (km²)", "km²", Int(1000000)),
		linear("in2", "square inch (in²)", "in²", unitTimes(unitInch, unitInch)),
		linear("ft2", "square foot (ft²)", "ft²", unitTimes(unitFoot, unitFoot)),
		linear("yd2", "square yard (yd²)", "yd²", unitTimes(unitYard, unitYard)),
		linear("acre", "acre (ac)", "ac", unitTimes(Int(43560), unitFoot, unitFoot)),
		linear("mi2", "square mile (mi²)", "mi²", unitTimes(unitMile, unitMile)),
	}},
	{id: "volume", label: "Volume", from: "l", to: "galus", units: []unit{
		linear("ml", "millilitre (mL)", "mL", unitRat("1/1000")),
		linear("cm3", "cubic centimetre (cm³)", "cm³", unitRat("1/1000")),
		linear("l", "litre (L)", "L", Int(1)),
		linear("m3", "cubic metre (m³)", "m³", Int(1000)),
		linear("in3", "cubic inch (in³)", "in³", unitTimes(unitInch, unitInch, unitInch, Int(1000))),
		linear("ft3", "cubic foot (ft³)", "ft³", unitTimes(unitFoot, unitFoot, unitFoot, Int(1000))),
		linear("tspus", "teaspoon, US (tsp)", "tsp", unitOver(unitGallonUS, Int(768))),
		linear("tbspus", "tablespoon, US (tbsp)", "tbsp", unitOver(unitGallonUS, Int(256))),
		linear("flozus", "fluid ounce, US (fl oz)", "fl oz (US)", unitOver(unitGallonUS, Int(128))),
		linear("cupus", "cup, US", "cup (US)", unitOver(unitGallonUS, Int(16))),
		linear("ptus", "pint, US (pt)", "pt (US)", unitOver(unitGallonUS, Int(8))),
		linear("qtus", "quart, US (qt)", "qt (US)", unitOver(unitGallonUS, Int(4))),
		linear("galus", "gallon, US (gal)", "gal (US)", unitGallonUS),
		linear("flozuk", "fluid ounce, UK (fl oz)", "fl oz (UK)", unitOver(unitGallonUK, Int(160))),
		linear("ptuk", "pint, UK (pt)", "pt (UK)", unitOver(unitGallonUK, Int(8))),
		linear("galuk", "gallon, UK (gal)", "gal (UK)", unitGallonUK),
	}},
	{id: "mass", label: "Mass", from: "kg", to: "lb", units: []unit{
		linear("mg", "milligram (mg)", "mg", unitRat("1e-6")),
		linear("ct", "carat (ct)", "ct", unitRat("0.0002")),
		linear("g", "gram (g)", "g", unitRat("1/1000")),
		linear("kg", "kilogram (kg)", "kg", Int(1)),
		linear("t", "tonne (t)", "t", Int(1000)),
		linear("gr", "grain (gr)", "gr", unitOver(unitPound, Int(7000))),
		linear("oz", "ounce (oz)", "oz", unitOver(unitPound, Int(16))),
		linear("ozt", "troy ounce (oz t)", "oz t", unitRat("0.0311034768")),
		linear("lb", "pound (lb)", "lb", unitPound),
		linear("st", "stone (st)", "st", unitTimes(Int(14), unitPound)),
		linear("tonus", "short ton, US", "ton (US)", unitTimes(Int(2000), unitPound)),
		linear("tonuk", "long ton, UK", "ton (UK)", unitTimes(Int(2240), unitPound)),
	}},
	{id: "temperature", label: "Temperature", from: "c", to: "f", units: []unit{
		{id: "c", label: "Celsius (°C)", symbol: "°C", factor: Int(1), offset: unitRat("273.15")},
		{id: "f", label: "Fahrenheit (°F)", symbol: "°F", factor: unitRat("5/9"), offset: unitRat("45967/180")},
		{id: "k", label: "kelvin (K)", symbol: "K", factor: Int(1), offset: Int(0)},
		{id: "r", label: "Rankine (°R)", symbol: "°R", factor: unitRat("5/9"), offset: Int(0)},
	}},
	{id: "speed", label: "Speed", from: "kmh", to: "mph", units: []unit{
		linear("ms", "metre per second (m/s)", "m/s", Int(1)),
		linear("kmh", "kilometre per hour (km/h)", "km/h", unitRat("1000/3600")),
		linear("fts", "foot per second (ft/s)", "ft/s", unitFoot),
		linear("mph", "mile per hour (mph)", "mph", unitOver(unitMile, Int(3600))),
		linear("kn", "knot (kn)", "kn", unitRat("1852/3600")),
	}},
	{id: "time", label: "Time", from: "h", to: "min", units: []unit{
		linear("ns", "nanosecond (ns)", "ns", unitRat("1e-9")),
		linear("us", "microsecond (µs)", "µs", unitRat("1e-6")),
		linear("ms", "millisecond (ms)", "ms", unitRat("1/1000")),
		linear("s", "second (s)", "s", Int(1)),
		linear("min", "minute (min)", "min", Int(60)),
		linear("h", "hour (h)", "h", Int(3600)),
		linear("d", "day (d)", "d", Int(86400)),
		linear("wk", "week (wk)", "wk", Int(604800)),
		linear("mo", "month, average (mo)", "mo", Int(2629746)),   // a twelfth of a Gregorian year
		linear("yr", "year, Gregorian (yr)", "yr", Int(31556952)), // 365.2425 days
	}},
	{id: "data", label: "Data", from: "gb", to: "gib", units: []unit{
		linear("bit", "bit (b)", "bit", Int(1)),
		linear("kbit", "kilobit (kbit)", "kbit", unitRat("1e3")),
		linear("mbit", "megabit (Mbit)", "Mbit", unitRat("1e6")),
		linear("gbit", "gigabit (Gbit)", "Gbit", unitRat("1e9")),
		linear("byte", "byte (B)", "B", Int(8)),
		linear("kb", "kilobyte (kB)", "kB", unitRat("8e3")),
		linear("mb", "megabyte (MB)", "MB", unitRat("8e6")),
		linear("gb", "gigabyte (GB)", "GB", unitRat("8e9")),
		linear("tb", "terabyte (TB)", "TB", unitRat("8e12")),
		linear("pb", "petabyte (PB)", "PB", unitRat("8e15")),
		linear("kib", "kibibyte (KiB)", "KiB", Int(8<<10)),
		linear("mib", "mebibyte (MiB)", "MiB", Int(8<<20)),
		linear("gib", "gibibyte (GiB)", "GiB", Int(8<<30)),
		linear("tib", "tebibyte (TiB)", "TiB", Int(8<<40)),
		linear("pib", "pebibyte (PiB)", "PiB", Int(8<<50)),
	}},
	{id: "energy", label: "Energy", from: "kcal", to: "kj", units: []unit{
		linear("ev", "electronvolt (eV)", "eV", unitRat("1.602176634e-19")),
		linear("j", "joule (J)", "J", Int(1)),
		linear("kj", "kilojoule (kJ)", "kJ", Int(1000)),
		linear("mj", "megajoule (MJ)", "MJ", Int(1000000)),
		linear("cal", "calorie (cal)", "cal", unitRat("4.184")),
		linear("kcal", "kilocalorie (kcal)", "kcal", Int(4184)),
		linear("wh", "watt-hour (Wh)", "Wh", Int(3600)),
		linear("kwh", "kilowatt-hour (kWh)", "kWh", Int(3600000)),
		linear("ftlbf", "foot-pound (ft·lbf)", "ft·lbf", unitFootPound),
		linear("btu", "British thermal unit (BTU)", "BTU", unitBTU),
	}},
	{id: "pressure", label: "Pressure", from: "bar", to: "psi", units: []unit{
		linear("pa", "pascal (Pa)", "Pa", Int(1)),
		linear("hpa", "hectopascal (hPa)", "hPa", Int(100)),
		linear("kpa", "kilopascal (kPa)", "kPa", Int(1000)),
		linear("mpa", "megapascal (MPa)", "MPa", Int(1000000)),
		linear("mbar", "millibar (mbar)", "mbar", Int(100)),
		linear("bar", "bar", "bar", Int(100000)),
		linear("atm", "atmosphere (atm)", "atm", Int(101325)),
		linear("torr", "torr (Torr)", "Torr", unitRat("101325/760")),
		linear("mmhg", "millimetre of mercury (mmHg)", "mmHg", unitMmHg),
		linear("inhg", "inch of mercury (inHg)", "inHg", unitTimes(unitRat("25.4"), unitMmHg)),
		linear("psi", "pound per square inch (psi)", "psi", unitPoundForceSquareInch),
	}},
	{id: "power", label: "Power", from: "kw", to: "hp", units: []unit{
		linear("w", "watt (W)", "W", Int(1)),
		linear("kw", "kilowatt (kW)", "kW", Int(1000)),
		linear("mw", "megawatt (MW)", "MW", Int(1000000)),
		linear("btuh", "BTU per hour (BTU/h)", "BTU/h", unitOver(unitBTU, Int(3600))),
		linear("ftlbfs", "foot-pound per second (ft·lbf/s)", "ft·lbf/s", unitFootPound),
		linear("ps", "metric horsepower (PS)", "PS", unitTimes(Int(75), unitGravity)),
		linear("hp", "horsepower (hp)", "hp", unitTimes(Int(550), unitFootPound)),
	}},
	{id: "angle", label: "Angle", from: "deg", to: "rad", units: []unit{
		linear("deg", "degree (°)", "°", Int(1)),
		linear("arcmin", "minute of arc (′)", "′", unitRat("1/60")),
		linear("arcsec", "second of arc (″)", "″", unitRat("1/3600")),
		linear("rad", "radian (rad)", "rad", Float(180/math.Pi)), // not a rational: rounded
		linear("grad", "gradian (gon)", "gon", unitRat("9/10")),
		linear("turn", "turn", "turn", Int(360)),
	}},
	{id: "fuel", label: "Fuel economy", from: "l100km", to: "mpgus", units: []unit{
		linear("l100km", "litres per 100 km (L/100 km)", "L/100 km", Int(1)),
		{id: "kml", label: "kilometres per litre (km/L)", symbol: "km/L", factor: Int(100), offset: Int(0), reciprocal: true},
		{id: "mpgus", label: "miles per gallon, US (mpg)", symbol: "mpg (US)", factor: unitOver(unitTimes(Int(100), unitGallonUS), unitRat("1.609344")), offset: Int(0), reciprocal: true},
		{id: "mpguk", label: "miles per gallon, UK (mpg)", symbol: "mpg (UK)", factor: unitOver(unitTimes(Int(100), unitGallonUK), unitRat("1.609344")), offset: Int(0), reciprocal: true},
	}},
}

// unitCategoryOf is the category id, nil when there is none.
func unitCategoryOf(id string) *unitCategory {
	for index := range unitCategories {
		if unitCategories[index].id == id {
			return &unitCategories[index]
		}
	}
	return nil
}

// unit is the category's unit id, nil when it has none.
func (thisRef *unitCategory) unit(id string) *unit {
	for index := range thisRef.units {
		if thisRef.units[index].id == id {
			return &thisRef.units[index]
		}
	}
	return nil
}

// toBase is value, in the unit, in the category's base unit.
func (thisRef *unit) toBase(value Number) (Number, error) {
	if thisRef.reciprocal {
		return Div(thisRef.factor, value)
	}
	scaled, err := Mul(value, thisRef.factor)
	if err != nil {
		return Number{}, err
	}
	return Add(scaled, thisRef.offset)
}

// fromBase is a value in the category's base unit in the unit.
func (thisRef *unit) fromBase(base Number) (Number, error) {
	if thisRef.reciprocal {
		return Div(thisRef.factor, base)
	}
	shifted, err := Sub(base, thisRef.offset)
	if err != nil {
		return Number{}, err
	}
	return Div(shifted, thisRef.factor)
}

// ConvertUnit converts value from one unit to another of a category
// (unitCategories' ids: "length", "m", "ft"); false for a category or a
// unit there is not.
func ConvertUnit(category, from, to string, value Number) (Number, bool, error) {
	kind := unitCategoryOf(category)
	if kind == nil {
		return Number{}, false, nil
	}
	source, target := kind.unit(from), kind.unit(to)
	if source == nil || target == nil {
		return Number{}, false, nil
	}
	base, err := source.toBase(value)
	if err != nil {
		return Number{}, true, err
	}
	out, err := target.fromBase(base)
	return out, true, err
}
