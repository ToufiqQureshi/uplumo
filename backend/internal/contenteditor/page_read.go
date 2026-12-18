package contenteditor

import (
	"context"
	"strings"
	"unicode/utf8"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

// maxPageExcerpt bounds the visible text kept from one page.
const maxPageExcerpt = 3000

// PageSummary is what GrowMy reads from one page of the website.
type PageSummary struct {
	URL         string   `json:"url"`
	Title       string   `json:"title"`
	Description string   `json:"description"`
	H1          []string `json:"h1"`
	Headings    []string `json:"headings"`
	Words       int      `json:"words"`
	// Excerpt is the start of the page's visible text.
	Excerpt string `json:"excerpt"`
}

// Read fetches one page of the project's own site, free, through the same
// SSRF-guarded client and rules as an import (the page must be on domain),
// and returns its title, description, headings and the start of its text.
// It saves nothing.
func (p *PageImporter) Read(ctx context.Context, pageURL, domain string) (PageSummary, error) {
	page, err := siteURL(pageURL, domain)
	if err != nil {
		return PageSummary{}, err
	}
	document, _, err := p.fetch(ctx, page, domain)
	if err != nil {
		return PageSummary{}, ErrImportUnreadable
	}
	root, err := html.Parse(strings.NewReader(document))
	if err != nil {
		return PageSummary{}, ErrImportUnreadable
	}
	out := PageSummary{URL: page, H1: []string{}, Headings: []string{}}
	walk(root, func(n *html.Node) bool {
		switch n.DataAtom {
		case atom.Script, atom.Style, atom.Noscript, atom.Template:
			return false
		case atom.Title:
			if out.Title == "" {
				out.Title = text(n)
			}
			return false
		case atom.Meta:
			if strings.EqualFold(attr(n, "name"), "description") && out.Description == "" {
				out.Description = strings.TrimSpace(attr(n, "content"))
			}
		case atom.H1:
			if t := text(n); t != "" {
				out.H1 = append(out.H1, t)
			}
		case atom.H2, atom.H3:
			if t := text(n); t != "" && len(out.Headings) < maxPageHeadings {
				out.Headings = append(out.Headings, t)
			}
		}
		return true
	})
	var visible string
	if b := find(root, atom.Body); b != nil {
		visible = text(b)
	}
	words := strings.Fields(visible)
	out.Words = len(words)
	excerpt := strings.Join(words, " ")
	if utf8.RuneCountInString(excerpt) > maxPageExcerpt {
		excerpt = string([]rune(excerpt)[:maxPageExcerpt]) + "…"
	}
	out.Excerpt = excerpt
	return out, nil
}
