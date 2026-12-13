package contenteditor

import (
	"cmp"
	"encoding/json"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"
)

// Limits for what a brief keeps from the SERP page itself. The SERP call is
// already paid for, so this data costs nothing extra to read.
const (
	briefMaxOverviewRunes  = 6_000
	briefMaxReferences     = 20
	briefMaxReferenceRunes = 500
	briefMaxOverviewTerms  = 12
	briefMaxRelated        = 12
	briefMaxRelatedRunes   = 200
	briefMaxSnippetRunes   = 2_000
	briefMaxFieldRunes     = 1_000
)

// BriefAIOverview is Google's AI Overview for the brief's search: its text,
// the pages it cites with the passage it took from each, and the phrases it
// uses. CitesYou is set per request from the project's own domain.
type BriefAIOverview struct {
	Text       string           `json:"text"`
	References []BriefReference `json:"references"`
	Terms      []string         `json:"terms"`
	CitesYou   bool             `json:"citesYou"`
}

// BriefReference is one page Google's AI Overview cites.
type BriefReference struct {
	URL    string `json:"url"`
	Domain string `json:"domain"`
	Title  string `json:"title"`
	Text   string `json:"text"`
}

// BriefSnippet is Google's featured snippet. Format is "table" when Google
// shows a table, "list" when its text has three or more lines, otherwise
// "paragraph". The list rule reads the text DataForSEO returns, so it is a
// strong hint, not proof of how Google drew it.
type BriefSnippet struct {
	URL    string `json:"url"`
	Domain string `json:"domain"`
	Title  string `json:"title"`
	Text   string `json:"text"`
	Format string `json:"format"`
}

// briefSERPFeatures are the result types worth telling a writer about: each
// says what kind of content Google shows for the search.
var briefSERPFeatures = []string{
	"ai_overview", "featured_snippet", "people_also_ask", "video", "short_videos",
	"images", "discussions_and_forums", "perspectives", "top_stories",
	"local_pack", "shopping", "popular_products", "knowledge_graph", "recipes",
	"scholarly_articles",
}

var (
	overviewLink = regexp.MustCompile(`!?\[([^\]]*)\]\([^)]*\)`)
	bareURL      = regexp.MustCompile(`https?://\S+`)
)

type serpReference struct {
	URL    string `json:"url"`
	Domain string `json:"domain"`
	Title  string `json:"title"`
	Source string `json:"source"`
	Text   string `json:"text"`
}

type serpItem struct {
	Type        string          `json:"type"`
	URL         string          `json:"url"`
	Domain      string          `json:"domain"`
	Title       string          `json:"title"`
	Featured    string          `json:"featured_title"`
	Description string          `json:"description"`
	Markdown    string          `json:"markdown"`
	Table       json.RawMessage `json:"table"`
	References  []serpReference `json:"references"`
	Items       json.RawMessage `json:"items"`
}

// serpExtras is the SERP data beyond organic results and People also ask.
type serpExtras struct {
	overview *BriefAIOverview
	snippet  *BriefSnippet
	related  []string
	features []string
}

// readSERPExtras reads the AI Overview, featured snippet, related searches
// and result types from one SERP result. Anything in an unexpected shape is
// left out; it never fails the paid brief.
func readSERPExtras(value json.RawMessage, keyword string) serpExtras {
	var result struct {
		ItemTypes []string   `json:"item_types"`
		Items     []serpItem `json:"items"`
	}
	if json.Unmarshal(value, &result) != nil {
		return serpExtras{}
	}
	var extras serpExtras
	for _, feature := range briefSERPFeatures {
		if slices.Contains(result.ItemTypes, feature) {
			extras.features = append(extras.features, feature)
		}
	}
	for _, item := range result.Items {
		switch item.Type {
		case "ai_overview":
			if extras.overview == nil {
				extras.overview = readAIOverview(item, keyword)
			}
		case "featured_snippet":
			if extras.snippet == nil {
				extras.snippet = readSnippet(item)
			}
		case "related_searches":
			var related []string
			if json.Unmarshal(item.Items, &related) == nil {
				for _, search := range related {
					search = strings.Join(strings.Fields(search), " ")
					if search != "" && utf8.RuneCountInString(search) <= briefMaxRelatedRunes && !slices.Contains(extras.related, search) && len(extras.related) < briefMaxRelated {
						extras.related = append(extras.related, search)
					}
				}
			}
		}
	}
	return extras
}

// readAIOverview joins the overview's text and its references: its own, its
// elements' and, for expanded elements, their components'. An overview that
// only loads asynchronously and was not loaded has no text and is left out.
func readAIOverview(item serpItem, keyword string) *BriefAIOverview {
	var elements []struct {
		Markdown   string          `json:"markdown"`
		Text       string          `json:"text"`
		References []serpReference `json:"references"`
		Components []struct {
			Markdown   string          `json:"markdown"`
			Text       string          `json:"text"`
			References []serpReference `json:"references"`
		} `json:"components"`
	}
	_ = json.Unmarshal(item.Items, &elements) // An odd shape keeps the top-level text.
	text := item.Markdown
	refs := slices.Clone(item.References)
	var parts []string
	for _, element := range elements {
		parts = append(parts, firstNonEmpty(element.Markdown, element.Text))
		refs = append(refs, element.References...)
		for _, component := range element.Components {
			parts = append(parts, firstNonEmpty(component.Markdown, component.Text))
			refs = append(refs, component.References...)
		}
	}
	if strings.TrimSpace(text) == "" {
		text = strings.Join(parts, "\n\n")
	}
	text = truncateRunes(plainOverviewText(text), briefMaxOverviewRunes)
	if text == "" {
		return nil
	}
	overview := &BriefAIOverview{Text: text, References: []BriefReference{}, Terms: overviewTerms(text, keyword)}
	seen := map[string]bool{}
	for _, ref := range refs {
		host := hostFromURL(ref.URL)
		if isGoogleRedirect(host, ref.URL) {
			continue // An unresolved redirect would name google.com, not the cited site.
		}
		key := pageKey(ref.URL)
		if host == "" || seen[key] || len(overview.References) == briefMaxReferences {
			continue
		}
		seen[key] = true
		overview.References = append(overview.References, BriefReference{
			URL:    ref.URL,
			Domain: host,
			Title:  truncateRunes(strings.TrimSpace(firstNonEmpty(ref.Title, ref.Source)), briefMaxFieldRunes),
			Text:   truncateRunes(strings.TrimSpace(ref.Text), briefMaxReferenceRunes),
		})
	}
	return overview
}

// plainOverviewText keeps link text and drops link targets and bare URLs:
// the editor shows the overview as plain text, never as rendered Markdown.
func plainOverviewText(text string) string {
	text = overviewLink.ReplaceAllString(text, "$1")
	text = bareURL.ReplaceAllString(text, "")
	lines := strings.Split(text, "\n")
	out := lines[:0]
	for _, line := range lines {
		line = strings.TrimRight(line, " \t")
		if line == "" && (len(out) == 0 || out[len(out)-1] == "") {
			continue
		}
		out = append(out, line)
	}
	return strings.TrimSpace(strings.Join(out, "\n"))
}

// overviewTerms lists the phrases the AI Overview uses that the target topic
// itself does not already cover: two-word phrases first, single words only
// when used at least twice and not already inside a chosen phrase.
func overviewTerms(text, keyword string) []string {
	topic := map[string]bool{}
	for _, word := range briefWords(keyword) {
		topic[word] = true
	}
	type candidate struct {
		phrase string
		count  int
		words  int
	}
	var candidates []candidate
	for phrase, count := range briefPhraseCounts(text) {
		parts := strings.Fields(phrase)
		if !slices.ContainsFunc(parts, func(word string) bool { return !topic[word] }) {
			continue // Only the topic's own words: topic placement checks those.
		}
		if len(parts) == 1 && count < 2 {
			continue
		}
		candidates = append(candidates, candidate{phrase, count, len(parts)})
	}
	slices.SortFunc(candidates, func(a, b candidate) int {
		return cmp.Or(cmp.Compare(b.words, a.words), cmp.Compare(b.count, a.count), cmp.Compare(a.phrase, b.phrase))
	})
	terms := []string{}
	for _, c := range candidates {
		if len(terms) == briefMaxOverviewTerms {
			break
		}
		if c.words == 1 && slices.ContainsFunc(terms, func(term string) bool { return slices.Contains(strings.Fields(term), c.phrase) }) {
			continue
		}
		terms = append(terms, c.phrase)
	}
	return terms
}

func readSnippet(item serpItem) *BriefSnippet {
	host := hostFromURL(item.URL)
	if host == "" {
		return nil
	}
	snippet := &BriefSnippet{
		URL:    item.URL,
		Domain: host,
		Title:  truncateRunes(strings.TrimSpace(firstNonEmpty(item.Featured, item.Title)), briefMaxFieldRunes),
		Text:   truncateRunes(strings.TrimSpace(item.Description), briefMaxSnippetRunes),
		Format: "paragraph",
	}
	var table struct {
		Content [][]string `json:"table_content"`
	}
	lines := 0
	for line := range strings.SplitSeq(snippet.Text, "\n") {
		if strings.TrimSpace(line) != "" {
			lines++
		}
	}
	switch {
	case json.Unmarshal(item.Table, &table) == nil && len(table.Content) > 0:
		snippet.Format = "table"
	case lines >= 3:
		snippet.Format = "list"
	}
	return snippet
}

// markCitedCompetitors flags the competitor pages the AI Overview cites. A
// trailing slash or "www." does not make a cited page look uncited.
func markCitedCompetitors(competitors []BriefCompetitor, overview *BriefAIOverview) {
	if overview == nil {
		return
	}
	cited := map[string]bool{}
	for _, ref := range overview.References {
		cited[pageKey(ref.URL)] = true
	}
	for i := range competitors {
		competitors[i].CitedByAI = cited[pageKey(competitors[i].URL)]
	}
}

func pageKey(link string) string {
	host := hostFromURL(link)
	if host == "" {
		return ""
	}
	rest := link[strings.Index(link, "://")+3:]
	path := ""
	if i := strings.IndexAny(rest, "/?#"); i >= 0 {
		path = rest[i:]
	}
	if i := strings.IndexAny(path, "?#"); i >= 0 {
		path = path[:i] // Google adds highlight fragments (#:~:text=) to citations.
	}
	return host + strings.TrimSuffix(path, "/")
}

func validateSERPExtras(result ContentBrief) bool {
	if o := result.AIOverview; o != nil {
		if o.Text == "" || utf8.RuneCountInString(o.Text) > briefMaxOverviewRunes || len(o.References) > briefMaxReferences || len(o.Terms) > briefMaxOverviewTerms {
			return false
		}
		for _, ref := range o.References {
			if hostFromURL(ref.URL) == "" || utf8.RuneCountInString(ref.Title) > briefMaxFieldRunes || utf8.RuneCountInString(ref.Text) > briefMaxReferenceRunes {
				return false
			}
		}
	}
	if s := result.FeaturedSnippet; s != nil && (hostFromURL(s.URL) == "" || utf8.RuneCountInString(s.Text) > briefMaxSnippetRunes || utf8.RuneCountInString(s.Title) > briefMaxFieldRunes || !slices.Contains([]string{"paragraph", "list", "table"}, s.Format)) {
		return false
	}
	if len(result.RelatedSearches) > briefMaxRelated || len(result.SERPFeatures) > len(briefSERPFeatures) {
		return false
	}
	for _, search := range result.RelatedSearches {
		if strings.TrimSpace(search) == "" || utf8.RuneCountInString(search) > briefMaxRelatedRunes {
			return false
		}
	}
	for _, feature := range result.SERPFeatures {
		if !slices.Contains(briefSERPFeatures, feature) {
			return false
		}
	}
	return true
}

// isGoogleRedirect reports a google.com/goto or /url link DataForSEO could
// not resolve to the real page.
func isGoogleRedirect(host, link string) bool {
	if host != "google.com" && !strings.HasPrefix(host, "google.") {
		return false
	}
	return strings.Contains(link, "/goto?") || strings.Contains(link, "/url?")
}
