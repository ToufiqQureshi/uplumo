package websites

import "testing"

func TestSameSite(t *testing.T) {
	for _, tc := range []struct {
		a, b string
		want bool
	}{
		{"uplumo.com", "uplumo.com", true},
		{"uplumo.com", "www.uplumo.com", true},
		{"https://blog.uplumo.com/post", "UPLUMO.COM.", true},
		{"shop.example.co.uk", "www.example.co.uk", true},
		{"example.co.uk", "other.co.uk", false},
		{"uplumo.com", "caliwmace.pl", false},
		{"uplumo.com", "uplumo.com.evil.example", false},
		{"münchen.de", "www.münchen.de", true},
		{"", "", false},
		{"localhost", "localhost", false},
	} {
		if got := SameSite(tc.a, tc.b); got != tc.want {
			t.Errorf("SameSite(%q, %q) = %v, want %v", tc.a, tc.b, got, tc.want)
		}
	}
}
