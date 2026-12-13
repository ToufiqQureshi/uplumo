import { LOCATION_OPTIONS } from "@/shared/keyword-locations";
import type { TrackingConfig } from "./trackingApi";

/** The project's site and market. */
export type TrackerProject = {
  domain: string | null;
  locationCode: number;
  languageCode: string;
};

/**
 * A new tracker starts from the project's own site and market, never from
 * one country. A market the AI engines do not cover falls back to the first
 * one they do, so the select always shows a real choice.
 */
export function newTrackerConfig(
  project: TrackerProject | undefined,
): TrackingConfig {
  const covered = LOCATION_OPTIONS.find(
    (l) => l.code === project?.locationCode,
  );
  const location = covered ?? LOCATION_OPTIONS[0];
  return {
    brand: "",
    domain: project?.domain ?? "",
    competitors: [],
    prompts: [{ text: "", topic: "General", paused: false }],
    engines: ["chat_gpt", "gemini"],
    locationCode: location.code,
    languageCode: covered
      ? (project?.languageCode ?? location.languageCode)
      : location.languageCode,
    interval: "weekly",
    enabled: false,
    maxCreditsPerRun: 0,
  };
}
