package httpapi

import (
	"encoding/xml"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

/* Standard news-outlet metadata: sitemap.xml (SEO) and feed.xml (RSS 2.0).
   Each is generated live from the articles table, preferring the approved
   AI Persian rewrite (fa_title / fa_body) when present. */

// siteBase derives the canonical origin from the request, honouring
// X-Forwarded-* set by the reverse tunnel.
func siteBase(r *http.Request) string {
	proto := r.Header.Get("X-Forwarded-Proto")
	if proto == "" {
		proto = "http"
	}
	host := r.Header.Get("X-Forwarded-Host")
	if host == "" {
		host = r.Host
	}
	return proto + "://" + host
}

// ---------------- sitemap.xml ----------------

type urlEntry struct {
	Loc        string `xml:"loc"`
	Lastmod    string `xml:"lastmod,omitempty"`
	Changefreq string `xml:"changefreq,omitempty"`
	Priority   string `xml:"priority,omitempty"`
}

type urlsetDoc struct {
	XMLName xml.Name   `xml:"urlset"`
	Xmlns   string     `xml:"xmlns,attr"`
	URLs    []urlEntry `xml:"url"`
}

func sitemapHandler(db *pgxpool.Pool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		base := siteBase(r)
		today := time.Now().UTC().Format("2006-01-02")
		doc := urlsetDoc{Xmlns: "http://www.sitemaps.org/schemas/sitemap/0.9"}
		doc.URLs = []urlEntry{
			{Loc: base + "/", Lastmod: today, Changefreq: "always", Priority: "1.0"},
		}
		// Category pages come from the database tree (top-level and subcategories).
		catRows, err := db.Query(r.Context(), `SELECT slug FROM categories ORDER BY sort, id`)
		if err != nil {
			writeErr(w, err)
			return
		}
		for catRows.Next() {
			var slug string
			if err := catRows.Scan(&slug); err != nil {
				catRows.Close()
				writeErr(w, err)
				return
			}
			doc.URLs = append(doc.URLs, urlEntry{Loc: base + "/category/" + slug, Lastmod: today, Changefreq: "hourly", Priority: "0.8"})
		}
		if err := catRows.Err(); err != nil {
			writeErr(w, err)
			return
		}
		catRows.Close()
		doc.URLs = append(doc.URLs,
			urlEntry{Loc: base + "/about", Lastmod: today, Changefreq: "monthly", Priority: "0.4"},
			urlEntry{Loc: base + "/contact", Lastmod: today, Changefreq: "monthly", Priority: "0.3"},
		)
		rows, err := db.Query(r.Context(),
			`SELECT a.id, COALESCE(a.published_at, a.created_at) FROM articles a
			 WHERE EXISTS (SELECT 1 FROM content_outputs co
			               WHERE co.article_id=a.id AND co.validation_status='approved')
			 ORDER BY a.published_at DESC NULLS LAST, a.id DESC LIMIT 5000`)
		if err != nil {
			writeErr(w, err)
			return
		}
		defer rows.Close()
		for rows.Next() {
			var id int64
			var pub any
			if err := rows.Scan(&id, &pub); err != nil {
				writeErr(w, err)
				return
			}
			e := urlEntry{Loc: base + "/articles/" + strconv.FormatInt(id, 10), Changefreq: "hourly", Priority: "0.8"}
			if t, ok := pub.(time.Time); ok {
				e.Lastmod = t.UTC().Format("2006-01-02")
			}
			doc.URLs = append(doc.URLs, e)
		}
		if err := rows.Err(); err != nil {
			writeErr(w, err)
			return
		}
		writeXML(w, doc)
	}
}

// ---------------- feed.xml (RSS 2.0) ----------------

type rssItem struct {
	Title       string `xml:"title"`
	Link        string `xml:"link"`
	GUID        string `xml:"guid"`
	Description string `xml:"description"`
	Source      string `xml:"source"`
	PubDate     string `xml:"pubDate"`
}

type rssChannel struct {
	Title         string    `xml:"title"`
	Link          string    `xml:"link"`
	Description   string    `xml:"description"`
	Language      string    `xml:"language"`
	LastBuildDate string    `xml:"lastBuildDate"`
	TTL           int       `xml:"ttl"`
	Items         []rssItem `xml:"item"`
}

type rssDoc struct {
	XMLName xml.Name   `xml:"rss"`
	Version string     `xml:"version,attr"`
	Channel rssChannel `xml:"channel"`
}

func feedHandler(db *pgxpool.Pool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		base := siteBase(r)
		now := time.Now().UTC()
		doc := rssDoc{Version: "2.0"}
		doc.Channel = rssChannel{
			Title:         "خبرآور — پوشش خودکار اخبار به فارسی",
			Link:          base + "/",
			Description:   "اخبار گردآوری‌شده از منابع معتبر، بازنویسی‌شده با هوش مصنوعی به فارسی.",
			Language:      "fa",
			LastBuildDate: now.Format(time.RFC1123Z),
			TTL:           30,
		}
		rows, err := db.Query(r.Context(), `
			SELECT a.id, o.fa_title, o.fa_body, a.published_at, src.name
			FROM articles a
			JOIN sources src ON src.id = a.source_id
			JOIN LATERAL (
				SELECT co.title AS fa_title, co.body AS fa_body
				FROM content_outputs co
				WHERE co.article_id = a.id AND co.validation_status = 'approved'
				ORDER BY co.id DESC LIMIT 1
			) o ON true
			ORDER BY a.published_at DESC NULLS LAST, a.id DESC LIMIT 20`)
		if err != nil {
			writeErr(w, err)
			return
		}
		defer rows.Close()
		for rows.Next() {
			var id int64
			var title, body, srcName string
			var pub any
			if err := rows.Scan(&id, &title, &body, &pub, &srcName); err != nil {
				writeErr(w, err)
				return
			}
			link := base + "/articles/" + strconv.FormatInt(id, 10)
			description := strings.TrimSpace(body)
			runes := []rune(description)
			if len(runes) > 480 {
				description = string(runes[:480]) + "…"
			}
			item := rssItem{
				Title:       xmlEscape(title),
				Link:        link,
				GUID:        link,
				Description: xmlEscape(description),
				Source:      xmlEscape(srcName),
			}
			if t, ok := pub.(time.Time); ok {
				item.PubDate = t.UTC().Format(time.RFC1123Z)
			}
			doc.Channel.Items = append(doc.Channel.Items, item)
		}
		if err := rows.Err(); err != nil {
			writeErr(w, err)
			return
		}
		writeXML(w, doc)
	}
}

func writeXML(w http.ResponseWriter, v any) {
	data, err := xml.MarshalIndent(v, "", "  ")
	if err != nil {
		writeErr(w, err)
		return
	}
	w.Header().Set("Content-Type", "application/xml; charset=utf-8")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	_, _ = w.Write([]byte(xml.Header))
	_, _ = w.Write(data)
	_, _ = w.Write([]byte("\n"))
}

func xmlEscape(s string) string {
	repl := strings.NewReplacer(
		"&", "&amp;",
		"<", "&lt;",
		">", "&gt;",
		`"`, "&quot;",
		"'", "&#39;",
	)
	return repl.Replace(s)
}
