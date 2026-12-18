import type { Finding, Report } from "./growmyAgentApi";

/** "Dec 11" from an ISO time. */
export function shortDate(iso: string) {
  return new Date(iso).toLocaleDateString("en-US", {
    day: "numeric",
    month: "short",
  });
}

/** Calendar days from then to now on the viewer's clock, never below
 *  zero: written yesterday evening reads "yesterday", not "today". */
function daysAgo(iso: string, now = new Date()) {
  return Math.max(
    0,
    Math.round((localDay(now) - localDay(new Date(iso))) / 86_400_000),
  );
}

/** Midnight of d's local date, as a UTC timestamp (no daylight-saving gaps). */
function localDay(d: Date) {
  return Date.UTC(d.getFullYear(), d.getMonth(), d.getDate());
}

/** "today", "yesterday" or "6 days ago". */
export function ageLabel(iso: string, now = new Date()) {
  const days = daysAgo(iso, now);
  if (days === 0) return "today";
  if (days === 1) return "yesterday";
  return `${days} days ago`;
}

/**
 * The site audit the report missed: the newest audit when it finished
 * after the report was written and is not the one the report read.
 */
export function missedAudit(report: Report, latestAuditAt?: string | null) {
  if (!latestAuditAt) return null;
  const latest = new Date(latestAuditAt).getTime();
  if (latest <= new Date(report.generatedAt).getTime()) return null;
  if (report.audit && new Date(report.audit.completedAt).getTime() >= latest) {
    return null;
  }
  return latestAuditAt;
}

/**
 * What a finding card says under its title. The model's "why" usually
 * repeats the rule's detail, so the detail shows only without a why.
 */
export function findingLines(f: Finding) {
  return {
    detail: f.why ? "" : f.detail,
    why: f.why,
    next: f.next,
  };
}

/** The host of a domain or URL, lower case and without "www.". */
function bareHost(raw: string) {
  const value = raw.trim().toLowerCase();
  if (!value) return "";
  try {
    const host = new URL(value.includes("://") ? value : `https://${value}`)
      .hostname;
    return host.replace(/^www\./, "");
  } catch {
    return "";
  }
}

/**
 * The path of a link to the website's own pages ("/pricing"), so answers
 * do not repeat the domain; null for other hosts or what is not a URL.
 */
export function ownSitePath(href: string | undefined, domain: string | null) {
  if (!href || !domain || !/^https?:\/\//i.test(href)) return null;
  const site = bareHost(domain);
  if (!site) return null;
  try {
    const url = new URL(href);
    if (url.hostname.toLowerCase().replace(/^www\./, "") !== site) return null;
    return decodeURI(url.pathname) + url.search + url.hash;
  } catch {
    return null;
  }
}
