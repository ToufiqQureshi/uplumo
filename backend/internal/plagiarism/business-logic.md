# Business logic

- The price is flat and shown before the click (40 credits); provider cost is
  about 16 credits, so the check is never sold below cost.
- Nothing is charged when no search answered, and a failed check is not
  saved, so a retry is not answered with an empty result.
- The website's own pages never count as copies (the domain and its
  subdomains are left out), nor do ads.
- The score is the share of searched sentences found nowhere else. It is a
  sample, not proof: the screen says six sentences were checked.
- Text is not stored, only its hash and the result.
