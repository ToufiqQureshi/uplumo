# AI visibility: rules that protect money and trust

- **Nothing paid on load.** Tabs read saved answers. Test a question and
  Look up any brand buy only after a submit in the same page load; an opened
  URL, reload or redirect fills the form and waits. Why: an expired cache
  plus an old bookmark used to buy a lookup with no click.
- **No automatic retries, in the browser or the server.** A Prompt Explorer answer that did not search the web is shown as it is, not bought again. Paid queries set `retry: false`
  and ignore window focus and reconnect.
- **Cost before the click.** The tracker shows the estimate before saving or
  running; the run sends the approved credits and the server refuses a run
  whose cost grew. Look up any brand asks before a large charge. Holds settle
  to the real provider cost, never above the approved ceiling.
- **Credits round trip exactly.** A ceiling of n credits is held as
  `n / billing.CreditsPerProviderUSD` dollars and converts back to n credits
  (`billing.CreditsForUSD` ignores a millionth of a credit of float error).
- **Cheapest real answers.** ChatGPT and Gemini use the LLM Scraper standard
  queue ($0.0012) instead of live calls. Share of voice is computed from
  answers already bought, not from extra LLM Mentions tasks.
- **Measured means answered.** Failed or empty answers never count as "not
  named"; a question is a gap only when an engine answered and none named
  the brand. Changes compare only runs with the same questions, engines and
  market (`scopeKey`).
- **Alerts only compare like with like.** Two runs are compared only when
  their `scopeKey` matches, and only question/engine pairs that both got a
  real answer. A failed or recovered collection never shows as a change. A
  tracked competitor is never announced as a "new" business, and an answer
  is "newly negative" only if the earlier one was classified and was not.
- **Pay only for answers delivered.** An answer DataForSEO accepted but
  never returned is refunded when the run ends, once (the run row records
  it), rounded down so it never exceeds the charge. Why: the customer paid
  for an answer they never saw.
- **AI Mode only in its languages.** Saving a tracker with Google AI Mode
  and a language AI Mode lacks is refused, because DataForSEO bills a task
  it rejects.
- **One project, one website.** The tracker's website must be the project's
  own site (any of its hosts); saving another is refused, so a plan's
  website allowance holds. Competitors are free to choose.
- **A check is read with its own setup.** The Overview and Answers read the
  latest check with the brand and site it ran for, not today's setup, so a
  changed setup never relabels old answers.
- **No technical text to customers.** Tracking errors answer with fixed
  messages (`trackingFailure`); storage wrappers never reach the screen.
- **Proof for every number.** Every cell opens the saved answer text,
  recommended businesses and citations, so an agency can show a client
  exactly what AI said.
- **One run at a time per project**, guarded by the server (`409`) and an
  Idempotency-Key on the run request.
- **Source groups come from the answers, not from lists.** A site is a
  competitor website when its name matches a business AI or the customer
  named, by letters ("Hospitality Minds" and hospitalityminds.com; a short
  name must match exactly), or when AI cites its home page. A listing is a
  site with a cited page whose address, title or quoted words (the link's
  `#:~:text=` part) name a known business. A site that is not a listing is
  also a competitor website when its cited page title carries its own name
  and at least half the answers citing it say that name (a business quoted
  on its service page, not its home page). Everything else is content. Why: AI rarely links the businesses it names,
  and a list of directories or travel sites would only fit one country and
  one industry. AI's "names" that are really descriptions ("Hotel revenue
  management consulting") only count once they match a cited site.
- **A new tracker starts from the project's site and market** (its domain,
  country and language), never from one country. A country the AI engines
  do not cover falls back to the first one they do. Why: Uplumo is global;
  a United States project once opened on India.
- **Lists never hide names silently.** A long "Recommended" list shows four
  names and "+N more".
- **One page is counted once.** A cited link and a search result are the same
  page when they differ only by utm\_\* tags, the hash, www. or a trailing
  slash (ChatGPT adds utm_source to the links it cites). A title that is just
  the domain names no page, so the search result's real title is shown. A
  site known as a business by its home page shows the name AI gave it when
  that name starts with the site's name (peec.ai is "Peec AI"). Why: one
  page counted twice made "none of the 34 pages" wrong and listed a cited
  page again as "read but not cited".
- **"Get mentioned on" points at third-party pages only.** Never your site,
  a tracked competitor's, a recommended business's, or a cited home page
  (a home page is a business's own site, and the provider can misname a
  business, so a name alone does not catch it).
