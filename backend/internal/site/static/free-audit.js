// The free SEO and AEO audit page. The form and the two tabs run the check
// for ?url= (set by this page's form, or by the landing page's buttons) and
// show the server-rendered report. Switching tabs after a report is shown
// loads the other engine's report from the cache (cached=1). Only a form
// submit or the initial audit link can run a fresh check.
(function () {
  // Download PDF prints the report. Every check is opened first so the
  // printed page has the details, and closed again afterwards.
  var opened = [];
  window.addEventListener("beforeprint", function () {
    opened = [];
    document.querySelectorAll("#audit-result details").forEach(function (detail) {
      if (!detail.open) {
        detail.open = true;
        opened.push(detail);
      }
    });
  });
  window.addEventListener("afterprint", function () {
    opened.forEach(function (detail) {
      detail.open = false;
    });
    opened = [];
  });
  document.addEventListener("click", function (event) {
    var target = event.target;
    if (target && target.closest && target.closest("[data-print-report]")) {
      window.print();
    }
  });

  var form = document.getElementById("audit-form");
  var input = document.getElementById("audit-url");
  var progress = document.getElementById("audit-progress");
  var result = document.getElementById("audit-result");
  var tabs = document.querySelectorAll(".fa-tab");
  if (!form || !input || !progress || !result) return;
  var button = form.querySelector("button");
  var steps = progress.querySelectorAll("li");
  var timer = 0;
  var running = false;
  var kind = "seo";
  var address = "";
  // The HTML of each report shown for the current address, by kind.
  var reports = {};
  var view = 0;

  function currentKind() {
    var selected = document.querySelector(".fa-tab[aria-selected='true']");
    return selected ? selected.getAttribute("data-kind") : "seo";
  }

  function setTab(next) {
    kind = next;
    tabs.forEach(function (tab) {
      tab.setAttribute("aria-selected", tab.getAttribute("data-kind") === next ? "true" : "false");
    });
    form.setAttribute("action", next === "aeo" ? "/free-aeo-audit" : "/free-seo-audit");
    var label = (next === "aeo" ? "AEO" : "SEO") + " audit";
    button.textContent = "Run " + label + " →";
    var heading = document.getElementById("audit-heading-kind");
    var seoIntro = document.getElementById("audit-intro-seo");
    var aeoIntro = document.getElementById("audit-intro-aeo");
    if (heading) heading.textContent = label;
    var tabTitle = heading && heading.getAttribute("data-title-" + next);
    if (tabTitle) document.title = tabTitle;
    if (seoIntro) seoIntro.hidden = next !== "seo";
    if (aeoIntro) aeoIntro.hidden = next !== "aeo";
    var note = document.getElementById("audit-tab-note");
    if (note) note.textContent = next === "aeo"
      ? "AEO checks AI crawler access and whether this page has clear, citable answers."
      : "SEO checks how easily Google can crawl and read this page.";
  }

  function showURL(replace) {
    var url = new URL(window.location.href);
    url.pathname = form.getAttribute("action");
    if (address) url.searchParams.set("url", address);
    else url.searchParams.delete("url");
    url.searchParams.set("type", kind);
    if (replace) {
      window.history.replaceState(null, "", url);
    } else {
      window.history.pushState(null, "", url);
    }
  }

  function showProgress(host) {
    document.getElementById("audit-progress-host").textContent = host;
    progress.hidden = false;
    var step = 0;
    function tick() {
      for (var i = 0; i < steps.length; i++) {
        steps[i].className = i < step ? "done" : i === step ? "on" : "";
      }
      // The last step keeps spinning until the report arrives.
      if (step < steps.length - 1) step++;
    }
    tick();
    timer = window.setInterval(tick, 1600);
  }

  function stopProgress() {
    window.clearInterval(timer);
    progress.hidden = true;
  }

  function show(html) {
    // The report is HTML rendered by our own server with escaped values.
    result.innerHTML = html;
    result.scrollIntoView({ behavior: "smooth", block: "start" });
  }

  // fetchReport loads the report of one kind as {status, html}. cachedOnly asks
  // the server to read the cache only, so a tab switch never counts as a fresh
  // check; a 404 then means the cache no longer holds the page.
  function fetchReport(target, cachedOnly) {
    var query = "/free-seo-audit/report?url=" + encodeURIComponent(address) + "&type=" + target;
    if (cachedOnly) query += "&cached=1";
    return fetch(query, {
      headers: { Accept: "text/html" },
      credentials: "same-origin",
    }).then(function (response) {
      return response.text().then(function (html) {
        return { status: response.status, html: html };
      });
    });
  }

  function setRunning(value) {
    running = value;
    button.disabled = value;
    tabs.forEach(function (tab) {
      tab.setAttribute("aria-disabled", value ? "true" : "false");
    });
  }

  function networkError() {
    return '<div class="fa-card fa-error" role="alert"><p>Could not reach Uplumo. Check your connection and try again.</p></div>';
  }

  function run(target) {
    if (!address || running) return;
    var requestView = ++view;
    setRunning(true);
    result.innerHTML = "";
    showProgress(address.replace(/^https?:\/\//i, "").split("/")[0]);
    progress.scrollIntoView({ behavior: "smooth", block: "center" });
    fetchReport(target, false)
      .catch(function () {
        return { status: 0, html: networkError() };
      })
      .then(function (reply) {
        if (requestView !== view) return;
        stopProgress();
        if (reply.status >= 200 && reply.status < 300) reports[target] = reply.html;
        show(reply.html);
        setRunning(false);
      });
  }

  function showCached(target) {
    var requestView = ++view;
    if (Object.prototype.hasOwnProperty.call(reports, target)) {
      show(reports[target]);
      return;
    }
    result.innerHTML = '<p role="status">Looking for the saved audit…</p>';
    fetchReport(target, true)
      .catch(function () {
        return { status: 0, html: networkError() };
      })
      .then(function (reply) {
        if (requestView !== view) return;
        if (reply.status === 404) {
          show('<div class="fa-card"><p>No saved audit for this page. Use the Run audit button to start a new check.</p></div>');
          return;
        }
        if (reply.status >= 200 && reply.status < 300) reports[target] = reply.html;
        show(reply.html);
      });
  }

  tabs.forEach(function (tab) {
    tab.addEventListener("click", function (event) {
      // Without JavaScript the link opens the other page.
      event.preventDefault();
      if (running) return;
      var target = tab.getAttribute("data-kind");
      setTab(target);
      showURL(true);
      if (address) showCached(target);
    });
  });

  window.addEventListener("popstate", function () {
    view++;
    stopProgress();
    setRunning(false);
    var params = new URLSearchParams(window.location.search);
    var type = params.get("type");
    address = (params.get("url") || "").trim();
    input.value = address;
    reports = {};
    setTab(type === "seo" || type === "aeo" ? type :
      window.location.pathname === "/free-aeo-audit" ? "aeo" : "seo");
    if (address) showCached(kind);
    else result.innerHTML = "";
  });

  form.addEventListener("submit", function (event) {
    event.preventDefault();
    var typed = input.value.trim();
    if (!typed || running) return;
    if (typed !== address) reports = {};
    address = typed;
    kind = currentKind();
    showURL(false);
    run(kind);
  });

  var params = new URLSearchParams(window.location.search);
  var initial = params.get("url");
  var initialKind = params.get("type");
  setTab(initialKind === "aeo" || initialKind === "seo" ? initialKind : currentKind());
  if (initial) {
    input.value = initial;
    address = initial.trim();
    kind = currentKind();
    run(kind);
  }
})();
