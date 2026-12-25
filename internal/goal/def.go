// Package goal holds the definition of a goal page and everything that follows
// from it without a database: matching a goal, choosing the next question, the
// calculations, the result with its sources, and the examples that test a page.
package goal

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math/big"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/imranbru99/agentgpt-alternative-source-code/internal/calc"
)

// Option is one choice of a question.
type Option struct{ Key, Label string }

// Goal is one kind of wish that belongs to the job of the page.
type Goal struct {
	Key, Label string
	Words      []string          // how people say it
	Set        map[string]string `json:",omitempty"` // answers that are clear from this goal
}

// Step is one part of the plan that the visitor sees.
type Step struct{ Key, Title, When, Finding string }

// Question is asked when its condition holds.
type Question struct {
	Key, Step, Label, Help, Kind, When string // Kind: choice, many, yesno, number, date, text
	Unit, Min, Max                     string
	Options                            []Option `json:",omitempty"`
	From                               string   // table.column that gives the choices
	Optional                           bool
}

// Sum is a calculated value.
type Sum struct {
	Key, Step, Label, Expr, Unit string
	Decimals                     int
	Show                         bool // stands in the plan as a finding
}

// Line is one statement of a part, or one position of an estimate.
type Line struct{ Text, When, Source, Value string }

// Part is one block of the result.
type Part struct {
	Key, Kind, Title, When, Source string // Kind: text, checklist, estimate, table, wording, next
	Lines                          []Line `json:",omitempty"`
	Low, High                      string // keys of the values of an estimate
	Table, Where, Sort, Empty      string
	Columns                        []string `json:",omitempty"`
	Down                           bool
	Limit                          int
	Ask, Fallback                  string
	Materials                      []string `json:",omitempty"`
	Button, Link                   string
}

// Example is an invented visitor. The page goes live only when every example ends as expected.
type Example struct {
	Key, Name, Goal, Want string // Want: fits, unsure, declined
	Answers               map[string]string
	Expect                []string
}

// Look holds the colours of a page.
type Look struct {
	Accent, Paper, Ink string
	Round              int
}

// Def is the whole definition of a page.
type Def struct {
	Title, Intro, Job, Decline, Company string
	Lang                                string
	Langs                               []string
	Texts                               map[string]map[string]string // language, original, translation
	Goals                               []Goal
	Not                                 []string // wishes that do not belong here
	Steps                               []Step
	Questions                           []Question
	Sums                                []Sum
	Parts                               []Part
	Examples                            []Example
	Look                                Look
	Sites                               []string // where the page may be embedded
	KeepDays, HandDays                  int
	PerVisitor, PerDay                  int
	HandPurpose                         string // why contact data is asked for; empty switches the hand-over off
	HandRole                            string // lowest role that sees hand-overs: manager or editor
	Mail                                bool   // visitors may have the result sent to them
}

// Material is a text of the company that results may use as their source.
type Material struct{ Key, Title, Text, Link string }

// RawTable is a table as the company saved it.
type RawTable struct{ Key, Name, CSV string }

// Snapshot is everything a version needs. Later changes to tables and materials do not reach it.
type Snapshot struct {
	Def       Def
	Tables    []RawTable
	Materials []Material
}

// Issue is something that keeps a page from going live, or a warning.
type Issue struct {
	Where, Kind, Key, Text string
	Warn                   bool
}

// Page is a checked definition that is ready for visitors.
type Page struct {
	Def       Def
	Tables    map[string]*calc.Table
	Materials map[string]Material
	Issues    []Issue
	nodes     map[string]*calc.Node
	units     map[string]string // unit of a question or value for showing
	places    map[string]int
	match     *matcher
}

// Limits of a definition.
const (
	MaxSteps, MaxQuestions, MaxSums, MaxParts = 12, 60, 100, 40
	MaxGoals, MaxExamples, MaxOptions         = 20, 50, 200
	MaxLines, MaxText                         = 40, 2000
)

var (
	colour = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)
	blank  = regexp.MustCompile(`\{([^{}]*)\}`)
	mail   = regexp.MustCompile(`^[^\s@<>]+@[^\s@<>]+\.[^\s@<>]+$`)
)

// Fresh returns a definition with sensible settings and no content.
func Fresh(title, company string) Def {
	return Def{Title: title, Company: company, Lang: "en", Langs: []string{"en"}, Texts: map[string]map[string]string{},
		Look: Look{Accent: "#2c6e12", Paper: "#ffffff", Ink: "#14180f", Round: 6}, KeepDays: 30, HandDays: 90, PerVisitor: 20, PerDay: 500, HandRole: "manager", Mail: true,
		HandPurpose: "We use your details only to answer this request."}
}

// Site brings an address into the form that browsers compare: scheme, host and port.
func Site(s string) (string, error) {
	s = strings.TrimSpace(s)
	if !strings.Contains(s, "://") {
		s = "https://" + s
	}
	u, err := url.Parse(s)
	if err != nil || u.Scheme != "https" && u.Scheme != "http" || u.User != nil || !hostForm.MatchString(u.Host) || len(u.Host) > 200 {
		return "", calc.Problem("“" + short(s, 60) + "” is not the address of a website. Write it like https://www.example.com.")
	}
	return u.Scheme + "://" + strings.ToLower(u.Host), nil
}

var hostForm = regexp.MustCompile(`^[A-Za-z0-9]([A-Za-z0-9.-]*[A-Za-z0-9])?(:\d{1,5})?$`)

// GoodLink allows web and mail addresses only.
func GoodLink(s string) bool {
	if a, ok := strings.CutPrefix(s, "mailto:"); ok {
		return mail.MatchString(a)
	}
	u, err := url.Parse(s)
	return err == nil && (u.Scheme == "https" || u.Scheme == "http") && u.Host != "" && u.User == nil && len(s) < 600
}

func short(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n]) + "…"
}

// Prepare checks a snapshot and makes it ready. Issues lists what is wrong; the page can be used when none of them is an error.
func Prepare(s Snapshot) *Page {
	p := &Page{Def: s.Def, Tables: map[string]*calc.Table{}, Materials: map[string]Material{}, nodes: map[string]*calc.Node{}, units: map[string]string{}, places: map[string]int{}}
	for _, t := range s.Tables {
		tab, err := calc.ReadTable(t.Key, t.Name, t.CSV)
		if err != nil {
			p.issue("Table “"+t.Name+"”", "", "", err.Error())
			continue
		}
		p.Tables[t.Key] = tab
	}
	for _, m := range s.Materials {
		p.Materials[m.Key] = m
	}
	p.check()
	p.match = newMatcher(p)
	return p
}

// Ready reports whether nothing keeps the page from running.
func (p *Page) Ready() bool {
	return !slices.ContainsFunc(p.Issues, func(i Issue) bool { return !i.Warn })
}

func (p *Page) issue(where, kind, key, text string) {
	if len(p.Issues) < 200 {
		p.Issues = append(p.Issues, Issue{Where: where, Kind: kind, Key: key, Text: text})
	}
}

func (p *Page) warn(where, kind, key, text string) {
	if len(p.Issues) < 200 {
		p.Issues = append(p.Issues, Issue{Where: where, Kind: kind, Key: key, Text: text, Warn: true})
	}
}

func (p *Page) question(key string) *Question {
	for i := range p.Def.Questions {
		if p.Def.Questions[i].Key == key {
			return &p.Def.Questions[i]
		}
	}
	return nil
}

// Question finds a question by its short name.
func (p *Page) Question(key string) *Question { return p.question(key) }

func (p *Page) sum(key string) *Sum {
	for i := range p.Def.Sums {
		if p.Def.Sums[i].Key == key {
			return &p.Def.Sums[i]
		}
	}
	return nil
}

// Choices returns the options of a question, from its list or from a table.
func (p *Page) Choices(q *Question) []Option {
	if q.From == "" {
		return q.Options
	}
	tab, col, _ := strings.Cut(q.From, ".")
	if t := p.Tables[tab]; t != nil {
		if i, ok := t.Column(col); ok {
			out := []Option{}
			for _, c := range t.Choices(i) {
				out = append(out, Option{c, c})
			}
			return out
		}
	}
	return nil
}

func (p *Page) typeOf(key string, open map[string]bool) (calc.Type, error) {
	if q := p.question(key); q != nil {
		switch q.Kind {
		case "number":
			u, err := calc.ParseUnit(q.Unit)
			return calc.Type{Kind: calc.Num, Dim: u.Dim}, err
		case "date":
			return calc.Type{Kind: calc.Date}, nil
		case "yesno":
			return calc.Type{Kind: calc.Bool}, nil
		case "text":
			return calc.Type{Kind: calc.Text}, nil
		}
		t := calc.Type{Kind: calc.Text}
		if q.Kind == "many" {
			t.Kind = calc.Many
		}
		for _, o := range p.Choices(q) {
			t.Opts = append(t.Opts, o.Key)
		}
		return t, nil
	}
	v := p.sum(key)
	if v == nil {
		return calc.Type{}, calc.Problem("There is no question or value named “" + short(key, 40) + "”.")
	}
	if open[key] {
		return calc.Type{}, calc.Problem("“" + key + "” depends on itself.")
	}
	n := p.nodes["sum."+key]
	if n == nil {
		return calc.Type{}, calc.Problem("The formula of “" + key + "” has a mistake.")
	}
	open[key] = true
	defer delete(open, key)
	return p.types(open, nil).Infer(n)
}

func (p *Page) types(open map[string]bool, parts map[string]bool) *calc.Types {
	return &calc.Types{Tables: p.Tables, Parts: parts, Name: func(k string) (calc.Type, error) { return p.typeOf(k, open) }}
}

// formula parses an expression, keeps it under id and checks its type.
func (p *Page) formula(id, src string, want calc.Kind, in ...string) (calc.Type, error) {
	n, err := calc.Parse(src)
	if err != nil {
		return calc.Type{}, err
	}
	p.nodes[id] = n
	t, err := p.types(map[string]bool{}, nil).Infer(n, in...)
	if err == nil && want != calc.None && t.Kind != want {
		err = calc.Problem("A condition is needed, such as area > 10 m2, but this is " + t.Kind.String() + ".")
	}
	return t, err
}

// Has reports whether a page asks a language model for wording.
func (p *Page) Has(kind string) bool {
	return slices.ContainsFunc(p.Def.Parts, func(x Part) bool { return x.Kind == kind })
}

func (p *Page) check() {
	d := &p.Def
	page := func(t string) { p.issue("Page", "settings", "", t) }
	long := func(s ...string) bool {
		return slices.ContainsFunc(s, func(x string) bool { return utf8.RuneCountInString(x) > MaxText })
	}
	switch {
	case d.Title == "":
		page("Give the page a title.")
	case d.Job == "":
		page("Say in one sentence which job the page does.")
	case long(d.Title, d.Intro, d.Job, d.Decline, d.HandPurpose):
		page(fmt.Sprintf("A text can have %d characters.", MaxText))
	}
	if !Languages[d.Lang].ok() {
		page("Choose a main language.")
	}
	for _, c := range []string{d.Look.Accent, d.Look.Paper, d.Look.Ink} {
		if !colour.MatchString(c) {
			page("Colours are written like #2c6e12.")
			break
		}
	}
	if contrast(d.Look.Ink, d.Look.Paper) < 4.5 {
		p.warn("Page", "look", "", "The text colour is hard to read on the background. Choose colours that differ more.")
	}
	if contrast(d.Look.Accent, d.Look.Paper) < 3 {
		p.warn("Page", "look", "", "Buttons are hard to see on the background. Choose a stronger colour.")
	}
	if d.KeepDays < 1 || d.KeepDays > 365 || d.HandDays < 1 || d.HandDays > 730 {
		page("Results are kept for 1 to 365 days and hand-overs for 1 to 730 days.")
	}
	if len(d.Goals) == 0 {
		p.issue("Goals", "goal", "", "Add at least one goal that belongs to this page, with the words people use for it.")
	}
	if len(d.Steps) == 0 {
		p.issue("Plan", "step", "", "Add at least one step.")
	}
	if len(d.Parts) == 0 {
		p.issue("Result", "part", "", "Add at least one part to the result.")
	}
	if len(d.Examples) == 0 {
		p.issue("Examples", "example", "", "Add at least one example visitor. A page goes live only after its examples have passed.")
	}
	if len(d.Steps) > MaxSteps || len(d.Questions) > MaxQuestions || len(d.Sums) > MaxSums || len(d.Parts) > MaxParts || len(d.Goals) > MaxGoals || len(d.Examples) > MaxExamples || len(d.Not) > 60 {
		page("The page is too large. Split it into two pages.")
		return
	}
	for _, set := range []struct {
		kind string
		keys []string
	}{
		{"goal", keys(d.Goals, func(g Goal) string { return g.Key })}, {"step", keys(d.Steps, func(g Step) string { return g.Key })}, {"part", keys(d.Parts, func(g Part) string { return g.Key })}, {"example", keys(d.Examples, func(g Example) string { return g.Key })},
		{"question", append(keys(d.Questions, func(g Question) string { return g.Key }), keys(d.Sums, func(g Sum) string { return g.Key })...)},
	} {
		seen := map[string]bool{}
		for _, k := range set.keys {
			good := calc.GoodName
			if set.kind == "question" {
				good = calc.GoodKey
			}
			if err := good(k); err != nil {
				p.issue("“"+short(k, 40)+"”", set.kind, k, err.Error())
			}
			if seen[k] {
				p.issue("“"+short(k, 40)+"”", set.kind, k, "This short name is used twice.")
			}
			seen[k] = true
		}
	}
	for i := range d.Sums { // parse first, so that values can refer to each other in any order
		v := &d.Sums[i]
		if n, err := calc.Parse(v.Expr); err == nil {
			p.nodes["sum."+v.Key] = n
		}
	}
	for i, s := range d.Steps {
		p.places[s.Key] = i
	}
	step := func(where, kind, key, s string) {
		if _, ok := p.places[s]; !ok {
			p.issue(where, kind, key, "Choose the step it belongs to.")
		}
	}
	cond := func(where, kind, key, id, src string) {
		if src == "" {
			return
		}
		if _, err := p.formula(id, src, calc.Bool); err != nil {
			p.issue(where, kind, key, "Condition: "+err.Error())
		}
	}
	for _, q := range d.Questions {
		w := "Question “" + short(q.Label, 60) + "”"
		add := func(t string) { p.issue(w, "question", q.Key, t) }
		if q.Label == "" || long(q.Label, q.Help) {
			add("Write the question.")
		}
		step(w, "question", q.Key, q.Step)
		cond(w, "question", q.Key, "q."+q.Key, q.When)
		switch q.Kind {
		case "choice", "many":
			c := p.Choices(&q)
			if q.From != "" && len(c) == 0 {
				add("The choices come from “" + short(q.From, 60) + "”, but there is no such column. Write it like fronts.front.")
			} else if len(c) < 2 {
				add("Give at least two choices.")
			} else if len(c) > MaxOptions {
				add(fmt.Sprintf("A question can have %d choices.", MaxOptions))
			}
			seen := map[string]bool{}
			for _, o := range c {
				k := strings.ToLower(o.Key)
				if o.Key == "" || o.Label == "" || seen[k] {
					add("Two choices have the same short name, or one is empty.")
					break
				}
				seen[k] = true
			}
		case "number":
			if _, err := calc.ParseUnit(q.Unit); err != nil {
				add(err.Error())
			}
			p.units[q.Key] = q.Unit
			for _, x := range []string{q.Min, q.Max} {
				if x != "" {
					if _, err := calc.Number(x, calc.Unit{Factor: one}); err != nil {
						add("The smallest and largest number are written like 2.5.")
					}
				}
			}
		case "date", "yesno", "text":
		default:
			add("Choose the kind of answer.")
		}
	}
	for _, v := range d.Sums {
		w := "Value “" + short(v.Label, 60) + "”"
		if v.Label == "" {
			p.issue(w, "sum", v.Key, "Give the value a name that visitors understand.")
		}
		step(w, "sum", v.Key, v.Step)
		t, err := p.formula("sum."+v.Key, v.Expr, calc.None)
		if err != nil {
			p.issue(w, "sum", v.Key, err.Error())
			continue
		}
		if t.Kind == calc.Num {
			u, err := calc.ParseUnit(v.Unit)
			if err != nil {
				p.issue(w, "sum", v.Key, err.Error())
			} else if u.Dim != t.Dim {
				p.issue(w, "sum", v.Key, "The formula gives "+t.Dim.String()+", but the unit to show is “"+v.Unit+"”.")
			}
			p.units[v.Key] = v.Unit
		} else if v.Unit != "" {
			p.issue(w, "sum", v.Key, "Only a number can have a unit.")
		}
		if v.Decimals < 0 || v.Decimals > 6 {
			p.issue(w, "sum", v.Key, "Use 0 to 6 decimal places.")
		}
	}
	for _, s := range d.Steps {
		w := "Step “" + short(s.Title, 60) + "”"
		if s.Title == "" {
			p.issue(w, "step", s.Key, "Give the step a title.")
		}
		cond(w, "step", s.Key, "s."+s.Key, s.When)
		p.blanks(w, "step", s.Key, s.Finding)
		if !slices.ContainsFunc(d.Questions, func(q Question) bool { return q.Step == s.Key }) && !slices.ContainsFunc(d.Sums, func(v Sum) bool { return v.Step == s.Key }) {
			p.warn(w, "step", s.Key, "Nothing happens in this step yet.")
		}
	}
	p.checkGoals()
	p.checkLoops()
	for _, x := range d.Parts {
		p.checkPart(x, cond, long)
	}
	p.checkExamples()
	p.checkTexts()
	for _, s := range d.Sites {
		if n, err := Site(s); err != nil || n != s {
			page("“" + short(s, 60) + "” is not the address of a website.")
		}
	}
	if d.HandRole != "manager" && d.HandRole != "editor" {
		page("Choose who sees hand-overs.")
	}
}

// checkLoops finds questions whose condition depends on their own answer.
func (p *Page) checkLoops() {
	state := map[string]int{} // 1: being looked at, 2: fine
	var walk func(string) bool
	walk = func(k string) bool {
		if state[k] != 0 {
			return state[k] == 2
		}
		state[k] = 1
		ids := []string{"sum." + k}
		if q := p.question(k); q != nil {
			ids = []string{"q." + k, "s." + q.Step}
		}
		for _, id := range ids {
			if n := p.nodes[id]; n != nil {
				names, _ := n.Names()
				for _, x := range names {
					if !walk(x) {
						return false
					}
				}
			}
		}
		state[k] = 2
		return true
	}
	for _, q := range p.Def.Questions {
		if !walk(q.Key) {
			p.issue("Question “"+short(q.Label, 60)+"”", "question", q.Key, "Whether it is asked depends on its own answer.")
			return
		}
	}
}

func (p *Page) checkGoals() {
	for _, g := range p.Def.Goals {
		w := "Goal “" + short(g.Label, 60) + "”"
		if g.Label == "" {
			p.issue(w, "goal", g.Key, "Give the goal a name.")
		}
		if len(g.Words) > 60 || slices.ContainsFunc(g.Words, func(s string) bool { return len(s) > 400 }) {
			p.issue(w, "goal", g.Key, "A goal can have 60 wordings with 400 characters each.")
		}
		for k, a := range g.Set {
			q := p.question(k)
			if q == nil {
				p.issue(w, "goal", g.Key, "It answers “"+short(k, 40)+"”, but there is no such question.")
			} else if _, err := p.ReadAnswer(q, []string{a}, "en"); err != nil {
				p.issue(w, "goal", g.Key, "The answer for “"+q.Label+"” does not fit: "+err.Error())
			}
		}
	}
}

func (p *Page) checkPart(x Part, cond func(a, b, c, d, e string), long func(...string) bool) {
	w := "Result part “" + short(x.Title, 60) + "”"
	add := func(t string) { p.issue(w, "part", x.Key, t) }
	if x.Title == "" || long(x.Title, x.Ask, x.Fallback, x.Empty) {
		add("Give the part a title, and keep texts below 2,000 characters.")
	}
	cond(w, "part", x.Key, "p."+x.Key, x.When)
	src := func(s string) {
		if s != "" && p.Materials[s].Key == "" {
			add("The source “" + short(s, 40) + "” is not a published material.")
		}
	}
	src(x.Source)
	val := func(k string) {
		if t, err := p.typeOf(k, map[string]bool{}); err != nil || t.Kind != calc.Num {
			add("“" + short(k, 40) + "” is not a calculated number.")
		}
	}
	if len(x.Lines) > MaxLines {
		add("A part can have 40 lines.")
	}
	for i, l := range x.Lines {
		cond(fmt.Sprintf("%s, line %d", w, i+1), "part", x.Key, fmt.Sprintf("p.%s.%d", x.Key, i), l.When)
		p.blanks(w, "part", x.Key, l.Text)
		src(l.Source)
		if l.Text == "" || long(l.Text) {
			add(fmt.Sprintf("Line %d has no text, or too much.", i+1))
		}
		if x.Kind == "estimate" {
			val(l.Value)
		}
	}
	switch x.Kind {
	case "text", "checklist":
		if len(x.Lines) == 0 {
			add("Write at least one line.")
		}
	case "estimate":
		val(x.Low)
		val(x.High)
		if a, b := p.units[x.Low], p.units[x.High]; a != b {
			add("The lower and the upper total need the same unit.")
		}
	case "table":
		t := p.Tables[x.Table]
		if t == nil {
			add("Choose a table.")
			return
		}
		for _, c := range append(append([]string{}, x.Columns...), x.Sort) {
			if _, ok := t.Column(c); !ok && c != "" {
				add("The table has no column “" + short(c, 40) + "”.")
			}
		}
		if len(x.Columns) == 0 {
			add("Choose the columns to show.")
		}
		if x.Where != "" {
			if _, err := p.formula("p."+x.Key+".where", x.Where, calc.Bool, x.Table); err != nil {
				add("Rows: " + err.Error())
			}
		}
		if x.Limit < 1 || x.Limit > 100 {
			add("Show between 1 and 100 rows.")
		}
	case "wording":
		if x.Ask == "" {
			add("Say what should be explained.")
		}
		if x.Fallback == "" {
			add("Write the text that stands here when no language model is available.")
		}
		p.blanks(w, "part", x.Key, x.Fallback)
		for _, m := range x.Materials {
			src(m)
		}
	case "next":
		if len(x.Lines) == 0 {
			add("Say what the visitor can do next.")
		}
		if x.Link != "" && !GoodLink(x.Link) {
			add("The link must start with https://, http:// or mailto:.")
		}
		if (x.Link == "") != (x.Button == "") {
			add("A button needs both a text and a link.")
		}
	default:
		add("Choose the kind of part.")
	}
}

// blanks checks the names in curly brackets.
func (p *Page) blanks(where, kind, key, text string) {
	for _, m := range blank.FindAllStringSubmatch(text, -1) {
		if p.question(m[1]) == nil && p.sum(m[1]) == nil {
			p.issue(where, kind, key, "“{"+short(m[1], 40)+"}” is not a question or a value.")
		}
	}
}

func (p *Page) checkExamples() {
	parts := map[string]bool{}
	for _, x := range p.Def.Parts {
		parts[x.Key] = true
	}
	for _, e := range p.Def.Examples {
		w := "Example “" + short(e.Name, 60) + "”"
		add := func(t string) { p.issue(w, "example", e.Key, t) }
		if e.Name == "" || e.Goal == "" {
			add("Give the example a name and a goal.")
		}
		if e.Want != "fits" && e.Want != "unsure" && e.Want != "declined" {
			add("Say what should happen with the goal.")
		}
		for k := range e.Answers {
			if p.question(k) == nil {
				add("It answers “" + short(k, 40) + "”, but there is no such question.")
			}
		}
		if len(e.Expect) > 40 {
			add("An example can have 40 expectations.")
		}
		for i, x := range e.Expect {
			n, err := calc.Parse(x)
			if err == nil {
				p.nodes[fmt.Sprintf("e.%s.%d", e.Key, i)] = n
				var t calc.Type
				if t, err = p.types(map[string]bool{}, parts).Infer(n); err == nil && t.Kind != calc.Bool {
					err = calc.Problem("an expectation is true or false, such as total = 4200 EUR")
				}
			}
			if err != nil {
				add("“" + short(x, 80) + "”: " + err.Error())
			}
		}
	}
}

func (p *Page) checkTexts() {
	d := &p.Def
	if !slices.Contains(d.Langs, d.Lang) {
		p.issue("Languages", "languages", "", "The main language must be switched on.")
	}
	for _, l := range d.Langs {
		if !Languages[l].ok() {
			p.issue("Languages", "languages", "", "The language “"+short(l, 10)+"” is not supported.")
			continue
		}
		if l == d.Lang {
			continue
		}
		missing := 0
		for _, s := range p.Strings() {
			t := d.Texts[l][s]
			if t == "" {
				missing++
			} else if !sameBlanks(s, t) {
				p.issue("Languages", "languages", l, Languages[l].Name+": the translation of “"+short(s, 60)+"” must have the same names in curly brackets.")
			}
		}
		if missing > 0 {
			p.warn("Languages", "languages", l, fmt.Sprintf("%s: %d texts are not translated and appear in %s.", Languages[l].Name, missing, Languages[d.Lang].Name))
		}
	}
}

func sameBlanks(a, b string) bool {
	x, y := blank.FindAllString(a, -1), blank.FindAllString(b, -1)
	slices.Sort(x)
	slices.Sort(y)
	return slices.Equal(x, y)
}

// Strings lists the texts of a page that visitors read, in the order in which they appear.
func (p *Page) Strings() []string {
	d := &p.Def
	out, seen := []string{}, map[string]bool{}
	add := func(ss ...string) {
		for _, s := range ss {
			if s = strings.TrimSpace(s); s != "" && !seen[s] {
				seen[s] = true
				out = append(out, s)
			}
		}
	}
	add(d.Title, d.Intro, d.Job)
	for _, g := range d.Goals {
		add(g.Label)
	}
	for _, s := range d.Steps {
		add(s.Title, s.Finding)
	}
	for _, q := range d.Questions {
		add(q.Label, q.Help)
		for _, o := range p.Choices(&q) {
			if q.From == "" || len(out) < 300 {
				add(o.Label)
			}
		}
	}
	for _, v := range d.Sums {
		add(v.Label)
	}
	for _, x := range d.Parts {
		add(x.Title, x.Empty, x.Fallback, x.Button)
		for _, l := range x.Lines {
			add(l.Text)
		}
	}
	add(d.Decline, d.HandPurpose)
	return out
}

// T returns a text of the page in a language.
func (p *Page) T(lang, s string) string {
	if t := p.Def.Texts[lang][strings.TrimSpace(s)]; t != "" && lang != p.Def.Lang {
		return t
	}
	return s
}

func keys[T any](xs []T, f func(T) string) []string {
	out := []string{}
	for _, x := range xs {
		out = append(out, f(x))
	}
	return out
}

func contrast(a, b string) float64 {
	x, y := Bright(a), Bright(b)
	if x < y {
		x, y = y, x
	}
	return (x + .05) / (y + .05)
}

// Bright is the relative luminance of a colour.
func Bright(c string) float64 {
	if !colour.MatchString(c) {
		return 1
	}
	b, _ := hex.DecodeString(c[1:])
	out := 0.0
	for i, w := range []float64{.2126, .7152, .0722} {
		v := float64(b[i]) / 255
		if v <= .03928 {
			v /= 12.92
		} else {
			v = pow24((v + .055) / 1.055)
		}
		out += w * v
	}
	return out
}

// Mark is a short fingerprint of any value.
func Mark(v any) string {
	b, _ := json.Marshal(v)
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:8])
}

var one = big.NewRat(1, 1)
