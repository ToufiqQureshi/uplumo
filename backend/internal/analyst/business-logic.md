# Business rules

- **Free to run.** A brief reads only free Google APIs and Uplumo's own
  stored data. It never starts a rank check, audit, keyword lookup or model
  call, so no credits are charged and no provider is billed. Tests assert
  the reader is called once per week per website.
- **AI visibility lines need real numbers.** The brief calls the share of AI
  answers naming you up or down only when both checks have at least 5
  answers and it moved 5 points or more (`aiShareStep`, `minAIAnswers`). The
  site it names is the one cited most in answers that left you out, counted
  once per answer, with blog.x.com and x.com as one site.
- **Preview reuse.** A preview made in the last hour is shown again, so
  repeated clicks do not use up the website's Google API quota.
- **A paid add-on, not part of any plan** (owner, 9 Dec 2026). Preview and
  the email need a running GrowMy add-on (`billing.RifzaGate`). An add-on
  that ends stops the next email (`skipped`). Staff workspaces always have
  it.
- **The add-on is bought 30 days at a time.** ₹5,499 or $69 + tax, one
  payment, not a subscription (owner chose this over a second recurring
  subscription, which the billing model does not support). Every paid plan
  can buy it; the free plan cannot.
- **Renewing early loses nothing.** The days add to the end of the time
  already bought, and unused GrowMy credits of a running period stay. An
  ended period's credits do not come back.
- **GrowMy's credits are its own.** Each purchase grants 15,000 GrowMy
  credits in `go_rifza_access`, never workspace credits, so GrowMy cannot
  spend the plan's credits by itself. At most about $11.70 of provider cost
  per purchase against ₹5,499 / $69.
- **GrowMy spends only GrowMy credits by itself.** Every chat model step and
  DataForSEO lookup is held against the add-on's credits and settled at the
  real cost; unused credits of a hold go back. The plan's credits are used
  only after the customer clicks "Use plan credits" for that question.
  Holds a restart left open are given back after an hour.
- **Staff questions are free.** Uplumo staff workspaces test GrowMy on
  Uplumo's money (owner, 10 Dec 2026): their questions are sponsored, take
  no credits, and still count toward the global daily brake.
- **The weekly report runs without a click** (owner's exception, 10 Dec
  2026): one model call per website per ISO week, only on GrowMy credits, only
  while the add-on runs with credits left. A failed week is not retried by the
  job, so a broken provider cannot drain credits; the owner can retry.
- **Nothing GrowMy proposes runs by itself.** A proposal waits for the owner's
  Approve; it is approved once (a conditional update), and an audit started
  this way follows the same plan limits as the Site Audit screen and costs no
  credits.
- **The report says only what the data says.** The model explains findings
  computed by rules; it cannot add findings, pages or numbers, and anything
  that is not the JSON asked for is dropped.
- **GrowMy's memory is the owner's.** Every fact is shown under What GrowMy
  knows; the owner edits or deletes any of them. GrowMy only adds (at most
  3 per answer) and never changes or deletes a fact by itself. Facts are
  passed to the model as data, not instructions.
- **A mistaken delete can be undone.** Undo saves the last deleted fact again
  through `memory/add`, so the 30-fact limit and the duplicate check still
  hold and a double click saves it once. It comes back as the owner's fact,
  at the end of the list. Undo is offered until something else is added.
- **One business, one memory.** GrowMy also reads the project's Context page
  (business overview, goal, positioning, competitors, key pages: at most five
  lines of 300 characters, so a bounded part of every prompt), never asks
  what it already answers, and shows those lines read-only with a link to
  edit them there. The Context page and connected agents get GrowMy's facts
  as `growmyFacts`, read-only. Why: the same business was written twice and
  the two copies disagreed.
- **Memory is bounded** (30 facts, 300 characters each, per website), because
  it is sent with every model step and so costs credits on every answer.
- **One question at a time.** GrowMy asks the owner at most one question per
  answer, and only about a topic it does not know yet.
- **One question is paid once.** The browser's idempotency key claims the
  question; a double click or retry gets the stored answer.
- **An answer's cost is bounded.** At most 6 model steps and 3 fixed-size
  lookups; the model cannot ask for more rows than the request allows.
- **No invented numbers.** GrowMy is told to call a tool before stating a
  number and to say when a source is not connected. It cannot change the
  website, publish or email from the chat.
- **Customer data stays private.** OpenRouter providers that collect data
  are excluded; providers above $1 / $5 per million tokens are excluded.
- **Reminders, because nothing renews by itself.** Owners and admins get
  one email three days before the end and one on the last day. Each is
  claimed with a conditional update, so replicas send it once; a send that
  reaches nobody is tried again next tick.
- **One email per website per week.** A partial unique index on
  `(project_id, week)` and `SKIP LOCKED` claims stop two server replicas
  from sending twice. A retry never resends to a recipient already sent.
- **Never late.** A schedule turned on (or moved to another day) after this
  week's send time waits for next week, so nobody gets a surprise email.
- **Only what the data supports.** Empty sections and numbers with no data
  are left out; a week with nothing to say sends nothing. Key events show
  only when the Analytics property records any.
- **One broken source does not break the brief.** It is left out and logged;
  its partial data is never used.
- **Workspace scope.** Every read and write is keyed by organization and
  project; another workspace's project answers not found.
