// Package app contains the product modules.
package app

import "github.com/imranbru99/agentgpt-alternative-source-code/internal/platform"

// Brand is the product description used on every page.
var Brand = platform.Brand{
	Name: "Fingerpost", Tagline: "Goal pages for your own website",
	Description: "Fingerpost is self-hosted software for goal pages. A visitor says what they want, sees the plan, answers a few questions and leaves with a result: prices from your tables, checklists from your rules, and the source of every sentence.",
	Repo:        "https://github.com/imranbru99/agentgpt-alternative-source-code",
	Features: []platform.Feature{
		{Icon: "globe", Title: "One page, one job", Text: "“Plan my kitchen”, “Which course fits me”, “What do I need for the permit”. The visitor writes a goal in own words. Goals that belong elsewhere are declined politely, with a way to reach a person."},
		{Icon: "list", Title: "A plan that fills itself", Text: "The steps are visible from the start. Each answer settles a part of the plan, and calculations appear as soon as they are possible. Questions that do not matter are never asked."},
		{Icon: "chart", Title: "Exact calculations with units", Text: "Prices come from tables that you maintain. Numbers are exact fractions, and units are checked: a length times a price per square metre is refused before anybody sees it."},
		{Icon: "book", Title: "Every statement has a source", Text: "Open any line of the result to see where it comes from: your material, a calculation with its numbers, the visitor's own answer, or a language model whose sentence was checked against your material."},
		{Icon: "check", Title: "Examples that must pass", Text: "Describe invented visitors and what they should get. A new version goes live only when all of them end as expected. A wrong price in a table is stopped the same way."},
		{Icon: "share", Title: "A result to keep", Text: "Price range, checklist, table and next step stay behind a private link until the day you set. Visitors can print the page, have it sent to them, or delete it."},
		{Icon: "users", Title: "Over to a person, with consent", Text: "Your team sees nothing of a visit until the visitor sends it. Then it arrives with name, purpose and an end date, for the roles you choose."},
		{Icon: "code", Title: "In your website, in your colours", Text: "Two lines of HTML put a page into your site. Only the addresses you allow can show it in a frame. It works with the keyboard, with a screen reader and without cookies."},
		{Icon: "chat", Title: "Six languages, two directions", Text: "Fixed texts come in English, German, French, Spanish, Arabic and Bengali. You translate your own texts side by side. Numbers follow the habits of the language."},
		{Icon: "shield", Title: "Numbers without tracking", Text: "See how many visitors begin, where they stop and which goals find no answer. Only daily counts are kept: no profiles, no addresses, no third parties."},
	},
	FAQ: []platform.QA{
		{Q: "Do I need a language model?", A: "No. Goals are matched by your own wordings, questions follow conditions, and results come from your tables and texts. A model is only used for parts of the kind “Wording”. Without one, the text you prepared stands there instead."},
		{Q: "What does a language model get to see?", A: "The visitor's choices and numbers, the calculated values and the material you selected. It never gets the goal or anything else the visitor typed in own words, and no contact data."},
		{Q: "How is a sentence of a model checked?", A: "With fixed rules. It has to name its sources, numbers and currencies must occur in them, most of its words too, and a yes must not become a no. Sentences that fail are left out. Rules cannot understand everything, so read the first results yourself."},
		{Q: "Can we see what visitors answer?", A: "Only when a visitor sends it to you. Otherwise you see daily counts, and goals that found no answer, with e-mail addresses, links and long numbers removed. A name inside of such a goal can remain, so the list is open to editors only and is emptied after 30 days."},
		{Q: "What happens when we change a price?", A: "The live page keeps the old one until you publish again, and publishing runs your examples first. Visitors who had already begun finish with the version they started with."},
		{Q: "Is a result a binding offer?", A: "That is for you to say on the page. Fingerpost shows an estimate with a lower and an upper end and how both were calculated."},
		{Q: "Does it browse the web or run tasks alone?", A: "No. It does the one job you describe, with the material you give. It does not search the internet, place orders or book appointments."},
		{Q: "Is Fingerpost the same as AgentGPT?", A: "No. It is an independent project with its own code and has no connection to AgentGPT."},
	},
	Plans: []platform.Plan{
		{Key: "free", Name: "Footpath", Blurb: "For a first page.", Limits: map[string]int64{"pages": 1, "goals": 100, "wordings": 50, "seats": 2}, Perks: []string{"1 live page", "100 goals a month", "50 passages by your model", "2 seats"}},
		{Key: "lane", Name: "Lane", Blurb: "For a company with several services.", Price: 2900, Limits: map[string]int64{"pages": 10, "goals": 5000, "wordings": 3000, "seats": 15}, Perks: []string{"10 live pages", "5,000 goals a month", "3,000 passages by your model", "15 seats"}},
		{Key: "highway", Name: "Highway", Blurb: "For agencies and large sites.", Price: 14900, Limits: map[string]int64{"pages": -1, "goals": -1, "wordings": -1, "seats": -1}, Perks: []string{"Unlimited live pages", "Unlimited goals", "Unlimited passages", "Unlimited seats"}},
	},
	Nav: []platform.NavItem{
		{Href: "/app/pages", Label: "Goal pages", Icon: "globe", Min: "viewer"}, {Href: "/app/handovers", Label: "Hand-overs", Icon: "users", Min: "editor"}, {Href: "/app/misses", Label: "Unanswered goals", Icon: "help", Min: "editor"}, {Href: "/app/sheets", Label: "Tables", Icon: "list", Min: "viewer"}, {Href: "/app/materials", Label: "Materials", Icon: "book", Min: "viewer"},
	},
	Metrics:   map[string]string{"goals": "goals", "wordings": "passages by a language model"},
	About:     []string{"A fingerpost stands where paths cross. It does not walk for you and it does not ask who you are. It says what lies in which direction and how far it is.", "Most company websites answer the question “What do we offer?”. Visitors come with another one: “What do I need?”. Fingerpost is for that second question. The company writes down what it knows, once, and every visitor gets the part that fits, together with the reasons."},
	DocsIntro: "Update tables and materials, publish pages after their examples have passed, and read numbers and hand-overs with a workspace key.",
}
