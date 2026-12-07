# Flow: site audit

**Paid calls per audit: 0** for the crawl and every check in it (the optional
JavaScript rendering is billed separately, see `rendering*.go`). **Off-page
card: 0 on open, 2 DataForSEO calls per "Check backlinks" click.**

## Run an audit

Audit screen -> `POST .../audit/start` -> the job crawls from the start URL:

1. Two free requests probe the other host (www or not) and plain HTTP
   (`probeSiteHosts`). A 2xx HTML answer instead of a redirect is one
   site-wide issue.
2. Every crawled page goes to `siteGraph.addPage`. Links to the other host are
   moved onto the start host, so the page limit is not spent on copies.
3. When the queue is empty (`crawlComplete = true`) or the page limit stops it
   (`false`), `siteGraph.issues` adds: broken links with the pages that link to
   them, orphan sitemap pages (only when complete), and one site-wide issue
   each for HSTS, canonical and links to the other host.
4. `CompleteAudit` stores `pages_total = pages_crawled`: the free plan's audit
   allowance counts the pages the audit used, not the limit picked.

## Off-page card (backlinks)

Opening an audit -> `OffPageCard` -> `POST .../backlinks/overview` with
`X-Cached-Only: 1` (free: answers from the 24 h Redis cache / 30-day snapshot,
or 409 `refresh_required`). With nothing cached the card shows "Check
backlinks" with the cost (`billing.ActionBacklinksOverview`: about 63
credits, at most 154). The click sends the same request without the header:
summary + one-year history = **2 DataForSEO calls**, through the spend guard,
singleflight per target, no retry. The card and the Backlinks page share the
query key and the server cache, so one purchase serves both. Plans without
Backlinks get 402 `payment_required` and the card is hidden.

## Shared role reports

**Paid calls per click: 0.** Nothing here calls DataForSEO, OpenRouter or any
other provider. Creating, listing, revoking and reading a link only touch
Postgres (and Redis for the rate limit), and the report is built from the
audit's stored results.

## Create a link

Audit screen (completed audits only) -> "Share report" dialog -> `POST
.../audit/shares/create` -> `shareScope` checks the audit belongs to the URL's
project (the project itself was authorized by `WithProjectAccess`) -> audit must
be `completed`, at most 25 active links per audit -> 32 random bytes become the
token, only its sha256 is stored -> the response carries the full link once.

## Read a link

`/r/audit/<token>` loads the SPA shell (noindex, no-referrer) -> the page calls
`GET /api/v1/public/audit-reports/<token>` -> per-IP rate limit (60 per minute)
-> lookup by token hash -> `GetResults(auditId, projectId)` using the project
stored on the share, never one from the request -> `BuildRoleReport`.

An unknown, expired or revoked token gets the same 404 body. The response is
`Cache-Control: no-store`, `X-Robots-Tag: noindex, nofollow`,
`Referrer-Policy: no-referrer`.

## Revoke

`POST .../audit/shares/revoke` sets `revoked_at`; the link stops working at
once. Expired and revoked links are not listed.

## Score a page in the free SEO audit

The free audit report handler passes a page snapshot to `ScoreSEO`.
The sentence-length check reads body text from the snapshot, counts words
without allocating a slice, and recognizes Unicode sentence punctuation.
The link-text check reads the snapshot's internal anchors and asks the author
to describe the destination page when anchor text is too generic.

These two checks make **0 paid calls per audit** and consume **0 credits**.
