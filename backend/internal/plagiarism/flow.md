# Flow

Content editor (Score tab) -> `GET /content/plagiarism/price` (free; 404
hides the card) -> button "Check plagiarism (N credits)", N from the price
table for the draft's word count -> `POST /content/plagiarism {text,
credits, idempotencyKey}` -> `Service.Check`

1. 60 to 3,000 words, else 400 and nothing is bought.
2. The same text (case and spacing ignored) on the same website within 7
   days is answered from `go_plagiarism_checks`: **0 paid calls, 0 credits.**
3. The server prices the text itself; if it differs from the credits the
   screen showed, 409 `price_changed` and nothing is bought.
4. One spend-guard hold of Copyscape's price, then **1 Copyscape search**
   (`o=csearch`, spend limit `l` = that price, own site ignored), 60 s
   timeout, never retried.
5. Answer: the customer is charged the shown credits and the provider cost is
   recorded. Error: nothing charged, nothing saved.

**Paid calls per click: 0 (reused) or 1. Credits: 0 or the price shown.**
