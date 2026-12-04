package contenteditor

import (
	"context"
	"strings"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

// maxPageHeadings bounds the headings read from one page.
const maxPageHeadings = 80

// Headings reads the H2 to H4 headings of a page on the project's own site,
// free: the server fetches it through the same SSRF-guarded client and rules
// as an import (the page must be on domain). It saves nothing.
func (p *PageImporter) Headings(ctx context.Context, pageURL, domain string) ([]string, error) {
	page, err := siteURL(pageURL, domain)
	if err != nil {
		return nil, err
	}
	document, _, err := p.fetch(ctx, page, domain)
	if err != nil {
		return nil, ErrImportUnreadable
	}
	root, err := html.Parse(strings.NewReader(document))
	if err != nil {
		return nil, ErrImportUnreadable
	}
	headings := []string{}
	seen := map[string]bool{}
	walk(root, func(n *html.Node) bool {
		switch n.DataAtom {
		case atom.Nav, atom.Footer, atom.Script, atom.Style:
			return false
		case atom.H2, atom.H3, atom.H4:
			if t := text(n); t != "" && !seen[strings.ToLower(t)] && len(headings) < maxPageHeadings {
				seen[strings.ToLower(t)] = true
				headings = append(headings, t)
			}
		}
		return true
	})
	return headings, nil
}
