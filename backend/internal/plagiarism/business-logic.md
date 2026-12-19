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
- Off by default (19 Dec 2026, owner): live, Google exact-phrase search
  missed known copies, so the route is not mounted, the price is not listed
  and the editor shows no button unless `PLAGIARISM_ENABLED=true`. It comes
  back only on a source that finds copies reliably.
