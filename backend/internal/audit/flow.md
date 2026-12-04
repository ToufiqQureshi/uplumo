# Flow: shared role reports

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
