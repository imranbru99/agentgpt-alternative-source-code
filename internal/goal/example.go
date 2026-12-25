package goal

import (
	"fmt"
	"slices"
	"strings"

	"github.com/imranbru99/agentgpt-alternative-source-code/internal/calc"
)

// Report says how an example ended.
type Report struct {
	Key, Name string
	OK        bool
	Notes     []string
}

// Run plays one example visitor through the page.
func (p *Page) Run(e Example) (Report, *State) {
	r := Report{Key: e.Key, Name: e.Name}
	bad := func(f string, a ...any) { r.Notes = append(r.Notes, fmt.Sprintf(f, a...)) }
	v := p.Match(e.Goal)
	if v.Kind != e.Want {
		bad("The goal “%s” is %s, expected %s.", short(e.Goal, 80), v.Kind, e.Want)
	}
	if v.Kind != "fits" {
		if len(e.Answers) > 0 && v.Kind == e.Want {
			bad("The goal is %s, so its answers are never used.", v.Kind)
		}
		r.OK = len(r.Notes) == 0
		return r, nil
	}
	a := Answers{}
	set := func(k, raw string) {
		q := p.question(k)
		if q == nil {
			return
		}
		parts := []string{raw}
		if q.Kind == "many" {
			parts = strings.Split(raw, ";")
		}
		x, err := p.ReadAnswer(q, parts, "en")
		if err != nil {
			bad("“%s” cannot be answered with “%s”: %s", q.Label, short(raw, 60), err)
			return
		}
		a[k] = x
	}
	for k, x := range p.Def.Goals[v.Goal].Set {
		set(k, x)
	}
	for k, x := range e.Answers {
		set(k, x)
	}
	s := p.With(a, p.Def.Lang)
	for k := range e.Answers {
		if a[k] != nil && s.Asked(k) == nil {
			bad("“%s” is answered in the example but was not asked.", p.question(k).Label)
		}
	}
	if q := s.Next(); q != nil {
		bad("“%s” is asked, but the example has no answer for it.", q.Label)
	}
	res := s.Result()
	for _, b := range res.Blocks {
		if b.Failed || slices.ContainsFunc(b.Lines, func(l Statement) bool { return l.Failed }) {
			bad("The part “%s” could not be worked out.", b.Title)
		}
	}
	for i := range p.Def.Sums {
		if _, err := s.Get(p.Def.Sums[i].Key); err != nil {
			bad("%s: %s", p.Def.Sums[i].Label, err)
		}
	}
	for i, x := range e.Expect {
		n := p.nodes[fmt.Sprintf("e.%s.%d", e.Key, i)]
		if n == nil {
			bad("“%s” cannot be read.", short(x, 80))
			continue
		}
		got, err := s.env.Eval(n)
		switch {
		case err != nil:
			bad("“%s”: %s", short(x, 80), err)
		case got.Kind == calc.None:
			bad("“%s” is not known in this example.", short(x, 80))
		case !got.Bool:
			bad("“%s” is not true. %s", short(x, 80), s.sides(n))
		}
	}
	r.OK = len(r.Notes) == 0
	return r, s
}

// sides tells the values of a comparison that did not hold.
func (s *State) sides(n *calc.Node) string {
	names, _ := n.Names()
	out := []string{}
	for _, k := range names {
		out = append(out, s.nameOf(k))
	}
	if len(out) == 0 {
		return ""
	}
	return "It is " + strings.Join(out, ", ") + "."
}

// RunAll plays all examples and lists questions and parts that none of them reached.
func (p *Page) RunAll() (out []Report, missed []string, ok bool) {
	ok = true
	asked, shown := map[string]bool{}, map[string]bool{}
	for _, e := range p.Def.Examples {
		r, s := p.Run(e)
		out = append(out, r)
		ok = ok && r.OK
		if s != nil {
			for _, q := range p.Def.Questions {
				if s.Asked(q.Key) != nil {
					asked[q.Key] = true
				}
			}
			for k := range s.parts {
				shown[k] = true
			}
		}
	}
	for _, q := range p.Def.Questions {
		if !asked[q.Key] {
			missed = append(missed, "Question “"+q.Label+"”")
		}
	}
	for _, x := range p.Def.Parts {
		if !shown[x.Key] {
			missed = append(missed, "Result part “"+x.Title+"”")
		}
	}
	return out, missed, ok && len(out) > 0
}
