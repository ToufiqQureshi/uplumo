package analyst

import (
	"cmp"
	"fmt"
	"math"
	"net/url"
	"slices"
	"strings"
	"unicode/utf8"
)

// How many lines each part of a brief holds. The email has room for exactly
// these; more would bury the one thing worth doing.
const (
	maxActions = 3
	maxWins    = 3
	maxWatch   = 3
)

// changeShare is the relative change a number must move by before the
// headline calls it up or down rather than steady.
const changeShare = 0.10

// rankMoveMin is how many places a tracked keyword must move to be news.
const rankMoveMin = 3

// aiShareStep is how many points the share of AI answers naming the brand
// must move between two checks to be news; minAIAnswers is the fewest
// answers each check needs before a share means anything.
const (
	aiShareStep  = 0.05
	minAIAnswers = 5
)

// minActionImpact is the fewest clicks a month an action must be worth.
// Below two clicks a month it is noise, not a week's work.
const minActionImpact = 2.0

// Compose writes the brief from its inputs by rules. It reads nothing and
// calls nothing, so the same inputs always give the same brief.
func Compose(in Inputs) Brief {
	b := Brief{
		Week: in.Week, ProjectName: in.ProjectName, GeneratedAt: in.Now.UTC(),
		PeriodStart: in.Window.Start, PeriodEnd: in.Window.End, PrevStart: in.Window.PrevStart, PrevEnd: in.Window.PrevEnd,
		Numbers: []Number{}, Actions: []Item{}, Wins: []Item{}, Watch: []Item{},
		Sources: Sources{
			SearchConsole: in.Search != nil, Analytics: in.Site != nil, Rankings: in.Rankings != nil,
			Opportunities: in.HasOppRun, Audit: in.Audit != nil, AIVisibility: in.AI != nil,
		},
	}
	p := paths{project: in.ProjectID}
	b.Numbers = numbers(in)
	b.Actions = actions(in, p)
	b.Wins = wins(in, p)
	b.Watch = watch(in, p)
	b.Empty = len(b.Actions) == 0 && len(b.Wins) == 0 && len(b.Watch) == 0 && len(b.Numbers) == 0
	b.Headline = headline(in, b)
	return b
}

// paths are the Uplumo screens a brief links to.
type paths struct{ project string }

func (p paths) base() string          { return "/p/" + p.project }
func (p paths) fixIt() string         { return p.base() + "/fix-it" }
func (p paths) opportunities() string { return p.base() + "/search-performance?tab=opportunities" }
func (p paths) search() string        { return p.base() + "/search-performance" }

// page and query open Google Search filtered to one page or one search.
func (p paths) page(u string) string {
	return p.filtered(url.Values{"tab": {"pages"}, "pageText": {u}, "pageMatch": {"equals"}})
}

func (p paths) query(q string) string {
	return p.filtered(url.Values{"tab": {"queries"}, "queryText": {q}, "queryMatch": {"equals"}})
}

// queryPages opens the pages Google showed for one search: the pages that
// compete for it.
func (p paths) queryPages(q string) string {
	return p.filtered(url.Values{"tab": {"pages"}, "queryText": {q}, "queryMatch": {"equals"}})
}

// filtered writes spaces as %20: the screen's router does not read "+" as a
// space.
func (p paths) filtered(v url.Values) string {
	return p.search() + "?" + strings.ReplaceAll(v.Encode(), "+", "%20")
}
func (p paths) rankings() string { return p.base() + "/rank-tracking" }
func (p paths) audit() string    { return p.base() + "/audit" }
func (p paths) ai() string       { return p.base() + "/ai-visibility" }

func numbers(in Inputs) []Number {
	out := []Number{}
	if s := in.Search; s != nil {
		out = append(out,
			Number{Label: "Clicks from Google", Value: s.Now.Clicks, Previous: ptr(s.Before.Clicks), Source: "Search Console"},
			Number{Label: "Times shown on Google", Value: s.Now.Impressions, Previous: ptr(s.Before.Impressions), Source: "Search Console"},
		)
	}
	if s := in.Site; s != nil {
		if s.Sessions != nil {
			out = append(out, Number{Label: "Visits", Value: *s.Sessions, Previous: s.PrevSessions, Source: "Google Analytics"})
		}
		// Key events are shown only when the property records any: a zero
		// next to a zero says nothing.
		if s.KeyEvents != nil && (*s.KeyEvents > 0 || s.PrevKeyEvents != nil && *s.PrevKeyEvents > 0) {
			out = append(out, Number{Label: "Key events (leads, sign-ups, sales)", Value: *s.KeyEvents, Previous: s.PrevKeyEvents, Source: "Google Analytics"})
		}
	}
	if r := in.Rankings; r != nil && r.Tracked > 0 {
		out = append(out, Number{Label: "Keywords tracked", Value: float64(r.Tracked), Source: "Rank tracking"})
	}
	return out
}

// change is the relative change of now against before; ok is false when
// before is zero.
func change(now, before float64) (float64, bool) {
	if before <= 0 {
		return 0, false
	}
	return (now - before) / before, true
}

func headline(in Inputs, b Brief) string {
	if b.Empty {
		if !b.Sources.SearchConsole && !b.Sources.Analytics && !b.Sources.Rankings {
			return "Connect Google Search Console so " + Name + " has data to read for this website."
		}
		return "Nothing changed enough to report this week."
	}
	var lead string
	switch {
	case in.Search != nil:
		lead = trend("Clicks from Google", in.Search.Now.Clicks, in.Search.Before.Clicks)
	case in.Site != nil && in.Site.Sessions != nil && in.Site.PrevSessions != nil:
		lead = trend("Visits", *in.Site.Sessions, *in.Site.PrevSessions)
	}
	switch n := len(b.Actions); {
	case lead != "" && n > 0:
		return fmt.Sprintf("%s %s", lead, actionCount(n))
	case lead != "":
		return lead
	case n > 0:
		return actionCount(n)
	}
	return fmt.Sprintf("%d things worth knowing about this website this week.", len(b.Wins)+len(b.Watch))
}

func actionCount(n int) string {
	if n == 1 {
		return "One thing is worth doing this week."
	}
	return fmt.Sprintf("%s things are worth doing this week.", capitalize(spell(n)))
}

func trend(label string, now, before float64) string {
	share, ok := change(now, before)
	switch {
	case !ok && now > 0:
		return fmt.Sprintf("%s: %s in the last 28 days.", label, whole(now))
	case !ok:
		return ""
	case share >= changeShare:
		return fmt.Sprintf("%s are up %s on the 28 days before (%s, was %s).", label, percent(share), whole(now), whole(before))
	case share <= -changeShare:
		return fmt.Sprintf("%s are down %s on the 28 days before (%s, was %s).", label, percent(-share), whole(now), whole(before))
	}
	return fmt.Sprintf("%s held steady at %s.", label, whole(now))
}

// actions merges Search Console's top actions with the week's open
// opportunities, keeps one per page or search, and returns the most valuable.
func actions(in Inputs, p paths) []Item {
	var all []Item
	if in.Search != nil {
		for _, a := range in.Search.Actions {
			if item, ok := searchAction(a, p); ok {
				all = append(all, item)
			}
		}
	}
	for _, o := range in.Opportunities {
		if item, ok := opportunityAction(o, p); ok {
			all = append(all, item)
		}
	}
	slices.SortStableFunc(all, func(a, b Item) int { return cmp.Compare(b.Impact, a.Impact) })
	seen := map[string]bool{}
	out := []Item{}
	for _, item := range all {
		key := dedupeKey(item)
		if seen[key] || item.Impact < minActionImpact {
			continue
		}
		seen[key] = true
		out = append(out, item)
		if len(out) == maxActions {
			break
		}
	}
	return out
}

// dedupeKey is what "the same piece of work" means: the page when there is
// one, else the search.
func dedupeKey(item Item) string {
	if item.key != "" {
		return item.key
	}
	return item.Title
}

func searchAction(a SearchAction, p paths) (Item, bool) {
	page := shortPage(a.Page)
	monthly := a.Impact
	switch a.Kind {
	case "losing_page":
		detail := fmt.Sprintf("It got %s fewer click%s than in the 28 days before. Check what changed on the page and who now ranks above it.", whole(monthly), plural(int(math.Round(monthly))))
		if a.PrevPosition > 0 && a.Position-a.PrevPosition >= 1 {
			detail = fmt.Sprintf("Its average Google position fell from %.1f to %.1f, so it got %s fewer click%s than in the 28 days before. Check who now ranks above it and what changed on the page.", a.PrevPosition, a.Position, whole(monthly), plural(int(math.Round(monthly))))
		}
		return Item{Kind: KindLosingPage, key: a.Page, Title: "Win back clicks on " + page,
			Detail: detail, Path: p.page(a.Page), Impact: monthly}, page != ""
	case "decaying_page":
		detail := "Its clicks fell two periods in a row. Refresh the facts, dates and examples, then check its title still matches what people search."
		if len(a.Clicks) == 3 {
			detail = fmt.Sprintf("Its clicks fell two periods in a row (%s, then %s, now %s). Refresh the facts, dates and examples.", whole(a.Clicks[0]), whole(a.Clicks[1]), whole(a.Clicks[2]))
		}
		return Item{Kind: KindDecayingPage, key: a.Page, Title: "Refresh " + page, Detail: detail, Path: p.page(a.Page), Impact: monthly}, page != ""
	case "ctr_gap":
		return Item{Kind: KindCTRGap, key: a.Page, Title: fmt.Sprintf("Rewrite the Google title and description of %s", page),
			Detail: fmt.Sprintf("People searching %s see it but click it less than your other pages at that spot. About %s more clicks a month is possible.", quote(a.Subject), whole(monthly)),
			Path:   p.fixIt(), Impact: monthly}, page != "" && a.Subject != ""
	case "cannibalization":
		return Item{Kind: KindCannibalization, key: a.Subject, Title: fmt.Sprintf("Pick one page for %s", quote(a.Subject)),
			Detail: "Several of your pages compete for this search, so Google splits its clicks between them. Make one page the answer and link the others to it.",
			Path:   p.queryPages(a.Subject), Impact: monthly}, a.Subject != ""
	}
	return Item{}, false
}

func opportunityAction(o OpportunityItem, p paths) (Item, bool) {
	page := shortPage(o.Page)
	var title string
	switch o.Kind {
	case "striking_distance":
		title = fmt.Sprintf("Move %s onto page one", quote(o.Query))
	case "content_gap":
		title = fmt.Sprintf("Write a page for %s", quote(o.Query))
	case "weak_page", "ctr_gap":
		if page == "" {
			return Item{}, false
		}
		title = fmt.Sprintf("Improve %s for %s", page, quote(o.Query))
	case "decay":
		if page == "" {
			return Item{}, false
		}
		title = "Refresh " + page
	case "cannibalization":
		title = fmt.Sprintf("Pick one page for %s", quote(o.Query))
	default:
		// Free cards (dropped pages, other hosts) are warnings, not work
		// with a click value.
		return Item{}, false
	}
	if o.Query == "" && o.Kind != "decay" {
		return Item{}, false
	}
	detail := ""
	if len(o.Steps) > 0 {
		detail = o.Steps[0]
	}
	key := o.Page
	if key == "" || o.Kind == "content_gap" || o.Kind == "cannibalization" || o.Kind == "striking_distance" {
		key = cmp.Or(o.Query, o.Page)
	}
	return Item{Kind: KindOpportunity, key: key, Title: title, Detail: detail, Path: p.opportunities(), Impact: o.Impact}, true
}

func wins(in Inputs, p paths) []Item {
	out := []Item{}
	if s := in.Site; s != nil && s.KeyEvents != nil && s.PrevKeyEvents != nil {
		if share, ok := change(*s.KeyEvents, *s.PrevKeyEvents); ok && share >= changeShare {
			out = append(out, Item{Kind: KindTrafficUp, Title: fmt.Sprintf("Key events are up %s", percent(share)),
				Detail: fmt.Sprintf("%s in the last 28 days, against %s the 28 days before.", whole(*s.KeyEvents), whole(*s.PrevKeyEvents)), Path: p.search()})
		}
	}
	if s := in.Search; s != nil {
		for _, g := range s.Gains {
			if g.Clicks-g.PrevClicks < 1 || g.Query == "" {
				continue
			}
			out = append(out, Item{Kind: KindSearchGain, Title: fmt.Sprintf("%s more clicks from the search %s", whole(g.Clicks-g.PrevClicks), quote(g.Query)),
				Detail: fmt.Sprintf("%s clicks in the last 28 days, up from %s.", whole(g.Clicks), whole(g.PrevClicks)), Path: p.query(g.Query)})
			if len(out) >= 2 {
				break
			}
		}
	}
	if r := in.Rankings; r != nil {
		for _, m := range r.Up {
			if m.To == nil {
				continue
			}
			out = append(out, Item{Kind: KindRankUp, Title: fmt.Sprintf("Up to #%d on Google for %s", *m.To, quote(m.Keyword)),
				Detail: "Up from " + position(m.From) + ".", Path: p.rankings()})
		}
		if len(r.AICited) > 0 {
			out = append(out, Item{Kind: KindAIOverviewCited, Title: fmt.Sprintf("Google's AI Overview cites you for %s", listQuoted(r.AICited, 2)),
				Detail: "Being a cited source in the AI answer keeps you visible above the blue links.", Path: p.rankings()})
		}
	}
	if item, ok := aiNamedChange(in.AI, p); ok && item.Kind == KindAINamedUp {
		out = append(out, item)
	}
	return capItems(out, maxWins)
}

// aiNamedChange compares the share of AI answers naming the brand between
// the last two checks. Small checks and small moves are not news.
func aiNamedChange(a *AIData, p paths) (Item, bool) {
	if a == nil || a.Before == nil || a.Answered < minAIAnswers || a.Before.Answered < minAIAnswers {
		return Item{}, false
	}
	now := float64(a.Named) / float64(a.Answered)
	before := float64(a.Before.Named) / float64(a.Before.Answered)
	detail := fmt.Sprintf("%d of %d answers named you in the latest AI visibility check, against %d of %d the check before.", a.Named, a.Answered, a.Before.Named, a.Before.Answered)
	switch {
	case now-before >= aiShareStep:
		return Item{Kind: KindAINamedUp, Title: fmt.Sprintf("AI names you in %s of answers, up from %s", percent(now), percent(before)), Detail: detail, Path: p.ai()}, true
	case before-now >= aiShareStep:
		return Item{Kind: KindAINamedDown, Title: fmt.Sprintf("AI names you in %s of answers, down from %s", percent(now), percent(before)), Detail: detail, Path: p.ai()}, true
	}
	return Item{}, false
}

func watch(in Inputs, p paths) []Item {
	out := []Item{}
	if s := in.Search; s != nil {
		if share, ok := change(s.Now.Clicks, s.Before.Clicks); ok && share <= -changeShare && len(s.Actions) == 0 {
			out = append(out, Item{Kind: KindTrafficDown, Title: fmt.Sprintf("Clicks from Google fell %s", percent(-share)),
				Detail: "No single page explains it, so check Google Search for the searches that lost clicks.", Path: p.search()})
		}
	}
	if r := in.Rankings; r != nil {
		if len(r.AIMissed) > 0 {
			m := r.AIMissed[0]
			detail := "Google's AI Overview answers this search without citing you."
			if len(m.Domains) > 0 {
				detail = fmt.Sprintf("Google's AI Overview cites %s, not you. A clear, direct answer on your page gives it a reason to cite you.", strings.Join(m.Domains, ", "))
			}
			out = append(out, Item{Kind: KindAIOverviewMiss, Title: fmt.Sprintf("Not cited in the AI Overview for %s", quote(m.Keyword)), Detail: detail, Path: p.rankings()})
		}
		for _, m := range r.Down {
			out = append(out, Item{Kind: KindRankDown, Title: fmt.Sprintf("Down to %s on Google for %s", position(m.To), quote(m.Keyword)),
				Detail: "Down from " + position(m.From) + ". Check who now ranks above you.", Path: p.rankings()})
		}
	}
	if item, ok := aiNamedChange(in.AI, p); ok && item.Kind == KindAINamedDown {
		out = append(out, item)
	}
	if a := in.AI; a != nil && len(a.Gaps) > 0 {
		g := a.Gaps[0]
		out = append(out, Item{Kind: KindAISourceGap, Title: fmt.Sprintf("AI cites %s, not you, in %d answer%s", g.Site, g.Answers, plural(g.Answers)),
			Detail: "Open the page AI read there. Get your business on it, or publish a page that answers the same question better.", Path: p.ai()})
	}
	if a := in.Audit; a != nil && a.Critical > 0 && len(a.Issues) > 0 {
		top := a.Issues[0]
		out = append(out, Item{Kind: KindAuditIssue, Title: fmt.Sprintf("%d critical site audit issue%s", a.Critical, plural(a.Critical)),
			Detail: fmt.Sprintf("The most common is %s, on %d page%s.", strings.ToLower(top.Title), top.Pages, plural(top.Pages)), Path: p.audit()})
	}
	return capItems(out, maxWatch)
}

func capItems(items []Item, limit int) []Item {
	if len(items) > limit {
		return items[:limit]
	}
	return items
}

// shortPage is a page's path, or the whole address when it has none. The
// email shows paths: the site is already in the subject.
func shortPage(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return truncate(raw, 80)
	}
	path := u.EscapedPath()
	if unescaped, err := url.PathUnescape(path); err == nil {
		path = unescaped
	}
	if path == "" || path == "/" {
		return "your home page"
	}
	return truncate(path, 80)
}

func quote(s string) string { return "“" + truncate(strings.TrimSpace(s), 80) + "”" }

func listQuoted(items []string, limit int) string {
	shown := make([]string, 0, limit)
	for _, item := range items[:min(len(items), limit)] {
		shown = append(shown, quote(item))
	}
	text := strings.Join(shown, " and ")
	if extra := len(items) - len(shown); extra > 0 {
		text += fmt.Sprintf(" and %d more", extra)
	}
	return text
}

func truncate(s string, limit int) string {
	if utf8.RuneCountInString(s) <= limit {
		return s
	}
	return string([]rune(s)[:limit-1]) + "…"
}

func position(p *int) string {
	if p == nil {
		return "outside the checked results"
	}
	return fmt.Sprintf("#%d", *p)
}

func whole(v float64) string {
	n := int64(math.Round(v))
	s := fmt.Sprintf("%d", n)
	if n < 0 {
		return "-" + group(s[1:])
	}
	return group(s)
}

// group puts a comma between thousands.
func group(digits string) string {
	for i := len(digits) - 3; i > 0; i -= 3 {
		digits = digits[:i] + "," + digits[i:]
	}
	return digits
}

func percent(share float64) string { return fmt.Sprintf("%d%%", int(math.Round(share*100))) }

func plural(n int) string {
	if n == 1 {
		return ""
	}
	return "s"
}

var spelled = []string{"zero", "one", "two", "three", "four", "five"}

func spell(n int) string {
	if n >= 0 && n < len(spelled) {
		return spelled[n]
	}
	return fmt.Sprintf("%d", n)
}

func capitalize(s string) string {
	r, size := utf8.DecodeRuneInString(s)
	if size == 0 {
		return s
	}
	return strings.ToUpper(string(r)) + s[size:]
}

func ptr[T any](v T) *T { return &v }
