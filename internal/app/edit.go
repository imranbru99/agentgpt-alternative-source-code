package app

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/imranbru99/agentgpt-alternative-source-code/internal/calc"
	"github.com/imranbru99/agentgpt-alternative-source-code/internal/goal"
	"github.com/imranbru99/agentgpt-alternative-source-code/internal/platform"
)

func (s *service) editRoutes() {
	a := s.a
	a.Member("GET /app/pages/{id}/edit/{kind}/{key}", "viewer", s.item)
	a.Member("POST /app/pages/{id}/edit/{kind}/{key}", "editor", s.saveItem)
	a.Member("POST /app/pages/{id}/move/{kind}/{key}", "editor", s.moveItem)
	a.Member("POST /app/pages/{id}/remove/{kind}/{key}", "editor", s.removeItem)
}

var kinds = map[string]string{"goal": "goal", "step": "step", "question": "question", "sum": "calculated value", "part": "part of the result", "example": "example visitor"}

// at finds an item of the draft. -1 means that there is none.
func at(d *goal.Def, kind, key string) int {
	switch kind {
	case "goal":
		return slices.IndexFunc(d.Goals, func(x goal.Goal) bool { return x.Key == key })
	case "step":
		return slices.IndexFunc(d.Steps, func(x goal.Step) bool { return x.Key == key })
	case "question":
		return slices.IndexFunc(d.Questions, func(x goal.Question) bool { return x.Key == key })
	case "sum":
		return slices.IndexFunc(d.Sums, func(x goal.Sum) bool { return x.Key == key })
	case "part":
		return slices.IndexFunc(d.Parts, func(x goal.Part) bool { return x.Key == key })
	case "example":
		return slices.IndexFunc(d.Examples, func(x goal.Example) bool { return x.Key == key })
	}
	return -1
}

func pick(d *goal.Def, kind string, i int) any {
	switch kind {
	case "goal":
		return d.Goals[i]
	case "step":
		return d.Steps[i]
	case "question":
		return d.Questions[i]
	case "sum":
		return d.Sums[i]
	case "part":
		return d.Parts[i]
	}
	return d.Examples[i]
}

func pairs(m map[string]string) string {
	out := []string{}
	for _, k := range slices.Sorted(maps.Keys(m)) {
		out = append(out, k+" = "+m[k])
	}
	return strings.Join(out, "\n")
}

func readPairs(s string) (map[string]string, error) {
	out := map[string]string{}
	for _, l := range lines(s) {
		k, v, ok := strings.Cut(l, "=")
		if k = strings.TrimSpace(k); !ok || k == "" {
			return nil, fail("Write one answer per line, like this: wall = 240")
		}
		out[k] = goal.Clean(v)
	}
	return out, nil
}

func (s *service) item(c *ctx) error {
	d, err := s.load(c.WSID(), c.ID("id"))
	if err != nil {
		return err
	}
	kind, key := c.R.PathValue("kind"), c.R.PathValue("key")
	if kinds[kind] == "" {
		return platform.ErrNotFound
	}
	b := s.base(c, d, map[bool]string{true: "examples", false: "plan"}[kind == "example"])
	b["Kind"], b["Key"], b["What"], b["Was"], b["Errors"] = kind, key, kinds[kind], "", []goal.Issue{}
	var x any
	if key == "new" {
		if !c.Can("editor") {
			return platform.ErrForbidden
		}
		x = map[string]any{"goal": goal.Goal{}, "step": goal.Step{}, "question": goal.Question{Kind: "choice", Step: c.F("step")}, "sum": goal.Sum{Step: c.F("step"), Show: true}, "part": goal.Part{Kind: "text", Limit: 10}, "example": goal.Example{Want: "fits"}}[kind]
	} else {
		i := at(&d.def, kind, key)
		if i < 0 {
			return platform.ErrNotFound
		}
		x = pick(&d.def, kind, i)
		b["Was"] = goal.Mark(x)
		mine := []goal.Issue{}
		for _, e := range d.page.Issues {
			if e.Kind == kind && e.Key == key {
				mine = append(mine, e)
			}
		}
		b["Errors"] = mine
	}
	b["X"] = x
	switch v := x.(type) {
	case goal.Goal:
		b["Words"], b["Set"] = strings.Join(v.Words, "\n"), pairs(v.Set)
	case goal.Question:
		o := []string{}
		for _, y := range v.Options {
			o = append(o, y.Key+" | "+y.Label)
		}
		b["Options"] = strings.Join(o, "\n")
	case goal.Part:
		b["Lines"] = append(slices.Clone(v.Lines), goal.Line{})
		b["Columns"] = strings.Join(v.Columns, ", ")
		on := map[string]bool{}
		for _, m := range v.Materials {
			on[m] = true
		}
		b["OnMaterials"] = on
	case goal.Example:
		b["Answers"], b["Expect"] = pairs(v.Answers), strings.Join(v.Expect, "\n")
		for _, r := range b["Reports"].([]goal.Report) {
			if r.Key == key {
				b["Report"] = r
			}
		}
	}
	b["Materials"], _ = s.a.DB.All("SELECT short,name FROM materials WHERE workspace_id=? AND status='ready' ORDER BY name", c.WSID())
	ts, _ := s.a.DB.All("SELECT short,name,csv FROM sheets WHERE workspace_id=? ORDER BY name", c.WSID())
	tables := []*calc.Table{}
	for _, t := range ts {
		if x, err := calc.ReadTable(t.S("short"), t.S("name"), t.S("csv")); err == nil {
			tables = append(tables, x)
		}
	}
	b["Tables"], b["Units"] = tables, calc.UnitNames
	b["Functions"] = calc.FunctionNames()
	return c.Render("item", b)
}

// free makes a short name that is not taken.
func free(d *goal.Def, kind, label string) string {
	k := calc.Key(label)
	if len(k) > 28 {
		k = strings.Trim(k[:28], "_")
	}
	if calc.GoodKey(k) != nil {
		k = strings.Trim(kind+"_"+k, "_")
	}
	taken := func(x string) bool {
		if kind == "question" || kind == "sum" {
			return at(d, "question", x) >= 0 || at(d, "sum", x) >= 0
		}
		return at(d, kind, x) >= 0
	}
	for i := 1; ; i++ {
		x := k
		if i > 1 {
			x = fmt.Sprintf("%s_%d", k, i)
		}
		if !taken(x) {
			return x
		}
	}
}

func (s *service) saveItem(c *ctx) error {
	kind, key := c.R.PathValue("kind"), c.R.PathValue("key")
	if kinds[kind] == "" {
		return platform.ErrNotFound
	}
	c.F("key")
	name := strings.ToLower(c.F("key"))
	if name != "" {
		good := calc.GoodName
		if kind == "question" || kind == "sum" {
			good = calc.GoodKey
		}
		if err := good(name); err != nil {
			return told(err)
		}
	}
	for k, v := range c.R.PostForm {
		if len(k) > 40 || len(v) > 300 {
			return fail("The form has too many fields.")
		}
		for _, x := range v {
			if len(x) > 30000 {
				return fail("A field is too long.")
			}
		}
	}
	_, err := s.change(c, func(d *goal.Def) error {
		i := -1
		if key != "new" {
			if i = at(d, kind, key); i < 0 {
				return platform.ErrNotFound
			}
			if c.F("was") != goal.Mark(pick(d, kind, i)) {
				return fail("Somebody else changed this in the meantime. Open it again, so that nothing gets lost.")
			}
		}
		if name == "" && i >= 0 {
			name = key
		}
		if name == "" {
			name = free(d, kind, c.F("label")+c.F("title")+c.F("name"))
		} else if name != key && (at(d, kind, name) >= 0 || (kind == "question" || kind == "sum") && (at(d, "question", name) >= 0 || at(d, "sum", name) >= 0)) {
			return fail("The short name “%s” is used already.", name)
		}
		return put(c, d, kind, name, i)
	})
	if err != nil {
		return err
	}
	to := fmt.Sprintf("/app/pages/%d", c.ID("id"))
	if kind == "example" {
		return c.Go(to+"/examples", "Saved in the draft.")
	}
	// stay on the item when something is wrong with it
	if d, err := s.load(c.WSID(), c.ID("id")); err == nil && slices.ContainsFunc(d.page.Issues, func(x goal.Issue) bool { return !x.Warn && x.Kind == kind && x.Key == name }) {
		return c.Fail(to+"/edit/"+kind+"/"+name, "Saved in the draft, but something is not right yet.")
	}
	return c.Go(to, "Saved in the draft.")
}

func set[T any](xs *[]T, i int, x T) {
	if i < 0 {
		*xs = append(*xs, x)
	} else {
		(*xs)[i] = x
	}
}

func put(c *ctx, d *goal.Def, kind, key string, i int) error {
	f := func(k string) string { return goal.Clean(c.F(k)) }
	switch kind {
	case "goal":
		a, err := readPairs(c.F("set"))
		if err != nil {
			return err
		}
		set(&d.Goals, i, goal.Goal{Key: key, Label: f("label"), Words: lines(c.F("words")), Set: a})
	case "step":
		set(&d.Steps, i, goal.Step{Key: key, Title: f("title"), When: f("when"), Finding: f("finding")})
	case "question":
		q := goal.Question{Key: key, Step: c.F("step"), Label: f("label"), Help: f("help"), Kind: c.F("kind"), When: f("when"), Optional: c.F("optional") == "1"}
		switch q.Kind {
		case "choice", "many":
			q.From = f("from")
			if q.From == "" {
				for _, l := range lines(c.F("options")) {
					k, label, ok := strings.Cut(l, "|")
					if !ok {
						label = k
						k = calc.Key(k)
						if k == "" {
							k = fmt.Sprintf("choice%d", len(q.Options)+1)
						}
					}
					q.Options = append(q.Options, goal.Option{Key: goal.Clean(k), Label: goal.Clean(label)})
				}
			}
		case "number":
			q.Unit, q.Min, q.Max = f("unit"), f("min"), f("max")
		}
		set(&d.Questions, i, q)
	case "sum":
		n := 0
		if c.F("decimals") != "" {
			var err error
			if n, err = number(c, "decimals", 0, 6); err != nil {
				return err
			}
		}
		set(&d.Sums, i, goal.Sum{Key: key, Step: c.F("step"), Label: f("label"), Expr: f("expr"), Unit: f("unit"), Decimals: n, Show: c.F("show") == "1"})
	case "part":
		p := goal.Part{Key: key, Kind: c.F("kind"), Title: f("title"), When: f("when"), Source: c.F("source")}
		if p.Kind != "table" && p.Kind != "wording" {
			t, w, src, v := c.R.PostForm["line_text"], c.R.PostForm["line_when"], c.R.PostForm["line_source"], c.R.PostForm["line_value"]
			if len(w) != len(t) || len(src) != len(t) || len(v) != len(t) {
				return fail("The lines could not be read.")
			}
			for j := range t {
				if goal.Clean(t[j]) != "" {
					p.Lines = append(p.Lines, goal.Line{Text: goal.Clean(t[j]), When: goal.Clean(w[j]), Source: strings.TrimSpace(src[j]), Value: map[bool]string{true: strings.TrimSpace(v[j])}[p.Kind == "estimate"]})
				}
			}
		}
		switch p.Kind {
		case "estimate":
			p.Low, p.High = c.F("low"), c.F("high")
		case "table":
			p.Table, p.Where, p.Sort, p.Empty, p.Down = c.F("table"), f("where"), c.F("sort"), f("empty"), c.F("down") == "1"
			for _, x := range strings.Split(c.F("columns"), ",") {
				if x = strings.TrimSpace(x); x != "" {
					p.Columns = append(p.Columns, x)
				}
			}
			var err error
			if p.Limit, err = number(c, "limit", 1, 100); err != nil {
				return err
			}
		case "wording":
			p.Ask, p.Fallback, p.Materials = f("ask"), f("fallback"), c.R.PostForm["materials"]
		case "next":
			p.Button, p.Link = f("button"), f("link")
		}
		set(&d.Parts, i, p)
	case "example":
		a, err := readPairs(c.F("answers"))
		if err != nil {
			return err
		}
		set(&d.Examples, i, goal.Example{Key: key, Name: f("name"), Goal: f("goal"), Want: c.F("want"), Answers: a, Expect: lines(c.F("expect"))})
	}
	return nil
}

func swap[T any](xs []T, i, by int) {
	if j := i + by; j >= 0 && j < len(xs) {
		xs[i], xs[j] = xs[j], xs[i]
	}
}

func (s *service) moveItem(c *ctx) error {
	kind, key := c.R.PathValue("kind"), c.R.PathValue("key")
	by := map[string]int{"up": -1, "down": 1}[c.F("to")]
	_, err := s.change(c, func(d *goal.Def) error {
		i := at(d, kind, key)
		if i < 0 {
			return platform.ErrNotFound
		}
		switch kind {
		case "goal":
			swap(d.Goals, i, by)
		case "step":
			swap(d.Steps, i, by)
		case "question": // among the questions of the same step
			for j := i + by; by != 0 && j >= 0 && j < len(d.Questions); j += by {
				if d.Questions[j].Step == d.Questions[i].Step {
					d.Questions[i], d.Questions[j] = d.Questions[j], d.Questions[i]
					break
				}
			}
		case "sum":
			for j := i + by; by != 0 && j >= 0 && j < len(d.Sums); j += by {
				if d.Sums[j].Step == d.Sums[i].Step {
					d.Sums[i], d.Sums[j] = d.Sums[j], d.Sums[i]
					break
				}
			}
		case "part":
			swap(d.Parts, i, by)
		case "example":
			swap(d.Examples, i, by)
		}
		return nil
	})
	if err != nil {
		return err
	}
	return c.Go(fmt.Sprintf("/app/pages/%d#%s-%s", c.ID("id"), kind, key), "")
}

func (s *service) removeItem(c *ctx) error {
	kind, key := c.R.PathValue("kind"), c.R.PathValue("key")
	_, err := s.change(c, func(d *goal.Def) error {
		i := at(d, kind, key)
		if i < 0 {
			return platform.ErrNotFound
		}
		switch kind {
		case "goal":
			d.Goals = slices.Delete(d.Goals, i, i+1)
		case "step":
			if slices.ContainsFunc(d.Questions, func(q goal.Question) bool { return q.Step == key }) || slices.ContainsFunc(d.Sums, func(q goal.Sum) bool { return q.Step == key }) {
				return fail("Move or remove the questions and values of this step first.")
			}
			d.Steps = slices.Delete(d.Steps, i, i+1)
		case "question":
			d.Questions = slices.Delete(d.Questions, i, i+1)
		case "sum":
			d.Sums = slices.Delete(d.Sums, i, i+1)
		case "part":
			d.Parts = slices.Delete(d.Parts, i, i+1)
		case "example":
			d.Examples = slices.Delete(d.Examples, i, i+1)
		}
		return nil
	})
	if err != nil {
		return err
	}
	to := fmt.Sprintf("/app/pages/%d", c.ID("id"))
	if kind == "example" {
		to += "/examples"
	}
	return c.Go(to, "Removed from the draft.")
}
