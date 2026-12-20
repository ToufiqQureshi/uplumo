// @vitest-environment happy-dom
import { act } from "react";
import { createRoot, type Root } from "react-dom/client";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { afterEach, beforeEach, expect, it } from "vitest";
import { CareersPage } from "./CareersPage";
import { jobApplicationsQueryOptions, type JobApplication } from "./staffApi";

// Owner, 19 Dec 2026: who applied for which job, and what they sent, must
// show in the staff console instead of arriving by email.

Object.assign(globalThis, { IS_REACT_ACT_ENVIRONMENT: true });

let host: HTMLDivElement;
let root: Root;

const statuses = ["new", "shortlisted", "rejected", "hired"];

const asha: JobApplication = {
  id: "app-1",
  createdAt: "2026-12-19T08:00:00Z",
  role: "golang-developer",
  roleTitle: "Golang Developer",
  name: "Asha Verma",
  email: "asha@example.test",
  phone: "+91 98765 43210",
  city: "Pune",
  experience: 3,
  links: "https://github.com/example\njavascript:alert(1)",
  note: "I run Go services.\nThree years.",
  cvBytes: 204800,
  status: "new",
  statusChangedAt: null,
  statusChangedBy: "",
};

const ravi: JobApplication = {
  ...asha,
  id: "app-2",
  role: "seo-specialist",
  roleTitle: "SEO Specialist",
  name: "Ravi Kumar",
  email: "ravi@example.test",
  status: "shortlisted",
  statusChangedAt: "2026-12-19T10:00:00Z",
  statusChangedBy: "staff@example.test",
};

beforeEach(() => {
  host = document.createElement("div");
  document.body.append(host);
  root = createRoot(host);
});

afterEach(() => {
  act(() => root.unmount());
  host.remove();
});

async function show(applications: JobApplication[]) {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false, staleTime: Infinity } },
  });
  client.setQueryData(jobApplicationsQueryOptions().queryKey, {
    applications,
    statuses,
  });
  await act(async () => {
    root.render(
      <QueryClientProvider client={client}>
        <CareersPage />
      </QueryClientProvider>,
    );
  });
}

const button = (label: string) =>
  [...host.querySelectorAll("button")].find((b) =>
    b.textContent?.startsWith(label),
  )!;

it("shows who applied, for which role, what they wrote and their CV", async () => {
  await show([asha]);
  const text = host.textContent ?? "";
  for (const part of [
    "Asha Verma",
    "Golang Developer",
    "asha@example.test",
    "+91 98765 43210",
    "Pune",
    "3 years experience",
    "I run Go services.",
    "CV (200 KB)",
  ]) {
    expect(text).toContain(part);
  }
  const hrefs = [...host.querySelectorAll("a")].map((a) =>
    a.getAttribute("href"),
  );
  expect(hrefs).toContain("/api/v1/staff/careers/app-1/cv");
  expect(hrefs).toContain("tel:+919876543210");
  expect(hrefs).toContain("https://github.com/example");
  expect(host.textContent).not.toContain("javascript:");
});

it("filters by status and role", async () => {
  await show([asha, ravi]);
  expect(button("All").textContent).toBe("All (2)");
  await act(async () => button("Shortlisted").click());
  expect(host.textContent).toContain("Ravi Kumar");
  expect(host.textContent).not.toContain("Asha Verma");
  expect(host.textContent).toContain("Shortlisted by staff@example.test");
  await act(async () => button("Hired").click());
  expect(host.textContent).toContain("No applications match these filters.");
  await act(async () => button("All").click());
  const role = host.querySelector<HTMLSelectElement>(
    'select[aria-label="Role"]',
  )!;
  await act(async () => {
    role.value = "golang-developer";
    role.dispatchEvent(new Event("change", { bubbles: true }));
  });
  expect(host.textContent).toContain("Asha Verma");
  expect(host.textContent).not.toContain("Ravi Kumar");
});

it("says so when nobody has applied", async () => {
  await show([]);
  expect(host.textContent).toContain("No applications yet.");
});
