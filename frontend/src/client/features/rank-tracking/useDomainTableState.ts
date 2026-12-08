import { useCallback, useMemo, useState } from "react";
import {
  getDomainRouteState,
  type DomainOverviewRouteState,
} from "@/client/features/domain/domainRouteState";
import type { DomainSortMode } from "@/client/features/domain/types";
import {
  getDefaultSortOrder,
  toSortOrderSearchParam,
  toSortSearchParam,
} from "@/client/features/domain/utils";
import {
  DEFAULT_DOMAIN_KEYWORDS_PAGE_SIZE,
  type DomainSearchParams,
} from "@/types/schemas/domain";
import type { RankTrackingConfig } from "@/types/schemas/rank-tracking";
import { mergeDomainParams } from "./detailTabs";

/**
 * The table state (page, sort, filters) of one Domain Overview table shown
 * inside a tracked domain's page. It lives in memory, not in the URL, because
 * the page's own search params already carry the Rankings filters. The domain
 * is the config's own, in the config's market, over the hostname and its
 * subdomains (the default scope of a bare domain).
 */
export function useDomainTableState(
  config: Pick<RankTrackingConfig, "domain" | "locationCode">,
): {
  routeState: DomainOverviewRouteState;
  setSearchParams: (updates: Partial<DomainSearchParams>) => void;
  onSortClick: (sort: DomainSortMode) => void;
  onPageChange: (page: number) => void;
  onPageSizeChange: (size: number) => void;
} {
  const [params, setParams] = useState<DomainSearchParams>({});
  const routeState = useMemo(
    () =>
      getDomainRouteState({
        ...params,
        domain: config.domain,
        scope: "subdomains",
        loc: config.locationCode,
      }),
    [params, config.domain, config.locationCode],
  );
  const setSearchParams = useCallback(
    (updates: Partial<DomainSearchParams>) =>
      setParams((current) => mergeDomainParams(current, updates)),
    [],
  );
  const { sort, order } = routeState;
  const onSortClick = useCallback(
    (next: DomainSortMode) => {
      const nextOrder =
        next === sort
          ? order === "asc"
            ? "desc"
            : "asc"
          : getDefaultSortOrder(next);
      setSearchParams({
        sort: toSortSearchParam(next),
        order: toSortOrderSearchParam(next, nextOrder),
        page: undefined,
      });
    },
    [order, setSearchParams, sort],
  );
  const onPageChange = useCallback(
    (page: number) =>
      setSearchParams({
        page:
          Math.max(1, Math.floor(page)) === 1 ? undefined : Math.floor(page),
      }),
    [setSearchParams],
  );
  const onPageSizeChange = useCallback(
    (size: number) =>
      setSearchParams({
        size: size === DEFAULT_DOMAIN_KEYWORDS_PAGE_SIZE ? undefined : size,
        page: undefined,
      }),
    [setSearchParams],
  );
  return {
    routeState,
    setSearchParams,
    onSortClick,
    onPageChange,
    onPageSizeChange,
  };
}
