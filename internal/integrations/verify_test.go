package integrations

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strconv"
	"testing"
	"time"
)

func sign(secret, msg string) string {
	m := hmac.New(sha256.New, []byte(secret))
	m.Write([]byte(msg))
	return hex.EncodeToString(m.Sum(nil))
}

func TestVerifyGhost(t *testing.T) {
	now := time.Now()
	body := `{"post":{}}`
	header := func(secret string, at time.Time) string {
		ts := strconv.FormatInt(at.UnixMilli(), 10)
		return "sha256=" + sign(secret, body+ts) + ", t=" + ts
	}
	keys := [][]byte{[]byte("new"), []byte("old")}
	for name, c := range map[string]struct {
		header string
		want   error
	}{
		"current secret":  {header("new", now), nil},
		"previous secret": {header("old", now), nil},
		"wrong secret":    {header("x", now), errBadSignature},
		"too old":         {header("new", now.Add(-6*time.Minute)), errStaleSignature},
		"future":          {header("new", now.Add(6*time.Minute)), errStaleSignature},
		"no header":       {"", errBadSignature},
		"body only mac":   {"sha256=" + sign("new", body) + ", t=" + strconv.FormatInt(now.UnixMilli(), 10), errBadSignature},
	} {
		if err := verifyGhost(c.header, []byte(body), keys, now); !errors.Is(err, c.want) {
			t.Errorf("%s: %v, want %v", name, err, c.want)
		}
	}
}

func TestVerifyGeneric(t *testing.T) {
	now := time.Now()
	ts := strconv.FormatInt(now.Unix(), 10)
	good := "t=" + ts + ",v1=" + sign("s", ts+".body")
	keys := [][]byte{[]byte("s")}
	if _, err := verifyGeneric(good, []byte("body"), keys, now); err != nil {
		t.Fatal(err)
	}
	if _, err := verifyGeneric(good, []byte("bodY"), keys, now); !errors.Is(err, errBadSignature) {
		t.Errorf("tampered body: %v", err)
	}
	if _, err := verifyGeneric(good, []byte("body"), keys, now.Add(10*time.Minute)); !errors.Is(err, errStaleSignature) {
		t.Errorf("stale: %v", err)
	}
	if _, err := verifyGeneric("t=abc,v1=00", []byte("body"), keys, now); err == nil {
		t.Error("bad timestamp accepted")
	}
}

func TestParseFeedAndHTMLText(t *testing.T) {
	rss := `<?xml version="1.0" encoding="UTF-8"?><rss version="2.0" xmlns:content="http://purl.org/rss/1.0/modules/content/"><channel>
<item><title>ข่าว TCAS รอบ 1</title><link>https://example.com/a</link><guid>g1</guid><pubDate>Mon, 02 Jan 2026 10:00:00 +0700</pubDate>
<description>สรุป</description><content:encoded><![CDATA[<p>เนื้อหา</p><script>x()</script>]]></content:encoded><category>TCAS</category></item></channel></rss>`
	items, err := parseFeed([]byte(rss))
	if err != nil || len(items) != 1 {
		t.Fatalf("rss: %v %d", err, len(items))
	}
	if it := items[0]; it.ExternalID != "g1" || it.Body != "เนื้อหา" || it.PublishedAt == nil || it.Tags[0] != "TCAS" {
		t.Fatalf("rss item = %+v", it)
	}
	atom := `<feed xmlns="http://www.w3.org/2005/Atom"><entry><title>T</title><id>i1</id><link rel="alternate" href="https://example.com/b"/><updated>2026-01-02T00:00:00Z</updated></entry></feed>`
	items, err = parseFeed([]byte(atom))
	if err != nil || len(items) != 1 || items[0].URL != "https://example.com/b" || items[0].UpdatedAt == nil {
		t.Fatalf("atom: %v %+v", err, items)
	}
	if _, err := parseFeed([]byte(`<html></html>`)); err == nil {
		t.Fatal("html accepted as a feed")
	}
}
