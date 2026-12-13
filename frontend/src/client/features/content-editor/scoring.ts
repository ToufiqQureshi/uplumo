import { seoScoreCap } from "./scoring-caps";
import { aeo, briefSeo, staticSeo } from "./scoring-rules";
import { sumEarnedPoints as sum, type ScoreCheck } from "./scoring-utils";
export type { ScoreCheck } from "./scoring-utils";

export type EditorMode = "seo" | "aeo";
export type ContentDraftInput = {
  title: string;
  targetKeyword: string;
  slug: string;
  metaDescription: string;
  content: string;
  // authorId selects a project author for the byline; lastReviewedAt is the
  // review date as YYYY-MM-DD. Both optional and used by the AEO freshness
  // check and the publish-tab cards.
  authorId?: string;
  lastReviewedAt?: string;
};
export type ContentBrief = {
  collectedAt: string;
  siteDomain?: string;
  terms: Array<{ term: string; min: number; max: number; domains: number }>;
  subtopics: string[];
  questions: string[];
  competitorTexts: string[];
  competitorWordCounts?: number[];
  // From the brief's SERP. serpRead is false on briefs built before the
  // editor read them; those checks then wait for a refresh.
  serpRead?: boolean;
  aiOverviewTerms?: string[] | null;
  snippetFormat?: "paragraph" | "list" | "table" | null;
  relatedSearches?: string[];
};
type ContentScore = {
  score: number;
  checks: ScoreCheck[];
  cappedAt?: number;
  capReason?: string;
  blocksPublish: boolean;
  hasBrief: boolean;
};
export function scoreContent(
  mode: EditorMode,
  draft: ContentDraftInput,
  brief?: ContentBrief,
  siteDomain?: string,
): ContentScore {
  const body = draft.content.slice(0, 150000);
  let checks =
    mode === "seo"
      ? brief
        ? [
            ...briefSeo(draft, body, brief),
            // Topic placement is already in the brief checks.
            ...staticSeo(draft, body, brief.siteDomain).filter(
              (c) => c.id !== "topic-placement",
            ),
          ]
        : staticSeo(draft, body, siteDomain)
      : aeo(draft, body, brief, siteDomain);
  // Checks that do not apply yet (no images, no brief questions) carry no
  // weight, and the score is scaled to the points that do apply.
  let score = Math.round(
      (sum(checks) * 100) /
        Math.max(
          1,
          checks.reduce((total, item) => total + item.weight, 0),
        ),
    ),
    scoreCap: ReturnType<typeof seoScoreCap>;
  if (
    !draft.title.trim() &&
    !draft.targetKeyword.trim() &&
    !draft.slug.trim() &&
    !draft.metaDescription.trim() &&
    !body.trim()
  ) {
    checks = checks.map((c) => ({ ...c, earned: 0, passed: false }));
    return { score: 0, checks, blocksPublish: false, hasBrief: !!brief };
  }
  scoreCap = seoScoreCap(body, draft.targetKeyword.trim(), brief, true);
  if (scoreCap.cap !== undefined) {
    score = Math.min(score, scoreCap.cap);
  }
  return {
    score,
    checks,
    ...(scoreCap.cap !== undefined
      ? { cappedAt: scoreCap.cap, capReason: scoreCap.reason }
      : {}),
    blocksPublish: scoreCap.blocksPublish,
    hasBrief: !!brief,
  };
}
