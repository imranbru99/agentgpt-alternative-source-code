package goal

import (
	"math"
	"regexp"
	"strings"
	"unicode"

	"github.com/imranbru99/agentgpt-alternative-source-code/internal/calc"
)

func pow24(x float64) float64 { return math.Pow(x, 2.4) }

var plainLetters = strings.NewReplacer("à", "a", "á", "a", "â", "a", "ã", "a", "å", "a", "ā", "a", "ç", "c", "č", "c", "è", "e", "é", "e", "ê", "e", "ë", "e", "ì", "i", "í", "i", "î", "i", "ï", "i", "ñ", "n", "ò", "o", "ó", "o", "ô", "o", "õ", "o", "ø", "o", "ù", "u", "ú", "u", "û", "u", "ý", "y", "š", "s", "ž", "z",
	"ä", "ae", "ö", "oe", "ü", "ue", "ß", "ss", "æ", "ae", "œ", "oe", "أ", "ا", "إ", "ا", "آ", "ا", "ة", "ه", "ى", "ي")

func fold(s string) string { return plainLetters.Replace(strings.ToLower(s)) }

var stop = func() map[string]bool {
	m := map[string]bool{}
	for _, w := range strings.Fields(`a an the i we you he she it my our your is are am be do does did can could would should will want wants need needs like get have has to for of in on at and or with from which what how who when where me us this that there please help some any
 ich wir sie du der die das den dem ein eine einen einem einer mein meine meinen unser unsere ist sind kann koennen moechte moechten will wollen brauche brauchen fuer von im in am an auf und oder mit was wie wer welche welcher welches bitte
 je nous vous il elle le la les un une des du de mon ma mes notre nos est sont peut voudrais veux voulons besoin pour en dans sur et ou avec que qui quel quelle quels quelles comment
 yo nosotros el los las una unos mi mis nuestro nuestra es son puedo quiero queremos necesito para por y o con que cual cuales como
 من في على الى عن ما هل انا نحن اريد نريد احتاج هذا هذه و او
 আমি আমরা আমার আমাদের একটি এবং জন্য চাই কি কী কোন করতে`) {
		m[fold(w)] = true
	}
	return m
}()

func tokens(s string) []string {
	out := []string{}
	for _, w := range strings.FieldsFunc(fold(s), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsMark(r) && !unicode.IsDigit(r) }) {
		if !stop[w] && len(out) < 120 && (len([]rune(w)) > 1 || unicode.IsDigit([]rune(w)[0])) {
			out = append(out, w)
		}
	}
	return out
}

// same compares two words and forgives endings: kitchen and kitchens, plan and planning.
func same(a, b string) bool {
	if a == b {
		return true
	}
	x, y := []rune(a), []rune(b)
	if len(x) > len(y) {
		x, y = y, x
	}
	n := 0
	for n < len(x) && x[n] == y[n] {
		n++
	}
	return n >= 4 && n >= len(x)-1 && len(y)-n <= 4
}

type phrase struct {
	words []string
	goal  int // -1: does not belong here
}

type matcher struct {
	phrases []phrase
	weight  map[string]float64
}

func newMatcher(p *Page) *matcher {
	m := &matcher{weight: map[string]float64{}}
	add := func(g int, ss ...string) {
		for _, s := range ss {
			if t := tokens(s); len(t) > 0 {
				m.phrases = append(m.phrases, phrase{t, g})
			}
		}
	}
	for i, g := range p.Def.Goals {
		add(i, append([]string{g.Label}, g.Words...)...)
		for _, l := range p.Def.Langs {
			if t := p.T(l, g.Label); t != g.Label {
				add(i, t)
			}
		}
	}
	add(-1, p.Def.Not...)
	n := map[string]int{}
	for _, x := range m.phrases {
		seen := map[string]bool{}
		for _, w := range x.words {
			if !seen[w] {
				seen[w] = true
				n[w]++
			}
		}
	}
	for w, c := range n {
		m.weight[w] = math.Log(1+float64(len(m.phrases))/float64(c)) + .3
	}
	return m
}

func (m *matcher) score(text []string, x phrase) (float64, int) {
	all, hit, n := 0.0, 0.0, 0
	for _, w := range x.words {
		all += m.weight[w]
		for _, t := range text {
			if same(w, t) {
				hit += m.weight[w]
				n++
				break
			}
		}
	}
	return hit / all, n
}

// Verdict says how a goal relates to the job of the page.
type Verdict struct {
	Kind string // fits, unsure, declined
	Goal int    // index of the goal that fits best, or -1
}

// Match compares a goal in free words with the wordings of the page. It uses no language model.
func (p *Page) Match(text string) Verdict {
	for i, g := range p.Def.Goals { // a button on the page sends the name of the goal
		for _, l := range p.Def.Langs {
			if strings.EqualFold(strings.TrimSpace(text), p.T(l, g.Label)) {
				return Verdict{"fits", i}
			}
		}
	}
	t := tokens(text)
	best, goal, bad, hits := 0.0, -1, 0.0, 0
	for _, x := range p.match.phrases {
		s, n := p.match.score(t, x)
		if n == 1 && len(x.words) > 1 {
			s = min(s, .5) // one common word is not enough
		}
		if x.goal < 0 {
			bad = max(bad, s)
		} else if s > best || s == best && n > hits {
			best, goal, hits = s, x.goal, n
		}
	}
	switch {
	case bad >= .6 && bad >= best:
		return Verdict{"declined", -1}
	case best >= .6:
		return Verdict{"fits", goal}
	case best >= .25:
		return Verdict{"unsure", goal}
	}
	return Verdict{"declined", -1}
}

var amount = regexp.MustCompile(`(\d[\d.,'’\x{202f}\x{00a0}]*\d|\d)\s*([A-Za-z€$£%]+[23²³]?)`)

var spoken = map[string]string{"€": "EUR", "$": "USD", "£": "GBP", "euro": "EUR", "euros": "EUR", "eur": "EUR", "usd": "USD", "dollars": "USD", "gbp": "GBP", "pounds": "GBP", "qm": "m2", "sqm": "m2", "days": "day", "weeks": "week", "hours": "h", "hour": "h", "metres": "m", "meters": "m", "people": "person", "persons": "person", "personen": "person", "tage": "day", "rooms": "room"}

// Guess finds answers in a goal: an amount whose unit belongs to one question only, and choices that are named.
// Visitors see them as suggestions and confirm them.
func (p *Page) Guess(text, lang string) map[string][]string {
	out := map[string][]string{}
	byDim := map[calc.Dim][]string{}
	for i := range p.Def.Questions {
		q := &p.Def.Questions[i]
		if q.Kind == "number" && q.Unit != "" {
			if u, err := calc.ParseUnit(q.Unit); err == nil {
				byDim[u.Dim] = append(byDim[u.Dim], q.Key)
			}
		}
	}
	found := map[string][]string{}
	for _, m := range amount.FindAllStringSubmatch(text, 20) {
		unit := m[2]
		if s := spoken[strings.ToLower(unit)]; s != "" {
			unit = s
		}
		u, err := calc.ParseUnit(unit)
		if err != nil || u.Dim == "" || len(byDim[u.Dim]) != 1 {
			continue
		}
		key := byDim[u.Dim][0]
		n, err := calc.ReadNumber(m[1], lang)
		if err != nil {
			continue
		}
		v, err := calc.Number(n, u)
		if err != nil {
			continue
		}
		q := p.question(key)
		s := calc.Show(v, q.Unit, -1, "")
		s, _, _ = strings.Cut(s, "\u00a0")
		s = strings.ReplaceAll(strings.ReplaceAll(s, ",", ""), "−", "-")
		if a, err := p.ReadAnswer(q, []string{s}, "en"); err == nil {
			found[key] = append(found[key], a[0])
		}
	}
	for k, v := range found {
		if len(v) == 1 {
			out[k] = v
		}
	}
	said := " " + strings.Join(strings.FieldsFunc(fold(text), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsMark(r) && !unicode.IsDigit(r) }), " ") + " "
	for i := range p.Def.Questions {
		q := &p.Def.Questions[i]
		if q.Kind != "choice" {
			continue
		}
		hits := []string{}
		for _, o := range p.Choices(q) {
			w := strings.Join(strings.FieldsFunc(fold(p.T(lang, o.Label)), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsMark(r) && !unicode.IsDigit(r) }), " ")
			if len([]rune(w)) >= 3 && strings.Contains(said, " "+w+" ") {
				hits = append(hits, o.Key)
			}
		}
		if len(hits) == 1 {
			out[q.Key] = hits
		}
	}
	return out
}

var (
	mailIn   = regexp.MustCompile(`[^\s@<>]+@[^\s@<>]+`)
	digitsIn = regexp.MustCompile(`[+(]?\p{Nd}[\p{Nd}\s()/.-]{5,}\p{Nd}`)
	linkIn   = regexp.MustCompile(`(?i)(https?://|www\.)\S+`)
)

// Mask removes what could identify a person from a goal before the company sees it.
func Mask(s string) string {
	s = linkIn.ReplaceAllString(s, "[link]")
	s = mailIn.ReplaceAllString(s, "[e-mail]")
	s = digitsIn.ReplaceAllString(s, "[number]")
	return short(strings.Join(strings.Fields(s), " "), 200)
}
