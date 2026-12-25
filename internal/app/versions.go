package app

import (
	"encoding/json"
	"fmt"
	"net/http"
	"slices"

	"github.com/imranbru99/agentgpt-alternative-source-code/internal/goal"
	"github.com/imranbru99/agentgpt-alternative-source-code/internal/platform"
)

func (s *service) versionRoutes() {
	a := s.a
	a.Member("GET /app/pages/{id}/examples", "viewer", func(c *ctx) error {
		d, err := s.load(c.WSID(), c.ID("id"))
		if err != nil {
			return err
		}
		return c.Render("page_examples", s.base(c, d, "examples"))
	})
	a.Member("GET /app/pages/{id}/versions", "viewer", s.versionList)
	a.Member("POST /app/pages/{id}/publish", "manager", func(c *ctx) error {
		n, err := s.publish(c, c.ID("id"), c.F("mark"), c.F("note"))
		if err != nil {
			return err
		}
		return c.Go(fmt.Sprintf("/app/pages/%d/versions", c.ID("id")), fmt.Sprintf("Version %d is live.", n))
	})
	a.Member("POST /app/pages/{id}/versions/{v}/live", "manager", s.goBack)
	a.Member("POST /app/pages/{id}/versions/{v}/draft", "editor", s.toDraft)
	a.Member("POST /app/pages/{id}/try", "editor", s.try)
	a.Member("GET /app/pages/{id}/file.json", "editor", s.saveFile)
}

// room checks the number of live pages in the plan.
func (s *service) room(c *ctx, id int64) error {
	lim, ok := c.Plan().Limits["pages"]
	if ok && lim >= 0 && s.a.DB.Int("SELECT COUNT(*) FROM pages WHERE workspace_id=? AND status='live' AND id<>?", c.WSID(), id) >= lim {
		return fail("Your plan includes %d live pages. Pause one, or upgrade under Billing.", lim)
	}
	return nil
}

// publish plays all examples and puts the draft in front of visitors when every one of them ends as expected.
// mark is the state that the person has seen. It keeps a change made by somebody else from slipping through.
func (s *service) publish(c *ctx, id int64, mark, note string) (int64, error) {
	mu := &s.edits[uint64(id)%64]
	mu.Lock()
	defer mu.Unlock()
	d, err := s.load(c.WSID(), id)
	if err != nil {
		return 0, err
	}
	if mark != "" && mark != d.mark {
		return 0, fail("The draft, a table or a material was changed since you opened this page. Look at it again before you publish.")
	}
	if !d.dirty && d.row.S("status") == "live" {
		return 0, fail("There is nothing new to publish.")
	}
	reports, _, ok := d.page.RunAll()
	if !d.page.Ready() {
		return 0, fail("The page is not complete yet. Look at the list of open points.")
	}
	if !ok {
		n := 0
		for _, r := range reports {
			if !r.OK {
				n++
			}
		}
		return 0, fail("%d of %d examples did not end as expected. The live version stays as it is.", n, len(reports))
	}
	if err := s.room(c, id); err != nil {
		return 0, err
	}
	n := s.a.DB.Int("SELECT MAX(n) FROM versions WHERE page_id=? AND kind='live'", id) + 1
	v, err := s.a.DB.Insert("versions", Row{"workspace_id": c.WSID(), "page_id": id, "n": n, "kind": "live", "snapshot": pack(d.snap), "mark": d.mark, "note": platform.Trunc(200, note), "report": pack(reports), "created_by": c.UID(), "created_at": platform.Now()})
	if err != nil {
		return 0, err
	}
	if _, err := s.a.DB.Run("UPDATE pages SET live_id=?,status='live' WHERE id=?", v, id); err != nil {
		return 0, err
	}
	c.Audit("page.publish", fmt.Sprintf("%s, version %d", d.row.S("name"), n))
	return n, nil
}

func (s *service) versionList(c *ctx) error {
	d, err := s.load(c.WSID(), c.ID("id"))
	if err != nil {
		return err
	}
	b := s.base(c, d, "versions")
	vs, err := s.a.DB.All("SELECT v.id,v.n,v.note,v.report,v.snapshot,v.created_at,COALESCE(u.name,'') AS who FROM versions v LEFT JOIN users u ON u.id=v.created_by WHERE v.page_id=? AND v.kind='live' ORDER BY v.n DESC LIMIT 50", d.row.I("id"))
	if err != nil {
		return err
	}
	for i, v := range vs {
		v["tests"] = int64(len(unpack[[]goal.Report](v.S("report"))))
		if i+1 < len(vs) {
			v["changes"] = differences(unpack[goal.Snapshot](vs[i+1].S("snapshot")), unpack[goal.Snapshot](v.S("snapshot")))
		}
	}
	if d.live != nil && d.dirty {
		if l, _ := s.a.DB.One("SELECT snapshot FROM versions WHERE id=?", d.live.I("id")); l != nil {
			b["Changes"] = differences(unpack[goal.Snapshot](l.S("snapshot")), d.snap)
		}
	}
	b["Versions"] = vs
	return c.Render("page_versions", b)
}

// differences names what is different between two versions.
func differences(a, b goal.Snapshot) []string {
	out := []string{}
	compare := func(what string, x, y map[string]string) {
		names := []string{}
		for k := range y {
			names = append(names, k)
		}
		for k := range x {
			if _, ok := y[k]; !ok {
				names = append(names, k)
			}
		}
		slices.Sort(names)
		for _, k := range names {
			o, had := x[k]
			n, has := y[k]
			label := func(s string) string { return platform.Trunc(70, unpack[struct{ L string }](s).L) }
			switch {
			case !had:
				out = append(out, what+" “"+label(n)+"” added")
			case !has:
				out = append(out, what+" “"+label(o)+"” removed")
			case o != n:
				out = append(out, what+" “"+label(n)+"” changed")
			}
		}
	}
	item := func(label string, v any) string { return pack(struct{ L, M string }{label, goal.Mark(v)}) }
	sets := func(s goal.Snapshot) []map[string]string {
		m := make([]map[string]string, 8)
		for i := range m {
			m[i] = map[string]string{}
		}
		for _, x := range s.Def.Goals {
			m[0][x.Key] = item(x.Label, x)
		}
		for _, x := range s.Def.Steps {
			m[1][x.Key] = item(x.Title, x)
		}
		for _, x := range s.Def.Questions {
			m[2][x.Key] = item(x.Label, x)
		}
		for _, x := range s.Def.Sums {
			m[3][x.Key] = item(x.Label, x)
		}
		for _, x := range s.Def.Parts {
			m[4][x.Key] = item(x.Title, x)
		}
		for _, x := range s.Def.Examples {
			m[5][x.Key] = item(x.Name, x)
		}
		for _, x := range s.Tables {
			m[6][x.Key] = item(x.Name, x)
		}
		for _, x := range s.Materials {
			m[7][x.Key] = item(x.Title, x)
		}
		return m
	}
	x, y := sets(a), sets(b)
	for i, w := range []string{"Goal", "Step", "Question", "Value", "Result part", "Example", "Table", "Material"} {
		compare(w, x[i], y[i])
	}
	strip := func(d goal.Def) string {
		d.Goals, d.Steps, d.Questions, d.Sums, d.Parts, d.Examples = nil, nil, nil, nil, nil, nil
		return goal.Mark(d)
	}
	if strip(a.Def) != strip(b.Def) {
		out = append(out, "Settings, languages or colours changed")
	}
	if len(out) == 0 && goal.Mark(a) != goal.Mark(b) {
		out = append(out, "Order changed")
	}
	if len(out) > 12 {
		out = append(out[:12], fmt.Sprintf("and %d more", len(out)-12))
	}
	return out
}

func (s *service) liveVersion(c *ctx) (Row, Row, error) {
	p, err := s.a.Record("pages", c.WSID(), c.ID("id"))
	if err != nil {
		return nil, nil, err
	}
	v, err := s.a.DB.One("SELECT * FROM versions WHERE id=? AND page_id=? AND kind='live'", c.ID("v"), p.I("id"))
	if err == nil && v == nil {
		err = platform.ErrNotFound
	}
	return p, v, err
}

func (s *service) goBack(c *ctx) error {
	p, v, err := s.liveVersion(c)
	if err != nil {
		return err
	}
	if err := s.room(c, p.I("id")); err != nil {
		return err
	}
	if _, err := s.a.DB.Run("UPDATE pages SET live_id=?,status='live' WHERE id=?", v.I("id"), p.I("id")); err != nil {
		return err
	}
	c.Audit("page.version", fmt.Sprintf("%s, version %d", p.S("name"), v.I("n")))
	return c.Go(fmt.Sprintf("/app/pages/%d/versions", p.I("id")), fmt.Sprintf("Version %d is live. The draft was not changed.", v.I("n")))
}

func (s *service) toDraft(c *ctx) error {
	_, v, err := s.liveVersion(c)
	if err != nil {
		return err
	}
	old := unpack[goal.Snapshot](v.S("snapshot")).Def
	if _, err = s.change(c, func(d *goal.Def) error {
		if old.HandRole != d.HandRole && !c.Can("manager") {
			old.HandRole = d.HandRole
		}
		*d = old
		return nil
	}); err != nil {
		return err
	}
	return c.Go(fmt.Sprintf("/app/pages/%d", c.ID("id")), fmt.Sprintf("Version %d is the draft now. Tables and materials keep their current content.", v.I("n")))
}

// try makes a trial version of the draft that only people with its address can open.
func (s *service) try(c *ctx) error {
	d, err := s.load(c.WSID(), c.ID("id"))
	if err != nil {
		return err
	}
	if !d.page.Ready() {
		return fail("The page is not complete yet. Look at the list of open points.")
	}
	if s.a.DB.Int("SELECT COUNT(*) FROM versions WHERE page_id=? AND kind='trial'", d.row.I("id")) >= 40 {
		_, _ = s.a.DB.Run("DELETE FROM versions WHERE id IN (SELECT id FROM versions WHERE page_id=? AND kind='trial' ORDER BY id LIMIT 20)", d.row.I("id"))
	}
	t := platform.Token(16)
	if _, err := s.a.DB.Insert("versions", Row{"workspace_id": c.WSID(), "page_id": d.row.I("id"), "n": 0, "kind": "trial", "token": platform.Hash(t), "snapshot": pack(d.snap), "mark": d.mark, "created_by": c.UID(), "created_at": platform.Now()}); err != nil {
		return err
	}
	http.Redirect(c.W, c.R, "/g/try-"+t, http.StatusSeeOther)
	return nil
}

func (s *service) saveFile(c *ctx) error {
	d, err := s.load(c.WSID(), c.ID("id"))
	if err != nil {
		return err
	}
	b, err := json.MarshalIndent(d.snap, "", "  ")
	if err != nil {
		return err
	}
	c.W.Header().Set("Content-Type", "application/json; charset=utf-8")
	c.W.Header().Set("Content-Disposition", `attachment; filename="`+d.row.S("slug")+`.json"`)
	_, err = c.W.Write(b)
	return err
}
