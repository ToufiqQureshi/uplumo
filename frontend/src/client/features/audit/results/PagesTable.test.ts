import { describe, it, expect } from "vitest";
import { imagesSortComparator } from "./PagesTable";

describe("imagesSortComparator", () => {
  it("sorts by images missing alt count first", () => {
    const rows = [
      { imagesMissingAlt: 2, imagesTotal: 5 },
      { imagesMissingAlt: 0, imagesTotal: 3 },
      { imagesMissingAlt: 1, imagesTotal: 2 },
    ];

    // eslint-disable-next-line unicorn/no-array-sort
    const sorted = [...rows].sort(imagesSortComparator);
    expect(sorted[0].imagesMissingAlt).toBe(0);
    expect(sorted[1].imagesMissingAlt).toBe(1);
    expect(sorted[2].imagesMissingAlt).toBe(2);
  });

  it("then sorts by total images", () => {
    const rows = [
      { imagesMissingAlt: 1, imagesTotal: 5 },
      { imagesMissingAlt: 1, imagesTotal: 2 },
      { imagesMissingAlt: 1, imagesTotal: 3 },
    ];

    // eslint-disable-next-line unicorn/no-array-sort
    const sorted = [...rows].sort(imagesSortComparator);
    expect(sorted[0].imagesTotal).toBe(2);
    expect(sorted[1].imagesTotal).toBe(3);
    expect(sorted[2].imagesTotal).toBe(5);
  });

  it("handles descending sort", () => {
    const rows = [
      { imagesMissingAlt: 0, imagesTotal: 2 },
      { imagesMissingAlt: 2, imagesTotal: 5 },
      { imagesMissingAlt: 1, imagesTotal: 3 },
    ];

    // eslint-disable-next-line unicorn/no-array-sort, unicorn/no-array-reverse
    const sorted = [...rows].sort(imagesSortComparator).reverse();
    expect(sorted[0].imagesMissingAlt).toBe(2);
    expect(sorted[1].imagesMissingAlt).toBe(1);
    expect(sorted[2].imagesMissingAlt).toBe(0);
  });
});
