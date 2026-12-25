package calc

import (
	"math/big"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"
)

// Kind is the type of a value.
type Kind int

// The kinds. None is a value that is not known, such as the answer to a question that was not asked.
const (
	None Kind = iota
	Num
	Text
	Bool
	Many
	Date
)

func (k Kind) String() string {
	return [...]string{"nothing", "a number", "a text", "yes or no", "several choices", "a date"}[k]
}

// Value is the result of an expression.
type Value struct {
	Kind Kind
	Num  *big.Rat // in base units; for dates the days since 1970
	Dim  Dim
	Text string
	Bool bool
	Many []string
}

// Number makes a number from a decimal text and a unit.
func Number(s string, u Unit) (Value, error) {
	if len(s) > 40 || !plainNumber.MatchString(s) {
		return Value{}, Problem("“" + cut(s) + "” is not a number.")
	}
	r, ok := new(big.Rat).SetString(s)
	if !ok {
		return Value{}, Problem("“" + cut(s) + "” is not a number.")
	}
	return Value{Kind: Num, Num: r.Mul(r, u.Factor), Dim: u.Dim}, nil
}

// Str makes a text value.
func Str(s string) Value { return Value{Kind: Text, Text: s} }

// Truth makes a yes or no value.
func Truth(b bool) Value { return Value{Kind: Bool, Bool: b} }

// Day makes a date from a text such as 2027-03-31.
func Day(s string) (Value, error) {
	t, err := time.Parse("2006-01-02", s)
	if err != nil || t.Year() < 1900 || t.Year() > 2200 {
		return Value{}, Problem("“" + cut(s) + "” is not a date. Write it like 2027-03-31.")
	}
	return Value{Kind: Date, Num: big.NewRat(t.Unix()/86400, 1), Text: s}, nil
}

func dayText(r *big.Rat) string {
	n := new(big.Int).Quo(r.Num(), r.Denom())
	if !n.IsInt64() || n.Int64() > 200000 || n.Int64() < -200000 {
		return "?"
	}
	return time.Unix(n.Int64()*86400, 0).UTC().Format("2006-01-02")
}

var plainNumber = regexp.MustCompile(`^-?\d+(\.\d+)?$`)

func cut(s string) string {
	r := []rune(s)
	if len(r) > 40 {
		return string(r[:40]) + "…"
	}
	return s
}

// separators of the languages: decimal sign and thousands sign for writing.
func separators(lang string) (string, string) {
	switch lang {
	case "de", "es":
		return ",", "."
	case "fr":
		return ",", "\u202f"
	}
	return ".", ","
}

// ReadNumber understands a number typed by a person in the given language and returns it as a plain decimal text.
func ReadNumber(s, lang string) (string, error) {
	bad := Problem("not a number")
	var b strings.Builder
	for _, r := range strings.TrimSpace(s) {
		switch {
		case r >= '٠' && r <= '٩':
			b.WriteRune('0' + r - '٠')
		case r >= '০' && r <= '৯':
			b.WriteRune('0' + r - '০')
		case r == '٫':
			b.WriteString("\x01")
		case r == '٬' || r == '\'' || r == '’' || r == '_' || unicode.IsSpace(r) || r == '\u202f':
			b.WriteString("\x02")
		case r == '−':
			b.WriteByte('-')
		default:
			b.WriteRune(r)
		}
	}
	t := b.String()
	if len(t) == 0 || len(t) > 30 {
		return "", bad
	}
	dec, _ := separators(lang)
	other := map[string]string{",": ".", ".": ","}[dec]
	c, p := strings.Count(t, ","), strings.Count(t, ".")
	switch {
	case strings.Contains(t, "\x01"):
		if c+p > 0 {
			return "", bad
		}
	case c > 0 && p > 0:
		if strings.LastIndex(t, ",") > strings.LastIndex(t, ".") {
			dec, other = ",", "."
		} else {
			dec, other = ".", ","
		}
		t = strings.ReplaceAll(t, other, "\x02")
		t = strings.ReplaceAll(t, dec, "\x01")
	case strings.Count(t, other) == 1 && !grouped.MatchString(strings.ReplaceAll(t, other, "\x02")):
		t = strings.ReplaceAll(t, other, "\x01")
	default:
		t = strings.ReplaceAll(t, other, "\x02")
		if strings.Count(t, dec) > 1 {
			t = strings.ReplaceAll(t, dec, "\x02")
		}
		t = strings.ReplaceAll(t, dec, "\x01")
	}
	whole, frac, _ := strings.Cut(t, "\x01")
	if strings.Contains(whole, "\x02") && !grouped.MatchString(whole) {
		return "", bad
	}
	t = strings.ReplaceAll(whole, "\x02", "")
	if frac != "" {
		t += "." + frac
	}
	if !plainNumber.MatchString(t) {
		return "", bad
	}
	return t, nil
}

var grouped = regexp.MustCompile("^-?[1-9]\\d{0,2}(\x02\\d{2,3})*\x02\\d{3}$")

// Show writes a value for reading. unit is the unit to show, decimals the places after the point, or -1 for as many as needed.
func Show(v Value, unit string, decimals int, lang string) string {
	switch v.Kind {
	case Text:
		return v.Text
	case Date:
		return dayText(v.Num)
	case Bool:
		if v.Bool {
			return "yes"
		}
		return "no"
	case Many:
		return strings.Join(v.Many, ", ")
	case None:
		return "–"
	}
	u, err := ParseUnit(unit)
	if err != nil || u.Dim != v.Dim {
		u, unit = Unit{big.NewRat(1, 1), v.Dim}, ""
		if v.Dim != "" {
			unit = v.Dim.String()
		}
	}
	n := new(big.Rat).Quo(v.Num, u.Factor)
	s := ""
	if decimals >= 0 {
		s = n.FloatString(min(decimals, 8))
	} else {
		s = n.FloatString(6)
		s = strings.TrimSuffix(strings.TrimRight(s, "0"), ".")
	}
	s = group(s, lang)
	if unit != "" {
		s += "\u00a0" + unitWord(unit, lang, s)
	}
	return s
}

func group(s, lang string) string {
	sign := ""
	if strings.HasPrefix(s, "-") {
		sign, s = "−", s[1:]
		if strings.Trim(s, "0.") == "" {
			sign = ""
		}
	}
	dec, sep := separators(lang)
	whole, frac, ok := strings.Cut(s, ".")
	for i := len(whole) - 3; i > 0; i -= 3 {
		whole = whole[:i] + sep + whole[i:]
	}
	if ok {
		whole += dec + frac
	}
	return sign + whole
}

func equal(a, b Value) bool {
	switch {
	case a.Kind == Text && b.Kind == Text:
		return strings.EqualFold(a.Text, b.Text)
	case a.Kind == Bool && b.Kind == Bool:
		return a.Bool == b.Bool
	case a.Kind == Num && b.Kind == Num || a.Kind == Date && b.Kind == Date:
		return a.Num.Cmp(b.Num) == 0
	case a.Kind == Many && b.Kind == Text:
		return slices.ContainsFunc(a.Many, func(s string) bool { return strings.EqualFold(s, b.Text) })
	}
	return false
}

// unitWords holds the units that are words: one of them, and several.
var unitWords = map[string]map[string][2]string{
	"en": {"day": {"day", "days"}, "week": {"week", "weeks"}, "month": {"month", "months"}, "year": {"year", "years"}, "person": {"person", "persons"}, "room": {"room", "rooms"}, "night": {"night", "nights"}},
	"de": {"day": {"Tag", "Tage"}, "week": {"Woche", "Wochen"}, "month": {"Monat", "Monate"}, "year": {"Jahr", "Jahre"}, "person": {"Person", "Personen"}, "room": {"Raum", "Räume"}, "night": {"Nacht", "Nächte"}, "pc": {"Stück", "Stück"}},
	"fr": {"day": {"jour", "jours"}, "week": {"semaine", "semaines"}, "month": {"mois", "mois"}, "year": {"an", "ans"}, "person": {"personne", "personnes"}, "room": {"pièce", "pièces"}, "night": {"nuit", "nuits"}, "pc": {"pièce", "pièces"}},
	"es": {"day": {"día", "días"}, "week": {"semana", "semanas"}, "month": {"mes", "meses"}, "year": {"año", "años"}, "person": {"persona", "personas"}, "room": {"habitación", "habitaciones"}, "night": {"noche", "noches"}, "pc": {"pieza", "piezas"}},
	"ar": {"day": {"يوم", "يوم"}, "week": {"أسبوع", "أسبوع"}, "month": {"شهر", "شهر"}, "year": {"سنة", "سنة"}, "person": {"شخص", "شخص"}, "room": {"غرفة", "غرفة"}, "night": {"ليلة", "ليلة"}, "pc": {"قطعة", "قطعة"}},
	"bn": {"day": {"দিন", "দিন"}, "week": {"সপ্তাহ", "সপ্তাহ"}, "month": {"মাস", "মাস"}, "year": {"বছর", "বছর"}, "person": {"জন", "জন"}, "room": {"ঘর", "ঘর"}, "night": {"রাত", "রাত"}, "pc": {"টি", "টি"}},
}

func unitWord(unit, lang, n string) string {
	w, ok := unitWords[lang][unit]
	switch {
	case !ok:
		return Pretty(unit)
	case n == "1":
		return w[0]
	}
	return w[1]
}
