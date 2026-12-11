import { describe, expect, it } from "vitest";
import {
  checkDay,
  checkFreshness,
  citedSources,
  engineBreakdown,
  ownCitedPaths,
  promptMatrix,
  shareOfVoice,
  visibilityVerdict,
} from "./aiVisibilityMetrics";
import type { TrackingAnswer } from "./trackingApi";

type Brands = [own: boolean, rivalA?: boolean, rivalB?: boolean];

function answer(
  prompt: string,
  engine: string,
  [own, rivalA = false, rivalB = false]: Brands,
  extra: Partial<TrackingAnswer> = {},
): TrackingAnswer {
  return {
    id: `${prompt}-${engine}`,
    prompt,
    topic: "General",
    engine,
    status: "completed",
    answer: "Some answer text.",
    errorCode: "",
    collectedAt: "2026-11-09T10:00:00Z",
    citations: [],
    brands: [
      { name: "Ownco", domain: "ownco.example", mentioned: own, cited: false },
      {
        name: "Rival A",
        domain: "rival-a.example",
        mentioned: rivalA,
        cited: false,
      },
      {
        name: "Rival B",
        domain: "rival-b.example",
        mentioned: rivalB,
        cited: false,
      },
    ],
    recommended: [],
    sentiment: "",
    sentimentQuote: "",
    sentimentReason: "",
    details: {
      searchQueries: [],
      searchResults: [],
      ads: [],
      businesses: [],
      products: [],
      googleResults: [],
    },
    ...extra,
  };
}

describe("shareOfVoice", () => {
  it("is empty without measured answers", () => {
    expect(shareOfVoice([])).toEqual([]);
    expect(
      shareOfVoice([answer("q", "chat_gpt", [true], { status: "failed" })]),
    ).toEqual([]);
  });

  it("counts only completed answers with text", () => {
    const rows = shareOfVoice([
      answer("q1", "chat_gpt", [true, true]),
      answer("q2", "chat_gpt", [false, true]),
      answer("q3", "chat_gpt", [true], { answer: "   " }),
      answer("q4", "gemini", [true], { status: "pending" }),
    ]);
    expect(rows.map((r) => [r.name, r.mentions, r.share, r.own])).toEqual([
      ["Rival A", 2, 67, false],
      ["Ownco", 1, 33, true],
      ["Rival B", 0, 0, false],
    ]);
  });

  it("puts the customer first on a tie", () => {
    const rows = shareOfVoice([answer("q", "chat_gpt", [true, true])]);
    expect(rows[0]?.own).toBe(true);
  });
});

describe("engineBreakdown", () => {
  it("rates each engine on its own answers", () => {
    const rows = engineBreakdown([
      answer("q1", "chat_gpt", [true]),
      answer("q2", "chat_gpt", [false]),
      answer("q1", "gemini", [false]),
      answer("q2", "gemini", [false], { status: "failed" }),
    ]);
    expect(rows).toEqual([
      {
        engine: "chat_gpt",
        label: "ChatGPT",
        answered: 2,
        mentioned: 1,
        cited: 0,
      },
      {
        engine: "gemini",
        label: "Gemini",
        answered: 1,
        mentioned: 0,
        cited: 0,
      },
    ]);
  });
});

describe("promptMatrix", () => {
  it("marks each cell and finds questions where AI leaves the customer out", () => {
    const rows = promptMatrix([
      answer("best crm", "chat_gpt", [false, true], {
        recommended: [
          { name: "Rival A", position: 1 },
          { name: "Untracked Ltd", position: 2 },
        ],
      }),
      answer("best crm", "gemini", [false], { status: "failed" }),
      answer("cheap crm", "chat_gpt", [true]),
      answer("cheap crm", "gemini", [false, false, true]),
    ]);
    const best = rows.find((r) => r.prompt === "best crm");
    const cheap = rows.find((r) => r.prompt === "cheap crm");
    expect(best?.cells.chat_gpt?.state).toBe("absent");
    expect(best?.cells.gemini?.state).toBe("failed");
    expect(best?.gap).toBe(true);
    // A tracked rival is counted once, not again from the recommended list.
    expect(best?.namedInstead).toEqual(["Rival A", "Untracked Ltd"]);
    expect(cheap?.gap).toBe(false);
    expect(cheap?.namedInstead).toEqual(["Rival B"]);
  });

  it("does not call a question a gap when nothing was measured", () => {
    const [row] = promptMatrix([
      answer("q", "chat_gpt", [false], { status: "failed" }),
    ]);
    expect(row?.gap).toBe(false);
  });

  it("keeps unicode questions as written", () => {
    const [row] = promptMatrix([
      answer("मुंबई में सबसे अच्छा CRM?", "gemini", [true]),
    ]);
    expect(row?.prompt).toBe("मुंबई में सबसे अच्छा CRM?");
  });
});

describe("visibilityVerdict", () => {
  it("is null without measured answers", () => {
    expect(visibilityVerdict([])).toBeNull();
  });

  it("names the leading rival and the weakest engine", () => {
    const v = visibilityVerdict([
      answer("q1", "chat_gpt", [false, true]),
      answer("q2", "chat_gpt", [false, true]),
      answer("q3", "chat_gpt", [false, true]),
      answer("q1", "gemini", [true, true]),
      answer("q2", "gemini", [true]),
    ]);
    expect(v?.headline).toBe("AI names Rival A 2.0× as often as Ownco.");
    expect(v?.weakest?.engine).toBe("chat_gpt");
    expect(v?.gaps).toBe(1);
  });

  it("says so when no rival is named and the customer is", () => {
    const v = visibilityVerdict([answer("q", "chat_gpt", [true])]);
    expect(v?.headline).toBe("Ownco is named in 1 of 1 AI answers.");
    expect(v?.weakest).toBeNull();
  });

  it("does not divide by zero when the customer is never named", () => {
    const v = visibilityVerdict([answer("q", "chat_gpt", [false, true])]);
    expect(v?.headline).toBe("AI names Rival A in 1 answer and Ownco in none.");
  });

  it("credits the customer when it leads", () => {
    const v = visibilityVerdict([
      answer("q1", "chat_gpt", [true, true]),
      answer("q2", "chat_gpt", [true]),
    ]);
    expect(v?.headline).toBe(
      "Ownco is named more often than any tracked competitor: 2 of 2 answers.",
    );
  });
});

const cite = (url: string, domain: string | null = null) => ({
  url,
  domain,
  title: null,
  matchedBrand: false,
});

describe("ownCitedPaths", () => {
  it("counts own pages once per answer, ignoring other sites and bad URLs", () => {
    const paths = ownCitedPaths(
      [
        answer("q1", "chat_gpt", [true], {
          citations: [
            cite("https://www.ownco.example/guide/"),
            cite("https://ownco.example/guide?utm_source=chatgpt.com"),
            cite("https://blog.ownco.example/"),
            cite("https://rival.example/guide"),
            cite("not a url"),
          ],
        }),
        answer("q2", "gemini", [true], {
          citations: [cite("https://ownco.example/guide")],
        }),
        answer("q3", "claude", [true], {
          status: "failed",
          citations: [cite("https://ownco.example/guide")],
        }),
      ],
      "www.ownco.example",
    );
    expect([...paths.entries()]).toEqual([
      ["/guide", 2],
      ["/", 1],
    ]);
  });

  it("is empty without a domain", () => {
    expect(
      ownCitedPaths(
        [
          answer("q1", "chat_gpt", [true], {
            citations: [cite("https://ownco.example/guide")],
          }),
        ],
        "",
      ).size,
    ).toBe(0);
  });
});

describe("citedSources", () => {
  it("counts each domain once per answer and flags the customer's site", () => {
    const rows = citedSources(
      [
        answer("q1", "chat_gpt", [false], {
          citations: [
            cite("https://www.review.example/a"),
            cite("https://review.example/b"),
            cite("https://blog.ownco.example/post"),
          ],
        }),
        answer("q2", "gemini", [false], {
          citations: [
            cite("https://x.example/1", "review.example"),
            cite("not a url"),
          ],
        }),
      ],
      "www.ownco.example",
    );
    expect(rows).toEqual([
      { domain: "review.example", answers: 2, own: false },
      { domain: "ownco.example", answers: 1, own: true },
    ]);
  });

  it("counts two hosts of one site as one source", () => {
    const rows = citedSources(
      [
        answer("q1", "chat_gpt", [false], {
          citations: [
            cite("https://uslugirozwojowe.parp.gov.pl/a"),
            cite("https://gr-prod-bur-proxy.parp.gov.pl/b"),
          ],
        }),
        answer("q2", "gemini", [false], {
          citations: [
            cite("https://gr-prod-bur-proxy.parp.gov.pl/c"),
            cite("https://shop.example.co.uk/x"),
            cite("https://www.example.co.uk/y"),
          ],
        }),
      ],
      "ownco.example",
    );
    expect(rows).toEqual([
      { domain: "parp.gov.pl", answers: 2, own: false },
      { domain: "example.co.uk", answers: 1, own: false },
    ]);
  });
});

describe("checkFreshness", () => {
  const now = new Date("2026-11-26T12:00:00Z");
  const config = { interval: "weekly", enabled: true } as const;

  it("is fresh inside the schedule's window", () => {
    expect(checkFreshness("2026-11-20T12:00:00Z", config, now)).toEqual({
      stale: false,
      days: 6,
    });
  });

  it("is stale once a scheduled check is well overdue", () => {
    expect(checkFreshness("2026-10-11T12:00:00Z", config, now)).toEqual({
      stale: true,
      days: 46,
    });
  });

  it("uses each interval's own length", () => {
    const daily = { interval: "daily", enabled: true } as const;
    const monthly = { interval: "monthly", enabled: true } as const;
    expect(checkFreshness("2026-11-24T11:00:00Z", daily, now).stale).toBe(true);
    expect(checkFreshness("2026-11-01T12:00:00Z", monthly, now).stale).toBe(
      false,
    );
  });

  it("calls an old check stale when automatic checks are off", () => {
    const off = { interval: "weekly", enabled: false } as const;
    expect(checkFreshness("2026-10-20T12:00:00Z", off, now).stale).toBe(true);
    expect(checkFreshness("2026-11-20T12:00:00Z", off, now).stale).toBe(false);
  });

  it("never reports a future date as stale", () => {
    expect(checkFreshness("2026-11-27T12:00:00Z", config, now)).toEqual({
      stale: false,
      days: 0,
    });
  });
});

describe("checkDay", () => {
  it("spells out the month so 10 Nov never reads as 11 Oct", () => {
    expect(checkDay("2026-11-10T12:00:00Z")).toMatch(/Nov/u);
    expect(checkDay("2026-11-10T12:00:00Z")).not.toMatch(/^\d+\/\d+\//u);
  });
});
