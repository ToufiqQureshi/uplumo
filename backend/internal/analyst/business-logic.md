# Business rules

- **Free to run.** A brief reads only free Google APIs and Uplumo's own
  stored data. It never starts a rank check, audit, keyword lookup or model
  call, so no credits are charged and no provider is billed. Tests assert
  the reader is called once per week per website.
- **Preview reuse.** A preview made in the last hour is shown again, so
  repeated clicks do not use up the website's Google API quota.
- **Paid plans only.** Preview and the email need a plan with the
  `GoogleData` feature. A plan that ends stops the next email (`skipped`).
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
