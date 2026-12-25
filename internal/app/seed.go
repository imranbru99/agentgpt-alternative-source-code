package app

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/imranbru99/agentgpt-alternative-source-code/internal/goal"
	"github.com/imranbru99/agentgpt-alternative-source-code/internal/platform"
)

// DemoVisit opens a finished visit of the demo data.
const DemoVisit = "demo-kitchen"

// Seed loads an invented joinery with three pages. It runs only with -demo.
func Seed(a *platform.App, ws, owner int64) error {
	const company = "Pell & Harrow Joinery"
	s := &service{a: a, ready: map[int64]*prepared{}}
	now := platform.Now()
	if _, err := a.DB.Run("UPDATE workspaces SET name=? WHERE id=?", company, ws); err != nil {
		return err
	}
	c := &platform.Ctx{App: a, WS: Row{"id": ws}, User: Row{"id": owner}, Role: "owner"}
	starts := []int64{9, 5, 4}
	for i, x := range goal.Samples(company) {
		if x.Key == "course" {
			x.Def.HandRole = "editor"
		}
		x.Def.Sites = []string{"https://www.pell-harrow.example"}
		id, err := s.addPage(ws, owner, x.Slug, x.Snapshot, true)
		if err != nil {
			return err
		}
		c.WS, _ = a.DB.One("SELECT * FROM workspaces WHERE id=?", ws)
		d, err := s.load(ws, id)
		if err != nil {
			return err
		}
		reports, _, ok := d.page.RunAll()
		if !ok || !d.page.Ready() {
			return fmt.Errorf("sample %s does not pass: %+v %+v", x.Key, d.page.Issues, reports)
		}
		v, err := a.DB.Insert("versions", Row{"workspace_id": ws, "page_id": id, "n": 1, "kind": "live", "snapshot": pack(d.snap), "mark": d.mark, "note": "First version", "report": pack(reports), "created_by": owner, "created_at": now - 32*86400})
		if err != nil {
			return err
		}
		if _, err := a.DB.Run("UPDATE pages SET live_id=?,status='live' WHERE id=?", v, id); err != nil {
			return err
		}
		if err := s.seedCounts(ws, id, d.page, starts[i], i); err != nil {
			return err
		}
		if err := s.seedPeople(ws, id, v, x.Key, d.page, now); err != nil {
			return err
		}
	}
	a.Meter(ws, "goals", a.DB.Int("SELECT COALESCE(SUM(n),0) FROM counts WHERE workspace_id=? AND kind='fits' AND substr(day,1,7)=?", ws, time.Now().UTC().Format("2006-01")))
	// a change that waits for the next version
	_, err := a.DB.Run("UPDATE sheets SET csv=replace(csv,'Solid oak,590','Solid oak,620'),remark='Oak went up in January',updated_at=? WHERE workspace_id=? AND short='fronts'", now, ws)
	if err != nil {
		return err
	}
	for _, p := range posts {
		if _, err := a.DB.Insert("posts", Row{"slug": p[0], "title": p[1], "summary": p[2], "body": p[3], "created_at": now - 6*86400}); err != nil {
			return err
		}
	}
	return nil
}

// seedCounts invents 30 days of numbers that fit together: nobody answers a question that was not asked.
func (s *service) seedCounts(ws, page int64, p *goal.Page, base int64, shift int) error {
	add := func(day, kind, key string, n int64) error {
		if n <= 0 {
			return nil
		}
		_, err := s.a.DB.Run("INSERT INTO counts(workspace_id,page_id,day,kind,key,n) VALUES(?,?,?,?,?,?)", ws, page, day, kind, key, n)
		return err
	}
	e, st := p.Run(p.Def.Examples[0])
	if !e.OK {
		return fmt.Errorf("example %s fails", e.Name)
	}
	path := []string{}
	for _, x := range p.Def.Steps {
		for _, q := range p.Def.Questions {
			if q.Step == x.Key && st.Asked(q.Key) != nil {
				path = append(path, q.Key)
			}
		}
	}
	for d := 29; d >= 0; d-- {
		t := time.Now().UTC().AddDate(0, 0, -d)
		day := t.Format("2006-01-02")
		n := base + int64((d*7+shift*3)%5) + int64((d*3)%4)
		if w := (d + shift) % 7; w == 0 || w == 6 {
			n = n * 2 / 3
		}
		off, unsure := int64((d+shift)%3), int64((d*5+shift)%2)
		errs := []error{add(day, "start", "", n+off+unsure), add(day, "fits", "", n), add(day, "declined", "", off), add(day, "unsure", "", unsure)}
		left := n
		for i, k := range path {
			errs = append(errs, add(day, "asked", k, left))
			if (d+i*2+shift)%4 == 0 && left > 1 || i == 1+shift && d%2 == 0 && left > 2 {
				left--
			}
			errs = append(errs, add(day, "answered", k, left))
		}
		errs = append(errs, add(day, "done", "", left), add(day, "handed", "", int64((d+1)%5/4)), add(day, "mailed", "", left/3))
		if i := slices.IndexFunc(errs, func(e error) bool { return e != nil }); i >= 0 {
			return errs[i]
		}
	}
	return nil
}

func (s *service) seedPeople(ws, page, version int64, key string, p *goal.Page, now int64) error {
	hand := func(visit int64, name, email, phone, message, status, note string, ago int64, st *goal.State, wish string) error {
		r := Row{"workspace_id": ws, "page_id": page, "visit_id": visit, "token": platform.Hash(platform.Token(20)), "name": name, "email": email, "phone": phone, "message": message, "lang": "en", "status": status, "note": note,
			"consent": fmt.Sprintf(goal.Say("en", "agree"), p.Def.Company, p.Def.HandDays) + " " + p.Def.HandPurpose, "created_at": now - ago, "expires_at": now - ago + int64(p.Def.HandDays)*86400}
		if st != nil {
			r["goal"], r["answers"], r["result"] = wish, answerText(st), st.Result().Plain("en", true)
		}
		_, err := s.a.DB.Insert("handovers", r)
		return err
	}
	miss := func(text, kind string, n, ago int64) error {
		_, err := s.a.DB.Insert("misses", Row{"workspace_id": ws, "page_id": page, "text": text, "lang": "en", "kind": kind, "n": n, "created_at": now - ago})
		return err
	}
	switch key {
	case "kitchen":
		a := goal.Answers{"shape": {"island"}, "wall": {"410"}, "front": {"Painted ash"}, "worktop": {"Granite"}, "devices_wanted": {"Oven", "Induction hob", "Dishwasher"}, "distance": {"22"}, "fitting": {"yes"}, "floor": {"3"}}
		st := p.With(a, "en")
		wish := "We want an open kitchen with an island, about 4 m of cabinets."
		v, err := s.a.DB.Insert("visits", Row{"workspace_id": ws, "page_id": page, "version_id": version, "token": platform.Hash(DemoVisit), "lang": "en", "goal": wish, "goal_key": "island_kitchen", "status": "done", "answers": pack(a), "seen": "{}", "ticks": `{"before.0":true}`, "created_at": now - 7200, "expires_at": now + 30*86400})
		if err != nil {
			return err
		}
		for _, e := range []error{
			hand(v, "Mira Tallis", "mira.tallis@mail.example", "", "Could somebody come and measure on a Friday?", "new", "", 7000, st, wish),
			hand(0, "Jonas Reed", "", "+44 1632 960143", "I need two new doors for a kitchen from 2019.", "working", "Asked for photos of the hinges.", 190000, nil, ""),
			miss("repair the drawers of my old kitchen", "declined", 6, 86400), miss("wardrobe for a sloping roof", "declined", 4, 200000), miss("only a new worktop, nothing else", "unsure", 3, 300000),
		} {
			if e != nil {
				return e
			}
		}
	case "course":
		if err := hand(0, "Leila Brandt", "leila.brandt@mail.example", "", "Is there a course for a group of six colleagues?", "new", "", 26000, nil, ""); err != nil {
			return err
		}
		return miss("course for children in the holidays", "unsure", 5, 86400*3)
	case "permit":
		if err := hand(0, "Theo Marsh", "theo.marsh@mail.example", "", "My plot lies on a slope. Which height counts?", "done", "Called on Monday, drawing ordered.", 500000, nil, ""); err != nil {
			return err
		}
		return miss("carport for two cars", "declined", 2, 86400*2)
	}
	return nil
}

var posts = [][4]string{{"write-a-page-that-finishes-a-job", "How to write a page that finishes a job", "Start with the last line of the result, ask only what changes it, and test with people you invent.",
	strings.Join([]string{
		"Most forms begin with what the company would like to know. Name, address, how did you hear about us. The visitor has to pay first and learns later whether it was worth it. A page that finishes a job works the other way round.",
		"Begin with the result. Write down what a visitor should hold in their hands at the end: a price range, a list of papers, three courses with dates. If you cannot write that page for one invented person, no question will help.",
		"Then ask only what changes the result. For every question, name the line that would look different with another answer. If there is none, leave the question out. The colour of the fronts can wait for the showroom. The length of the wall cannot.",
		"Give numbers their units. Most mistakes in price calculations are not mistakes in arithmetic. Somebody multiplies centimetres by a price per metre, or forgets that a table changed from net to gross. If every number carries its unit, a whole class of errors becomes visible before the page goes online.",
		"Say where things come from. A price range without an explanation invites distrust. “Seven cabinets at 455 EUR, from the table Fronts 2027” invites a conversation. The same goes for rules: name the text you rely on and link to it.",
		"Be ready to say no. A page about new kitchens will be asked about broken hinges. A friendly sentence and a way to reach a person are better than an answer that almost fits. Read the declined goals once a week. They tell you which page to build next.",
		"Finally, invent some visitors. One ordinary, one at each limit, one who wants something else. Write down what they should get, and let the machine play them every time you change something. It takes ten minutes, and it is the reason why you can change a price on a Friday afternoon.",
	}, "\n\n")}}
