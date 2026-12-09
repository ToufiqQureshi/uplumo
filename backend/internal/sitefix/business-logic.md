# Business rules

- **No credits, no Uplumo cost.** Only the customer's own platform API is
  called. Nothing runs on a timer.
- **Paid plans only.** Every read and write of a website needs the
  `Publishing` feature, like publishing drafts to WordPress.
- **Nothing is lost.** Each changed field stores the value it replaced.
  Undo never overwrites a change made on the website afterwards.
- **One write per click.** A per-page advisory lock means a double click or
  two replicas cannot both record the same change.
- **The other field is never cleared.** A title fix sends the live
  description back unchanged (Webflow replaces the whole SEO object).
- **Publishing is explicit.** Webflow publishes the whole site, including
  unrelated design edits, so Uplumo never publishes on its own; the button
  says so.
- **Tokens stay on the server.** Encrypted at rest, never returned, never
  logged; platform error bodies are drained and never shown.
- **Same ranges as the audit.** Lengths are counted in characters so
  non-Latin titles are judged fairly.
- **Workspace scope.** Every query is keyed by organization and project.
