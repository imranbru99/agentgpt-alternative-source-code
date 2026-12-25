package goal

import (
	"fmt"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/imranbru99/agentgpt-alternative-source-code/internal/calc"
)

// Answers holds what a visitor answered. An empty list means that the question was answered with nothing, or skipped.
type Answers map[string][]string

// MaxAnswer is the longest free text of a visitor.
const MaxAnswer = 600

// Clean removes characters that are invisible or change the order of other text.
func Clean(s string) string {
	s = strings.ToValidUTF8(s, "")
	return strings.TrimSpace(strings.Map(func(r rune) rune {
		if r == '\n' || r == '\u200d' || r == '\u200c' {
			return r
		}
		if r == '\t' || r == '\r' {
			return ' '
		}
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) || unicode.Is(unicode.Co, r) {
			return -1
		}
		return r
	}, s))
}

// ReadAnswer checks what a visitor sent for a question and returns its stored form.
func (p *Page) ReadAnswer(q *Question, raw []string, lang string) ([]string, error) {
	say := func(k string, a ...any) error { return calc.Problem(fmt.Sprintf(Say(lang, k), a...)) }
	kept := []string{}
	for _, s := range raw {
		if s = Clean(s); s != "" {
			kept = append(kept, s)
		}
	}
	if q.Kind == "many" {
		opts, out := p.Choices(q), []string{}
		for _, o := range opts {
			if slices.Contains(kept, o.Key) {
				out = append(out, o.Key)
			}
		}
		for _, k := range kept {
			if !slices.Contains(out, k) && k != "-" {
				return nil, say("e_choose")
			}
		}
		if len(kept) == 0 {
			return nil, say("e_choose")
		}
		return out, nil
	}
	if len(kept) == 0 {
		if q.Optional {
			return []string{}, nil
		}
		return nil, say(map[string]string{"number": "e_number", "date": "e_date", "text": "e_text"}[q.Kind] + map[bool]string{true: "e_choose"}[q.Kind == "choice" || q.Kind == "yesno"])
	}
	if len(kept) > 1 {
		return nil, say("e_choose")
	}
	s := kept[0]
	switch q.Kind {
	case "choice":
		for _, o := range p.Choices(q) {
			if o.Key == s {
				return []string{s}, nil
			}
		}
		return nil, say("e_choose")
	case "yesno":
		if s != "yes" && s != "no" {
			return nil, say("e_choose")
		}
		return []string{s}, nil
	case "number":
		n, err := calc.ReadNumber(s, lang)
		if err != nil {
			return nil, say("e_number")
		}
		plain := calc.Unit{Factor: one}
		v, err := calc.Number(n, plain)
		if err != nil || len(n) > 20 {
			return nil, say("e_number")
		}
		show := func(x string) string {
			b, _ := calc.Number(x, plain)
			t := calc.Show(b, "", -1, lang)
			if q.Unit != "" {
				t += "\u00a0" + calc.Pretty(q.Unit)
			}
			return t
		}
		if b, err := calc.Number(q.Min, plain); err == nil && v.Num.Cmp(b.Num) < 0 {
			return nil, say("e_min", show(q.Min))
		}
		if b, err := calc.Number(q.Max, plain); err == nil && v.Num.Cmp(b.Num) > 0 {
			return nil, say("e_max", show(q.Max))
		}
		return []string{n}, nil
	case "date":
		if _, err := calc.Day(s); err != nil {
			return nil, say("e_date")
		}
		return []string{s}, nil
	}
	if utf8.RuneCountInString(s) > MaxAnswer {
		return nil, say("e_text")
	}
	return []string{s}, nil
}

type known struct {
	v   calc.Value
	err error
}

// State is a page together with the answers of one visitor.
type State struct {
	p     *Page
	Lang  string
	Ans   Answers
	env   *calc.Env
	memo  map[string]known
	open  map[string]bool
	parts map[string]bool
}

// With puts answers into a page.
func (p *Page) With(a Answers, lang string) *State {
	if !Languages[lang].ok() || !slices.Contains(p.Def.Langs, lang) {
		lang = p.Def.Lang
	}
	s := &State{p: p, Lang: lang, Ans: a, memo: map[string]known{}, open: map[string]bool{}}
	s.env = &calc.Env{Tables: p.Tables, Get: s.Get, Shown: func(k string) (bool, error) { return s.parts[k], nil }}
	return s
}

// Get returns the value of a question or a calculation. It is None as long as it is not known.
func (s *State) Get(key string) (calc.Value, error) {
	if k, ok := s.memo[key]; ok {
		return k.v, k.err
	}
	if s.open[key] {
		return calc.Value{}, calc.Problem("“" + key + "” depends on itself.")
	}
	s.open[key] = true
	v, err := s.work(key)
	delete(s.open, key)
	s.memo[key] = known{v, err}
	return v, err
}

func (s *State) work(key string) (calc.Value, error) {
	if q := s.p.question(key); q != nil {
		a, ok := s.Ans[key]
		if !ok {
			return calc.Value{}, nil
		}
		if on, err := s.asked(q); err != nil || !on {
			return calc.Value{}, err
		}
		if q.Kind == "many" {
			return calc.Value{Kind: calc.Many, Many: a}, nil
		}
		if len(a) == 0 {
			return calc.Value{}, nil
		}
		switch q.Kind {
		case "number":
			u, err := calc.ParseUnit(q.Unit)
			if err != nil {
				return calc.Value{}, err
			}
			return calc.Number(a[0], u)
		case "date":
			return calc.Day(a[0])
		case "yesno":
			return calc.Truth(a[0] == "yes"), nil
		}
		return calc.Str(a[0]), nil
	}
	n := s.p.nodes["sum."+key]
	if n == nil {
		return calc.Value{}, calc.Problem("There is no value “" + key + "”.")
	}
	return s.env.Eval(n)
}

// holds evaluates a stored condition. No condition means yes.
func (s *State) holds(id string) (calc.Value, error) {
	n := s.p.nodes[id]
	if n == nil {
		return calc.Truth(true), nil
	}
	return s.env.Eval(n)
}

func (s *State) asked(q *Question) (bool, error) {
	for _, id := range []string{"s." + q.Step, "q." + q.Key} {
		v, err := s.holds(id)
		if err != nil || v.Kind != calc.Bool || !v.Bool {
			return false, err
		}
	}
	return true, nil
}

// inOrder lists the questions in the order of the plan.
func (p *Page) inOrder() []*Question {
	out := []*Question{}
	for _, st := range p.Def.Steps {
		for i := range p.Def.Questions {
			if p.Def.Questions[i].Step == st.Key {
				out = append(out, &p.Def.Questions[i])
			}
		}
	}
	return out
}

// Next returns the next open question, or nil when everything is answered.
func (s *State) Next() *Question {
	for _, q := range s.p.inOrder() {
		if _, ok := s.Ans[q.Key]; ok {
			continue
		}
		if on, _ := s.asked(q); on {
			return q
		}
	}
	return nil
}

// Prune drops answers to questions that are no longer asked, so that nothing is kept without a use.
func (s *State) Prune() Answers {
	out := Answers{}
	for k, a := range s.Ans {
		if q := s.p.question(k); q != nil {
			if on, _ := s.asked(q); on {
				out[k] = a
			}
		}
	}
	return out
}

// Asked reports whether a question is part of this visit.
func (s *State) Asked(key string) *Question {
	if q := s.p.question(key); q != nil {
		if on, _ := s.asked(q); on {
			return q
		}
	}
	return nil
}

// ShowAnswer writes a stored answer for reading.
func (s *State) ShowAnswer(q *Question) string {
	a := s.Ans[q.Key]
	if len(a) == 0 {
		if q.Kind == "many" {
			return Say(s.Lang, "none")
		}
		return "–"
	}
	switch q.Kind {
	case "choice", "many":
		out := []string{}
		for _, o := range s.p.Choices(q) {
			if slices.Contains(a, o.Key) {
				out = append(out, s.p.T(s.Lang, o.Label))
			}
		}
		return strings.Join(out, ", ")
	case "yesno":
		return Say(s.Lang, a[0])
	case "number":
		v, _ := s.Get(q.Key)
		return calc.Show(v, q.Unit, -1, s.Lang)
	}
	return a[0]
}

func (s *State) showSum(v *Sum) (string, bool, error) {
	x, err := s.Get(v.Key)
	if err != nil || x.Kind == calc.None {
		return "", false, err
	}
	if x.Kind == calc.Bool {
		return Say(s.Lang, map[bool]string{true: "yes", false: "no"}[x.Bool]), true, nil
	}
	return calc.Show(x, v.Unit, v.Decimals, s.Lang), true, nil
}

// Found is a calculated value in the plan.
type Found struct {
	Label, Text string
	Failed      bool
}

// Reply is an answered question in the plan.
type Reply struct {
	Key, Label, Text string
	Typed            bool // the visitor's own words
}

// PlanStep is one step as the visitor sees it.
type PlanStep struct {
	Title, Status string // Status: done, now, later, maybe
	Finding       []Seg
	Replies       []Reply
	Found         []Found
}

// Plan describes the way to the result. Steps that do not apply are left out.
func (s *State) Plan() []PlanStep {
	next := s.Next()
	out := []PlanStep{}
	past := next != nil
	for _, st := range s.p.Def.Steps {
		x := PlanStep{Title: s.p.T(s.Lang, st.Title), Status: "done"}
		on, err := s.holds("s." + st.Key)
		if err == nil && on.Kind == calc.Bool && !on.Bool {
			continue
		}
		asks, open := false, false
		for i := range s.p.Def.Questions {
			q := &s.p.Def.Questions[i]
			if q.Step != st.Key {
				continue
			}
			asks = true
			if _, ok := s.Ans[q.Key]; ok && s.Asked(q.Key) != nil {
				x.Replies = append(x.Replies, Reply{q.Key, s.p.T(s.Lang, q.Label), s.ShowAnswer(q), q.Kind == "text"})
			}
		}
		for i := range s.p.Def.Sums {
			v := &s.p.Def.Sums[i]
			if v.Step != st.Key {
				continue
			}
			t, ok, err := s.showSum(v)
			switch {
			case err != nil && v.Show:
				x.Found = append(x.Found, Found{s.p.T(s.Lang, v.Label), Say(s.Lang, "failed"), true})
			case ok && v.Show:
				x.Found = append(x.Found, Found{s.p.T(s.Lang, v.Label), t, false})
			case !ok:
				open = true
			}
		}
		switch {
		case next == nil:
			if on.Kind == calc.None && err == nil {
				continue // it was never needed
			}
		case next.Step == st.Key:
			x.Status, past = "now", false
		case !past && (asks || open):
			x.Status = "later"
			if on.Kind == calc.None {
				x.Status = "maybe"
			}
		}
		if x.Status == "done" && st.Finding != "" {
			if segs, ok, _ := s.fill(st.Finding); ok {
				x.Finding = segs
			}
		}
		out = append(out, x)
	}
	return out
}

// Seg is a piece of a sentence. Kind says where it comes from: empty for the text of the company, answer, typed or calc.
type Seg struct{ Text, Kind string }

// fill puts values into the places in curly brackets. ok is false when one of them is not known.
func (s *State) fill(text string) (out []Seg, ok bool, err error) {
	t := s.p.T(s.Lang, text)
	at := 0
	for _, m := range blank.FindAllStringSubmatchIndex(t, -1) {
		if m[0] > at {
			out = append(out, Seg{t[at:m[0]], ""})
		}
		at = m[1]
		key := t[m[2]:m[3]]
		if q := s.p.question(key); q != nil {
			if s.Asked(key) == nil || len(s.Ans[key]) == 0 && q.Kind != "many" {
				return nil, false, nil
			}
			kind := "answer"
			if q.Kind == "text" {
				kind = "typed"
			}
			out = append(out, Seg{s.ShowAnswer(q), kind})
		} else if v := s.p.sum(key); v != nil {
			x, known, err := s.showSum(v)
			if err != nil || !known {
				return nil, false, err
			}
			out = append(out, Seg{x, "calc"})
		}
	}
	if at < len(t) {
		out = append(out, Seg{t[at:], ""})
	}
	return out, true, nil
}
