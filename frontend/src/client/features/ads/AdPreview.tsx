import { limits } from "./wizardRules";

function host(url: string) {
  try {
    return new URL(url).hostname;
  } catch {
    return "";
  }
}

/** How the ad can look on Google: up to three headlines and two descriptions. */
export function AdPreview({
  headlines,
  descriptions,
  landingPage,
}: {
  headlines: string[];
  descriptions: string[];
  landingPage: string;
}) {
  const title = headlines
    .slice(0, 3)
    .map((line) => line.slice(0, limits.headline))
    .join(" | ");
  const body = descriptions
    .slice(0, 2)
    .map((line) => line.slice(0, limits.description))
    .join(" ");
  return (
    <figure
      aria-label="Ad preview"
      className="space-y-1 rounded-lg border bg-background p-4"
    >
      <p className="text-xs text-muted-foreground">
        <span className="font-semibold text-foreground">Sponsored</span>
        {host(landingPage) ? ` · ${host(landingPage)}` : ""}
      </p>
      <p className="text-lg leading-snug text-primary">
        {title || "Your headlines appear here"}
      </p>
      <p className="text-sm text-muted-foreground">
        {body || "Your descriptions appear here."}
      </p>
    </figure>
  );
}
