import { sortBy } from "remeda";
import { getDomainWithoutSuffix } from "tldts";
import { citedSite } from "./aiVisibilityMetrics";
import type { TrackingAnswer, TrackingConfig } from "./trackingApi";

/**
 * Sorts the sites AI cites into what a customer can act on, from the saved
 * answers only (no provider call, no credits) and with no word or site list:
 *
 * - business: a business's own website. Its name matches a brand AI or the
 *   customer named (Hospitality Minds and hospitalityminds.com), AI cites
 *   its home page, or (for a site that is not a listing) its cited pages
 *   carry its own name in the title and most answers citing it say that
 *   name: AI recommends the business and quotes its service page.
 *   Competitors win here.
 * - listing: a site with a page about one business (a directory, review or
 *   profile page: the business's name is in the page address, its title or
 *   the words AI quoted from it, the link's #:~:text= part).
 *   The customer acts by getting listed there.
 * - content: everything else AI read (articles, roundups, videos, posts).
 *   The customer acts by getting into that content.
 *
 * AI rarely links the businesses it names, so names are matched to sites by
 * their letters, not by URL.
 */

export type SourceKind = "business" | "listing" | "content";

export type SourcePage = { url: string; title: string };

export type Source = {
  site: string;
  kind: SourceKind;
  /** For a business site: the name AI used, else the site. */
  name: string;
  /** Measured answers that cite the site. */
  answers: number;
  /** Of those, answers that do not name the customer. */
  withoutYou: number;
  /** Listing: names of the businesses whose pages AI read there. */
  profiles: string[];
  /** Listing: AI read a page about the customer on this site. */
  youListed: boolean;
  /** Up to three cited pages, most cited first. */
  pages: SourcePage[];
};

type Sources = Record<SourceKind, Source[]>;

const MIN_KEY = 4;
// A prefix match needs a longer name, so "hotel" does not match every hotel.
const MIN_PREFIX = 6;

/** Letters and digits only: "Hospitality Minds" is "hospitalityminds". */
export function letters(text: string): string {
  let decoded = text;
  try {
    decoded = decodeURIComponent(text);
  } catch {
    // keep as sent
  }
  return decoded.toLowerCase().replace(/[^\p{L}\p{M}\p{N}]/gu, "");
}

/** Whether a site's own name and a business name are the same business. */
function sameBusiness(label: string, name: string): boolean {
  if (label.length < MIN_KEY || name.length < MIN_KEY) return false;
  if (label === name) return true;
  if (label.length < MIN_PREFIX || name.length < MIN_PREFIX) return false;
  return name.startsWith(label) || label.startsWith(name);
}

/** A page's address without www., the hash, the query or a trailing slash. */
function pageKeyOf(url: string): string {
  try {
    const u = new URL(url);
    return `${u.hostname.replace(/^www\./, "")}${u.pathname.replace(/\/+$/, "")}`;
  } catch {
    return "";
  }
}

/**
 * Titles of the pages in AI's search results, by page. A cited link often has
 * only its domain as a title; the same page found in the search has the real one.
 */
function titlesFound(a: TrackingAnswer): Map<string, string> {
  const titles = new Map<string, string>();
  for (const p of a.details.searchResults) {
    const key = pageKeyOf(p.url);
    if (key && p.title) titles.set(key, p.title);
  }
  return titles;
}

/** A cited page's title, or the found one when the cited title is the domain. */
function pageTitle(
  cited: string,
  url: URL,
  found: Map<string, string>,
): string {
  const host = url.hostname.replace(/^www\./, "");
  if (cited && cited.toLowerCase() !== host) return cited;
  return found.get(pageKeyOf(url.href)) ?? "";
}

/**
 * The name AI gave a site already known to be a business by its home page,
 * when one starts with the site's name: peec.ai is "Peec AI".
 */
function nameStartingWith(
  names: Map<string, string>,
  siteLabel: string,
): string | undefined {
  if (siteLabel.length < MIN_KEY) return undefined;
  return [...names.entries()].find(([key]) => key.startsWith(siteLabel))?.[1];
}

/** The words AI quoted from a page (a #:~:text= link), as letters. */
function quoted(hash: string): string {
  const at = hash.indexOf(":~:text=");
  return at < 0 ? "" : letters(hash.slice(at + 8));
}

const measured = (a: TrackingAnswer) =>
  a.status === "completed" && a.answer.trim() !== "";

type SiteFacts = {
  answers: Set<string>;
  withoutYou: Set<string>;
  pages: Map<string, { title: string; quotes: string; answers: number }>;
};

export function classifySources(
  answers: TrackingAnswer[],
  config: Pick<TrackingConfig, "brand" | "domain" | "competitors">,
): Sources {
  const own = citedSite(config.domain);
  const sites = new Map<string, SiteFacts>();
  // Each measured answer's text as letters, to see which sites it names.
  const texts = new Map<string, string>();
  // Every business name AI or the customer gave, as letters. AI also
  // "names" descriptions ("Hotel revenue management consulting"); those
  // only count once they match a cited site.
  const names = new Map<string, string>();
  const addName = (name: string) => {
    const key = letters(name);
    if (key.length >= MIN_KEY && !names.has(key)) names.set(key, name.trim());
  };
  const tracked = new Map<string, string>();
  for (const c of config.competitors) {
    addName(c.name);
    const key = letters(c.name);
    if (key.length >= MIN_KEY) tracked.set(key, c.name.trim());
  }

  for (const a of answers) {
    if (!measured(a)) continue;
    texts.set(a.id, letters(a.answer));
    for (const r of a.recommended) addName(r.name);
    const namesYou = a.brands[0]?.mentioned ?? false;
    const seenPages = new Set<string>();
    const foundTitles = titlesFound(a);
    for (const c of a.citations) {
      let url: URL;
      try {
        url = new URL(c.url);
      } catch {
        continue;
      }
      const site = citedSite(url.hostname);
      if (!site || site === own) continue;
      const facts: SiteFacts = sites.get(site) ?? {
        answers: new Set(),
        withoutYou: new Set(),
        pages: new Map(),
      };
      facts.answers.add(a.id);
      if (!namesYou) facts.withoutYou.add(a.id);
      const key = `${url.hostname.replace(/^www\./, "")}${url.pathname}`;
      const page = facts.pages.get(key) ?? {
        title: "",
        quotes: "",
        answers: 0,
      };
      if (!seenPages.has(key)) page.answers += 1;
      seenPages.add(key);
      page.title ||= pageTitle(c.title ?? "", url, foundTitles);
      page.quotes += quoted(url.hash);
      facts.pages.set(key, page);
      sites.set(site, facts);
    }
  }

  const label = (site: string) => letters(getDomainWithoutSuffix(site) ?? site);
  const ownKeys = [letters(config.brand), label(own)].filter(
    (k) => k.length >= MIN_KEY,
  );

  // First pass: business sites.
  const competitorSites = new Map(
    config.competitors.map((c) => [citedSite(c.domain), c.name.trim()]),
  );
  const business = new Map<string, string>();
  for (const [site, facts] of sites) {
    const competitor = competitorSites.get(site);
    if (competitor) {
      business.set(site, competitor);
      continue;
    }
    const siteLabel = label(site);
    const named = [...names.entries()].find(([key]) =>
      sameBusiness(siteLabel, key),
    );
    if (named) {
      business.set(site, named[1]);
      continue;
    }
    const homes = [...facts.pages.keys()].filter(
      (k) => k.indexOf("/") === k.length - 1,
    ).length;
    if (homes > 0 && homes * 2 >= facts.pages.size) {
      business.set(site, nameStartingWith(names, siteLabel) ?? site);
    }
  }

  // Businesses a page can be about: tracked competitors and every business
  // site, by its own name and by the name AI gave it.
  const profileKeys = new Map<string, string>(tracked);
  for (const [site, name] of business) {
    for (const key of [label(site), letters(name)]) {
      if (key.length >= MIN_KEY && !profileKeys.has(key))
        profileKeys.set(key, name);
    }
  }

  const out: Sources = { business: [], listing: [], content: [] };
  for (const [site, facts] of sites) {
    const pages = sortBy(
      [...facts.pages.entries()].map(([key, p]) => ({
        url: `https://${key}`,
        title: p.title,
        quotes: p.quotes,
        answers: p.answers,
      })),
      [(p) => p.answers, "desc"],
    );
    const base = {
      site,
      answers: facts.answers.size,
      withoutYou: facts.withoutYou.size,
      pages: pages.slice(0, 3).map(({ url, title }) => ({ url, title })),
    };
    const name = business.get(site);
    if (name) {
      out.business.push({
        ...base,
        kind: "business",
        name,
        profiles: [],
        youListed: false,
      });
      continue;
    }
    const siteLabel = label(site);
    const profiles = new Set<string>();
    let youListed = false;
    for (const p of pages) {
      const text =
        letters(new URL(p.url).pathname) + letters(p.title) + p.quotes;
      if (ownKeys.some((k) => text.includes(k))) youListed = true;
      for (const [key, profileName] of profileKeys) {
        if (key !== siteLabel && text.includes(key)) profiles.add(profileName);
      }
    }
    if (!youListed && profiles.size === 0 && namesItself(siteLabel, facts)) {
      out.business.push({
        ...base,
        kind: "business",
        name: site,
        profiles: [],
        youListed: false,
      });
      continue;
    }
    if (youListed || profiles.size > 0) {
      out.listing.push({
        ...base,
        kind: "listing",
        name: site,
        profiles: sortBy([...profiles], (p) => p),
        youListed,
      });
    } else {
      out.content.push({
        ...base,
        kind: "content",
        name: site,
        profiles: [],
        youListed: false,
      });
    }
  }
  // A site AI recommends by name and quotes on its own page: its pages carry
  // its name in the title and at least half the answers citing it say it.
  // Long names only, so a short label does not match ordinary words.
  function namesItself(siteLabel: string, facts: SiteFacts): boolean {
    if (siteLabel.length < MIN_PREFIX) return false;
    const titled = [...facts.pages.values()].some((p) =>
      letters(p.title).includes(siteLabel),
    );
    if (!titled) return false;
    const saying = [...facts.answers].filter((id) =>
      texts.get(id)?.includes(siteLabel),
    ).length;
    return saying * 2 >= facts.answers.size;
  }

  const byWeight = (list: Source[]) =>
    sortBy(
      list,
      [(s) => s.withoutYou, "desc"],
      [(s) => s.answers, "desc"],
      (s) => s.site,
    );
  return {
    business: byWeight(out.business),
    listing: byWeight(out.listing),
    content: byWeight(out.content),
  };
}
