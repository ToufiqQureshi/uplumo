package contenteditor

import (
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

// importedPage is the editable text of a published page.
type importedPage struct {
	Title           string
	MetaDescription string
	Markdown        string
}

// skipped elements never hold the article: navigation, chrome and code.
var skipped = map[atom.Atom]bool{
	atom.Script: true, atom.Style: true, atom.Noscript: true, atom.Template: true,
	atom.Nav: true, atom.Header: true, atom.Footer: true, atom.Aside: true,
	atom.Form: true, atom.Button: true, atom.Svg: true, atom.Iframe: true,
	atom.Select: true, atom.Video: true, atom.Audio: true, atom.Canvas: true,
}

// pageToMarkdown keeps the page's title, headings, paragraphs, lists, quotes,
// links and images, in the Markdown the editor stores. An image keeps its
// original address (made absolute) and its place in the text; the file itself
// is not copied. It reads the <main> or <article> element when the page has one.
func pageToMarkdown(document, pageURL string) importedPage {
	root, err := html.Parse(strings.NewReader(document))
	if err != nil {
		return importedPage{}
	}
	base, _ := url.Parse(pageURL)
	var page importedPage
	var h1 string
	walk(root, func(n *html.Node) bool {
		switch n.DataAtom {
		case atom.Title:
			if page.Title == "" {
				page.Title = text(n)
			}
		case atom.Meta:
			if strings.EqualFold(attr(n, "name"), "description") && page.MetaDescription == "" {
				page.MetaDescription = strings.TrimSpace(attr(n, "content"))
			}
		case atom.H1:
			if h1 == "" {
				h1 = text(n)
			}
		}
		return true
	})
	if h1 != "" {
		page.Title = h1
	}
	body := find(root, atom.Main)
	if body == nil {
		body = find(root, atom.Article)
	}
	if body == nil {
		body = find(root, atom.Body)
	}
	if body == nil {
		return page
	}
	w := markdownWriter{base: base, title: page.Title}
	w.block(body)
	page.Markdown = dropLeadingChrome(strings.TrimSpace(w.out.String()), page.MetaDescription, base)
	return page
}

// chromeScanBlocks is how many blocks at the top of a page are checked for
// breadcrumbs, the description line and the byline.
const chromeScanBlocks = 4

var (
	// markdownLink matches one [text](address) link as the writer prints it.
	markdownLink = regexp.MustCompile(`\[(?:\\.|[^\]\\])*\]\(([^)\s]*)\)`)
	// minutesRead matches "9 min read", "12 minute read".
	minutesRead  = regexp.MustCompile(`(?i)\b\d+\s*(?:min|mins|minute|minutes)\b\.?\s*read\b`)
	yearInText   = regexp.MustCompile(`\b(?:19|20)\d{2}\b`)
	crumbBetween = strings.NewReplacer("\\", "", "/", "", ">", "", "›", "", "»", "", "|", "", "·", "", "•", "", "→", "", "-", "", ":", "")
)

// dropLeadingChrome removes what a page prints above its article that is not
// the article: a breadcrumb (links that lead to the page's parent sections),
// the description line the page repeats from its meta description (it has its
// own field in the draft), and a short byline with a date and "min read". Only
// the first few blocks are looked at and the scan stops at the first heading,
// image or list, so real text is never taken for chrome.
func dropLeadingChrome(markdown, description string, page *url.URL) string {
	blocks := strings.Split(markdown, "\n\n")
	var kept []string
	for i, block := range blocks {
		if i >= chromeScanBlocks || startsContent(block) {
			kept = append(kept, blocks[i:]...)
			break
		}
		if isBreadcrumb(block, page) || sameText(block, description) || isByline(block) {
			continue
		}
		kept = append(kept, block)
	}
	return strings.TrimSpace(strings.Join(kept, "\n\n"))
}

// startsContent is true for blocks that are already the article's body.
func startsContent(block string) bool {
	return strings.HasPrefix(block, "#") || strings.HasPrefix(block, "![") || strings.HasPrefix(block, "- ") || strings.HasPrefix(block, "> ")
}

// isBreadcrumb is true for a block made only of links, each to a section
// above this page ("Home / Blog"), with at most separators between them.
func isBreadcrumb(block string, page *url.URL) bool {
	links := markdownLink.FindAllStringSubmatch(block, -1)
	if len(links) == 0 || len(links) > 6 || strings.TrimSpace(crumbBetween.Replace(markdownLink.ReplaceAllString(block, ""))) != "" {
		return false
	}
	for _, l := range links {
		if !isAncestor(l[1], page) {
			return false
		}
	}
	return true
}

// isAncestor says whether href is the site's home or a section the page sits in.
func isAncestor(href string, page *url.URL) bool {
	u, err := url.Parse(href)
	if err != nil || page == nil || u.Host == "" {
		return false
	}
	host := func(h string) string { return strings.TrimPrefix(strings.ToLower(h), "www.") }
	if host(u.Host) != host(page.Host) {
		return false
	}
	path := strings.TrimSuffix(u.Path, "/")
	return path == "" || strings.HasPrefix(page.Path, path+"/")
}

// sameText compares a block with the meta description, ignoring case, spacing
// and the backslashes the writer adds.
func sameText(block, description string) bool {
	clean := func(s string) string {
		return strings.ToLower(strings.Join(strings.Fields(strings.ReplaceAll(s, `\`, "")), " "))
	}
	return description != "" && clean(block) == clean(description)
}

// isByline is true for one short line that carries a date and "min read".
func isByline(block string) bool {
	return utf8.RuneCountInString(block) <= 160 && !strings.Contains(block, "\n") && minutesRead.MatchString(block) && yearInText.MatchString(block)
}

type markdownWriter struct {
	out   strings.Builder
	base  *url.URL
	title string
	// titleSkipped drops the first H1 when it repeats the title field.
	titleSkipped bool
	images       int
}

func (w *markdownWriter) paragraph(s string) {
	s = strings.TrimSpace(s)
	if s == "" {
		return
	}
	w.out.WriteString(s)
	w.out.WriteString("\n\n")
}

// inlineAtoms are elements that sit inside a line of text.
var inlineAtoms = map[atom.Atom]bool{
	atom.A: true, atom.Abbr: true, atom.B: true, atom.Br: true, atom.Cite: true,
	atom.Code: true, atom.Em: true, atom.I: true, atom.Label: true, atom.Mark: true,
	atom.Q: true, atom.S: true, atom.Small: true, atom.Span: true, atom.Strong: true,
	atom.Sub: true, atom.Sup: true, atom.Time: true, atom.U: true,
	atom.Img: true, atom.Picture: true,
}

func (w *markdownWriter) block(n *html.Node) {
	// run collects text and inline elements between blocks, so a <div> of
	// text keeps its links and emphasis on one line.
	var run []*html.Node
	flush := func() {
		w.paragraph(escapeLineStart(w.inlineNodes(run)))
		run = run[:0]
	}
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		if c.Type == html.TextNode || (c.Type == html.ElementNode && inlineAtoms[c.DataAtom]) {
			run = append(run, c)
			continue
		}
		if c.Type != html.ElementNode || skipped[c.DataAtom] {
			continue
		}
		flush()
		switch c.DataAtom {
		case atom.H1, atom.H2, atom.H3, atom.H4, atom.H5, atom.H6:
			if c.DataAtom == atom.H1 && !w.titleSkipped && text(c) == w.title {
				w.titleSkipped = true
				continue
			}
			level := int(c.DataAtom.String()[1] - '0')
			// The draft's title is its H1, so body headings start at H2.
			w.paragraph(strings.Repeat("#", max(level, 2)) + " " + w.inline(c))
		case atom.P:
			w.paragraph(escapeLineStart(w.inline(c)))
		case atom.Ul, atom.Ol:
			w.list(c, c.DataAtom == atom.Ol)
		case atom.Blockquote:
			if quote := w.inline(c); quote != "" {
				w.paragraph("> " + quote)
			}
		case atom.Figure:
			w.figure(c)
		case atom.Hr:
		default:
			w.block(c)
		}
	}
	flush()
}

func (w *markdownWriter) list(n *html.Node, ordered bool) {
	i := 0
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		if c.DataAtom != atom.Li {
			continue
		}
		item := w.inline(c)
		if item == "" {
			continue
		}
		i++
		marker := "- "
		if ordered {
			marker = strconv.Itoa(i) + ". "
		}
		w.out.WriteString(marker + item + "\n")
	}
	if i > 0 {
		w.out.WriteString("\n")
	}
}

// inline renders a block's text with bold, italics and links kept.
func (w *markdownWriter) inline(n *html.Node) string {
	var nodes []*html.Node
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		nodes = append(nodes, c)
	}
	return w.inlineNodes(nodes)
}

func (w *markdownWriter) inlineNodes(nodes []*html.Node) string {
	var b strings.Builder
	for _, c := range nodes {
		w.writeInline(&b, c)
	}
	return collapse(b.String())
}

func (w *markdownWriter) writeInline(b *strings.Builder, c *html.Node) {
	switch {
	case c.Type == html.TextNode:
		b.WriteString(markdownEscaper.Replace(c.Data))
	case c.Type != html.ElementNode || skipped[c.DataAtom]:
	case c.DataAtom == atom.Br:
		b.WriteString(" ")
	case c.DataAtom == atom.Img || c.DataAtom == atom.Picture:
		if image := w.image(c); image != "" {
			b.WriteString(" " + image + " ")
		}
	case c.DataAtom == atom.Strong || c.DataAtom == atom.B:
		if t := strings.TrimSpace(w.inline(c)); t != "" {
			b.WriteString(" **" + t + "** ")
		}
	case c.DataAtom == atom.Em || c.DataAtom == atom.I:
		if t := strings.TrimSpace(w.inline(c)); t != "" {
			b.WriteString(" *" + t + "* ")
		}
	case c.DataAtom == atom.A:
		t := strings.TrimSpace(w.inline(c))
		href := w.link(attr(c, "href"))
		if t != "" && href != "" {
			b.WriteString(" [" + t + "](" + href + ") ")
		} else {
			b.WriteString(" " + t + " ")
		}
	case c.DataAtom == atom.Ul || c.DataAtom == atom.Ol:
		// A nested list reads as part of its item.
		b.WriteString(" " + w.inline(c) + " ")
	default:
		for gc := c.FirstChild; gc != nil; gc = gc.NextSibling {
			w.writeInline(b, gc)
		}
	}
}

// markdownEscaper keeps page text literal: a "*" or "<" the page shows must
// not become emphasis or an HTML tag in the editor.
var markdownEscaper = strings.NewReplacer(
	`\`, `\\`, "`", "\\`", "*", `\*`, "_", `\_`, "[", `\[`, "]", `\]`, "<", `\<`, ">", `\>`,
)

// escapeLineStart stops a paragraph that starts like "# ", "- " or "1. "
// from turning into a heading or list.
func escapeLineStart(s string) string {
	if s == "" {
		return s
	}
	switch s[0] {
	case '#', '-', '+', '=':
		return `\` + s
	}
	digits := len(s) - len(strings.TrimLeft(s, "0123456789"))
	if digits > 0 && digits < len(s) && (s[digits] == '.' || s[digits] == ')') {
		return s[:digits] + `\` + s[digits:]
	}
	return s
}

// link makes an href absolute; non-web links are dropped.
func (w *markdownWriter) link(href string) string {
	href = strings.TrimSpace(href)
	if href == "" || strings.HasPrefix(href, "#") {
		return ""
	}
	u, err := url.Parse(href)
	if err != nil {
		return ""
	}
	if w.base != nil {
		u = w.base.ResolveReference(u)
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return ""
	}
	return strings.NewReplacer("(", "%28", ")", "%29", " ", "%20").Replace(u.String())
}

func walk(n *html.Node, visit func(*html.Node) bool) {
	if n.Type == html.ElementNode && !visit(n) {
		return
	}
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		walk(c, visit)
	}
}

func find(n *html.Node, a atom.Atom) *html.Node {
	var found *html.Node
	walk(n, func(n *html.Node) bool {
		if found == nil && n.DataAtom == a {
			found = n
		}
		return found == nil
	})
	return found
}

func text(n *html.Node) string {
	var b strings.Builder
	var visit func(*html.Node)
	visit = func(n *html.Node) {
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			if c.Type == html.TextNode {
				b.WriteString(c.Data)
				b.WriteString(" ")
			} else if c.Type == html.ElementNode && !skipped[c.DataAtom] && c.DataAtom != atom.Img && c.DataAtom != atom.Picture {
				visit(c)
			}
		}
	}
	visit(n)
	return collapse(b.String())
}

func attr(n *html.Node, name string) string {
	for _, a := range n.Attr {
		if strings.EqualFold(a.Key, name) {
			return a.Val
		}
	}
	return ""
}

// collapse joins runs of whitespace and tidies spaces before punctuation.
func collapse(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	s = strings.NewReplacer(" .", ".", " ,", ",", " :", ":", " ;", ";", " ?", "?", " )", ")", "( ", "(").Replace(s)
	// " ![alt](src)" is an image, not a space before an exclamation mark.
	return spaceBeforeBang.ReplaceAllString(s, "!$1")
}

var spaceBeforeBang = regexp.MustCompile(` !($|[^\[])`)
