# Careers

The public careers page (`/careers`) lists Uplumo's open roles, each with a
full job description, and takes applications through its own form: name,
email, phone, city, years of experience, links, a note and a PDF CV. Nothing
opens an email app. Staff read and manage applications in the staff console
(`/staff/careers`).

Hiring is India only (owner, 19 Dec 2026): every role is remote within India
and pay is in rupees.

## Code map

| File                                                         | Holds                                                                                                                                                                                                           |
| ------------------------------------------------------------ | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `roles.go`                                                   | The open roles and their descriptions: the one list both the page and the apply check read. Add, edit or close a role here.                                                                                     |
| `service.go`                                                 | Validation, save (CV in Postgres), staff list, CV read, status change, delete                                                                                                                                   |
| `handler.go`                                                 | `POST /api/v1/careers/applications` (public, multipart); staff: `GET /api/v1/staff/careers`, `GET /api/v1/staff/careers/{id}/cv`, `POST /api/v1/staff/careers/{id}/status`, `DELETE /api/v1/staff/careers/{id}` |
| `../site/templates/careers.html`                             | The page: roles from `Roles()`, then the apply form                                                                                                                                                             |
| `../site/static/careers.js`                                  | "Apply for this role" picks the role; the form posts with `fetch` and shows the answer                                                                                                                          |
| `frontend/src/client/features/staff-console/CareersPage.tsx` | Staff list, filters, CV download, status, delete                                                                                                                                                                |

Table: `go_job_applications` (migration `00088_job_applications.sql`).

## Closing a role

Remove it from `roles` in `roles.go`. Applications already sent keep the
role's title (`role_title` is copied at submit), so staff still see it.
Never reuse a slug for a different job.
