# Staff console

`/staff` is the staff-only business console with its own shell (no product sidebar): Overview, Subscriptions, Customers, Marketing, Finance, Support, Careers and Activity. The shell scrolls itself (`h-dvh overflow-y-auto`), because the app's body does not scroll. The app sidebar shows **Staff console** only when `/api/v1/admin/access` says `staff: true`; anyone else opening `/staff` sees the normal not-found page, and the Go API answers 404.

- `StaffLayout.tsx`: auth gate, staff check, tab navigation. Routes in `src/routes/staff/`.
- `OverviewPage.tsx`, `SubscriptionsPage.tsx`, `MarketingPage.tsx`, `FinancePage.tsx`, `ActivityPage.tsx`: read-only views of `backend/internal/staff`.
- `SupportPage.tsx`: the support desk. Every report sent from `/support` with its screenshot, Open / Closed / All filter, staff replies (emailed from support@uplumo.com, signed with the staff name and Team Uplumo), Close / Reopen (`backend/internal/support`).
- `CareersPage.tsx`: every job application sent from `/careers`: candidate, role, note, links, CV download, status (new, shortlisted, rejected, hired) and delete (`backend/internal/careers`).
- `CustomersPage.tsx` + `UserActionDialog.tsx`: user table, CSV export, Block / Unblock / Delete.
- `staffApi.ts` (console contract, money formatting) and `customersApi.ts` (customer list, staff access).
- `StaffParts.tsx`: stat tiles, sections, count bars, query states.
