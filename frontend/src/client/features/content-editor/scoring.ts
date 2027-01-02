import { parseArticle } from "./article-document";
import { scoreCap } from "./scoring-caps";
import { buildContext } from "./scoring-context";
import { aeo, briefSeo, staticSeo } from "./scoring-rules";
import { scoreOf, type ScoreCheck } from "./scoring-utils";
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
  const ctx = buildContext(draft, brief?.siteDomain ?? siteDomain);
  const checks =
    mode === "aeo"
      ? aeo(draft, ctx, brief)
      : [...(brief ? briefSeo(ctx, brief) : []), ...staticSeo(draft, ctx)];
  const empty = [
    draft.title,
    draft.targetKeyword,
    draft.slug,
    draft.metaDescription,
    draft.content,
  ].every((value) => !value.trim());
  if (empty)
    return {
      score: 0,
      checks: checks.map((check) => ({ ...check, earned: 0, passed: false })),
      blocksPublish: false,
      hasBrief: !!brief,
    };
  const { cap, reason, blocksPublish } = scoreCap(
    parseArticle(draft.content),
    ctx.topic,
    brief,
  );
  return {
    score: Math.min(scoreOf(checks), cap ?? 100),
    checks,
    ...(cap === undefined ? {} : { cappedAt: cap, capReason: reason }),
    blocksPublish,
    hasBrief: !!brief,
  };
}
