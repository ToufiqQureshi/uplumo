import { sortBy } from "remeda";
import type { TrackingAnswer } from "./trackingApi";

/**
 * Why AI does not cite the customer, worked out only from answers a check
 * already paid for: no provider call, no credits. Each reason names its
 * evidence (sites, pages, businesses) and one action.
 */

type GapKind = "cited_pages" | "named_not_linked" | "not_named";

export type GapAction =
  | { kind: "write"; label: string; keyword: string }
  | { kind: "track"; label: string };

type CitationGap = {
  kind: GapKind;
  title: string;
  detail: string;
  /** Domains, page URLs or business names, strongest first. */
  evidence: string[];
  /** Answers that show this reason. */
  answers: number;
  action: GapAction;
};

type WhyNotCited = {
  answered: number;
  cited: number;
  gaps: CitationGap[];
};

const bare = (domain: string) =>
  domain
    .toLowerCase()
    .replace(/^www\./, "")
    .replace(/\.$/, "");

/** Drops tracking parameters (utm_source=chatgpt.com) so links read cleanly. */
function cleanURL(raw: string) {
  const url = new URL(raw);
  url.search = new URLSearchParams(
    [...url.searchParams].filter(([key]) => !key.startsWith("utm_")),
  ).toString();
  url.hash = "";
  return url.toString();
}

const answersText = (n: number) => (n === 1 ? "1 answer" : `${n} answers`);

const isOwn = (domain: string, own: string) =>
  bare(domain) === own || bare(domain).endsWith(`.${own}`);

function top<T>(counts: Map<T, number>, limit: number) {
  return sortBy([...counts], [([, n]) => n, "desc"])
    .slice(0, limit)
    .map(([key]) => key);
}

function bump<T>(counts: Map<T, number>, key: T) {
  counts.set(key, (counts.get(key) ?? 0) + 1);
}

// The content editor's keyword is at most 200 characters.
const asKeyword = (prompt: string) => prompt.trim().slice(0, 200);

export function whyNotCited(
  answers: TrackingAnswer[],
  ownDomain: string,
): WhyNotCited {
  const own = bare(ownDomain);
  const pages = new Map<string, number>();
  const pagePrompts = new Map<string, number>();
  const pageAnswers = new Set<string>();
  const namedPrompts = new Map<string, number>();
  const instead = new Map<string, number>();
  let answered = 0;
  let cited = 0;
  let namedNotLinked = 0;
  let notNamed = 0;

  for (const answer of answers) {
    if (answer.status !== "completed" || !answer.answer.trim()) continue;
    answered++;
    const you = answer.brands.find((b) => isOwn(b.domain, own));
    const youCited =
      you?.cited ||
      answer.citations.some(
        (c) => c.matchedBrand || (c.domain !== null && isOwn(c.domain, own)),
      );
    if (youCited) {
      cited++;
      continue;
    }
    if (you?.mentioned) {
      namedNotLinked++;
      bump(namedPrompts, answer.prompt);
    } else {
      notNamed++;
      for (const r of answer.recommended) bump(instead, r.name);
    }
    const seen = new Set<string>();
    for (const c of answer.citations) {
      if (!c.domain || seen.has(c.url)) continue;
      seen.add(c.url);
      bump(pages, cleanURL(c.url));
      bump(pagePrompts, answer.prompt);
      pageAnswers.add(answer.id);
    }
  }

  const gaps: CitationGap[] = [];
  if (pageAnswers.size) {
    const prompt = top(pagePrompts, 1)[0];
    gaps.push({
      kind: "cited_pages",
      title: "AI cites other pages for these questions, not yours",
      detail: `In ${answersText(pageAnswers.size)} AI cited these pages. Write one page on your site that answers "${prompt}" better: a direct answer first, then what these pages cover.`,
      evidence: top(pages, 5),
      answers: pageAnswers.size,
      action: {
        kind: "write",
        label: "Write this page",
        keyword: asKeyword(prompt),
      },
    });
  }
  if (namedNotLinked) {
    const prompt = top(namedPrompts, 1)[0];
    gaps.push({
      kind: "named_not_linked",
      title: "AI knows your name but has no page of yours to link",
      detail: `In ${answersText(namedNotLinked)} AI named you without linking your site. Give it a page to cite: a clear answer to "${prompt}" on your own site.`,
      evidence: top(namedPrompts, 3),
      answers: namedNotLinked,
      action: {
        kind: "write",
        label: "Write the answer page",
        keyword: asKeyword(prompt),
      },
    });
  }
  if (notNamed && instead.size) {
    const names = top(instead, 5);
    gaps.push({
      kind: "not_named",
      title: "AI recommends other businesses by name",
      detail: `In ${answersText(notNamed)} AI recommended ${names.slice(0, 3).join(", ")} and never named you. Compare yourself with them on your site, and track them as competitors to see when that changes.`,
      evidence: names,
      answers: notNamed,
      action: { kind: "track", label: "Track these competitors" },
    });
  }
  return {
    answered,
    cited,
    gaps: sortBy(gaps, [(gap) => gap.answers, "desc"]).slice(0, 5),
  };
}
