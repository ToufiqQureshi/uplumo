# Fix-it

Fix a page's Google title and meta description on the customer's own
website straight from Uplumo. No plugin: Uplumo calls the website
platform's API with a token the customer gives it. Webflow in this version;
Wix and Shopify follow.

## Code map

| File            | What it holds                                                        |
| --------------- | -------------------------------------------------------------------- |
| `types.go`      | Platforms, errors, `Page`, `Fix`, `Connection`                        |
| `provider.go`   | `Provider`: sites, pages, one page, update, publish                   |
| `webflow.go`    | Webflow Data API v2 (site token)                                     |
| `service.go`    | Connect, pages with issues, apply, undo, publish, history, plan gate |
| `repository.go` | SQL, per-page advisory lock                                          |
| `handler.go`    | Routes and error answers                                             |

## Routes (POST, JSON, project access required)

`/api/v1/projects/{projectId}/site-fix/` + `status`, `sites`, `connect`,
`disconnect`, `pages`, `apply`, `undo`, `publish`, `history`.

## Tables

- `go_site_fix_connections`: one per project; token encrypted (`site-fix-v1` key derived from `BETTER_AUTH_SECRET`).
- `go_site_fixes`: every field changed, with old and new value, for history and undo.

Issue ranges come from `audit.TitleMaxChars` and friends, so fix-it and the
site audit always agree.
