import { useMutation } from "@tanstack/react-query";
import { Button } from "@/client/components/ui/button";
import {
  adsRequest,
  goalList,
  targets,
  type Account,
  type Demographics,
} from "./adsApi";
import { AdPreview } from "./AdPreview";
import { AdsFailure } from "./AdsFailure";
import { AudiencePicker } from "./AudiencePicker";
import { KeywordInsightsPanel } from "./KeywordInsightsPanel";
import { LandingCheckPanel } from "./LandingCheckPanel";
import {
  control,
  hint,
  LineArea,
  TextField,
  type SetValue,
} from "./WizardFields";
import { limits, lines, type WizardValues } from "./wizardRules";

/** Loads the account's conversion goals; one Google Ads request, on the button. */
export function useGoals(projectId: string) {
  return useMutation({
    mutationFn: () => adsRequest(projectId, "/goals", goalList, {}),
    retry: false,
  });
}

/** Finds places and languages; two Google Ads requests, on the button. */
export function useLookup(projectId: string, place: string) {
  return useMutation({
    mutationFn: () =>
      adsRequest(projectId, "/targeting", targets, { location: place }),
    retry: false,
  });
}

type Goals = ReturnType<typeof useGoals>;
type Lookup = ReturnType<typeof useLookup>;

export function GoalStep({
  projectId,
  values,
  set,
  goals,
  landing,
  onLanding,
  onReconnect,
}: {
  projectId: string;
  values: WizardValues;
  set: SetValue;
  goals: Goals;
  landing: string;
  onLanding: (url: string) => void;
  onReconnect: () => void;
}) {
  const loaded = goals.data?.goals ?? [];
  return (
    <div className="space-y-4">
      <div className="grid gap-4 md:grid-cols-2">
        <TextField
          label="Campaign name"
          value={values.name}
          onChange={(value) => set("name", value)}
        />
        <TextField
          label="Page visitors should land on"
          type="url"
          value={values.landingPage}
          onChange={(value) => set("landingPage", value)}
          onBlur={() => onLanding(values.landingPage.trim())}
          help="A page on your own website, starting with https://"
        />
      </div>
      <LandingCheckPanel projectId={projectId} url={landing} />
      <div className="space-y-2">
        <h3 className="text-sm font-semibold">
          What should count as a result?
        </h3>
        <p className={hint}>
          Choose a conversion action you already set up in Google Ads, such as a
          form, a call or a booking. Test it on your site before launching.
          Loading the list uses 1 of your daily Google Ads requests.
        </p>
        <Button
          type="button"
          variant="outline"
          disabled={goals.isPending}
          onClick={() => goals.mutate()}
        >
          {goals.isPending ? "Loading…" : "Load my conversion goals"}
        </Button>
        <AdsFailure error={goals.error} onReconnect={onReconnect} />
        {goals.data && loaded.length === 0 ? (
          <p className="text-sm">
            This account has no conversion action yet. Create one in Google Ads,
            then load the list again.
          </p>
        ) : null}
        {loaded.length || values.conversionAction ? (
          <label className="block text-sm">
            <span>Conversion action</span>
            <select
              className={control}
              value={values.conversionAction}
              onChange={(event) => set("conversionAction", event.target.value)}
            >
              <option value="">Choose a result</option>
              {values.conversionAction &&
              !loaded.some(
                (goal) => goal.resourceName === values.conversionAction,
              ) ? (
                <option value={values.conversionAction}>Current choice</option>
              ) : null}
              {loaded.map((goal) => (
                <option key={goal.resourceName} value={goal.resourceName}>
                  {goal.name}
                </option>
              ))}
            </select>
          </label>
        ) : null}
      </div>
    </div>
  );
}

export function PlaceStep({
  projectId,
  values,
  set,
  place,
  setPlace,
  lookup,
  audience,
  setAudience,
  editing,
  onReconnect,
}: {
  projectId: string;
  values: WizardValues;
  set: SetValue;
  place: string;
  setPlace: (value: string) => void;
  lookup: Lookup;
  audience: Demographics;
  setAudience: (value: Demographics) => void;
  editing: boolean;
  onReconnect: () => void;
}) {
  const found = lookup.data;
  return (
    <div className="space-y-3">
      <label className="block space-y-1 text-sm">
        <span>Where should ads run?</span>
        <input
          className={control}
          value={place}
          placeholder="A city, region or country"
          onChange={(event) => setPlace(event.target.value)}
        />
      </label>
      <p className={hint}>
        Finding places and languages uses 2 of your daily Google Ads requests.
      </p>
      <Button
        variant="outline"
        type="button"
        disabled={place.trim().length < 2 || lookup.isPending}
        onClick={() => lookup.mutate()}
      >
        {lookup.isPending ? "Searching…" : "Find locations"}
      </Button>
      <AdsFailure error={lookup.error} onReconnect={onReconnect} />
      {found && found.locations.length === 0 ? (
        <p className="text-sm">
          No matching place. Try a larger city or the country name.
        </p>
      ) : null}
      {editing && !found ? (
        <p className="text-sm text-muted-foreground">
          Your saved location and language stay as they are unless you search
          again.
        </p>
      ) : null}
      {found ? (
        <div className="grid gap-4 md:grid-cols-2">
          <label className="block space-y-1 text-sm">
            <span>Location</span>
            <select
              className={control}
              value={values.locationId}
              onChange={(event) => set("locationId", event.target.value)}
            >
              <option value="">Select a location</option>
              {found.locations.map((item) => (
                <option key={item.id} value={item.id}>
                  {item.name}
                </option>
              ))}
            </select>
          </label>
          <label className="block space-y-1 text-sm">
            <span>Language of your customers</span>
            <select
              className={control}
              value={values.languageId}
              onChange={(event) => set("languageId", event.target.value)}
            >
              <option value="">Select a language</option>
              {found.languages.map((item) => (
                <option key={item.id} value={item.id}>
                  {item.name}
                </option>
              ))}
            </select>
          </label>
        </div>
      ) : null}
      <AudiencePicker
        projectId={projectId}
        value={audience}
        onChange={setAudience}
        onPlace={setPlace}
      />
    </div>
  );
}

export function KeywordsStep({
  projectId,
  values,
  set,
}: {
  projectId: string;
  values: WizardValues;
  set: SetValue;
}) {
  return (
    <div className="space-y-4">
      <LineArea
        label="Keywords"
        help={`One per line, up to ${limits.keywords}. Your ad shows when someone searches exactly this.`}
        value={values.keywords}
        onChange={(value) => set("keywords", value)}
        rows={6}
      />
      <KeywordInsightsPanel
        projectId={projectId}
        keywords={values.keywords}
        onAdd={(word) =>
          set("keywords", [...lines(values.keywords), word].join("\n"))
        }
        onRemove={(word) =>
          set(
            "keywords",
            lines(values.keywords)
              .filter((line) => line.toLowerCase() !== word.toLowerCase())
              .join("\n"),
          )
        }
      />
    </div>
  );
}

export function AdStep({
  values,
  set,
}: {
  values: WizardValues;
  set: SetValue;
}) {
  return (
    <div className="grid gap-5 lg:grid-cols-2">
      <div className="space-y-4">
        <LineArea
          label="Headlines"
          help={`${limits.headlines[0]} to ${limits.headlines[1]}, one per line, up to ${limits.headline} characters each.`}
          value={values.headlines}
          onChange={(value) => set("headlines", value)}
          rows={4}
          max={limits.headline}
        />
        <LineArea
          label="Descriptions"
          help={`${limits.descriptions[0]} to ${limits.descriptions[1]}, one per line, up to ${limits.description} characters each.`}
          value={values.descriptions}
          onChange={(value) => set("descriptions", value)}
          rows={4}
          max={limits.description}
        />
      </div>
      <div className="space-y-2">
        <h3 className="text-sm font-semibold">Preview</h3>
        <AdPreview
          headlines={lines(values.headlines)}
          descriptions={lines(values.descriptions)}
          landingPage={values.landingPage}
        />
        <p className={hint}>
          Google mixes your headlines and descriptions, so the real ad varies.
        </p>
      </div>
    </div>
  );
}

export function BudgetStep({
  account,
  values,
  set,
}: {
  account: Account;
  values: WizardValues;
  set: SetValue;
}) {
  return (
    <div className="grid gap-4 md:grid-cols-2">
      <TextField
        label={`Total budget (${account.currencyCode})`}
        value={values.budget}
        onChange={(value) => set("budget", value)}
        help="The most Google can spend on this campaign in total."
      />
      <TextField
        label={`Most you pay for a click (${account.currencyCode})`}
        value={values.maxCPC}
        onChange={(value) => set("maxCPC", value)}
        help="Cannot be more than the total budget."
      />
      <TextField
        label={`Start (${account.timeZone})`}
        type="datetime-local"
        value={values.start}
        onChange={(value) => set("start", value)}
      />
      <TextField
        label={`End (${account.timeZone})`}
        type="datetime-local"
        value={values.end}
        onChange={(value) => set("end", value)}
        help={`Run it for ${limits.scheduleDays[0]} to ${limits.scheduleDays[1]} days.`}
      />
    </div>
  );
}
