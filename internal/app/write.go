package app

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/imranbru99/agentgpt-alternative-source-code/internal/agent"
	"github.com/imranbru99/agentgpt-alternative-source-code/internal/goal"
)

// Limits for language models. A request is claimed in the database before it leaves and is never sent twice.
const (
	outAtOnce      = 6  // requests of the whole server at the same time
	outPerCompany  = 2  // requests of one company at the same time
	waitingAtMost  = 40 // requests of one company in the queue
	waitSeconds    = 90 // after that the visitor keeps the prepared text
	askSeconds     = 60
	callsPerVisit  = 4
	noModelMessage = "No language model is connected."
)

// ask puts the wording of a finished visit into the queue.
func (s *service) ask(ws, visit Row, st *goal.State) {
	if !s.model(ws).Ready() {
		return
	}
	for _, t := range st.Tasks() {
		mark := goal.Mark(t)
		db := s.a.DB
		if db.Int("SELECT COUNT(*) FROM calls WHERE visit_id=? AND part=? AND mark=?", visit.I("id"), t.Part, mark) > 0 ||
			db.Int("SELECT COUNT(*) FROM calls WHERE visit_id=?", visit.I("id")) >= callsPerVisit ||
			db.Int("SELECT COUNT(*) FROM calls WHERE workspace_id=? AND status='queued'", ws.I("id")) >= waitingAtMost {
			continue
		}
		if s.a.Spend(ws.I("id"), "wordings", 1) != nil {
			return
		}
		n, err := db.Changed("INSERT INTO calls(workspace_id,visit_id,part,mark,created_at) VALUES(?,?,?,?,?) ON CONFLICT DO NOTHING", ws.I("id"), visit.I("id"), t.Part, mark, time.Now().Unix())
		if err != nil || n == 0 {
			s.a.Meter(ws.I("id"), "wordings", -1)
		}
	}
	s.nudge()
}

func (s *service) nudge() {
	select {
	case s.wake <- struct{}{}:
	default:
	}
}

// recover settles requests that were out when the server stopped. Nobody knows whether they were paid, so they are not sent again.
func (s *service) recover() error {
	_, err := s.a.DB.Run("UPDATE calls SET status='unknown',note='The server was restarted while the request was out.',ended_at=? WHERE status='out'", time.Now().Unix())
	return err
}

func (s *service) writer(bg context.Context) {
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	for {
		select {
		case <-bg.Done():
			return
		case <-tick.C:
		case <-s.wake:
		}
		s.dropOld()
		for {
			r, err := s.a.DB.One(`UPDATE calls SET status='out',started_at=? WHERE id=(SELECT c.id FROM calls c WHERE c.status='queued' AND (SELECT COUNT(*) FROM calls x WHERE x.status='out')<? AND (SELECT COUNT(*) FROM calls x WHERE x.status='out' AND x.workspace_id=c.workspace_id)<? ORDER BY c.id LIMIT 1) RETURNING *`, time.Now().Unix(), outAtOnce, outPerCompany)
			if err != nil || r == nil {
				break
			}
			go s.write(bg, r)
		}
	}
}

// dropOld gives up on requests that waited too long. They cost nothing.
func (s *service) dropOld() {
	rs, _ := s.a.DB.All("UPDATE calls SET status='dropped',note='The queue was too long.',ended_at=? WHERE status='queued' AND created_at<? RETURNING *", time.Now().Unix(), time.Now().Unix()-waitSeconds)
	for _, r := range rs {
		s.a.Meter(r.I("workspace_id"), "wordings", -1)
		s.changed(r.I("visit_id"))
	}
}

func (s *service) changed(visit int64) { s.a.Hub.Publish(topic(visit), "change", Row{"rev": 0}) }

func (s *service) write(bg context.Context, call Row) {
	status, note, text := "failed", "", []goal.Statement{}
	sent := false
	defer func() {
		if v := recover(); v != nil {
			slog.Error("wording", "value", v)
			status, note = "failed", "Something went wrong."
		}
		n, _ := s.a.DB.Changed("UPDATE calls SET status=?,note=?,text=?,ended_at=? WHERE id=? AND status='out'", status, note, pack(text), time.Now().Unix(), call.I("id"))
		if !sent && n > 0 {
			s.a.Meter(call.I("workspace_id"), "wordings", -1)
		}
		s.changed(call.I("visit_id"))
		s.nudge()
	}()
	v, err := s.a.DB.One("SELECT * FROM visits WHERE id=?", call.I("visit_id"))
	ws, err2 := s.a.DB.One("SELECT * FROM workspaces WHERE id=?", call.I("workspace_id"))
	if err != nil || err2 != nil || v == nil || ws == nil {
		note = "The visit was deleted."
		return
	}
	p, err := s.version(v.I("version_id"))
	if err != nil {
		note = "The version was deleted."
		return
	}
	for _, t := range p.With(unpack[goal.Answers](v.S("answers")), v.S("lang")).Tasks() {
		if t.Part != call.S("part") || goal.Mark(t) != call.S("mark") {
			continue
		}
		m := s.model(ws)
		if !m.Ready() {
			note = noModelMessage
			return
		}
		system, user := t.Prompt(p.Def.Lang)
		c, cancel := context.WithTimeout(bg, askSeconds*time.Second)
		defer cancel()
		msg, _, err := m.Chat(c, []agent.Message{{Role: "system", Content: system}, {Role: "user", Content: user}}, nil)
		if bg.Err() != nil { // the server is stopping: the next start settles this request
			status, note, sent = "unknown", "The server was stopped while the request was out.", true
			return
		}
		if err != nil {
			var f *agent.Failure
			if errors.As(err, &f) {
				note = f.Error()
				sent = f.Status == 0 && f.Passing() // no answer came, so it may have been paid
			}
			return
		}
		sent = true
		kept, dropped, err := t.Check(msg.Content, p.Def.Lang)
		if err != nil {
			status, note = "refused", err.Error()
			return
		}
		status, text = "done", kept
		if dropped > 0 {
			note = "Some sentences were left out because they did not hold up against the material."
		}
		return
	}
	note = "The answers were changed in the meantime."
}
