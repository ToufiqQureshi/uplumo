# Careers: flow

> Internal guide for developers and coding agents. Verify against the code and tests before changing it.

## Apply (public, no login)

1. `/careers` is rendered once at startup from `careers.Roles()`. "Apply for this role" links to `#apply` and `careers.js` selects the role.
2. `careers.js` checks required fields and the CV (PDF, 5 MB) in the browser, then `POST /api/v1/careers/applications` as `multipart/form-data` with `credentials: "omit"`.
3. `handler.submit`: per-network limit (10 per hour, Redis via `emailauth.RedisLimiter`, fails open when Redis is down) → body capped at 5 MB + 64 KB (`MaxBytesReader`, 413 above) → honeypot field `website` filled: answers 201 and saves nothing → `Service.Submit`.
4. `Service.Submit` validates every field (`validate`, `validateCV`: must start with `%PDF-`), then one `INSERT`. A second application from the same email (any letter case) for the same role hits the unique index and answers 409 `already_applied`.
5. Errors come back as `invalid_<field>`, so the form marks that field.

## Staff

`WithSession` → `IsStaff` (verified email in `STAFF_EMAILS`), else 404 like every staff route.

- List: newest 500, without CV bytes (`cvBytes` is the size).
- CV: the PDF as a download, `nosniff`, `sandbox` CSP, `no-store`.
- Status: `new`, `shortlisted`, `rejected`, `hired`; records who changed it and when.
- Delete: removes the row and CV for good.

## Paid calls

None. No provider, no credits. Storage is our own Postgres.
