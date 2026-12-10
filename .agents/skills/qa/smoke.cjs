// Live smoke test of uplumo.com public pages. No sign-in, no paid calls.
// Run from any folder: node .agents/skills/qa/smoke.cjs [base-url]
// Prints one line per page; exits 1 if any page is not 200 or throws a JS error.
const { chromium } = require("playwright");

const base = process.argv[2] || "https://uplumo.com";
const pages = [
  "/", "/pricing", "/free-seo-audit", "/free-aeo-audit", "/blog",
  "/sign-in", "/sign-up", "/terms", "/refunds", "/privacy", "/about",
  "/readyz", "/sitemap.xml", "/robots.txt", "/llms.txt",
];
// Third-party analytics may be blocked in a sandbox; that is not a site bug.
const ignore = /googletagmanager|cloudflareinsights|ERR_TUNNEL|ERR_BLOCKED/;

(async () => {
  const browser = await chromium.launch();
  const page = await browser.newPage();
  let failed = 0;
  for (const path of pages) {
    const errors = [];
    page.removeAllListeners("pageerror");
    page.removeAllListeners("console");
    page.on("pageerror", (e) => errors.push(e.message.slice(0, 160)));
    page.on("console", (m) => {
      if (m.type() === "error" && !ignore.test(m.text())) errors.push(m.text().slice(0, 160));
    });
    let status = 0;
    try {
      const res = await page.goto(base + path, { waitUntil: "networkidle", timeout: 30000 });
      status = res ? res.status() : 0;
    } catch (e) {
      errors.push("load: " + e.message.slice(0, 120));
    }
    const ok = status === 200 && errors.length === 0;
    if (!ok) failed++;
    console.log(`${ok ? "ok  " : "FAIL"} ${status} ${path}${errors.length ? "  " + JSON.stringify(errors) : ""}`);
  }
  await browser.close();
  process.exit(failed ? 1 : 0);
})();
