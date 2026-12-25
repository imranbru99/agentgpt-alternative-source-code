package app

import (
	"slices"
	"time"

	"github.com/imranbru99/agentgpt-alternative-source-code/internal/goal"
	"github.com/imranbru99/agentgpt-alternative-source-code/internal/platform"
)

func (s *service) numberRoutes() {
	a := s.a
	a.Member("GET /app/pages/{id}/numbers", "viewer", s.numbers)
	a.Member("GET /app/pages/{id}/numbers.csv", "viewer", s.numbersCSV)
	a.Member("GET /app/misses", "editor", s.missList)
	a.Member("POST /app/misses/{id}", "editor", s.missSave)
}

// daily counts one kind per day. column comes from code.
func (s *service) daily(column string, id int64, kind string, days int) []platform.Point {
	m := map[string]int64{}
	rs, _ := s.a.DB.All("SELECT day,SUM(n) AS n FROM counts WHERE "+column+"=? AND kind=? GROUP BY day", id, kind)
	for _, r := range rs {
		m[r.S("day")] = r.I("n")
	}
	out := []platform.Point{}
	for i := days - 1; i >= 0; i-- {
		t := time.Now().UTC().AddDate(0, 0, -i)
		out = append(out, platform.Point{Label: t.Format("2 Jan"), N: m[t.Format("2006-01-02")]})
	}
	return out
}

// Stop tells how many visitors saw a question and went on.
type Stop struct {
	Key, Label          string
	Asked, Left, Answer int64
	Share               int64
}

type figures struct {
	Days  int
	N     map[string]int64
	Stops []Stop
}

func (s *service) figures(page Row, days int) figures {
	f := figures{Days: days, N: map[string]int64{}}
	from := time.Now().UTC().AddDate(0, 0, 1-days).Format("2006-01-02")
	asked, answered := map[string]int64{}, map[string]int64{}
	rs, _ := s.a.DB.All("SELECT kind,key,SUM(n) AS n FROM counts WHERE page_id=? AND day>=? GROUP BY kind,key", page.I("id"), from)
	for _, r := range rs {
		switch r.S("kind") {
		case "asked":
			asked[r.S("key")] = r.I("n")
		case "answered":
			answered[r.S("key")] = r.I("n")
		default:
			f.N[r.S("kind")] += r.I("n")
		}
	}
	d := unpack[goal.Def](page.S("draft"))
	for _, st := range d.Steps {
		for _, q := range d.Questions {
			if n := asked[q.Key]; q.Step == st.Key && n > 0 {
				x := Stop{Key: q.Key, Label: q.Label, Asked: n, Answer: min(n, answered[q.Key])}
				x.Left = n - x.Answer
				x.Share = x.Left * 100 / n
				f.Stops = append(f.Stops, x)
			}
		}
	}
	return f
}

func period(c *ctx) int {
	if d := (Row{"n": c.F("days")}).I("n"); slices.Contains([]int64{7, 30, 90, 365}, d) {
		return int(d)
	}
	return 30
}

func (s *service) numbers(c *ctx) error {
	d, err := s.load(c.WSID(), c.ID("id"))
	if err != nil {
		return err
	}
	b := s.base(c, d, "numbers")
	f := s.figures(d.row, period(c))
	b["F"], b["Chart"], b["Periods"] = f, platform.Bars(s.daily("page_id", d.row.I("id"), "fits", min(f.Days, 60))), []int{7, 30, 90, 365}
	top := int64(1)
	for _, x := range f.Stops {
		top = max(top, x.Asked)
	}
	b["Top"] = top
	if c.Can("editor") {
		b["Misses"], _ = s.a.DB.All("SELECT * FROM misses WHERE page_id=? ORDER BY n DESC,id DESC LIMIT 20", d.row.I("id"))
		b["CallNotes"], _ = s.a.DB.All("SELECT status,note,COUNT(*) AS n FROM calls c WHERE EXISTS(SELECT 1 FROM visits v WHERE v.id=c.visit_id AND v.page_id=?) GROUP BY status,note ORDER BY n DESC", d.row.I("id"))
	}
	return c.Render("page_numbers", b)
}

func (s *service) numbersCSV(c *ctx) error {
	r, err := s.a.Record("pages", c.WSID(), c.ID("id"))
	if err != nil {
		return err
	}
	rs, err := s.a.DB.All("SELECT day,kind,key,n FROM counts WHERE page_id=? ORDER BY day,kind,key", r.I("id"))
	if err != nil {
		return err
	}
	rows := [][]string{}
	for _, x := range rs {
		rows = append(rows, []string{x.S("day"), x.S("kind"), x.S("key"), x.S("n")})
	}
	return table(c, "numbers-"+r.S("slug"), []string{"day", "what", "question", "number"}, rows)
}

func (s *service) missList(c *ctx) error {
	rs, err := s.a.DB.All("SELECT m.*,p.name AS page_name,p.draft FROM misses m JOIN pages p ON p.id=m.page_id WHERE m.workspace_id=? ORDER BY m.n DESC,m.id DESC LIMIT 300", c.WSID())
	if err != nil {
		return err
	}
	for _, r := range rs {
		r["goals"] = unpack[goal.Def](r.S("draft")).Goals
	}
	return c.Render("misses", Row{"Title": "Unanswered goals", "Rows": rs})
}

func (s *service) missSave(c *ctx) error {
	r, err := s.a.Record("misses", c.WSID(), c.ID("id"))
	if err != nil {
		return err
	}
	msg := "Removed from the list."
	if g := c.F("goal"); g != "" {
		c.R.SetPathValue("id", r.S("page_id"))
		_, err := s.change(c, func(d *goal.Def) error {
			if g == "not" {
				d.Not = append(d.Not, r.S("text"))
				return nil
			}
			i := at(d, "goal", g)
			if i < 0 {
				return fail("Choose a goal.")
			}
			d.Goals[i].Words = append(d.Goals[i].Words, r.S("text"))
			return nil
		})
		if err != nil {
			return err
		}
		msg = "The wording was added to the draft. Publish the page to use it."
	}
	if _, err := s.a.DB.Run("DELETE FROM misses WHERE id=?", r.I("id")); err != nil {
		return err
	}
	return c.Go("/app/misses", msg)
}

func (s *service) apiRoutes() {
	a := s.a
	page := func(r Row) Row {
		return Row{"id": r.I("id"), "name": r.S("name"), "status": r.S("status"), "address": a.Cfg.BaseURL + "/g/" + r.S("slug"), "updated_at": r.I("updated_at")}
	}
	a.API("GET /api/v1/pages", "viewer", func(c *ctx) error {
		rs, err := a.DB.All("SELECT * FROM pages WHERE workspace_id=? ORDER BY id", c.WSID())
		if err != nil {
			return err
		}
		out := []Row{}
		for _, r := range rs {
			out = append(out, page(r))
		}
		return c.JSON(200, Row{"data": out})
	})
	a.API("GET /api/v1/pages/{id}", "viewer", func(c *ctx) error {
		d, err := s.load(c.WSID(), c.ID("id"))
		if err != nil {
			return err
		}
		reports, _, ok := d.page.RunAll()
		out := page(d.row)
		out["examples"], out["passes"], out["unpublished_changes"] = reports, ok && d.page.Ready(), d.dirty
		if d.live != nil {
			out["live_version"] = d.live.I("n")
		}
		issues := []string{}
		for _, i := range d.page.Issues {
			if !i.Warn {
				issues = append(issues, i.Where+": "+i.Text)
			}
		}
		out["open_points"] = issues
		return c.JSON(200, out)
	})
	a.API("GET /api/v1/pages/{id}/numbers", "viewer", func(c *ctx) error {
		r, err := a.Record("pages", c.WSID(), c.ID("id"))
		if err != nil {
			return err
		}
		f := s.figures(r, period(c))
		stops := []Row{}
		for _, x := range f.Stops {
			stops = append(stops, Row{"question": x.Key, "asked": x.Asked, "answered": x.Answer})
		}
		return c.JSON(200, Row{"days": f.Days, "totals": f.N, "questions": stops})
	})
	a.API("POST /api/v1/pages/{id}/publish", "editor", func(c *ctx) error {
		if m, _ := a.DB.One("SELECT role FROM members WHERE workspace_id=? AND user_id=?", c.WSID(), c.UID()); m == nil || m.S("role") != "manager" && m.S("role") != "owner" {
			return platform.ErrForbidden
		}
		n, err := s.publish(c, c.ID("id"), "", "Published through the API")
		if err != nil {
			return err
		}
		return c.JSON(200, Row{"version": n})
	})
	hand := func(r Row) Row {
		out := Row{}
		for _, k := range []string{"id", "page_id", "page_name", "status", "name", "email", "phone", "message", "goal", "answers", "result", "consent", "note", "assigned_to", "created_at", "expires_at"} {
			out[k] = r[k]
		}
		return out
	}
	// a key that can write counts as an editor, so it sees only the pages whose hand-overs editors may see
	a.API("GET /api/v1/handovers", "editor", func(c *ctx) error {
		rs, err := a.DB.All(handFrom+handScope(c)+" ORDER BY h.id DESC LIMIT 200", c.WSID())
		if err != nil {
			return err
		}
		out := []Row{}
		for _, r := range rs {
			out = append(out, hand(r))
		}
		return c.JSON(200, Row{"data": out})
	})
	a.API("GET /api/v1/handovers/{id}", "editor", func(c *ctx) error {
		r, err := s.handRow(c)
		if err != nil {
			return err
		}
		return c.JSON(200, hand(r))
	})
	a.API("PATCH /api/v1/handovers/{id}", "editor", func(c *ctx) error {
		r, err := s.handRow(c)
		if err != nil {
			return err
		}
		var in struct{ Status, Note *string }
		if err := decode(c, &in); err != nil {
			return err
		}
		st, note := r.S("status"), r.S("note")
		if in.Status != nil {
			st = *in.Status
		}
		if in.Note != nil {
			note = *in.Note
		}
		if err := s.changeHand(c, r.I("id"), st, note, r.S("assigned_to")); err != nil {
			return err
		}
		r["status"], r["note"] = st, note
		return c.JSON(200, hand(r))
	})
}
