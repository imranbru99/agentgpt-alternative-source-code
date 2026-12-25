package app

import (
	"encoding/json"
	"fmt"
	"math/big"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/imranbru99/agentgpt-alternative-source-code/internal/calc"
	"github.com/imranbru99/agentgpt-alternative-source-code/internal/goal"
	"github.com/imranbru99/agentgpt-alternative-source-code/internal/platform"
)

var oneRat = big.NewRat(1, 1)

func (s *service) pageRoutes() {
	a := s.a
	a.Member("GET /app/pages", "viewer", s.pageList)
	a.Member("GET /app/start", "editor", func(c *ctx) error {
		return c.Render("page_new", Row{"Title": "New page", "Samples": goal.Samples(c.WS.S("name"))})
	})
	a.Member("POST /app/pages", "editor", s.pageCreate)
	a.Member("GET /app/pages/{id}", "viewer", s.pageShow)
	a.Member("GET /app/pages/{id}/settings", "viewer", s.settings)
	a.Member("POST /app/pages/{id}/settings", "editor", s.saveSettings)
	a.Member("GET /app/pages/{id}/embed", "viewer", s.embed)
	a.Member("GET /app/pages/{id}/languages", "viewer", s.languages)
	a.Member("POST /app/pages/{id}/languages", "editor", s.saveLanguages)
	a.Member("POST /app/pages/{id}/status", "manager", s.setStatus)
	a.Member("POST /app/pages/{id}/delete", "manager", s.pageDelete)
}

// draft is a page with its checked draft.
type draft struct {
	row   Row
	def   goal.Def
	snap  goal.Snapshot
	page  *goal.Page
	mark  string
	live  Row // the published version without its content
	dirty bool
}

func (s *service) load(ws, id int64) (*draft, error) {
	r, err := s.a.Record("pages", ws, id)
	if err != nil {
		return nil, err
	}
	d := &draft{row: r, def: unpack[goal.Def](r.S("draft"))}
	if d.snap, err = s.snapshot(ws, d.def); err != nil {
		return nil, err
	}
	d.page, d.mark = goal.Prepare(d.snap), goal.Mark(d.snap)
	if r.I("live_id") > 0 {
		d.live, _ = s.a.DB.One("SELECT id,n,mark,note,created_at FROM versions WHERE id=?", r.I("live_id"))
	}
	d.dirty = d.live == nil || d.live.S("mark") != d.mark
	return d, nil
}

// base is what the head of every page in the editor shows.
func (s *service) base(c *ctx, d *draft, tab string) Row {
	reports, missed, ok := d.page.RunAll()
	pass := 0
	for _, r := range reports {
		if r.OK {
			pass++
		}
	}
	stop := []goal.Issue{}
	for _, i := range d.page.Issues {
		if !i.Warn {
			stop = append(stop, i)
		}
	}
	return Row{"Title": d.row.S("name"), "R": d.row, "D": d.def, "PG": d.page, "Tab": tab, "Mark": d.mark, "Live": d.live, "Dirty": d.dirty, "Reports": reports, "Missed": missed, "Pass": pass, "Stop": stop, "OK": ok && len(stop) == 0,
		"Write": c.Can("editor"), "Manage": c.Can("manager"), "URL": s.a.Cfg.BaseURL + "/g/" + d.row.S("slug"), "Snap": d.snap, "Lang": goal.Languages[d.def.Lang].Name}
}

func (s *service) pageList(c *ctx) error {
	rs, err := s.a.DB.All("SELECT id,slug,name,status,live_id,draft,updated_at FROM pages WHERE workspace_id=? ORDER BY name", c.WSID())
	if err != nil {
		return err
	}
	return c.Render("pages", Row{"Title": "Goal pages", "Rows": s.cards(c.WSID(), rs), "Write": c.Can("editor")})
}

// cards adds the state and the numbers of the last 30 days to pages.
func (s *service) cards(ws int64, rs []Row) []Row {
	from := time.Now().UTC().AddDate(0, 0, -29).Format("2006-01-02")
	for _, r := range rs {
		n := map[string]int64{}
		cs, _ := s.a.DB.All("SELECT kind,SUM(n) AS n FROM counts WHERE page_id=? AND day>=? GROUP BY kind", r.I("id"), from)
		for _, x := range cs {
			n[x.S("kind")] = x.I("n")
		}
		r["fits"], r["done"], r["handed"], r["declined"] = n["fits"], n["done"], n["handed"], n["declined"]+n["unsure"]
		if d, err := s.load(ws, r.I("id")); err == nil {
			r["dirty"], r["issues"] = d.dirty, 0
			_, _, ok := d.page.RunAll()
			if !d.page.Ready() || !ok {
				r["issues"] = 1
			}
			r["accent"] = d.def.Look.Accent
			r["job"] = d.def.Job
		}
	}
	return rs
}

var slugForm = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

func (s *service) freeSlug(want string) string {
	want = strings.Trim(platform.Trunc(50, platform.Slug(want)), "-…")
	if !slugForm.MatchString(want) || want == "try" || strings.HasPrefix(want, "try-") {
		want = "page"
	}
	for i := 1; ; i++ {
		k := want
		if i > 1 {
			k = fmt.Sprintf("%s-%d", want, i)
		}
		if i > 50 {
			k = want + "-" + platform.Token(4)
		}
		if s.a.DB.Int("SELECT COUNT(*) FROM pages WHERE slug=?", k) == 0 {
			return k
		}
	}
}

// addPage stores a page together with its tables and materials. Things with the same name and content are used again,
// and a sample also accepts a table or material that the company has changed since.
func (s *service) addPage(ws, uid int64, slug string, snap goal.Snapshot, sample bool) (int64, error) {
	if s.a.DB.Int("SELECT COUNT(*) FROM pages WHERE workspace_id=?", ws) >= 200 {
		return 0, fail("A workspace can have 200 pages.")
	}
	now := platform.Now()
	for _, t := range snap.Tables {
		if err := calc.GoodKey(t.Key); err != nil {
			return 0, told(err)
		}
		if _, err := calc.ReadTable(t.Key, t.Name, t.CSV); err != nil {
			return 0, fail("Table “%s”: %s", platform.Trunc(60, t.Name), err)
		}
		if r, _ := s.a.DB.One("SELECT csv FROM sheets WHERE workspace_id=? AND short=?", ws, t.Key); r != nil && strings.TrimSpace(r.S("csv")) != strings.TrimSpace(t.CSV) && !(sample && lines(r.S("csv") + "\n")[0] == lines(t.CSV)[0]) {
			return 0, fail("There is another table with the short name “%s”. Rename it first.", t.Key)
		}
	}
	for _, m := range snap.Materials {
		if err := calc.GoodName(m.Key); err != nil {
			return 0, told(err)
		}
		if m.Link != "" && !goal.GoodLink(m.Link) || len(m.Text) > 20000 || len(m.Title) > 200 {
			return 0, fail("The material “%s” cannot be used.", m.Key)
		}
		if r, _ := s.a.DB.One("SELECT text FROM materials WHERE workspace_id=? AND short=?", ws, m.Key); r != nil && !sample && strings.TrimSpace(r.S("text")) != strings.TrimSpace(m.Text) {
			return 0, fail("There is another material with the short name “%s”. Rename it first.", m.Key)
		}
	}
	for _, t := range snap.Tables {
		if _, err := s.a.DB.Run("INSERT INTO sheets(workspace_id,created_by,created_at,updated_at,name,short,csv) VALUES(?,?,?,?,?,?,?) ON CONFLICT DO NOTHING", ws, uid, now, now, t.Name, t.Key, strings.TrimSpace(t.CSV)); err != nil {
			return 0, err
		}
	}
	for _, m := range snap.Materials {
		if _, err := s.a.DB.Run("INSERT INTO materials(workspace_id,created_by,created_at,updated_at,name,short,status,text,link) VALUES(?,?,?,?,?,?,'ready',?,?) ON CONFLICT DO NOTHING", ws, uid, now, now, m.Title, m.Key, m.Text, m.Link); err != nil {
			return 0, err
		}
	}
	d := &snap.Def
	if d.HandRole != "editor" {
		d.HandRole = "manager"
	}
	return s.a.DB.Insert("pages", Row{"workspace_id": ws, "slug": s.freeSlug(slug), "name": platform.Trunc(100, d.Title), "draft": pack(d), "hand_role": d.HandRole, "created_by": uid, "created_at": now, "updated_at": now})
}

func (s *service) pageCreate(c *ctx) error {
	kind := c.F("kind")
	var snap goal.Snapshot
	slug := c.F("title")
	switch {
	case kind == "blank":
		if c.F("title") == "" {
			return fail("Give the page a title.")
		}
		snap = goal.Snapshot{Def: goal.Fresh(platform.Trunc(100, goal.Clean(c.F("title"))), c.WS.S("name"))}
	case kind == "file":
		raw := c.F("file")
		if len(raw) > 2_000_000 {
			return fail("The file is too large.")
		}
		dec := json.NewDecoder(strings.NewReader(raw))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&snap); err != nil || snap.Def.Title == "" {
			return fail("This is not a page file. Use the file that “Save as file” writes.")
		}
		normal(&snap.Def)
		if p := goal.Prepare(snap); len(p.Def.Questions) > goal.MaxQuestions || len(p.Def.Sums) > goal.MaxSums {
			return fail("The page in this file is too large.")
		}
		slug = snap.Def.Title
	default:
		for _, x := range goal.Samples(c.WS.S("name")) {
			if x.Key == kind {
				snap, slug = x.Snapshot, x.Slug
			}
		}
		if snap.Def.Title == "" {
			return fail("Choose what to start from.")
		}
	}
	id, err := s.addPage(c.WSID(), c.UID(), slug, snap, kind != "file")
	if err != nil {
		return err
	}
	c.Audit("page.create", snap.Def.Title)
	return c.Go(fmt.Sprintf("/app/pages/%d", id), "The page was created. Nobody can see it until it is published.")
}

// normal repairs empty fields of a definition that came from outside.
func normal(d *goal.Def) {
	f := goal.Fresh("", "")
	if d.Texts == nil {
		d.Texts = map[string]map[string]string{}
	}
	if len(d.Langs) == 0 {
		d.Langs = []string{d.Lang}
	}
	if d.PerVisitor < 1 || d.PerVisitor > 1000 {
		d.PerVisitor = f.PerVisitor
	}
	if d.PerDay < 1 || d.PerDay > 100000 {
		d.PerDay = f.PerDay
	}
	for i := range d.Examples {
		if d.Examples[i].Answers == nil {
			d.Examples[i].Answers = map[string]string{}
		}
	}
}

func (s *service) pageShow(c *ctx) error {
	d, err := s.load(c.WSID(), c.ID("id"))
	if err != nil {
		return err
	}
	return c.Render("page_plan", s.base(c, d, "plan"))
}

// change applies fn to the draft. Two people who save at the same moment do not overwrite each other.
func (s *service) change(c *ctx, fn func(d *goal.Def) error) (*goal.Def, error) {
	id := c.ID("id")
	mu := &s.edits[uint64(id)%64]
	mu.Lock()
	defer mu.Unlock()
	r, err := s.a.Record("pages", c.WSID(), id)
	if err != nil {
		return nil, err
	}
	d := unpack[goal.Def](r.S("draft"))
	if d.Texts == nil {
		d.Texts = map[string]map[string]string{}
	}
	if err := fn(&d); err != nil {
		return nil, err
	}
	text := pack(d)
	if len(text) > 900_000 {
		return nil, fail("The page is too large. Split it into two pages.")
	}
	_, err = s.a.DB.Run("UPDATE pages SET draft=?,name=?,hand_role=?,updated_at=? WHERE id=? AND workspace_id=?", text, platform.Trunc(100, d.Title), d.HandRole, platform.Now(), id, c.WSID())
	return &d, err
}

func (s *service) settings(c *ctx) error {
	d, err := s.load(c.WSID(), c.ID("id"))
	if err != nil {
		return err
	}
	return c.Render("page_settings", s.base(c, d, "settings"))
}

func lines(s string) []string {
	out := []string{}
	for _, l := range strings.Split(strings.ReplaceAll(s, "\r", ""), "\n") {
		if l = strings.TrimSpace(l); l != "" {
			out = append(out, l)
		}
	}
	return out
}

func number(c *ctx, name string, low, high int) (int, error) {
	n, err := strconv.Atoi(c.F(name))
	if err != nil || n < low || n > high {
		return 0, fail("Enter a number from %d to %d for “%s”.", low, high, strings.ReplaceAll(name, "_", " "))
	}
	return n, nil
}

func (s *service) saveSettings(c *ctx) error {
	id := c.ID("id")
	old, err := s.a.Record("pages", c.WSID(), id)
	if err != nil {
		return err
	}
	slug := strings.ToLower(c.F("slug"))
	if !slugForm.MatchString(slug) || len(slug) < 3 || len(slug) > 60 || strings.HasPrefix(slug, "try-") {
		return fail("The address has 3 to 60 small letters, digits and hyphens.")
	}
	if slug != old.S("slug") && !c.Can("manager") {
		return fail("Only a manager can change the address of a page.")
	}
	sites := []string{}
	for _, l := range lines(c.F("sites")) {
		x, err := goal.Site(l)
		if err != nil {
			return told(err)
		}
		if !slices.Contains(sites, x) {
			sites = append(sites, x)
		}
	}
	if len(sites) > 30 {
		return fail("A page can be embedded on 30 websites.")
	}
	_, err = s.change(c, func(d *goal.Def) error {
		for _, f := range []struct {
			to         *int
			name       string
			low, right int
		}{{&d.KeepDays, "keep_days", 1, 365}, {&d.HandDays, "hand_days", 1, 730}, {&d.PerVisitor, "per_visitor", 1, 1000}, {&d.PerDay, "per_day", 1, 100000}, {&d.Look.Round, "round", 0, 30}} {
			n, err := number(c, f.name, f.low, f.right)
			if err != nil {
				return err
			}
			*f.to = n
		}
		for _, x := range []*string{&d.Look.Accent, &d.Look.Paper, &d.Look.Ink} {
			v := c.F(map[*string]string{&d.Look.Accent: "accent", &d.Look.Paper: "paper", &d.Look.Ink: "ink"}[x])
			if !regexp.MustCompile(`^#[0-9a-fA-F]{6}$`).MatchString(v) {
				return fail("Colours are written like #2c6e12.")
			}
			*x = v
		}
		if c.F("title") == "" {
			return fail("Give the page a title.")
		}
		role := c.F("hand_role")
		if role != "manager" && role != "editor" {
			return fail("Choose who sees hand-overs.")
		}
		if role != d.HandRole && !c.Can("manager") {
			return fail("Only a manager can change who sees hand-overs.")
		}
		d.Title, d.Company, d.Intro, d.Job, d.Decline = goal.Clean(c.F("title")), goal.Clean(c.F("company")), goal.Clean(c.F("intro")), goal.Clean(c.F("job")), goal.Clean(c.F("decline"))
		d.Not, d.HandPurpose, d.HandRole, d.Mail, d.Sites = lines(c.F("not")), goal.Clean(c.F("purpose")), role, c.F("mail") == "1", sites
		return nil
	})
	if err != nil {
		return err
	}
	if slug != old.S("slug") {
		if s.a.DB.Int("SELECT COUNT(*) FROM pages WHERE slug=? AND id<>?", slug, id) > 0 {
			return fail("This address is taken. The other settings were saved.")
		}
		if _, err := s.a.DB.Run("UPDATE pages SET slug=? WHERE id=? AND workspace_id=?", slug, id, c.WSID()); err != nil {
			return fail("This address is taken. The other settings were saved.")
		}
		c.Audit("page.address", old.S("slug")+" to "+slug)
	}
	return c.Go(fmt.Sprintf("/app/pages/%d/settings", id), "Saved in the draft. Publish the page to show the change to visitors.")
}

func (s *service) embed(c *ctx) error {
	d, err := s.load(c.WSID(), c.ID("id"))
	if err != nil {
		return err
	}
	b := s.base(c, d, "embed")
	b["Base"] = s.a.Cfg.BaseURL
	if d.live != nil {
		if p, err := s.version(d.live.I("id")); err == nil {
			b["LiveSites"] = p.Def.Sites
		}
	}
	return c.Render("page_embed", b)
}

func (s *service) languages(c *ctx) error {
	d, err := s.load(c.WSID(), c.ID("id"))
	if err != nil {
		return err
	}
	b := s.base(c, d, "languages")
	all := []goal.Language{}
	for _, k := range goal.LanguageKeys {
		all = append(all, goal.Languages[k])
	}
	lang := c.F("lang")
	if !slices.Contains(d.def.Langs, lang) || lang == d.def.Lang {
		lang = ""
		for _, l := range d.def.Langs {
			if l != d.def.Lang {
				lang = l
				break
			}
		}
	}
	b["All"], b["To"], b["Strings"], b["Texts"] = all, goal.Languages[lang], d.page.Strings(), d.def.Texts[lang]
	on := map[string]bool{}
	for _, l := range d.def.Langs {
		on[l] = true
	}
	b["On"] = on
	return c.Render("page_languages", b)
}

func (s *service) saveLanguages(c *ctx) error {
	id, lang := c.ID("id"), c.F("lang")
	_, err := s.change(c, func(d *goal.Def) error {
		if c.F("what") == "which" {
			home := c.F("main")
			if _, ok := goal.Languages[home]; !ok {
				return fail("Choose a main language.")
			}
			d.Lang, d.Langs = home, []string{home}
			for _, l := range c.R.PostForm["on"] {
				if _, ok := goal.Languages[l]; ok && !slices.Contains(d.Langs, l) {
					d.Langs = append(d.Langs, l)
				}
			}
			return nil
		}
		if !slices.Contains(d.Langs, lang) || lang == d.Lang {
			return fail("Switch the language on first.")
		}
		from, to := c.R.PostForm["from"], c.R.PostForm["to"]
		if len(from) != len(to) || len(from) > 600 {
			return fail("The translations could not be read.")
		}
		m := map[string]string{}
		for i := range from {
			if t := goal.Clean(to[i]); t != "" && len(t) < 8000 {
				m[strings.TrimSpace(strings.ReplaceAll(from[i], "\r", ""))] = t
			}
		}
		d.Texts[lang] = m
		return nil
	})
	if err != nil {
		return err
	}
	return c.Go(fmt.Sprintf("/app/pages/%d/languages?lang=%s", id, map[bool]string{true: lang}[goal.Languages[lang].Name != ""]), "Saved in the draft.")
}

func (s *service) setStatus(c *ctx) error {
	r, err := s.a.Record("pages", c.WSID(), c.ID("id"))
	if err != nil {
		return err
	}
	to := map[string]string{"pause": "paused", "resume": "live"}[c.F("do")]
	if to == "" || r.I("live_id") == 0 {
		return fail("Publish the page first.")
	}
	if to == "live" {
		if err := s.room(c, r.I("id")); err != nil {
			return err
		}
	}
	if _, err := s.a.DB.Run("UPDATE pages SET status=? WHERE id=?", to, r.I("id")); err != nil {
		return err
	}
	c.Audit("page."+c.F("do"), r.S("name"))
	return c.Go(fmt.Sprintf("/app/pages/%d", r.I("id")), map[string]string{"paused": "The page is paused. Visitors who had begun can finish.", "live": "The page is live again."}[to])
}

func (s *service) pageDelete(c *ctx) error {
	r, err := s.a.Record("pages", c.WSID(), c.ID("id"))
	if err != nil {
		return err
	}
	if _, err := s.a.DB.Run("DELETE FROM pages WHERE id=? AND workspace_id=?", r.I("id"), c.WSID()); err != nil {
		return err
	}
	c.Audit("page.delete", r.S("name"))
	return c.Go("/app/pages", "The page and everything visitors left there were deleted.")
}

func (s *service) dashboard(c *ctx) (string, Row, error) {
	rs, err := s.a.DB.All("SELECT id,slug,name,status,live_id,draft,updated_at FROM pages WHERE workspace_id=? ORDER BY status<>'live',name", c.WSID())
	if err != nil {
		return "", nil, err
	}
	d := Row{"Title": "Overview", "Rows": s.cards(c.WSID(), rs), "Write": c.Can("editor"), "Manage": c.Can("manager"), "Model": s.model(c.WS).Ready(), "Mail": s.a.Cfg.SMTPHost != "",
		"Goals": s.a.Used(c.WSID(), "goals"), "GoalLimit": c.Plan().Limits["goals"], "Days": s.daily("workspace_id", c.WSID(), "fits", 30)}
	if c.Can("editor") {
		d["Hands"], _ = s.a.DB.All(handFrom+handScope(c)+" AND h.status='new' ORDER BY h.id DESC LIMIT 5", c.WSID())
		d["Misses"], _ = s.a.DB.All("SELECT m.*,p.name AS page_name FROM misses m JOIN pages p ON p.id=m.page_id WHERE m.workspace_id=? ORDER BY m.n DESC,m.id DESC LIMIT 5", c.WSID())
	}
	return "dash", d, nil
}
