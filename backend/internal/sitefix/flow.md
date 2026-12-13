# Flow

Every call goes to the customer's own platform account. **Paid calls per
click: 0. Credits: 0.** No call starts on page load except reading the
connection (`status`, database only) and the page list (`pages`, one
platform read of up to 500 pages).

## Connect

- **Webflow:** screen -> `sites` (token checked, not stored) -> customer
  picks a site -> `connect` (token checked again, site must be in the list,
  stored encrypted).
- **Wix / Shopify:** screen -> `oauth/start` (plan checked; refused with
  `coming_soon` unless the platform is in `SITE_FIX_LIVE_PLATFORMS` or the
  person is staff; state signed
  with HMAC, bound to organization, project, person and platform, valid 15
  minutes) -> platform install screen -> `GET .../oauth/{platform}/callback`
  -> state verified, same person, project access checked again, plan checked
  -> platform exchange -> connection stored -> redirect to
  `/p/{project}/fix-it?connected=…` or `?error=…`.
  - Shopify: callback HMAC verified with the app secret and `shop` must be
    an exact `*.myshopify.com`; code exchanged with `expiring=1` (1 hour
    access token, 90 day refresh token).
  - Wix: external install flow. The install link is
    `https://www.wix.com/app-installer?appId=…&postInstallationUrl=<callback?state=…>`
    (+ `shareUrlId` while the app is unlisted). Wix returns `instanceId` and
    `signedInstance`; the signature (HMAC-SHA256 with the app secret) must
    verify, be under 15 minutes old and name the same instance. Then an app
    token for that instance reads the site name from `/apps/v1/instance`.
    The instance ID is stored.

## Apply (one click)

screen -> `apply` -> `Service.Apply`

1. Validate: trimmed, not blank, title at most 200 and description at most 500 characters.
2. Plan check (`Publishing` feature), load connection, decrypt secret.
3. In one transaction: advisory lock on (project, page), read the live page,
   skip fields that already hold the new value, write the rest, record one
   `go_site_fixes` row per changed field.

Platform requests per click:

| Platform | Requests                                                                  |
| -------- | ------------------------------------------------------------------------- |
| Webflow  | 2 (read, write both SEO fields)                                           |
| Wix      | 3 (read, read own tags, PATCH merged tags with `publish: true`); + 1 token call at most every ~4 hours |
| Shopify  | 2 products (read, `productUpdate`); pages 2-3 (`metafieldsSet`, `metafieldsDelete` when a field is cleared); + 1 refresh at most hourly |

A double click: the second waits for the lock, reads the new value and
writes nothing.

## Tokens that expire

- Wix: an app token per instance is cached in memory until 5 minutes
  before it lapses.
- Shopify: 5 minutes before expiry the refresh token is spent once (one
  mutex per process), the new pair is kept in memory for concurrent
  requests and stored with a conditional `UPDATE ... WHERE
  secret_ciphertext = old`.

## Undo

`undo` -> lock the page, read it live; only if the field still holds what
Uplumo wrote, write the old value back and mark the fix `undone`.

## Publish

- Webflow: `publish` reads the site's custom domains and publishes the
  whole site. Webflow allows one publish a minute.
- Wix: each saved fix publishes that page's tags only. A site never
  published answers `DRAFT_SAVED_NOT_PUBLISHED`; the change is saved.
- Shopify: changes are live at once; `publish` answers `no_publish`.
