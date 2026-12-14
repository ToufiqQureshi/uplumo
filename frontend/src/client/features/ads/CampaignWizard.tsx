import { useForm, useStore } from "@tanstack/react-form";
import { useMutation } from "@tanstack/react-query";
import { useState } from "react";
import { z } from "zod";
import { Button } from "@/client/components/ui/button";
import {
  adsRequest,
  amountMicros,
  type Account,
  type Addon,
  type Campaign,
  type Demographics,
} from "./adsApi";
import { AdsFailure } from "./AdsFailure";
import { ReviewStep } from "./ReviewStep";
import {
  AdStep,
  BudgetStep,
  GoalStep,
  KeywordsStep,
  PlaceStep,
  useGoals,
  useLookup,
} from "./WizardSteps";
import { type SetValue } from "./WizardFields";
import {
  emptyValues,
  googleDate,
  lines,
  stepErrors,
  steps,
  type WizardValues,
} from "./wizardRules";

function fromDraft(campaign: Campaign): WizardValues {
  const d = campaign.draft;
  return {
    name: d.name,
    landingPage: d.landingPage,
    conversionAction: d.conversionAction,
    locationId: d.locationId,
    languageId: d.languageId,
    keywords: d.keywords.join("\n"),
    headlines: d.headlines.join("\n"),
    descriptions: d.descriptions.join("\n"),
    budget: String(d.budgetMicros / 1_000_000),
    maxCPC: String(d.maxCpcMicros / 1_000_000),
    start: d.start.slice(0, 16).replace(" ", "T"),
    end: d.end.slice(0, 16).replace(" ", "T"),
    declaration: d.politicalDeclaration,
  };
}

/**
 * The campaign steps, one question at a time. Nothing here costs a Google
 * request until the customer presses a Find or Load button.
 */
export function CampaignWizard({
  projectId,
  account,
  addon,
  campaign,
  onSaved,
  onCancel,
  onReconnect,
}: {
  projectId: string;
  account: Account;
  addon?: Addon;
  campaign?: Campaign;
  onSaved: () => void;
  onCancel: () => void;
  onReconnect: () => void;
}) {
  const [index, setIndex] = useState(0);
  const [shown, setShown] = useState<string[]>([]);
  const [place, setPlace] = useState("");
  const [audience, setAudience] = useState<Demographics>(
    campaign?.draft.demographics ?? {},
  );
  // The page the saved audit is looked up for; set when the field loses focus.
  const [landing, setLanding] = useState(campaign?.draft.landingPage ?? "");
  const lookup = useLookup(projectId, place);
  const goals = useGoals(projectId);
  const save = useMutation({
    mutationFn: (value: WizardValues) =>
      adsRequest(
        projectId,
        campaign ? "/campaigns/" + campaign.id + "/draft" : "/campaigns",
        z.object({ id: z.string() }),
        {
          name: value.name.trim(),
          conversionAction: value.conversionAction,
          landingPage: value.landingPage.trim(),
          locationId: value.locationId,
          languageId: value.languageId,
          keywords: lines(value.keywords),
          headlines: lines(value.headlines),
          descriptions: lines(value.descriptions),
          budgetMicros: amountMicros(value.budget),
          maxCpcMicros: amountMicros(value.maxCPC),
          start: googleDate(value.start),
          end: googleDate(value.end),
          politicalDeclaration: value.declaration,
          demographics: audience,
        },
      ),
    retry: false,
    onSuccess: onSaved,
  });
  const form = useForm({
    defaultValues: campaign ? fromDraft(campaign) : emptyValues,
    onSubmit: ({ value }) => {
      for (const [at, step] of steps.entries()) {
        const problems = stepErrors(step.id, value);
        if (problems.length) {
          setIndex(at);
          setShown(problems);
          return;
        }
      }
      save.mutate(value);
    },
  });
  const values = useStore(form.store, (state) => state.values);
  const set: SetValue = (key, value) => form.setFieldValue(key, value);
  const step = steps[index] ?? steps[0];
  const last = index === steps.length - 1;
  const locationName =
    lookup.data?.locations.find((item) => item.id === values.locationId)
      ?.name ?? (values.locationId ? "Location " + values.locationId : "");
  const languageName =
    lookup.data?.languages.find((item) => item.id === values.languageId)
      ?.name ?? (values.languageId ? "Language " + values.languageId : "");

  function next() {
    const problems = stepErrors(step.id, values);
    setShown(problems);
    if (problems.length === 0) setIndex(index + 1);
  }

  return (
    <form
      className="space-y-5"
      noValidate
      onSubmit={(event) => {
        event.preventDefault();
        if (last) void form.handleSubmit();
        else next();
      }}
    >
      <div className="space-y-2">
        <h2 className="text-xl font-semibold">
          {campaign ? "Edit campaign draft" : "New Search campaign"}
        </h2>
        <ol className="flex flex-wrap gap-2 text-xs" aria-label="Steps">
          {steps.map((item, i) => (
            <li
              key={item.id}
              aria-current={i === index ? "step" : undefined}
              className={
                "rounded-full border px-2.5 py-1 " +
                (i === index
                  ? "border-primary bg-primary/10 font-medium text-primary"
                  : i < index
                    ? "text-foreground"
                    : "text-muted-foreground")
              }
            >
              {i + 1}. {item.label}
            </li>
          ))}
        </ol>
      </div>

      {step.id === "goal" ? (
        <GoalStep
          projectId={projectId}
          values={values}
          set={set}
          goals={goals}
          landing={landing}
          onLanding={setLanding}
          onReconnect={onReconnect}
        />
      ) : null}
      {step.id === "place" ? (
        <PlaceStep
          projectId={projectId}
          values={values}
          set={set}
          place={place}
          setPlace={setPlace}
          lookup={lookup}
          audience={audience}
          setAudience={setAudience}
          editing={Boolean(campaign)}
          onReconnect={onReconnect}
        />
      ) : null}
      {step.id === "keywords" ? (
        <KeywordsStep projectId={projectId} values={values} set={set} />
      ) : null}
      {step.id === "ad" ? <AdStep values={values} set={set} /> : null}
      {step.id === "budget" ? (
        <BudgetStep account={account} values={values} set={set} />
      ) : null}
      {step.id === "review" ? (
        <ReviewStep
          projectId={projectId}
          account={account}
          addon={addon}
          values={values}
          onDeclaration={(confirmed) =>
            form.setFieldValue("declaration", confirmed)
          }
          audience={audience}
          locationName={locationName}
          languageName={languageName}
        />
      ) : null}

      {shown.length ? (
        <ul role="alert" className="space-y-1 text-sm text-destructive">
          {shown.map((problem) => (
            <li key={problem}>{problem}</li>
          ))}
        </ul>
      ) : null}
      <AdsFailure error={save.error} onReconnect={onReconnect} />
      <div className="flex flex-wrap gap-2">
        {index > 0 ? (
          <Button
            type="button"
            variant="outline"
            onClick={() => {
              setShown([]);
              setIndex(index - 1);
            }}
          >
            Back
          </Button>
        ) : null}
        <Button type="button" variant="ghost" onClick={onCancel}>
          Cancel
        </Button>
        <Button type="submit" disabled={save.isPending}>
          {last ? "Save campaign draft" : "Next"}
        </Button>
      </div>
    </form>
  );
}
