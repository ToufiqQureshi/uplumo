# How the free audits work

1. Paste a page URL into the SEO or AEO audit. Both reports use the same page sample.
2. The checker reads the initial HTML and headers. It looks for robots.txt, llms.txt and one sitemap candidate after following the page's redirects. It samples up to six additional same-origin URLs from content links, canonical declarations and redirects.
3. SEO checks technical search controls, page metadata, JSON-LD syntax and page-level Chrome field data when available. AEO checks provider-specific crawler rules, Google snippet controls and text in the initial HTML.
4. The report shows findings with evidence and a fix where warranted. Related-page findings include broken links, redirect chains, canonical conflicts, similar primary text and inconsistent structured prices for matching product identifiers. The report shows a score for every successfully sampled HTML URL. Broken internal links in the sample are scored once on the submitted URL; other cross-page findings carry no score penalty. Failed fetches show their status and any observed problem. Sampled pages use the existing HTML response and site crawler rules without additional field-data lookups. Sitemap discovery is an observation and carries no score penalty. The top of the report lists up to 5 fixes in order, each with the points it adds. If crawler rules cannot be read, both reports show partial results.
5. You can print the report to PDF or download a Word copy. Both displays use the same findings.

Complete reports are cached for 24 hours and partial reports for 10 minutes.
Google indexing status and live AI citations
require separate data sources.
