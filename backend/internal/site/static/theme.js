// Public pages share the app's saved preference; no account or API is needed.
(() => {
  const key = "theme-preference";
  const media = window.matchMedia("(prefers-color-scheme: dark)");
  let unsaved = null;
  function preference() {
    if (unsaved) return unsaved;
    try {
      const value = window.localStorage.getItem(key);
      // New visitors get light; dark or "system" only when they chose it.
      return value === "dark" || value === "system" ? value : "light";
    } catch {
      return "light";
    }
  }
  function apply() {
    const value = preference();
    const light = value === "light" || (value === "system" && !media.matches);
    document.documentElement.setAttribute(
      "data-theme",
      light ? "uplumo" : "uplumo-dark",
    );
    const meta = document.querySelector('meta[name="theme-color"]');
    if (meta) meta.content = light ? "#fafcf9" : "#07090a";
    const control = document.getElementById("site-theme");
    if (control) {
      control.setAttribute(
        "aria-label",
        light ? "Switch to dark theme" : "Switch to light theme",
      );
    }
    return light;
  }
  // Runs before CSS to avoid a wrong-theme flash; CSP permits self-hosted JS.
  apply();
  media.addEventListener("change", apply);
  window.addEventListener("storage", (event) => {
    if (event.key === null || event.key === key) {
      unsaved = null;
      apply();
    }
  });
  document.addEventListener("DOMContentLoaded", () => {
    const control = document.getElementById("site-theme");
    control.hidden = false;
    // One click flips what is on screen and saves it.
    control.addEventListener("click", () => {
      const value = apply() ? "dark" : "light";
      try {
        window.localStorage.setItem(key, value);
        unsaved = null;
      } catch {
        unsaved = value;
      }
      apply();
      window.dispatchEvent(new Event("theme-preference-change"));
    });
    apply();
  });
})();
