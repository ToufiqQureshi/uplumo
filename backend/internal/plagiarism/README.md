# Plagiarism check

Checks whether a content editor draft's text already appears on other
websites, through Copyscape Premium (a search of the whole public web).
Pages on the project's own website are left out.

| File            | What it holds                                                    |
| --------------- | ---------------------------------------------------------------- |
| `plagiarism.go` | `Service.Check`, `Service.Price`, weekly reuse                   |
| `copyscape.go`  | Copyscape client and its price (3c / 200 words, 1c / 100 more)   |
| `handler.go`    | `GET .../content/plagiarism/price`, `POST .../content/plagiarism`|

Table: `go_plagiarism_checks` (one saved result per website and text).
Off unless Railway has `COPYSCAPE_USERNAME` and `COPYSCAPE_API_KEY`.
Longest text: `plans.PlagiarismMaxWords` (3,000 words).
