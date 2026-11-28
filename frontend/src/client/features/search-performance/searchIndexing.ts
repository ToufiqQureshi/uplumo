import type {
  IndexingPage,
  IndexingReport,
} from "@/client/features/search-performance/searchPerformanceApi";

/** How many pages one "Check with Google" click may send. The server
 *  refuses more. */
export const MAX_CHECK_PAGES = 10;

const numberFormat = new Intl.NumberFormat("en-US");

function pages(count: number): string {
  return `${numberFormat.format(count)} ${count === 1 ? "page" : "pages"}`;
}

/** The line above the tables: what the sitemap holds and how much of it
 *  Google showed. Null without a sitemap (the tab then says so). */
export function indexingSummary(
  report: Pick<IndexingReport, "counts" | "urlsTruncated">,
): string | null {
  const { inSitemap, seen, notSeen } = report.counts;
  if (inSitemap === 0) return null;
  const shown =
    seen === 0
      ? "Google showed none of them in the last 3 months"
      : `Google showed ${numberFormat.format(seen)} of them in the last 3 months`;
  const rest =
    notSeen === 0
      ? "every one appeared"
      : `${numberFormat.format(notSeen)} never appeared`;
  const lead = report.urlsTruncated
    ? `The first ${pages(inSitemap)} of your sitemaps`
    : `${pages(inSitemap)} in your sitemap`;
  return `${lead} · ${shown} · ${rest}.`;
}

/** What to do for a state, keyed by Google's own coverageState text. This is
 *  guidance wording, not business logic; a state not listed gets the generic
 *  line, and "Open in Google" always has the full reason. */
const COVERAGE_ADVICE: Record<string, string> = {
  "Submitted and indexed": "Google has this page. Nothing to do.",
  "Indexed, not submitted in sitemap":
    "Google has this page. Add it to your sitemap.",
  "Crawled - currently not indexed":
    "Google read the page and chose not to list it yet. Make it more useful or unique, link to it from other pages, then ask again later.",
  "Discovered - currently not indexed":
    "Google knows the page but has not read it yet. Link to it from important pages and wait.",
  "URL is unknown to Google":
    "Google has not found this page. Link to it from other pages and submit your sitemap.",
  "Page with redirect": "This address redirects. Google lists the target.",
  "Redirect error":
    "The redirect is broken or loops. Fix where it points, or remove it.",
  "Duplicate without user-selected canonical":
    "Google sees another page as the same. Add a canonical tag to the one you want.",
  "Duplicate, Google chose different canonical than user":
    "Google prefers another address. Check the canonical tag and make the pages different.",
  "Alternate page with proper canonical tag":
    "This page points to another as the main one. Fine if intended.",
  "Excluded by 'noindex' tag":
    "A noindex tag keeps it out. Remove the tag if you want it listed.",
  "Blocked by robots.txt":
    "robots.txt stops Google from reading it. Allow the page if you want it listed.",
  "Not found (404)":
    "The page does not exist. Restore it, or remove it from your sitemap.",
  "Soft 404":
    "The page looks empty to Google. Add real content, or return a proper 404.",
  "Server error (5xx)":
    "Your server failed when Google asked. Check your hosting, then ask again.",
};

const GENERIC_ADVICE = "Open it in Google to see the full reason.";

export function coverageAdvice(state: string): string {
  return COVERAGE_ADVICE[state] ?? GENERIC_ADVICE;
}

type CoverageGroup = {
  state: string;
  advice: string;
  pages: IndexingPage[];
};

/** Checked pages grouped by Google's coverageState, the biggest group first;
 *  ties keep Google's alphabetical order. Pages not checked yet are left out. */
export function groupByCoverage(urls: IndexingPage[]): CoverageGroup[] {
  const groups = new Map<string, IndexingPage[]>();
  for (const page of urls) {
    if (!page.inspection) continue;
    const state = page.inspection.coverageState || "No answer from Google";
    groups.set(state, [...(groups.get(state) ?? []), page]);
  }
  const result = [...groups.entries()].map(([state, items]) => ({
    state,
    advice: coverageAdvice(state),
    pages: items,
  }));
  // oxlint-disable-next-line unicorn/no-array-sort -- result is our own fresh array; lib target has no toSorted
  return result.sort(
    (a, b) => b.pages.length - a.pages.length || a.state.localeCompare(b.state),
  );
}
/** Reports Search Console has no API for. A link opens Google's own screen
 *  for the connected property. */
const CONSOLE_ONLY_REPORTS = [
  {
    section: "index",
    label: "Page indexing",
    purpose: "Every page Google found, and why some are not listed.",
  },
  {
    section: "removals",
    label: "Removals",
    purpose: "Hide a page from results for a while.",
  },
  {
    section: "manual-actions",
    label: "Manual actions",
    purpose: "Penalties Google applied by hand.",
  },
  {
    section: "security-issues",
    label: "Security issues",
    purpose: "Hacked content or malware Google found.",
  },
  {
    section: "core-web-vitals",
    label: "Core Web Vitals",
    purpose: "Real-visitor speed and stability, by page group.",
  },
  {
    section: "links",
    label: "Links",
    purpose: "Who links to you, and your internal links.",
  },
  {
    section: "performance/search-analytics/ai",
    label: "Generative AI report",
    purpose: "How your pages show in Google's AI features.",
  },
] as const;

export function searchConsoleLinks(property: string) {
  const resource = encodeURIComponent(property);
  return CONSOLE_ONLY_REPORTS.map((report) => ({
    section: report.section,
    label: report.label,
    purpose: report.purpose,
    href: `https://search.google.com/search-console/${report.section}?resource_id=${resource}`,
  }));
}

/** Does this address belong to the Search Console property? The server checks
 *  again; this only saves a round trip. `sc-domain:` covers every subdomain,
 *  a URL-prefix property one scheme, one host and the path below it. */
export function propertyCovers(property: string, address: string): boolean {
  if (address.length > 2048) return false;
  let url: URL;
  try {
    url = new URL(address);
  } catch {
    return false;
  }
  if (
    (url.protocol !== "https:" && url.protocol !== "http:") ||
    url.username ||
    url.password
  )
    return false;
  const host = url.hostname.toLowerCase();
  if (property.startsWith("sc-domain:")) {
    const domain = property.slice("sc-domain:".length).toLowerCase();
    return host === domain || host.endsWith(`.${domain}`);
  }
  let base: URL;
  try {
    base = new URL(property);
  } catch {
    return false;
  }
  return (
    url.origin.toLowerCase() === base.origin.toLowerCase() &&
    url.pathname.startsWith(base.pathname)
  );
}

/** The message under the sitemap box, or null when the address can be sent. */
export function sitemapInputError(
  input: string,
  property: string,
): string | null {
  const value = input.trim();
  if (!value) return "Enter the full sitemap address.";
  if (!propertyCovers(property, value))
    return "The sitemap must be on the website of this Search Console property.";
  return null;
}
