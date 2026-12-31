package ga4

import (
	"context"
	"net/http"
	"sort"
	"time"

	"github.com/toufiqqureshi/uplumo/backend/internal/auth"
	"github.com/toufiqqureshi/uplumo/backend/internal/gsc"
	"github.com/toufiqqureshi/uplumo/backend/internal/platform/httpx"
)

const (
	searchPagesLimit       = 50
	searchPagesTopQueries  = 3
	searchPagesLandingRows = 1000
)

// SearchPageQuery is one Google search that brought clicks to a page.
type SearchPageQuery struct {
	Query  string  `json:"query"`
	Clicks float64 `json:"clicks"`
}

// SearchPageVisits is what Google Analytics saw from organic search visits
// that landed on the page.
type SearchPageVisits struct {
	Sessions            float64 `json:"sessions"`
	EngagementRate      float64 `json:"engagementRate"`
	KeyEvents           float64 `json:"keyEvents"`
	SessionKeyEventRate float64 `json:"sessionKeyEventRate"`
}

// SearchPage joins one page's Google Search clicks with what its organic
// visitors then did. Visits is nil when Analytics saw no organic landing on
// the page in the period (different URL, consent, or no tag on the page).
type SearchPage struct {
	Page        string            `json:"page"`
	Clicks      float64           `json:"clicks"`
	Impressions float64           `json:"impressions"`
	Position    float64           `json:"position"`
	TopQueries  []SearchPageQuery `json:"topQueries"`
	Visits      *SearchPageVisits `json:"visits"`
}

// SearchPages is the keyword -> page -> result table.
type SearchPages struct {
	Range DateRange    `json:"range"`
	Pages []SearchPage `json:"pages"`
	// Matched is how many of Pages Analytics also saw.
	Matched int `json:"matched"`
}

// GetSearchPages reads 3 free Google reads (Search Console pages, Search
// Console keyword+page pairs, Analytics organic landing pages) and joins
// them by page URL. Analytics does not say which keyword a visitor typed,
// so results are per page, never per keyword. The period ends at Search
// Console's latest full day, so both sources cover the same days.
func (s *Service) GetSearchPages(ctx context.Context, searchConsole *gsc.Service, organizationID, projectID string, input ExplorerDates) (SearchPages, error) {
	if searchConsole == nil {
		return SearchPages{}, reportErr("gsc_unavailable", "Search Console reporting is not set up on this server.")
	}
	connection, err := s.explorerConnection(ctx, projectID)
	if err != nil {
		return SearchPages{}, err
	}
	dates, err := searchPagesDates(input, connection.PropertyTimeZone, s.now())
	if err != nil {
		return SearchPages{}, err
	}
	_, pageRows, err := searchConsole.GetPageRows(ctx, organizationID, projectID, dates.StartDate, dates.EndDate)
	if err != nil {
		return SearchPages{}, mapOpportunityGSCErr(err)
	}
	queryRows, err := searchConsole.GetQueryPageRows(ctx, organizationID, projectID, dates.StartDate, dates.EndDate)
	if err != nil {
		return SearchPages{}, mapOpportunityGSCErr(err)
	}
	limit := searchPagesLandingRows
	landing, err := s.RunReport(ctx, projectID, ReportInput{Kind: LandingPages, StartDate: dates.StartDate, EndDate: dates.EndDate, Limit: &limit, Channel: "organic_search", googleOrganicOnly: true})
	if err != nil {
		return SearchPages{}, err
	}
	return joinSearchPages(dates, pageRows, queryRows, mapRows(landing["rows"])), nil
}

// searchPagesDates uses the chosen period but ends it no later than Search
// Console's latest full day (3 days back, in the property's time zone).
func searchPagesDates(input ExplorerDates, timeZone string, now time.Time) (DateRange, error) {
	latest, err := resolveOpportunityDates(SearchOpportunityInput{}, timeZone, now)
	if err != nil {
		return DateRange{}, err
	}
	if input.StartDate == "" && input.EndDate == "" {
		return latest, nil
	}
	chosen, err := resolveOpportunityDates(SearchOpportunityInput{StartDate: input.StartDate, EndDate: input.EndDate}, timeZone, now)
	if err != nil {
		return DateRange{}, err
	}
	if chosen.EndDate > latest.EndDate {
		chosen.EndDate = latest.EndDate
	}
	if chosen.StartDate > chosen.EndDate {
		return DateRange{}, invalid("Search Console has no data for these days yet. Pick a period that ends at least 3 days ago.")
	}
	return chosen, nil
}

func joinSearchPages(dates DateRange, pageRows, queryRows []gsc.SearchRow, landing []map[string]any) SearchPages {
	visits := make(map[string]*SearchPageVisits, len(landing))
	for _, row := range landing {
		host, _ := row["hostName"].(string)
		path, _ := row["landingPage"].(string)
		key, ok := normalizePageKey(host + path)
		if !ok {
			continue
		}
		// The same page can come back once per host spelling: add them up.
		v := visits[key]
		if v == nil {
			v = &SearchPageVisits{}
			visits[key] = v
		}
		sessions := numberField(row, "sessions")
		v.EngagementRate = weighted(v.EngagementRate, v.Sessions, numberField(row, "engagementRate"), sessions)
		v.SessionKeyEventRate = weighted(v.SessionKeyEventRate, v.Sessions, numberField(row, "sessionKeyEventRate"), sessions)
		v.Sessions += sessions
		v.KeyEvents += numberField(row, "keyEvents")
	}
	queries := map[string][]SearchPageQuery{}
	for _, row := range queryRows {
		if len(row.Keys) < 2 || row.Clicks <= 0 {
			continue
		}
		queries[row.Keys[1]] = append(queries[row.Keys[1]], SearchPageQuery{Query: row.Keys[0], Clicks: row.Clicks})
	}
	result := SearchPages{Range: dates, Pages: []SearchPage{}}
	for _, row := range pageRows {
		if len(row.Keys) == 0 || row.Clicks <= 0 {
			continue
		}
		page := SearchPage{Page: row.Keys[0], Clicks: row.Clicks, Impressions: row.Impressions, Position: row.Position, TopQueries: topQueries(queries[row.Keys[0]])}
		if key, ok := normalizePageKey(page.Page); ok {
			page.Visits = visits[key]
		}
		if page.Visits != nil {
			result.Matched++
		}
		result.Pages = append(result.Pages, page)
	}
	sort.SliceStable(result.Pages, func(i, j int) bool { return result.Pages[i].Clicks > result.Pages[j].Clicks })
	if len(result.Pages) > searchPagesLimit {
		result.Pages = result.Pages[:searchPagesLimit]
		result.Matched = 0
		for _, page := range result.Pages {
			if page.Visits != nil {
				result.Matched++
			}
		}
	}
	return result
}

func topQueries(rows []SearchPageQuery) []SearchPageQuery {
	sort.SliceStable(rows, func(i, j int) bool { return rows[i].Clicks > rows[j].Clicks })
	if len(rows) > searchPagesTopQueries {
		rows = rows[:searchPagesTopQueries]
	}
	if rows == nil {
		return []SearchPageQuery{}
	}
	return rows
}

// weighted merges two rates by their session counts.
func weighted(rate, sessions, addRate, addSessions float64) float64 {
	if sessions+addSessions == 0 {
		return 0
	}
	return (rate*sessions + addRate*addSessions) / (sessions + addSessions)
}

func (d Deps) searchPages(w http.ResponseWriter, r *http.Request) {
	if d.Service == nil {
		httpx.WriteError(w, http.StatusServiceUnavailable, "ga4_unavailable", "Google Analytics reporting is not set up on this server.")
		return
	}
	if _, ok := auth.UserFromContext(r.Context()); !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "unauthenticated", "Sign in to continue.")
		return
	}
	organizationID, ok := auth.ProjectOrganizationFromContext(r.Context())
	if !ok {
		d.Logger.ErrorContext(r.Context(), "GA4 search pages request without project organization")
		httpx.WriteError(w, http.StatusInternalServerError, "internal", "Something went wrong. Please try again.")
		return
	}
	var input ExplorerDates
	if err := decodeRequest(w, r, &input); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid_request", "The request must be a single JSON object with valid non-null fields.")
		return
	}
	result, err := d.Service.GetSearchPages(r.Context(), d.SearchConsole, organizationID, r.PathValue("projectId"), input)
	if err != nil {
		writeError(d.Logger, w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, result)
}
