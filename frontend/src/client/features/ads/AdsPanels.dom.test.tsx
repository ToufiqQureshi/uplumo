// @vitest-environment happy-dom
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, type ReactNode } from "react";
import { createRoot, type Root } from "react-dom/client";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { AudiencePicker, describeAudience } from "./AudiencePicker";
import { CampaignWizard } from "./CampaignWizard";
import { KeywordInsightsPanel } from "./KeywordInsightsPanel";
import { LandingCheckPanel } from "./LandingCheckPanel";

let root: Root;
let host: HTMLDivElement;
let client: QueryClient;

beforeEach(() => {
  vi.stubGlobal("IS_REACT_ACT_ENVIRONMENT", true);
  client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  host = document.createElement("div");
  document.body.append(host);
  root = createRoot(host);
});

afterEach(async () => {
  await act(async () => root.unmount());
  client.clear();
  host.remove();
  vi.unstubAllGlobals();
});

async function show(node: ReactNode, answer: (url: string) => unknown) {
  const fetcher = vi.fn(async (url: string, _request?: RequestInit) =>
    Response.json(answer(url)),
  );
  vi.stubGlobal("fetch", fetcher);
  await act(async () => {
    root.render(
      <QueryClientProvider client={client}>{node}</QueryClientProvider>,
    );
  });
  return fetcher;
}

const button = (text: string) =>
  Array.from(host.querySelectorAll("button")).find((item) =>
    item.textContent?.includes(text),
  );

it("shows no keyword flags until the customer asks, and none without data", async () => {
  const fetcher = await show(
    <KeywordInsightsPanel
      projectId="p"
      keywords={"accounting service"}
      onAdd={() => {}}
      onRemove={() => {}}
    />,
    () => ({ searchConsole: false, checked: [], suggestions: [] }),
  );
  expect(fetcher).not.toHaveBeenCalled();
  expect(host.textContent).not.toContain("free clicks");
  await act(async () => button("Check my keywords")?.click());
  await vi.waitFor(() =>
    expect(host.textContent).toContain("Nothing to compare yet"),
  );
  expect(host.textContent).not.toContain("Ads can fill this gap");
  const [url, request] = fetcher.mock.calls[0] ?? [];
  expect(url).toContain("/ads/keywords/insights");
  const body = request?.body;
  expect(typeof body === "string" && JSON.parse(body)).toEqual({
    keywords: ["accounting service"],
  });
});

it("flags free clicks and gaps, offers removal and one-click ideas", async () => {
  const added: string[] = [];
  const removed: string[] = [];
  await show(
    <KeywordInsightsPanel
      projectId="p"
      keywords={"accountant near me\naudit services\ngst help"}
      onAdd={(word) => added.push(word)}
      onRemove={(word) => removed.push(word)}
    />,
    () => ({
      searchConsole: true,
      checked: [
        {
          keyword: "accountant near me",
          sources: ["tracked", "search_console"],
          position: 2,
          positionSource: "tracked",
          clicks: 20,
          flag: "already_free",
          estimatedSavingsUsd: 90,
        },
        {
          keyword: "audit services",
          sources: ["tracked"],
          position: 18,
          flag: "ads_can_fill",
        },
        { keyword: "gst help", sources: [], position: null, flag: "" },
      ],
      suggestions: [
        {
          keyword: "tax filing help",
          sources: ["search_console"],
          position: 14,
          flag: "ads_can_fill",
        },
        { keyword: "gst help", sources: ["saved"], position: null, flag: "" },
      ],
    }),
  );
  await act(async () => button("Check my keywords")?.click());
  await vi.waitFor(() =>
    expect(host.textContent).toContain("You already get free clicks here"),
  );
  expect(host.textContent).toContain("Ads can fill this gap");
  expect(host.textContent).toContain("About $90 of clicks");
  expect(host.textContent).toContain("ranks 2 on Google");
  // A keyword with no flag and one already typed are not repeated as ideas.
  expect(host.textContent).not.toContain("gst help");
  await act(async () => button("Remove")?.click());
  expect(removed).toEqual(["accountant near me"]);
  await act(async () => button("tax filing help")?.click());
  expect(added).toEqual(["tax filing help"]);
});

it("shows no savings figure when the data cannot support one", async () => {
  await show(
    <KeywordInsightsPanel
      projectId="p"
      keywords="boots"
      onAdd={() => {}}
      onRemove={() => {}}
    />,
    () => ({
      searchConsole: false,
      checked: [
        {
          keyword: "boots",
          sources: ["tracked"],
          position: 1,
          flag: "already_free",
        },
      ],
      suggestions: [],
    }),
  );
  await act(async () => button("Check my keywords")?.click());
  await vi.waitFor(() => expect(host.textContent).toContain("free clicks"));
  expect(host.textContent).not.toContain("About $");
});

it("shows nothing for a page no audit covered", async () => {
  const fetcher = await show(
    <LandingCheckPanel projectId="p" url="https://example.com/contact" />,
    () => ({
      found: false,
      broken: false,
      missingTitle: false,
      missingDescription: false,
      issues: [],
    }),
  );
  await vi.waitFor(() => expect(fetcher).toHaveBeenCalled());
  expect(host.textContent).toBe("");
});

it("does not even look up an address that is not an https page", async () => {
  const fetcher = await show(
    <LandingCheckPanel projectId="p" url="example.com" />,
    () => ({}),
  );
  expect(fetcher).not.toHaveBeenCalled();
  expect(host.textContent).toBe("");
});

it("lists the audit's problems for the exact page with a Fix-it link", async () => {
  await show(
    <LandingCheckPanel projectId="p" url="https://example.com/contact" />,
    () => ({
      found: true,
      auditedAt: "2030-01-01T00:00:00Z",
      broken: false,
      statusCode: 200,
      mobileScore: 41,
      missingTitle: true,
      missingDescription: false,
      issues: [{ type: "missing_h1", severity: "warning" }],
    }),
  );
  await vi.waitFor(() =>
    expect(host.textContent).toContain("The page has no title."),
  );
  expect(host.textContent).toContain("mobile speed score 41/100");
  expect(host.textContent).toContain("missing h1");
  expect(host.textContent).toContain("no new audit was started");
  const link = host.querySelector<HTMLAnchorElement>('a[href$="/p/p/fix-it"]');
  expect(link?.textContent).toBe("Open Fix-it");
});

it("says a clean audited page is fine instead of inventing advice", async () => {
  await show(
    <LandingCheckPanel projectId="p" url="https://example.com/contact" />,
    () => ({
      found: true,
      broken: false,
      missingTitle: false,
      missingDescription: false,
      issues: [],
      mobileScore: 92,
    }),
  );
  await vi.waitFor(() =>
    expect(host.textContent).toContain("No problems found."),
  );
  expect(host.querySelector('a[href*="fix-it"]')).toBeNull();
});

it("suggests an audience only from the data it gets", async () => {
  let value = {};
  const places: string[] = [];
  await show(
    <AudiencePicker
      projectId="p"
      value={value}
      onChange={(next) => (value = next)}
      onPlace={(name) => places.push(name)}
    />,
    () => ({
      analytics: true,
      countries: [{ code: "IN", share: 0.7 }],
      ages: [
        {
          value: "AGE_RANGE_25_34",
          label: "25 to 34",
          users: 80,
          keyEvents: 12,
          suggested: true,
        },
        {
          value: "AGE_RANGE_55_64",
          label: "55 to 64",
          users: 30,
          keyEvents: 0,
          suggested: false,
        },
      ],
      genders: [],
    }),
  );
  expect(host.textContent).not.toContain("Where your visitors come from");
  await act(async () => button("Suggest from my visitors")?.click());
  await vi.waitFor(() =>
    expect(host.textContent).toContain("Ages that complete your goals"),
  );
  expect(host.textContent).toContain("India");
  expect(host.textContent).not.toContain("Who completes your goals");
  await act(async () => button("Use 25 to 34")?.click());
  expect(value).toEqual({ ageRanges: ["AGE_RANGE_25_34"] });
  await act(async () => button("India")?.click());
  expect(places).toEqual(["India"]);
});

it("says so when there is not enough visitor data to suggest anything", async () => {
  await show(
    <AudiencePicker
      projectId="p"
      value={{}}
      onChange={() => {}}
      onPlace={() => {}}
    />,
    () => ({ analytics: false, countries: [], ages: [], genders: [] }),
  );
  await act(async () => button("Suggest from my visitors")?.click());
  await vi.waitFor(() =>
    expect(host.textContent).toContain("Not enough visitor data"),
  );
});

it("describes a restricted audience in words and says nothing for everyone", () => {
  expect(describeAudience({})).toEqual([]);
  expect(
    describeAudience({
      ageRanges: ["AGE_RANGE_25_34", "AGE_RANGE_35_44"],
      genders: ["FEMALE", "MALE"],
    }),
  ).toEqual(["Age: 25 to 34, 35 to 44"]);
});

it("keeps the customer on the first step until goal, page and name are valid", async () => {
  const fetcher = await show(
    <CampaignWizard
      projectId="p"
      account={{
        id: "1234567890",
        currencyCode: "USD",
        timeZone: "UTC",
        testAccount: true,
      }}
      onSaved={() => {}}
      onCancel={() => {}}
      onReconnect={() => {}}
    />,
    () => ({}),
  );
  expect(host.textContent).toContain("1. Goal and page");
  await act(async () => button("Next")?.click());
  expect(host.textContent).toContain("Name the campaign");
  expect(host.textContent).toContain("full https:// address");
  expect(host.textContent).toContain("Choose what should count as a result");
  expect(host.querySelector('[aria-current="step"]')?.textContent).toContain(
    "Goal and page",
  );
  // Opening the wizard and failing validation asks nobody anything.
  expect(fetcher).not.toHaveBeenCalled();
});

it("sends no Google Ads request until a Find button is pressed", async () => {
  const fetcher = await show(
    <CampaignWizard
      projectId="p"
      account={{
        id: "1234567890",
        currencyCode: "USD",
        timeZone: "UTC",
        testAccount: true,
      }}
      onSaved={() => {}}
      onCancel={() => {}}
      onReconnect={() => {}}
    />,
    () => ({ goals: [] }),
  );
  expect(fetcher).not.toHaveBeenCalled();
  await act(async () => button("Load my conversion goals")?.click());
  await vi.waitFor(() => expect(fetcher).toHaveBeenCalledTimes(1));
  expect(fetcher.mock.calls[0]?.[0]).toContain("/ads/goals");
  await vi.waitFor(() =>
    expect(host.textContent).toContain("no conversion action yet"),
  );
});

function type(input: HTMLInputElement, value: string) {
  // React ignores a plain `input.value = ...`, so the native setter is used.
  /* oxlint-disable typescript-eslint(unbound-method) */
  const set = Object.getOwnPropertyDescriptor(
    HTMLInputElement.prototype,
    "value",
  )?.set;
  /* oxlint-enable typescript-eslint(unbound-method) */
  set?.call(input, value);
  input.dispatchEvent(new Event("input", { bubbles: true }));
}

it("keeps what the customer typed and clears the matching problems", async () => {
  await show(
    <CampaignWizard
      projectId="p"
      account={{
        id: "1234567890",
        currencyCode: "USD",
        timeZone: "UTC",
        testAccount: true,
      }}
      onSaved={() => {}}
      onCancel={() => {}}
      onReconnect={() => {}}
    />,
    () => ({}),
  );
  const [name, page] = Array.from(host.querySelectorAll("input"));
  await act(async () => {
    if (name) type(name, "Search pilot");
    if (page) type(page, "https://example.com/contact");
  });
  await act(async () => button("Next")?.click());
  expect(host.textContent).not.toContain("Name the campaign");
  expect(host.textContent).not.toContain("full https:// address");
  expect(host.textContent).toContain("Choose what should count as a result");
  expect(host.querySelector<HTMLInputElement>("input")?.value).toBe(
    "Search pilot",
  );
});
