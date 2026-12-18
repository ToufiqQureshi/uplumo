import { expect, test } from "@playwright/test";

// A long shared report must scroll: html and body never scroll in this app.
const issues = Array.from({ length: 12 }, (_, i) => ({
  type: `issue-${i}`,
  title: `Issue ${i}`,
  severity: "warning",
  explanation: "Why it matters.",
  howToFix: "How to fix it.",
  evidence: [],
  affectedUrls: Array.from(
    { length: 20 },
    (__, j) => `https://example.com/p${i}-${j}`,
  ),
  affectedUrlCount: 20,
}));

for (const width of [390, 1280]) {
  test(`a long shared audit report scrolls to the end at ${width}px`, async ({
    page,
  }) => {
    await page.setViewportSize({ width, height: 800 });
    await page.route("**/api/v1/public/audit-reports/*", (route) =>
      route.fulfill({
        json: {
          role: "seo",
          audit: {
            id: "a1",
            startUrl: "https://example.com/",
            startedAt: "2026-12-03T10:00:00Z",
            completedAt: "2026-12-03T10:05:00Z",
            pagesCrawled: 35,
            status: "completed",
          },
          summary: { total: 240, critical: 0, warning: 240, info: 0 },
          issues,
          passed: ["Missing title tag"],
        },
      }),
    );
    // The preview server sends /r to the Go server, which serves the SPA
    // shell there; serve the same shell here.
    await page.route("**/r/audit/test-token", async (route) => {
      const shell = await route.fetch({ url: "http://localhost:3101/" });
      await route.fulfill({ response: shell });
    });
    await page.goto("/r/audit/test-token");
    const last = page.getByText("Checks with no findings");
    await expect(page.getByText("Issue 0", { exact: true })).toBeVisible();
    await expect(last).not.toBeInViewport();
    await page.mouse.move(width / 2, 400);
    for (let i = 0; i < 40; i++) await page.mouse.wheel(0, 1000);
    await expect(last).toBeInViewport();
  });
}
