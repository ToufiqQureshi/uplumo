import { describe, expect, it } from "vitest";
import type { TrackingAnswer } from "./trackingApi";
import { whyNotCited } from "./whyNotCited";

let next = 0;
function answer(over: Partial<TrackingAnswer> & { cites?: string[] }) {
  const { cites = [], ...rest } = over;
  return {
    id: `a${next++}`,
    prompt: "hotel near kemps corner",
    topic: "",
    engine: "chat_gpt",
    status: "completed",
    answer: "Some answer",
    errorCode: "",
    collectedAt: null,
    citations: cites.map((url) => ({
      url,
      domain: new URL(url).hostname,
      title: null,
      matchedBrand: false,
    })),
    brands: [
      {
        name: "Shalimar",
        domain: "theshalimarhotel.com",
        mentioned: false,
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
    ...rest,
  } satisfies TrackingAnswer;
}

const own = "theshalimarhotel.com";

describe("whyNotCited", () => {
  it("lists the pages AI cited and the businesses it named instead", () => {
    const result = whyNotCited(
      [
        answer({
          cites: [
            "https://www.booking.com/hotel/a",
            "https://hotelkempscorner.com/rooms",
          ],
          recommended: [{ name: "Hotel Kemps Corner", position: 1 }],
        }),
        answer({
          cites: ["https://hotelkempscorner.com/rooms"],
          recommended: [{ name: "Hotel Kemps Corner", position: 1 }],
        }),
      ],
      own,
    );
    expect(result).toMatchObject({ answered: 2, cited: 0 });
    expect(result.gaps.map((g) => g.kind)).toEqual([
      "cited_pages",
      "not_named",
    ]);
    expect(result.gaps[0]).toMatchObject({
      answers: 2,
      evidence: [
        "https://hotelkempscorner.com/rooms",
        "https://www.booking.com/hotel/a",
      ],
      action: { kind: "write", keyword: "hotel near kemps corner" },
    });
    expect(result.gaps[1].evidence).toEqual(["Hotel Kemps Corner"]);
  });

  it("treats every site the same, whatever its name or country", () => {
    const sites = [
      "https://www.justdial.com/a",
      "https://www.reddit.com/r/x",
      "https://www.google.com/maps/place/?q=1",
      "https://uslugirozwojowe.parp.gov.pl/b",
      "https://pizza-school.pl/",
    ];
    const result = whyNotCited([answer({ cites: sites })], own);
    expect(result.gaps.map((g) => g.kind)).toEqual(["cited_pages"]);
    expect(result.gaps[0].evidence).toHaveLength(5);
  });

  it("leaves out answers that already cite the site, including its subdomains", () => {
    const result = whyNotCited(
      [
        answer({ cites: ["https://www.theshalimarhotel.com/dining"] }),
        answer({ cites: ["https://book.theshalimarhotel.com/"] }),
        answer({
          brands: [
            { name: "Shalimar", domain: own, mentioned: true, cited: true },
          ],
          cites: ["https://www.booking.com/x"],
        }),
      ],
      own,
    );
    expect(result).toEqual({ answered: 3, cited: 3, gaps: [] });
  });

  it("separates being named without a link from not being named", () => {
    const result = whyNotCited(
      [
        answer({
          prompt: "best seafood in mumbai",
          brands: [
            { name: "Shalimar", domain: own, mentioned: true, cited: false },
          ],
        }),
      ],
      own,
    );
    expect(result.gaps).toEqual([
      expect.objectContaining({
        kind: "named_not_linked",
        answers: 1,
        action: {
          kind: "write",
          label: "Write the answer page",
          keyword: "best seafood in mumbai",
        },
      }),
    ]);
  });

  it("ignores failed, pending and empty answers", () => {
    const result = whyNotCited(
      [
        answer({ status: "failed", cites: ["https://www.booking.com/a"] }),
        answer({ status: "queued", cites: ["https://www.booking.com/a"] }),
        answer({ answer: "  ", cites: ["https://www.booking.com/a"] }),
      ],
      own,
    );
    expect(result).toEqual({ answered: 0, cited: 0, gaps: [] });
  });

  it("keeps the editor keyword within its 200 character limit", () => {
    const long = "q".repeat(300);
    const result = whyNotCited(
      [answer({ prompt: long, cites: ["https://rival.example/page"] })],
      own,
    );
    const action = result.gaps[0].action;
    expect(action.kind === "write" && action.keyword.length).toBe(200);
  });

  it("drops tracking parameters from cited pages", () => {
    const result = whyNotCited(
      [
        answer({
          cites: [
            "https://rival.example/about/?utm_source=chatgpt.com&lang=en#team",
          ],
        }),
      ],
      own,
    );
    expect(result.gaps[0]?.detail).toContain("In 1 answer AI cited");
    expect(result.gaps[0]?.evidence).toEqual([
      "https://rival.example/about/?lang=en",
    ]);
  });
});
