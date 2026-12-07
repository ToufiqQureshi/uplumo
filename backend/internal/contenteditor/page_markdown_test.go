package contenteditor

import (
	neturl "net/url"
	"testing"
)

func TestPageToMarkdownKeepsTheTextExactly(t *testing.T) {
	for _, tc := range []struct{ name, html, want string }{
		{"escaped html example", `<p>Use &lt;strong&gt; for bold.</p>`, `Use \<strong\> for bold.`},
		{"literal markdown punctuation", `<p>Fields marked *required* or _new_ use [brackets] and a \ slash.</p>`,
			`Fields marked \*required\* or \_new\_ use \[brackets\] and a \\ slash.`},
		{"code ticks", "<p>Run `make`</p>", "Run \\`make\\`"},
		{"line that looks like a heading", `<p># 1 tip</p>`, `\# 1 tip`},
		{"line that looks like a list", `<p>- not a list</p><p>2026. A year</p><p>+ plus</p>`, "\\- not a list\n\n2026\\. A year\n\n\\+ plus"},
		{"line that looks like a quote", `<p>&gt; not a quote</p>`, `\> not a quote`},
		{"real formatting stays", `<p>A <strong>bold *star*</strong> and <a href="/x">a [link]</a>.</p>`,
			`A **bold \*star\*** and [a \[link\]](http://example.test/x).`},
		{"text in a div keeps its link", `<div>Read <a href="/guide">our guide</a> now.</div>`,
			`Read [our guide](http://example.test/guide) now.`},
		{"div text keeps bold and italics", `<div><span>Fast</span> <b>setup</b>, <em>no</em> fees</div>`, `Fast **setup**, *no* fees`},
		{"div mixes text runs and blocks", `<div>Intro <a href="/a">link</a><h2>Next</h2>Outro <i>here</i></div>`,
			"Intro [link](http://example.test/a)\n\n## Next\n\nOutro *here*"},
		{"title with markdown characters is still dropped once", `<h1>A * B</h1><p>x</p>`, `x`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := pageToMarkdown("<html><body><main>"+tc.html+"</main></body></html>", "http://example.test/page").Markdown
			if got != tc.want {
				t.Fatalf("got\n%s\nwant\n%s", got, tc.want)
			}
		})
	}
}

func TestPageToMarkdownDropsBreadcrumbDescriptionAndBylineAboveTheArticle(t *testing.T) {
	const url = "https://example.test/blog/best-crm"
	article := func(meta, head string) string {
		return `<html><head><meta name="description" content="` + meta + `"></head><body><main>` + head + `<div class="prose"><p><img src="/cover.webp" alt="cover"></p><p>The real first paragraph.</p><h2>Second part</h2><p>More text.</p></div></main></body></html>`
	}
	for _, tc := range []struct {
		name, html, want string
		description      string
	}{
		{"uplumo style blog header",
			article("How to pick a CRM for a small team.", `<p class="eyebrow"><a href="/blog">Blog</a></p><h1>Best CRM</h1><p class="lead">How to pick a CRM for a small team.</p><p class="meta">James · <time>5 December 2026</time> · 9 min read</p>`),
			"![cover](https://example.test/cover.webp)\n\nThe real first paragraph.\n\n## Second part\n\nMore text.", "How to pick a CRM for a small team."},
		{"two level breadcrumb",
			article("", `<p><a href="/">Home</a> / <a href="/blog/">Blog</a></p><h1>Best CRM</h1>`),
			"![cover](https://example.test/cover.webp)\n\nThe real first paragraph.\n\n## Second part\n\nMore text.", ""},
		{"breadcrumb inside nav lists still counts when printed as text",
			article("", `<div><a href="https://www.example.test/">Home</a> &gt; <a href="https://example.test/blog">Blog</a></div><h1>Best CRM</h1>`),
			"![cover](https://example.test/cover.webp)\n\nThe real first paragraph.\n\n## Second part\n\nMore text.", ""},
		{"unicode byline",
			article("", `<h1>Best CRM</h1><p>तौफ़ीक़ · 5 दिसंबर 2026 · 9 min read</p>`),
			"![cover](https://example.test/cover.webp)\n\nThe real first paragraph.\n\n## Second part\n\nMore text.", ""},
		{"no breadcrumb, nothing to drop",
			article("", `<h1>Best CRM</h1><p>Picking a CRM is hard, so start with the job it must do.</p>`),
			"Picking a CRM is hard, so start with the job it must do.\n\n![cover](https://example.test/cover.webp)\n\nThe real first paragraph.\n\n## Second part\n\nMore text.", ""},
		{"a link to another page is content, not a breadcrumb",
			article("", `<h1>Best CRM</h1><p><a href="/pricing">See our pricing</a></p>`),
			"[See our pricing](https://example.test/pricing)\n\n![cover](https://example.test/cover.webp)\n\nThe real first paragraph.\n\n## Second part\n\nMore text.", ""},
		{"a link to a look-alike host is not a breadcrumb",
			article("", `<h1>Best CRM</h1><p><a href="https://evil.test/blog">Blog</a></p>`),
			"[Blog](https://evil.test/blog)\n\n![cover](https://example.test/cover.webp)\n\nThe real first paragraph.\n\n## Second part\n\nMore text.", ""},
		{"a sentence that mentions min read without a date stays",
			article("", `<h1>Best CRM</h1><p>This is a 5 min read.</p>`),
			"This is a 5 min read.\n\n![cover](https://example.test/cover.webp)\n\nThe real first paragraph.\n\n## Second part\n\nMore text.", ""},
		{"a description that differs from the meta stays",
			article("A different summary.", `<h1>Best CRM</h1><p>Our own opening paragraph.</p>`),
			"Our own opening paragraph.\n\n![cover](https://example.test/cover.webp)\n\nThe real first paragraph.\n\n## Second part\n\nMore text.", "A different summary."},
		{"a byline-looking line after the first heading stays",
			`<html><body><main><h1>Best CRM</h1><h2>Notes</h2><p>Updated 2026 · 5 min read</p></main></body></html>`,
			"## Notes\n\nUpdated 2026 · 5 min read", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			page := pageToMarkdown(tc.html, url)
			if page.Markdown != tc.want || page.MetaDescription != tc.description {
				t.Fatalf("got\n%s\nwant\n%s\nmeta %q", page.Markdown, tc.want, page.MetaDescription)
			}
		})
	}
}

func TestDropLeadingChromeNeverEmptiesARealPage(t *testing.T) {
	page, _ := neturl.Parse("https://example.test/blog/post")
	for in, want := range map[string]string{
		"":                                  "",
		"[Blog](https://example.test/blog)": "",
		"[Blog](https://example.test/blog)\n\nOnly paragraph.": "Only paragraph.",
		"[Home](/)": "[Home](/)", // a relative link cannot be shown to lead above the page
	} {
		if got := dropLeadingChrome(in, "", page); got != want {
			t.Errorf("dropLeadingChrome(%q) = %q, want %q", in, got, want)
		}
	}
}
