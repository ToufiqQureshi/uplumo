# Free SEO and AEO audit

A public audit of the submitted page with a bounded sample of related URLs. SEO covers technical and on-page evidence. AEO
covers provider-specific crawler rules and initial HTML. Both use the same fetched
page and make zero paid provider calls.

## Code map

| File | What it does |
| --- | --- |
| `service.go` | `Service.Run(kind)` (fresh or cached report), `Service.Cached(kind)` (cache only, never a check), `ParseKind`. 24 h cache of both reports under `free-audit:v7:`, limits, check slots, singleflight |
| `handler.go` | `GET /free-seo-audit/report?url=&type=seo\|aeo[&cached=1]` (HTML fragment), `GET /free-seo-audit/report.docx?url=&type=` (cached report as Word) |
| `docx.go` | Builds the .docx by hand (zip + WordprocessingML); every page string is XML-escaped; the title says SEO or AEO audit report |
| `../audit/pagecheck.go` | `PageChecker.Check` (shared fetches, returns a `PageSnapshot`), shared types, `scoreEngine`, `scoreChecks`, `applyCaps` |
| `../audit/seoengine.go` | `ScoreSEO`: the SEO categories, checks, thresholds and the critical cap (49) |
| `../audit/aeoengine.go` | `ScoreAEO`: provider-specific crawler rules, Google snippet directives, initial HTML, answer-ready content, author and identity |
| `../audit/pagecheck_shared.go` | Helpers both engines use (check builder, dates and generic link text) |
| `../audit/aireadiness.go`, `citationextras.go`, `pageanalyzer.go`, `technicalsignals.go` | Shared HTML extraction for both engines and the full crawl |
| `../site/freeaudit.go` | View model for the report fragment, per-engine upgrade offers, FAQs |
| `../site/templates/free-audit.html` | The two audit pages (`/free-seo-audit`, `/free-aeo-audit`) |
| `../site/templates/audit-report.html` | Tabs, form, landing start buttons, report fragment |
| `../site/static/free-audit.js` | Form, progress, SEO/AEO tabs (cached switch), print hook |
| `../site/static/logo-report.png` | Logo for the Word file, rasterized from `logo.svg` (256 px) |

## Routes

- `GET /free-seo-audit` — the SEO audit page (SEO tab selected). Indexed.
- `GET /free-aeo-audit` — the AEO audit page (AEO tab selected). Indexed.
- `GET /free-seo-audit/report?url=&type=seo|aeo` — runs a check (cached 24 h) and returns the fragment for that engine. `type` defaults to `seo`; any other value is a 400.
- `GET /free-seo-audit/report?url=&type=…&cached=1` — the same, but only reads the cache. The tab switch uses it; a missing entry is a 404 and no check runs.
- `GET /free-seo-audit/report.docx?url=&type=` — returns the cached report as a Word file. It never runs a check: 404 "Run the audit first" when the page is not cached.

## The two engines

Each engine has its own categories, weights, checks, severities and caps. The
checks are listed in `business-logic.md` and `how-it-works.md`.

Per check: a severity (critical 8, high 5, medium 3, low 1 weight) and a status
(pass, warn, fail, info). Info is not scored. Found, Why and Fix are written for
the site owner.

`PageReport.Priorities` (`priorities` in `../audit/pagecheck.go`) is the fix
plan: up to 5 issues, each with the points it adds after the steps before it.
The web report and the Word export both show it as "Fix these first".

## Data

Nothing is stored. Reports live only in Redis for 24 hours (10 minutes when
the page was unreachable or the report was partial). Field data is cached by the CrUX provider.
