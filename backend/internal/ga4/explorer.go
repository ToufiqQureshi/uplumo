package ga4

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"maps"
	"math"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/toufiqqureshi/uplumo/backend/internal/google"
)

// Google's own Data API limits for one report, plus the page size the
// Analytics tab offers.
const (
	explorerMaxDimensions   = 4
	explorerMaxMetrics      = 10
	explorerDefaultLimit    = 50
	explorerMaxLimit        = 250
	explorerPreviousLimit   = 1000
	explorerTrendLimit      = 1000
	explorerChannelLimit    = 25
	explorerChannelDayLimit = 10000
	explorerLandingLimit    = 100
	explorerFilterMaxLength = 500
)

// GA4 API names: built-in names and custom definitions such as
// customEvent:author.
var apiNamePattern = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_]*(:[A-Za-z0-9_]+)?$`)

// ExplorerDates selects the period; empty means the last 28 complete days.
type ExplorerDates struct {
	StartDate string `json:"startDate,omitempty"`
	EndDate   string `json:"endDate,omitempty"`
	// CompareStartDate and CompareEndDate, when both are set, replace the
	// default comparison period (the same number of days just before).
	CompareStartDate string `json:"compareStartDate,omitempty"`
	CompareEndDate   string `json:"compareEndDate,omitempty"`
}

// ExplorerFilter narrows a report to rows whose dimension matches a value.
type ExplorerFilter struct {
	Dimension string `json:"dimension"`
	Match     string `json:"match"`
	Value     string `json:"value"`
}

// ExplorerReportInput is one report the user built from the dropdowns.
type ExplorerReportInput struct {
	ExplorerDates
	Dimensions []string        `json:"dimensions"`
	Metrics    []string        `json:"metrics"`
	OrderBy    string          `json:"orderBy,omitempty"`
	Ascending  bool            `json:"ascending,omitempty"`
	Filter     *ExplorerFilter `json:"filter,omitempty"`
	Limit      int             `json:"limit,omitempty"`
	Offset     int             `json:"offset,omitempty"`
}

// ExplorerCompatibilityInput is the user's current dropdown selection.
type ExplorerCompatibilityInput struct {
	Dimensions []string `json:"dimensions"`
	Metrics    []string `json:"metrics"`
}

// ExplorerRange is the period a report covers and the one it compares with.
type ExplorerRange struct {
	Current  DateRange `json:"current"`
	Previous DateRange `json:"previous"`
	TimeZone string    `json:"timeZone"`
	Currency string    `json:"currency"`
}

// ExplorerRow is one dimension combination in both periods. Previous is nil
// when the row did not appear in the previous period.
type ExplorerRow struct {
	Dimensions map[string]string   `json:"dimensions"`
	Current    map[string]*float64 `json:"current"`
	Previous   map[string]*float64 `json:"previous"`
}

// ExplorerTable is a ranked breakdown with whole-property totals.
type ExplorerTable struct {
	Dimensions    []string            `json:"dimensions"`
	Metrics       []string            `json:"metrics"`
	Rows          []ExplorerRow       `json:"rows"`
	TotalRowCount int                 `json:"totalRowCount"`
	Totals        map[string]*float64 `json:"totals"`
	PrevTotals    map[string]*float64 `json:"previousTotals"`
}

// ExplorerReport answers one custom report.
type ExplorerReport struct {
	Range ExplorerRange `json:"range"`
	ExplorerTable
	Offset      int  `json:"offset"`
	LimitedData bool `json:"limitedData"`
}

// ExplorerOverview answers the Analytics tab's first screen.
type ExplorerOverview struct {
	Range        ExplorerRange       `json:"range"`
	Totals       map[string]*float64 `json:"totals"`
	PrevTotals   map[string]*float64 `json:"previousTotals"`
	Trend        []map[string]any    `json:"trend"`
	Audience     []map[string]any    `json:"audience"`
	Channels     []map[string]any    `json:"channels"`
	ChannelTrend []map[string]any    `json:"channelTrend"`
	// The comparison period of audience, channels and channel trend, read
	// in the same batch call. PrevLandingPages is filled by the caller from
	// LandingPagesIn, for exactly the listed landing pages.
	PrevAudience     []map[string]any `json:"previousAudience"`
	PrevChannels     []map[string]any `json:"previousChannels"`
	PrevChannelTrend []map[string]any `json:"previousChannelTrend"`
	PrevLandingPages []map[string]any `json:"previousLandingPages"`
	LandingPages     []map[string]any `json:"landingPages"`
	LimitedData      bool             `json:"limitedData"`
}

// ExplorerField is one dimension or metric the property offers.
type ExplorerField struct {
	APIName     string `json:"apiName"`
	UIName      string `json:"uiName"`
	Description string `json:"description"`
	Category    string `json:"category"`
	Type        string `json:"type,omitempty"`
	Custom      bool   `json:"custom"`
}

// ExplorerMetadata lists every dimension and metric of the property,
// including its custom definitions.
type ExplorerMetadata struct {
	Dimensions []ExplorerField `json:"dimensions"`
	Metrics    []ExplorerField `json:"metrics"`
}

// ExplorerCompatibility names the fields Google would refuse alongside the
// current selection.
type ExplorerCompatibility struct {
	IncompatibleDimensions []string `json:"incompatibleDimensions"`
	IncompatibleMetrics    []string `json:"incompatibleMetrics"`
}

func overviewTotalsMetrics() []string {
	return []string{"totalUsers", "newUsers", "activeUsers", "sessions", "engagedSessions", "bounceRate", "averageSessionDuration", "screenPageViews", "keyEvents", "totalRevenue"}
}

type batchRunRequest struct {
	Requests []APIRequest `json:"requests"`
}

type batchRunResponse struct {
	Reports []ProviderResponse `json:"reports"`
}

func fieldNames(values []string) []Name {
	out := make([]Name, len(values))
	for i, v := range values {
		out[i] = Name{Name: v}
	}
	return out
}

func (s *Service) explorerConnection(ctx context.Context, projectID string) (Connection, error) {
	if s == nil || s.Connections == nil {
		return Connection{}, reportErr("ga4_unavailable", "Google Analytics reporting is not set up on this server.")
	}
	connection, err := s.Connections.GetByProjectID(ctx, projectID)
	if err != nil {
		if errors.Is(err, ErrConnectionNotFound) {
			return Connection{}, reportErr("ga4_not_connected", "Google Analytics is not connected for this project.")
		}
		return Connection{}, fmt.Errorf("load GA4 connection: %w", err)
	}
	if !validPropertyID(connection.PropertyID) {
		return Connection{}, reportErr("ga4_malformed_response", "Google Analytics returned an invalid report.")
	}
	return connection, nil
}

func (s *Service) explorerRange(connection Connection, dates ExplorerDates) (ExplorerRange, error) {
	resolved, err := resolveDates(ReportInput{StartDate: dates.StartDate, EndDate: dates.EndDate}, connection.PropertyTimeZone, s.now())
	if err != nil {
		return ExplorerRange{}, err
	}
	previous, err := comparisonRange(resolved.Resolved, dates)
	if err != nil {
		return ExplorerRange{}, err
	}
	return ExplorerRange{Current: resolved.Resolved, Previous: previous, TimeZone: connection.PropertyTimeZone, Currency: connection.PropertyCurrencyCode}, nil
}

func (s *Service) googleCall(ctx context.Context, c Connection, method, url string, body, response any) error {
	if s.Google == nil {
		return reportErr("ga4_unavailable", "Google Analytics reporting is not set up on this server.")
	}
	err := s.Google.DoJSON(ctx, google.APIRequest{UserID: c.ConnectedByUserID, Provider: google.ProviderGA4, AccountID: c.GA4AccountID, Method: method, URL: url, Body: body, Response: response, Retryable: true, MaxResponseBytes: 4 << 20})
	return mapProviderError(err)
}

// runBatch sends up to five reports in one Data API call.
func (s *Service) runBatch(ctx context.Context, c Connection, requests []APIRequest) ([]ProviderResponse, error) {
	var response batchRunResponse
	url := "https://analyticsdata.googleapis.com/v1beta/" + c.PropertyID + ":batchRunReports"
	if err := s.googleCall(ctx, c, http.MethodPost, url, batchRunRequest{Requests: requests}, &response); err != nil {
		return nil, err
	}
	if len(response.Reports) != len(requests) {
		return nil, reportErr("ga4_malformed_response", "Google Analytics returned an invalid report.")
	}
	return response.Reports, nil
}

// GetExplorerOverview reads every number on the Analytics tab's first
// screen in one batch call: totals for both periods, the daily trend, new
// against returning users, channels and landing pages.
func (s *Service) GetExplorerOverview(ctx context.Context, projectID string, dates ExplorerDates) (ExplorerOverview, error) {
	connection, err := s.explorerConnection(ctx, projectID)
	if err != nil {
		return ExplorerOverview{}, err
	}
	period, err := s.explorerRange(connection, dates)
	if err != nil {
		return ExplorerOverview{}, err
	}
	current, previous := period.Current, period.Previous
	current.Name, previous.Name = "current", "previous"
	both := []DateRange{current, previous}
	// Google allows two date ranges in one report: every row then carries a
	// dateRange column, split back into the two periods below. Each ranged
	// report asks for twice the rows because both periods share the limit.
	ranked := func(dimension string, metrics []string, order string, limit int) APIRequest {
		return APIRequest{DateRanges: both, Dimensions: []Name{{Name: dimension}}, Metrics: fieldNames(metrics), Offset: "0", Limit: strconv.Itoa(2 * limit),
			OrderBys: []OrderBy{{Metric: &MetricOrder{MetricName: order}, Desc: true}}, ReturnPropertyQuota: true}
	}
	requests := []APIRequest{
		{DateRanges: both, Metrics: fieldNames(overviewTotalsMetrics()), Offset: "0", Limit: "2", ReturnPropertyQuota: true},
		{DateRanges: []DateRange{period.Current}, Dimensions: []Name{{Name: "date"}}, Metrics: fieldNames([]string{"activeUsers", "newUsers", "sessions"}), Offset: "0", Limit: strconv.Itoa(explorerTrendLimit),
			OrderBys: []OrderBy{{Dimension: &DimensionOrder{DimensionName: "date"}}}},
		ranked("newVsReturning", []string{"activeUsers", "sessions", "engagementRate", "keyEvents"}, "activeUsers", 5),
		{DateRanges: both, Dimensions: fieldNames([]string{"date", "sessionDefaultChannelGroup"}), Metrics: fieldNames([]string{"sessions", "engagedSessions", "keyEvents"}),
			Offset: "0", Limit: strconv.Itoa(2 * explorerChannelDayLimit), OrderBys: []OrderBy{{Dimension: &DimensionOrder{DimensionName: "date"}}}},
		// Landing pages for this period only: two ranges would share one row
		// limit, and a busy earlier period could push out every current row.
		// LandingPagesIn reads the earlier numbers for exactly these pages.
		{DateRanges: []DateRange{period.Current}, Dimensions: []Name{{Name: "landingPage"}}, Metrics: fieldNames(landingMetrics), Offset: "0", Limit: strconv.Itoa(explorerLandingLimit),
			OrderBys: []OrderBy{{Metric: &MetricOrder{MetricName: "sessions"}, Desc: true}}, ReturnPropertyQuota: true},
	}
	reports, err := s.runBatch(ctx, connection, requests)
	if err != nil {
		return ExplorerOverview{}, err
	}
	totals, prevTotals, limited, err := rangeTotals(reports[0], overviewTotalsMetrics())
	if err != nil {
		return ExplorerOverview{}, err
	}
	out := ExplorerOverview{Range: period, Totals: totals, PrevTotals: prevTotals, LimitedData: limited}
	malformed := reportErr("ga4_malformed_response", "Google Analytics returned an invalid report.")
	trend, err := normalize(reports[1], requests[1])
	if err != nil {
		return ExplorerOverview{}, malformed
	}
	out.Trend, out.LimitedData = trend.Rows, out.LimitedData || trend.Metadata.HasLimitedData
	ranges := []struct {
		index       int
		now, before *[]map[string]any
		limit       int
	}{
		{2, &out.Audience, &out.PrevAudience, 5},
		{3, &out.ChannelTrend, &out.PrevChannelTrend, explorerChannelDayLimit},
	}
	for _, r := range ranges {
		now, before, err := normalizeRanged(reports[r.index], requests[r.index])
		if err != nil {
			return ExplorerOverview{}, malformed
		}
		*r.now, *r.before = firstRows(now.Rows, r.limit), firstRows(before.Rows, r.limit)
		out.LimitedData = out.LimitedData || now.Metadata.HasLimitedData
	}
	landing, err := normalize(reports[4], requests[4])
	if err != nil {
		return ExplorerOverview{}, malformed
	}
	out.LandingPages, out.LimitedData = landing.Rows, out.LimitedData || landing.Metadata.HasLimitedData
	out.Channels, out.PrevChannels = channelTotals(out.ChannelTrend), channelTotals(out.PrevChannelTrend)
	return out, nil
}

// landingMetrics are the landing-page numbers the overview and a report show.
var landingMetrics = []string{"sessions", "bounceRate", "averageSessionDuration", "keyEvents"}

// LandingPagesIn reads the given landing pages for one exact date range in a
// single free call: the earlier side of a report, so every page the current
// period lists gets its own earlier number. A page with no row had no visits
// in that range.
func (s *Service) LandingPagesIn(ctx context.Context, projectID string, dates ExplorerDates, pages []string) ([]map[string]any, error) {
	if len(pages) == 0 {
		return nil, nil
	}
	pages = slices.Compact(slices.Sorted(slices.Values(pages)))
	if len(pages) > explorerLandingLimit {
		return nil, invalid("Too many landing pages to compare.")
	}
	start, ok1 := parseDate(dates.StartDate)
	end, ok2 := parseDate(dates.EndDate)
	if !ok1 || !ok2 || start.After(end) || end.After(s.now()) {
		return nil, invalid("Invalid date range.")
	}
	connection, err := s.explorerConnection(ctx, projectID)
	if err != nil {
		return nil, err
	}
	request := APIRequest{DateRanges: []DateRange{{StartDate: dates.StartDate, EndDate: dates.EndDate}}, Dimensions: []Name{{Name: "landingPage"}}, Metrics: fieldNames(landingMetrics),
		DimensionFilter: map[string]any{"filter": map[string]any{"fieldName": "landingPage", "inListFilter": map[string]any{"values": pages, "caseSensitive": true}}},
		Offset:          "0", Limit: strconv.Itoa(len(pages)), ReturnPropertyQuota: true}
	reports, err := s.runBatch(ctx, connection, []APIRequest{request})
	if err != nil {
		return nil, err
	}
	report, err := normalize(reports[0], request)
	if err != nil {
		return nil, reportErr("ga4_malformed_response", "Google Analytics returned an invalid report.")
	}
	return report.Rows, nil
}

func firstRows(rows []map[string]any, n int) []map[string]any {
	if len(rows) > n {
		return rows[:n]
	}
	return rows
}

// normalizeRanged reads a report that was asked for two named date ranges
// and splits its rows by the dateRange column Google adds.
func normalizeRanged(response ProviderResponse, request APIRequest) (current, previous normalizedReport, err error) {
	request.Dimensions = append(slices.Clone(request.Dimensions), Name{Name: "dateRange"})
	all, err := normalize(response, request)
	if err != nil {
		return normalizedReport{}, normalizedReport{}, err
	}
	current, previous = all, all
	current.Rows, previous.Rows = []map[string]any{}, []map[string]any{}
	for _, row := range all.Rows {
		name, _ := row["dateRange"].(string)
		delete(row, "dateRange")
		switch name {
		case "current":
			current.Rows = append(current.Rows, row)
		case "previous":
			previous.Rows = append(previous.Rows, row)
		default:
			return normalizedReport{}, normalizedReport{}, fmt.Errorf("unexpected GA4 date range %q", name)
		}
	}
	current.TotalRowCount, previous.TotalRowCount = len(current.Rows), len(previous.Rows)
	return current, previous, nil
}

// channelTotals sums the daily channel rows into one row per channel, most
// visits first. Bounce rate is rebuilt from engaged sessions, which add up
// across days, so it matches Google's own channel bounce rate.
func channelTotals(days []map[string]any) []map[string]any {
	type total struct {
		name                         string
		sessions, engaged, keyEvents float64
	}
	byChannel := map[string]*total{}
	for _, row := range days {
		name, _ := row["sessionDefaultChannelGroup"].(string)
		t := byChannel[name]
		if t == nil {
			t = &total{name: name}
			byChannel[name] = t
		}
		sessions, _ := row["sessions"].(float64)
		engaged, _ := row["engagedSessions"].(float64)
		keyEvents, _ := row["keyEvents"].(float64)
		t.sessions += sessions
		t.engaged += engaged
		t.keyEvents += keyEvents
	}
	totals := slices.SortedFunc(maps.Values(byChannel), func(a, b *total) int {
		return cmp.Or(cmp.Compare(b.sessions, a.sessions), strings.Compare(a.name, b.name))
	})
	out := make([]map[string]any, 0, min(len(totals), explorerChannelLimit))
	for _, t := range totals[:min(len(totals), explorerChannelLimit)] {
		var bounce any
		if t.sessions > 0 {
			bounce = 1 - t.engaged/t.sessions
		}
		out = append(out, map[string]any{"sessionDefaultChannelGroup": t.name, "sessions": t.sessions, "bounceRate": bounce, "keyEvents": t.keyEvents})
	}
	return out
}

// rangeTotals reads a report with no dimensions over two named date ranges.
// Google adds a dateRange column and one row per range; a range with no
// traffic has no row, so its totals stay nil.
func rangeTotals(response ProviderResponse, metrics []string) (current, previous map[string]*float64, limited bool, err error) {
	current, previous = emptyMetrics(metrics), emptyMetrics(metrics)
	if len(response.Rows) == 0 {
		return current, previous, false, nil
	}
	if len(response.MetricHeaders) != len(metrics) || !sameStrings(names(response.MetricHeaders), metrics) {
		return nil, nil, false, reportErr("ga4_malformed_response", "Google Analytics returned an invalid report.")
	}
	restricted := restrictedMetrics(response.Metadata)
	for _, row := range response.Rows {
		if len(row.DimensionValues) != 1 || len(row.MetricValues) != len(metrics) {
			return nil, nil, false, reportErr("ga4_malformed_response", "Google Analytics returned an invalid report.")
		}
		target := current
		switch row.DimensionValues[0].Value {
		case "current":
		case "previous":
			target = previous
		default:
			return nil, nil, false, reportErr("ga4_malformed_response", "Google Analytics returned an invalid report.")
		}
		if err := fillMetrics(target, metrics, row.MetricValues, restricted); err != nil {
			return nil, nil, false, err
		}
	}
	return current, previous, limitedMetadata(response.Metadata), nil
}

func emptyMetrics(metrics []string) map[string]*float64 {
	out := make(map[string]*float64, len(metrics))
	for _, m := range metrics {
		out[m] = nil
	}
	return out
}

func restrictedMetrics(meta *Metadata) map[string]bool {
	out := map[string]bool{}
	if meta != nil && meta.SchemaRestrictionResponse != nil {
		for _, item := range meta.SchemaRestrictionResponse.ActiveMetricRestrictions {
			out[item.MetricName] = true
		}
	}
	return out
}

func limitedMetadata(meta *Metadata) bool {
	return meta != nil && (meta.DataLossFromOtherRow || meta.SubjectToThresholding || len(meta.SamplingMetadatas) > 0 ||
		meta.SchemaRestrictionResponse != nil && len(meta.SchemaRestrictionResponse.ActiveMetricRestrictions) > 0)
}

func fillMetrics(target map[string]*float64, metrics []string, values []Value, restricted map[string]bool) error {
	for i, name := range metrics {
		if restricted[name] {
			target[name] = nil
			continue
		}
		value, err := strconv.ParseFloat(values[i].Value, 64)
		if err != nil || math.IsNaN(value) || math.IsInf(value, 0) {
			return reportErr("ga4_malformed_response", "Google Analytics returned an invalid report.")
		}
		target[name] = &value
	}
	return nil
}

func validateFieldList(kind string, values []string, minimum, maximum int) error {
	if len(values) < minimum || len(values) > maximum {
		return invalid(fmt.Sprintf("Choose between %d and %d %s.", minimum, maximum, kind))
	}
	for i, v := range values {
		if len(v) > 100 || !apiNamePattern.MatchString(v) {
			return invalid("One of the chosen " + kind + " is not a Google Analytics field.")
		}
		if slices.Contains(values[:i], v) {
			return invalid("Each of the " + kind + " can be chosen once.")
		}
	}
	return nil
}

func explorerFilterExpression(filter *ExplorerFilter, dimensions []string) (any, error) {
	if filter == nil || filter.Value == "" {
		return nil, nil
	}
	if !slices.Contains(dimensions, filter.Dimension) {
		return nil, invalid("Filter on one of the chosen dimensions.")
	}
	if len(filter.Value) > explorerFilterMaxLength {
		return nil, invalid("The filter text is too long.")
	}
	matchType, ok := map[string]string{"contains": "CONTAINS", "exact": "EXACT", "begins_with": "BEGINS_WITH", "ends_with": "ENDS_WITH"}[filter.Match]
	if !ok {
		return nil, invalid("Choose how the filter matches.")
	}
	return map[string]any{"filter": map[string]any{"fieldName": filter.Dimension, "stringFilter": map[string]any{"matchType": matchType, "value": filter.Value, "caseSensitive": false}}}, nil
}

// RunExplorerReport runs a report built from the dropdowns for the chosen
// period and the one before it, in one batch call.
func (s *Service) RunExplorerReport(ctx context.Context, projectID string, input ExplorerReportInput) (ExplorerReport, error) {
	if err := validateFieldList("dimensions", input.Dimensions, 1, explorerMaxDimensions); err != nil {
		return ExplorerReport{}, err
	}
	if err := validateFieldList("metrics", input.Metrics, 1, explorerMaxMetrics); err != nil {
		return ExplorerReport{}, err
	}
	for _, m := range input.Metrics {
		if slices.Contains(input.Dimensions, m) {
			return ExplorerReport{}, invalid("A field cannot be both a dimension and a metric.")
		}
	}
	limit := input.Limit
	if limit == 0 {
		limit = explorerDefaultLimit
	}
	if limit < 1 || limit > explorerMaxLimit {
		return ExplorerReport{}, invalid(fmt.Sprintf("limit must be from 1 to %d.", explorerMaxLimit))
	}
	if input.Offset < 0 || input.Offset > 100_000 {
		return ExplorerReport{}, invalid("offset is out of range.")
	}
	order := OrderBy{Desc: !input.Ascending}
	switch {
	case input.OrderBy == "":
		order.Metric = &MetricOrder{MetricName: input.Metrics[0]}
	case slices.Contains(input.Metrics, input.OrderBy):
		order.Metric = &MetricOrder{MetricName: input.OrderBy}
	case slices.Contains(input.Dimensions, input.OrderBy):
		order.Dimension = &DimensionOrder{DimensionName: input.OrderBy}
	default:
		return ExplorerReport{}, invalid("Sort by one of the chosen fields.")
	}
	filter, err := explorerFilterExpression(input.Filter, input.Dimensions)
	if err != nil {
		return ExplorerReport{}, err
	}
	connection, err := s.explorerConnection(ctx, projectID)
	if err != nil {
		return ExplorerReport{}, err
	}
	period, err := s.explorerRange(connection, input.ExplorerDates)
	if err != nil {
		return ExplorerReport{}, err
	}
	build := func(dates DateRange, limit, offset int) APIRequest {
		return APIRequest{DateRanges: []DateRange{dates}, Dimensions: fieldNames(input.Dimensions), Metrics: fieldNames(input.Metrics), DimensionFilter: filter,
			Offset: strconv.Itoa(offset), Limit: strconv.Itoa(limit), OrderBys: []OrderBy{order}, ReturnPropertyQuota: true, MetricAggregations: []string{"TOTAL"}}
	}
	requests := []APIRequest{build(period.Current, limit, input.Offset), build(period.Previous, explorerPreviousLimit, 0)}
	reports, err := s.runBatch(ctx, connection, requests)
	if err != nil {
		return ExplorerReport{}, err
	}
	table, limited, err := explorerTable(reports[0], reports[1], requests[0], requests[1], input.Dimensions, input.Metrics)
	if err != nil {
		return ExplorerReport{}, err
	}
	return ExplorerReport{Range: period, ExplorerTable: table, Offset: input.Offset, LimitedData: limited}, nil
}

func explorerTable(current, previous ProviderResponse, currentRequest, previousRequest APIRequest, dimensions, metrics []string) (ExplorerTable, bool, error) {
	malformed := reportErr("ga4_malformed_response", "Google Analytics returned an invalid report.")
	now, err := normalize(current, currentRequest)
	if err != nil {
		return ExplorerTable{}, false, malformed
	}
	before, err := normalize(previous, previousRequest)
	if err != nil {
		return ExplorerTable{}, false, malformed
	}
	key := func(row map[string]any) string {
		parts := make([]string, len(dimensions))
		for i, d := range dimensions {
			parts[i], _ = row[d].(string)
		}
		return fmt.Sprintf("%q", parts)
	}
	metricValues := func(row map[string]any) map[string]*float64 {
		out := make(map[string]*float64, len(metrics))
		for _, m := range metrics {
			if v, ok := row[m].(float64); ok {
				out[m] = &v
			} else {
				out[m] = nil
			}
		}
		return out
	}
	previousByKey := make(map[string]map[string]*float64, len(before.Rows))
	for _, row := range before.Rows {
		previousByKey[key(row)] = metricValues(row)
	}
	rows := make([]ExplorerRow, 0, len(now.Rows))
	for _, row := range now.Rows {
		dims := make(map[string]string, len(dimensions))
		for _, d := range dimensions {
			dims[d], _ = row[d].(string)
		}
		rows = append(rows, ExplorerRow{Dimensions: dims, Current: metricValues(row), Previous: previousByKey[key(row)]})
	}
	totals, prevTotals := emptyMetrics(metrics), emptyMetrics(metrics)
	for _, pair := range []struct {
		response ProviderResponse
		target   map[string]*float64
	}{{current, totals}, {previous, prevTotals}} {
		if len(pair.response.Totals) == 0 || len(pair.response.Rows) == 0 {
			continue
		}
		if len(pair.response.Totals[0].MetricValues) != len(metrics) {
			return ExplorerTable{}, false, malformed
		}
		if err := fillMetrics(pair.target, metrics, pair.response.Totals[0].MetricValues, restrictedMetrics(pair.response.Metadata)); err != nil {
			return ExplorerTable{}, false, err
		}
	}
	limited := now.Metadata.HasLimitedData || before.Metadata.HasLimitedData
	return ExplorerTable{Dimensions: dimensions, Metrics: metrics, Rows: rows, TotalRowCount: now.TotalRowCount, Totals: totals, PrevTotals: prevTotals}, limited, nil
}

type metadataResponse struct {
	Dimensions []struct {
		APIName          string `json:"apiName"`
		UIName           string `json:"uiName"`
		Description      string `json:"description"`
		Category         string `json:"category"`
		CustomDefinition bool   `json:"customDefinition"`
	} `json:"dimensions"`
	Metrics []struct {
		APIName          string `json:"apiName"`
		UIName           string `json:"uiName"`
		Description      string `json:"description"`
		Category         string `json:"category"`
		Type             string `json:"type"`
		CustomDefinition bool   `json:"customDefinition"`
	} `json:"metrics"`
}

// GetExplorerMetadata lists the property's dimensions and metrics, custom
// definitions included, straight from Google so nothing is hard-coded.
func (s *Service) GetExplorerMetadata(ctx context.Context, projectID string) (ExplorerMetadata, error) {
	connection, err := s.explorerConnection(ctx, projectID)
	if err != nil {
		return ExplorerMetadata{}, err
	}
	var response metadataResponse
	url := "https://analyticsdata.googleapis.com/v1beta/" + connection.PropertyID + "/metadata"
	if err := s.googleCall(ctx, connection, http.MethodGet, url, nil, &response); err != nil {
		return ExplorerMetadata{}, err
	}
	out := ExplorerMetadata{Dimensions: make([]ExplorerField, 0, len(response.Dimensions)), Metrics: make([]ExplorerField, 0, len(response.Metrics))}
	for _, d := range response.Dimensions {
		if apiNamePattern.MatchString(d.APIName) {
			out.Dimensions = append(out.Dimensions, ExplorerField{APIName: d.APIName, UIName: d.UIName, Description: d.Description, Category: d.Category, Custom: d.CustomDefinition})
		}
	}
	for _, m := range response.Metrics {
		if apiNamePattern.MatchString(m.APIName) {
			out.Metrics = append(out.Metrics, ExplorerField{APIName: m.APIName, UIName: m.UIName, Description: m.Description, Category: m.Category, Type: m.Type, Custom: m.CustomDefinition})
		}
	}
	if len(out.Dimensions) == 0 || len(out.Metrics) == 0 {
		return ExplorerMetadata{}, reportErr("ga4_malformed_response", "Google Analytics returned an invalid report.")
	}
	return out, nil
}

type compatibilityResponse struct {
	DimensionCompatibilities []struct {
		DimensionMetadata struct {
			APIName string `json:"apiName"`
		} `json:"dimensionMetadata"`
	} `json:"dimensionCompatibilities"`
	MetricCompatibilities []struct {
		MetricMetadata struct {
			APIName string `json:"apiName"`
		} `json:"metricMetadata"`
	} `json:"metricCompatibilities"`
}

// CheckExplorerCompatibility asks Google which fields cannot be added to the
// current selection, so the dropdowns can grey them out.
func (s *Service) CheckExplorerCompatibility(ctx context.Context, projectID string, input ExplorerCompatibilityInput) (ExplorerCompatibility, error) {
	if err := validateFieldList("dimensions", input.Dimensions, 0, explorerMaxDimensions); err != nil {
		return ExplorerCompatibility{}, err
	}
	if err := validateFieldList("metrics", input.Metrics, 0, explorerMaxMetrics); err != nil {
		return ExplorerCompatibility{}, err
	}
	out := ExplorerCompatibility{IncompatibleDimensions: []string{}, IncompatibleMetrics: []string{}}
	if len(input.Dimensions)+len(input.Metrics) == 0 {
		return out, nil
	}
	connection, err := s.explorerConnection(ctx, projectID)
	if err != nil {
		return ExplorerCompatibility{}, err
	}
	var response compatibilityResponse
	body := map[string]any{"dimensions": fieldNames(input.Dimensions), "metrics": fieldNames(input.Metrics), "compatibilityFilter": "INCOMPATIBLE"}
	url := "https://analyticsdata.googleapis.com/v1beta/" + connection.PropertyID + ":checkCompatibility"
	if err := s.googleCall(ctx, connection, http.MethodPost, url, body, &response); err != nil {
		return ExplorerCompatibility{}, err
	}
	for _, d := range response.DimensionCompatibilities {
		out.IncompatibleDimensions = append(out.IncompatibleDimensions, d.DimensionMetadata.APIName)
	}
	for _, m := range response.MetricCompatibilities {
		out.IncompatibleMetrics = append(out.IncompatibleMetrics, m.MetricMetadata.APIName)
	}
	return out, nil
}
