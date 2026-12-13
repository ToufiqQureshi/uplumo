import { expect, test } from "@playwright/test";
import { z } from "zod";
import { installGrowthFixtures } from "./search-growth.fixtures";

const bodySchema = z.object({
  periodDays: z.number().optional(),
  startDate: z.string().optional(),
  endDate: z.string().optional(),
  compare: z.enum(["previous", "month", "year"]).optional(),
  share: z.boolean().optional(),
  editContent: z.boolean().optional(),
  contentEdits: z.record(z.string(), z.string()).optional(),
  layout: z.object({
    theme: z.object({ accent: z.string() }),
    pages: z.array(
      z.object({
        id: z.string(),
        title: z.string(),
        widgets: z.array(
          z.object({
            type: z.string(),
            options: z.object({ items: z.array(z.string()).optional() }),
          }),
        ),
      }),
    ),
  }),
});
type Body = z.infer<typeof bodySchema>;
const takeawayId = "716b32f50bb3aab569f478b298a19877";
const takeaway = "Clicks increased on branded searches.";

/** A tiny stand-in for the server's document: one section per page. */
function reportHtml(body: Body) {
  const pages = body.layout.pages
    .map(
      (p, index) =>
        `<section class="page" id="page-${p.id}"><h2>${p.title}</h2><p>${p.widgets.length} widgets on ${p.title}</p>${index === 0 ? `<p>${body.contentEdits?.[takeawayId] ?? takeaway}</p>` : ""}</section>`,
    )
    .join("");
  return `<!doctype html><html lang="en"><head><title>Report</title></head><body><main>${pages}</main></body></html>`;
}

test("builder previews the real report, adds a chosen-pages widget and saves once", async ({
  page,
}) => {
  await page.clock.setFixedTime(new Date("2026-11-21T12:00:00Z"));
  const { paid } = await installGrowthFixtures(page);
  const path = "**/api/v1/projects/e2e-project/reports";
  const previews: Body[] = [];
  const generated: Body[] = [];
  await page.route(`${path}/list`, (route) =>
    route.fulfill({ json: { reports: [] } }),
  );
  await page.route(`${path}/templates/list`, (route) =>
    route.fulfill({ json: { templates: [], remaining: 0 } }),
  );
  await page.route(`${path}/layouts/list`, (route) =>
    route.fulfill({ json: { layouts: [] } }),
  );
  await page.route(`${path}/options`, (route) =>
    route.fulfill({
      json: {
        sources: {
          search: "",
          traffic: "Google Analytics is not connected for this project.",
        },
        pages: ["/pricing"],
        keywords: [],
        competitors: ["rival.com"],
        prompts: [],
      },
    }),
  );
  await page.route(`${path}/preview`, (route) => {
    const body = bodySchema.parse(route.request().postDataJSON());
    previews.push(body);
    // The server, not the builder, words the comparison window.
    const period =
      body.compare === "month"
        ? {
            label: "1 Oct 2026 – 31 Oct 2026",
            compare: "compared with Sep 2026 (month on month)",
          }
        : {
            label: "21 Oct 2026 – 17 Nov 2026",
            compare:
              "compared with 23 Sep 2026 – 20 Oct 2026 (previous period)",
          };
    return route.fulfill({
      json: {
        html: reportHtml(body),
        skipped: [],
        period,
        text: { widgets: {}, pages: {} },
        content: {
          missing: [],
          fields: body.editContent
            ? [
                {
                  id: takeawayId,
                  pageId: body.layout.pages[0].id,
                  label: "Page introduction",
                  kind: "text",
                  value: takeaway,
                },
              ]
            : [],
        },
      },
    });
  });
  await page.route(`${path}/generate`, (route) => {
    generated.push(bodySchema.parse(route.request().postDataJSON()));
    if (generated.length === 1) {
      return route.fulfill({
        status: 400,
        json: {
          error: { code: "validation_error", message: "Title already exists." },
        },
      });
    }
    return route.fulfill({
      json: { reportId: "r1", title: "Report", shareToken: null, skipped: [] },
    });
  });

  await page.goto("/p/e2e-project/reports");
  await page
    .getByRole("button", { name: "Create client report", exact: true })
    .first()
    .click();
  await expect(page).toHaveURL(/\/reports\/new$/);
  const frame = page.frameLocator('iframe[title="Report preview"]');
  await expect(frame.getByText("3 widgets on Summary")).toBeVisible();
  await expect(page.getByRole("button", { name: "Use #0b6bcb" })).toBeHidden();
  expect(previews.at(-1)).toMatchObject({
    periodDays: 28,
    compare: "previous",
  });
  expect(previews.at(-1)?.layout.pages).toHaveLength(8);

  // A calendar month compares with the month before, and the bar says so.
  // Nothing is requested while the dialog is open: only Apply reads again.
  const before = previews.length;
  await page.getByRole("button", { name: /· vs / }).click();
  await page.getByRole("radio", { name: "Last month", exact: true }).click();
  await page.waitForTimeout(1500);
  expect(previews).toHaveLength(before);
  await page.getByRole("button", { name: "Apply", exact: true }).click();
  await expect.poll(() => previews.at(-1)?.startDate).toBe("2026-10-01");
  expect(previews.at(-1)).toMatchObject({
    endDate: "2026-10-31",
    compare: "month",
  });
  await expect(
    page.getByText(
      "1 Oct 2026 – 31 Oct 2026, compared with Sep 2026 (month on month)",
    ),
  ).toBeVisible();
  await expect(page.getByRole("textbox", { name: "Report title" })).toHaveValue(
    "SEO report · 1 Oct – 31 Oct 2026 · month on month",
  );

  await page.getByRole("button", { name: /Add widget/ }).click();
  const dialog = page.getByRole("dialog");
  await dialog
    .getByRole("button", { name: /Pages you choose/ })
    .first()
    .click();
  await expect(
    dialog.getByRole("button", { name: "Add to page" }),
  ).toBeDisabled();
  await dialog.getByRole("button", { name: "+ /pricing" }).click();
  await dialog.getByRole("button", { name: "Add to page" }).click();
  await expect
    .poll(() => previews.at(-1)?.layout.pages[0].widgets.at(-1))
    .toMatchObject({
      type: "gsc_chosen_pages",
      options: { items: ["/pricing"] },
    });

  // The side panel stays closed until a widget or Style is chosen, so the
  // preview gets the full width.
  await page.getByRole("button", { name: "Style", exact: true }).click();
  await page.getByRole("button", { name: "Use #0b6bcb" }).click();
  await expect.poll(() => previews.at(-1)?.layout.theme.accent).toBe("#0b6bcb");

  // The Templates menu opens without crashing the page.
  await page.getByRole("button", { name: "Templates" }).click();
  await expect(
    page.getByRole("menuitem", { name: "Standard monthly report" }),
  ).toBeVisible();
  await page.keyboard.press("Escape");

  await page.getByRole("button", { name: "Edit content", exact: true }).click();
  const editor = page.getByRole("region", { name: "Report content editor" });
  const openTakeaway = () =>
    editor.getByRole("button", { name: /Page introduction/ }).click();
  await openTakeaway();
  const editedTakeaway = "Branded search led this month’s growth.";
  await editor
    .getByRole("textbox", { name: "Report field value" })
    .fill(editedTakeaway);
  await editor.getByRole("button", { name: "Apply edit" }).click();
  await expect(frame.getByText(editedTakeaway)).toBeVisible();
  await editor.getByRole("button", { name: "Restore original" }).click();
  await expect(frame.getByText(takeaway)).toBeVisible();
  await editor
    .getByRole("textbox", { name: "Report field value" })
    .fill(editedTakeaway);
  await editor.getByRole("button", { name: "Apply edit" }).click();
  await expect(frame.getByText(editedTakeaway)).toBeVisible();

  const saveDialog = page.getByRole("dialog");
  const openSave = () =>
    page.getByRole("button", { name: "Save report", exact: true }).click();
  const confirmSave = () =>
    saveDialog
      .getByRole("button", { name: "Save report", exact: true })
      .click();
  // The first save hits a title clash; reopening the dialog starts clean.
  await openSave();
  await confirmSave();
  await expect(saveDialog.getByText("Title already exists.")).toBeVisible();
  await saveDialog.getByRole("button", { name: "Cancel" }).click();
  await openSave();
  await expect(saveDialog.getByText("Title already exists.")).toBeHidden();
  await confirmSave();
  await expect.poll(() => generated.length).toBe(2);
  expect(generated[1]).toMatchObject({
    share: false,
    startDate: "2026-10-01",
    compare: "month",
    contentEdits: { [takeawayId]: editedTakeaway },
  });
  await expect(page).toHaveURL(/\/reports\/r1$/);
  expect(paid).toEqual([]);
});
