import {
  GSC_DEVICES,
  GSC_SEARCH_TYPES,
  type SearchPerformanceDevice,
  type SearchPerformanceSearch,
  type GscSearchType,
} from "@/types/schemas/search-performance";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/client/components/ui/select";
import { DateRangeDialog } from "@/client/components/DateRangeDialog";
import { latestSearchConsoleDay } from "@/client/lib/searchConsoleDates";
import {
  searchCompareOptions,
  searchFromValue,
  searchPresets,
  valueFromSearch,
  validateSearchRange,
} from "@/client/features/search-performance/searchDateRange";
import { countryName } from "@/client/lib/countryNames";
import {
  SEARCH_TYPE_LABELS,
  searchTypeHasDevices,
} from "@/client/features/search-performance/searchTypeRules";

const DEVICE_LABELS: Record<SearchPerformanceDevice, string> = {
  DESKTOP: "Desktop",
  MOBILE: "Mobile",
  TABLET: "Tablet",
};
const DEVICE_OPTIONS = GSC_DEVICES.map((value) => ({
  value,
  label: DEVICE_LABELS[value],
}));
const SEARCH_TYPE_OPTIONS = GSC_SEARCH_TYPES.map((value) => ({
  value,
  label: SEARCH_TYPE_LABELS[value],
}));

// Sentinel for "no filter" in the selects; never written to the URL.
const ALL = "ALL";
const DEVICE_ITEMS = [{ value: ALL, label: "All devices" }, ...DEVICE_OPTIONS];

function isDevice(value: string): value is SearchPerformanceDevice {
  return GSC_DEVICES.some((option) => option === value);
}
function isSearchType(value: string): value is GscSearchType {
  return GSC_SEARCH_TYPES.some((option) => option === value);
}

/** The period and what it is compared with, in one dialog. The page reads
 *  again only after Apply. */
function SearchPerformanceDateRange({
  search,
  onSearchChange,
}: {
  search: SearchPerformanceSearch;
  onSearchChange: (update: Partial<SearchPerformanceSearch>) => void;
}) {
  const now = new Date();
  return (
    <DateRangeDialog
      value={valueFromSearch(search, now)}
      presets={searchPresets(now)}
      compareOptions={(period) => searchCompareOptions(period, now)}
      periodBounds={{ max: latestSearchConsoleDay(now) }}
      validate={(value) => validateSearchRange(value, now)}
      onApply={(value) => onSearchChange(searchFromValue(value))}
    />
  );
}

/** Search type, device, country, and calendar date filters. */
export function SearchPerformanceSelects({
  search,
  countries,
  onSearchChange,
}: {
  search: SearchPerformanceSearch;
  countries: { key: string }[];
  onSearchChange: (update: Partial<SearchPerformanceSearch>) => void;
}) {
  const device = search.device ?? ALL;
  const searchType = search.searchType ?? "web";
  const country = search.country ?? ALL;
  const countryItems = [
    { value: ALL, label: "All countries" },
    ...(country !== ALL && !countries.some((row) => row.key === country)
      ? [{ value: country, label: countryName(country) }]
      : []),
    ...countries.map((row) => ({
      value: row.key,
      label: countryName(row.key),
    })),
  ];
  return (
    <div className="flex flex-1 flex-wrap items-end gap-2">
      <Select
        items={SEARCH_TYPE_OPTIONS}
        value={searchType}
        onValueChange={(value) => {
          if (value != null && isSearchType(value)) {
            onSearchChange({
              page: undefined,
              searchType: value,
              ...(searchTypeHasDevices(value) ? {} : { device: undefined }),
            });
          }
        }}
      >
        <SelectTrigger size="sm" className="w-36" aria-label="Search type">
          <SelectValue />
        </SelectTrigger>
        <SelectContent>
          {SEARCH_TYPE_OPTIONS.map((option) => (
            <SelectItem key={option.value} value={option.value}>
              {option.label}
            </SelectItem>
          ))}
        </SelectContent>
      </Select>
      {searchTypeHasDevices(searchType) ? (
        <Select
          items={DEVICE_ITEMS}
          value={device}
          onValueChange={(value) => {
            if (value == null) return;
            onSearchChange({
              page: undefined,
              device: isDevice(value) ? value : undefined,
            });
          }}
        >
          <SelectTrigger size="sm" className="w-36" aria-label="Device filter">
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            {DEVICE_ITEMS.map((option) => (
              <SelectItem key={option.value} value={option.value}>
                {option.label}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>
      ) : null}
      <Select
        items={countryItems}
        value={country}
        onValueChange={(value) => {
          if (value == null) return;
          onSearchChange({
            page: undefined,
            country: value === ALL ? undefined : value,
          });
        }}
      >
        <SelectTrigger size="sm" className="w-36" aria-label="Country filter">
          <SelectValue />
        </SelectTrigger>
        <SelectContent>
          {countryItems.map((option) => (
            <SelectItem key={option.value} value={option.value}>
              {option.label}
            </SelectItem>
          ))}
        </SelectContent>
      </Select>
      <SearchPerformanceDateRange
        search={search}
        onSearchChange={onSearchChange}
      />
    </div>
  );
}
