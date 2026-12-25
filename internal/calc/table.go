package calc

import (
	"encoding/csv"
	"fmt"
	"math/big"
	"regexp"
	"strings"
	"sync"
	"unicode/utf8"
)

// Limits of a table.
const (
	MaxRows = 5000
	MaxCols = 30
	MaxCSV  = 200_000
)

// Col is a column. Unit is empty for texts and plain numbers.
type Col struct {
	Key, Label, Unit string
	Kind             Kind
}

// Table is a price list or another list kept by the company.
type Table struct {
	Key, Name string
	Cols      []Col
	Rows      [][]Value
	Raw       [][]string
	mu        sync.Mutex
	index     map[int]map[string][]int
}

var (
	header  = regexp.MustCompile(`^(.*?)\s*\(([^()]*)\)$`)
	notWord = regexp.MustCompile(`[^a-z0-9]+`)
	iso     = regexp.MustCompile(`^\d{4}-\d\d-\d\d$`)
	comma   = regexp.MustCompile(`^-?\d+,\d+$`)
)

// Key makes a short name for formulas out of a label.
func Key(label string) string {
	k := strings.Trim(notWord.ReplaceAllString(strings.ToLower(label), "_"), "_")
	if k != "" && k[0] >= '0' && k[0] <= '9' {
		k = "c" + k
	}
	if len(k) > 40 {
		k = strings.Trim(k[:40], "_")
	}
	return k
}

// ReadTable reads a table from CSV text. The first line names the columns, with a unit in brackets: price (EUR/m2).
func ReadTable(key, name, text string) (*Table, error) {
	text = strings.TrimPrefix(text, "\ufeff")
	if len(text) > MaxCSV {
		return nil, Problem("A table can have 200,000 characters.")
	}
	if !utf8.ValidString(text) || strings.ContainsRune(text, 0) {
		return nil, Problem("The table has characters that cannot be read. Save the file as CSV in UTF-8.")
	}
	first, _, _ := strings.Cut(text, "\n")
	sep := ','
	for _, r := range []rune{';', '\t'} {
		if strings.Count(first, string(r)) > strings.Count(first, string(sep)) {
			sep = r
		}
	}
	rd := csv.NewReader(strings.NewReader(text))
	rd.Comma, rd.FieldsPerRecord, rd.TrimLeadingSpace = sep, -1, sep != '\t'
	rows, err := rd.ReadAll()
	if err != nil {
		return nil, Problem("The table could not be read as CSV. Check the quotation marks.")
	}
	if len(rows) < 2 {
		return nil, Problem("A table needs a first line with the names of the columns and at least one row.")
	}
	if len(rows)-1 > MaxRows || len(rows[0]) > MaxCols {
		return nil, Problem(fmt.Sprintf("A table can have %d rows and %d columns.", MaxRows, MaxCols))
	}
	t := &Table{Key: key, Name: name, index: map[int]map[string][]int{}}
	seen := map[string]bool{}
	for i, h := range rows[0] {
		h = strings.TrimSpace(h)
		c := Col{Label: h}
		if m := header.FindStringSubmatch(h); m != nil {
			if _, err := ParseUnit(m[2]); err == nil && strings.TrimSpace(m[2]) != "" {
				c.Label, c.Unit = m[1], strings.TrimSpace(m[2])
			}
		}
		if c.Key = Key(c.Label); c.Key == "" {
			c.Key = fmt.Sprintf("column%d", i+1)
		}
		if seen[c.Key] {
			return nil, Problem("Two columns are named “" + c.Key + "”.")
		}
		seen[c.Key] = true
		t.Cols = append(t.Cols, c)
	}
	for n, r := range rows[1:] {
		if len(r) > len(t.Cols) {
			return nil, Problem(fmt.Sprintf("Row %d has more cells than the first line.", n+2))
		}
		full := make([]string, len(t.Cols))
		for i, x := range r {
			if x = strings.TrimSpace(x); utf8.RuneCountInString(x) > 500 {
				return nil, Problem(fmt.Sprintf("A cell in row %d is longer than 500 characters.", n+2))
			}
			full[i] = x
		}
		t.Raw = append(t.Raw, full)
	}
	for i := range t.Cols {
		if err := t.typeColumn(i, sep == ';'); err != nil {
			return nil, err
		}
	}
	return t, nil
}

func (t *Table) typeColumn(i int, commas bool) error {
	c := &t.Cols[i]
	nums, dates, filled, wrong := 0, 0, 0, 0
	for n, r := range t.Raw {
		x := r[i]
		if x == "" {
			continue
		}
		filled++
		if commas && comma.MatchString(x) {
			x = strings.Replace(x, ",", ".", 1)
			r[i] = x
		}
		switch {
		case plainNumber.MatchString(x) && len(x) <= 40:
			nums++
		case iso.MatchString(x):
			if _, err := Day(x); err == nil {
				dates++
			}
		}
		if nums < filled && wrong == 0 {
			wrong = n + 2
		}
	}
	u := Unit{big.NewRat(1, 1), ""}
	switch {
	case c.Unit != "":
		if nums < filled {
			return Problem(fmt.Sprintf("The column “%s” has a unit, but row %d has no plain number in it. Write numbers like 1250.50.", c.Label, wrong))
		}
		u, _ = ParseUnit(c.Unit)
		c.Kind = Num
	case filled > 0 && nums == filled:
		c.Kind = Num
	case filled > 0 && dates == filled:
		c.Kind = Date
	default:
		c.Kind = Text
	}
	for n, r := range t.Raw {
		if len(t.Rows) <= n {
			t.Rows = append(t.Rows, make([]Value, len(t.Cols)))
		}
		if r[i] == "" {
			continue
		}
		v, err := Str(r[i]), error(nil)
		if c.Kind == Num {
			v, err = Number(r[i], u)
		} else if c.Kind == Date {
			v, err = Day(r[i])
		}
		if err != nil {
			return err
		}
		t.Rows[n][i] = v
	}
	return nil
}

// Column finds a column by its short name.
func (t *Table) Column(key string) (int, bool) {
	for i, c := range t.Cols {
		if c.Key == key {
			return i, true
		}
	}
	return 0, false
}

// Choices lists the different values of a column in the order of the table.
func (t *Table) Choices(col int) []string {
	out, seen := []string{}, map[string]bool{}
	for _, r := range t.Raw {
		if x := r[col]; x != "" && !seen[x] {
			seen[x] = true
			out = append(out, x)
		}
	}
	return out
}

func indexKey(v Value) string {
	switch v.Kind {
	case Text:
		return "t" + strings.ToLower(v.Text)
	case Num:
		return "n" + v.Num.RatString()
	case Date:
		return "d" + v.Num.RatString()
	}
	return ""
}

// rowsWith returns the rows whose cell equals v, through an index that is built once.
func (t *Table) rowsWith(col int, v Value) []int {
	t.mu.Lock()
	ix := t.index[col]
	if ix == nil {
		ix = map[string][]int{}
		for i, r := range t.Rows {
			if k := indexKey(r[col]); k != "" {
				ix[k] = append(ix[k], i)
			}
		}
		t.index[col] = ix
	}
	t.mu.Unlock()
	return ix[indexKey(v)]
}
