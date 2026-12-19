# Business logic

- Priced by length like Copyscape (3c for 200 words, 1c per 100 more),
  converted at the usual credit rate, so it is never sold below cost:
  1,000 words is 141 credits. The price is shown before the click and the
  server refuses a check whose shown price no longer matches.
- Copyscape gets a spend limit equal to that price, so it cannot bill more.
- Nothing is charged when Copyscape fails, and a failed check is not saved.
- The project's own website never counts as a copy.
- Text is not stored, only its hash and the result.
- Google exact-phrase search was tried first (18-19 Dec 2026) and missed
  known copies live, so it was replaced.
