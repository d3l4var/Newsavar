package rss

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/xml"
	"fmt"
	"html"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"golang.org/x/text/encoding/charmap"

	collectordomain "github.com/d3l4var/Newsavar/internal/collector/domain"
	mediadomain "github.com/d3l4var/Newsavar/internal/media/domain"
	"github.com/d3l4var/Newsavar/internal/media/netpolicy"
)

type Config struct {
	Name                   string
	FeedURL                string
	HTTPClient             *http.Client
	MaxBody                int64
	AllowPageImageFallback bool
	AllowPrivateHosts      bool // test-only/local mock mode; keep false in production
}

type Collector struct{ cfg Config }

// newValidationTimeout bounds the URL validation done at construction. Without
// it a hung resolver blocked startup for minutes (4m39s measured with 59
// sources and a broken DNS stub).
const newValidationTimeout = 10 * time.Second

func New(cfg Config) (*Collector, error) {
	ctx, cancel := context.WithTimeout(context.Background(), newValidationTimeout)
	defer cancel()
	return NewWithContext(ctx, cfg)
}

// NewWithContext is New with a caller-supplied deadline for the SSRF/DNS check.
func NewWithContext(ctx context.Context, cfg Config) (*Collector, error) {
	if strings.TrimSpace(cfg.Name) == "" || strings.TrimSpace(cfg.FeedURL) == "" {
		return nil, fmt.Errorf("rss collector name and feed URL are required")
	}
	if err := netpolicy.ValidateURL(ctx, cfg.FeedURL, cfg.AllowPrivateHosts); err != nil {
		return nil, fmt.Errorf("invalid feed URL: %w", err)
	}
	if cfg.HTTPClient == nil {
		// Generous per-request timeout: several feed/CDN hosts are slow to
		// answer first byte (10-30s measured from this host), and a too-tight
		// 15s cap turned them into permanent "context deadline exceeded".
		cfg.HTTPClient = &http.Client{Timeout: 60 * time.Second}
	}
	if cfg.MaxBody <= 0 {
		cfg.MaxBody = 5 << 20
	}
	return &Collector{cfg: cfg}, nil
}

type feed struct {
	Channel struct {
		Items []item `xml:"item"`
	} `xml:"channel"`
}
type item struct {
	GUID             string         `xml:"guid"`
	Link             string         `xml:"link"`
	Title            string         `xml:"title"`
	Description      string         `xml:"description"`
	PubDate          string         `xml:"pubDate"`
	Enclosure        *enclosure     `xml:"enclosure"`
	MediaContent     []mediaContent `xml:"content"`
	MediaThumbnail   []mediaContent `xml:"thumbnail"`
	MediaURL         string         `xml:"imageURL"`
	MediaCaption     string         `xml:"imageCaption"`
	MediaSource      string         `xml:"imageSource"`
	MediaDescription string         `xml:"http://search.yahoo.com/mrss/ description"`
}

// Media RSS elements are matched by local element name by encoding/xml, so namespaced
// media:content/media:thumbnail are supported without hard-coding the namespace URI.
type mediaContent struct {
	URL    string `xml:"url,attr"`
	Type   string `xml:"type,attr"`
	Width  int    `xml:"width,attr"`
	Height int    `xml:"height,attr"`
}

type enclosure struct {
	URL  string `xml:"url,attr"`
	Type string `xml:"type,attr"`
}

func (i *item) UnmarshalXML(d *xml.Decoder, start xml.StartElement) error {
	for {
		tok, err := d.Token()
		if err != nil {
			return err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "guid":
				err = d.DecodeElement(&i.GUID, &t)
			case "link":
				err = d.DecodeElement(&i.Link, &t)
			case "title":
				err = d.DecodeElement(&i.Title, &t)
			case "pubDate":
				err = d.DecodeElement(&i.PubDate, &t)
			case "description":
				if t.Name.Space == "http://search.yahoo.com/mrss/" {
					err = d.DecodeElement(&i.MediaDescription, &t)
				} else {
					err = d.DecodeElement(&i.Description, &t)
				}
			case "enclosure":
				var x enclosure
				err = d.DecodeElement(&x, &t)
				i.Enclosure = &x
			case "content":
				var x mediaContent
				err = d.DecodeElement(&x, &t)
				i.MediaContent = append(i.MediaContent, x)
			case "thumbnail":
				var x mediaContent
				err = d.DecodeElement(&x, &t)
				i.MediaThumbnail = append(i.MediaThumbnail, x)
			case "imageURL":
				err = d.DecodeElement(&i.MediaURL, &t)
			case "imageCaption":
				err = d.DecodeElement(&i.MediaCaption, &t)
			case "imageSource":
				err = d.DecodeElement(&i.MediaSource, &t)
			default:
				err = d.Skip()
			}
			if err != nil {
				return err
			}
		case xml.EndElement:
			if t.Name == start.Name {
				return nil
			}
		}
	}
}

func (c *Collector) Name() string { return c.cfg.Name }
func (c *Collector) Collect(ctx context.Context) ([]collectordomain.Item, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.cfg.FeedURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120 Safari/537.36")
	resp, err := c.cfg.HTTPClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("fetch feed: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("feed returned HTTP %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, c.cfg.MaxBody))
	if err != nil {
		return nil, err
	}
	var f feed
	// Many feeds still declare a single-byte charset (ISO-8859-1, windows-1252).
	// encoding/xml refuses to parse those without a CharsetReader, which showed
	// up as 848 failed collector runs on this instance.
	dec := xml.NewDecoder(bytes.NewReader(data))
	dec.CharsetReader = charsetReader
	if err := dec.Decode(&f); err != nil {
		return nil, fmt.Errorf("parse RSS: %w", err)
	}
	out := make([]collectordomain.Item, 0, len(f.Channel.Items))
	for _, it := range f.Channel.Items {
		link := strings.TrimSpace(html.UnescapeString(it.Link))
		title := strings.TrimSpace(html.UnescapeString(stripHTML(it.Title)))
		body := strings.TrimSpace(html.UnescapeString(stripHTML(it.Description)))
		img := bestItemImage(it)
		if !img.Publishable() && c.cfg.AllowPageImageFallback && link != "" {
			if err := netpolicy.ValidateURL(ctx, link, c.cfg.AllowPrivateHosts); err != nil {
				continue
			}
			if fallback, fallbackErr := findPageImage(ctx, c.cfg.HTTPClient, link, c.cfg.MaxBody); fallbackErr == nil {
				img = fallback
			}
		}
		if !img.Publishable() {
			continue
		}
		id := strings.TrimSpace(it.GUID)
		if id == "" {
			sum := sha256.Sum256([]byte(link))
			id = hex.EncodeToString(sum[:])
		}
		var published *time.Time
		if t, err := parseFeedTime(strings.TrimSpace(it.PubDate)); err == nil {
			published = &t
		}
		out = append(out, collectordomain.Item{ExternalID: id, URL: link, Title: title, Body: body, PublishedAt: published, Image: img})
	}
	return out, nil
}

var tagRE = regexp.MustCompile(`<[^>]+>`)

func stripHTML(s string) string { return tagRE.ReplaceAllString(s, " ") }

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

// parseFeedTime parses RSS pubDate values, which are not standardized.
// http.ParseTime covers the classic RFC1123/RFC850/ANSIC forms with named
// zones ("GMT", "UTC"), but many feeds emit numeric zones ("+0000") that
// http.ParseTime rejects — so fall through to RFC1123Z and RFC3339.
func parseFeedTime(s string) (time.Time, error) {
	if t, err := http.ParseTime(s); err == nil {
		return t, nil
	}
	for _, layout := range []string{time.RFC1123Z, time.RFC3339} {
		if t, err := time.Parse(layout, s); err == nil {
			return t, nil
		}
	}
	return time.Time{}, fmt.Errorf("unrecognized feed time %q", s)
}

// imageCandidate is one media entry extracted from a feed item.
type imageCandidate struct {
	url    string
	mime   string
	width  int
	height int
}

// bestItemImage picks the highest-quality image advertised by a feed item.
// Feeds vary wildly: some put a 140px thumbnail before the 700px one (The
// Guardian, The Art Newspaper), some declare the large image in media:content
// after a small enclosure (Splash 24/7). Selecting the first candidate would
// fail the 320x180 media validator for most items, so we choose the candidate
// with the largest declared width instead; ties keep feed order (enclosure
// before media:content before media:thumbnail before media:imageURL).
func bestItemImage(it item) mediadomain.SourceImage {
	var cands []imageCandidate
	if it.Enclosure != nil && (it.Enclosure.Type == "" || strings.HasPrefix(strings.ToLower(it.Enclosure.Type), "image/")) {
		cands = append(cands, imageCandidate{url: strings.TrimSpace(it.Enclosure.URL), mime: it.Enclosure.Type})
	}
	for _, c := range append(it.MediaContent, it.MediaThumbnail...) {
		if c.URL == "" || (c.Type != "" && !strings.HasPrefix(strings.ToLower(c.Type), "image/")) {
			continue
		}
		cands = append(cands, imageCandidate{url: strings.TrimSpace(c.URL), mime: c.Type, width: c.Width, height: c.Height})
	}
	if strings.TrimSpace(it.MediaURL) != "" {
		cands = append(cands, imageCandidate{url: strings.TrimSpace(it.MediaURL)})
	}
	bestIdx, bestW := -1, -1
	for i := range cands {
		w := cands[i].width
		if w <= 0 {
			w = widthFromURL(cands[i].url)
		}
		if w > bestW {
			bestW, bestIdx = w, i
		}
	}
	if bestIdx < 0 {
		return mediadomain.SourceImage{}
	}
	b := cands[bestIdx]
	if b.width <= 0 {
		b.width = bestW
	}
	return mediadomain.SourceImage{
		URL:      b.url,
		MIMEType: b.mime,
		Width:    b.width,
		Height:   b.height,
		Caption:  firstNonEmpty(it.MediaCaption, it.MediaDescription),
		Source:   strings.TrimSpace(it.MediaSource),
		Valid:    true,
	}
}

// widthFromURL recovers an image width from common CDN URL conventions when
// the feed element carries no width attribute:
//
//	?w=700           (WordPress / sanity.io)
//	?width=700
//	/w:1024/         (France 24)
//	-name-300x171.jpg (WordPress filename size suffix)
func widthFromURL(u string) int {
	for _, re := range []*regexp.Regexp{
		regexp.MustCompile(`[?&]w=(\d+)`),
		regexp.MustCompile(`[?&]width=(\d+)`),
		regexp.MustCompile(`/w:(\d+)/`),
		regexp.MustCompile(`-(\d+)x\d+\.(?:jpe?g|png|webp|gif)(?:$|[?#])`),
	} {
		if m := re.FindStringSubmatch(u); m != nil {
			if n, err := strconv.Atoi(m[1]); err == nil && n > 0 {
				return n
			}
		}
	}
	return 0
}

// charsetReader decodes the single-byte charsets that RSS feeds still declare.
// encoding/xml calls it for any encoding other than UTF-8; without it the whole
// feed is rejected.
func charsetReader(charset string, input io.Reader) (io.Reader, error) {
	switch strings.ToLower(strings.TrimSpace(charset)) {
	case "iso-8859-1", "iso8859-1", "latin1", "latin-1":
		return charmap.ISO8859_1.NewDecoder().Reader(input), nil
	case "windows-1252", "cp1252":
		return charmap.Windows1252.NewDecoder().Reader(input), nil
	case "us-ascii", "ascii", "utf-8", "utf8":
		return input, nil
	default:
		return nil, fmt.Errorf("unsupported feed charset %q", charset)
	}
}
