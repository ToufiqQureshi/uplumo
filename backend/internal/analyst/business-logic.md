# Business rules

- **Free to run.** A brief reads only free Google APIs and Uplumo's own
  stored data. It never starts a rank check, audit, keyword lookup or model
  call, so no credits are charged and no provider is billed. Tests assert
  the reader is called once per week per website.
- **Preview reuse.** A preview made in the last hour is shown again, so
  repeated clicks do not use up the website's Google API quota.
- **A paid add-on, not part of any plan** (owner, 9 Dec 2026). Preview and
  the email need a running Rifza add-on (`billing.RifzaGate`). An add-on
  that ends stops the next email (`skipped`). Staff workspaces always have
  it.
- **The add-on is bought 30 days at a time.** ₹5,499 or $69 + tax, one
  payment, not a subscription (owner chose this over a second recurring
  subscription, which the billing model does not support). Every paid plan
  can buy it; the free plan cannot.
- **Renewing early loses nothing.** The days add to the end of the time
  already bought, and unused Rifza credits of a running period stay. An
  ended period's credits do not come back.
- **Rifza's credits are its own.** Each purchase grants 15,000 Rifza
  credits in `go_rifza_access`, never workspace credits, so Rifza cannot
  spend the plan's credits by itself. At most about $11.70 of provider cost
  per purchase against ₹5,499 / $69.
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
