import { useMutation } from "@tanstack/react-query";
import { Button } from "@/client/components/ui/button";
import {
  adsRequest,
  audienceSuggestions,
  type AudienceChoice,
  type Demographics,
} from "./adsApi";
import { AdsFailure } from "./AdsFailure";

type Kind = keyof Demographics;

/** Google's own value names with the words a customer uses. */
const groups: {
  kind: Kind;
  title: string;
  options: [string, string][];
  note?: string;
}[] = [
  {
    kind: "ageRanges",
    title: "Age",
    options: [
      ["AGE_RANGE_18_24", "18 to 24"],
      ["AGE_RANGE_25_34", "25 to 34"],
      ["AGE_RANGE_35_44", "35 to 44"],
      ["AGE_RANGE_45_54", "45 to 54"],
      ["AGE_RANGE_55_64", "55 to 64"],
      ["AGE_RANGE_65_UP", "65 and over"],
    ],
  },
  {
    kind: "genders",
    title: "Gender",
    options: [
      ["FEMALE", "Women"],
      ["MALE", "Men"],
    ],
  },
  {
    kind: "incomes",
    title: "Household income",
    options: [
      ["INCOME_RANGE_90_UP", "Top 10%"],
      ["INCOME_RANGE_80_90", "Next 10%"],
      ["INCOME_RANGE_70_80", "21 to 30%"],
      ["INCOME_RANGE_60_70", "31 to 40%"],
      ["INCOME_RANGE_50_60", "41 to 50%"],
      ["INCOME_RANGE_0_50", "Lower 50%"],
    ],
    note: "Google shows income only in some countries.",
  },
  {
    kind: "parental",
    title: "Parents",
    options: [
      ["PARENT", "Parents"],
      ["NOT_A_PARENT", "Not parents"],
    ],
  },
];

/** The people the ads are limited to, in words; empty when it is everyone. */
export function describeAudience(value: Demographics): string[] {
  const labels = new Map(groups.flatMap((g) => g.options));
  return groups.flatMap((g) => {
    const chosen = value[g.kind] ?? [];
    if (chosen.length === 0 || chosen.length === g.options.length) return [];
    return [`${g.title}: ${chosen.map((v) => labels.get(v) ?? v).join(", ")}`];
  });
}

function Suggested({
  title,
  rows,
  onUse,
}: {
  title: string;
  rows: AudienceChoice[];
  onUse: (values: string[]) => void;
}) {
  const picked = rows.filter((row) => row.suggested);
  if (rows.length === 0) return null;
  return (
    <div className="space-y-1 text-sm">
      <p className="font-medium">{title}</p>
      <ul className="text-xs text-muted-foreground">
        {rows.map((row) => (
          <li key={row.value}>
            {row.label}: {row.keyEvents} goal completions from {row.users}{" "}
            visitors
          </li>
        ))}
      </ul>
      {picked.length ? (
        <Button
          type="button"
          size="sm"
          variant="outline"
          onClick={() => onUse(picked.map((row) => row.value))}
        >
          Use {picked.map((row) => row.label).join(", ")}
        </Button>
      ) : null}
    </div>
  );
}

const countryName = (code: string) =>
  new Intl.DisplayNames(undefined, { type: "region" }).of(code) ?? code;

/**
 * Who should see the ads. Left alone it means everyone. The suggestion button
 * reads the project's own visitors (Uplumo Analytics and Google Analytics),
 * costs no Google Ads requests and shows only what that data supports.
 */
export function AudiencePicker({
  projectId,
  value,
  onChange,
  onPlace,
}: {
  projectId: string;
  value: Demographics;
  onChange: (value: Demographics) => void;
  onPlace: (name: string) => void;
}) {
  const suggest = useMutation({
    mutationFn: () =>
      adsRequest(projectId, "/audience/suggestions", audienceSuggestions, {}),
    retry: false,
  });
  const data = suggest.data;
  const has = data
    ? data.countries.length + data.ages.length + data.genders.length > 0
    : false;
  return (
    <fieldset className="space-y-3 rounded-lg border p-4">
      <legend className="px-1 text-sm font-semibold">Who should see it?</legend>
      <p className="text-xs text-muted-foreground">
        Leave everything unticked to show your ads to everyone. Ticking some
        values keeps the ads away from the others, including people Google
        cannot place.
      </p>
      <div className="grid gap-4 md:grid-cols-2">
        {groups.map((group) => (
          <div key={group.kind} className="space-y-1">
            <p className="text-sm font-medium">{group.title}</p>
            <div className="flex flex-wrap gap-x-4 gap-y-1">
              {group.options.map(([id, label]) => {
                const chosen = value[group.kind] ?? [];
                return (
                  <label key={id} className="flex items-center gap-1.5 text-sm">
                    <input
                      type="checkbox"
                      checked={chosen.includes(id)}
                      onChange={(event) =>
                        onChange({
                          ...value,
                          [group.kind]: event.target.checked
                            ? [...chosen, id]
                            : chosen.filter((item) => item !== id),
                        })
                      }
                    />
                    {label}
                  </label>
                );
              })}
            </div>
            {group.note ? (
              <p className="text-xs text-muted-foreground">{group.note}</p>
            ) : null}
          </div>
        ))}
      </div>
      <Button
        type="button"
        variant="outline"
        disabled={suggest.isPending}
        onClick={() => suggest.mutate()}
      >
        {suggest.isPending ? "Looking…" : "Suggest from my visitors"}
      </Button>
      <AdsFailure error={suggest.error} />
      {data && !has ? (
        <p className="text-xs text-muted-foreground">
          Not enough visitor data yet to suggest anything.
        </p>
      ) : null}
      {data?.countries.length ? (
        <div className="space-y-1 text-sm">
          <p className="font-medium">Where your visitors come from</p>
          <ul className="flex flex-wrap gap-2">
            {data.countries.map((country) => (
              <li key={country.code}>
                <button
                  type="button"
                  className="rounded-full border px-3 py-1 hover:bg-muted"
                  onClick={() => onPlace(countryName(country.code))}
                >
                  {countryName(country.code)} ·{" "}
                  {Math.round(country.share * 100)}%
                </button>
              </li>
            ))}
          </ul>
        </div>
      ) : null}
      {data ? (
        <>
          <Suggested
            title="Ages that complete your goals"
            rows={data.ages}
            onUse={(ageRanges) => onChange({ ...value, ageRanges })}
          />
          <Suggested
            title="Who completes your goals"
            rows={data.genders}
            onUse={(genders) => onChange({ ...value, genders })}
          />
        </>
      ) : null}
    </fieldset>
  );
}
