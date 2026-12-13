# Site audit

Crawls a site and stores pages, issues and Lighthouse results, then shows them
as a "Fix these first" plan, a full issue list filtered by who fixes each issue,
and shareable role reports. See `how-it-works.md` for the customer's view,
`flow.md` for the request path and paid calls, `business-logic.md` for the
rules that protect money and trust.

## Site-wide checks and evidence

| Concern                                                                                                                                                | File                                                              |
| ------------------------------------------------------------------------------------------------------------------------------------------------------ | ----------------------------------------------------------------- |
| Crawl loop, page limit, `crawlComplete`                                                                                                                | `runner.go` (`crawl`, `run`)                                      |
| What the crawl learns about the whole site: inlinks with anchors, error pages, orphan sitemap pages, missing HSTS / canonical, links to the other host | `sitegraph.go`                                                    |
| www / non-www and HTTP → HTTPS redirect probes (2 free requests)                                                                                       | `hostcheck.go`                                                    |
| Per-page checks with their evidence (title text, heading jump, image srcs)                                                                             | `pagereporters.go`                                                |
| Duplicate groups (one issue per group, with the other URLs)                                                                                            | `multipage.go`                                                    |
| Issue titles, fixes, owners, snippets                                                                                                                  | `issuetypes.go`, `roles.go`, `snippets.go`                        |
| Pages used by a finished audit                                                                                                                         | `repository.go` (`CompleteAudit`, `FailAudit`), migration `00081` |

Frontend: `frontend/src/client/features/audit/results/` (`ActionPlanCard.tsx` +
`actionPlan.ts` for "Fix these first", `IssuesView.tsx` for the owner filter,
`AffectedUrlList.tsx` for the evidence wording, `OffPageCard.tsx` for the
backlink summary). Issue owners for the screen live in
`frontend/src/shared/audit-issue-owners.ts`; `TestIssueOwnersMatchTheFrontend`
keeps it equal to `roles.go`.

## Role reports and share links

A finished audit can be shown as a developer, SEO or content report. Each
issue lists up to 50 pages with their details (the current title or
description a writer has to rewrite). Copy issues (title and description
length, duplicate titles and descriptions, share tags) go to SEO and content;
the developer report also carries the page-speed table from the audit's
Lighthouse checks (`pageSpeedFor` in `rolereport.go`). A member
creates a link for one role; anyone holding it reads that role's report with no
login until the link expires (1 to 90 days) or is revoked.

| Concern                          | File                                                                     |
| -------------------------------- | ------------------------------------------------------------------------ |
| Which issue types each role sees | `roles.go`, `issuetypes.go` (titles, explanations, fixes), `snippets.go` |
| Building the report              | `rolereport.go` (`BuildRoleReport`)                                      |
| Storage                          | `sharerepo.go`, table `go_audit_report_shares` (migration `00068`)       |
| HTTP                             | `shares_handler.go`, routes in `handler.go` `Mount`                      |
| Screens                          | `frontend/src/client/features/audit/share/`, route `/r/audit/$token`     |

Routes (all under the project, session + project access required):

- `POST /api/v1/projects/{projectId}/audit/shares/create` `{auditId, role, expiresInDays}`
- `POST /api/v1/projects/{projectId}/audit/shares/list` `{auditId}` (active links only)
- `POST /api/v1/projects/{projectId}/audit/shares/revoke` `{auditId, shareId}`

Public, no session: `GET /api/v1/public/audit-reports/{token}`.
