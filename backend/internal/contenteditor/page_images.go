package contenteditor

import (
	"strconv"
	"strings"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

// maxImportImages bounds the images one import keeps, so a gallery page cannot
// fill the draft with pictures.
const maxImportImages = 100

// lazySources are the attributes lazy-loading scripts keep the real address
// in, while src holds a placeholder.
var lazySources = []string{"data-src", "data-lazy-src", "data-original", "data-lazy"}

// altEscaper keeps an alt text from closing the Markdown image early.
var altEscaper = strings.NewReplacer("[", "(", "]", ")", `\`, "")

// figure writes a figure's images, then its caption as an italic line.
func (w *markdownWriter) figure(n *html.Node) {
	var caption string
	walk(n, func(c *html.Node) bool {
		switch c.DataAtom {
		case atom.Figcaption:
			caption = w.inline(c)
			return false
		case atom.Img, atom.Picture:
			w.paragraph(w.image(c))
			return false
		}
		return true
	})
	if caption != "" {
		w.paragraph("*" + caption + "*")
	}
}

// image returns the Markdown for an <img> or <picture>, or "" when it is a
// tracking pixel, an inline data: image or has no usable address.
func (w *markdownWriter) image(n *html.Node) string {
	img := n
	if n.DataAtom == atom.Picture {
		if img = find(n, atom.Img); img == nil {
			return ""
		}
	}
	if w.images >= maxImportImages || tinyImage(img) {
		return ""
	}
	src := w.link(bestImageSource(n, img))
	// "sprite.svg#icon" points at one symbol of an icon sheet, not a picture.
	if src == "" || strings.Contains(src, ".svg#") {
		return ""
	}
	w.images++
	return "![" + altEscaper.Replace(collapse(attr(img, "alt"))) + "](" + src + ")"
}

// bestImageSource prefers a lazy-load address over a placeholder src, then
// the widest srcset candidate, then the <picture> sources.
func bestImageSource(n, img *html.Node) string {
	for _, name := range lazySources {
		if lazy := strings.TrimSpace(attr(img, name)); lazy != "" && !strings.HasPrefix(lazy, "data:") {
			return lazy
		}
	}
	if src := strings.TrimSpace(attr(img, "src")); src != "" && !strings.HasPrefix(src, "data:") {
		return src
	}
	for _, set := range []string{attr(img, "srcset"), attr(img, "data-srcset")} {
		if best := widestCandidate(set); best != "" {
			return best
		}
	}
	if n.DataAtom == atom.Picture {
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			if c.DataAtom != atom.Source {
				continue
			}
			for _, set := range []string{attr(c, "srcset"), attr(c, "data-srcset")} {
				if best := widestCandidate(set); best != "" {
					return best
				}
			}
		}
	}
	return ""
}

// widestCandidate picks the largest entry of a srcset ("a.jpg 480w, b.jpg 800w"
// or "a.jpg 1x, b.jpg 2x"); an entry with no descriptor counts as the smallest.
func widestCandidate(srcset string) string {
	best, bestSize := "", -1.0
	for entry := range strings.SplitSeq(srcset, ",") {
		fields := strings.Fields(entry)
		if len(fields) == 0 || strings.HasPrefix(fields[0], "data:") {
			continue
		}
		size := 0.0
		if len(fields) > 1 {
			size, _ = strconv.ParseFloat(strings.TrimRight(fields[1], "wx"), 64)
		}
		if size > bestSize {
			best, bestSize = fields[0], size
		}
	}
	return best
}

// tinyImage is a tracking pixel: declared 1 pixel wide or high.
func tinyImage(img *html.Node) bool {
	for _, name := range []string{"width", "height"} {
		raw := strings.TrimSuffix(strings.TrimSpace(attr(img, name)), "px")
		if value, err := strconv.Atoi(raw); err == nil && value <= 1 {
			return true
		}
	}
	return false
}
