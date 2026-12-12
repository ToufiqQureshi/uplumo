import { describe, expect, it } from "vitest";
import { LOCATION_OPTIONS } from "@/shared/keyword-locations";
import { newTrackerConfig } from "./newTrackerConfig";

describe("newTrackerConfig", () => {
  it("starts from the project's site and market, not one country", () => {
    // Seen live 12 Dec 2026: a United States project's tracker opened on India.
    expect(
      newTrackerConfig({
        domain: "uplumo.com",
        locationCode: 2840,
        languageCode: "en",
      }),
    ).toMatchObject({
      domain: "uplumo.com",
      locationCode: 2840,
      languageCode: "en",
    });
    expect(
      newTrackerConfig({
        domain: null,
        locationCode: 2276,
        languageCode: "de",
      }),
    ).toMatchObject({ domain: "", locationCode: 2276, languageCode: "de" });
  });

  it("falls back to a covered market with its own language", () => {
    const first = LOCATION_OPTIONS[0];
    expect(
      newTrackerConfig({
        domain: "x.example",
        locationCode: 1,
        languageCode: "xx",
      }),
    ).toMatchObject({
      locationCode: first.code,
      languageCode: first.languageCode,
    });
    expect(newTrackerConfig(undefined)).toMatchObject({
      domain: "",
      locationCode: first.code,
    });
  });

  it("starts paused, with nothing approved to spend", () => {
    expect(
      newTrackerConfig({
        domain: "x.example",
        locationCode: 2840,
        languageCode: "en",
      }),
    ).toMatchObject({ enabled: false, maxCreditsPerRun: 0 });
  });
});
