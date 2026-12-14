import { describe, expect, it } from "vitest";
import { questionInsights } from "./questionInsights";
import type { AnswerDetails, TrackingAnswer } from "./trackingApi";

const config = {
  brand: "Cali w Mące",
  domain: "caliwmace.pl",
  competitors: [{ name: "Moretti LAB", domain: "moretti.example" }],
};

const noDetails: AnswerDetails = {
  searchQueries: [],
  searchResults: [],
  ads: [],
  businesses: [],
  products: [],
  googleResults: [],
};

function answer(
  engine: string,
  named: boolean,
  extra: Omit<Partial<TrackingAnswer>, "details"> & {
    details?: Partial<AnswerDetails>;
  } = {},
): TrackingAnswer {
  const { details, ...rest } = extra;
  return {
    id: `${engine}-${String(named)}`,
    prompt: "Gdzie zrobić szkolenie z pizzy?",
    topic: "",
    engine,
    status: "completed",
    answer: "1. **Arte Bianca LAB** – Turek\nSzkolenie dla pizzerii.",
    errorCode: "",
    collectedAt: null,
    citations: [],
    brands: [
      {
        name: "Cali w Mące",
        domain: "caliwmace.pl",
        mentioned: named,
        cited: false,
      },
    ],
    recommended: named
      ? []
      : [
          {
            name: "Arte Bianca LAB",
            position: 1,
            url: "https://artebianca.example/",
          },
        ],
    sentiment: "",
    sentimentQuote: "",
    sentimentReason: "",
    details: { ...noDetails, ...details },
    ...rest,
  };
}

const cite = (url: string, title = "") => ({
  url,
  domain: null,
  title,
  matchedBrand: false,
});

describe("questionInsights", () => {
  it("explains a question AI answers without the customer", () => {
    const [q] = questionInsights(
      [
        answer("chat_gpt", false, {
          citations: [
            cite("https://pizza-school.pl/kursy", "Kursy"),
            cite("https://artebianca.example/kurs"),
          ],
          details: {
            searchQueries: ["szkolenie pizza neapolitańska"],
            searchResults: [
              {
                url: "https://pizza-school.pl/kursy",
                domain: "pizza-school.pl",
                title: "Kursy",
              },
              {
                url: "https://uslugirozwojowe.parp.gov.pl/x",
                domain: "uslugirozwojowe.parp.gov.pl",
                title: "BUR",
              },
            ],
          },
        }),
        answer("gemini", false),
      ],
      config,
    );
    expect(q.gap).toBe(true);
    expect(q.won).toBe(false);
    expect(q.chosen).toEqual([
      { name: "Arte Bianca LAB", url: "https://artebianca.example/" },
    ]);
    expect(q.searches).toEqual(["szkolenie pizza neapolitańska"]);
    expect(q.pages.map((p) => [p.domain, p.cited, p.foundOnly])).toEqual([
      ["pizza-school.pl", true, false],
      ["artebianca.example", true, false],
      ["uslugirozwojowe.parp.gov.pl", false, true],
    ]);
    expect(q.reasons.map((r) => r.text)).toEqual([
      "ChatGPT and Gemini recommended Arte Bianca LAB instead.",
      "ChatGPT reported a web search for this question. None of the 3 pages returned was on caliwmace.pl.",
    ]);
    expect(q.actions).toEqual([
      expect.objectContaining({
        kind: "write",
        keyword: "Gdzie zrobić szkolenie z pizzy?",
      }),
      // The chosen business's own site is not suggested as a place to be listed.
      expect.objectContaining({
        kind: "visit",
        url: "https://pizza-school.pl/kursy",
      }),
    ]);
  });

  it("never suggests a recommended business's own site as a place to be mentioned", () => {
    // Answers saved before brand sites were kept: the business is known
    // only by name, which its own page title carries.
    const [q] = questionInsights(
      [
        answer("chat_gpt", false, {
          recommended: [{ name: "Italian Pizza School", position: 1 }],
          citations: [
            cite("https://pizza-school.pl/", "Italian Pizza School"),
            cite("https://pizza-school.pl/kursy", "Kursy"),
            cite(
              "https://uslugirozwojowe.parp.gov.pl/k",
              "Baza Usług Rozwojowych",
            ),
          ],
        }),
      ],
      config,
    );
    expect(q.actions.find((a) => a.kind === "visit")).toMatchObject({
      url: "https://uslugirozwojowe.parp.gov.pl/k",
    });
  });

  it("says when AI found the customer's page but did not use it", () => {
    const [q] = questionInsights(
      [
        answer("chat_gpt", false, {
          details: {
            searchResults: [
              {
                url: "https://www.caliwmace.pl/szkolenia",
                domain: "www.caliwmace.pl",
                title: "Szkolenia",
              },
            ],
          },
        }),
      ],
      config,
    );
    expect(q.pages[0]).toMatchObject({ own: true, foundOnly: true });
    expect(q.reasons[1]?.text).toBe(
      "“Szkolenia” appeared in the returned search results but was not cited in the saved answers.",
    );
    expect(q.actions[0]).toMatchObject({
      kind: "improve",
      url: "https://www.caliwmace.pl/szkolenia",
    });
  });

  it("keeps what works when AI names and links the customer", () => {
    const [q] = questionInsights(
      [
        answer("chat_gpt", true, {
          citations: [cite("https://caliwmace.pl/u-klienta", "U klienta")],
        }),
        answer("gemini", false),
      ],
      config,
    );
    expect(q.won).toBe(true);
    expect(q.gap).toBe(false);
    expect(q.reasons[0]?.text).toBe(
      "ChatGPT named Cali w Mące in its answer and linked U klienta.",
    );
    expect(q.actions).toEqual([
      expect.objectContaining({
        kind: "improve",
        title: "Keep this page up to date",
      }),
    ]);
  });

  it("reports ratings, prices, ads and the Google rank the answers showed", () => {
    const [q] = questionInsights(
      [
        answer("chat_gpt", false, {
          details: {
            businesses: [
              {
                name: "Pizzeria Łódź",
                url: "",
                domain: "",
                rating: 4.8,
                reviews: 230,
              },
            ],
            products: [
              {
                title: "Kurs 3 dni",
                price: 1490,
                currency: "PLN",
                url: "",
                domain: "",
                merchant: "Pizza School",
              },
            ],
            ads: [
              {
                title: "Kursy",
                url: "https://moretti.example/",
                domain: "moretti.example",
                advertiser: "Moretti LAB",
              },
            ],
          },
        }),
        answer("google_ai_overview", false, {
          details: {
            googleResults: [
              {
                url: "https://a.example/",
                domain: "a.example",
                title: "A",
                rank: 1,
              },
              {
                url: "https://caliwmace.pl/",
                domain: "caliwmace.pl",
                title: "Cali",
                rank: 2,
              },
            ],
          },
        }),
      ],
      config,
    );
    const text = q.reasons.map((r) => r.text).join("\n");
    expect(text).toContain("Pizzeria Łódź (4.8★, 230 reviews)");
    expect(text).toMatch(/Kurs 3 dni: .*1,?490.* \(Pizza School\)/u);
    expect(text).toContain("Moretti LAB paid for an ad inside this answer.");
    expect(text).toContain("On Google, caliwmace.pl ranks #2");
    expect(q.google?.ownRank).toBe(2);
  });

  it("starts an excerpt at who AI chose, never at an image caption", () => {
    const [q] = questionInsights(
      [
        answer("chat_gpt", false, {
          answer: [
            "Image: Arte Bianca LAB raises money",
            "![x](https://a.example/i.png)",
            "Top picks:",
            "1. **Arte Bianca LAB** – courses for pizzerias.",
          ].join("\n"),
        }),
        // Gemini lists no businesses; its excerpt still finds the chosen one.
        answer("gemini", false, {
          recommended: [],
          answer: [
            "Training in Poland is offered by several schools.",
            "",
            "Arte Bianca LAB runs a course.",
          ].join("\n"),
        }),
      ],
      config,
    );
    const [chatGpt, gemini] = q.engines;
    expect(chatGpt.excerpt).toMatch(/^1\. \*\*Arte Bianca LAB/u);
    expect(chatGpt.excerpt).not.toContain("Image:");
    expect(gemini.excerpt).toMatch(/^Arte Bianca LAB runs a course/u);
  });

  it("counts one page reached through two hosts of a site once", () => {
    const [q] = questionInsights(
      [
        answer("chat_gpt", false, {
          citations: [
            cite("https://uslugirozwojowe.parp.gov.pl/k", "Kurs pizzy"),
            cite("https://gr-prod-bur-proxy.parp.gov.pl/k", "Kurs pizzy"),
          ],
        }),
      ],
      config,
    );
    expect(q.pages).toHaveLength(1);
  });

  it("never suggests any recommended business's site, not only the top three", () => {
    const [q] = questionInsights(
      [
        answer("chat_gpt", false, {
          recommended: ["Semrush", "Ahrefs", "Peec AI", "Profound"].map(
            (name, i) => ({ name, position: i + 1 }),
          ),
          citations: [
            cite("https://tryprofound.com/", "Visit Profound"),
            cite("https://markertion.com/best", "8 Best AI Visibility Tools"),
          ],
        }),
      ],
      config,
    );
    const visit = q.actions.find((a) => a.kind === "visit");
    expect(visit?.kind === "visit" && visit.url).toBe(
      "https://markertion.com/best",
    );
    expect(visit?.detail).toContain("“8 Best AI Visibility Tools”");
  });

  it("never suggests a cited home page, a business's own site, even when the provider misnamed it", () => {
    // Live answer: the provider listed "AI search visibility analytics"
    // where the answer named Profound, so no name points at its site.
    const [q] = questionInsights(
      [
        answer("chat_gpt", false, {
          recommended: [
            { name: "Peec AI", position: 1 },
            { name: "AI search visibility analytics", position: 2 },
          ],
          citations: [
            cite("https://www.tryprofound.com/", "Visit Profound"),
            cite("https://www.tryprofound.com/blog/x", "Profound blog"),
            cite("https://markertion.com/best", "8 Best AI Visibility Tools"),
          ],
        }),
      ],
      config,
    );
    const visit = q.actions.find((a) => a.kind === "visit");
    expect(visit?.kind === "visit" && visit.url).toBe(
      "https://markertion.com/best",
    );
  });

  it("ignores failed and empty answers", () => {
    const [q] = questionInsights(
      [
        answer("chat_gpt", false, {
          status: "failed",
          details: { searchQueries: ["x"] },
        }),
        answer("gemini", false, { answer: "  " }),
      ],
      config,
    );
    expect(q.searches).toEqual([]);
    expect(q.reasons).toEqual([]);
    expect(q.engines.every((e) => e.excerpt === "")).toBe(true);
  });
});

describe("questionInsights pages", () => {
  it("counts a cited page once though ChatGPT spells its link two ways", () => {
    // Seen live 12 Dec 2026: the cited link carries utm_source and only the
    // domain as its title; the search result has the bare link and the title.
    const [q] = questionInsights(
      [
        answer("chat_gpt", false, {
          citations: [
            cite("https://otterly.ai/?utm_source=chatgpt.com", "otterly.ai"),
            cite("https://www.rival.example/best-tools?utm_source=chatgpt.com"),
          ],
          details: {
            searchResults: [
              {
                url: "https://otterly.ai/",
                domain: "otterly.ai",
                title: "Otterly AI: AI Search Monitoring",
              },
              {
                url: "https://rival.example/best-tools/",
                domain: "rival.example",
                title: "Best tools 2026",
              },
              {
                url: "https://rival.example/best-tools?page=2",
                domain: "rival.example",
                title: "Best tools 2026, page 2",
              },
            ],
          },
        }),
      ],
      config,
    );
    expect(q.pages.map((p) => [p.domain, p.title, p.cited])).toEqual([
      ["otterly.ai", "Otterly AI: AI Search Monitoring", true],
      ["rival.example", "Best tools 2026", true],
      ["rival.example", "Best tools 2026, page 2", false],
    ]);
    expect(q.reasons[1]?.text).toContain("None of the 3 pages");
  });
});
