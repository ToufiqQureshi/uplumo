# Business rules

- **No credits, no Uplumo cost.** Only the customer's own platform API is
  called. Nothing runs on a timer.
- **No promise before the review.** Wix and Shopify apps need the
  platform's review before real customers can install them, so until a
  platform is in `SITE_FIX_LIVE_PLATFORMS` the screen calls it coming soon
  and the server refuses to start its install. Staff can still install, to
  test. Webflow needs no review.
- **Paid plans only.** Starting an install, finishing it and every read and
  write of a website need the `Publishing` feature.
- **Nothing is lost.** Each changed field stores the value it replaced.
  Undo never overwrites a change made on the website afterwards.
- **One write per click.** A per-page advisory lock means a double click or
  two replicas cannot both record the same change.
- **The other field is never cleared.** Webflow gets the live value of the
  untouched field; Wix replaces all of a page's tags, so its own tags are
  read and merged first (robots, canonical and the rest stay).
- **Publishing is the customer's click.** Webflow publishes the whole site,
  so only the **Publish site** button does it, with a warning. On Wix and
  Shopify the **Save** click is what goes live, and the screen says so.
- **An install cannot be hijacked.** The state is HMAC-signed, expires in
  15 minutes and is bound to the person, project, organization and
  platform; the callback re-checks project access. Shopify's own HMAC and
  an exact `myshopify.com` host are required; Wix's instance is trusted only
  inside a fresh `signedInstance` signed with the app secret.
- **A spent refresh token never locks a store out.** Shopify refresh tokens
  work once, so rotation is serialized and the new pair stored at once; if
  storing fails, the next request stores it before using it.
- **Secrets stay on the server.** Encrypted at rest, never returned, never
  logged; platform error bodies are drained and never shown.
- **Same ranges as the audit.** Lengths are counted in characters so
  non-Latin titles are judged fairly.
- **Workspace scope.** Every query is keyed by organization and project.
- **Only the connected site.** A Webflow token can reach several sites, so
  every page read checks the page's `siteId` against the connected site
  before anything is written.
