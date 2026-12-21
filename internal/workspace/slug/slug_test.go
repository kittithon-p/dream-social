package slug

import "testing"

func TestMake(t *testing.T) {
	cases := map[string]string{"SunnyBooks": "sunnybooks", "Green4Living  Team!": "green4living-team", "--A--B--": "a-b"}
	for in, want := range cases {
		if got := Make(in); got != want {
			t.Errorf("Make(%q) = %q, want %q", in, got, want)
		}
	}
	if thai := Make("ทีมการตลาด"); !Valid(thai) || len(thai) != 9 {
		t.Fatalf("thai fallback slug %q", thai)
	}
	if WithSuffix("a", 0) != "a" || WithSuffix("a", 1) != "a-2" {
		t.Fatal("suffix")
	}
	for _, bad := range []string{"", "-a", "a-", "a--b", "A", "ก"} {
		if Valid(bad) {
			t.Errorf("%q should be invalid", bad)
		}
	}
}
