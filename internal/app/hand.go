package app

import (
	"encoding/csv"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/imranbru99/agentgpt-alternative-source-code/internal/goal"
	"github.com/imranbru99/agentgpt-alternative-source-code/internal/platform"
)

func (s *service) handRoutes() {
	a := s.a
	a.Member("GET /app/handovers", "editor", s.handList)
	a.Member("GET /app/handovers/export.csv", "manager", s.handExport)
	a.Member("GET /app/handovers/{id}", "editor", s.handShow)
	a.Member("POST /app/handovers/{id}", "editor", s.handSave)
	a.Member("POST /app/handovers/{id}/delete", "manager", s.handDelete)
}

// takeHand checks and stores a hand-over. visit is nil when somebody writes from a page that could not help.
func (s *service) takeHand(c *ctx, page Row, p *goal.Page, lang string, x *seat) (token, problem string, err error) {
	say := func(k string) string { return goal.Say(lang, k) }
	if p.Def.HandPurpose == "" {
		return "", "", platform.ErrNotFound
	}
	name, email, phone, msg := platform.Trunc(100, goal.Clean(c.F("name"))), goal.Clean(c.F("email")), goal.Clean(c.F("phone")), goal.Clean(c.F("message"))
	name = strings.ReplaceAll(name, "\n", " ")
	if email != "" {
		if _, ok := goodMail(email); !ok {
			return "", say("e_mail"), nil
		}
	}
	if name == "" || email == "" && phone == "" || len(phone) > 40 || phone != "" && strings.Trim(phone, "+0123456789٠١٢٣٤٥٦٧٨٩০১২৩৪৫৬৭৮৯ ()/.-") != "" {
		return "", say("needcontact"), nil
	}
	if c.F("agree") != "1" {
		return "", say("needagree"), nil
	}
	if !s.a.Allow("hand:"+visitor(c), 6, time.Hour) {
		return "", say("slow"), nil
	}
	now := time.Now().Unix()
	token = platform.Token(20)
	r := Row{"workspace_id": page.I("workspace_id"), "page_id": page.I("id"), "token": platform.Hash(token), "name": name, "email": email, "phone": phone, "message": platform.Trunc(2000, msg), "lang": lang,
		"consent": fmt.Sprintf(say("agree"), p.Def.Company, p.Def.HandDays) + " " + p.T(lang, p.Def.HandPurpose), "created_at": now, "expires_at": now + int64(p.Def.HandDays)*86400}
	if x != nil {
		if s.a.DB.Int("SELECT COUNT(*) FROM handovers WHERE visit_id=?", x.v.I("id")) >= 3 {
			return "", say("slow"), nil
		}
		r["visit_id"] = x.v.I("id")
		if c.F("share") == "1" {
			// the team reads the main language of the page
			st := x.p.With(x.st.Ans, x.p.Def.Lang)
			r["goal"], r["answers"] = x.v.S("goal"), answerText(st)
			if st.Next() == nil {
				r["result"] = st.Result().Plain(x.p.Def.Lang, true)
			}
		}
		if x.v.B("trial") {
			r["expires_at"], r["name"] = now+86400, "[Trial] "+name
		}
	}
	id, err := s.a.DB.Insert("handovers", r)
	if err != nil {
		return "", "", err
	}
	if x == nil || !x.v.B("trial") {
		s.count(page, "handed", "")
	}
	// the notification names the page only, never the visitor
	s.a.NotifyWorkspace(page.I("workspace_id"), page.S("hand_role"), "A visitor asks for a person: "+page.S("name"), fmt.Sprintf("/app/handovers/%d", id))
	return token, "", nil
}

func answerText(st *goal.State) string {
	var b strings.Builder
	for _, p := range st.Plan() {
		for _, r := range p.Replies {
			b.WriteString(r.Label + " " + r.Text + "\n")
		}
	}
	return strings.TrimSpace(b.String())
}

func (s *service) handFromVisit(c *ctx) error {
	x, err := s.open(c)
	if x == nil {
		return err
	}
	_, problem, err := s.takeHand(c, x.page, x.p, x.v.S("lang"), x)
	if err != nil {
		return err
	}
	if problem != "" {
		return s.showVisit(c, x, 422, "", "", problem, nil)
	}
	return x.back(c, "handed")
}

func (s *service) handFromPage(c *ctx) error {
	if !s.flood(c) {
		return s.plainPage(c, nil, 429, c.F("lang"), "slow", "slow")
	}
	x, err := s.find(c.R.PathValue("slug"))
	if err != nil || x.trial {
		return s.plainPage(c, nil, 404, c.F("lang"), "gone", "gonenote")
	}
	d := s.frame(c, x.def, c.F("lang"))
	lang := d["L"].(goal.Language).Key
	token, problem, err := s.takeHand(c, x.page, x.def, lang, nil)
	if err != nil {
		return err
	}
	if problem != "" {
		s.stored(d, x.def, nil)
		d["Title"], d["Slug"], d["Said"], d["Mode"], d["Problem"], d["Embed"] = x.def.T(lang, x.def.Def.Title), x.slug, platform.Trunc(500, goal.Clean(c.F("message"))), "declined", problem, c.F("embed") == "1"
		c.W.WriteHeader(422)
		return c.Render("aside", d)
	}
	http.Redirect(c.W, c.R, "/h/"+token, http.StatusSeeOther)
	return nil
}

// ownHand opens a hand-over by the private link of the person who sent it.
func (s *service) ownHand(c *ctx) (Row, *goal.Page, error) {
	if !s.flood(c) {
		return nil, nil, s.plainPage(c, nil, 429, "", "slow", "slow")
	}
	r, err := s.a.DB.One("SELECT h.*,p.slug,p.live_id,p.name AS page_name,p.hand_role FROM handovers h JOIN pages p ON p.id=h.page_id WHERE h.token=? AND h.expires_at>?", platform.Hash(c.R.PathValue("token")), time.Now().Unix())
	if err != nil {
		return nil, nil, err
	}
	if r == nil {
		if !s.a.Allow("miss:"+visitor(c), 40, time.Minute) {
			return nil, nil, s.plainPage(c, nil, 429, "", "slow", "slow")
		}
		return nil, nil, s.plainPage(c, nil, 404, "", "gone", "gonenote")
	}
	p, err := s.version(r.I("live_id"))
	return r, p, err
}

func (s *service) handPage(c *ctx) error {
	r, p, err := s.ownHand(c)
	if r == nil || err != nil {
		return err
	}
	d := s.frame(c, p, r.S("lang"))
	w := d["W"].(map[string]string)
	d["Title"], d["Head"], d["H"], d["Token"] = w["talk"], fmt.Sprintf(w["handed"], p.Def.Company), r, c.R.PathValue("token")
	d["Until"] = fmt.Sprintf(w["linknote"], time.Unix(r.I("expires_at"), 0).UTC().Format("2006-01-02"))
	return c.Render("handed", d)
}

func (s *service) handErase(c *ctx) error {
	r, p, err := s.ownHand(c)
	if r == nil || err != nil {
		return err
	}
	if _, err := s.a.DB.Run("DELETE FROM handovers WHERE id=?", r.I("id")); err != nil {
		return err
	}
	s.a.NotifyWorkspace(r.I("workspace_id"), r.S("hand_role"), "A visitor withdrew a hand-over: "+r.S("page_name"), "/app/handovers")
	d := s.frame(c, p, r.S("lang"))
	w := d["W"].(map[string]string)
	d["Title"], d["Head"], d["Text"], d["Slug"] = w["erased"], w["erased"], "", r.S("slug")
	return c.Render("gone", d)
}

func (s *service) withdrawFromVisit(c *ctx) error {
	x, err := s.open(c)
	if x == nil {
		return err
	}
	if n, _ := s.a.DB.Changed("DELETE FROM handovers WHERE visit_id=?", x.v.I("id")); n > 0 {
		s.a.NotifyWorkspace(x.page.I("workspace_id"), x.page.S("hand_role"), "A visitor withdrew a hand-over: "+x.page.S("name"), "/app/handovers")
	}
	return x.back(c, "")
}

// handScope limits hand-overs to the company and to the pages whose hand-overs the role may see.
func handScope(c *ctx) string {
	if c.Can("manager") {
		return "h.workspace_id=? AND h.expires_at>unixepoch()"
	}
	return "h.workspace_id=? AND h.expires_at>unixepoch() AND p.hand_role='editor'"
}

const handFrom = "SELECT h.*,p.name AS page_name,COALESCE(u.name,'') AS who FROM handovers h JOIN pages p ON p.id=h.page_id LEFT JOIN users u ON u.id=h.assigned_to WHERE "

func (s *service) handRow(c *ctx) (Row, error) {
	r, err := s.a.DB.One(handFrom+handScope(c)+" AND h.id=?", c.WSID(), c.ID("id"))
	if err == nil && r == nil {
		err = platform.ErrNotFound
	}
	return r, err
}

func (s *service) handList(c *ctx) error {
	st := c.F("status")
	q, args := handFrom+handScope(c), []any{c.WSID()}
	if st == "new" || st == "working" || st == "done" {
		q, args = q+" AND h.status=?", append(args, st)
	}
	rs, err := s.a.DB.All(q+" ORDER BY h.status='done', h.id DESC LIMIT 300", args...)
	if err != nil {
		return err
	}
	return c.Render("handovers", Row{"Title": "Hand-overs", "Rows": rs, "Status": st, "States": []string{"new", "working", "done"}, "Hidden": !c.Can("manager")})
}

func (s *service) handShow(c *ctx) error {
	r, err := s.handRow(c)
	if err != nil {
		return err
	}
	ms, _ := s.a.DB.All("SELECT u.id,u.name FROM members m JOIN users u ON u.id=m.user_id WHERE m.workspace_id=? AND m.role<>'viewer' ORDER BY u.name", c.WSID())
	return c.Render("handover", Row{"Title": "Hand-over", "R": r, "People": ms, "States": []string{"new", "working", "done"}})
}

func (s *service) changeHand(c *ctx, id int64, status, note, person string) error {
	if status != "new" && status != "working" && status != "done" {
		return fail("Choose a status.")
	}
	if len(note) > 4000 {
		return fail("A note can have 4,000 characters.")
	}
	who, _ := strconv.ParseInt(person, 10, 64)
	if who > 0 && s.a.DB.Int("SELECT COUNT(*) FROM members WHERE workspace_id=? AND user_id=? AND role<>'viewer'", c.WSID(), who) == 0 {
		return fail("Choose somebody from your team.")
	}
	_, err := s.a.DB.Run("UPDATE handovers SET status=?,note=?,assigned_to=? WHERE id=? AND workspace_id=?", status, note, who, id, c.WSID())
	return err
}

func (s *service) handSave(c *ctx) error {
	r, err := s.handRow(c)
	if err != nil {
		return err
	}
	if err := s.changeHand(c, r.I("id"), c.F("status"), c.F("note"), c.F("person")); err != nil {
		return err
	}
	if who := (Row{"n": c.F("person")}).I("n"); who > 0 && who != r.I("assigned_to") && who != c.UID() {
		if m, _ := s.a.DB.One("SELECT role FROM members WHERE workspace_id=? AND user_id=?", c.WSID(), who); m != nil && (m.S("role") != "editor" || s.a.DB.Int("SELECT COUNT(*) FROM pages WHERE id=? AND hand_role='editor'", r.I("page_id")) > 0) {
			s.a.Notify(who, "A hand-over was given to you", fmt.Sprintf("/app/handovers/%d", r.I("id")))
		}
	}
	return c.Go(fmt.Sprintf("/app/handovers/%d", r.I("id")), "Saved.")
}

func (s *service) handDelete(c *ctx) error {
	r, err := s.handRow(c)
	if err != nil {
		return err
	}
	if _, err := s.a.DB.Run("DELETE FROM handovers WHERE id=?", r.I("id")); err != nil {
		return err
	}
	c.Audit("handover.delete", r.S("page_name"))
	return c.Go("/app/handovers", "The hand-over was deleted.")
}

// cell keeps spreadsheet programs from running text as a formula.
func cell(s string) string {
	if t := []rune(strings.TrimLeft(s, " \n")); len(t) > 0 && strings.ContainsRune("=+-@\t\r＝＋－＠", t[0]) {
		return "'" + s
	}
	return s
}

func table(c *ctx, name string, head []string, rows [][]string) error {
	c.W.Header().Set("Content-Type", "text/csv; charset=utf-8")
	c.W.Header().Set("Content-Disposition", `attachment; filename="`+name+`.csv"`)
	c.W.Header().Set("Cache-Control", "no-store")
	w := csv.NewWriter(c.W)
	_ = w.Write(head)
	for _, r := range rows {
		for i := range r {
			r[i] = cell(r[i])
		}
		_ = w.Write(r)
	}
	w.Flush()
	return w.Error()
}

func (s *service) handExport(c *ctx) error {
	rs, err := s.a.DB.All(handFrom+handScope(c)+" ORDER BY h.id", c.WSID())
	if err != nil {
		return err
	}
	rows := [][]string{}
	for _, r := range rs {
		rows = append(rows, []string{time.Unix(r.I("created_at"), 0).UTC().Format(time.RFC3339), r.S("page_name"), r.S("status"), r.S("who"), r.S("name"), r.S("email"), r.S("phone"), r.S("message"), r.S("goal"), r.S("answers"), r.S("result"), r.S("note"), time.Unix(r.I("expires_at"), 0).UTC().Format("2006-01-02")})
	}
	c.Audit("handover.export", fmt.Sprintf("%d rows", len(rows)))
	return table(c, "hand-overs", []string{"received", "page", "status", "person", "name", "email", "phone", "message", "goal", "answers", "result", "note", "deleted_on"}, rows)
}
