package calc

import (
	"math/big"
	"slices"
	"strings"
)

type function struct {
	min, max int
	use      string
}

var functions = map[string]*function{
	"round":    {1, 2, `round(price, 0.01 EUR)`},
	"up":       {1, 2, `up(length, 60 cm)`},
	"down":     {1, 2, `down(length, 60 cm)`},
	"min":      {2, 10, `min(a, b)`},
	"max":      {2, 10, `max(a, b)`},
	"if":       {3, 3, `if(island = yes, 900 EUR, 0 EUR)`},
	"default":  {2, 2, `default(island_price, 0 EUR)`},
	"answered": {1, 1, `answered(budget)`},
	"has":      {2, 2, `has(extras, "oven")`},
	"count":    {1, 1, `count(extras)`},
	"days":     {2, 2, `days(start, finish)`},
	"lookup":   {2, 6, `lookup(fronts.price, fronts.front = front)`},
	"tier":     {3, 7, `tier(delivery.price, delivery.from, distance)`},
	"sum":      {1, 6, `sum(extras_list.price, has(extras, extras_list.item))`},
	"rows":     {2, 6, `rows(courses.course, courses.level = level)`},
	"lowest":   {1, 6, `lowest(courses.price, courses.level = level)`},
	"highest":  {1, 6, `highest(courses.price, courses.level = level)`},
	"shown":    {1, 1, `shown("next_step")`},
}

// Env gives an expression its values.
type Env struct {
	Get    func(name string) (Value, error)
	Shown  func(part string) (bool, error) // only in the examples of a page
	Tables map[string]*Table
	at     map[string]int
	Steps  int // work done so far, limited so that no formula can block the server
}

const maxSteps = 4_000_000

// ErrBusy stops formulas that would take too long.
const ErrBusy = Problem("The calculation takes too long. Use smaller tables or simpler conditions.")

// Eval works out an expression. A part that is not known makes the result unknown (None), except where it cannot matter.
func (e *Env) Eval(n *Node) (Value, error) {
	if e.Steps++; e.Steps > maxSteps {
		return Value{}, ErrBusy
	}
	switch n.Op {
	case "num", "text", "bool":
		return n.Val, nil
	case "name":
		return e.Get(n.Name)
	case "col":
		t := e.Tables[n.Tab]
		if t == nil {
			return Value{}, Problem("There is no table “" + n.Tab + "”.")
		}
		c, ok := t.Column(n.Name)
		if !ok {
			return Value{}, Problem("The table “" + n.Tab + "” has no column “" + n.Name + "”.")
		}
		i, ok := e.at[n.Tab]
		if !ok {
			return Value{}, Problem("“" + n.Tab + "." + n.Name + "” is a whole column. Use lookup, tier, sum, rows, lowest or highest to get one value.")
		}
		return t.Rows[i][c], nil
	case "call":
		return e.call(n)
	case "and", "or":
		stop, open := n.Op == "or", false
		for _, a := range n.Args {
			v, err := e.Eval(a)
			switch {
			case err != nil:
				return Value{}, err
			case v.Kind == None:
				open = true
			case v.Kind != Bool:
				return Value{}, Problem("“" + n.Op + "” connects conditions, but one side is " + v.Kind.String() + ".")
			case v.Bool == stop:
				return v, nil
			}
		}
		if open {
			return Value{}, nil
		}
		return Truth(!stop), nil
	case "not":
		v, err := e.Eval(n.Args[0])
		if err != nil || v.Kind == None {
			return Value{}, err
		}
		if v.Kind != Bool {
			return Value{}, Problem("“not” needs a condition after it.")
		}
		return Truth(!v.Bool), nil
	case "neg":
		v, err := e.Eval(n.Args[0])
		if err != nil || v.Kind == None {
			return Value{}, err
		}
		if v.Kind != Num {
			return Value{}, Problem("Only a number can have a minus sign.")
		}
		v.Num = new(big.Rat).Neg(v.Num)
		return v, nil
	case "in":
		v, err := e.Eval(n.Args[0])
		if err != nil || v.Kind == None {
			return Value{}, err
		}
		for _, a := range n.Args[1:] {
			x, err := e.Eval(a)
			if err != nil {
				return Value{}, err
			}
			if equal(v, x) {
				return Truth(true), nil
			}
		}
		return Truth(false), nil
	}
	a, err := e.Eval(n.Args[0])
	if err != nil {
		return Value{}, err
	}
	b, err := e.Eval(n.Args[1])
	if err != nil || a.Kind == None || b.Kind == None {
		return Value{}, err
	}
	switch n.Op {
	case "=", "!=":
		if a.Kind == Num && b.Kind == Num && a.Dim != b.Dim {
			return Value{}, mixed("compare", a.Dim, b.Dim)
		}
		return Truth(equal(a, b) == (n.Op == "=")), nil
	case "<", "<=", ">", ">=":
		if a.Kind != b.Kind || a.Kind != Num && a.Kind != Date {
			return Value{}, Problem("“" + n.Op + "” compares two numbers or two dates.")
		}
		if a.Dim != b.Dim {
			return Value{}, mixed("compare", a.Dim, b.Dim)
		}
		c := a.Num.Cmp(b.Num)
		return Truth(n.Op == "<" && c < 0 || n.Op == "<=" && c <= 0 || n.Op == ">" && c > 0 || n.Op == ">=" && c >= 0), nil
	}
	if a.Kind == Date && b.Kind == Num && b.Dim == "h" && (n.Op == "+" || n.Op == "-") {
		d := new(big.Rat).Quo(b.Num, big.NewRat(24, 1))
		if n.Op == "-" {
			d.Neg(d)
		}
		a.Num = new(big.Rat).Add(a.Num, d)
		return a, nil
	}
	if a.Kind != Num || b.Kind != Num {
		return Value{}, Problem("“" + n.Op + "” needs numbers, but one side is " + map[bool]Kind{true: a.Kind, false: b.Kind}[a.Kind != Num].String() + ".")
	}
	out := Value{Kind: Num, Num: new(big.Rat), Dim: a.Dim}
	switch n.Op {
	case "+", "-":
		if a.Dim != b.Dim {
			return Value{}, mixed(map[string]string{"+": "add", "-": "subtract"}[n.Op], a.Dim, b.Dim)
		}
		if n.Op == "+" {
			out.Num.Add(a.Num, b.Num)
		} else {
			out.Num.Sub(a.Num, b.Num)
		}
	case "*":
		out.Num.Mul(a.Num, b.Num)
		out.Dim = combine(a.Dim, b.Dim, 1)
	case "/":
		if b.Num.Sign() == 0 {
			return Value{}, Problem("The formula divides by zero.")
		}
		out.Num.Quo(a.Num, b.Num)
		out.Dim = combine(a.Dim, b.Dim, -1)
	}
	if out.Num.Num().BitLen()+out.Num.Denom().BitLen() > 2048 {
		return Value{}, Problem("The numbers in the formula become too large.")
	}
	return out, nil
}

func mixed(verb string, a, b Dim) error {
	return Problem("Cannot " + verb + " " + a.String() + " and " + b.String() + ". The units do not fit.")
}

// match runs fn for each row of the table for which all conditions hold.
// A condition that is not known yet makes the whole result unknown.
func (e *Env) match(tab string, conds []*Node, fn func(row int) error) (known bool, err error) {
	t := e.Tables[tab]
	if t == nil {
		return false, Problem("There is no table “" + tab + "”.")
	}
	var rows []int
	fast := false
	rest := conds
	for i, c := range conds { // an equality with one cell is answered by the index of the table
		if c.Op != "=" {
			continue
		}
		cell, other := c.Args[0], c.Args[1]
		if cell.Op != "col" || cell.Tab != tab {
			cell, other = other, cell
		}
		if cell.Op != "col" || cell.Tab != tab {
			continue
		}
		if _, ts := other.Names(); len(ts) > 0 {
			continue
		}
		col, ok := t.Column(cell.Name)
		if !ok {
			break
		}
		v, err := e.Eval(other)
		if err != nil {
			return false, err
		}
		if v.Kind == None {
			return false, nil
		}
		if v.Kind == Num && t.Cols[col].Kind == Num {
			if u, _ := ParseUnit(t.Cols[col].Unit); u.Dim != v.Dim {
				return false, mixed("compare", u.Dim, v.Dim)
			}
		}
		if indexKey(v) == "" {
			continue
		}
		rows, fast = t.rowsWith(col, v), true
		rest = append(append([]*Node{}, conds[:i]...), conds[i+1:]...)
		break
	}
	n := len(t.Rows)
	if fast {
		n = len(rows)
	}
	if e.at == nil {
		e.at = map[string]int{}
	}
	if _, twice := e.at[tab]; twice {
		return false, Problem("The table “" + tab + "” is used inside of itself.")
	}
	defer delete(e.at, tab)
	for i := 0; i < n; i++ {
		r := i
		if fast {
			r = rows[i]
		}
		e.at[tab] = r
		keep := true
		for _, c := range rest {
			v, err := e.Eval(c)
			if err != nil {
				return false, err
			}
			if v.Kind == None {
				if e.open(c) {
					return false, nil
				}
				keep = false // an empty cell never fits
				break
			}
			if v.Kind != Bool {
				return false, Problem("A condition for rows must be true or false.")
			}
			if keep = v.Bool; !keep {
				break
			}
		}
		if keep {
			if err := fn(r); err != nil {
				return false, err
			}
		}
	}
	return true, nil
}

// open reports whether a condition depends on an answer that is not known.
func (e *Env) open(c *Node) bool {
	names, _ := c.Names()
	for _, n := range names {
		if v, err := e.Get(n); err == nil && v.Kind == None {
			return true
		}
	}
	return false
}

// Match returns the rows of a table for which a condition holds.
func (e *Env) Match(tab string, cond *Node) ([]int, bool, error) {
	out := []int{}
	conds := []*Node{}
	if cond != nil {
		conds = append(conds, cond)
	}
	known, err := e.match(tab, conds, func(r int) error { out = append(out, r); return nil })
	return out, known, err
}

func (e *Env) call(n *Node) (Value, error) {
	switch n.Name {
	case "if":
		c, err := e.Eval(n.Args[0])
		if err != nil || c.Kind == None {
			return Value{}, err
		}
		if c.Kind != Bool {
			return Value{}, Problem("“if” needs a condition first.")
		}
		if c.Bool {
			return e.Eval(n.Args[1])
		}
		return e.Eval(n.Args[2])
	case "default":
		v, err := e.Eval(n.Args[0])
		if err != nil || v.Kind != None {
			return v, err
		}
		return e.Eval(n.Args[1])
	case "answered":
		v, err := e.Eval(n.Args[0])
		return Truth(v.Kind != None), err
	case "shown":
		if e.Shown == nil {
			return Value{}, Problem("“shown” works only in the expectations of an example.")
		}
		ok, err := e.Shown(n.Args[0].Val.Text)
		return Truth(ok), err
	case "lookup", "tier", "sum", "rows", "lowest", "highest":
		return e.scan(n)
	}
	args := make([]Value, len(n.Args))
	for i, a := range n.Args {
		v, err := e.Eval(a)
		if err != nil {
			return Value{}, err
		}
		if v.Kind == None {
			return Value{}, nil
		}
		args[i] = v
	}
	switch n.Name {
	case "round", "up", "down":
		x, step := args[0], Value{Kind: Num, Num: big.NewRat(1, 1)}
		if len(args) == 2 {
			step = args[1]
		}
		if x.Kind != Num || step.Kind != Num {
			return Value{}, Problem("“" + n.Name + "” needs a number.")
		}
		if x.Dim != step.Dim {
			return Value{}, Problem("Give “" + n.Name + "” a step with the same unit, for example " + functions[n.Name].use + ".")
		}
		if step.Num.Sign() <= 0 {
			return Value{}, Problem("The step of “" + n.Name + "” must be more than zero.")
		}
		x.Num = snap(x.Num, step.Num, n.Name)
		return x, nil
	case "min", "max":
		best := args[0]
		for _, v := range args[1:] {
			if v.Kind != best.Kind || v.Kind != Num && v.Kind != Date {
				return Value{}, Problem("“" + n.Name + "” compares numbers or dates.")
			}
			if v.Dim != best.Dim {
				return Value{}, mixed("compare", best.Dim, v.Dim)
			}
			if c := v.Num.Cmp(best.Num); n.Name == "min" && c < 0 || n.Name == "max" && c > 0 {
				best = v
			}
		}
		return best, nil
	case "has":
		if args[1].Kind != Text || args[0].Kind != Many && args[0].Kind != Text {
			return Value{}, Problem("Use it like this: " + functions["has"].use)
		}
		return Truth(equal(args[0], args[1])), nil
	case "count":
		if args[0].Kind != Many {
			return Value{}, Problem("“count” counts the choices of a question with several choices.")
		}
		return Value{Kind: Num, Num: big.NewRat(int64(len(args[0].Many)), 1)}, nil
	case "days":
		if args[0].Kind != Date || args[1].Kind != Date {
			return Value{}, Problem("“days” needs two dates.")
		}
		d := new(big.Rat).Sub(args[1].Num, args[0].Num)
		return Value{Kind: Num, Num: d.Mul(d, big.NewRat(24, 1)), Dim: "h"}, nil
	}
	return Value{}, Problem("There is no function “" + n.Name + "”.")
}

// snap rounds x to a multiple of step. Halves go away from zero.
func snap(x, step *big.Rat, how string) *big.Rat {
	q := new(big.Rat).Quo(x, step)
	n, rest := new(big.Int).DivMod(q.Num(), q.Denom(), new(big.Int)) // rounded down
	switch how {
	case "up":
		if rest.Sign() > 0 {
			n.Add(n, big.NewInt(1))
		}
	case "round":
		c := new(big.Int).Lsh(rest, 1).Cmp(q.Denom())
		if c > 0 || c == 0 && q.Sign() > 0 {
			n.Add(n, big.NewInt(1))
		}
	}
	return new(big.Rat).Mul(new(big.Rat).SetInt(n), step)
}

func (e *Env) scan(n *Node) (Value, error) {
	col := n.Args[0]
	if col.Op != "col" {
		return Value{}, Problem("Use it like this: " + functions[n.Name].use)
	}
	t := e.Tables[col.Tab]
	if t == nil {
		return Value{}, Problem("There is no table “" + col.Tab + "”.")
	}
	c, ok := t.Column(col.Name)
	if !ok {
		return Value{}, Problem("The table “" + col.Tab + "” has no column “" + col.Name + "”.")
	}
	conds := n.Args[1:]
	var from int
	var limit Value
	if n.Name == "tier" {
		f := n.Args[1]
		if f.Op != "col" || f.Tab != col.Tab {
			return Value{}, Problem("Use it like this: " + functions["tier"].use)
		}
		if from, ok = t.Column(f.Name); !ok {
			return Value{}, Problem("The table “" + f.Tab + "” has no column “" + f.Name + "”.")
		}
		var err error
		if limit, err = e.Eval(n.Args[2]); err != nil || limit.Kind == None {
			return Value{}, err
		}
		conds = n.Args[3:]
	}
	found, out, best := 0, Value{}, Value{}
	total := new(big.Rat)
	unit, _ := ParseUnit(t.Cols[c].Unit)
	known, err := e.match(col.Tab, conds, func(r int) error {
		v := t.Rows[r][c]
		switch n.Name {
		case "tier":
			f := t.Rows[r][from]
			if f.Kind == None {
				return nil
			}
			if f.Kind != limit.Kind || f.Dim != limit.Dim {
				return mixed("compare", f.Dim, limit.Dim)
			}
			if f.Num == nil || f.Num.Cmp(limit.Num) > 0 || best.Kind != None && f.Num.Cmp(best.Num) <= 0 {
				return nil
			}
			best, out = f, v
			found = 1
			return nil
		case "lookup":
			if found++; found == 1 {
				out = v
			}
			return nil
		case "rows":
			found++
			return nil
		}
		if v.Kind == None {
			return nil
		}
		if v.Kind != Num && (n.Name == "sum" || v.Kind != Date) {
			return Problem("“" + n.Name + "” needs a column with numbers.")
		}
		found++
		total.Add(total, v.Num)
		if out.Kind == None || n.Name == "lowest" && v.Num.Cmp(out.Num) < 0 || n.Name == "highest" && v.Num.Cmp(out.Num) > 0 {
			out = v
		}
		return nil
	})
	if err != nil || !known {
		return Value{}, err
	}
	switch n.Name {
	case "rows":
		return Value{Kind: Num, Num: big.NewRat(int64(found), 1)}, nil
	case "sum":
		return Value{Kind: Num, Num: total, Dim: unit.Dim}, nil
	case "lookup":
		if found > 1 {
			return Value{}, Problem("More than one row of the table “" + col.Tab + "” fits. Add a condition so that only one is left.")
		}
	}
	if found == 0 || out.Kind == None {
		return Value{}, Problem("No row of the table “" + col.Tab + "” fits.")
	}
	return out, nil
}

// Explain writes an expression with the names and values that people know, in the language of the reader.
func (n *Node) Explain(name func(string) string, tables map[string]*Table, lang string) string {
	x := func(i int) string { return n.Args[i].Explain(name, tables, lang) }
	w := func(s string) string { return Word(lang, s) }
	column := func(c *Node) string {
		if t := tables[c.Tab]; t != nil {
			if i, ok := t.Column(c.Name); ok {
				return t.Cols[i].Label
			}
		}
		return c.Name
	}
	switch n.Op {
	case "num":
		return n.Lit
	case "text":
		return "“" + n.Val.Text + "”"
	case "bool":
		return w(Show(n.Val, "", 0, ""))
	case "name":
		return name(n.Name)
	case "col":
		return column(n)
	case "neg":
		return "−" + x(0)
	case "not":
		return w("not") + " " + x(0)
	case "in":
		p := []string{}
		for i := range n.Args[1:] {
			p = append(p, x(i+1))
		}
		return x(0) + " " + w("is one of") + " " + strings.Join(p, ", ")
	case "call":
		p := []string{}
		for i := range n.Args {
			p = append(p, x(i))
		}
		switch n.Name {
		case "lookup", "tier", "sum", "rows", "lowest", "highest":
			tab := n.Args[0].Tab
			if t := tables[tab]; t != nil {
				tab = t.Name
			}
			head := map[string]string{"lookup": "", "tier": "", "sum": w("sum of") + " ", "rows": w("number of rows with") + " ", "lowest": w("lowest") + " ", "highest": w("highest") + " "}[n.Name]
			s := head + p[0] + " " + w("from the table") + " “" + tab + "”"
			rest := p[1:]
			if n.Name == "tier" {
				s += " " + w("for") + " " + p[2]
				rest = p[3:]
			}
			if len(rest) > 0 {
				s += " " + w("where") + " " + strings.Join(rest, " "+w("and")+" ")
			}
			return "[" + s + "]"
		case "round", "up", "down":
			if len(p) == 1 {
				p = append(p, "1")
			}
			return p[0] + ", " + w(map[string]string{"round": "rounded to", "up": "rounded up to", "down": "rounded down to"}[n.Name]) + " " + p[1]
		case "if":
			return p[1] + " " + w("if") + " " + p[0] + ", " + w("else") + " " + p[2]
		case "default":
			return p[0] + " (" + w("otherwise") + " " + p[1] + ")"
		case "has":
			return p[0] + " " + w("includes") + " " + p[1]
		}
		return n.Name + "(" + strings.Join(p, ", ") + ")"
	}
	side := func(i int) string {
		a := n.Args[i]
		s := x(i)
		low := a.Op == "+" || a.Op == "-" || a.Op == "/" && i == 1 || a.Op == "*" && i == 1 && n.Op == "/"
		if (n.Op == "*" || n.Op == "/" || n.Op == "-" && i == 1) && low || a.Op == "or" && n.Op == "and" || a.Op == "call" && (a.Name == "if" || a.Name == "round" || a.Name == "up" || a.Name == "down") {
			return "(" + s + ")"
		}
		return s
	}
	op := map[string]string{"*": "×", "/": "÷", "-": "−", "!=": "is not", "=": "is", "<=": "≤", ">=": "≥"}[n.Op]
	if op == "" {
		op = n.Op
	}
	op = w(op)
	if strings.Contains("= != < <= > >=", n.Op) { // “Front is Painted ash” reads better than the whole question
		for i := range 2 {
			if a, b := n.Args[i], n.Args[1-i]; a.Op == "col" && b.Op == "name" {
				v := x(1 - i)
				if k := strings.LastIndex(v, " ["); k >= 0 && strings.HasSuffix(v, "]") {
					v = strings.TrimSuffix(v[k+2:], "]")
				}
				if i == 1 {
					return v + " " + op + " " + column(a)
				}
				return column(a) + " " + op + " " + v
			}
		}
	}
	return side(0) + " " + op + " " + side(1)
}

// FunctionNames shows how each function is written.
func FunctionNames() []string {
	out := []string{}
	for _, f := range functions {
		out = append(out, f.use)
	}
	slices.Sort(out)
	return out
}

// words translates the small words of an explanation.
var words = map[string][5]string{ // de, fr, es, ar, bn
	"from the table":      {"aus der Tabelle", "du tableau", "de la tabla", "من الجدول", "এই সারণি থেকে"},
	"where":               {"mit", "avec", "donde", "حيث", "যেখানে"},
	"and":                 {"und", "et", "y", "و", "এবং"},
	"or":                  {"oder", "ou", "o", "أو", "অথবা"},
	"is":                  {"ist", "est", "es", "هو", "হলো"},
	"is not":              {"ist nicht", "n’est pas", "no es", "ليس", "নয়"},
	"is one of":           {"ist eines von", "est parmi", "es uno de", "من بين", "এর একটি"},
	"not":                 {"nicht", "pas", "no", "ليس", "না"},
	"yes":                 {"ja", "oui", "sí", "نعم", "হ্যাঁ"},
	"no":                  {"nein", "non", "no", "لا", "না"},
	"sum of":              {"Summe von", "somme de", "suma de", "مجموع", "যোগফল"},
	"number of rows with": {"Anzahl der Zeilen mit", "nombre de lignes avec", "número de filas con", "عدد الصفوف مع", "সারির সংখ্যা"},
	"lowest":              {"kleinster Wert von", "minimum de", "mínimo de", "أقل", "সর্বনিম্ন"},
	"highest":             {"größter Wert von", "maximum de", "máximo de", "أعلى", "সর্বোচ্চ"},
	"for":                 {"für", "pour", "para", "لـ", "এর জন্য"},
	"rounded to":          {"gerundet auf", "arrondi à", "redondeado a", "مقرّب إلى", "কাছাকাছি পূর্ণ করা"},
	"rounded up to":       {"aufgerundet auf", "arrondi au-dessus à", "redondeado hacia arriba a", "مقرّب للأعلى إلى", "উপরে পূর্ণ করা"},
	"rounded down to":     {"abgerundet auf", "arrondi au-dessous à", "redondeado hacia abajo a", "مقرّب للأسفل إلى", "নিচে পূর্ণ করা"},
	"if":                  {"wenn", "si", "si", "إذا", "যদি"},
	"else":                {"sonst", "sinon", "si no", "وإلا", "নইলে"},
	"otherwise":           {"sonst", "sinon", "si no", "وإلا", "নইলে"},
	"includes":            {"enthält", "contient", "incluye", "يشمل", "এ আছে"},
}

// Word returns a small word in a language, or the word itself.
func Word(lang, s string) string {
	i := slices.Index([]string{"de", "fr", "es", "ar", "bn"}, lang)
	if t, ok := words[s]; ok && i >= 0 {
		return t[i]
	}
	return s
}
