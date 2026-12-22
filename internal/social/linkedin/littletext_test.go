package linkedin

import (
	"context"
	"testing"

	"github.com/kittithon-p/dream-social/internal/social"
)

func TestLittleText(t *testing.T) {
	for in, want := range map[string]string{
		"โปร (พิเศษ) *วันนี้*":               `โปร \(พิเศษ\) \*วันนี้\*`,
		"snake_case a|b {x} [y] <z> ~ @c \\": `snake\_case a\|b \{x\} \[y\] \<z\> \~ \@c \\`,
		"#ติวเข้ม #dek_70\n(#tcas)":          "{hashtag|\\#|ติวเข้ม} {hashtag|\\#|dek\\_70}\n\\({hashtag|\\#|tcas}\\)",
		"ดู https://a.example/x_y#frag C# #": `ดู https://a.example/x\_y\#frag C\# \#`,
	} {
		got := littleText(in)
		if got != want {
			t.Errorf("littleText(%q) = %q, want %q", in, got, want)
		}
		if back := plainText(got); back != in {
			t.Errorf("plainText(%q) = %q, want %q", got, back, in)
		}
	}
}

func TestCommentaryIsSentEscaped(t *testing.T) {
	s, p := setup(t)
	s.On("POST", "/rest/posts", created)
	r := req(social.FormatText, nil)
	r.Caption = "ราคา (พิเศษ) #tcas"
	if _, err := p.Publish(context.Background(), cred(), r); err != nil {
		t.Fatal(err)
	}
	got := s.Last("POST", "/rest/posts").JSON(t)["commentary"].(string)
	if got != `ราคา \(พิเศษ\) {hashtag|\#|tcas}` {
		t.Fatal(got)
	}
}
