import { amountMicros } from "./adsApi";

/** What Google accepts; the server checks the same limits. */
export const limits = {
  name: 100,
  keyword: 80,
  keywords: 100,
  headline: 30,
  headlines: [3, 15],
  description: 90,
  descriptions: [2, 4],
  scheduleDays: [3, 90],
} as const;

export const steps = [
  { id: "goal", label: "Goal and page" },
  { id: "place", label: "Location and audience" },
  { id: "keywords", label: "Keywords" },
  { id: "ad", label: "Ad text" },
  { id: "budget", label: "Budget and schedule" },
  { id: "review", label: "Review" },
] as const;
type StepId = (typeof steps)[number]["id"];

export type WizardValues = {
  name: string;
  landingPage: string;
  conversionAction: string;
  locationId: string;
  languageId: string;
  keywords: string;
  headlines: string;
  descriptions: string;
  budget: string;
  maxCPC: string;
  start: string;
  end: string;
  declaration: boolean;
};

export const emptyValues: WizardValues = {
  name: "",
  landingPage: "",
  conversionAction: "",
  locationId: "",
  languageId: "",
  keywords: "",
  headlines: "",
  descriptions: "",
  budget: "",
  maxCPC: "",
  start: "",
  end: "",
  declaration: false,
};

export const lines = (text: string) =>
  text
    .split("\n")
    .map((line) => line.trim())
    .filter(Boolean);

/** Google wants "2030-01-01 10:00:00"; the form holds "2030-01-01T10:00". */
export const googleDate = (value: string) => value.replace("T", " ") + ":00";

function duplicates(items: string[]) {
  const seen = new Set<string>();
  return items.some((item) => {
    const key = item.toLowerCase();
    if (seen.has(key)) return true;
    seen.add(key);
    return false;
  });
}

function positive(value: string): number | null {
  try {
    const micros = amountMicros(value);
    return micros > 0 ? micros : null;
  } catch {
    return null;
  }
}

/** Whole days from start to end, both "YYYY-MM-DDTHH:mm"; null when unreadable. */
export function scheduleDays(start: string, end: string): number | null {
  const shape = /^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}$/;
  if (!shape.test(start) || !shape.test(end)) return null;
  const from = Date.parse(start + ":00Z");
  const to = Date.parse(end + ":00Z");
  if (Number.isNaN(from) || Number.isNaN(to)) return null;
  return (to - from) / 86_400_000;
}

/** The problems that stop the customer leaving a step; empty when it is ready. */
export function stepErrors(step: StepId, v: WizardValues): string[] {
  const errors: string[] = [];
  switch (step) {
    case "goal": {
      const name = v.name.trim();
      if (!name || name.length > limits.name)
        errors.push(`Name the campaign (up to ${limits.name} characters).`);
      let url: URL | null = null;
      try {
        url = new URL(v.landingPage);
      } catch {
        url = null;
      }
      if (!url || url.protocol !== "https:")
        errors.push("Enter the full https:// address of your landing page.");
      if (!v.conversionAction)
        errors.push("Choose what should count as a result.");
      break;
    }
    case "place":
      if (!v.locationId) errors.push("Choose where the ads should run.");
      if (!v.languageId) errors.push("Choose the language of your customers.");
      break;
    case "keywords": {
      const words = lines(v.keywords);
      if (words.length === 0) errors.push("Add at least one keyword.");
      if (words.length > limits.keywords)
        errors.push(`Use at most ${limits.keywords} keywords.`);
      if (words.some((word) => word.length > limits.keyword))
        errors.push(`Keep each keyword under ${limits.keyword} characters.`);
      if (duplicates(words)) errors.push("Remove the repeated keywords.");
      break;
    }
    case "ad": {
      const headlines = lines(v.headlines);
      const descriptions = lines(v.descriptions);
      if (
        headlines.length < limits.headlines[0] ||
        headlines.length > limits.headlines[1]
      )
        errors.push(
          `Write ${limits.headlines[0]} to ${limits.headlines[1]} headlines, one per line.`,
        );
      if (headlines.some((line) => line.length > limits.headline))
        errors.push(`Keep each headline within ${limits.headline} characters.`);
      if (
        descriptions.length < limits.descriptions[0] ||
        descriptions.length > limits.descriptions[1]
      )
        errors.push(
          `Write ${limits.descriptions[0]} to ${limits.descriptions[1]} descriptions, one per line.`,
        );
      if (descriptions.some((line) => line.length > limits.description))
        errors.push(
          `Keep each description within ${limits.description} characters.`,
        );
      if (duplicates(headlines) || duplicates(descriptions))
        errors.push("Remove the repeated headlines or descriptions.");
      break;
    }
    case "budget": {
      const budget = positive(v.budget);
      const cpc = positive(v.maxCPC);
      if (budget === null) errors.push("Enter the total budget as a number.");
      if (cpc === null)
        errors.push("Enter the most you will pay for a click as a number.");
      if (budget !== null && cpc !== null && cpc > budget)
        errors.push("The cost per click cannot be more than the whole budget.");
      const days = scheduleDays(v.start, v.end);
      if (days === null) errors.push("Choose a start and an end.");
      else if (days < limits.scheduleDays[0] || days > limits.scheduleDays[1])
        errors.push(
          `Run the campaign for ${limits.scheduleDays[0]} to ${limits.scheduleDays[1]} days.`,
        );
      break;
    }
    case "review":
      if (!v.declaration)
        errors.push("Confirm that this is not EU political advertising.");
      break;
  }
  return errors;
}
