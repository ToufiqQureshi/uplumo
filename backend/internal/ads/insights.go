package ads

import (
	"context"
	"errors"
	"net/url"
	"slices"
	"sort"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
)

// SearchQuery is one Search Console query the site already appears for.
type SearchQuery struct {
	Query       string
	Clicks      float64
	Impressions float64
	CTR         float64
	Position    float64
}

// SearchConsole reads the project's search queries. It is a free Google
// read and only runs on a customer's click; nil when Search Console is not
// set up on this server.
type SearchConsole interface {
	Queries(ctx context.Context, org, project, startDate, endDate string) ([]SearchQuery, error)
}

// AudienceRow is one group of the project's website visitors with its
// converting key events.
type AudienceRow struct {
	Value     string
	Users     float64
	KeyEvents float64
}

// Audience reads the project's Google Analytics visitors by breakdown ("age"
// or "gender"). A free Google read, only on a click; nil when unavailable.
type Audience interface {
	Rows(ctx context.Context, project, breakdown string) ([]AudienceRow, error)
}

// KeywordInsight is what the project's own data says about one keyword.
type KeywordInsight struct {
	Keyword string   `json:"keyword"`
	Sources []string `json:"sources"`
	// Position is where the site ranks now on Google (organic); nil when no
	// stored data covers the keyword.
	Position       *float64 `json:"position"`
	PositionSource string   `json:"positionSource,omitempty"`
	Clicks         *float64 `json:"clicks,omitempty"`
	Impressions    *float64 `json:"impressions,omitempty"`
	// Flag is already_free (ranks 1 to 3), ads_can_fill (ranks 11 or lower,
	// or is tracked but does not rank) or empty.
	Flag string `json:"flag"`
	// EstimatedSavingsUsd is the Search Console clicks times the keyword's
	// stored typical Google CPC; only set when both are real numbers.
	EstimatedSavingsUsd *float64 `json:"estimatedSavingsUsd,omitempty"`
}

// KeywordInsights answers the Keywords step.
type KeywordInsights struct {
	SearchConsole bool             `json:"searchConsole"`
	Checked       []KeywordInsight `json:"checked"`
	Suggestions   []KeywordInsight `json:"suggestions"`
}

type tracked struct {
	position *int
	cpc      *float64
}

const (
	flagFree = "already_free"
	flagFill = "ads_can_fill"
	// maxSuggestions bounds the keyword ideas one click returns.
	maxSuggestions = 30
)

// adKeyword is whether text is a keyword Google Ads accepts: letters,
// digits, spaces, hyphens and apostrophes, up to 10 words and 80 characters.
func adKeyword(text string) bool {
	if text == "" || utf8.RuneCountInString(text) > 80 || len(strings.Fields(text)) > 10 {
		return false
	}
	for _, r := range text {
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != ' ' && r != '-' && r != '\'' {
			return false
		}
	}
	return true
}

func normalizeKeyword(text string) string {
	return strings.ToLower(strings.Join(strings.Fields(text), " "))
}

func flagFor(position *float64, trackedNotRanking bool) string {
	switch {
	case position != nil && *position <= 3:
		return flagFree
	case position != nil && *position > 10, position == nil && trackedNotRanking:
		return flagFill
	}
	return ""
}

// trackedKeywords reads the newest stored rank of every keyword the project
// tracks. Nothing is checked or bought here.
func (r Repository) trackedKeywords(ctx context.Context, project string) (map[string]tracked, error) {
	rows, err := r.DB.Query(ctx, `SELECT DISTINCT ON (lower(k.keyword)) lower(k.keyword), s.position, k.cpc
		FROM go_rank_tracking_configs c
		JOIN go_rank_tracking_keywords k ON k.config_id = c.id
		LEFT JOIN go_rank_snapshots s ON s.tracking_keyword_id = k.id
		WHERE c.project_id = $1 AND s.id IS NOT NULL
		ORDER BY lower(k.keyword), s.checked_at DESC`, project)
	if err != nil {
		return nil, err
	}
	type row struct {
		keyword string
		tracked
	}
	list, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (row, error) {
		var v row
		return v, r.Scan(&v.keyword, &v.position, &v.cpc)
	})
	if err != nil {
		return nil, err
	}
	out := make(map[string]tracked, len(list))
	for _, v := range list {
		out[normalizeKeyword(v.keyword)] = v.tracked
	}
	return out, nil
}

func (r Repository) savedKeywords(ctx context.Context, project string) ([]string, error) {
	rows, err := r.DB.Query(ctx, `SELECT keyword FROM go_saved_keywords WHERE project_id = $1 ORDER BY created_at DESC LIMIT 100`, project)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

// KeywordInsights compares keywords the customer typed, and suggests more,
// using only the project's stored rank checks, saved keywords and (when it is
// connected) Search Console. It spends no Google Ads requests and no credits.
func (s Service) KeywordInsights(ctx context.Context, scope Scope, typed []string) (KeywordInsights, error) {
	out := KeywordInsights{Checked: []KeywordInsight{}, Suggestions: []KeywordInsight{}}
	rank, err := s.Repo.trackedKeywords(ctx, scope.Project)
	if err != nil {
		return out, err
	}
	saved, err := s.Repo.savedKeywords(ctx, scope.Project)
	if err != nil {
		return out, err
	}
	search := map[string]SearchQuery{}
	if s.Search != nil {
		end := time.Now().UTC().AddDate(0, 0, -3)
		rows, err := s.Search.Queries(ctx, scope.Organization, scope.Project, end.AddDate(0, 0, -27).Format(time.DateOnly), end.Format(time.DateOnly))
		if err == nil {
			out.SearchConsole = true
			for _, row := range rows {
				search[normalizeKeyword(row.Query)] = row
			}
		}
	}
	insight := func(keyword string) KeywordInsight {
		key := normalizeKeyword(keyword)
		in := KeywordInsight{Keyword: keyword, Sources: []string{}}
		t, isTracked := rank[key]
		q, inSearch := search[key]
		if isTracked {
			in.Sources = append(in.Sources, "tracked")
		}
		if inSearch {
			in.Sources = append(in.Sources, "search_console")
			in.Clicks, in.Impressions = &q.Clicks, &q.Impressions
		}
		switch {
		case isTracked && t.position != nil:
			p := float64(*t.position)
			in.Position, in.PositionSource = &p, "tracked"
		case inSearch:
			p := q.Position
			in.Position, in.PositionSource = &p, "search_console"
		}
		in.Flag = flagFor(in.Position, isTracked && t.position == nil)
		if in.Flag == flagFree && in.Clicks != nil && *in.Clicks > 0 && isTracked && t.cpc != nil && *t.cpc > 0 {
			saving := *in.Clicks * *t.cpc
			in.EstimatedSavingsUsd = &saving
		}
		return in
	}
	seen := map[string]bool{}
	for _, word := range typed {
		key := normalizeKeyword(word)
		if key == "" || seen[key] || len(seen) >= 100 {
			continue
		}
		seen[key] = true
		out.Checked = append(out.Checked, insight(word))
	}
	candidates := map[string]KeywordInsight{}
	add := func(keyword, source string) {
		key := normalizeKeyword(keyword)
		if seen[key] || !adKeyword(key) {
			return
		}
		in := insight(key)
		if in.Flag == flagFree {
			return // already gets free clicks
		}
		if existing, ok := candidates[key]; ok {
			in = existing
		}
		if !slices.Contains(in.Sources, source) {
			in.Sources = append(in.Sources, source)
		}
		candidates[key] = in
	}
	for key, q := range search {
		if q.Impressions >= 30 && (q.Position > 10 || q.CTR < 0.02) {
			add(key, "search_console")
		}
	}
	for key, t := range rank {
		if t.position == nil || *t.position > 10 {
			add(key, "tracked")
		}
	}
	for _, word := range saved {
		add(word, "saved")
	}
	for _, in := range candidates {
		out.Suggestions = append(out.Suggestions, in)
	}
	impressions := func(in KeywordInsight) float64 {
		if in.Impressions == nil {
			return 0
		}
		return *in.Impressions
	}
	sort.Slice(out.Suggestions, func(i, j int) bool {
		a, b := out.Suggestions[i], out.Suggestions[j]
		if impressions(a) != impressions(b) {
			return impressions(a) > impressions(b)
		}
		return a.Keyword < b.Keyword
	})
	if len(out.Suggestions) > maxSuggestions {
		out.Suggestions = out.Suggestions[:maxSuggestions]
	}
	return out, nil
}

// LandingIssue is one problem the latest site audit found on the page.
type LandingIssue struct {
	Type     string `json:"type"`
	Severity string `json:"severity"`
}

// LandingCheck is the latest stored site audit of one exact URL. Found is
// false when no audit covered it; nothing is audited here.
type LandingCheck struct {
	Found              bool           `json:"found"`
	AuditedAt          *time.Time     `json:"auditedAt,omitempty"`
	StatusCode         *int           `json:"statusCode,omitempty"`
	Broken             bool           `json:"broken"`
	MobileScore        *int           `json:"mobileScore,omitempty"`
	MissingTitle       bool           `json:"missingTitle"`
	MissingDescription bool           `json:"missingDescription"`
	Issues             []LandingIssue `json:"issues"`
}

// LandingCheck reads the newest completed audit of the project that covers
// page, exactly as written.
func (r Repository) LandingCheck(ctx context.Context, scope Scope, page string) (LandingCheck, error) {
	out := LandingCheck{Issues: []LandingIssue{}}
	u, err := url.Parse(page)
	if err != nil || u.Scheme != "https" || len(page) > 2048 {
		return out, InputError("Enter the full https:// address of the page.")
	}
	var pageID, auditID, fetchClass string
	var title, description string
	err = r.DB.QueryRow(ctx, `SELECT p.id, p.audit_id, p.status_code, coalesce(p.title,''), coalesce(p.meta_description,''), p.fetch_class, a.completed_at
		FROM go_audit_pages p JOIN go_audits a ON a.id = p.audit_id
		JOIN projects pr ON pr.id = a.project_id
		WHERE a.project_id = $1 AND pr.organization_id = $2 AND a.status = 'completed' AND p.url = $3
		ORDER BY a.started_at DESC LIMIT 1`, scope.Project, scope.Organization, page).
		Scan(&pageID, &auditID, &out.StatusCode, &title, &description, &fetchClass, &out.AuditedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return out, nil
	}
	if err != nil {
		return out, err
	}
	out.Found = true
	out.Broken = fetchClass != "ok" || out.StatusCode == nil || *out.StatusCode >= 400
	out.MissingTitle, out.MissingDescription = strings.TrimSpace(title) == "", strings.TrimSpace(description) == ""
	err = r.DB.QueryRow(ctx, `SELECT performance_score FROM go_audit_lighthouse_results
		WHERE audit_id = $1 AND page_id = $2 AND strategy = 'mobile' AND error_message IS NULL AND performance_score IS NOT NULL LIMIT 1`, auditID, pageID).Scan(&out.MobileScore)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return out, err
	}
	rows, err := r.DB.Query(ctx, `SELECT issue_type, severity FROM go_audit_issues WHERE audit_id = $1 AND page_url = $2
		AND severity IN ('critical','warning') ORDER BY CASE severity WHEN 'critical' THEN 0 ELSE 1 END, issue_type LIMIT 20`, auditID, page)
	if err != nil {
		return out, err
	}
	out.Issues, err = pgx.CollectRows(rows, pgx.RowToStructByPos[LandingIssue])
	if out.Issues == nil {
		out.Issues = []LandingIssue{}
	}
	return out, err
}

// AudienceChoice is one demographic value with what the project's visitors did.
type AudienceChoice struct {
	Value     string  `json:"value"`
	Label     string  `json:"label"`
	Users     float64 `json:"users"`
	KeyEvents float64 `json:"keyEvents"`
	Suggested bool    `json:"suggested"`
}

// CountryShare is the share of the project's recent visitors from one country.
type CountryShare struct {
	Code  string  `json:"code"`
	Share float64 `json:"share"`
}

// AudienceSuggestions come from the project's own visitors; each list is
// empty when the data behind it is missing or too thin.
type AudienceSuggestions struct {
	Analytics bool             `json:"analytics"`
	Countries []CountryShare   `json:"countries"`
	Ages      []AudienceChoice `json:"ages"`
	Genders   []AudienceChoice `json:"genders"`
}

var ageLabels = map[string][2]string{
	"18-24": {"AGE_RANGE_18_24", "18 to 24"}, "25-34": {"AGE_RANGE_25_34", "25 to 34"}, "35-44": {"AGE_RANGE_35_44", "35 to 44"},
	"45-54": {"AGE_RANGE_45_54", "45 to 54"}, "55-64": {"AGE_RANGE_55_64", "55 to 64"}, "65+": {"AGE_RANGE_65_UP", "65 and over"},
}

var genderLabels = map[string][2]string{"female": {"FEMALE", "Women"}, "male": {"MALE", "Men"}}

// minKeyEvents is how many key events a demographic report needs before it
// is allowed to suggest anything; fewer are noise.
const minKeyEvents = 10

func choices(rows []AudienceRow, labels map[string][2]string) []AudienceChoice {
	var total float64
	out := []AudienceChoice{}
	for _, row := range rows {
		if _, ok := labels[strings.ToLower(row.Value)]; ok {
			total += row.KeyEvents
		}
	}
	if total < minKeyEvents {
		return out
	}
	for _, row := range rows {
		label, ok := labels[strings.ToLower(row.Value)]
		if !ok {
			continue
		}
		out = append(out, AudienceChoice{Value: label[0], Label: label[1], Users: row.Users, KeyEvents: row.KeyEvents, Suggested: row.KeyEvents > 0})
	}
	slices.SortFunc(out, func(a, b AudienceChoice) int { return strings.Compare(a.Value, b.Value) })
	return out
}

// AudienceSuggestions reads who visits and converts on the project's site:
// countries from Uplumo Analytics (stored), ages and genders from Google
// Analytics (a free Google read, on this click only).
func (s Service) AudienceSuggestions(ctx context.Context, scope Scope) (AudienceSuggestions, error) {
	out := AudienceSuggestions{Countries: []CountryShare{}, Ages: []AudienceChoice{}, Genders: []AudienceChoice{}}
	rows, err := s.Repo.DB.Query(ctx, `SELECT e.country_code, count(DISTINCT e.visitor_hash)
		FROM go_analytics_events e JOIN go_analytics_sites a ON a.id = e.site_id
		WHERE a.project_id = $1 AND e.occurred_at >= now() - interval '30 days' AND coalesce(e.country_code,'') <> ''
		GROUP BY 1 ORDER BY 2 DESC, 1 LIMIT 5`, scope.Project)
	if err != nil {
		return out, err
	}
	type count struct {
		code string
		n    int64
	}
	counts, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (count, error) {
		var c count
		return c, r.Scan(&c.code, &c.n)
	})
	if err != nil {
		return out, err
	}
	var total int64
	for _, c := range counts {
		total += c.n
	}
	if total >= 20 {
		for _, c := range counts {
			out.Countries = append(out.Countries, CountryShare{Code: c.code, Share: float64(c.n) / float64(total)})
		}
	}
	if s.Audience != nil {
		if rows, err := s.Audience.Rows(ctx, scope.Project, "age"); err == nil {
			out.Analytics = true
			out.Ages = choices(rows, ageLabels)
		}
		if rows, err := s.Audience.Rows(ctx, scope.Project, "gender"); err == nil {
			out.Analytics = true
			out.Genders = choices(rows, genderLabels)
		}
	}
	return out, nil
}

// PageLeads are the lead actions on the campaign's landing page. Uplumo
// Analytics stores no ad click id and the ads carry no campaign tag, so these
// are all leads on that page, not leads the campaign is known to have caused.
type PageLeads struct {
	Path     string `json:"path"`
	Leads    int64  `json:"leads"`
	Visitors int64  `json:"visitors"`
	Days     int    `json:"days"`
}

// pageLeads counts the lead actions the owner chose in Uplumo Analytics on
// path in the last 30 days; nil when the project has no site or no chosen
// lead actions.
func (r Repository) pageLeads(ctx context.Context, project, landing string) (*PageLeads, error) {
	u, err := url.Parse(landing)
	if err != nil {
		return nil, nil //nolint:nilerr // a landing page that does not parse has no page to count leads on
	}
	path := u.EscapedPath()
	if path == "" {
		path = "/"
	}
	out := PageLeads{Path: path, Days: 30}
	var configured bool
	err = r.DB.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM go_analytics_lead_events l JOIN go_analytics_sites s ON s.id = l.site_id WHERE s.project_id = $1)`, project).Scan(&configured)
	if err != nil || !configured {
		return nil, err
	}
	err = r.DB.QueryRow(ctx, `SELECT count(*), count(DISTINCT c.visitor_hash)
		FROM go_analytics_custom_events c JOIN go_analytics_sites s ON s.id = c.site_id
		JOIN go_analytics_lead_events l ON l.site_id = s.id AND l.name = c.name
		WHERE s.project_id = $1 AND c.path = $2 AND c.occurred_at >= now() - interval '30 days'`, project, path).Scan(&out.Leads, &out.Visitors)
	if err != nil {
		return nil, err
	}
	return &out, nil
}
