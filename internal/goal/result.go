package goal

import (
	"fmt"
	"math/big"
	"sort"
	"strings"

	"github.com/imranbru99/agentgpt-alternative-source-code/internal/calc"
)

// Source says where a statement comes from. Kind: material, calc, answer, company, model.
type Source struct{ Kind, Label, Detail, Link string }

// Statement is one sentence, line or cell group of a result.
type Statement struct {
	Segs    []Seg
	Sources []Source
	Failed  bool `json:",omitempty"`
}

// Text returns a statement as plain text.
func (s Statement) Text() string {
	var b strings.Builder
	for _, x := range s.Segs {
		b.WriteString(x.Text)
	}
	return b.String()
}

// Amount is one position of an estimate.
type Amount struct {
	Statement
	Amount string
}

// Block is a finished part of a result.
type Block struct {
	Key, Kind, Title string
	Lines            []Statement `json:",omitempty"`
	Amounts          []Amount    `json:",omitempty"`
	Low, High        string
	Head             []string   `json:",omitempty"`
	Rows             [][]string `json:",omitempty"`
	More             int        `json:",omitempty"` // rows that were left out
	Sources          []Source   `json:",omitempty"`
	Failed           bool       `json:",omitempty"`
	Button, Link     string
}

// Result is what the visitor takes away.
type Result struct {
	Blocks   []Block
	Failures int
}

const maxDetail = 900

func (s *State) material(key string) (Source, bool) {
	m, ok := s.p.Materials[key]
	return Source{"material", m.Title, short(m.Text, maxDetail), m.Link}, ok && key != ""
}

// nameOf names a question or value inside of an explanation, together with its value.
func (s *State) nameOf(key string) string {
	if q := s.p.question(key); q != nil {
		if s.Asked(key) != nil && len(s.Ans[key]) > 0 {
			return s.p.T(s.Lang, q.Label) + " [" + s.ShowAnswer(q) + "]"
		}
		return s.p.T(s.Lang, q.Label)
	}
	if v := s.p.sum(key); v != nil {
		if t, ok, _ := s.showSum(v); ok {
			return s.p.T(s.Lang, v.Label) + " [" + t + "]"
		}
		return s.p.T(s.Lang, v.Label)
	}
	return key
}

func (s *State) calcSource(key string) Source {
	v := s.p.sum(key)
	n := s.p.nodes["sum."+key]
	t, _, _ := s.showSum(v)
	return Source{Kind: "calc", Label: s.p.T(s.Lang, v.Label), Detail: short(n.Explain(s.nameOf, s.p.Tables, s.Lang), maxDetail) + " = " + t}
}

// sources collects where the parts of a text come from.
func (s *State) sources(text, material string) []Source {
	out := []Source{}
	if m, ok := s.material(material); ok {
		out = append(out, m)
	}
	seen := map[string]bool{}
	for _, m := range blank.FindAllStringSubmatch(text, -1) {
		if seen[m[1]] {
			continue
		}
		seen[m[1]] = true
		if q := s.p.question(m[1]); q != nil {
			out = append(out, Source{Kind: "answer", Label: s.p.T(s.Lang, q.Label), Detail: s.ShowAnswer(q)})
		} else {
			out = append(out, s.calcSource(m[1]))
		}
	}
	if len(out) == 0 {
		out = append(out, Source{Kind: "company", Label: s.p.Def.Company})
	}
	return out
}

func (s *State) failed() Statement {
	return Statement{Segs: []Seg{{Say(s.Lang, "failed"), ""}}, Failed: true}
}

func (s *State) lines(x Part) ([]Statement, int) {
	out, bad := []Statement{}, 0
	for i, l := range x.Lines {
		on, err := s.holds(fmt.Sprintf("p.%s.%d", x.Key, i))
		if err == nil && !(on.Kind == calc.Bool && on.Bool) {
			continue
		}
		segs, ok, err2 := s.fill(l.Text)
		if err != nil || err2 != nil {
			out, bad = append(out, s.failed()), bad+1
			continue
		}
		if !ok {
			continue
		}
		src := l.Source
		if src == "" {
			src = x.Source
		}
		out = append(out, Statement{Segs: segs, Sources: s.sources(l.Text, src)})
	}
	return out, bad
}

// Result puts the parts together. What depends on unknown values is left out, what fails says so.
func (s *State) Result() Result {
	var r Result
	s.parts = map[string]bool{}
	for _, x := range s.p.Def.Parts {
		on, err := s.holds("p." + x.Key)
		b := Block{Key: x.Key, Kind: x.Kind, Title: s.p.T(s.Lang, x.Title)}
		if err != nil {
			b.Failed = true
			r.Failures++
		} else if !(on.Kind == calc.Bool && on.Bool) {
			continue
		} else {
			switch x.Kind {
			case "estimate":
				s.estimate(x, &b)
			case "table":
				if !s.grid(x, &b) {
					continue
				}
			case "wording":
				if segs, ok, err := s.fill(x.Fallback); err != nil {
					b.Failed = true
				} else if ok {
					b.Lines = []Statement{{Segs: segs, Sources: s.sources(x.Fallback, x.Source)}}
				}
			default:
				bad := 0
				b.Lines, bad = s.lines(x)
				r.Failures += bad
				b.Button, b.Link = s.p.T(s.Lang, x.Button), x.Link
				if len(b.Lines) == 0 {
					continue
				}
			}
			if b.Failed {
				r.Failures++
			}
		}
		s.parts[x.Key] = true
		r.Blocks = append(r.Blocks, b)
	}
	return r
}

func (s *State) estimate(x Part, b *Block) {
	for i, l := range x.Lines {
		on, err := s.holds(fmt.Sprintf("p.%s.%d", x.Key, i))
		if err == nil && !(on.Kind == calc.Bool && on.Bool) {
			continue
		}
		v := s.p.sum(l.Value)
		q := s.p.question(l.Value)
		segs, ok, err2 := s.fill(l.Text)
		if err != nil || err2 != nil {
			b.Failed = true
			continue
		}
		if !ok {
			continue
		}
		var amount string
		var src []Source
		if m, ok := s.material(l.Source); ok {
			src = append(src, m)
		}
		if v != nil {
			t, known, err := s.showSum(v)
			if err != nil {
				b.Failed = true
				continue
			}
			if !known {
				continue
			}
			amount, src = t, append(src, s.calcSource(l.Value))
		} else if q != nil {
			if len(s.Ans[l.Value]) == 0 {
				continue
			}
			amount, src = s.ShowAnswer(q), append(src, Source{Kind: "answer", Label: s.p.T(s.Lang, q.Label), Detail: s.ShowAnswer(q)})
		}
		b.Amounts = append(b.Amounts, Amount{Statement{Segs: segs, Sources: src}, amount})
	}
	total := func(key string) (string, *big.Rat) {
		x, err := s.Get(key)
		if err != nil || x.Kind != calc.Num {
			b.Failed = true
			return "", nil
		}
		if v := s.p.sum(key); v != nil {
			b.Sources = append(b.Sources, s.calcSource(key))
			return calc.Show(x, v.Unit, v.Decimals, s.Lang), x.Num
		}
		return calc.Show(x, s.p.units[key], -1, s.Lang), x.Num
	}
	low, a := total(x.Low)
	high, c := low, a
	if x.High != x.Low {
		high, c = total(x.High)
	}
	if b.Failed {
		b.Amounts, b.Sources = nil, nil
		return
	}
	if a.Cmp(c) > 0 {
		low, high = high, low
	}
	b.Low, b.High = low, high
	if m, ok := s.material(x.Source); ok {
		b.Sources = append(b.Sources, m)
	}
}

func (s *State) grid(x Part, b *Block) bool {
	t := s.p.Tables[x.Table]
	rows, known, err := s.env.Match(x.Table, s.p.nodes["p."+x.Key+".where"])
	if err != nil {
		b.Failed = true
		return true
	}
	if !known {
		return false
	}
	if i, ok := t.Column(x.Sort); ok {
		sort.SliceStable(rows, func(a, c int) bool {
			v, w := t.Rows[rows[a]][i], t.Rows[rows[c]][i]
			if v.Kind == calc.None || w.Kind == calc.None { // empty cells go last
				return v.Kind != calc.None && w.Kind == calc.None
			}
			less := 0
			if v.Num != nil {
				less = v.Num.Cmp(w.Num)
			} else {
				less = strings.Compare(strings.ToLower(v.Text), strings.ToLower(w.Text))
			}
			if x.Down {
				return less > 0
			}
			return less < 0
		})
	}
	if len(rows) > x.Limit {
		b.More = len(rows) - x.Limit
		rows = rows[:x.Limit]
	}
	for _, c := range x.Columns {
		i, _ := t.Column(c)
		b.Head = append(b.Head, s.p.T(s.Lang, t.Cols[i].Label))
	}
	for _, r := range rows {
		cells := []string{}
		for _, c := range x.Columns {
			i, _ := t.Column(c)
			d := -1
			if _, frac, ok := strings.Cut(t.Raw[r][i], "."); ok && t.Cols[i].Kind == calc.Num {
				d = len(frac)
			}
			text := calc.Show(t.Rows[r][i], t.Cols[i].Unit, d, s.Lang)
			if t.Cols[i].Kind == calc.Text {
				text = s.p.T(s.Lang, text)
			}
			cells = append(cells, text)
		}
		b.Rows = append(b.Rows, cells)
	}
	if len(rows) == 0 {
		text := x.Empty
		if text == "" {
			b.Lines = []Statement{{Segs: []Seg{{Say(s.Lang, "nothing"), ""}}}}
		} else {
			b.Lines = []Statement{{Segs: []Seg{{s.p.T(s.Lang, text), ""}}, Sources: []Source{{Kind: "company", Label: s.p.Def.Company}}}}
		}
	}
	detail := t.Name
	if n := s.p.nodes["p."+x.Key+".where"]; n != nil {
		detail += ": " + n.Explain(s.nameOf, s.p.Tables, s.Lang)
	}
	b.Sources = []Source{{Kind: "material", Label: t.Name, Detail: detail}}
	if m, ok := s.material(x.Source); ok {
		b.Sources = append(b.Sources, m)
	}
	return true
}

// Plain writes a result as text, for mail and for hand-overs. typed says whether the visitor's own words are included.
func (r Result) Plain(lang string, typed bool) string {
	var b strings.Builder
	line := func(st Statement) string {
		var x strings.Builder
		for _, g := range st.Segs {
			if g.Kind == "typed" && !typed {
				x.WriteString("…")
			} else {
				x.WriteString(g.Text)
			}
		}
		return x.String()
	}
	for _, k := range r.Blocks {
		b.WriteString(k.Title + "\n")
		if k.Failed {
			b.WriteString(Say(lang, "failed") + "\n")
		}
		for _, l := range k.Lines {
			b.WriteString("- " + line(l) + "\n")
		}
		for _, a := range k.Amounts {
			b.WriteString("- " + line(a.Statement) + ": " + a.Amount + "\n")
		}
		if k.Low != "" {
			t := k.Low
			if k.High != k.Low {
				t += " – " + k.High
			}
			b.WriteString(Say(lang, "total") + ": " + t + "\n")
		}
		for _, row := range k.Rows {
			p := []string{}
			for i, c := range row {
				p = append(p, k.Head[i]+": "+c)
			}
			b.WriteString("- " + strings.Join(p, "; ") + "\n")
		}
		if k.Link != "" {
			b.WriteString(k.Button + ": " + k.Link + "\n")
		}
		b.WriteString("\n")
	}
	return strings.TrimSpace(b.String())
}
