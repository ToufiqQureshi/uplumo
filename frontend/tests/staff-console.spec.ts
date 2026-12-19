import { expect, test } from "@playwright/test";
import { installGrowthFixtures } from "./search-growth.fixtures";

test.use({ locale: "de-DE", timezoneId: "UTC" });

for (const width of [375, 1280]) {
  test(`staff can scroll to the last action and back at ${width}px`, async ({
    page,
  }) => {
    await installGrowthFixtures(page);
    await page.route("**/api/v1/admin/access", (route) =>
      route.fulfill({ json: { staff: true } }),
    );
    const actions = Array.from({ length: 50 }, (_, index) => ({
      action: "block",
      actorEmail: "staff@example.test",
      targetEmail: "",
      targetId: "",
      detail: `Action number ${index + 1}`,
      createdAt: "2026-09-18T15:04:00Z",
    }));
    await page.route("**/api/v1/staff/actions", (route) =>
      route.fulfill({ json: { actions } }),
    );
    await page.setViewportSize({ width, height: 600 });
    await page.goto("/staff/activity");
    const last = page.getByText("Action number 50", { exact: true });
    await expect(last).toBeAttached();
    const lastRow = page.getByRole("row").filter({ has: last });
    await expect(lastRow).not.toBeInViewport();
    await page.mouse.move(100, 500);
    await page.mouse.wheel(0, 10000);
    await expect(lastRow).toBeInViewport();
    await page.mouse.wheel(0, -10000);
    await expect(
      page.getByRole("navigation", { name: "Staff console" }),
    ).toBeInViewport();
    await expect(
      page.getByRole("cell", { name: "18.09.2026, 15:04" }).first(),
    ).toBeVisible();
  });
}
