package httpx

import "testing"

func TestCleanText(t *testing.T) {
	for _, c := range []struct {
		in   string
		max  int
		want string
	}{{"a\x00b", 10, "ab"}, {"a\xff\xfeb", 10, "a\uFFFDb"}, {"กข", 4, "ก"}, {"abc", 2, "ab"}, {"ก", 1, ""}} {
		if got := CleanText(c.in, c.max); got != c.want {
			t.Errorf("CleanText(%q, %d) = %q, want %q", c.in, c.max, got, c.want)
		}
	}
}
