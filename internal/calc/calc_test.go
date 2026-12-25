package calc

import (
	"fmt"
	"strings"
	"testing"
)

const fronts = "Front,Price (EUR/m2),Days (day)\nOak,310.50,20\nLacquer,245,12\nLaminate,120.10,\n"

func testEnv(t *testing.T) (*Env, *Types) {
	t.Helper()
	f, err := ReadTable("fronts", "Fronts", fronts)
	if err != nil {
		t.Fatal(err)
	}
	d, err := ReadTable("delivery", "Delivery", "from (km);price (EUR)\n0;0\n20;49,50\n50;95\n")
	if err != nil {
		t.Fatal(err)
	}
	tabs := map[string]*Table{"fronts": f, "delivery": d}
	area, _ := Number("3.5", units["m2"])
	run, _ := Number("250", units["cm"])
	dist, _ := Number("49.9", units["km"])
	day, _ := Day("2027-02-27")
	vals := map[string]Value{"area": area, "run": run, "distance": dist, "front": Str("Oak"), "start": day, "island": Truth(false), "extras": {Kind: Many, Many: []string{"oven", "sink"}}, "open_q": {}, "open_n": {}}
	return &Env{Tables: tabs, Get: func(n string) (Value, error) {
		v, ok := vals[n]
		if !ok {
			return v, Problem("unknown " + n)
		}
		return v, nil
	}}, &Types{Tables: tabs, Name: func(n string) (Type, error) {
		switch n {
		case "front":
			return Type{Kind: Text, Opts: []string{"Oak", "Lacquer", "Laminate"}}, nil
		case "extras":
			return Type{Kind: Many, Opts: []string{"oven", "sink", "hood"}}, nil
		case "open_q":
			return Type{Kind: Bool}, nil
		case "open_n":
			return Type{Kind: Num, Dim: "EUR"}, nil
		}
		v, ok := vals[n]
		if !ok {
			return Type{}, Problem("unknown " + n)
		}
		return Type{Kind: v.Kind, Dim: v.Dim}, nil
	}}
}

func TestEval(t *testing.T) {
	for _, x := range [][3]string{
		{`area * lookup(fronts.price, fronts.front = front)`, "EUR", "1,086.75\u00a0EUR"},
		{`0.1 + 0.2`, "", "0.3"},
		{`run + 1 m`, "cm", "350\u00a0cm"},
		{`up(run, 60 cm) / 60 cm`, "", "5"},
		{`round(10 EUR / 3, 0.01 EUR)`, "EUR", "3.33\u00a0EUR"},
		{`round(2.5)`, "", "3"}, {`round(0 - 2.5)`, "", "−3"}, {`up(-2.5)`, "", "−2"}, {`down(-2.5)`, "", "−3"},
		{`100 EUR / 4 EUR/m2`, "m2", "25\u00a0m²"},
		{`tier(delivery.price, delivery.from, distance)`, "EUR", "49.5\u00a0EUR"},
		{`tier(delivery.price, delivery.from, 50 km)`, "EUR", "95\u00a0EUR"},
		{`if(island = yes, 900 EUR, 0 EUR) + 10% * 50 EUR`, "EUR", "5\u00a0EUR"},
		{`sum(fronts.price, fronts.price < 300 EUR/m2)`, "EUR/m2", "365.1\u00a0EUR/m²"},
		{`rows(fronts.front, fronts.days <= 20 day)`, "", "2"},
		{`lowest(fronts.price)`, "EUR/m2", "120.1\u00a0EUR/m²"},
		{`start + 3 day`, "", "2027-03-02"}, {`days(start, start + 1 week)`, "day", "7\u00a0days"},
		{`has(extras, "oven") and not has(extras, "hood")`, "", "yes"}, {`count(extras)`, "", "2"},
		{`front in ("Oak", "Lacquer")`, "", "yes"}, {`"oak" = front`, "", "yes"},
		{`open_q or area > 3 m2`, "", "yes"}, {`open_q and area > 4 m2`, "", "no"}, {`open_q and area > 3 m2`, "", "–"}, {`not open_q`, "", "–"},
		{`open_n + 5 EUR`, "", "–"}, {`default(open_n, 0 EUR) + 5 EUR`, "EUR", "5\u00a0EUR"}, {`answered(open_n)`, "", "no"},
		{`lookup(fronts.price, fronts.price > default(open_n, 300 EUR) / 1 m2)`, "EUR/m2", "310.5\u00a0EUR/m²"},
	} {
		e, ty := testEnv(t)
		n, err := Parse(x[0])
		if err != nil {
			t.Errorf("%s: %v", x[0], err)
			continue
		}
		v, err := e.Eval(n)
		if err != nil {
			t.Errorf("%s: %v", x[0], err)
			continue
		}
		if got := Show(v, x[1], -1, "en"); got != x[2] {
			t.Errorf("%s = %q, want %q", x[0], got, x[2])
		}
		it, err := ty.Infer(n)
		if err != nil {
			t.Errorf("types of %s: %v", x[0], err)
		} else if v.Kind != None && (it.Kind != v.Kind || it.Dim != v.Dim) {
			t.Errorf("types of %s: %v %q, value %v %q", x[0], it.Kind, it.Dim, v.Kind, v.Dim)
		}
	}
}

func TestMistakesAreFoundBeforeAnybodyAnswers(t *testing.T) {
	for src, want := range map[string]string{
		`area + 5 EUR`: "units do not fit", `front = "Oka"`: "not one of the choices", `front + 1`: "needs numbers", `fronts.price`: "whole column",
		`lookup(fronts.cost, fronts.front = front)`: "no column", `lookup(prices.a, prices.b = 1)`: "no table", `if(area, 1, 2)`: "condition",
		`if(island, 1 EUR, 1 m)`: "units", `up(run)`: "same unit", `extras = "oven"`: "has(", `area < 3`: "compare", `nothing + 1`: "unknown",
		`shown("x")`: "only in", `tier(delivery.price, delivery.from, area)`: "units", `has(extras, "toaster")`: "not one of", `sum(fronts.front)`: "numbers", `start < 5`: "compares",
	} {
		n, err := Parse(src)
		if err != nil {
			t.Errorf("%s: %v", src, err)
			continue
		}
		_, ty := testEnv(t)
		if _, err := ty.Infer(n); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v, want %q", src, err, want)
		}
	}
	for _, src := range []string{``, `1 +`, `(1`, `foo(1)`, `1 2`, `"a`, `a.b.c`, `min(1)`, `$x`, `Area`, `x in 1`, strings.Repeat("(", 60) + "1", strings.Repeat("1+", 1200) + "1", `and`, `a ,`} {
		if _, err := Parse(src); err == nil {
			t.Errorf("%q was accepted", src)
		}
	}
	for _, src := range []string{`1 / (area - area)`, `lookup(fronts.price, fronts.front = "Pine")`, `lookup(fronts.price, fronts.price > 1 EUR/m2)`, `lookup(fronts.days, fronts.front = "Laminate")`} {
		e, _ := testEnv(t)
		n, err := Parse(src)
		if err != nil {
			t.Fatal(src, err)
		}
		if v, err := e.Eval(n); err == nil {
			t.Errorf("%s gave %v", src, v)
		}
	}
}

func TestNumbersAsPeopleWriteThem(t *testing.T) {
	for _, x := range [][3]string{
		{"1,200", "en", "1200"}, {"1.200", "de", "1200"}, {"12,5", "en", "12.5"}, {"12,5", "de", "12.5"}, {"12.5", "de", "12.5"}, {"1.234,56", "en", "1234.56"}, {"1,234.56", "de", "1234.56"},
		{"1 234,56", "fr", "1234.56"}, {"1’234.50", "en", "1234.50"}, {"١٢٫٥", "ar", "12.5"}, {"১২.৫", "bn", "12.5"}, {"1,20,000", "bn", "120000"}, {" 7 ", "en", "7"}, {"-3", "en", "-3"}, {"1.234.567", "en", "1234567"},
	} {
		if got, err := ReadNumber(x[0], x[1]); err != nil || got != x[2] {
			t.Errorf("%q (%s) = %q %v, want %q", x[0], x[1], got, err, x[2])
		}
	}
	for _, x := range []string{"", "abc", "1e9", "0x10", "1,2,3", "1..2", "12 m2", "1.2.3", "--1", "=1+1", "NaN", "1/3", strings.Repeat("9", 50)} {
		if got, err := ReadNumber(x, "en"); err == nil {
			t.Errorf("%q was read as %s", x, got)
		}
	}
	v, _ := Number("1234567.891", units["m2"])
	for lang, want := range map[string]string{"en": "1,234,567.89\u00a0m²", "de": "1.234.567,89\u00a0m²", "fr": "1\u202f234\u202f567,89\u00a0m²"} {
		if got := Show(v, "m2", 2, lang); got != want {
			t.Errorf("%s: %q", lang, got)
		}
	}
}

func TestTables(t *testing.T) {
	for text, want := range map[string]string{
		"a,b\n": "at least one row", "a,a\n1,2": "Two columns", "price (EUR)\nfree": "row 2", "a,b\n1,2,3": "more cells", "a\n\"x": "quotation", "a\n\xff": "UTF-8",
		"a\n" + strings.Repeat("1\n", MaxRows+1): "5000 rows", "a\n" + strings.Repeat("x", 501): "500 characters", strings.Repeat("a", MaxCSV+1): "200,000",
	} {
		if _, err := ReadTable("t", "T", text); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%.20q: %v, want %q", text, err, want)
		}
	}
	var b strings.Builder
	b.WriteString("item,price (EUR)\n")
	for i := range MaxRows {
		fmt.Fprintf(&b, "item %d,%d.10\n", i, i)
	}
	big, err := ReadTable("big", "Big", b.String())
	if err != nil {
		t.Fatal(err)
	}
	e := &Env{Tables: map[string]*Table{"big": big}, Get: func(string) (Value, error) { return Str("item 4999"), nil }}
	n, _ := Parse(`lookup(big.price, big.item = x)`)
	for range 20000 { // answered by the index: a full search would hit the work limit
		if v, err := e.Eval(n); err != nil || Show(v, "EUR", 2, "en") != "4,999.10\u00a0EUR" {
			t.Fatal(v, err)
		}
	}
	n, _ = Parse(`rows(big.price, big.price > 1 EUR and big.price > 2 EUR and big.price > 3 EUR)`)
	for range 1000 {
		if _, err = e.Eval(n); err != nil {
			break
		}
	}
	if err != ErrBusy {
		t.Error("the work limit did not hold:", err)
	}
}

func TestExplain(t *testing.T) {
	e, _ := testEnv(t)
	n, _ := Parse(`round((area + 1 m2) * lookup(fronts.price, fronts.front = front) * 1.1, 0.01 EUR)`)
	got := n.Explain(func(s string) string { return strings.ToUpper(s) }, e.Tables, "en")
	if got != "(AREA + 1 m²) × [Price from the table “Fronts” where Front is FRONT] × 1.1, rounded to 0.01 EUR" {
		t.Error(got)
	}
}
