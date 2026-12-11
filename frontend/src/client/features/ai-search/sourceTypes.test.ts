import { describe, expect, it } from "vitest";
import { classifySources, letters } from "./sourceTypes";
import type { TrackingAnswer } from "./trackingApi";

const config = {
  brand: "Lakeview Stays",
  domain: "lakeviewstays.example",
  competitors: [{ name: "Hillcrest Inn", domain: "hillcrestinn.example" }],
};

let n = 0;
function answer(
  namesYou: boolean,
  citations: { url: string; title?: string }[],
  recommended: string[] = [],
  extra: Partial<TrackingAnswer> = {},
): TrackingAnswer {
  n += 1;
  return {
    id: `a${n}`,
    prompt: "best stay by the lake",
    topic: "General",
    engine: "chat_gpt",
    status: "completed",
    answer: "Some answer.",
    errorCode: "",
    collectedAt: "2026-12-10T10:00:00Z",
    citations: citations.map((c) => ({
      url: c.url,
      domain: null,
      title: c.title ?? null,
      matchedBrand: false,
    })),
    brands: [
      {
        name: config.brand,
        domain: config.domain,
        mentioned: namesYou,
        cited: false,
      },
    ],
    recommended: recommended.map((name, i) => ({ name, position: i + 1 })),
    details: {
      searchQueries: [],
      searchResults: [],
      ads: [],
      businesses: [],
      products: [],
      googleResults: [],
    },
    sentiment: "",
    sentimentQuote: "",
    sentimentReason: "",
    ...extra,
  } as TrackingAnswer;
}

describe("letters", () => {
  it("keeps letters and digits of any script, decoding the address", () => {
    expect(letters("Hospitality Minds")).toBe("hospitalityminds");
    expect(letters("/Caf%C3%A9-Ünïcode_1")).toBe("caféünïcode1");
    expect(letters("दिल्ली होटल")).toBe("दिल्लीहोटल");
    expect(letters("%E0%A4")).toBe("e0a4");
  });
});

describe("classifySources", () => {
  it("sorts competitor sites, listings and articles from the answers", () => {
    const answers = [
      answer(
        false,
        [
          // tracked competitor's site
          { url: "https://www.hillcrestinn.example/rooms" },
          // a business AI named, matched by letters (no link from AI)
          { url: "https://bluepeakresort.example/offers", title: "Offers" },
          // home page of a business nobody named
          { url: "https://quietpines.example/", title: "Quiet Pines" },
          // directory page about one competitor
          {
            url: "https://www.staydirectory.example/lake/hillcrest-inn-123",
            title: "Hillcrest Inn - reviews",
          },
          // roundup article naming no single business in its address
          {
            url: "https://travelguide.example/best-lake-stays-2026",
            title: "12 best lake stays",
          },
        ],
        ["Blue Peak Resort & Spa", "Hotel rooms near the lake"],
      ),
      answer(true, [
        // directory page about the customer
        {
          url: "https://reviewsite.example/biz/lakeview-stays",
          title: "Lakeview Stays",
        },
        // the customer's own site is never a source to act on
        { url: "https://blog.lakeviewstays.example/" },
        {
          url: "https://travelguide.example/best-lake-stays-2026?utm_source=x",
        },
      ]),
    ];

    const out = classifySources(answers, config);

    expect(out.business.map((s) => [s.site, s.name])).toEqual([
      ["bluepeakresort.example", "Blue Peak Resort & Spa"],
      ["hillcrestinn.example", "Hillcrest Inn"],
      ["quietpines.example", "quietpines.example"],
    ]);
    expect(
      out.listing.map((s) => [s.site, s.profiles, s.youListed, s.withoutYou]),
    ).toEqual([
      ["staydirectory.example", ["Hillcrest Inn"], false, 1],
      ["reviewsite.example", [], true, 0],
    ]);
    expect(out.content).toEqual([
      {
        site: "travelguide.example",
        kind: "content",
        name: "travelguide.example",
        answers: 2,
        withoutYou: 1,
        profiles: [],
        youListed: false,
        pages: [
          {
            url: "https://travelguide.example/best-lake-stays-2026",
            title: "12 best lake stays",
          },
        ],
      },
    ]);
  });

  it("does not treat a described category or a short name as a business", () => {
    const out = classifySources(
      [
        answer(
          false,
          [
            {
              url: "https://hotel.example/guide",
              title: "Hotel rooms near the lake: a guide",
            },
          ],
          ["Hotel rooms near the lake"],
        ),
      ],
      { ...config, competitors: [] },
    );
    // "hotel" is too short to prefix-match the name, and a name that matches
    // no cited site is not used to spot pages about a business.
    expect(out.business).toEqual([]);
    expect(out.listing).toEqual([]);
    expect(out.content.map((s) => s.site)).toEqual(["hotel.example"]);
  });

  it("ignores failed and empty answers and bad addresses", () => {
    const out = classifySources(
      [
        answer(false, [{ url: "https://a.example/" }], [], {
          status: "failed",
        }),
        answer(false, [{ url: "https://b.example/" }], [], { answer: "  " }),
        answer(false, [{ url: "not a url" }]),
      ],
      config,
    );
    expect(out).toEqual({ business: [], listing: [], content: [] });
  });

  it("counts sites and pages once per answer, ordered by answers without you", () => {
    const out = classifySources(
      [
        answer(true, [
          { url: "https://one.example/post" },
          { url: "https://one.example/post#:~:text=x" },
        ]),
        answer(true, [{ url: "https://one.example/other" }]),
        answer(true, [{ url: "https://one.example/other" }]),
        answer(false, [{ url: "https://two.example/post" }]),
      ],
      config,
    );
    expect(
      out.content.map((s) => [s.site, s.answers, s.withoutYou, s.pages.length]),
    ).toEqual([
      ["two.example", 1, 1, 1],
      ["one.example", 3, 0, 2],
    ]);
    // /other is in two answers, /post in one (cited twice there).
    expect(out.content[1]?.pages.map((p) => p.url)).toEqual([
      "https://one.example/other",
      "https://one.example/post",
    ]);
  });
});
