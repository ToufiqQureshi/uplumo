# Plagiarism check

Checks whether a content editor draft's text already appears on other
websites. Six of the draft's most distinctive sentences (whole sentences of
eight or more words, spread through the text) are searched on Google as exact
phrases; the pages that carry them, other than the website's own, are listed.

| File            | What it holds                                                       |
| --------------- | ------------------------------------------------------------------- |
| `plagiarism.go` | `Service.Check`: sentence picking, searches, result, weekly reuse   |
| `handler.go`    | `POST /api/v1/projects/{projectId}/content/plagiarism`              |

Table: `go_plagiarism_checks` (one saved result per website and text).
Price: `plans.PlagiarismCheckCredits` (40 credits, owner, 18 Dec 2026).
