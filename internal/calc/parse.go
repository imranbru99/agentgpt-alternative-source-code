package calc

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Node is a part of a parsed expression.
type Node struct {
	Op   string // num, text, bool, name, col, call, not, neg, and, or, + - * /, = != < <= > >=, in
	Name string // name, function or column key
	Tab  string // table key of a column
	Val  Value
	Lit  string // how a number was written
	Args []*Node
}

type token struct{ kind, text string }

var (
	numLit  = regexp.MustCompile(`^\d+(\.\d+)?`)
	word    = regexp.MustCompile(`^[a-z][a-z0-9_]*`)
	unitLit = regexp.MustCompile(`^(%|[A-Z]{3}\b|[a-zA-Z]+[23²³]?)`)
	goodKey = regexp.MustCompile(`^[a-z][a-z0-9_]{0,39}$`)
)

var reserved = map[string]bool{"and": true, "or": true, "not": true, "in": true, "yes": true, "no": true}

// GoodName reports whether s can be the short name of something that formulas do not use.
func GoodName(s string) error {
	if !goodKey.MatchString(s) {
		return Problem("A short name starts with a small letter and has only small letters, digits and _ (up to 40).")
	}
	return nil
}

// GoodKey reports whether s can be the short name of a question, a value or a table.
func GoodKey(s string) error {
	if err := GoodName(s); err != nil {
		return err
	}
	if reserved[s] || functions[s] != nil || IsUnit(s) {
		return Problem("“" + s + "” has a meaning in formulas already. Choose another short name.")
	}
	return nil
}

func lex(s string) ([]token, error) {
	out := []token{}
	for s = strings.TrimSpace(s); s != ""; s = strings.TrimSpace(s) {
		switch {
		case numLit.MatchString(s):
			m := numLit.FindString(s)
			s = s[len(m):]
			out = append(out, token{"num", m})
			rest := strings.TrimLeft(s, " \u00a0")
			for first := true; ; first = false { // units bind tighter than the division sign
				r := rest
				if !first {
					if !strings.HasPrefix(r, "/") {
						break
					}
					r = r[1:]
				}
				u := unitLit.FindString(r)
				if u == "" || !IsUnit(u) || reserved[u] {
					break
				}
				if next, _ := utf8.DecodeRuneInString(r[len(u):]); u != "%" && (next == '_' || unicode.IsLetter(next) || unicode.IsDigit(next)) {
					break
				}
				if first {
					out = append(out, token{"unit", u})
				} else {
					out[len(out)-1].text += "/" + u
				}
				s = r[len(u):]
				rest = s
			}
		case s[0] == '"' || strings.HasPrefix(s, "“"):
			closing, q := `"`, s[1:]
			if s[0] != '"' {
				closing, q = "”", s[len("“"):]
			}
			t, rest, ok := strings.Cut(q, closing)
			if !ok {
				return nil, Problem("A quotation mark is not closed.")
			}
			out, s = append(out, token{"text", t}), rest
		case word.MatchString(s):
			m := word.FindString(s)
			s = s[len(m):]
			if reserved[m] {
				out = append(out, token{m, m})
			} else {
				out = append(out, token{"word", m})
			}
		default:
			ok := false
			for _, o := range []string{"!=", "<=", ">=", "≠", "≤", "≥", "×", "÷", "+", "-", "−", "*", "/", "=", "<", ">", "(", ")", ",", "."} {
				if strings.HasPrefix(s, o) {
					s = s[len(o):]
					if p := map[string]string{"≠": "!=", "≤": "<=", "≥": ">=", "×": "*", "÷": "/", "−": "-"}[o]; p != "" {
						o = p
					}
					out, ok = append(out, token{o, o}), true
					break
				}
			}
			if !ok {
				r, _ := utf8.DecodeRuneInString(s)
				return nil, Problem("The sign “" + string(r) + "” is not understood in a formula. Names use small letters.")
			}
		}
		if len(out) > 400 {
			return nil, Problem("The formula is too long. Split it into two values.")
		}
	}
	return out, nil
}

type reader struct {
	t     []token
	i     int
	depth int
}

func (p *reader) peek() string {
	if p.i < len(p.t) {
		return p.t[p.i].kind
	}
	return ""
}

func (p *reader) take(kinds ...string) (string, bool) {
	k := p.peek()
	for _, x := range kinds {
		if k == x && k != "" {
			p.i++
			return p.t[p.i-1].text, true
		}
	}
	return "", false
}

// Parse reads an expression.
func Parse(s string) (*Node, error) {
	if len(s) > 2000 {
		return nil, Problem("The formula is too long. Split it into two values.")
	}
	t, err := lex(s)
	if err != nil {
		return nil, err
	}
	if len(t) == 0 {
		return nil, Problem("The formula is empty.")
	}
	p := &reader{t: t}
	n, err := p.or()
	if err != nil {
		return nil, err
	}
	if p.i < len(t) {
		return nil, Problem("The formula goes wrong at “" + t[p.i].text + "”.")
	}
	return n, nil
}

func (p *reader) chain(next func() (*Node, error), ops ...string) (*Node, error) {
	n, err := next()
	for err == nil {
		op, ok := p.take(ops...)
		if !ok {
			return n, nil
		}
		var r *Node
		if r, err = next(); err == nil {
			n = &Node{Op: op, Args: []*Node{n, r}}
		}
	}
	return nil, err
}

func (p *reader) or() (*Node, error) {
	if p.depth++; p.depth > 40 {
		return nil, Problem("The formula has too many brackets.")
	}
	defer func() { p.depth-- }()
	return p.chain(p.and, "or")
}
func (p *reader) and() (*Node, error) { return p.chain(p.not, "and") }

func (p *reader) not() (*Node, error) {
	flip := false
	for {
		if _, ok := p.take("not"); !ok {
			break
		}
		flip = !flip
	}
	n, err := p.compare()
	if err == nil && flip {
		n = &Node{Op: "not", Args: []*Node{n}}
	}
	return n, err
}

func (p *reader) compare() (*Node, error) {
	n, err := p.sum()
	if err != nil {
		return nil, err
	}
	if op, ok := p.take("=", "!=", "<", "<=", ">", ">="); ok {
		r, err := p.sum()
		return &Node{Op: op, Args: []*Node{n, r}}, err
	}
	if _, ok := p.take("in"); ok {
		if _, ok := p.take("("); !ok {
			return nil, Problem("Write a list in brackets after “in”: in (\"a\", \"b\").")
		}
		l, err := p.list()
		return &Node{Op: "in", Args: append([]*Node{n}, l...)}, err
	}
	return n, nil
}
func (p *reader) sum() (*Node, error)     { return p.chain(p.product, "+", "-") }
func (p *reader) product() (*Node, error) { return p.chain(p.unary, "*", "/") }

func (p *reader) unary() (*Node, error) {
	if _, ok := p.take("-"); ok {
		n, err := p.atom()
		return &Node{Op: "neg", Args: []*Node{n}}, err
	}
	return p.atom()
}

func (p *reader) list() ([]*Node, error) {
	out := []*Node{}
	for {
		n, err := p.or()
		if err != nil {
			return nil, err
		}
		out = append(out, n)
		if _, ok := p.take(")"); ok {
			return out, nil
		}
		if _, ok := p.take(","); !ok {
			return nil, Problem("A closing bracket is missing.")
		}
	}
}

func (p *reader) atom() (*Node, error) {
	if s, ok := p.take("num"); ok {
		lit, u := s, ""
		if x, ok := p.take("unit"); ok {
			u = x
			lit += " " + Pretty(x)
		}
		unit, err := ParseUnit(u)
		if err != nil {
			return nil, err
		}
		v, err := Number(s, unit)
		return &Node{Op: "num", Val: v, Lit: lit}, err
	}
	if s, ok := p.take("text"); ok {
		return &Node{Op: "text", Val: Str(s)}, nil
	}
	if s, ok := p.take("yes", "no"); ok {
		return &Node{Op: "bool", Val: Truth(s == "yes")}, nil
	}
	if _, ok := p.take("("); ok {
		n, err := p.or()
		if err != nil {
			return nil, err
		}
		if _, ok := p.take(")"); !ok {
			return nil, Problem("A closing bracket is missing.")
		}
		return n, nil
	}
	if s, ok := p.take("word"); ok {
		if _, ok := p.take("."); ok {
			c, ok := p.take("word")
			if !ok {
				return nil, Problem("Write the name of a column after “" + s + ".”.")
			}
			return &Node{Op: "col", Tab: s, Name: c}, nil
		}
		if _, ok := p.take("("); ok {
			if functions[s] == nil {
				return nil, Problem("There is no function “" + s + "”.")
			}
			a, err := p.list()
			if err != nil {
				return nil, err
			}
			f := functions[s]
			if len(a) < f.min || len(a) > f.max {
				return nil, Problem("Use it like this: " + f.use)
			}
			return &Node{Op: "call", Name: s, Args: a}, nil
		}
		return &Node{Op: "name", Name: s}, nil
	}
	if p.i < len(p.t) {
		return nil, Problem("Something is missing before “" + p.t[p.i].text + "”.")
	}
	return nil, Problem("The formula ends too early.")
}

// Names returns the names and the tables that an expression uses.
func (n *Node) Names() (names, tables []string) {
	seen := map[string]bool{}
	var walk func(*Node)
	walk = func(n *Node) {
		if n == nil {
			return
		}
		if n.Op == "name" && !seen["n"+n.Name] {
			seen["n"+n.Name] = true
			names = append(names, n.Name)
		}
		if n.Op == "col" && !seen["t"+n.Tab] {
			seen["t"+n.Tab] = true
			tables = append(tables, n.Tab)
		}
		for _, a := range n.Args {
			walk(a)
		}
	}
	walk(n)
	return names, tables
}
