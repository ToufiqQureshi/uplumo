import { useQuery } from "@tanstack/react-query";
import { adsRequest, landingCheck, mainOrigin, onAdsHost } from "./adsApi";

const label = (type: string) => type.replaceAll("_", " ");

/**
 * What the project's latest stored site audit says about this exact page. It
 * reads Uplumo's own records only: no audit is started, and nothing is shown
 * for a page no audit has covered.
 */
export function LandingCheckPanel({
  projectId,
  url,
}: {
  projectId: string;
  url: string;
}) {
  const valid = /^https:\/\/[^\s]+$/.test(url);
  const check = useQuery({
    queryKey: ["ads-landing", projectId, url],
    queryFn: () =>
      adsRequest(
        projectId,
        "/landing-check?url=" + encodeURIComponent(url),
        landingCheck,
      ),
    enabled: valid,
    retry: false,
    refetchOnWindowFocus: false,
  });
  const data = check.data;
  if (!data?.found) return null;
  const origin = onAdsHost() ? mainOrigin : "";
  const problems: string[] = [];
  if (data.broken)
    problems.push(
      `The page did not load properly${data.statusCode ? ` (status ${data.statusCode})` : ""}.`,
    );
  if (data.missingTitle) problems.push("The page has no title.");
  if (data.missingDescription) problems.push("The page has no description.");
  if (data.mobileScore !== undefined && data.mobileScore < 50)
    problems.push(
      `Slow on phones: mobile speed score ${data.mobileScore}/100.`,
    );
  for (const issue of data.issues)
    problems.push(
      `${label(issue.type)} (${issue.severity === "critical" ? "serious" : "to check"})`,
    );
  return (
    <section
      className="space-y-2 rounded-lg border p-4 text-sm"
      aria-label="Landing page check"
    >
      <h3 className="font-semibold">Your landing page, from your last audit</h3>
      {problems.length ? (
        <>
          <ul className="list-disc space-y-1 pl-5">
            {problems.map((problem) => (
              <li key={problem}>{problem}</li>
            ))}
          </ul>
          <p>
            Ads send paying clicks here, so fix these first.{" "}
            <a
              className="underline underline-offset-4"
              href={`${origin}/p/${encodeURIComponent(projectId)}/fix-it`}
            >
              Open Fix-it
            </a>
          </p>
        </>
      ) : (
        <p>
          No problems found.
          {data.mobileScore !== undefined
            ? ` Mobile speed score ${data.mobileScore}/100.`
            : ""}
        </p>
      )}
      {data.auditedAt ? (
        <p className="text-xs text-muted-foreground">
          Audited {new Date(data.auditedAt).toLocaleDateString()}. This is a
          saved result; no new audit was started.
        </p>
      ) : null}
    </section>
  );
}
