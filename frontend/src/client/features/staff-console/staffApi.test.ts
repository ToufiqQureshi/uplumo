import { describe, expect, it } from "vitest";
import { formatMoney } from "./staffApi";

describe("formatMoney", () => {
  it("preserves cents and paise and omits zero fractions", () => {
    expect(formatMoney(249900, "INR")).toBe("₹2,499");
    expect(formatMoney(3900, "USD")).toBe("$39");
    expect(formatMoney(3949, "USD")).toBe("$39.49");
    expect(formatMoney(0, "INR")).toBe("₹0");
  });
});
