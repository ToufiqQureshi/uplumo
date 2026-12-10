---
name: qa
description: Uplumo QA pass. Use at the start of every session (CLAUDE.md asks for it), before and after a merge to main, and whenever the owner says "QA kar", "bugs dhoond", "test kar live". Runs the free live smoke test, then walks the money rules and each feature's checklist so bugs are caught before customers see them.
metadata:
  internal: true
---

# Uplumo QA

Goal: find bugs before a customer does. Merging to `main` deploys to
production, and Razorpay, Paddle, DataForSEO and OpenRouter are live, so
every bug can cost real money. Report each finding to the owner with
`file:line` (CLAUDE.md §2), fix what is in your task.

## 1. Every session (2 minutes, free)

```sh
git log --oneline -10 origin/main              # what shipped since last time
node .agents/skills/qa/smoke.cjs                # public pages, 0 paid calls
curl -s -o /dev/null -w "%{http_code}\n" https://uplumo.com/readyz   # must be 200
```

Then read the top of `imp_sessions_talked.md` for open owner asks. If the
smoke test fails, that is the first thing to fix or report.

Open PRs: `gh api "repos/toufiqqureshi/uplumo/pulls?state=open"`. Before
any merge: CI green on the latest main (update the branch first), no
conflict, migration numbers unique and above the highest on main.

## 2. Money rules to check on every change (CLAUDE.md §3)

Read the diff for each of these. One "no" is a blocking bug.

- Nothing paid fires on page load, tab switch, focus or re-render. Paid
  TanStack Query hooks have `retry: false`; first load uses `cachedOnly`.
- The cost shown before the click equals the credits charged.
- A double click or two tabs cannot buy twice (dedupe / hold in the spend
  guard, `go_provider_spend`; DataForSEO also in `go_dataforseo_usage`).
- GrowMy work spends GrowMy credits first and asks before plan credits.
- Every query that reads customer data is keyed by organization and project.
- Prices and limits only in `backend/internal/plans/catalog.go`.
- Migrations: goose files in `backend/internal/database/migrations`, one
  number each. Two files with the same number stop the server at deploy
  (caught on #386, 10 Dec 2026).
- No copy that assumes India (IST times, rupees, EMI) outside Indian users'
  screens.

## 3. Feature checklists (live, signed in)

Use a test workspace. Never buy with a real customer's workspace. Paid
steps are marked **paid**: do them only when the owner asks, and say the
credit cost first.

| Screen                                     | Check                                                                                                                                                                                        |
| ------------------------------------------ | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `/sign-up`, `/sign-in`, `/forgot-password` | Sign-up, email verify link, sign-in, reset. Errors are plain words.                                                                                                                          |
| Onboarding, `/projects`                    | Add a website; wrong URL gives a clear message; free plan limit of 1 site holds.                                                                                                             |
| `/p/$id/` overview, `next-actions`         | No empty or generic cards; every number comes from this site's data.                                                                                                                         |
| `search-performance`                       | GSC connect; All / Brand / Non-brand filter; keyword filter turns the brand filter off; Discover/News hide keyword data; "data ~2 days late" note.                                           |
| `analytics` (GA4)                          | "From Google search to results" card shows only with GSC and GA4 both connected; 0 credits.                                                                                                  |
| Site audit                                 | Free plan: pages used = pages crawled. "Fix these first", owner filter, broken link shows linking page. Backlinks card loads from cache; **paid** only on click.                             |
| `rank-tracking`, `keywords`                | Cost shown before every **paid** lookup; same lookup twice is cached.                                                                                                                        |
| `ai-visibility`, `prompt-*`                | Sample answers labelled as samples; **paid** runs show cost first.                                                                                                                           |
| `growmy`                                   | Locked without the add-on; after purchase 15,000 GrowMy credits; quick replies free; typed question costs GrowMy credits; asks before plan credits; facts list editable. `/rifza` redirects. |
| `fix-it`                                   | Webflow token, pick site, edit title/description; history keeps the old value; undo does not overwrite a later edit; publish is a separate click. Wix/Shopify install flow.                  |
| `content-editor`                           | Import a page; scores update; WordPress publish only on click.                                                                                                                               |
| `reports`                                  | Create, share link opens signed out, white-label only on Business.                                                                                                                           |
| `/billing`, `/pricing`                     | India IP shows INR (Razorpay), other countries USD + tax (Paddle). Plan amounts equal `catalog.go`. Receipts open.                                                                           |
| `/staff/*`                                 | Only staff can open it.                                                                                                                                                                      |

Check every screen at 375 px wide too (phone), and in dark mode.

## 4. Automated suites

From `frontend/`: `pnpm ci:check`, `pnpm test`, and the paid-call guards
`pnpm test:e2e` (fake providers, no real money). From `backend/`: the
CLAUDE.md §6 list. Local Postgres and Redis in a cloud session:

```sh
pg_ctlcluster 16 main start && redis-server --daemonize yes
su postgres -c "psql -c \"ALTER USER postgres PASSWORD 'postgres';\"" && su postgres -c "createdb uplumo_test"
export TEST_DATABASE_URL="postgres://postgres:postgres@localhost:5432/uplumo_test?sslmode=disable" TEST_REDIS_URL=redis://localhost:6379/0
```

## 5. Reporting

Short Hinglish for the owner: what broke, where (`file:line` or URL), money
impact, fix or PR link. Add what the owner decides to the top of
`imp_sessions_talked.md` before the session ends.
