import {
  amountMicros,
  type Account,
  type Addon,
  type Demographics,
} from "./adsApi";
import { AdPreview } from "./AdPreview";
import { describeAudience } from "./AudiencePicker";
import { LandingCheckPanel } from "./LandingCheckPanel";
import { ReviewSummary } from "./ReviewSummary";
import { lines, type WizardValues } from "./wizardRules";

function safeMicros(value: string): number {
  try {
    return amountMicros(value);
  } catch {
    return 0;
  }
}

export function ReviewStep({
  projectId,
  account,
  addon,
  values,
  onDeclaration,
  audience,
  locationName,
  languageName,
}: {
  projectId: string;
  account: Account;
  addon?: Addon;
  values: WizardValues;
  onDeclaration: (confirmed: boolean) => void;
  audience: Demographics;
  locationName: string;
  languageName: string;
}) {
  const only = describeAudience(audience);
  return (
    <div className="space-y-4">
      <ReviewSummary
        account={account}
        addon={addon}
        campaign={{
          name: values.name,
          landingPage: values.landingPage,
          budgetMicros: safeMicros(values.budget),
          maxCpcMicros: safeMicros(values.maxCPC),
          start: values.start,
          end: values.end,
        }}
      />
      <dl className="grid gap-3 text-sm sm:grid-cols-2">
        <div>
          <dt className="text-muted-foreground">Campaign</dt>
          <dd className="font-medium">{values.name}</dd>
        </div>
        <div>
          <dt className="text-muted-foreground">Landing page</dt>
          <dd className="break-all font-medium">{values.landingPage}</dd>
        </div>
        <div>
          <dt className="text-muted-foreground">Location and language</dt>
          <dd className="font-medium">
            {locationName} · {languageName}
          </dd>
        </div>
        <div>
          <dt className="text-muted-foreground">Keywords</dt>
          <dd className="font-medium">{lines(values.keywords).length}</dd>
        </div>
      </dl>
      {only.length ? (
        <p className="text-sm">
          <span className="text-muted-foreground">Shown to only: </span>
          {only.join(" · ")}
        </p>
      ) : null}
      <AdPreview
        headlines={lines(values.headlines)}
        descriptions={lines(values.descriptions)}
        landingPage={values.landingPage}
      />
      <LandingCheckPanel
        projectId={projectId}
        url={values.landingPage.trim()}
      />
      <ul
        className="space-y-1 rounded-lg border border-success/30 bg-success/10 p-4 text-sm"
        aria-label="How this is kept safe"
      >
        <li>The budget is a fixed total. Google can never spend more.</li>
        <li>The campaign starts paused.</li>
        <li>It goes live only when you press Launch.</li>
        <li>Google bills your own Google Ads account directly.</li>
      </ul>
      <label className="flex items-start gap-2 text-sm">
        <input
          type="checkbox"
          className="mt-1"
          checked={values.declaration}
          onChange={(event) => onDeclaration(event.target.checked)}
        />
        This campaign does not contain EU political advertising.
      </label>
      <p className="text-xs text-muted-foreground">
        Saving only keeps a draft here. Nothing reaches Google until you send
        it, and it never goes live until you approve the budget.
      </p>
    </div>
  );
}
