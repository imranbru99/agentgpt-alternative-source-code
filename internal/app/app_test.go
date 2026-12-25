package app

import (
	"strings"
	"testing"

	"github.com/imranbru99/agentgpt-alternative-source-code/internal/goal"
)

func TestCell(t *testing.T) {
	for _, x := range []string{"=1+1", " =1", "+44", "-1", "@x", "＝1", "\n=1"} {
		if !strings.HasPrefix(cell(x), "'") {
			t.Errorf("%q can run as a formula", x)
		}
	}
	for _, x := range []string{"", "a=1", "7", "Ümit", "’"} {
		if cell(x) != x {
			t.Errorf("%q was changed", x)
		}
	}
}

func TestFree(t *testing.T) {
	d := goal.Fresh("x", "y")
	d.Questions = []goal.Question{{Key: "wall"}}
	d.Sums = []goal.Sum{{Key: "wall_2"}}
	if k := free(&d, "sum", "Wall"); k != "wall_3" {
		t.Error("a value took the name of a question:", k)
	}
	for _, label := range []string{"", "2027", "if", "??", "ما الطول؟", strings.Repeat("long ", 30)} {
		if k := free(&d, "question", label); k == "" || len(k) > 40 || strings.Trim(k, "abcdefghijklmnopqrstuvwxyz0123456789_") != "" {
			t.Errorf("name for %q: %q", label, k)
		}
	}
}

func TestDifferences(t *testing.T) {
	a := goal.Samples("A")[0].Snapshot
	b := unpack[goal.Snapshot](pack(a))
	if x := differences(a, b); len(x) != 0 {
		t.Error("copies differ:", x)
	}
	b.Def.Questions[0].Label = "New label"
	b.Tables[0].CSV += "\nOne more,1"
	b.Def.Title = "Other"
	if x := strings.Join(differences(a, b), "|"); !strings.Contains(x, "Question “New label” changed") || !strings.Contains(x, "Table") || !strings.Contains(x, "Settings") {
		t.Error(x)
	}
}

func TestPairs(t *testing.T) {
	m, err := readPairs("wall = 240\r\nnote = a = b\n\n")
	if err != nil || m["wall"] != "240" || m["note"] != "a = b" || len(m) != 2 {
		t.Error(m, err)
	}
	if _, err := readPairs("wall 240"); err == nil {
		t.Error("a line without a sign was accepted")
	}
}

func TestGoodMail(t *testing.T) {
	for _, x := range []string{"a@b.example\nBcc: c@d.example", "a b@c.example", "A <a@b.example>", "a@b", "a@b.example,c@d.example", ""} {
		if _, ok := goodMail(x); ok {
			t.Errorf("%q was accepted", x)
		}
	}
	if _, ok := goodMail("mira.tallis@mail.example"); !ok {
		t.Error("a plain address was refused")
	}
}
