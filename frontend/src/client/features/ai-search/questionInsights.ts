import { sortBy } from "remeda";
import { excerptAround } from "@/client/features/insights/opportunities";
import { citedSite, promptMatrix, type CellState } from "./aiVisibilityMetrics";
import { engineLabel } from "./platformLabels";
import type {
  AnswerDetails,
  TrackingAnswer,
  TrackingConfig,
} from "./trackingApi";

/**
 * One tracked question, explained from the answers a check already paid for:
 * what each engine said, who it chose, which pages it found and cited, and
 * what to change. Pure and free: no provider or AI call.
 */

type EngineAnswer = {
  engine: string;
  state: CellState;
  answer: TrackingAnswer;
  /** The part of the answer around the first business it named. */
  excerpt: string;
};

export type PageRow = {
  url: string;
  domain: string;
  title: string;
  /** The answer linked this page. */
  cited: boolean;
  /** The AI found this page while searching but did not link it. */
  foundOnly: boolean;
  own: boolean;
  /** Engines that cited or found it. */
  engines: string[];
};

type Reason = { tone: "bad" | "good" | "info"; text: string };

export type QuestionAction =
  | { kind: "write"; title: string; detail: string; keyword: string }
  | { kind: "improve"; title: string; detail: string; url: string }
  | { kind: "visit"; title: string; detail: string; url: string };

export type QuestionInsight = {
  prompt: string;
  topic: string;
  engines: EngineAnswer[];
  /** An engine named the customer. */
  won: boolean;
  /** Every engine that answered left the customer out. */
  gap: boolean;
  /** Businesses AI named instead, most often first. */
  chosen: { name: string; url?: string }[];
  /** Web searches the AI ran. */
  searches: string[];
  /** Engines whose answer reports the pages it found. */
  searchedEngines: string[];
  pages: PageRow[];
  businesses: AnswerDetails["businesses"];
  products: AnswerDetails["products"];
  ads: AnswerDetails["ads"];
  /** Google's own results next to an AI Overview, and the customer's rank. */
  google: {
    results: AnswerDetails["googleResults"];
    ownRank: number | null;
  } | null;
  reasons: Reason[];
  actions: QuestionAction[];
};

const measured = (a: TrackingAnswer) =>
  a.status === "completed" && a.answer.trim() !== "";

const list = (names: string[]) =>
  names.length <= 1
    ? (names[0] ?? "")
    : `${names.slice(0, -1).join(", ")} and ${names.at(-1)}`;

const engineList = (engines: string[]) => list(engines.map(engineLabel));

function hostOf(url: string) {
  try {
    return new URL(url).hostname;
  } catch {
    return "";
  }
}

/**
 * One page however its link is spelled: without utm_* tags, the hash, www.
 * or a trailing slash. Other query values stay, as they can name another
 * page (?page=2). The backend's pageKey does the same.
 */
function pageKey(url: string) {
  try {
    const u = new URL(url);
    for (const k of new Set(u.searchParams.keys()))
      if (k.toLowerCase().startsWith("utm_")) u.searchParams.delete(k);
    u.searchParams.sort();
    const query = u.searchParams.toString();
    const host = u.hostname.replace(/^www\./, "");
    return `${host}${u.pathname.replace(/\/+$/, "")}${query ? `?${query}` : ""}`;
  } catch {
    return url;
  }
}

const money = (price: number, currency: string) => {
  try {
    return new Intl.NumberFormat(undefined, {
      style: "currency",
      currency,
      maximumFractionDigits: 2,
    }).format(price);
  } catch {
    return `${price} ${currency}`.trim();
  }
};

/** A site's front page: its path is "/" or empty. */
function isHomePage(url: string): boolean {
  try {
    return new URL(url).pathname.replace(/\/+$/u, "") === "";
  } catch {
    return false;
  }
}

/**
 * The part of an answer to show: from the first line naming one of names,
 * skipping image captions, which say little about who AI chose.
 */
function answerExcerpt(answer: string, names: string[]): string {
  const text = answer
    .split("\n")
    .filter((line) => !/^\s*(!\[|image:)/i.test(line))
    .join("\n");
  const name = names.find((n) => n && text.includes(n)) ?? "";
  return excerptAround(text, name);
}

export function questionInsights(
  answers: TrackingAnswer[],
  config: Pick<TrackingConfig, "brand" | "domain" | "competitors">,
): QuestionInsight[] {
  const own = citedSite(config.domain);
  const tracked = new Set(
    config.competitors.map((c) => citedSite(c.domain)).concat(own),
  );
  return promptMatrix(answers).map((row) => {
    const engines = sortBy(Object.values(row.cells), (c) =>
      engineLabel(c.answer.engine),
    ).map(({ state, answer }) => ({
      engine: answer.engine,
      state,
      answer,
      excerpt: measured(answer)
        ? answerExcerpt(
            answer.answer,
            state === "named"
              ? [config.brand]
              : [...answer.recommended.map((r) => r.name), ...row.namedInstead],
          )
        : "",
    }));
    const answered = engines.filter((e) => measured(e.answer));
    const named = answered.filter((e) => e.state === "named");

    // Pages: cited ones first, then pages found but not cited.
    const pages = new Map<string, PageRow>();
    const addPage = (
      engine: string,
      url: string,
      title: string,
      cited: boolean,
    ) => {
      const domain = hostOf(url).replace(/^www\./, "");
      if (!domain) return;
      // A cited link often has only its domain as a title; that names no page.
      const pageTitle = title && title.toLowerCase() !== domain ? title : "";
      // One page is one row: whether ChatGPT added utm_source to the link,
      // or the page came through two hosts of a site (a proxy, www.) with
      // the same title.
      const keys = [pageKey(url)];
      if (pageTitle)
        keys.push(`${citedSite(domain)}|${pageTitle.toLowerCase()}`);
      const page = keys.map((k) => pages.get(k)).find(Boolean) ?? {
        url,
        domain,
        title: pageTitle,
        cited: false,
        foundOnly: false,
        own: citedSite(domain) === own,
        engines: [],
      };
      page.cited ||= cited;
      page.foundOnly = !page.cited;
      page.title ||= pageTitle;
      if (!page.engines.includes(engine)) page.engines.push(engine);
      for (const k of keys) pages.set(k, page);
    };
    for (const e of answered) {
      for (const c of e.answer.citations)
        addPage(e.engine, c.url, c.title ?? "", true);
    }
    for (const e of answered) {
      for (const p of e.answer.details.searchResults)
        addPage(e.engine, p.url, p.title, false);
    }
    const pageRows = sortBy(
      [...new Set(pages.values())],
      [(p) => Number(p.own), "desc"],
      [(p) => Number(p.cited), "desc"],
      [(p) => p.engines.length, "desc"],
    );

    const searchedEngines = answered
      .filter((e) => e.answer.details.searchResults.length > 0)
      .map((e) => e.engine);
    const searches = [
      ...new Set(answered.flatMap((e) => e.answer.details.searchQueries)),
    ];
    const businesses = answered.flatMap((e) => e.answer.details.businesses);
    const products = answered.flatMap((e) => e.answer.details.products);
    const ads = answered.flatMap((e) => e.answer.details.ads);
    const overview = answered.find(
      (e) => e.answer.details.googleResults.length > 0,
    );
    const google = overview
      ? {
          results: overview.answer.details.googleResults,
          ownRank:
            overview.answer.details.googleResults.find(
              (r) => citedSite(r.domain) === own,
            )?.rank ?? null,
        }
      : null;

    const urls = new Map<string, string>();
    for (const e of answered)
      for (const r of e.answer.recommended)
        if (r.url && !urls.has(r.name)) urls.set(r.name, r.url);
    const chosen = row.namedInstead.map((name) => ({
      name,
      url: urls.get(name),
    }));

    const insight = {
      prompt: row.prompt,
      topic: row.topic,
      engines,
      won: named.length > 0,
      gap: row.gap,
      chosen,
      searches,
      searchedEngines,
      pages: pageRows,
      businesses,
      products,
      ads,
      google,
    };
    const facts: Facts = {
      rivals: [
        ...answered.flatMap((e) => e.answer.recommended.map((r) => r.name)),
        ...row.namedInstead,
        ...config.competitors.map((c) => c.name),
      ].map((n) => n.toLowerCase()),
      brand: config.brand,
      domain: config.domain,
      tracked,
      named: named.map((e) => e.engine),
      missed: answered.filter((e) => e.state !== "named").map((e) => e.engine),
      ownCited: pageRows.filter((p) => p.own && p.cited),
      ownFound: pageRows.filter((p) => p.own && p.foundOnly),
    };
    return {
      ...insight,
      reasons: whyLines(insight, facts),
      actions: nextSteps(insight, facts),
    };
  });
}

type Facts = {
  /** Every business AI named and every tracked competitor, lower case. */
  rivals: string[];
  brand: string;
  domain: string;
  /** The customer's and tracked competitors' sites. */
  tracked: Set<string>;
  /** Engines that named the customer, and engines that did not. */
  named: string[];
  missed: string[];
  ownCited: PageRow[];
  ownFound: PageRow[];
};

type Evidence = Omit<QuestionInsight, "reasons" | "actions">;

/** Observations from saved answers, not a reason the model chose a source. */
function whyLines(q: Evidence, f: Facts): Reason[] {
  const reasons: Reason[] = [];
  if (f.named.length) {
    reasons.push({
      tone: "good",
      text: `${engineList(f.named)} named ${f.brand} in ${f.named.length === 1 ? "its" : "their"} answer${f.ownCited.length ? ` and linked ${f.ownCited[0].title || f.ownCited[0].url}` : ""}.`,
    });
  }
  if (f.missed.length && q.chosen.length) {
    reasons.push({
      tone: "bad",
      text: `${engineList(f.missed)} recommended ${list(q.chosen.map((c) => c.name))} instead.`,
    });
  }
  reasons.push(...ownSiteLine(q, f));
  const rated = q.businesses.find((b) => b.rating !== null);
  if (rated) {
    reasons.push({
      tone: "info",
      text: `AI showed businesses with their ratings, such as ${rated.name} (${rated.rating}★${rated.reviews ? `, ${rated.reviews} reviews` : ""}).`,
    });
  }
  const priced = q.products.find((p) => p.price !== null);
  if (priced) {
    reasons.push({
      tone: "info",
      text: `AI showed prices, such as ${priced.title}: ${money(priced.price ?? 0, priced.currency)}${priced.merchant ? ` (${priced.merchant})` : ""}.`,
    });
  }
  for (const ad of q.ads.slice(0, 2)) {
    reasons.push({
      tone: "info",
      text: `${ad.advertiser || ad.domain} paid for an ad inside this answer.`,
    });
  }
  if (q.google) {
    reasons.push({
      tone: q.google.ownRank ? "info" : "bad",
      text: q.google.ownRank
        ? `On Google, ${f.domain} ranks #${q.google.ownRank} for this question.`
        : `On Google, ${f.domain} is not in the top ${q.google.results.length} results for this question.`,
    });
  }
  return reasons;
}

/** Whether AI found, used or missed the customer's own pages. */
function ownSiteLine(q: Evidence, f: Facts): Reason[] {
  if (f.ownFound.length) {
    return [
      {
        tone: "bad",
        text: `“${f.ownFound[0].title || f.ownFound[0].url}” appeared in the returned search results but was not cited in the saved answers.`,
      },
    ];
  }
  if (f.ownCited.length || !f.missed.length) return [];
  if (q.searchedEngines.some((e) => f.missed.includes(e))) {
    return [
      {
        tone: "bad",
        text: `${engineList(q.searchedEngines)} reported a web search for this question. None of the ${q.pages.length} pages returned was on ${f.domain}.`,
      },
    ];
  }
  return [{ tone: "bad", text: `No answer linked a page on ${f.domain}.` }];
}

/** What to change: one step per gap the saved answers show. */
function nextSteps(q: Evidence, f: Facts): QuestionAction[] {
  const actions: QuestionAction[] = [];
  if (f.named.length && f.ownCited.length) {
    actions.push({
      kind: "improve",
      title: "Keep this page up to date",
      detail: `${engineList(f.named)} cited this page for this question.`,
      url: f.ownCited[0].url,
    });
  } else if (f.ownFound.length) {
    actions.push({
      kind: "improve",
      title: "Make this page answer the question directly",
      detail: `“${f.ownFound[0].title || f.ownFound[0].url}” appeared in the returned results without a citation. Try putting a direct answer near the top.`,
      url: f.ownFound[0].url,
    });
  } else {
    actions.push({
      kind: "write",
      title: "Check whether an existing page answers this question",
      detail:
        "No page from your site was cited or returned for this saved result. Update a relevant page if you have one, or write a new answer if you don’t.",
      keyword: q.prompt.trim().slice(0, 200),
    });
  }
  // A site AI cited that is neither yours, a tracked rival's, nor the
  // site of a business it recommended: a place to be mentioned.
  // A chosen business's site: linked by the answer, a cited page whose
  // title carries its name (older answers kept no brand sites), or a cited
  // home page, which is a business's own site, not a list it could join.
  const chosenSites = new Set([
    ...q.chosen.flatMap((c) => (c.url ? [citedSite(hostOf(c.url))] : [])),
    ...q.pages
      .filter(
        (p) =>
          isHomePage(p.url) ||
          f.rivals.some((n) => p.title.toLowerCase().includes(n)),
      )
      .map((p) => citedSite(p.domain)),
  ]);
  const third = q.pages.find(
    (p) =>
      p.cited &&
      !p.own &&
      !f.tracked.has(citedSite(p.domain)) &&
      !chosenSites.has(citedSite(p.domain)),
  );
  if (!f.named.length && third) {
    actions.push({
      kind: "visit",
      title: `Get your business mentioned on ${third.domain}`,
      detail: `AI cited ${third.title ? `“${third.title}”` : "a page"} on this site for this question${third.engines.length > 1 ? ` on ${engineList(third.engines)}` : ""}. Being named there gives AI a source that mentions you.`,
      url: third.url,
    });
  }
  return actions;
}
