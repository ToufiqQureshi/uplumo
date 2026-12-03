# Site audit

Crawls a site and stores pages, issues and Lighthouse results. This file
covers the part that was documented first: **shareable role reports**.

## Role reports and share links

A finished audit can be shown as a developer, SEO or content report. A member
creates a link for one role; anyone holding it reads that role's report with no
login until the link expires (1 to 90 days) or is revoked.

| Concern                         | File                                                                 |
| ------------------------------- | -------------------------------------------------------------------- |
| Which issue types each role sees | `roles.go`, `issuetypes.go` (titles, explanations, fixes), `snippets.go` |
| Building the report              | `rolereport.go` (`BuildRoleReport`)                                  |
| Storage                          | `sharerepo.go`, table `go_audit_report_shares` (migration `00068`)   |
| HTTP                             | `shares_handler.go`, routes in `handler.go` `Mount`                  |
| Screens                          | `frontend/src/client/features/audit/share/`, route `/r/audit/$token` |

Routes (all under the project, session + project access required):

- `POST /api/v1/projects/{projectId}/audit/shares/create` `{auditId, role, expiresInDays}`
- `POST /api/v1/projects/{projectId}/audit/shares/list` `{auditId}` (active links only)
- `POST /api/v1/projects/{projectId}/audit/shares/revoke` `{auditId, shareId}`

Public, no session: `GET /api/v1/public/audit-reports/{token}`.
