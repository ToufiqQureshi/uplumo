import { describe, expect, it } from "vitest";
import { siteAddressFor } from "./types";

describe("siteAddressFor", () => {
  it("starts the audit box with the project's own website", () => {
    expect(siteAddressFor("uplumo.com")).toBe("https://uplumo.com");
    expect(siteAddressFor("  shop.example.co.in ")).toBe(
      "https://shop.example.co.in",
    );
    expect(siteAddressFor("bücher.example")).toBe("https://bücher.example");
  });

  it("leaves a full address alone", () => {
    expect(siteAddressFor("http://example.com")).toBe("http://example.com");
    expect(siteAddressFor("HTTPS://example.com/x")).toBe(
      "HTTPS://example.com/x",
    );
  });

  it("is empty for a project without a website, so the placeholder shows", () => {
    expect(siteAddressFor(null)).toBe("");
    expect(siteAddressFor(undefined)).toBe("");
    expect(siteAddressFor("   ")).toBe("");
  });
});
