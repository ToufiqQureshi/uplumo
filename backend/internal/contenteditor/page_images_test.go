package contenteditor

import (
	"fmt"
	"strings"
	"testing"
)

func TestPageToMarkdownKeepsImagesInPlace(t *testing.T) {
	const base = "http://example.test/blog/page"
	for _, tc := range []struct{ name, html, want string }{
		{"relative src becomes absolute", `<p>Before</p><img src="/img/a.png" alt="Chart"><p>After</p>`,
			"Before\n\n![Chart](http://example.test/img/a.png)\n\nAfter"},
		{"relative to the page folder", `<img src="b.png" alt="B">`, "![B](http://example.test/blog/b.png)"},
		{"unicode alt text", `<img src="/a.png" alt="जूते की तस्वीर 🧪">`, "![जूते की तस्वीर 🧪](http://example.test/a.png)"},
		{"alt that could break the markdown", `<img src="/a.png" alt="a [b] \ c">`, "![a (b) c](http://example.test/a.png)"},
		{"no alt keeps the image", `<img src="/a.png">`, "![](http://example.test/a.png)"},
		{"lazy load beats a placeholder src", `<img src="data:image/gif;base64,R0lGOD" data-src="/real.jpg" alt="Real">`,
			"![Real](http://example.test/real.jpg)"},
		{"lazy attribute name variants", `<img src="/spacer.gif" data-lazy-src="/lazy.jpg" alt="L">`, "![L](http://example.test/lazy.jpg)"},
		{"srcset widest when src is empty", `<img srcset="/s.jpg 480w, /l.jpg 1200w, /m.jpg 800w" alt="S">`, "![S](http://example.test/l.jpg)"},
		{"srcset density descriptors", `<img data-srcset="/a.jpg 1x, /b.jpg 2x" alt="D">`, "![D](http://example.test/b.jpg)"},
		{"picture source when img has none", `<picture><source srcset="/p.webp 600w"><img alt="P"></picture>`, "![P](http://example.test/p.webp)"},
		{"picture uses img src when real", `<picture><source srcset="/p.webp"><img src="/p.jpg" alt="P"></picture>`, "![P](http://example.test/p.jpg)"},
		{"figure caption is italic under the image", `<figure><img src="/f.png" alt="F"><figcaption>Sales, <b>2026</b></figcaption></figure>`,
			"![F](http://example.test/f.png)\n\n*Sales, **2026***"},
		{"figure without caption", `<figure><img src="/f.png" alt="F"></figure>`, "![F](http://example.test/f.png)"},
		{"image inside a paragraph stays in the line", `<p>See <img src="/i.png" alt="icon"> here.</p>`, "See ![icon](http://example.test/i.png) here."},
		{"tracking pixel skipped", `<p>Text</p><img src="/t.gif" width="1" height="1">`, "Text"},
		{"pixel by one dimension", `<img src="/t.gif" width="1px" alt="">`, ""},
		{"data uri skipped", `<img src="data:image/png;base64,AAAA" alt="inline">`, ""},
		{"svg sprite reference skipped", `<img src="/icons.svg#cart" alt="cart">`, ""},
		{"svg element skipped", `<svg><use href="#cart"></use></svg><p>Text</p>`, "Text"},
		{"non web scheme skipped", `<img src="javascript:alert(1)" alt="x"><img src="ftp://x/y.png" alt="y">`, ""},
		{"no images", `<p>Just text.</p>`, "Just text."},
		{"parentheses in the address are encoded", `<img src="/a(1).png" alt="p">`, "![p](http://example.test/a%281%29.png)"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := pageToMarkdown("<html><body><main>"+tc.html+"</main></body></html>", base).Markdown
			if got != tc.want {
				t.Fatalf("got\n%q\nwant\n%q", got, tc.want)
			}
		})
	}
}

func TestPageToMarkdownImageLimits(t *testing.T) {
	var gallery strings.Builder
	for i := range maxImportImages + 25 {
		fmt.Fprintf(&gallery, `<img src="/g%d.jpg" alt="g%d">`, i, i)
	}
	got := pageToMarkdown("<html><body><main><p>Gallery</p>"+gallery.String()+"</main></body></html>", "http://example.test/").Markdown
	if n := strings.Count(got, "!["); n != maxImportImages {
		t.Fatalf("images kept = %d, want the cap %d", n, maxImportImages)
	}
	// A heading keeps its words and drops the picture inside it from its text.
	heading := pageToMarkdown(`<html><body><main><h2>Title <img src="/x.png" alt="logo"></h2></main></body></html>`, "http://example.test/").Markdown
	if !strings.HasPrefix(heading, "## Title") {
		t.Fatalf("heading = %q", heading)
	}
}
