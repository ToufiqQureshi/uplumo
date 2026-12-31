package gsc

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"slices"
	"sort"
	"strings"
	"time"

	"golang.org/x/sync/singleflight"

	"github.com/toufiqqureshi/uplumo/backend/internal/google"
)

const (
	defaultSearchRowLimit = 250
	maxSearchRowLimit     = 1000
	maxReportRowLimit     = 25_000
	strikingDistanceLimit = 1000
	dailyRowLimit         = 1000
	countryRowLimit       = 25
	deviceRowLimit        = 10
	exportRowLimit        = maxReportRowLimit
)

type dateRange string

const (
	last7Days    dateRange = "last_7_days"
	last28Days   dateRange = "last_28_days"
	last3Months  dateRange = "last_3_months"
	last6Months  dateRange = "last_6_months"
	last12Months dateRange = "last_12_months"
	last16Months dateRange = "last_16_months"
)

// PerformanceInput describes the public search-performance filters and range.
type PerformanceInput struct {
	DateRange  dateRange `json:"dateRange,omitempty"`
	SearchType string    `json:"searchType,omitempty"`
	StartDate  string    `json:"startDate,omitempty"`
	EndDate    string    `json:"endDate,omitempty"`
	// CompareStartDate and CompareEndDate, when both are set, replace the
	// default comparison window (the same number of days just before).
	CompareStartDate string      `json:"compareStartDate,omitempty"`
	CompareEndDate   string      `json:"compareEndDate,omitempty"`
	Device           string      `json:"device,omitempty"`
	Country          string      `json:"country,omitempty"`
	PageFilter       *TextFilter `json:"pageFilter,omitempty"`
	QueryFilter      *TextFilter `json:"queryFilter,omitempty"`
	// Brand keeps only BRANDED or NON_BRANDED searches, as Google
	// classifies them. Google refuses it together with a keyword filter.
	Brand string `json:"brand,omitempty"`
	// Internal filters for workflows that include and exclude on the same dimension.
	opportunityFilters []DimensionFilter
}

// TextFilter restricts query or page dimension rows.
type TextFilter struct {
	Operator   string `json:"operator"`
	Expression string `json:"expression"`
}

// TableInput selects one page of the query or page table.
type TableInput struct {
	PerformanceInput
	Dimension string          `json:"dimension"`
	Page      OptionalPageInt `json:"page,omitempty"`
	PageSize  OptionalPageInt `json:"pageSize,omitempty"`
}

// OptionalPageInt preserves omitted versus explicit numeric paging fields.
type OptionalPageInt struct {
	Value   int
	Present bool
}

// UnmarshalJSON rejects null and non-integer values while preserving omission.
func (v *OptionalPageInt) UnmarshalJSON(data []byte) error {
	if strings.TrimSpace(string(data)) == "null" {
		return errors.New("page values cannot be null")
	}
	if err := json.Unmarshal(data, &v.Value); err != nil {
		return err
	}
	v.Present = true
	return nil
}

// ExportInput selects the complete capped query or page table.
type ExportInput struct {
	PerformanceInput
	Dimension string `json:"dimension"`
}

// MCPPerformanceInput preserves the public MCP Search Console query contract.
type MCPPerformanceInput struct {
	Dimensions     []string          `json:"dimensions"`
	DateRange      string            `json:"dateRange"`
	StartDate      string            `json:"startDate"`
	EndDate        string            `json:"endDate"`
	Filters        []DimensionFilter `json:"filters"`
	RowLimit       *int              `json:"rowLimit"`
	StartRow       *int              `json:"startRow"`
	MinPosition    *float64          `json:"minPosition"`
	MaxPosition    *float64          `json:"maxPosition"`
	MinImpressions *int              `json:"minImpressions"`
	Type           string            `json:"type"`
	DataState      string            `json:"dataState"`
}

// SearchClient is the read-only part of the Search Console client.
type SearchClient interface {
	QuerySearchAnalytics(context.Context, string, SearchRequest) ([]SearchRow, error)
}

// Service owns the Search Performance report rules.
type Service struct {
	Connections ConnectionReader
	NewClient   func(userID, accountID string) SearchClient
	Now         func() time.Time
	// Rules overrides the free analysis cut-offs; nil uses DefaultInsightRules.
	Rules *InsightRules

	// Indexing tab. Cache holds the hourly indexing answer, the 24 hour
	// inspection results and the day's counters; without it inspection is off.
	Cache Cache
	// SitemapHTTP fetches the customer's own sitemap files, so it must refuse
	// private addresses (audit.Guard's client) and not follow redirects.
	SitemapHTTP *http.Client
	// Scopes reads the OAuth scope a grant was saved with; nil skips the check
	// and lets Google answer.
	Scopes ScopeReader

	indexingFlights singleflight.Group
	inspectFlights  singleflight.Group
}

type dateWindow struct {
	StartDate string
	EndDate   string
}

func resolveDateRange(input PerformanceInput, today time.Time) (dateWindow, error) {
	today = today.UTC()
	floor := subtractUTCMonths(today, 16).Format("2006-01-02")
	if input.StartDate != "" || input.EndDate != "" {
		if input.StartDate == "" || input.EndDate == "" {
			return dateWindow{}, validationError("Provide both startDate and endDate, or neither.")
		}
		start, ok1 := parseDate(input.StartDate)
		end, ok2 := parseDate(input.EndDate)
		if !ok1 || !ok2 || start.After(end) {
			return dateWindow{}, validationError("Dates must be valid YYYY-MM-DD values with startDate on or before endDate.")
		}
		latest := today.AddDate(0, 0, -3).Format("2006-01-02")
		if input.EndDate > latest || input.EndDate < floor {
			return dateWindow{}, validationError("endDate must be within Search Console's available 16-month history and data delay.")
		}
		startDate := input.StartDate
		if startDate < floor {
			startDate = floor
		}
		return dateWindow{StartDate: startDate, EndDate: input.EndDate}, nil
	}
	end := today.AddDate(0, 0, -3)
	rangeValue := input.DateRange
	if rangeValue == "" {
		rangeValue = last28Days
	}
	var start time.Time
	switch rangeValue {
	case last7Days:
		start = end.AddDate(0, 0, -6)
	case last28Days:
		start = end.AddDate(0, 0, -27)
	case last3Months:
		start = subtractUTCMonths(end, 3).AddDate(0, 0, 1)
	case last6Months:
		start = subtractUTCMonths(end, 6).AddDate(0, 0, 1)
	case last12Months:
		start = subtractUTCMonths(end, 12).AddDate(0, 0, 1)
	case last16Months:
		start = subtractUTCMonths(end, 16).AddDate(0, 0, 1)
	default:
		return dateWindow{}, validationError("dateRange must be one of the supported Search Console ranges.")
	}
	if start.Format("2006-01-02") < floor {
		start, _ = parseDate(floor)
	}
	return dateWindow{StartDate: start.Format("2006-01-02"), EndDate: end.Format("2006-01-02")}, nil
}

func parseDate(value string) (time.Time, bool) {
	d, err := time.Parse("2006-01-02", value)
	return d, err == nil && d.Format("2006-01-02") == value
}
func subtractUTCMonths(day time.Time, months int) time.Time {
	year, month, date := day.Date()
	target := time.Date(year, month-time.Month(months), 1, 0, 0, 0, 0, time.UTC)
	last := time.Date(target.Year(), target.Month()+1, 0, 0, 0, 0, 0, time.UTC).Day()
	if date > last {
		date = last
	}
	return time.Date(target.Year(), target.Month(), date, 0, 0, 0, 0, time.UTC)
}

// BuildSearchAnalyticsRequest resolves dates and builds a provider-valid read request.
func BuildSearchAnalyticsRequest(input PerformanceInput, dimensions []string, rowLimit, startRow int, today time.Time) (SearchRequest, error) {
	rangeDates, err := resolveDateRange(input, today)
	if err != nil {
		return SearchRequest{}, err
	}
	if rowLimit < 1 {
		rowLimit = 1
	}
	if rowLimit > maxReportRowLimit {
		rowLimit = maxReportRowLimit
	}
	if startRow < 0 || startRow > 1_000_000 {
		return SearchRequest{}, validationError("startRow must be between 0 and 1000000.")
	}
	if len(dimensions) == 0 {
		dimensions = []string{"query"}
	}
	searchType := input.SearchType
	if searchType == "" {
		searchType = "web"
	}
	request := SearchRequest{StartDate: rangeDates.StartDate, EndDate: rangeDates.EndDate, Dimensions: dimensions, RowLimit: rowLimit, Type: searchType, DataState: "all"}
	if startRow > 0 {
		request.StartRow = startRow
	}
	filters := []DimensionFilter{}
	if input.Device != "" {
		filters = append(filters, DimensionFilter{Dimension: "device", Operator: "equals", Expression: input.Device})
	}
	if input.PageFilter != nil {
		filters = append(filters, DimensionFilter{Dimension: "page", Operator: input.PageFilter.Operator, Expression: input.PageFilter.Expression})
	}
	if input.QueryFilter != nil {
		filters = append(filters, DimensionFilter{Dimension: "query", Operator: input.QueryFilter.Operator, Expression: input.QueryFilter.Expression})
	}
	if input.Country != "" {
		filters = append(filters, DimensionFilter{Dimension: "country", Operator: "equals", Expression: input.Country})
	}
	if input.Brand != "" {
		filters = append(filters, DimensionFilter{Dimension: BrandedClassification, Operator: "equals", Expression: input.Brand})
	}
	filters = append(filters, input.opportunityFilters...)
	if len(filters) > 0 {
		request.DimensionFilterGroups = []FilterGroup{{GroupType: "and", Filters: filters}}
	}
	return request, nil
}

func (s *Service) client(ctx context.Context, organizationID, projectID string) (Connection, SearchClient, error) {
	if s == nil || s.Connections == nil || s.NewClient == nil {
		return Connection{}, nil, errors.New("search console reporting is not configured")
	}
	connection, err := s.Connections.GetByProjectID(ctx, organizationID, projectID)
	if err != nil {
		return Connection{}, nil, err
	}
	accountID := ""
	if connection.GSCAccountID != nil {
		accountID = *connection.GSCAccountID
	}
	return connection, s.NewClient(connection.ConnectedByUserID, accountID), nil
}

// GetPerformance returns totals, comparisons, striking-distance rows and
// country options: up to 8 free Search Console reads (white-label reports).
func (s *Service) GetPerformance(ctx context.Context, organizationID, projectID string, input PerformanceInput) (map[string]any, error) {
	return s.performance(ctx, organizationID, projectID, input, false)
}

// GetPerformanceWithDevices is GetPerformance plus clicks by device, one
// more free read, for the Google Search page only.
func (s *Service) GetPerformanceWithDevices(ctx context.Context, organizationID, projectID string, input PerformanceInput) (map[string]any, error) {
	return s.performance(ctx, organizationID, projectID, input, true)
}

func (s *Service) performance(ctx context.Context, organizationID, projectID string, input PerformanceInput, withDevices bool) (map[string]any, error) {
	connection, client, err := s.client(ctx, organizationID, projectID)
	if err != nil {
		if errors.Is(err, ErrConnectionNotFound) {
			return map[string]any{"connected": false}, nil
		}
		return nil, err
	}
	now := s.now()
	window, err := resolveDateRange(input, now)
	if err != nil {
		return nil, err
	}
	previous, err := comparisonWindow(input, window, now)
	if err != nil {
		return nil, err
	}
	comparisonAvailable := previous.StartDate >= subtractUTCMonths(now, 16).Format("2006-01-02")
	currentInput := input
	currentInput.StartDate = window.StartDate
	currentInput.EndDate = window.EndDate
	currentInput.DateRange = ""
	nonCountry := withoutCountry(currentInput)
	filtersRequest, err := BuildSearchAnalyticsRequest(currentInput, []string{"date"}, dailyRowLimit, 0, now)
	if err != nil {
		return nil, err
	}
	// Discover and Google News have no query data: those reads are never sent.
	hasQueries := SearchTypeHasQueries(input.SearchType)
	countryRequest, err := BuildSearchAnalyticsRequest(nonCountry, []string{"country"}, countryRowLimit, 0, now)
	if err != nil {
		return nil, err
	}

	requests := []SearchRequest{filtersRequest}
	if comparisonAvailable {
		previousInput := currentInput
		previousInput.StartDate = previous.StartDate
		previousInput.EndDate = previous.EndDate
		previousInput.DateRange = ""
		previousRequest, buildErr := BuildSearchAnalyticsRequest(previousInput, []string{"date"}, dailyRowLimit, 0, now)
		if buildErr != nil {
			return nil, buildErr
		}
		requests = append(requests, previousRequest)
		currentPages, buildErr := BuildSearchAnalyticsRequest(currentInput, []string{"page"}, pageRowLimit, 0, now)
		if buildErr != nil {
			return nil, buildErr
		}
		previousPages, buildErr := BuildSearchAnalyticsRequest(previousInput, []string{"page"}, pageRowLimit, 0, now)
		if buildErr != nil {
			return nil, buildErr
		}
		requests = append(requests, currentPages, previousPages)
		if hasQueries {
			currentQueries, buildErr := BuildSearchAnalyticsRequest(currentInput, []string{"query"}, pageRowLimit, 0, now)
			if buildErr != nil {
				return nil, buildErr
			}
			previousQueries, buildErr := BuildSearchAnalyticsRequest(previousInput, []string{"query"}, pageRowLimit, 0, now)
			if buildErr != nil {
				return nil, buildErr
			}
			requests = append(requests, currentQueries, previousQueries)
		}
	}
	queryPagesIndex := -1
	if hasQueries {
		queryPages, buildErr := BuildSearchAnalyticsRequest(currentInput, []string{"query", "page"}, strikingDistanceLimit, 0, now)
		if buildErr != nil {
			return nil, buildErr
		}
		queryPagesIndex = len(requests)
		requests = append(requests, queryPages)
	}
	countryIndex := len(requests)
	requests = append(requests, countryRequest)
	deviceIndex := -1
	// Discover has no device dimension: Google fails the read.
	if withDevices && SearchTypeHasDevices(input.SearchType) {
		// The device read drops the device filter so every device is listed.
		deviceRequest, buildErr := BuildSearchAnalyticsRequest(withoutDevice(currentInput), []string{"device"}, deviceRowLimit, 0, now)
		if buildErr != nil {
			return nil, buildErr
		}
		deviceIndex = len(requests)
		requests = append(requests, deviceRequest)
	}
	rowsByRequest, err := s.fetchSearchAnalyticsRows(ctx, client, connection.SiteURL, requests...)
	if err != nil {
		mapped := mapProviderError(err)
		if expectedGrantFailure(mapped) {
			return map[string]any{"connected": false}, nil
		}
		return nil, mapped
	}
	currentRows := rowsByRequest[0]
	previousRows := []SearchRow(nil)
	pageChanges, queryLosses, queryGains := []PageChange{}, []QueryChange{}, []QueryChange{}
	if comparisonAvailable {
		previousRows = rowsByRequest[1]
		sitePrevClicks := sumSearchTotals(previousRows).Clicks
		pageChanges = buildPageChanges(rowsByRequest[2], rowsByRequest[3], sitePrevClicks, pageChangeLimit)
		if hasQueries {
			queryLosses, queryGains = buildQueryChanges(rowsByRequest[4], rowsByRequest[5], sitePrevClicks)
		}
	} else {
		previous = dateWindow{}
	}
	var queryRows []SearchRow
	if queryPagesIndex >= 0 {
		queryRows = rowsByRequest[queryPagesIndex]
	}
	countryRows := rowsByRequest[countryIndex]
	report := map[string]any{"connected": true, "range": map[string]any{"startDate": window.StartDate, "endDate": window.EndDate, "prevStartDate": previous.StartDate, "prevEndDate": previous.EndDate, "comparisonAvailable": comparisonAvailable}, "totals": sumSearchTotals(currentRows), "prevTotals": sumSearchTotals(previousRows), "daily": toDailyRows(currentRows), "prevDaily": toDailyRows(previousRows), "strikingDistance": buildStrikingDistanceRows(queryRows, strikingDistanceLimit), "strikingRange": map[string]float64{"min": StrikingMinPosition, "max": StrikingMaxPosition}, "countries": toDimensionRows(countryRows), "pageChanges": pageChanges, "queryLosses": queryLosses, "queryGains": queryGains}
	if deviceIndex >= 0 {
		report["devices"] = toDimensionRows(rowsByRequest[deviceIndex])
	} else if withDevices {
		report["devices"] = []DimensionRow{}
	}
	return report, nil
}

func toDailyRows(rows []SearchRow) []map[string]any {
	daily := make([]map[string]any, 0, len(rows))
	for _, row := range rows {
		if len(row.Keys) != 1 {
			continue
		}
		daily = append(daily, map[string]any{"date": row.Keys[0], "clicks": row.Clicks, "impressions": row.Impressions})
	}
	return daily
}

// GetMCPPerformance runs one bounded Search Analytics query for the MCP tool.
func (s *Service) GetMCPPerformance(ctx context.Context, organizationID, projectID string, input MCPPerformanceInput) (map[string]any, error) {
	if len(input.Dimensions) == 0 {
		input.Dimensions = []string{"query"}
	}
	if len(input.Dimensions) > 4 {
		return nil, validationError("dimensions must contain between 1 and 4 values.")
	}
	for _, dimension := range input.Dimensions {
		if !validDimension(dimension) {
			return nil, validationError("dimensions contains an unsupported value.")
		}
	}
	for _, dimension := range input.Dimensions {
		if dimension == "searchAppearance" && len(input.Dimensions) != 1 {
			return nil, validationError("searchAppearance must be the only dimension when used.")
		}
	}
	if len(input.Filters) > 5 {
		return nil, validationError("filters must contain at most 5 values.")
	}
	filters := append([]DimensionFilter(nil), input.Filters...)
	for i := range filters {
		if filters[i].Operator == "" {
			filters[i].Operator = "equals"
		}
	}
	for _, filter := range filters {
		if !validFilter(filter) {
			return nil, validationError("filters contain an unsupported dimension, operator, or expression.")
		}
	}
	if (input.StartDate == "") != (input.EndDate == "") {
		return nil, validationError("Provide both startDate and endDate, or neither (use dateRange instead).")
	}
	dateInput := PerformanceInput{StartDate: input.StartDate, EndDate: input.EndDate, DateRange: dateRange(input.DateRange)}
	window, err := resolveDateRange(dateInput, s.now())
	if err != nil {
		return nil, err
	}
	rowLimit := defaultSearchRowLimit
	if input.RowLimit != nil {
		rowLimit = *input.RowLimit
	}
	if rowLimit < 1 || rowLimit > maxSearchRowLimit {
		return nil, validationError("rowLimit must be an integer from 1 to 1000.")
	}
	startRow := 0
	if input.StartRow != nil {
		startRow = *input.StartRow
	}
	if startRow < 0 || startRow > 1_000_000 {
		return nil, validationError("startRow must be a non-negative integer.")
	}
	if input.MinPosition != nil && *input.MinPosition < 1 || input.MaxPosition != nil && *input.MaxPosition < 1 || input.MinImpressions != nil && *input.MinImpressions < 0 {
		return nil, validationError("Metric filters must use positions of at least 1 and non-negative impressions.")
	}
	typeValue := input.Type
	if typeValue == "" {
		typeValue = "web"
	}
	dataState := input.DataState
	if dataState == "" {
		dataState = "all"
	}
	request := SearchRequest{StartDate: window.StartDate, EndDate: window.EndDate, Dimensions: input.Dimensions, RowLimit: rowLimit, StartRow: startRow, Type: typeValue, DataState: dataState}
	if len(filters) > 0 {
		request.DimensionFilterGroups = []FilterGroup{{GroupType: "and", Filters: filters}}
	}
	if err := ValidateSearchRequest(request); err != nil {
		return nil, validationError("Search Console request is not valid.")
	}
	connection, client, err := s.client(ctx, organizationID, projectID)
	if err != nil {
		if errors.Is(err, ErrConnectionNotFound) {
			return map[string]any{"connected": false}, nil
		}
		return nil, err
	}
	fetchLimit := rowLimit
	metricFilter := input.MinPosition != nil || input.MaxPosition != nil || input.MinImpressions != nil
	if metricFilter {
		fetchLimit = maxSearchRowLimit
	}
	request.RowLimit = fetchLimit
	fetched, err := client.QuerySearchAnalytics(ctx, connection.SiteURL, request)
	if err != nil {
		return nil, mapProviderError(err)
	}
	kept := make([]SearchRow, 0, len(fetched))
	keptIndices := make([]int, 0, len(fetched))
	for index, row := range fetched {
		if input.MinImpressions != nil && row.Impressions < float64(*input.MinImpressions) {
			continue
		}
		if input.MinPosition != nil && (typeValue == "discover" || typeValue == "googleNews" || row.Position < *input.MinPosition) {
			continue
		}
		if input.MaxPosition != nil && (typeValue == "discover" || typeValue == "googleNews" || row.Position > *input.MaxPosition) {
			continue
		}
		kept = append(kept, row)
		keptIndices = append(keptIndices, index)
	}
	rows := kept
	if len(rows) > rowLimit {
		rows = rows[:rowLimit]
	}
	serialized := make([]map[string]any, 0, len(rows))
	for _, row := range rows {
		item := map[string]any{"keys": row.Keys, "clicks": row.Clicks, "impressions": row.Impressions, "ctr": mathRound(row.CTR, 4)}
		if typeValue != "discover" && typeValue != "googleNews" {
			item["position"] = mathRound(row.Position, 1)
		}
		serialized = append(serialized, item)
	}
	truncated := len(kept) > len(rows)
	hasMore := truncated || len(fetched) >= fetchLimit
	nextStartRow := startRow + len(fetched)
	if truncated {
		nextStartRow = startRow + keptIndices[len(rows)-1] + 1
	}
	result := map[string]any{"connected": true, "siteUrl": connection.SiteURL, "startDate": window.StartDate, "endDate": window.EndDate, "dimensions": input.Dimensions, "rowCount": len(serialized), "rows": serialized, "hasMore": hasMore, "nextStartRow": nextStartRow}
	// Google drops anonymized (rare) queries from query rows, so adding them
	// up undercounts: a site with 3 clicks can show 0 on every query. Send the
	// property total for the same range and filters so the total is never
	// derived from rows: daily rows (Search Analytics needs a dimension, and
	// date rows keep every click), summed like the Search Performance report.
	// One extra free Search Console read, first page only. If it fails the
	// rows are still returned, with a warning not to add them up.
	if slices.Contains(input.Dimensions, "query") && startRow == 0 {
		totalRequest := request
		totalRequest.Dimensions, totalRequest.RowLimit, totalRequest.StartRow = []string{"date"}, dailyRowLimit, 0
		result["totalsNote"] = "query rows leave out anonymized queries, so their sum undercounts; the property total could not be read right now."
		if dailyRows, totalsErr := client.QuerySearchAnalytics(ctx, connection.SiteURL, totalRequest); totalsErr == nil {
			sum := sumSearchTotals(dailyRows)
			total := map[string]any{"clicks": sum.Clicks, "impressions": sum.Impressions, "ctr": mathRound(sum.CTR, 4)}
			if typeValue != "discover" && typeValue != "googleNews" {
				total["position"] = mathRound(sum.Position, 1)
			}
			result["totals"] = total
			result["totalsNote"] = "totals include anonymized queries that Google leaves out of query rows; use totals, not a sum of rows, for overall clicks and impressions."
		}
	}
	return result, nil
}

func mathRound(value float64, digits int) float64 {
	factor := math.Pow10(digits)
	return math.Round(value*factor) / factor
}

func (s *Service) fetchSearchAnalyticsRows(ctx context.Context, client SearchClient, siteURL string, requests ...SearchRequest) ([][]SearchRow, error) {
	type answer struct {
		index int
		rows  []SearchRow
		err   error
	}
	ch := make(chan answer, len(requests))
	for i, req := range requests {
		go func(index int, request SearchRequest) {
			rows, err := client.QuerySearchAnalytics(ctx, siteURL, request)
			ch <- answer{index: index, rows: rows, err: err}
		}(i, req)
	}
	results := make([][]SearchRow, len(requests))
	for range requests {
		a := <-ch
		if a.err != nil {
			return nil, a.err
		}
		results[a.index] = a.rows
	}
	return results, nil
}

func validateTableDimension(dimension, searchType string) error {
	if dimension != "query" && dimension != "page" {
		return validationError("dimension must be query or page.")
	}
	if dimension == "query" && !SearchTypeHasQueries(searchType) {
		return validationError("This search type has no keyword data; use pages.")
	}
	return nil
}

// GetTable returns one page of query or page performance rows.
func (s *Service) GetTable(ctx context.Context, organizationID, projectID string, input TableInput) (map[string]any, error) {
	if err := validateTableDimension(input.Dimension, input.SearchType); err != nil {
		return nil, err
	}
	page := 1
	if input.Page.Present {
		page = input.Page.Value
	}
	if page < 1 {
		return nil, validationError("page must be a positive integer.")
	}
	size := 25
	if input.PageSize.Present {
		size = input.PageSize.Value
	}
	if size != 25 && size != 50 && size != 100 {
		return nil, validationError("pageSize must be 25, 50, or 100.")
	}
	if page-1 > 1_000_000/size {
		return nil, validationError("page offset is too large.")
	}
	offset := (page - 1) * size
	connection, client, err := s.client(ctx, organizationID, projectID)
	if err != nil {
		if errors.Is(err, ErrConnectionNotFound) {
			return map[string]any{"connected": false}, nil
		}
		return nil, err
	}
	request, err := BuildSearchAnalyticsRequest(input.PerformanceInput, []string{input.Dimension}, size+1, offset, s.now())
	if err != nil {
		return nil, err
	}
	rows, err := client.QuerySearchAnalytics(ctx, connection.SiteURL, request)
	if err != nil {
		mapped := mapProviderError(err)
		if expectedGrantFailure(mapped) {
			return map[string]any{"connected": false}, nil
		}
		return nil, mapped
	}
	fetched := toDimensionRows(rows)
	hasNext := len(fetched) > size
	if hasNext {
		fetched = fetched[:size]
	}
	var total any
	if !hasNext && (offset == 0 || len(fetched) > 0) {
		total = offset + len(fetched)
	}
	return map[string]any{"connected": true, "dimension": input.Dimension, "page": page, "pageSize": size, "hasNextPage": hasNext, "totalCount": total, "rows": fetched}, nil
}

// ExportTable returns at most 25,000 query or page rows.
func (s *Service) ExportTable(ctx context.Context, organizationID, projectID string, input ExportInput) (map[string]any, error) {
	if err := validateTableDimension(input.Dimension, input.SearchType); err != nil {
		return nil, err
	}
	connection, client, err := s.client(ctx, organizationID, projectID)
	if err != nil {
		return nil, err
	}
	request, err := BuildSearchAnalyticsRequest(input.PerformanceInput, []string{input.Dimension}, exportRowLimit, 0, s.now())
	if err != nil {
		return nil, err
	}
	rows, err := client.QuerySearchAnalytics(ctx, connection.SiteURL, request)
	if err != nil {
		return nil, mapProviderError(err)
	}
	return map[string]any{"dimension": input.Dimension, "rows": toDimensionRows(rows)}, nil
}

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now().UTC()
	}
	return time.Now().UTC()
}
func withoutCountry(input PerformanceInput) PerformanceInput { input.Country = ""; return input }
func withoutDevice(input PerformanceInput) PerformanceInput  { input.Device = ""; return input }
func previousPeriod(startDate, endDate string) (dateWindow, error) {
	start, ok1 := parseDate(startDate)
	end, ok2 := parseDate(endDate)
	if !ok1 || !ok2 {
		return dateWindow{}, errors.New("invalid Search Console date range")
	}
	length := end.Sub(start)
	if length < 0 {
		length = 0
	}
	prevEnd := start.AddDate(0, 0, -1)
	prevStart := prevEnd.Add(-length)
	return dateWindow{StartDate: prevStart.Format("2006-01-02"), EndDate: prevEnd.Format("2006-01-02")}, nil
}

// SearchTotals contains aggregate Search Console metrics.
type SearchTotals struct {
	Clicks      float64 `json:"clicks"`
	Impressions float64 `json:"impressions"`
	CTR         float64 `json:"ctr"`
	Position    float64 `json:"position"`
}

// DimensionRow contains metrics for one query or page key.
type DimensionRow struct {
	Key         string  `json:"key"`
	Clicks      float64 `json:"clicks"`
	Impressions float64 `json:"impressions"`
	CTR         float64 `json:"ctr"`
	Position    float64 `json:"position"`
}

// StrikingMinPosition and StrikingMaxPosition bound "almost on page one": the
// one definition the Google Search screens, the client report and the weekly
// opportunities share.
const (
	StrikingMinPosition = 8.0
	StrikingMaxPosition = 20.0
)

// StrikingDistanceRow contains the best-ranking page for one query.
type StrikingDistanceRow struct {
	Query       string  `json:"query"`
	Page        string  `json:"page"`
	Clicks      float64 `json:"clicks"`
	Impressions float64 `json:"impressions"`
	Position    float64 `json:"position"`
}

func sumSearchTotals(rows []SearchRow) SearchTotals {
	out := SearchTotals{}
	weighted := 0.0
	for _, row := range rows {
		out.Clicks += row.Clicks
		out.Impressions += row.Impressions
		weighted += row.Position * row.Impressions
	}
	if out.Impressions > 0 {
		out.CTR = out.Clicks / out.Impressions
		out.Position = weighted / out.Impressions
	}
	return out
}
func toDimensionRows(rows []SearchRow) []DimensionRow {
	out := []DimensionRow{}
	for _, row := range rows {
		if len(row.Keys) == 0 || row.Keys[0] == "" {
			continue
		}
		out = append(out, DimensionRow{Key: row.Keys[0], Clicks: row.Clicks, Impressions: row.Impressions, CTR: row.CTR, Position: row.Position})
	}
	return out
}
func buildStrikingDistanceRows(rows []SearchRow, limit int) []StrikingDistanceRow {
	byQuery := map[string]StrikingDistanceRow{}
	order := []string{}
	for _, row := range rows {
		if len(row.Keys) < 2 || row.Keys[0] == "" || row.Keys[1] == "" {
			continue
		}
		current, ok := byQuery[row.Keys[0]]
		if !ok {
			order = append(order, row.Keys[0])
		}
		if !ok || row.Position < current.Position || row.Position == current.Position && row.Impressions > current.Impressions {
			byQuery[row.Keys[0]] = StrikingDistanceRow{Query: row.Keys[0], Page: row.Keys[1], Clicks: row.Clicks, Impressions: row.Impressions, Position: row.Position}
		}
	}
	out := []StrikingDistanceRow{}
	for _, query := range order {
		row := byQuery[query]
		if row.Position >= StrikingMinPosition && row.Position <= StrikingMaxPosition {
			out = append(out, row)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Impressions > out[j].Impressions })
	if limit < 0 {
		limit = 0
	}
	if len(out) > limit {
		out = out[:limit]
	}
	return out
}

func mapProviderError(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, google.ErrGrantUnavailable) {
		return errReconnect
	}
	if errors.Is(err, google.ErrTemporarilyUnavailable) {
		return reportError{status: http.StatusServiceUnavailable, code: "gsc_busy", message: "Google Search Console is not answering right now. Try again in a minute."}
	}
	var apiError google.APIError
	if errors.As(err, &apiError) {
		switch {
		case apiError.Status == http.StatusUnauthorized, apiError.Status == http.StatusForbidden && apiError.Reason == google.ReasonScopeInsufficient:
			return errReconnect
		case apiError.Status == http.StatusForbidden && apiError.Reason == google.ReasonRateLimited:
			return reportError{status: http.StatusTooManyRequests, code: "gsc_rate_limited", message: "Search Console rate limit reached. Retry shortly."}
		case apiError.Status == http.StatusForbidden && apiError.Reason != google.ReasonServiceDisabled:
			// Google answered 403 for a valid grant: this account has no
			// permission on the property, so reconnecting would not help.
			return errPropertyAccess
		}
		if apiError.Status == http.StatusTooManyRequests {
			return reportError{status: http.StatusTooManyRequests, code: "gsc_rate_limited", message: "Search Console rate limit reached. Retry shortly."}
		}
		return reportError{status: http.StatusBadGateway, code: "gsc_upstream_unavailable", message: "Search Console reporting is temporarily unavailable.", providerStatus: apiError.Status, providerReason: apiError.Reason}
	}
	return err
}
func expectedGrantFailure(err error) bool {
	var typed reportError
	return errors.As(err, &typed) && (typed.code == "gsc_reconnect_required")
}

type reportError struct {
	status        int
	code, message string
	// Google's status and reason, logged (never shown) so a rejected read
	// can be diagnosed.
	providerStatus int
	providerReason string
}

func (e reportError) Error() string { return e.message }

// errPropertyAccess is Google's 403 on a working grant: the signed-in Google
// account has no permission on the chosen property (access removed, or the
// property was handed to someone else).
var errPropertyAccess = reportError{status: http.StatusForbidden, code: "gsc_property_access", message: "Your Google account no longer has access to this Search Console property. Pick another property or ask the owner to add you."}

var errReconnect = reportError{status: http.StatusUnauthorized, code: "gsc_reconnect_required", message: "The Search Console connection has expired or was revoked."}

// MaxComparisonExtraDays is how many days longer than the period a chosen
// comparison window may be (calendar months differ by up to three days).
// Report builders check the same rule before they ask.
const MaxComparisonExtraDays = 3

// comparisonWindow is the window the period is compared with: the exact
// dates the caller chose, or the same number of days just before.
func comparisonWindow(input PerformanceInput, window dateWindow, now time.Time) (dateWindow, error) {
	if input.CompareStartDate == "" && input.CompareEndDate == "" {
		return previousPeriod(window.StartDate, window.EndDate)
	}
	start, ok1 := parseDate(input.CompareStartDate)
	end, ok2 := parseDate(input.CompareEndDate)
	if !ok1 || !ok2 || start.After(end) {
		return dateWindow{}, validationError("Comparison dates must be valid YYYY-MM-DD values with compareStartDate on or before compareEndDate.")
	}
	if end.After(now) {
		return dateWindow{}, validationError("Comparison dates cannot be in the future.")
	}
	// Calendar months differ by up to three days (31 vs 28); a longer base
	// is not a comparison and would read far more rows than the period.
	windowStart, _ := parseDate(window.StartDate)
	windowEnd, _ := parseDate(window.EndDate)
	if end.Sub(start) > windowEnd.Sub(windowStart)+MaxComparisonExtraDays*24*time.Hour {
		return dateWindow{}, validationError("The comparison window can be at most three days longer than the report period.")
	}
	return dateWindow{StartDate: input.CompareStartDate, EndDate: input.CompareEndDate}, nil
}
