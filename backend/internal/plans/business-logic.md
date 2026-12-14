# Plans: website limits and the website add-on

- **Included websites.** Free 1, Basic 1, Pro 3, Business 10 (`Sites` in
  `catalog.go`). New websites stop at this number plus any running add-on
  (`billing.Service.SiteLimit`, enforced in `projects.Repository.CreateLimited`).
- **Website add-on.** Pack `sites_1`: one extra website for ₹999 (or $12),
  valid 30 days from payment (`SiteAddOnDays`). Every paid plan may buy it
  (`SiteAddOn` feature); Free may not. A customer buys one per extra website.
  The price on plan cards, the pricing page and the FAQ is read from the pack,
  so it cannot drift.
- **Retired 5-website pack.** `sites_5` (₹999 for 5 websites, Business only)
  is no longer sold. Bought rows still count by the `sites` stored on the
  payment row, so a running purchase lasts its full 30 days.
- **Expired add-ons.** Sites added under an add-on keep working after it ends,
  but no new site fits; add-ons that ran out one after another never stack
  into a permanent allowance (`billing.repository.addOnSites`).
- **No grandfathered limits.** There were no paying customers when Pro's
  websites went 10 -> 5 -> 3 and the keyword limits went to 50 / 200 / 400
  (14 Dec 2026), so every workspace stops at the current numbers.
- **Plan cards list only what the plan enforces.** Every card (pricing page,
  home page, in-app billing) is built by `Offers` and `Cards` in
  `offers.go` from the plan's own features and limits: rank tracking names
  `TrackedKeywords`, the Fix-it line (`FixItHighlight`) sits on exactly the
  plans with `Publishing`, and client reports on the plans with `GoogleData`.
