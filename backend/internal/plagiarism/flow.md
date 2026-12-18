# Flow

Content editor (Score tab) -> "Check plagiarism (40 credits)" ->
`POST /content/plagiarism {text, idempotencyKey}` -> `Service.Check`

1. Text checks: at least 60 words, at most 100,000 characters. Too short or
   without full sentences answers 400 and buys nothing.
2. The same text (case and spacing ignored) on the same website within 7
   days is answered from `go_plagiarism_checks`: **0 paid calls, 0 credits.**
3. Otherwise one budgeted DataForSEO operation (`DoBudgetedWithDelivery`):
   one hold of the flat price (`billing.PlagiarismCheckUSD`, 40 credits),
   then up to **6 live Google searches** (`serp/google/organic/live/advanced`,
   depth 10, about $0.002 each), in parallel, each an exact phrase. Provider
   cost is recorded per search. A result counts only when its title or
   snippet carries 6 consecutive words of the sentence (Google answers an
   unfound quoted phrase with loose matches); Google redirect links are
   replaced by the breadcrumb address.
4. The customer is charged the flat 40 credits once if at least one search
   answered; if none did, nothing (`ErrNothingDelivered`), and nothing is
   saved. The browser's idempotency key makes a double click charge once.

**Paid calls per click: 0 (reused) or up to 6 searches. Credits: 0 or 40.**
