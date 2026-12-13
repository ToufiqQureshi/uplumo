/* Technical checks produced by the site crawler. */
export const AUDIT_TECHNICAL_ISSUE_TYPES = {
  "ai-training-bots-blocked": {
    severity: "info",
    title: "AI training crawlers are blocked",
    explanation:
      "These bots are used for training. Blocking them is a choice and does not lower your AI readiness score.",
    howToFix:
      "Review their robots.txt rules only if you want to allow training use.",
  },
  "external-checks-pending": {
    severity: "info",
    title: "External link checks are queued",
    explanation:
      "External links and image sizes are checked separately so they do not delay other site scans.",
    howToFix: "Refresh this audit after the queued checks finish.",
  },
  "external-checks-incomplete": {
    severity: "info",
    title: "Some external links or images could not be checked",
    explanation:
      "The audit could not verify every external link or image within its safety limits.",
    howToFix:
      "Review unverified destinations manually; some sites block automated checks or did not respond in time.",
  },
  "invalid-html-language": {
    severity: "warning",
    title: "Missing or invalid HTML language",
    explanation:
      "Without a valid language, browsers and search engines cannot reliably identify the language of the page.",
    howToFix:
      'Add a valid language tag for the page\'s language, such as lang="en", on the html element.',
  },
  "missing-viewport": {
    severity: "warning",
    title: "Missing mobile viewport",
    explanation:
      "Mobile browsers may render the page at desktop width, making content hard to read.",
    howToFix:
      "Add a viewport meta tag with width=device-width and an appropriate initial scale.",
  },
  "multiple-titles": {
    severity: "warning",
    title: "Multiple title tags",
    explanation:
      "Search engines may select an unintended title when a page declares more than one.",
    howToFix: "Keep one descriptive title element in the page head.",
  },
  "multiple-descriptions": {
    severity: "warning",
    title: "Multiple meta descriptions",
    explanation:
      "Multiple descriptions provide conflicting snippets to search engines.",
    howToFix: "Keep one relevant meta description in the page head.",
  },
  "multiple-canonicals": {
    severity: "warning",
    title: "Multiple canonical tags",
    explanation:
      "Different canonical tags can make the preferred URL ambiguous.",
    howToFix:
      "Keep one canonical link in the head pointing to the preferred page.",
  },
  "relative-canonical": {
    severity: "warning",
    title: "Relative canonical URL",
    explanation:
      "A relative canonical can resolve differently when the page moves or a base URL changes.",
    howToFix: "Use the full absolute HTTPS URL in the canonical link.",
  },
  "bad-canonical-target": {
    severity: "warning",
    title: "Canonical points to an unavailable page",
    explanation:
      "A canonical target that redirects, errors or is noindex may not be a suitable page to index.",
    howToFix: "Point the canonical at an indexable, successful final URL.",
  },
  "sitemap-noindex": {
    severity: "warning",
    title: "Sitemap includes a noindex page",
    explanation:
      "The sitemap asks search engines to discover a page that also asks not to be indexed.",
    howToFix:
      "Remove the URL from the sitemap or remove noindex if the page should appear in search.",
  },
  "sitemap-blocked": {
    severity: "warning",
    title: "Sitemap URL blocked by robots.txt",
    explanation:
      "Search engines cannot crawl a listed URL when the site blocks it in robots.txt.",
    howToFix: "Allow the URL in robots.txt or remove it from the sitemap.",
  },
  "sitemap-noncanonical": {
    severity: "warning",
    title: "Sitemap includes a non-canonical URL",
    explanation:
      "A sitemap should list the preferred URL rather than another URL that points away.",
    howToFix: "Replace the listed URL with its canonical URL.",
  },
  "hreflang-no-self": {
    severity: "warning",
    title: "Hreflang has no self-reference",
    explanation:
      "A language group without a self-reference can be harder for search engines to interpret.",
    howToFix:
      "Add an alternate hreflang link pointing to this page in its own language.",
  },
  "hreflang-no-default": {
    severity: "info",
    title: "Hreflang has no x-default",
    explanation:
      "A default version helps visitors whose language does not match another alternate.",
    howToFix: "Consider adding an x-default alternate for the fallback page.",
  },
  "hreflang-not-reciprocal": {
    severity: "warning",
    title: "Hreflang alternate does not link back",
    explanation:
      "Language alternates need reciprocal links so search engines can verify the relationship.",
    howToFix: "Add a matching return hreflang link on the alternate page.",
  },
  "hreflang-bad-target": {
    severity: "warning",
    title: "Hreflang points to a redirect or error",
    explanation:
      "A language alternate that redirects or errors may not be usable as the intended version.",
    howToFix: "Point each alternate directly to its live final URL.",
  },
  "http-links": {
    severity: "warning",
    title: "HTTPS page links to HTTP",
    explanation:
      "Visitors following an insecure link can lose HTTPS protection.",
    howToFix: "Link directly to the HTTPS version where available.",
  },
  "insecure-form": {
    severity: "critical",
    title: "Form submits over HTTP",
    explanation:
      "Information submitted to an HTTP endpoint can be exposed in transit.",
    howToFix:
      "Change the form action to an HTTPS endpoint and confirm it handles the submission.",
  },
  "internal-nofollow": {
    severity: "info",
    title: "Internal links use nofollow",
    explanation:
      "Nofollow can prevent crawlers from following links to useful pages.",
    howToFix:
      "Remove nofollow from ordinary internal links when those pages should be crawled.",
  },
  "images-missing-size": {
    severity: "warning",
    title: "Images lack width or height",
    explanation:
      "Without dimensions the browser may shift content while images load.",
    howToFix:
      "Set appropriate width and height attributes or reserve space with an aspect ratio.",
  },
  "large-image": {
    severity: "warning",
    title: "Large image",
    explanation:
      "Large image files can slow page loading, especially on mobile connections.",
    howToFix:
      "Resize or compress the image and use an efficient format appropriate for its content.",
  },
  "missing-hsts": {
    severity: "warning",
    title: "The site sends no HSTS header",
    explanation:
      "Without HSTS, a browser may still open the insecure http:// version of the site.",
    howToFix:
      "This is one server setting, not a per-page fix: send Strict-Transport-Security with a positive max-age on every HTTPS response, after confirming HTTPS works across the domain.",
  },
  "broken-external-link": {
    severity: "warning",
    title: "External link returns an error",
    explanation:
      "A link to an unavailable external page can frustrate readers.",
    howToFix:
      "Check the destination and update or remove the link if it is no longer valid.",
  },
  "host-not-redirected": {
    severity: "critical",
    title: "The site opens with and without www",
    explanation:
      "Both addresses show the site, so search engines see two copies of every page. Links and rankings are split between them, and every page shows up as a duplicate.",
    howToFix:
      "Pick one address for the site and permanently (301) redirect the other one to it, page for page (/about on the other address goes to /about on the main one). Most hosts, CDNs and website builders have a setting for this. Then give every page a canonical tag on the main address. One fix: it also clears the duplicate titles, descriptions and pages this causes.",
  },
  "http-not-redirected": {
    severity: "critical",
    title: "HTTP does not redirect to HTTPS",
    explanation:
      "The insecure http:// address shows the site instead of sending visitors to https://. Search engines can index both copies and visitors can stay on the insecure one.",
    howToFix:
      'Permanently (301) redirect every http:// address to the same https:// address. Most hosts, CDNs and website builders have an "always use HTTPS" setting for this. After that, add the HSTS header.',
  },
  "missing-canonical": {
    severity: "info",
    title: "Pages have no canonical tag",
    explanation:
      "A canonical tag tells search engines which address is the real one when a page can be reached in more than one way (with parameters, with or without www, /index.html).",
    howToFix:
      'Add <link rel="canonical" href="..."> to each page\'s head, pointing at the page\'s own full address on the main host. Most CMS and SEO plugins can add it to every page at once.',
  },
  "links-to-other-host": {
    severity: "warning",
    title: "Internal links use the other address (www or not)",
    explanation:
      "Your own pages link to the other address of the site. Each click goes through a redirect, or opens a duplicate copy when there is no redirect.",
    howToFix:
      "Change these links to the site's main address. In most sites they come from the menu, footer or a hard-coded link in the template, so one edit fixes every page.",
  },
  "missing-open-graph": {
    severity: "info",
    title: "Pages have no share preview (Open Graph)",
    explanation:
      "When someone shares the page on social networks or in a chat app, it shows without a proper title or image, so fewer people click.",
    howToFix:
      "Add og:title, og:description and og:image tags to each page's head. Most CMS and SEO plugins fill them from the page title, description and featured image.",
  },
  "invalid-structured-data": {
    severity: "warning",
    title: "Structured data (JSON-LD) does not parse",
    explanation:
      "A JSON-LD block on the page is not valid JSON. Search engines skip it silently, so the business details, reviews or FAQs in it never reach the results.",
    howToFix:
      "Run the page through Google's Rich Results Test, fix the JSON syntax it points at (a missing comma or quote, a stray trailing comma) and check again. Search engines ignore the whole block until it parses.",
  },
  "internal-link-redirect": {
    severity: "warning",
    title: "Internal links point to a redirect",
    explanation:
      "Your own pages link to an address that redirects. Every click and every crawl takes an extra hop, which slows pages and wastes the crawl time search engines give your site.",
    howToFix:
      "Change these links to the page's final address (shown for each one). Old addresses usually sit in the menu, footer or old posts; each changed link saves a redirect hop for visitors and search engines.",
  },
} as const;
