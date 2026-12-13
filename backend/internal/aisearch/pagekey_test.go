package aisearch

import "testing"

// A page AI cited must not show again under "pages AI read but did not cite"
// just because the cited link carries tracking or a different spelling.
func TestPageKeyMatchesOnePageSpelledTwoWays(t *testing.T) {
	same := [][2]string{
		{"https://acme.com/guide?utm_source=chatgpt.com", "https://acme.com/guide"},
		{"https://www.acme.com/guide/", "https://acme.com/guide"},
		{"https://ACME.com/guide#top", "https://acme.com/guide"},
		{"https://shop.example/item?id=1&utm_source=chatgpt.com&utm_medium=x", "https://shop.example/item?id=1"},
		{"https://docs.example/गाइड?utm_source=chatgpt.com", "https://docs.example/गाइड"},
		{"https://acme.com/?utm_source=chatgpt.com", "https://acme.com"},
	}
	for _, c := range same {
		if pageKey(c[0]) != pageKey(c[1]) {
			t.Errorf("pageKey(%q) = %q, pageKey(%q) = %q: want one page", c[0], pageKey(c[0]), c[1], pageKey(c[1]))
		}
	}
	different := [][2]string{
		{"https://shop.example/item?id=1", "https://shop.example/item?id=2"},
		{"https://acme.com/Guide", "https://acme.com/guide"},
		{"https://acme.com/guide", "https://blog.acme.com/guide"},
		{"http://acme.com/guide", "https://acme.com/other"},
	}
	for _, c := range different {
		if pageKey(c[0]) == pageKey(c[1]) {
			t.Errorf("pageKey(%q) == pageKey(%q) = %q: want two pages", c[0], c[1], pageKey(c[0]))
		}
	}
	if pageKey("") != "" || pageKey("::not a url") != "::not a url" {
		t.Errorf("pageKey kept no fallback for an address it cannot parse")
	}
}
