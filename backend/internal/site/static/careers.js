// The careers page's apply form. "Apply for this role" picks the role in the
// form; the form posts the application, CV included, to Uplumo and shows the
// answer on the page. Nothing opens an email app.
(function () {
  var form = document.getElementById("apply-form");
  if (!form) return;
  var status = form.querySelector(".apply-status");
  var button = form.querySelector("button[type=submit]");
  var maxCV = 5 * 1024 * 1024;

  document.addEventListener("click", function (event) {
    var link = event.target && event.target.closest && event.target.closest("[data-apply-role]");
    if (link) form.elements.role.value = link.getAttribute("data-apply-role");
  });

  function show(message, ok) {
    status.textContent = message;
    status.hidden = false;
    status.className = "wide apply-status " + (ok ? "ok" : "error");
  }

  function mark(name) {
    var field = name && form.elements[name];
    if (field && field.focus) {
      field.setAttribute("aria-invalid", "true");
      field.focus();
    }
  }

  form.addEventListener("input", function (event) {
    if (event.target) event.target.removeAttribute("aria-invalid");
  });

  form.addEventListener("submit", function (event) {
    event.preventDefault();
    var invalid = form.querySelector(":invalid");
    if (invalid) {
      show("Please fill in every required field correctly.", false);
      mark(invalid.name);
      return;
    }
    var cv = form.elements.cv.files[0];
    if (!cv || cv.size > maxCV || !/\.pdf$/i.test(cv.name)) {
      show("Attach your CV as a PDF of 5 MB or less.", false);
      mark("cv");
      return;
    }
    button.disabled = true;
    show("Sending your application…", true);
    fetch(form.action, { method: "POST", body: new FormData(form), credentials: "omit" })
      .then(function (response) {
        if (response.ok) {
          form.reset();
          show("Thank you. We have your application and will email you if your experience fits.", true);
          return;
        }
        return response.json().then(
          function (body) {
            var error = (body && body.error) || {};
            show(error.message || "Something went wrong. Try again.", false);
            if (error.code && error.code.indexOf("invalid_") === 0) mark(error.code.slice(8));
          },
          function () {
            show("Something went wrong. Try again.", false);
          }
        );
      })
      .catch(function () {
        show("Could not reach Uplumo. Check your connection and try again.", false);
      })
      .then(function () {
        button.disabled = false;
      });
  });
})();
