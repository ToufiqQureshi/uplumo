// Run: node --test .agents/skills/qa/free-audit.test.cjs
// Execute the real public audit script with a fake DOM and deferred HTTP
// responses. No live URLs, browsers, Redis, or provider credentials needed.
const { readFileSync } = require("node:fs");
const { resolve } = require("node:path");
const vm = require("node:vm");
const test = require("node:test");
const assert = require("node:assert/strict");

const source = readFileSync(process.env.FREE_AUDIT_SCRIPT || resolve(
  __dirname, "../../../backend/internal/site/static/free-audit.js",
), "utf8");
const root = "https://uplumo.example";
const tick = () => new Promise(setImmediate);

function element(attributes = {}) {
  const handlers = {};
  return {
    attributes, innerHTML: "", value: "", hidden: true,
    addEventListener(name, cb) { handlers[name] = cb; },
    fire(name) { handlers[name]?.({ preventDefault() {} }); },
    getAttribute(name) { return attributes[name]; },
    setAttribute(name, value) { attributes[name] = value; },
    querySelectorAll() { return []; },
    scrollIntoView() {},
  };
}

function open(path = "/free-seo-audit") {
  const [seo, aeo] = ["seo", "aeo"].map((kind) => element({
    "data-kind": kind,
    "aria-selected": path.startsWith("/free-" + kind) ? "true" : "false",
  }));
  const [form, input, result, progress, host, button] = Array.from({ length: 6 }, () => element());
  form.querySelector = () => button;
  const seoHero = element();
  const aeoHero = element();
  const byId = {
    'audit-intro-seo': seoHero, 'audit-intro-aeo': aeoHero,
    "audit-form": form, "audit-url": input, "audit-progress": progress,
    "audit-result": result, "audit-progress-host": host,
  };
  const document = {
    addEventListener() {},
    getElementById: (id) => byId[id],
    querySelectorAll: (selector) => selector === ".fa-tab" ? [seo, aeo] : [],
    querySelector: () => [seo, aeo].find((tab) => tab.getAttribute("aria-selected") === "true"),
  };
  const window = element();
  window.location = new URL(path, root);
  window.history = {
    pushState(_, __, url) { window.location = new URL(url); },
    replaceState(_, __, url) { window.location = new URL(url); },
  };
  window.setInterval = () => 1;
  window.clearInterval = () => {};
  const calls = [];
  const fetch = (url) => new Promise((pass, fail) => {
    calls.push({
      url: new URL(url, root), fail,
      respond: (status, html) => pass({ status, text: async () => html }),
    });
  });
  vm.runInNewContext(source, { document, window, fetch, URL, URLSearchParams });
  return {
    calls, form, input, result, seo, aeo, window, button, seoHero, aeoHero,
    submit(value) { input.value = value; form.fire("submit"); },
    pop(path) { window.location = new URL(path, root); window.fire("popstate"); },
  };
}

test("cache miss never starts a fresh audit on tab switch", async () => {
  const b = open("/free-seo-audit?url=example.com");
  b.calls[0].respond(200, "SEO REPORT");
  await tick();
  b.aeo.fire("click");
  assert.equal(b.calls[1].url.searchParams.get("cached"), "1");
  b.calls[1].respond(404, "not found");
  await tick();
  assert.equal(b.calls.length, 2);
  assert.match(b.result.innerHTML, /Use the Run audit button/);
  b.submit("example.com");
  assert.equal(b.calls[2].url.searchParams.has("cached"), false);
  assert.equal(b.calls[2].url.searchParams.get("type"), "aeo");
});

test("a late AEO response cannot replace the report on the SEO tab", async () => {
  const b = open("/free-seo-audit?url=example.com");
  b.calls[0].respond(200, "SEO REPORT");
  await tick();
  b.aeo.fire("click");
  b.seo.fire("click");
  b.calls[1].respond(200, "AEO REPORT");
  await tick();
  assert.equal(b.result.innerHTML, "SEO REPORT");
  assert.equal(b.seo.getAttribute("aria-selected"), "true");
});

test("back and forward restore the correct input and engine from cache only", async () => {
  const b = open();
  b.submit("new.example");
  b.calls[0].respond(200, "SEO NEW");
  await tick();
  b.pop("/free-aeo-audit?url=old.example&type=aeo");
  assert.equal(b.input.value, "old.example");
  assert.equal(b.aeo.getAttribute("aria-selected"), "true");
  assert.equal(b.calls[1].url.searchParams.get("cached"), "1");
  b.calls[1].respond(200, "AEO OLD");
  await tick();
  assert.equal(b.result.innerHTML, "AEO OLD");
  b.pop("/free-seo-audit");
  assert.equal(b.result.innerHTML, "");
  assert.equal(b.input.value, "");
  assert.equal(b.calls.length, 2);
});

test("a failed check is not treated as a saved report", async () => {
  const b = open("/free-seo-audit?url=example.com");
  b.calls[0].fail(new Error("offline"));
  await tick();
  assert.match(b.result.innerHTML, /Could not reach Uplumo/);
  b.aeo.fire("click");
  b.calls[1].respond(200, "AEO REPORT");
  await tick();
  b.seo.fire("click");
  assert.equal(b.calls[2].url.searchParams.get("cached"), "1");
});

test("changing modes before submitting keeps the audit URL consistent", async () => {
  const b = open();
  b.aeo.fire("click");
  assert.equal(b.window.location.pathname, "/free-aeo-audit");
  assert.equal(b.calls.length, 0);
  b.submit("example.com");
  assert.equal(b.calls[0].url.searchParams.get("type"), "aeo");
  assert.equal(b.window.location.pathname, "/free-aeo-audit");
  assert.equal(b.window.location.searchParams.get("type"), "aeo");
});

test("no report from a pending check appears after leaving its history entry", async () => {
  const b = open("/free-aeo-audit?url=example.com");
  b.pop("/free-seo-audit");
  b.calls[0].respond(200, "WRONG REPORT");
  await tick();
  assert.equal(b.result.innerHTML, "");
  assert.equal(b.button.disabled, false);
});
test("heading and intro follow the selected audit, including Back", () => {
  const b = open();
  assert.equal(b.seoHero.hidden, false);
  assert.equal(b.aeoHero.hidden, true);
  b.aeo.fire("click");
  assert.equal(b.seoHero.hidden, true);
  assert.equal(b.aeoHero.hidden, false);
  b.pop("/free-seo-audit");
  assert.equal(b.seoHero.hidden, false);
  assert.equal(b.aeoHero.hidden, true);
});
