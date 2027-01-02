export type ScoreCheck = {
  id: string;
  label: string;
  detail: string;
  passed: boolean;
  weight: number;
  earned: number;
};

export const makeScoreCheck = (
  id: string,
  label: string,
  detail: string,
  weight: number,
  earned: number,
): ScoreCheck => ({
  id,
  label,
  detail,
  weight,
  earned: Math.max(0, Math.min(weight, earned)),
  passed: earned >= weight,
});

/**
 * Earned points out of the points that apply, as 0-100. Only a draft that
 * passes every check shows 100: 99.6 is not a perfect score.
 */
export function scoreOf(checks: ScoreCheck[]) {
  const weight = checks.reduce((sum, check) => sum + check.weight, 0);
  const earned = checks.reduce((sum, check) => sum + check.earned, 0);
  const score = Math.round((earned * 100) / Math.max(1, weight));
  return checks.every((check) => check.passed) ? score : Math.min(score, 99);
}
