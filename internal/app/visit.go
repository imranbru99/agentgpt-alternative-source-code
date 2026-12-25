package app

import (
	"fmt"
	"html/template"
	"io/fs"
	"log/slog"
	"net/http"
	"net/mail"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/imranbru99/agentgpt-alternative-source-code/internal/calc"
	"github.com/imranbru99/agentgpt-alternative-source-code/internal/goal"
	"github.com/imranbru99/agentgpt-alternative-source-code/internal/platform"
	"github.com/imranbru99/agentgpt-alternative-source-code/web"
)

func topic(visit int64) string { return fmt.Sprintf("visit:%d", visit) }

func (s *service) visitRoutes() {
	a := s.a
	a.Mux.HandleFunc("GET /embed.js", func(w http.ResponseWriter, r *http.Request) {
		b, _ := fs.ReadFile(web.FS, "static/embed.js")
		w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
		w.Header().Set("Cache-Control", "public, max-age=3600")
		_, _ = w.Write(b)
	})
	s.guest("GET /g/{slug}", s.goalPage)
	s.guest("POST /g/{slug}", s.begin)
	s.guest("POST /g/{slug}/hand", s.handFromPage)
	s.guest("GET /r/{token}", s.visitPage)
	s.guest("GET /r/{token}/live", s.live)
	// somebody reloads or shares the address of a form that was sent
	s.guest("GET /r/{token}/{form}", func(c *ctx) error {
		http.Redirect(c.W, c.R, "/r/"+url.PathEscape(c.R.PathValue("token")), http.StatusSeeOther)
		return nil
	})
	s.guest("GET /g/{slug}/hand", func(c *ctx) error {
		http.Redirect(c.W, c.R, "/g/"+url.PathEscape(c.R.PathValue("slug")), http.StatusSeeOther)
		return nil
	})
	s.guest("POST /r/{token}/answer", s.answer)
	s.guest("POST /r/{token}/lang", s.setLang)
	s.guest("POST /r/{token}/tick", s.tick)
	s.guest("POST /r/{token}/mail", s.sendMail)
	s.guest("POST /r/{token}/hand", s.handFromVisit)
	s.guest("POST /r/{token}/withdraw", s.withdrawFromVisit)
	s.guest("POST /r/{token}/delete", s.erase)
	s.guest("GET /h/{token}", s.handPage)
	s.guest("POST /h/{token}/delete", s.handErase)
}

// guest registers a visitor page. Private links must not reach the log, so errors are written without the address.
func (s *service) guest(pattern string, h func(*ctx) error) {
	s.a.Public(pattern, func(c *ctx) (err error) {
		defer func() {
			if v := recover(); v != nil {
				err = fmt.Errorf("panic: %v", v)
			}
			if err != nil {
				slog.Error("visitor page", "page", pattern, "err", err)
				err = s.plainPage(c, nil, 500, "", "failed", "")
			}
		}()
		return h(c)
	})
}

// frame prepares what every visitor page needs: who may show it in a frame, no caching, the colours and the language.
func (s *service) frame(c *ctx, p *goal.Page, lang string) Row {
	h := c.W.Header()
	allowed := "'self'"
	d := goal.Def{Lang: "en", Langs: []string{"en"}, Look: goal.Look{Accent: "#2c6e12", Paper: "#ffffff", Ink: "#14180f", Round: 6}}
	if p == nil {
		allowed = "*" // the page about an invalid link has no content and no buttons
	} else {
		d = p.Def
		for _, x := range d.Sites {
			if n, err := goal.Site(x); err == nil && n == x {
				allowed += " " + x
			}
		}
	}
	h.Set("Content-Security-Policy", "default-src 'self'; img-src 'self' data:; style-src 'self' 'unsafe-inline'; frame-ancestors "+allowed+"; base-uri 'none'; form-action 'self'")
	h.Set("Referrer-Policy", "same-origin") // a private link never travels to another website
	h.Set("Cache-Control", "no-store")
	h.Set("X-Robots-Tag", "noindex")
	if lang == "" {
		lang = d.Lang
	}
	if p != nil && !slices.Contains(d.Langs, lang) {
		lang = d.Lang
	}
	l, ok := goal.Languages[lang]
	if !ok {
		l = goal.Languages["en"]
	}
	words := map[string]string{}
	for k := range goal.Languages["en"].Words {
		words[k] = goal.Say(l.Key, k)
	}
	langs := []goal.Language{}
	for _, k := range d.Langs {
		langs = append(langs, goal.Languages[k])
	}
	on := "#ffffff"
	if goal.Bright(d.Look.Accent) > .36 {
		on = "#101010"
	}
	style := fmt.Sprintf(":root{--acc:%s;--paper:%s;--ink:%s;--on:%s;--r:%dpx}", d.Look.Accent, d.Look.Paper, d.Look.Ink, on, max(0, min(d.Look.Round, 30)))
	if !styleForm.MatchString(style) {
		style = ""
	}
	return Row{"L": l, "W": words, "Def": d, "Langs": langs, "Style": template.CSS(style), "Company": d.Company, "Embed": false, "Trial": false, "Note": "",
		"P": func(t string) string {
			if p == nil {
				return t
			}
			return p.T(l.Key, t)
		}}
}

var styleForm = regexp.MustCompile(`^:root\{(--[a-z]+:#[0-9a-fA-F]{6};){4}--r:\d+px\}$`)

func (s *service) plainPage(c *ctx, p *goal.Page, code int, lang, title, text string) error {
	d := s.frame(c, p, lang)
	w := d["W"].(map[string]string)
	d["Title"], d["Head"], d["Text"] = w[title], w[title], w[text]
	c.W.WriteHeader(code)
	return c.Render("gone", d)
}

// flood limits how fast one connection can ask for visitor pages.
func (s *service) flood(c *ctx) bool { return s.a.Allow("v:"+visitor(c), 300, time.Minute) }

type place struct {
	page    Row
	version int64
	def     *goal.Page
	trial   bool
	slug    string
}

// find opens a goal page by its address, or a trial run by its private address.
func (s *service) find(slug string) (*place, error) {
	x := &place{slug: slug}
	if t, ok := strings.CutPrefix(slug, "try-"); ok {
		v, err := s.a.DB.One("SELECT id,page_id FROM versions WHERE kind='trial' AND token=? AND token<>'' AND created_at>?", platform.Hash(t), time.Now().Unix()-86400)
		if err != nil || v == nil {
			return nil, platform.ErrNotFound
		}
		x.trial, x.version = true, v.I("id")
		x.page, _ = s.a.DB.One("SELECT * FROM pages WHERE id=?", v.I("page_id"))
	} else {
		x.page, _ = s.a.DB.One("SELECT p.*,w.status AS company_status FROM pages p JOIN workspaces w ON w.id=p.workspace_id WHERE p.slug=? AND p.live_id>0", slug)
		if x.page != nil {
			x.version = x.page.I("live_id")
			if x.page.S("company_status") != "active" {
				x.page["status"] = "paused"
			}
		}
	}
	if x.page == nil {
		return nil, platform.ErrNotFound
	}
	var err error
	x.def, err = s.version(x.version)
	if err == nil && !x.def.Ready() {
		return nil, platform.ErrNotFound
	}
	return x, err
}

func (s *service) stored(d Row, p *goal.Page, ws Row) {
	w := d["W"].(map[string]string)
	d["Stored"] = fmt.Sprintf(w["stored"], p.Def.KeepDays, p.Def.Company)
	d["Agree"] = fmt.Sprintf(w["agree"], p.Def.Company, p.Def.HandDays)
	d["Model"] = p.Has("wording") && ws != nil && s.model(ws).Ready()
}

func (s *service) company(id int64) Row {
	ws, _ := s.a.DB.One("SELECT * FROM workspaces WHERE id=?", id)
	return ws
}

func (s *service) goalPage(c *ctx) error {
	if !s.flood(c) {
		return s.plainPage(c, nil, 429, c.F("lang"), "slow", "slow")
	}
	x, err := s.find(c.R.PathValue("slug"))
	if err != nil {
		return s.plainPage(c, nil, 404, c.F("lang"), "gone", "gonenote")
	}
	return s.showGoal(c, x, 200, "", "")
}

func (s *service) showGoal(c *ctx, x *place, code int, said, problem string) error {
	d := s.frame(c, x.def, c.F("lang"))
	s.stored(d, x.def, s.company(x.page.I("workspace_id")))
	l := d["L"].(goal.Language).Key
	d["Title"], d["Slug"], d["Trial"], d["Embed"], d["Said"], d["Problem"] = x.def.T(l, x.def.Def.Title), x.slug, x.trial, c.F("embed") == "1", said, problem
	if x.page.S("status") == "paused" && !x.trial {
		d["Mode"] = "paused"
		c.W.WriteHeader(code)
		return c.Render("aside", d)
	}
	c.W.WriteHeader(code)
	return c.Render("goal", d)
}

func (s *service) begin(c *ctx) error {
	if !s.flood(c) {
		return s.plainPage(c, nil, 429, c.F("lang"), "slow", "slow")
	}
	x, err := s.find(c.R.PathValue("slug"))
	if err != nil {
		return s.plainPage(c, nil, 404, c.F("lang"), "gone", "gonenote")
	}
	lang := s.frame(c, x.def, c.F("lang"))["L"].(goal.Language).Key
	say := func(k string) string { return goal.Say(lang, k) }
	if x.page.S("status") == "paused" && !x.trial {
		return s.showGoal(c, x, 200, "", "")
	}
	said, pick := goal.Clean(c.F("goal")), c.F("pick")
	if said == "" && pick == "" || utf8.RuneCountInString(said) > 500 {
		return s.showGoal(c, x, 422, platform.Trunc(500, said), say("e_goal"))
	}
	def := x.def.Def
	bucket := "s"
	if pick != "" && c.F("goal") != "" { // the answer to “Is it one of these?” belongs to the same try
		bucket = "p"
	}
	if !x.trial && !s.a.Allow(fmt.Sprintf("%s:%d:%s", bucket, x.page.I("id"), visitor(c)), def.PerVisitor, 24*time.Hour) {
		return s.showGoal(c, x, 429, said, say("full"))
	}
	v := goal.Verdict{Kind: "declined", Goal: -1}
	if pick != "" {
		if i := slices.IndexFunc(def.Goals, func(g goal.Goal) bool { return g.Key == pick }); i >= 0 {
			v = goal.Verdict{Kind: "fits", Goal: i}
			if said == "" {
				said = x.def.T(lang, def.Goals[i].Label)
			}
		}
	} else {
		v = x.def.Match(said)
	}
	if !x.trial {
		if (pick == "" || c.F("goal") == "") && !s.countUpTo(x.page, "start", def.PerDay) {
			return s.showGoal(c, x, 429, said, say("full"))
		}
		if v.Kind != "fits" {
			s.miss(x.page, said, lang, v.Kind, pick == "none")
		}
	}
	if v.Kind != "fits" {
		if !x.trial {
			s.count(x.page, v.Kind, "")
		}
		d := s.frame(c, x.def, lang)
		s.stored(d, x.def, nil)
		d["Title"], d["Slug"], d["Trial"], d["Embed"], d["Said"], d["Mode"] = x.def.T(lang, def.Title), x.slug, x.trial, c.F("embed") == "1", said, v.Kind
		return c.Render("aside", d)
	}
	ws := x.page.I("workspace_id")
	if !x.trial {
		if s.a.Spend(ws, "goals", 1) != nil {
			if s.a.Allow(fmt.Sprintf("used:%d", ws), 1, 24*time.Hour) {
				s.a.NotifyWorkspace(ws, "manager", "Visitors are turned away: the goals of your plan are used up this month", "/app/billing")
			}
			return s.showGoal(c, x, 429, said, say("full"))
		}
		if !s.countUpTo(x.page, "fits", def.PerDay) {
			s.a.Meter(ws, "goals", -1)
			return s.showGoal(c, x, 429, said, say("full"))
		}
	}
	ans, guess := goal.Answers{}, x.def.Guess(said, lang)
	for k, raw := range def.Goals[v.Goal].Set {
		if q := x.def.Question(k); q != nil {
			if y, err := x.def.ReadAnswer(q, strings.Split(raw, ";"), "en"); err == nil {
				ans[k] = y
				delete(guess, k)
			}
		}
	}
	token := platform.Token(20)
	id, err := s.a.DB.Insert("visits", Row{"workspace_id": ws, "page_id": x.page.I("id"), "version_id": x.version, "token": platform.Hash(token), "trial": Row{"x": x.trial}.I("x"), "embed": Row{"x": c.F("embed") == "1"}.I("x"),
		"lang": lang, "goal": said, "goal_key": def.Goals[v.Goal].Key, "answers": pack(ans), "guesses": pack(guess), "created_at": time.Now().Unix(), "expires_at": time.Now().Unix() + 86400})
	if err != nil {
		if !x.trial {
			s.a.Meter(ws, "goals", -1)
		}
		return err
	}
	r, _ := s.a.DB.One("SELECT * FROM visits WHERE id=?", id)
	if err := s.keep(x.page, r, x.def, ans, unpack[map[string]bool]("{}")); err != nil {
		return err
	}
	http.Redirect(c.W, c.R, "/r/"+token, http.StatusSeeOther)
	return nil
}

// miss keeps a goal that the page could not serve, without addresses and numbers that could name a person.
func (s *service) miss(page Row, said, lang, kind string, sure bool) {
	if t := goal.Mask(said); t != "" && (kind == "declined" || sure) {
		if s.a.DB.Int("SELECT COUNT(*) FROM misses WHERE page_id=?", page.I("id")) < 1000 {
			_, _ = s.a.DB.Run("INSERT INTO misses(workspace_id,page_id,text,lang,kind,created_at) VALUES(?,?,?,?,?,?) ON CONFLICT(page_id,text) DO UPDATE SET n=n+1", page.I("workspace_id"), page.I("id"), t, lang, kind, time.Now().Unix())
		}
	}
}

// keep stores answers if nobody else changed the visit in the meantime, counts, and finishes the visit when nothing is open.
func (s *service) keep(page, v Row, p *goal.Page, ans goal.Answers, seen map[string]bool) error {
	st := p.With(ans, v.S("lang"))
	ans = st.Prune()
	st = p.With(ans, v.S("lang"))
	news := []string{}
	mark := func(k string) {
		if !seen[k] {
			seen[k] = true
			news = append(news, k)
		}
	}
	for k := range ans {
		mark("asked." + k)
		mark("answered." + k)
	}
	status, end := "asking", time.Now().Unix()+86400
	next := st.Next()
	if next != nil {
		mark("asked." + next.Key)
	} else {
		status = "done"
		mark("done.")
		if !v.B("trial") {
			end = time.Now().Unix() + int64(p.Def.KeepDays)*86400
		}
		if st.Result().Failures > 0 {
			mark("failed.")
		}
	}
	if v.S("status") == "done" && v.I("expires_at") > time.Now().Unix() {
		end = v.I("expires_at") // changing an answer does not extend the storage
	}
	n, err := s.a.DB.Changed("UPDATE visits SET answers=?,seen=?,status=?,expires_at=?,ticks='{}',rev=rev+1 WHERE id=? AND rev=?", pack(ans), pack(seen), status, end, v.I("id"), v.I("rev"))
	if err != nil {
		return err
	}
	if n == 0 {
		return errTwice
	}
	if !v.B("trial") {
		for _, k := range news {
			kind, key, _ := strings.Cut(k, ".")
			s.count(page, kind, key)
		}
	}
	if status == "done" {
		s.ask(s.company(v.I("workspace_id")), v, st)
	}
	s.a.Hub.Publish(topic(v.I("id")), "change", Row{"rev": v.I("rev") + 1})
	return nil
}

var errTwice = calc.Problem("twice")

type seat struct {
	v, page Row
	p       *goal.Page
	st      *goal.State
	token   string
}

// open loads a visit by its private link. Unknown, expired and deleted links look the same.
func (s *service) open(c *ctx) (*seat, error) {
	if !s.flood(c) {
		return nil, s.plainPage(c, nil, 429, "", "slow", "slow")
	}
	t := c.R.PathValue("token")
	v, err := s.a.DB.One("SELECT * FROM visits WHERE token=? AND expires_at>?", platform.Hash(t), time.Now().Unix())
	if err != nil {
		return nil, err
	}
	var page Row
	if v != nil {
		page, _ = s.a.DB.One("SELECT * FROM pages WHERE id=?", v.I("page_id"))
	}
	if page == nil {
		if !s.a.Allow("miss:"+visitor(c), 40, time.Minute) {
			return nil, s.plainPage(c, nil, 429, "", "slow", "slow")
		}
		return nil, s.plainPage(c, nil, 404, "", "gone", "gonenote")
	}
	p, err := s.version(v.I("version_id"))
	if err != nil {
		return nil, s.plainPage(c, nil, 404, "", "gone", "gonenote")
	}
	return &seat{v: v, page: page, p: p, st: p.With(unpack[goal.Answers](v.S("answers")), v.S("lang")), token: t}, nil
}

func (x *seat) back(c *ctx, note string) error {
	u := "/r/" + x.token
	if note != "" {
		u += "?note=" + url.QueryEscape(note)
	}
	http.Redirect(c.W, c.R, u, http.StatusSeeOther)
	return nil
}

// Shown is a block of the result together with the wording of a model.
type Shown struct {
	goal.Block
	Writing bool
	Words   []goal.Statement
	Tick    map[int]bool
}

func (s *service) visitPage(c *ctx) error {
	x, err := s.open(c)
	if x == nil {
		return err
	}
	note := ""
	if n := c.F("note"); slices.Contains([]string{"twice", "mailed", "handed"}, n) {
		note = goal.Say(x.v.S("lang"), n)
		if n == "handed" {
			note = fmt.Sprintf(note, x.p.Def.Company)
		}
	}
	return s.showVisit(c, x, 200, c.F("edit"), note, "", nil)
}

func (s *service) showVisit(c *ctx, x *seat, code int, edit, note, problem string, typed []string) error {
	lang := x.v.S("lang")
	d := s.frame(c, x.p, lang)
	s.stored(d, x.p, s.company(x.v.I("workspace_id")))
	w := d["W"].(map[string]string)
	d["Title"], d["Token"], d["V"], d["Note"], d["Problem"], d["Trial"], d["Embed"] = x.p.T(lang, x.p.Def.Title), x.token, x.v, note, problem, x.v.B("trial"), x.v.B("embed")
	d["Plan"], d["Mail"], d["Slug"] = x.st.Plan(), x.p.Def.Mail && s.a.Cfg.SMTPHost != "", x.page.S("slug")
	d["Link"], d["Until"] = s.a.Cfg.BaseURL+"/r/"+x.token, fmt.Sprintf(w["linknote"], time.Unix(x.v.I("expires_at"), 0).UTC().Format("2006-01-02"))
	hand, _ := s.a.DB.One("SELECT id,created_at FROM handovers WHERE visit_id=? ORDER BY id DESC LIMIT 1", x.v.I("id"))
	d["Handed"] = hand
	if hand != nil {
		d["HandedText"] = fmt.Sprintf(w["handed"], x.p.Def.Company)
	}
	var q *goal.Question
	if edit != "" {
		if e := x.st.Asked(edit); e != nil && x.st.Ans[edit] != nil {
			q = e
		}
	}
	if q == nil {
		q = x.st.Next()
	} else {
		d["Edit"] = true
	}
	d["Q"] = q
	if q != nil {
		have, guessed := typed, false
		if have == nil {
			if have = x.st.Ans[q.Key]; have == nil {
				have = unpack[goal.Answers](x.v.S("guesses"))[q.Key]
				guessed = len(have) > 0
			}
			if q.Kind == "many" && have != nil && len(have) == 0 {
				have = []string{"-"}
			}
		}
		on := map[string]bool{}
		for _, h := range have {
			on[h] = true
		}
		first := ""
		if len(have) > 0 {
			first = have[0]
			if q.Kind == "number" && typed == nil {
				if v, err := calc.Number(first, calc.Unit{Factor: oneRat}); err == nil {
					first = strings.TrimSpace(calc.Show(v, "", -1, lang))
				}
			}
		}
		d["Choices"], d["On"], d["First"], d["Guessed"], d["Unit"] = x.p.Choices(q), on, first, guessed, calc.Pretty(q.Unit)
	} else {
		r := x.st.Result()
		calls := map[string]Row{}
		rs, _ := s.a.DB.All("SELECT * FROM calls WHERE visit_id=? ORDER BY id", x.v.I("id"))
		marks := map[string]string{}
		for _, t := range x.st.Tasks() {
			marks[t.Part] = goal.Mark(t)
		}
		for _, k := range rs {
			if marks[k.S("part")] == k.S("mark") {
				calls[k.S("part")] = k
			}
		}
		ticks := unpack[map[string]bool](x.v.S("ticks"))
		out, wait := []Shown{}, false
		for _, b := range r.Blocks {
			y := Shown{Block: b, Tick: map[int]bool{}}
			for i := range b.Lines {
				y.Tick[i] = ticks[fmt.Sprintf("%s.%d", b.Key, i)]
			}
			if k := calls[b.Key]; k != nil {
				switch k.S("status") {
				case "done":
					y.Words = unpack[[]goal.Statement](k.S("text"))
				case "queued", "out":
					y.Writing, wait = true, true
					if n := s.a.DB.Int("SELECT COUNT(*) FROM calls WHERE status='queued' AND id<?", k.I("id")); k.S("status") == "queued" && n > 0 {
						d["Before"] = fmt.Sprintf(w["queue"], n)
					}
				}
			}
			out = append(out, y)
		}
		d["Blocks"], d["Wait"] = out, wait
	}
	c.W.WriteHeader(code)
	return c.Render("visit", d)
}

func (s *service) live(c *ctx) error {
	x, err := s.open(c)
	if x == nil {
		return err
	}
	id := x.v.I("id")
	s.mu.Lock()
	all := 0
	for _, n := range s.lines {
		all += n
	}
	if s.lines[id] >= 5 || all >= 2000 {
		s.mu.Unlock()
		http.Error(c.W, "too many open pages", 429)
		return nil
	}
	s.lines[id]++
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		if s.lines[id]--; s.lines[id] <= 0 {
			delete(s.lines, id)
		}
		s.mu.Unlock()
	}()
	s.a.Hub.Stream(c.W, c.R, topic(id))
	return nil
}

func (s *service) answer(c *ctx) error {
	x, err := s.open(c)
	if x == nil {
		return err
	}
	key := c.F("q")
	if c.F("rev") != x.v.S("rev") {
		return x.back(c, "twice")
	}
	q := x.st.Asked(key)
	if q == nil || x.st.Ans[key] == nil && x.st.Next() != q {
		return x.back(c, "twice")
	}
	raw := c.R.PostForm["a"]
	if c.F("skip") != "" && q.Optional {
		raw = nil
		if q.Kind == "many" {
			raw = []string{"-"}
		}
	}
	if len(raw) > goal.MaxOptions+1 {
		raw = raw[:goal.MaxOptions+1]
	}
	a, err := x.p.ReadAnswer(q, raw, x.v.S("lang"))
	if err != nil {
		for i := range raw {
			raw[i] = platform.Trunc(goal.MaxAnswer+100, goal.Clean(raw[i]))
		}
		if raw == nil {
			raw = []string{}
		}
		edit := ""
		if x.st.Ans[key] != nil {
			edit = key
		}
		return s.showVisit(c, x, 422, edit, "", err.Error(), raw)
	}
	ans := goal.Answers{}
	for k, v := range x.st.Ans {
		ans[k] = v
	}
	ans[key] = a
	err = s.keep(x.page, x.v, x.p, ans, unpack[map[string]bool](x.v.S("seen")))
	if err == errTwice {
		return x.back(c, "twice")
	}
	if err != nil {
		return err
	}
	return x.back(c, "")
}

func (s *service) setLang(c *ctx) error {
	x, err := s.open(c)
	if x == nil {
		return err
	}
	if l := c.F("lang"); slices.Contains(x.p.Def.Langs, l) {
		_, _ = s.a.DB.Run("UPDATE visits SET lang=? WHERE id=?", l, x.v.I("id"))
		s.a.Hub.Publish(topic(x.v.I("id")), "change", Row{"rev": 0})
	}
	return x.back(c, "")
}

func (s *service) tick(c *ctx) error {
	x, err := s.open(c)
	if x == nil {
		return err
	}
	key := c.F("line")
	if !tickForm.MatchString(key) {
		return x.back(c, "")
	}
	part, _, _ := strings.Cut(key, ".")
	if !slices.ContainsFunc(x.p.Def.Parts, func(p goal.Part) bool { return p.Key == part }) {
		return x.back(c, "")
	}
	for range 5 {
		r, _ := s.a.DB.One("SELECT ticks FROM visits WHERE id=?", x.v.I("id"))
		if r == nil {
			break
		}
		t := unpack[map[string]bool](r.S("ticks"))
		if c.F("on") == "1" {
			t[key] = true
		} else {
			delete(t, key)
		}
		if n, _ := s.a.DB.Changed("UPDATE visits SET ticks=? WHERE id=? AND ticks=?", pack(t), x.v.I("id"), r.S("ticks")); n > 0 {
			break
		}
	}
	return x.back(c, "")
}

var tickForm = regexp.MustCompile(`^[a-z][a-z0-9_]{0,39}\.\d{1,2}$`)

// goodMail reads one plain address.
func goodMail(t string) (string, bool) {
	a, err := mail.ParseAddress(t)
	if err != nil || a.Address != t || len(t) > 200 || strings.ContainsAny(t, " \r\n,;<>") || !strings.Contains(t[strings.LastIndex(t, "@")+1:], ".") {
		return "", false
	}
	return t, true
}

func (s *service) sendMail(c *ctx) error {
	x, err := s.open(c)
	if x == nil {
		return err
	}
	lang := x.v.S("lang")
	if x.st.Next() != nil || !x.p.Def.Mail || s.a.Cfg.SMTPHost == "" {
		return x.back(c, "")
	}
	to, ok := goodMail(c.F("email"))
	if !ok {
		return s.showVisit(c, x, 422, "", "", goal.Say(lang, "e_mail"), nil)
	}
	if !s.a.Allow("mail:"+visitor(c), 10, 24*time.Hour) || !s.a.Allow("mailto:"+platform.Hash(strings.ToLower(to)), 5, 24*time.Hour) {
		return s.showVisit(c, x, 429, "", "", goal.Say(lang, "slow"), nil)
	}
	if n, _ := s.a.DB.Changed("UPDATE visits SET mails=mails+1 WHERE id=? AND mails<3", x.v.I("id")); n == 0 {
		return s.showVisit(c, x, 429, "", "", goal.Say(lang, "slow"), nil)
	}
	// what the visitor typed in own words is left out, so that nobody can use the form to send a text to strangers
	body := x.p.T(lang, x.p.Def.Title) + "\n\n" + x.st.Result().Plain(lang, false) + "\n\n" + goal.Say(lang, "link") + ":\n" + s.a.Cfg.BaseURL + "/r/" + x.token + "\n" +
		fmt.Sprintf(goal.Say(lang, "linknote"), time.Unix(x.v.I("expires_at"), 0).UTC().Format("2006-01-02")) + "\n\n" + x.p.Def.Company
	s.a.MailPrivate(to, fmt.Sprintf(goal.Say(lang, "subject"), x.p.T(lang, x.p.Def.Title)), body)
	if !x.v.B("trial") {
		s.count(x.page, "mailed", "")
	}
	return x.back(c, "mailed")
}

func (s *service) erase(c *ctx) error {
	x, err := s.open(c)
	if x == nil {
		return err
	}
	n, err := s.a.DB.Changed("DELETE FROM handovers WHERE visit_id=?", x.v.I("id"))
	if err != nil {
		return err
	}
	// passages that nobody has asked a model for yet cost nothing
	if q, _ := s.a.DB.Changed("DELETE FROM calls WHERE visit_id=? AND status='queued'", x.v.I("id")); q > 0 {
		s.a.Meter(x.v.I("workspace_id"), "wordings", -q)
	}
	if _, err := s.a.DB.Run("DELETE FROM visits WHERE id=?", x.v.I("id")); err != nil {
		return err
	}
	if n > 0 {
		s.a.NotifyWorkspace(x.page.I("workspace_id"), x.page.S("hand_role"), "A visitor withdrew a hand-over: "+x.page.S("name"), "/app/handovers")
	}
	s.changed(x.v.I("id"))
	d := s.frame(c, x.p, x.v.S("lang"))
	w := d["W"].(map[string]string)
	d["Title"], d["Head"], d["Text"], d["Slug"], d["Embed"] = w["erased"], w["erased"], "", x.page.S("slug"), x.v.B("embed")
	if x.v.B("trial") {
		d["Slug"] = ""
	}
	return c.Render("gone", d)
}
