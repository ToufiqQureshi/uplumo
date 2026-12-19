# Careers: business logic

- **India only.** Pay is in rupees and every role says "Remote, India". Change this only on the owner's word.
- **One list of roles.** `roles.go` feeds the page and the server check, so the form can never send a role the page does not show.
- **PDF only, 5 MB.** The smallest common CV format; checked by its first bytes, not its name. Staff download it; it is never shown inline from our origin.
- **No email app.** Candidates apply on our page; staff see everything in the staff console.
- **Spam stops at the door.** Honeypot, a per-network hourly limit and one application per email per role. Redis down means no limit, not a lost candidate.
- **Candidate data is private.** Only verified staff see applications; anyone else gets 404. The form says the details are used only for hiring, and staff can delete an application when a candidate asks.
