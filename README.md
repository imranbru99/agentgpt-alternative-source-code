<p align="center"><img src="web/static/icon.svg" width="72" alt="Fingerpost logo"></p>
<h1 align="center">Fingerpost: AgentGPT alternative in Go</h1>
<p align="center">Self-hosted goal pages for your own website. A visitor types a goal, watches the plan fill up and leaves with a result that shows its sources.<br>Full source code: public site, page editor, team roles, billing, support desk and admin.</p>

![A finished kitchen plan with a price range, a checklist and the source of each line](docs/screenshots/result.jpg)

## What it does

AgentGPT let anybody open a web page, type a goal and watch an agent work on it. Fingerpost turns this idea into something a business can put on its website: **one page that does one job**. "Plan my kitchen." "Which course fits me?" "What do I need for the permit?"

The company describes the job once, with its own texts, tables and rules. Each visitor states a goal, sees the plan as short steps, answers a few questions and gets a useful result behind a private link. No account, no cookies, and no language model needed.

### For visitors

- **Goal in own words**, or a button. Unclear goals lead to one question, goals that belong elsewhere are declined with a way to reach a person
- **A plan on signposts** that fills up live. Values appear as soon as they can be calculated, and every answer can be changed later
- **Questions** as choices, several choices, yes or no, numbers with units, dates or free text. Questions that do not matter are never asked
- **Results** from text, checklists that can be ticked, estimates with a range, rows of a table, and a next step
- **Sources**: every line opens and shows the company's material, the calculation with its numbers, the visitor's answer, or a note that a language model wrote it
- **Private link**, print view, result by e-mail, hand-over to a person with consent, and one button that deletes everything
- Works without scripts, with the keyboard, in six interface languages and from right to left

### For the company

- **Page editor** with goals, steps, questions, calculated values and result parts. Three complete samples to start from
- **Formulas with units**: `up(wall, 60 cm) / 60 cm`, `places * lookup(fronts.price_per_place, fronts.front = front)`. Numbers are exact fractions. A length times a price per square metre is refused while you write it
- **Tables** of up to 5,000 rows from your spreadsheet, and **materials** that results name as their source
- **Examples**: invented visitors with the result they should get. A version goes live only when all of them pass, so a slip in a price list stops there
- **Versions** with differences, a private trial address, and a way back. Visitors finish with the version they started with
- **Embedding** with a small script or a frame, in your colours, only on the websites you allow
- **Hand-overs** with status, person, note, export and an end date, for the roles you choose
- **Numbers** per day: started, finished, sent, and the question where people stop. **Unanswered goals** become new wordings with one click
- **Limits** per visitor, per day and per plan, and a queue for the language model

## What visitors can rely on

| | |
| --- | --- |
| Storage | The goal, the answers and the state of the plan. Unfinished visits for a day, finished ones for the number of days shown on the page |
| Who sees it | Nobody in the company, until the visitor sends it. Then only the chosen roles, with the stated purpose |
| Deletion | At once with the private link, otherwise by itself. This includes messages that were sent |
| Private links | Only a hash is stored. Expired, deleted and guessed links look the same, and guessing is slowed down |
| Statistics | Daily counts. No cookies, no profiles, no third parties, no addresses on disk |
| Language model | Gets choices, numbers and company material. Never the goal, free texts or contact details |

## Screenshots

| The plan while it fills | Page editor |
| --- | --- |
| ![Plan](docs/screenshots/ask.jpg) | ![Editor](docs/screenshots/plan.jpg) |
| **Overview** | **Where visitors stop** |
| ![Overview](docs/screenshots/dash.jpg) | ![Numbers](docs/screenshots/numbers.jpg) |
| **A value with units** | **Versions and examples** |
| ![Calculated value](docs/screenshots/item.jpg) | ![Versions](docs/screenshots/versions.jpg) |
| **A hand-over with its result** | **Arabic, from right to left** |
| ![Hand-over](docs/screenshots/handover.jpg) | ![Arabic](docs/screenshots/ar.jpg) |
| **Unanswered goals** | **Public site** |
| ![Unanswered goals](docs/screenshots/misses.jpg) | ![Home](docs/screenshots/home.jpg) |
| **Billing** | **Administration** |
| ![Billing](docs/screenshots/billing.jpg) | ![Administration](docs/screenshots/admin.jpg) |

## Put a page on a website

```html
<script src="https://goals.example.com/embed.js" data-page="plan-my-kitchen" async></script>
```

Add the address of the website under **Settings** of the page and publish. Browsers refuse to show the page in a frame anywhere else, and the script puts a link there instead.

## API

```bash
# publish page 1: its examples run first, and nothing changes when one of them fails
curl -X POST http://127.0.0.1:8080/api/v1/pages/1/publish \
  -H "Authorization: Bearer $API_KEY"

# the numbers of the last 30 days
curl "http://127.0.0.1:8080/api/v1/pages/1/numbers?days=30" \
  -H "Authorization: Bearer $API_KEY"
```

Tables, materials and hand-overs have addresses too. The page `/docs` of your installation shows them.

## Business features in every workspace

| Area | What is included |
| --- | --- |
| Public site | Home, features, pricing, about, FAQ, blog, contact, status, API docs, terms, privacy, sitemap |
| Accounts | Sign-up, sign-in, password reset, device list, rate limits |
| Teams | Several workspaces per user, email invitations, seat limits |
| Billing | Plans with enforced limits, invoices, manual payment approval, Stripe Checkout with signed webhooks |
| Support | Ticket threads between customers and staff |
| API | REST API, scoped keys (read-only or read and write), 120 requests a minute per key |
| Data | Search, filters and CSV export in every module |
| Administration | Users, workspaces, invoices, support desk, messages, blog, email log, audit log, settings |
| Live updates | Notifications over server-sent events |

## Roles

| Role | Access |
| --- | --- |
| Owner | Everything in the workspace, including plan and payments |
| Manager | Publish, pause and delete pages, all hand-overs and their export, team, API keys, model connection, activity log |
| Editor | Write and try drafts, tables, materials, translations, unanswered goals, hand-overs of the pages that allow it |
| Viewer | Read pages, tables, materials and numbers. No hand-overs and no words of visitors |
| Support (platform) | Users and workspaces (read), tickets, contact messages |
| Administrator (platform) | The whole installation |

## Quick start

You need Go 1.27 or newer, or Docker.

```bash
git clone https://github.com/imranbru99/agentgpt-alternative-source-code.git
cd agentgpt-alternative-source-code
go run . -demo
```

Open http://127.0.0.1:8080 and sign in with `owner@demo.test` and `demo-pass-2026`. The same password works for `admin@`, `support@`, `manager@`, `editor@` and `viewer@demo.test`. The `-demo` flag is for local testing only.

### Production

```bash
cp .env.example .env
# set BASE_URL, ADMIN_EMAIL and ADMIN_PASSWORD in .env
docker compose up -d --build
```

Put a reverse proxy with HTTPS in front of port 8080 and set `TRUST_PROXY=true`. Without it, all visitors seem to come from the proxy and share one daily limit. The proxy has to append the address of the visitor to `X-Forwarded-For`, and must not buffer `/r/*/live`. Back up the `data` volume: it holds the database and the encryption key.

## Connecting a language model

Only parts of the kind **Wording** use a language model. Without one, they show the text that you prepared, and the overview says so. Everything else works the same.

It can be any service with an OpenAI-compatible chat interface, including Ollama and similar programs on your own hardware. The model receives the visitor's choices and numbers, calculated values, your instruction for the passage and the material you ticked. It never receives the goal, free texts or contact details. It has to name the source of each sentence. Sentences that fail the check are left out, and if none is left, your text stands there.

Two requests per company run at the same time, six on the whole server. Others wait up to 90 seconds in a queue, and the visitor sees the result meanwhile. A request that was out when the server stopped is marked as unknown and is not sent again.

Set it for the whole server with `LLM_BASE_URL`, `LLM_API_KEY` and `LLM_MODEL`, or per workspace under **Settings**. Keys are stored encrypted with AES-GCM.

To let workspaces use a model on a private address, set `ALLOW_PRIVATE_NETWORK=true`. It is off by default so that users cannot reach your internal network.

## Technology

- Go with the standard library HTTP server, router and templates
- SQLite in WAL mode through a pure Go driver, so there is no CGO and no separate database
- Server-rendered pages with a small amount of plain JavaScript, no front-end build step
- One binary with every template and asset embedded
- PBKDF2 password hashing, cross-origin request protection, content security policy, private-address blocking for outgoing requests

```
main.go              start-up and shutdown
internal/platform    accounts, roles, billing, support, administration, module engine
internal/agent       model client and network safety
internal/calc        numbers with units, tables, formulas and their check
internal/goal        pages without a database: matching, questions, results, sources, examples, languages
internal/app         visits, page editor, versions, hand-overs, numbers, wording queue
web                  templates, styles, scripts
```

Run the checks with `go vet ./... && go test ./...`.

## Known limits

- **Tested with a stand-in for the language model and for the mail server,** not with a real service. Read the first passages that your model writes.
- The check of a model's sentences follows fixed rules: named sources, numbers, currencies, negations, a list of risky words, and shared vocabulary. A wrong sentence that uses only words of the material can pass. Passages are written in the main language of a page only.
- Goals are matched by your wordings, not by meaning. Languages without spaces between words, such as Chinese or Thai, are not matched well; visitors can still choose a goal by its button.
- The fixed texts in German, French, Spanish, Arabic and Bengali were not reviewed by native speakers.
- E-mail addresses, links and long numbers are removed from unanswered goals. Names cannot be recognised.
- Limits per visitor count internet addresses, in memory. Offices share one limit, and a restart begins a new count. Daily limits of a page and of the plan are kept in the database.
- Results are estimates by your own formulas. Fingerpost takes no orders, books no appointments and does not browse the web.

- One server process per database. SQLite suits small and medium teams, not multi-server clusters.
- Paid plans last one month and are renewed by a new payment. There is no automatic card renewal.
- The Docker files are provided as a starting point and were not run in the release checks.
- Stripe and email need your own accounts and keys. Test them with your credentials before launch.
- The terms and privacy pages are templates and need legal review.

## License

[MIT](LICENSE)

## Notice

Fingerpost is an independent project. It is not affiliated with, endorsed by or derived from AgentGPT or its makers, and it contains none of their code. The name AgentGPT is used only to describe what this project is an alternative to. Pell & Harrow Joinery, the district of Eastmere and all people in the demo are invented.

## Contact

Built and maintained by **Imran Ahmed**. For custom development, installation, integrations or a tailored version of this project:

- Contact: https://imrandev.bd/contact
- Website: https://imrandev.bd
- GitHub: https://github.com/imranbru99
