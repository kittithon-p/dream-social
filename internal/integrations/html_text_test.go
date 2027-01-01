package integrations

import "testing"

// An article body from a CMS or a feed is the article: a section header, a pull quote or the source of a quotation
// is part of it. A whole web page also has a header, a side column and a footer of the site around the article.
func TestArticleBodyKeepsItsHeadersAndAsides(t *testing.T) {
	body := `<p>Intro.</p><header><h2>Section</h2></header><aside>Pull quote</aside><blockquote>Said<footer>Somchai</footer></blockquote><nav>Contents</nav><script>x()</script><p>Body.</p>`
	if got, want := htmlText(body), "Intro.\nSection\nPull quote\nSaid\nSomchai\nBody."; got != want {
		t.Errorf("article body = %q, want %q", got, want)
	}
}

func TestWholePageLeavesOutWhatIsAroundTheArticle(t *testing.T) {
	page := `<header>Site name</header><nav>Menu</nav><aside>Adverts</aside><p>Body.</p><footer>Copyright</footer>`
	if got := plainText(page, true); got != "Body." {
		t.Errorf("page = %q, want %q", got, "Body.")
	}
}
