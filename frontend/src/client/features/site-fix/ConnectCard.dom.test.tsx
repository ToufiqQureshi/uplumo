// @vitest-environment happy-dom
import { act } from "react";
import { createRoot, type Root } from "react-dom/client";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { afterEach, beforeEach, expect, it } from "vitest";
import { ConnectCard } from "./ConnectCard";
import type { PlatformInfo, SiteFixStatus } from "./siteFixApi";

Object.assign(globalThis, { IS_REACT_ACT_ENVIRONMENT: true });

let container: HTMLDivElement;
let root: Root;

beforeEach(() => {
  container = document.createElement("div");
  document.body.append(container);
  root = createRoot(container);
});

afterEach(() => {
  act(() => root.unmount());
  container.remove();
});

const status = (platforms: PlatformInfo[]): SiteFixStatus => ({
  ranges: {
    titleMin: 30,
    titleMax: 60,
    descriptionMin: 70,
    descriptionMax: 160,
    titleLimit: 200,
    descriptionLimit: 400,
  },
  allowed: true,
  platforms,
  connection: null,
});

const webflow = {
  id: "webflow",
  install: false,
  needsShop: false,
  soon: false,
  canConnect: true,
} as const;
const shopify = {
  id: "shopify",
  install: true,
  needsShop: true,
  soon: true,
  canConnect: false,
} as const;

function render(s: SiteFixStatus) {
  act(() =>
    root.render(
      <QueryClientProvider client={new QueryClient()}>
        <ConnectCard projectId="p1" status={s} />
      </QueryClientProvider>,
    ),
  );
}

const button = (text: string) =>
  [...container.querySelectorAll("button")].find((b) =>
    b.textContent?.includes(text),
  );

it("opens on a platform that can connect and shows one in review as coming soon", () => {
  render(status([shopify, webflow]));
  expect(container.textContent).toContain("API access");
  expect(container.querySelector("input")).not.toBeNull();

  act(() => button("Shopify · soon")?.click());
  expect(container.textContent).toContain(
    "Connecting Shopify sites is coming soon",
  );
  expect(button("Install on Shopify")).toBeUndefined();
  expect(container.querySelector("input")).toBeNull();
});

it("offers the install once the platform is live", () => {
  render(status([{ ...shopify, soon: false, canConnect: true }]));
  expect(button("Install on Shopify")).toBeDefined();
  expect(container.textContent).not.toContain("coming soon");
});

it("lets staff install a platform in review while saying customers see it as soon", () => {
  render(status([{ ...shopify, canConnect: true }]));
  expect(button("Shopify · soon")).toBeDefined();
  expect(container.textContent).toContain(
    "as staff you can install it to test",
  );
  expect(button("Install on Shopify")).toBeDefined();
});
