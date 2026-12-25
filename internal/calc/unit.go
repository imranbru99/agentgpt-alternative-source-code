// Package calc evaluates the conditions and calculations that a company writes
// for its goal pages. Numbers are exact fractions and carry their units, so that
// a price per square metre times an area is a price, and adding the two is an error.
package calc

import (
	"math/big"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// Problem is an error whose text can be shown to the person who wrote the formula.
type Problem string

func (p Problem) Error() string { return string(p) }

// Unit is a factor to the base units and the powers of those base units.
type Unit struct {
	Factor *big.Rat
	Dim    Dim
}

// Dim is the canonical text of the base units, for example "EUR m^-2". Plain numbers have an empty Dim.
type Dim string

func rat(s string) *big.Rat { r, _ := new(big.Rat).SetString(s); return r }

type def struct {
	name, factor string
	dim          Dim
}

var units = func() map[string]Unit {
	m := map[string]Unit{}
	for _, d := range []def{
		{"%", "1/100", ""},
		{"mm", "1/1000", "m"}, {"cm", "1/100", "m"}, {"m", "1", "m"}, {"km", "1000", "m"}, {"in", "254/10000", "m"}, {"ft", "3048/10000", "m"},
		{"cm2", "1/10000", "m^2"}, {"m2", "1", "m^2"}, {"ha", "10000", "m^2"}, {"ft2", "9290304/100000000", "m^2"},
		{"ml", "1/1000000", "m^3"}, {"l", "1/1000", "m^3"}, {"m3", "1", "m^3"},
		{"g", "1/1000", "kg"}, {"kg", "1", "kg"}, {"t", "1000", "kg"},
		{"min", "1/60", "h"}, {"h", "1", "h"}, {"day", "24", "h"}, {"week", "168", "h"},
		{"month", "1", "month"}, {"year", "12", "month"},
		{"W", "1/1000", "kW"}, {"kW", "1", "kW"}, {"kWh", "1", "h kW"},
		{"pc", "1", "pc"}, {"person", "1", "person"}, {"room", "1", "room"}, {"night", "1", "night"},
	} {
		m[d.name] = Unit{rat(d.factor), d.dim}
	}
	return m
}()

// UnitNames lists the fixed units in reading order.
var UnitNames = []string{"%", "mm", "cm", "m", "km", "in", "ft", "cm2", "m2", "ha", "ft2", "ml", "l", "m3", "g", "kg", "t", "min", "h", "day", "week", "month", "year", "W", "kW", "kWh", "pc", "person", "room", "night"}

var currency = regexp.MustCompile(`^[A-Z]{3}$`)

func single(s string) (Unit, bool) {
	s = strings.NewReplacer("²", "2", "³", "3").Replace(s)
	if u, ok := units[s]; ok && s != "in" { // "in" is also a word of the language
		return u, true
	}
	if s == "inch" {
		return units["in"], true
	}
	if currency.MatchString(s) {
		return Unit{big.NewRat(1, 1), Dim(s)}, true
	}
	return Unit{}, false
}

// IsUnit reports whether a word is a unit and therefore not free as a name.
func IsUnit(s string) bool { _, ok := single(s); return ok }

// ParseUnit reads units such as "m2", "EUR/m2" or "EUR/m2/month". An empty text is a plain number.
func ParseUnit(s string) (Unit, error) {
	s = strings.TrimSpace(s)
	out := Unit{big.NewRat(1, 1), ""}
	if s == "" {
		return out, nil
	}
	parts := strings.Split(s, "/")
	if len(parts) > 4 {
		return out, Problem("The unit “" + s + "” has too many parts.")
	}
	for i, p := range parts {
		u, ok := single(strings.TrimSpace(p))
		if !ok {
			return out, Problem("“" + strings.TrimSpace(p) + "” is not a known unit. Use one from the list, or three capital letters for a currency.")
		}
		if i == 0 {
			out = Unit{new(big.Rat).Set(u.Factor), u.Dim}
		} else {
			out = Unit{new(big.Rat).Quo(out.Factor, u.Factor), combine(out.Dim, u.Dim, -1)}
		}
	}
	return out, nil
}

func powers(d Dim) map[string]int {
	m := map[string]int{}
	for _, f := range strings.Fields(string(d)) {
		n, p, ok := strings.Cut(f, "^")
		m[n] = 1
		if ok {
			m[n], _ = strconv.Atoi(p)
		}
	}
	return m
}

func combine(a, b Dim, sign int) Dim {
	if b == "" {
		return a
	}
	m := powers(a)
	for k, v := range powers(b) {
		m[k] += sign * v
	}
	names := []string{}
	for k, v := range m {
		if v != 0 {
			names = append(names, k)
		}
	}
	sort.Strings(names)
	for i, k := range names {
		if m[k] != 1 {
			names[i] = k + "^" + strconv.Itoa(m[k])
		}
	}
	return Dim(strings.Join(names, " "))
}

// Pretty writes a unit for reading: m² instead of m2.
func Pretty(unit string) string {
	return strings.NewReplacer("m2", "m²", "ft2", "ft²", "m3", "m³").Replace(unit)
}

func (d Dim) String() string {
	if d == "" {
		return "a plain number"
	}
	up, down := []string{}, []string{}
	m := powers(d)
	names := make([]string, 0, len(m))
	for k := range m {
		names = append(names, k)
	}
	sort.Strings(names)
	for _, k := range names {
		v := m[k]
		t := k
		if v < 0 {
			v = -v
		}
		if v > 1 {
			t += strconv.Itoa(v)
		}
		if m[k] > 0 {
			up = append(up, t)
		} else {
			down = append(down, t)
		}
	}
	s := strings.Join(up, "·")
	if s == "" {
		s = "1"
	}
	if len(down) > 0 {
		s += "/" + strings.Join(down, "/")
	}
	return Pretty(s)
}
