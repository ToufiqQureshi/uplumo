# Fix-it

Fix a page's Google title and meta description on the customer's own
website straight from Uplumo. No plugin: Uplumo calls the website
platform's API. Webflow connects with a token the customer creates; Wix and
Shopify connect by installing Uplumo's app.

## Code map

| File            | What it holds                                                          |
| --------------- | ---------------------------------------------------------------------- |
| `types.go`      | Platforms, errors, `Page`, `Fix`, `Connection`, `Credentials`          |
| `provider.go`   | `Provider`: sites, pages, one page, update, publish                    |
| `oauth.go`      | `OAuthProvider`, signed install state, start and finish an install     |
| `webflow.go`    | Webflow Data API v2 (site token); shared `send` and `statusError`      |
| `wix.go`        | Wix Item SEO Tags API, static pages (app instance, client credentials) |
| `shopify.go`    | Shopify GraphQL Admin `2026-10`: product SEO, page metafields          |
| `service.go`    | Connect, pages with issues, apply, undo, publish, history, plan gate   |
| `repository.go` | SQL, per-page advisory lock, rotated-token store                       |
| `handler.go`    | Routes, install callback, error answers                                |

## Routes

POST, JSON, project access required:
`/api/v1/projects/{projectId}/site-fix/` + `status`, `sites`, `connect`,
`disconnect`, `pages`, `apply`, `undo`, `publish`, `history`, `oauth/start`.

GET, signed-in only: `/api/v1/site-fix/oauth/{platform}/callback`. The
signed state names the project; access is checked again before storing.

## Configuration (Railway variables)

| Variable                                     | Turns on                       |
| -------------------------------------------- | ------------------------------ |
| none                                         | Webflow (token per customer)   |
| `WIX_APP_ID`, `WIX_APP_SECRET`               | Wix                            |
| `WIX_SHARE_URL_ID` (optional)                | Wix install while unlisted     |
| `SHOPIFY_CLIENT_ID`, `SHOPIFY_CLIENT_SECRET` | Shopify                        |
| `SITE_FIX_LIVE_PLATFORMS` (e.g. `wix,shopify`) | Customers can connect that app |

Shopify's allowed redirect URL is `{PUBLIC_URL}/api/v1/site-fix/oauth/shopify/callback`
(legacy install flow on). Wix needs no redirect setting: the install link
carries `{PUBLIC_URL}/api/v1/site-fix/oauth/wix/callback` as `postInstallationUrl`.
`WIX_SHARE_URL_ID` is the GUID the app's share install link resolves to.

A set-up Wix or Shopify app shows as coming soon, and its install is
refused, until it is listed in `SITE_FIX_LIVE_PLATFORMS`. Staff
(`STAFF_EMAILS`) can always install, to test before the review passes.
The same rule (`OpenToCustomers`) marks it **Soon** on the landing page's
"Works with" strip, so adding a platform to the variable updates the
homepage on the next deploy.

## Tables

- `go_site_fix_connections`: one per project; secret encrypted (`site-fix-v1` key derived from `BETTER_AUTH_SECRET`). Webflow: the token. Wix: the app instance ID. Shopify: access token, refresh token and expiry (JSON).
- `go_site_fixes`: every field changed, with old and new value, for history and undo.

Issue ranges come from `audit.TitleMaxChars` and friends, so fix-it and the
site audit always agree.
