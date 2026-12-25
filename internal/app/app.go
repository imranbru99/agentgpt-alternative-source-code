package app

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/imranbru99/agentgpt-alternative-source-code/internal/agent"
	"github.com/imranbru99/agentgpt-alternative-source-code/internal/calc"
	"github.com/imranbru99/agentgpt-alternative-source-code/internal/goal"
	"github.com/imranbru99/agentgpt-alternative-source-code/internal/platform"
)

type (
	// Row is a database record.
	Row = platform.Row
	ctx = platform.Ctx
)

// A version holds the whole page with the tables and materials of that moment, so a later change of a price
// never reaches visitors before the examples have passed. A visit stays with the version it began with.
// Private links are stored as hashes only: nobody can read them from the database.
const schema = `
CREATE TABLE IF NOT EXISTS pages(id INTEGER PRIMARY KEY AUTOINCREMENT, workspace_id INTEGER NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE, slug TEXT NOT NULL UNIQUE, name TEXT NOT NULL, status TEXT NOT NULL DEFAULT 'draft', live_id INTEGER NOT NULL DEFAULT 0, draft TEXT NOT NULL, hand_role TEXT NOT NULL DEFAULT 'manager', created_by INTEGER NOT NULL, created_at INTEGER NOT NULL, updated_at INTEGER NOT NULL);
CREATE INDEX IF NOT EXISTS ix_pages ON pages(workspace_id,id);
CREATE TABLE IF NOT EXISTS versions(id INTEGER PRIMARY KEY AUTOINCREMENT, workspace_id INTEGER NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE, page_id INTEGER NOT NULL REFERENCES pages(id) ON DELETE CASCADE, n INTEGER NOT NULL, kind TEXT NOT NULL, token TEXT NOT NULL DEFAULT '', snapshot TEXT NOT NULL, mark TEXT NOT NULL, note TEXT NOT NULL DEFAULT '', report TEXT NOT NULL DEFAULT '[]', created_by INTEGER NOT NULL, created_at INTEGER NOT NULL);
CREATE UNIQUE INDEX IF NOT EXISTS ux_versions ON versions(page_id,n) WHERE kind='live';
CREATE INDEX IF NOT EXISTS ix_versions_token ON versions(token) WHERE token<>'';
CREATE TABLE IF NOT EXISTS visits(id INTEGER PRIMARY KEY AUTOINCREMENT, workspace_id INTEGER NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE, page_id INTEGER NOT NULL REFERENCES pages(id) ON DELETE CASCADE, version_id INTEGER NOT NULL REFERENCES versions(id) ON DELETE CASCADE, token TEXT NOT NULL UNIQUE, trial INTEGER NOT NULL DEFAULT 0, embed INTEGER NOT NULL DEFAULT 0, lang TEXT NOT NULL, goal TEXT NOT NULL, goal_key TEXT NOT NULL, status TEXT NOT NULL DEFAULT 'asking', answers TEXT NOT NULL DEFAULT '{}', guesses TEXT NOT NULL DEFAULT '{}', seen TEXT NOT NULL DEFAULT '{}', ticks TEXT NOT NULL DEFAULT '{}', rev INTEGER NOT NULL DEFAULT 1, mails INTEGER NOT NULL DEFAULT 0, created_at INTEGER NOT NULL, expires_at INTEGER NOT NULL);
CREATE INDEX IF NOT EXISTS ix_visits_end ON visits(expires_at);
CREATE INDEX IF NOT EXISTS ix_visits_version ON visits(version_id);
CREATE TABLE IF NOT EXISTS calls(id INTEGER PRIMARY KEY AUTOINCREMENT, workspace_id INTEGER NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE, visit_id INTEGER NOT NULL REFERENCES visits(id) ON DELETE CASCADE, part TEXT NOT NULL, mark TEXT NOT NULL, status TEXT NOT NULL DEFAULT 'queued', text TEXT NOT NULL DEFAULT '[]', note TEXT NOT NULL DEFAULT '', created_at INTEGER NOT NULL, started_at INTEGER, ended_at INTEGER, UNIQUE(visit_id,part,mark));
CREATE INDEX IF NOT EXISTS ix_calls ON calls(status,workspace_id);
CREATE TABLE IF NOT EXISTS handovers(id INTEGER PRIMARY KEY AUTOINCREMENT, workspace_id INTEGER NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE, page_id INTEGER NOT NULL REFERENCES pages(id) ON DELETE CASCADE, visit_id INTEGER NOT NULL DEFAULT 0, token TEXT NOT NULL UNIQUE, name TEXT NOT NULL, email TEXT NOT NULL, phone TEXT NOT NULL, message TEXT NOT NULL, goal TEXT NOT NULL DEFAULT '', answers TEXT NOT NULL DEFAULT '', result TEXT NOT NULL DEFAULT '', consent TEXT NOT NULL, lang TEXT NOT NULL, status TEXT NOT NULL DEFAULT 'new', note TEXT NOT NULL DEFAULT '', assigned_to INTEGER NOT NULL DEFAULT 0, created_at INTEGER NOT NULL, expires_at INTEGER NOT NULL);
CREATE INDEX IF NOT EXISTS ix_handovers ON handovers(workspace_id,id);
CREATE TABLE IF NOT EXISTS misses(id INTEGER PRIMARY KEY AUTOINCREMENT, workspace_id INTEGER NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE, page_id INTEGER NOT NULL REFERENCES pages(id) ON DELETE CASCADE, text TEXT NOT NULL, lang TEXT NOT NULL, kind TEXT NOT NULL, n INTEGER NOT NULL DEFAULT 1, created_at INTEGER NOT NULL, UNIQUE(page_id,text));
CREATE TABLE IF NOT EXISTS counts(workspace_id INTEGER NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE, page_id INTEGER NOT NULL REFERENCES pages(id) ON DELETE CASCADE, day TEXT NOT NULL, kind TEXT NOT NULL, key TEXT NOT NULL DEFAULT '', n INTEGER NOT NULL, PRIMARY KEY(page_id,day,kind,key));
CREATE UNIQUE INDEX IF NOT EXISTS ux_materials ON materials(workspace_id,short);
CREATE UNIQUE INDEX IF NOT EXISTS ux_sheets ON sheets(workspace_id,short);
`

type service struct {
	a     *platform.App
	wake  chan struct{}
	mu    sync.Mutex
	ready map[int64]*prepared // versions that were used lately
	turn  int64
	edits [64]sync.Mutex // one writer at a time for the draft of a page
	lines map[int64]int  // open live connections of a visit
}

type prepared struct {
	page *goal.Page
	used int64
}

// Setup registers modules, pages and background work.
func Setup(bg context.Context, a *platform.App) error {
	s := &service{a: a, wake: make(chan struct{}, 1), ready: map[int64]*prepared{}, lines: map[int64]int{}}
	for _, m := range s.modules() {
		if err := a.AddResource(m); err != nil {
			return err
		}
	}
	if _, err := a.DB.Exec(schema); err != nil {
		return err
	}
	s.pageRoutes()
	s.editRoutes()
	s.versionRoutes()
	s.numberRoutes()
	s.handRoutes()
	s.visitRoutes()
	s.apiRoutes()
	a.Dashboard = s.dashboard
	if err := s.recover(); err != nil {
		return err
	}
	go s.writer(bg)
	a.Every(bg, 30*time.Second, func(context.Context) { s.tidy(time.Now().Unix()) })
	return nil
}

func (s *service) modules() []*platform.Resource {
	short := func(c *ctx, r Row, table, from string, good func(string) error) error {
		k := strings.ToLower(r.S("short"))
		if k == "" {
			k = calc.Key(r.S(from))
		}
		if err := good(k); err != nil {
			return told(err)
		}
		if c.App.DB.Int("SELECT COUNT(*) FROM "+table+" WHERE workspace_id=? AND short=? AND id<>?", c.WSID(), k, r.I("id")) > 0 {
			return fail("The short name “%s” is used already.", k)
		}
		r["short"] = k
		return nil
	}
	return []*platform.Resource{
		{Key: "materials", Title: "Materials", Singular: "material", Icon: "book", Order: "name", Desc: "Your own texts: rules, notes, conditions. Results name them as their source. A page takes over changes when you publish it again.", Fields: []platform.Field{
			{Name: "name", Label: "Title", Type: "text", Required: true, List: true, Help: "Visitors see it when they open a source."},
			{Name: "short", Label: "Short name", Type: "text", List: true, Help: "Pages refer to the material by this name. Leave empty to make it from the title."},
			{Name: "status", Label: "Status", Type: "select", Options: []string{"ready", "draft"}, Default: "ready", Required: true, List: true, Help: "Drafts are never used on a page."},
			{Name: "text", Label: "Text", Type: "textarea", Required: true, Help: "One statement per line works best."},
			{Name: "link", Label: "Link", Type: "text", Help: "Optional: where the original is published."},
		}, Check: func(c *ctx, r Row) error {
			if len(r.S("text")) > 20000 || len(r.S("name")) > 200 {
				return fail("A material can have a title of 200 and a text of 20,000 characters.")
			}
			if r.S("link") != "" && !goal.GoodLink(r.S("link")) {
				return fail("The link must start with https:// or http://.")
			}
			return short(c, r, "materials", "name", calc.GoodName)
		}},
		{Key: "sheets", Title: "Tables", Singular: "table", Icon: "list", Order: "name", Desc: "Price lists and other tables for calculations. The first line names the columns, with a unit in brackets: Price (EUR/m2).", Fields: []platform.Field{
			{Name: "name", Label: "Name", Type: "text", Required: true, List: true},
			{Name: "short", Label: "Short name", Type: "text", List: true, Help: "Formulas use it, for example fronts.price. Leave empty to make it from the name."},
			{Name: "csv", Label: "Rows (CSV)", Type: "textarea", Required: true, Help: "Paste from a spreadsheet or choose a file. Up to 5,000 rows and 200,000 characters. Commas, semicolons and tabs are recognised."},
			{Name: "remark", Label: "Remark", Type: "text", List: true, Help: "For your team only."},
		}, Check: func(c *ctx, r Row) error {
			if _, err := calc.ReadTable("t", r.S("name"), r.S("csv")); err != nil {
				return told(err)
			}
			return short(c, r, "sheets", "name", calc.GoodKey)
		}, Show: func(c *ctx, r Row) error {
			t, err := calc.ReadTable(r.S("short"), r.S("name"), r.S("csv"))
			if err != nil {
				return told(err)
			}
			return c.Render("sheet", Row{"Title": r.S("name"), "Rec": r, "T": t, "First": t.Raw[:min(len(t.Raw), 200)], "Total": len(t.Raw), "Write": c.Can("editor"), "Uses": s.users(c.WSID(), "sheets", r.S("short"))})
		}},
	}
}

func fail(f string, a ...any) error { return platform.UserError(fmt.Sprintf(f, a...)) }

// told makes a problem of the inner packages readable for the person.
func told(err error) error {
	if p, ok := err.(calc.Problem); ok {
		return platform.UserError(p)
	}
	return err
}

func (s *service) model(ws Row) agent.Model {
	t := 0.2
	if ws.S("llm_base") != "" && ws.S("llm_model") != "" {
		return agent.Model{Base: ws.S("llm_base"), Name: ws.S("llm_model"), Key: s.a.Open(ws.S("llm_key")), AllowPrivate: s.a.Cfg.AllowPrivateNet, Temperature: &t, MaxTokens: 900}
	}
	return agent.Model{Base: s.a.Cfg.LLMBase, Name: s.a.Cfg.LLMModel, Key: s.a.Cfg.LLMKey, AllowPrivate: true, Temperature: &t, MaxTokens: 900}
}

func pack(v any) string { b, _ := json.Marshal(v); return string(b) }

func unpack[T any](s string) T {
	var v T
	_ = json.Unmarshal([]byte(s), &v)
	return v
}

func today() string { return time.Now().UTC().Format("2006-01-02") }

// count adds to a number of the day. Numbers are all that statistics keep about a visit.
func (s *service) count(page Row, kind, key string) {
	_, _ = s.a.DB.Run("INSERT INTO counts(workspace_id,page_id,day,kind,key,n) VALUES(?,?,?,?,?,1) ON CONFLICT(page_id,day,kind,key) DO UPDATE SET n=n+1", page.I("workspace_id"), page.I("id"), today(), kind, key)
}

// countUpTo adds one and reports false when the limit of the day is reached. Check and count are one statement.
func (s *service) countUpTo(page Row, kind string, limit int) bool {
	n, err := s.a.DB.Changed("INSERT INTO counts(workspace_id,page_id,day,kind,key,n) SELECT ?1,?2,?3,?4,'',1 WHERE ?5>0 ON CONFLICT(page_id,day,kind,key) DO UPDATE SET n=n+1 WHERE n<?5", page.I("workspace_id"), page.I("id"), today(), kind, limit)
	return err == nil && n > 0
}

// visitor is a key for limits. It lives in memory only and covers the whole network of an IPv6 connection.
func visitor(c *ctx) string {
	ip := net.ParseIP(c.IP())
	if ip != nil && ip.To4() == nil {
		ip = ip.Mask(net.CIDRMask(64, 128))
	}
	return platform.Hash("visitor:" + c.App.Cfg.Secret + ip.String())[:20]
}

// snapshot collects the draft of a page with the tables and materials it names.
func (s *service) snapshot(ws int64, def goal.Def) (goal.Snapshot, error) {
	out := goal.Snapshot{Def: def, Tables: []goal.RawTable{}, Materials: []goal.Material{}}
	text := pack(def)
	ts, err := s.a.DB.All("SELECT short,name,csv FROM sheets WHERE workspace_id=? ORDER BY short", ws)
	if err != nil {
		return out, err
	}
	for _, t := range ts {
		if usesTable(text, t.S("short")) {
			out.Tables = append(out.Tables, goal.RawTable{Key: t.S("short"), Name: t.S("name"), CSV: t.S("csv")})
		}
	}
	ms, err := s.a.DB.All("SELECT short,name,text,link FROM materials WHERE workspace_id=? AND status='ready' ORDER BY short", ws)
	if err != nil {
		return out, err
	}
	named := materialsOf(def)
	for _, m := range ms {
		if slices.Contains(named, m.S("short")) {
			out.Materials = append(out.Materials, goal.Material{Key: m.S("short"), Title: m.S("name"), Text: m.S("text"), Link: m.S("link")})
		}
	}
	return out, nil
}

func usesTable(def, key string) bool {
	return regexp.MustCompile(`(^|[^a-z0-9_])`+regexp.QuoteMeta(key)+`\.[a-z]`).MatchString(def) || strings.Contains(def, `"Table":"`+key+`"`)
}

func materialsOf(d goal.Def) []string {
	out := []string{}
	for _, p := range d.Parts {
		out = append(append(out, p.Source), p.Materials...)
		for _, l := range p.Lines {
			out = append(out, l.Source)
		}
	}
	return out
}

// users lists the pages whose draft names a table or a material.
func (s *service) users(ws int64, kind, key string) []Row {
	out := []Row{}
	rs, _ := s.a.DB.All("SELECT id,name,draft FROM pages WHERE workspace_id=? ORDER BY name", ws)
	for _, r := range rs {
		if kind == "sheets" && usesTable(r.S("draft"), key) || kind == "materials" && slices.Contains(materialsOf(unpack[goal.Def](r.S("draft"))), key) {
			out = append(out, r)
		}
	}
	return out
}

// version returns a prepared version from memory or the database.
func (s *service) version(id int64) (*goal.Page, error) {
	s.mu.Lock()
	s.turn++
	if p := s.ready[id]; p != nil {
		p.used = s.turn
		s.mu.Unlock()
		return p.page, nil
	}
	s.mu.Unlock()
	r, err := s.a.DB.One("SELECT snapshot FROM versions WHERE id=?", id)
	if err != nil || r == nil {
		return nil, platform.ErrNotFound
	}
	p := goal.Prepare(unpack[goal.Snapshot](r.S("snapshot")))
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.ready) >= 60 {
		old, at := int64(0), s.turn+1
		for k, v := range s.ready {
			if v.used < at {
				old, at = k, v.used
			}
		}
		delete(s.ready, old)
	}
	s.ready[id] = &prepared{p, s.turn}
	return p, nil
}

func (s *service) forget(id int64) { s.mu.Lock(); delete(s.ready, id); s.mu.Unlock() }

// tidy deletes what has reached its end.
func (s *service) tidy(now int64) {
	db := s.a.DB
	_, _ = db.Run("DELETE FROM visits WHERE expires_at<=?", now)
	_, _ = db.Run("DELETE FROM handovers WHERE expires_at<=?", now)
	_, _ = db.Run("DELETE FROM misses WHERE created_at<=?", now-30*86400)
	_, _ = db.Run("DELETE FROM emails WHERE subject='Private message' AND created_at<=?", now-82800)
	_, _ = db.Run("DELETE FROM versions WHERE kind='trial' AND created_at<=? AND NOT EXISTS(SELECT 1 FROM visits v WHERE v.version_id=versions.id)", now-86400)
	_, _ = db.Run("DELETE FROM counts WHERE day<?", time.Unix(now-400*86400, 0).UTC().Format("2006-01-02"))
}

// decode reads a JSON body.
func decode(c *ctx, v any) error {
	if err := json.NewDecoder(c.R.Body).Decode(v); err != nil {
		return fail("Send a JSON object.")
	}
	return nil
}
