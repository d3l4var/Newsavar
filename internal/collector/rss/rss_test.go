package rss

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestCollectItemsRequiresSourceImage(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/rss+xml")
		_, _ = w.Write([]byte(`<?xml version="1.0"?><rss xmlns:media="http://search.yahoo.com/mrss/"><channel>
            <item><guid>1</guid><link>https://x/1</link><title>A</title><description>B</description></item>
            <item><guid>2</guid><link>https://x/2</link><title>C</title><description>D</description><media:content url="https://x/img.jpg" type="image/jpeg" width="700" height="394"/><media:description>caption</media:description></item>
        </channel></rss>`))
	}))
	defer srv.Close()
	c, err := New(Config{Name: "test", FeedURL: srv.URL, AllowPrivateHosts: true})
	if err != nil {
		t.Fatal(err)
	}
	items, err := c.Collect(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 || items[0].ExternalID != "2" {
		t.Fatalf("unexpected items: %#v", items)
	}
	if items[0].Image.URL != "https://x/img.jpg" || items[0].Image.Caption != "caption" || items[0].Image.Width != 700 {
		t.Fatalf("unexpected source image: %#v", items[0].Image)
	}
}

// Feeds such as The Guardian and The Art Newspaper list small thumbnails
// first and the large image later; bestItemImage must pick the largest
// candidate or the 320x180 media validator rejects the item.
func TestCollectPrefersLargestImageCandidate(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/rss+xml")
		_, _ = w.Write([]byte(`<?xml version="1.0"?><rss xmlns:media="http://search.yahoo.com/mrss/"><channel>
            <item><guid>1</guid><link>https://x/1</link><title>A</title><description>B</description>
                <media:content url="https://x/main.jpg?width=140" medium="image" width="140"/>
                <media:content url="https://x/main.jpg?width=460" medium="image" width="460"/>
                <media:content url="https://x/main.jpg?width=700" medium="image" width="700"/>
                <media:credit scheme="urn:ebu">a photographer</media:credit>
            </item>
            <item><guid>2</guid><link>https://x/2</link><title>Splash</title><description>D</description>
                <enclosure url="https://x/small-300x171.jpg" type="image/jpeg"/>
                <media:content url="https://x/full.jpg" width="700" height="399" medium="image" type="image/jpeg"/>
            </item>
            <item><guid>3</guid><link>https://x/3</link><title>F24</title><description>D</description>
                <media:thumbnail url="https://x/thumb/w:1024/photo.jpg"/>
            </item>
        </channel></rss>`))
	}))
	defer srv.Close()
	c, err := New(Config{Name: "test", FeedURL: srv.URL, AllowPrivateHosts: true})
	if err != nil {
		t.Fatal(err)
	}
	items, err := c.Collect(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 3 {
		t.Fatalf("unexpected items: %#v", items)
	}
	one := items[0]
	if one.Image.URL != "https://x/main.jpg?width=700" || one.Image.Width != 700 {
		t.Fatalf("expected largest guardian-style image, got %#v", one.Image)
	}
	two := items[1]
	if two.Image.URL != "https://x/full.jpg" || two.Image.Width != 700 || two.Image.Height != 399 {
		t.Fatalf("expected large media:content over small enclosure, got %#v", two.Image)
	}
	three := items[2]
	if three.Image.URL != "https://x/thumb/w:1024/photo.jpg" || three.Image.Width != 1024 {
		t.Fatalf("expected width parsed from /w:1024/ URL, got %#v", three.Image)
	}
}

// Many feeds (STAT, SCMP, Skift, The Art Newspaper) emit pubDate with a
// numeric zone ("+0000"), which http.ParseTime rejects unless the zone is a
// named abbreviation; parseFeedTime must accept both forms.
func TestParseFeedTime(t *testing.T) {
	named, err := parseFeedTime("Wed, 02 Sep 2026 12:01:25 GMT")
	if err != nil || named.Year() != 2026 || named.Month() != time.September {
		t.Fatalf("named zone failed: %v %v", named, err)
	}
	numeric, err := parseFeedTime("Wed, 02 Sep 2026 12:01:25 +0000")
	if err != nil || numeric.Hour() != 12 {
		t.Fatalf("numeric zone failed: %v %v", numeric, err)
	}
	iso, err := parseFeedTime("2026-09-02T12:01:25Z")
	if err != nil || iso.Year() != 2026 {
		t.Fatalf("iso failed: %v %v", iso, err)
	}
	if _, err := parseFeedTime("not a date"); err == nil {
		t.Fatal("expected error for garbage input")
	}
}

// TestParseFeedWithLatin1Charset: feeds that declare ISO-8859-1 were rejected
// outright ("encoding ... declared but Decoder.CharsetReader is nil"), which was
// the single largest source of failed collector runs on this instance.
func TestParseFeedWithLatin1Charset(t *testing.T) {
	body := []byte("<?xml version=\"1.0\" encoding=\"ISO-8859-1\"?>\n" +
		"<rss version=\"2.0\" xmlns:media=\"http://search.yahoo.com/mrss/\"><channel><title>Caf\xe9</title>" +
		"<item><title>Cr\xe8me br\xfbl\xe9e</title><link>https://example.test/a</link>" +
		"<description>na\xefve</description>" +
		"<media:content url=\"https://example.test/i.jpg\" type=\"image/jpeg\" width=\"1200\" height=\"630\"/></item>" +
		"</channel></rss>")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/rss+xml; charset=ISO-8859-1")
		_, _ = w.Write(body)
	}))
	defer srv.Close()

	c, err := New(Config{Name: "latin1", FeedURL: srv.URL, HTTPClient: srv.Client(), MaxBody: 1 << 20, AllowPrivateHosts: true})
	if err != nil {
		t.Fatal(err)
	}
	items, err := c.Collect(context.Background())
	if err != nil {
		t.Fatalf("Fetch: %v", err)
	}
	if len(items) != 1 {
		t.Fatalf("items = %d, want 1", len(items))
	}
	if items[0].Title != "Crème brûlée" {
		t.Fatalf("title = %q, want the decoded Latin-1 text", items[0].Title)
	}
}
