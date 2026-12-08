package httpapi

import (
	"crypto/subtle"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	collectorservice "github.com/d3l4var/Newsavar/internal/collector/service"
	contentapp "github.com/d3l4var/Newsavar/internal/content/application"
	"github.com/d3l4var/Newsavar/internal/health"
	"github.com/d3l4var/Newsavar/internal/publisher/queue"
	"github.com/d3l4var/Newsavar/internal/support"
	"github.com/d3l4var/Newsavar/internal/webui"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Dependencies struct {
	DB        *pgxpool.Pool
	Collector *collectorservice.Service
	Workflow  contentapp.WorkflowService
	Queue     queue.Store
	// MediaDir is the root of the normalized media tree served at /media/.
	MediaDir string
	// Health carries the extra /health checks (disk, queue depth, worker
	// heartbeat). DB defaults to the pool above when left nil.
	Health health.Options
}

func NewRouter(d Dependencies) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		http.ServeFileFS(w, r, webui.FS, "web/static/index.html")
	})
	// Embedded assets need their own handler: the embed FS has no modification
	// times, so http.ServeFileFS sends no validator and every visit re-downloads
	// the whole bundle.
	static := newStaticCache(webui.Static())
	mux.Handle("/static/", static.Handler())
	mux.HandleFunc("GET /about", func(w http.ResponseWriter, r *http.Request) {
		http.ServeFileFS(w, r, webui.FS, "web/static/about.html")
	})
	mux.HandleFunc("GET /contact", func(w http.ResponseWriter, r *http.Request) {
		http.ServeFileFS(w, r, webui.FS, "web/static/contact.html")
	})
	mux.HandleFunc("GET /admin", func(w http.ResponseWriter, r *http.Request) {
		http.ServeFileFS(w, r, webui.FS, "web/static/admin.html")
	})
	mux.HandleFunc("GET /category/{slug}", func(w http.ResponseWriter, r *http.Request) {
		http.ServeFileFS(w, r, webui.FS, "web/static/category.html")
	})
	mux.HandleFunc("GET /articles/{id}", func(w http.ResponseWriter, r *http.Request) {
		if _, err := strconv.ParseInt(r.PathValue("id"), 10, 64); err != nil {
			http.Redirect(w, r, "/", http.StatusSeeOther)
			return
		}
		http.ServeFileFS(w, r, webui.FS, "web/static/article.html")
	})
	healthOpts := d.Health
	if healthOpts.DB == nil {
		healthOpts.DB = d.DB
	}
	mux.HandleFunc("GET /health", health.Handler(healthOpts))
	mux.HandleFunc("GET /media/thumb/", newThumbCache(d.MediaDir).Handler())
	mux.HandleFunc("GET /media/", mediaHandler(d.MediaDir))
	// Prometheus text format for an external scraper; aggregates only.
	mux.HandleFunc("GET /metrics", metricsHandler(d.DB, &metricsCache{}))
	mux.HandleFunc("GET /robots.txt", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		_, _ = w.Write([]byte("User-agent: *\nAllow: /\n\nSitemap: " + siteBase(r) + "/sitemap.xml\n"))
	})
	mux.HandleFunc("GET /sitemap.xml", sitemapHandler(d.DB))
	mux.HandleFunc("GET /feed.xml", feedHandler(d.DB))
	mux.HandleFunc("GET /api/v1/system/info", func(w http.ResponseWriter, r *http.Request) {
		var m struct {
			Service        string `json:"service"`
			Status         string `json:"status"`
			ArticlesTotal  int64  `json:"articles_total"`
			PublishedTotal int64  `json:"published_total"`
			SourcesEnabled int64  `json:"sources_enabled"`
		}
		err := d.DB.QueryRow(r.Context(), `SELECT (SELECT count(*) FROM articles), (SELECT count(*) FROM telegram_publish_jobs WHERE status='published'), (SELECT count(*) FROM sources WHERE enabled)`).Scan(&m.ArticlesTotal, &m.PublishedTotal, &m.SourcesEnabled)
		if err != nil {
			writeErr(w, err)
			return
		}
		m.Service = "news-platform"
		m.Status = "running"
		jsonOut(w, http.StatusOK, m)
	})
	mux.HandleFunc("GET /api/v1/categories", categoriesHandler(d.DB))
	mux.HandleFunc("GET /api/v1/sources", func(w http.ResponseWriter, r *http.Request) {
		rows, err := d.DB.Query(r.Context(), `SELECT id,slug,name,kind,enabled,COALESCE(category,'') FROM sources ORDER BY COALESCE(category,''), name`)
		if err != nil {
			writeErr(w, err)
			return
		}
		defer rows.Close()
		type source struct {
			ID       int64  `json:"id"`
			Slug     string `json:"slug"`
			Name     string `json:"name"`
			Kind     string `json:"kind"`
			Enabled  bool   `json:"enabled"`
			Category string `json:"category"`
		}
		out := []source{}
		for rows.Next() {
			var x source
			if err := rows.Scan(&x.ID, &x.Slug, &x.Name, &x.Kind, &x.Enabled, &x.Category); err != nil {
				writeErr(w, err)
				return
			}
			out = append(out, x)
		}
		jsonOut(w, http.StatusOK, out)
	})
	mux.HandleFunc("POST /api/v1/collectors/{slug}/run", func(w http.ResponseWriter, r *http.Request) {
		slug := r.PathValue("slug")
		if d.Collector == nil {
			writeErrStatus(w, http.StatusServiceUnavailable, "collector service unavailable")
			return
		}
		res, err := d.Collector.Run(r.Context(), slug)
		if err != nil {
			writeErr(w, err)
			return
		}
		jsonOut(w, http.StatusAccepted, res)
	})
	mux.HandleFunc("GET /api/v1/queue/metrics", func(w http.ResponseWriter, r *http.Request) {
		var m struct {
			Ready      int64 `json:"ready"`
			Processing int64 `json:"processing"`
			RetryWait  int64 `json:"retry_wait"`
			Failed     int64 `json:"failed"`
			Published  int64 `json:"published"`
			Superseded int64 `json:"superseded"`
		}
		err := d.DB.QueryRow(r.Context(), `SELECT count(*) FILTER(WHERE status IN ('ready','scheduled')),count(*) FILTER(WHERE status='processing'),count(*) FILTER(WHERE status='retry_wait'),count(*) FILTER(WHERE status='failed'),count(*) FILTER(WHERE status='published'),count(*) FILTER(WHERE status='superseded') FROM telegram_publish_jobs`).Scan(&m.Ready, &m.Processing, &m.RetryWait, &m.Failed, &m.Published, &m.Superseded)
		if err != nil {
			writeErr(w, err)
			return
		}
		jsonOut(w, http.StatusOK, m)
	})
	// 24h operational summary for the admin dashboard: what the pipeline did,
	// not just what is queued right now.
	mux.HandleFunc("GET /api/v1/admin/health/queue", func(w http.ResponseWriter, r *http.Request) {
		var out struct {
			Published24h   int64   `json:"published_24h"`
			Failed24h      int64   `json:"failed_24h"`
			AttemptFails   int64   `json:"attempt_failures_24h"`
			Superseded24h  int64   `json:"superseded_24h"`
			RetryWaitNow   int64   `json:"retry_wait_now"`
			FailedNow      int64   `json:"failed_now"`
			LastPublishAt  *string `json:"last_publish_at"`
			GenP50Seconds  float64 `json:"generation_p50_seconds"`
			GenP90Seconds  float64 `json:"generation_p90_seconds"`
			GenSamples24h  int64   `json:"generation_samples_24h"`
			ApprovedStock  int64   `json:"approved_stock"`
			PublishSuccess float64 `json:"publish_success_rate_24h"`
		}
		err := d.DB.QueryRow(r.Context(), `
			SELECT
			  (SELECT count(*) FROM telegram_publish_jobs WHERE status='published' AND published_at > now() - interval '24 hours'),
			  (SELECT count(*) FROM telegram_publish_jobs WHERE status='failed' AND updated_at > now() - interval '24 hours'),
			  (SELECT count(*) FROM publish_attempts WHERE status='failed' AND created_at > now() - interval '24 hours'),
			  (SELECT count(*) FROM telegram_publish_jobs WHERE status='superseded' AND updated_at > now() - interval '24 hours'),
			  (SELECT count(*) FROM telegram_publish_jobs WHERE status='retry_wait'),
			  (SELECT count(*) FROM telegram_publish_jobs WHERE status='failed'),
			  (SELECT max(published_at)::text FROM telegram_publish_jobs WHERE status='published'),
			  COALESCE((SELECT percentile_cont(0.5) WITHIN GROUP (ORDER BY extract(epoch FROM (generation_finished_at-generation_started_at)))
			            FROM content_outputs WHERE generation_started_at IS NOT NULL AND created_at > now() - interval '24 hours'), 0),
			  COALESCE((SELECT percentile_cont(0.9) WITHIN GROUP (ORDER BY extract(epoch FROM (generation_finished_at-generation_started_at)))
			            FROM content_outputs WHERE generation_started_at IS NOT NULL AND created_at > now() - interval '24 hours'), 0),
			  (SELECT count(*) FROM content_outputs WHERE generation_started_at IS NOT NULL AND created_at > now() - interval '24 hours'),
			  (SELECT count(*) FROM content_outputs co
			     WHERE co.validation_status='approved'
			       AND NOT EXISTS (SELECT 1 FROM telegram_publish_jobs j WHERE j.content_output_id=co.id
			                       AND j.status IN ('scheduled','ready','processing','retry_wait','published')))
		`).Scan(&out.Published24h, &out.Failed24h, &out.AttemptFails, &out.Superseded24h, &out.RetryWaitNow, &out.FailedNow,
			&out.LastPublishAt, &out.GenP50Seconds, &out.GenP90Seconds, &out.GenSamples24h, &out.ApprovedStock)
		if err != nil {
			writeErr(w, err)
			return
		}
		if total := out.Published24h + out.Failed24h; total > 0 {
			out.PublishSuccess = float64(out.Published24h) / float64(total)
		}
		jsonOut(w, http.StatusOK, out)
	})
	mux.HandleFunc("GET /api/v1/articles", articles(d.DB, d.MediaDir))
	mux.HandleFunc("GET /api/v1/articles/{id}", articleDetail(d.DB, d.MediaDir))
	mux.HandleFunc("GET /api/v1/publications", recentPublications(d.DB))
	mux.HandleFunc("POST /api/v1/content/generate", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			ArticleID int64 `json:"article_id"`
			ProfileID int64 `json:"profile_id"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&in); err != nil || in.ArticleID <= 0 || in.ProfileID <= 0 {
			writeErrStatus(w, http.StatusBadRequest, "article_id and profile_id are required")
			return
		}
		id, err := d.Workflow.Generate(r.Context(), in.ArticleID, in.ProfileID)
		if err != nil {
			writeErr(w, err)
			return
		}
		jsonOut(w, http.StatusCreated, map[string]any{"content_output_id": id, "validation_status": "pending"})
	})
	mux.HandleFunc("POST /api/v1/content/{id}/approve", func(w http.ResponseWriter, r *http.Request) {
		id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err != nil || id <= 0 {
			writeErrStatus(w, http.StatusBadRequest, "invalid content output id")
			return
		}
		var image string
		if err := d.DB.QueryRow(r.Context(), `SELECT source_image_url FROM content_outputs WHERE id=$1`, id).Scan(&image); err != nil {
			writeErr(w, err)
			return
		}
		if strings.TrimSpace(image) == "" {
			writeErrStatus(w, http.StatusConflict, "cannot approve content without source image")
			return
		}
		_, err = d.DB.Exec(r.Context(), `UPDATE content_outputs SET validation_status='approved' WHERE id=$1 AND validation_status IN ('pending','approved')`, id)
		if err != nil {
			writeErr(w, err)
			return
		}
		jsonOut(w, http.StatusOK, map[string]any{"content_output_id": id, "validation_status": "approved"})
	})
	mux.HandleFunc("POST /api/v1/publish/enqueue", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			ContentOutputID int64  `json:"content_output_id"`
			ChannelID       int64  `json:"channel_id"`
			ScheduledAt     string `json:"scheduled_at"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&in); err != nil || in.ContentOutputID <= 0 || in.ChannelID <= 0 {
			writeErrStatus(w, http.StatusBadRequest, "content_output_id and channel_id are required")
			return
		}
		when := time.Now().UTC()
		if strings.TrimSpace(in.ScheduledAt) != "" {
			parsed, err := time.Parse(time.RFC3339, in.ScheduledAt)
			if err != nil {
				writeErrStatus(w, http.StatusBadRequest, "scheduled_at must be RFC3339")
				return
			}
			when = parsed
		}
		if err := d.Queue.Enqueue(r.Context(), in.ContentOutputID, in.ChannelID, when); err != nil {
			if errors.Is(err, queue.ErrPublicationUnavailable) {
				writeErrStatus(w, http.StatusConflict, err.Error())
				return
			}
			writeErr(w, err)
			return
		}
		jsonOut(w, http.StatusAccepted, map[string]any{"status": "queued", "scheduled_at": when})
	})
	mux.HandleFunc("POST /api/v1/support/tickets", createTicket(d.DB))
	// ---- Admin panel ----
	mux.HandleFunc("DELETE /api/v1/admin/articles/{id}", func(w http.ResponseWriter, r *http.Request) {
		id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err != nil || id <= 0 {
			writeErrStatus(w, http.StatusBadRequest, "invalid article id")
			return
		}
		_, err = d.DB.Exec(r.Context(), `DELETE FROM publish_attempts pa USING telegram_publish_jobs j JOIN content_outputs co ON co.id=j.content_output_id WHERE pa.job_id=j.id AND co.article_id=$1`, id)
		if err != nil {
			writeErr(w, err)
			return
		}
		_, err = d.DB.Exec(r.Context(), `DELETE FROM telegram_publish_jobs j USING content_outputs co WHERE j.content_output_id=co.id AND co.article_id=$1`, id)
		if err != nil {
			writeErr(w, err)
			return
		}
		_, err = d.DB.Exec(r.Context(), `DELETE FROM content_outputs WHERE article_id=$1`, id)
		if err != nil {
			writeErr(w, err)
			return
		}
		_, err = d.DB.Exec(r.Context(), `DELETE FROM articles WHERE id=$1`, id)
		if err != nil {
			writeErr(w, err)
			return
		}
		jsonOut(w, http.StatusOK, map[string]any{"deleted": id})
	})
	mux.HandleFunc("POST /api/v1/admin/sources/{id}/toggle", func(w http.ResponseWriter, r *http.Request) {
		id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err != nil || id <= 0 {
			writeErrStatus(w, http.StatusBadRequest, "invalid source id")
			return
		}
		var enabled bool
		if err := d.DB.QueryRow(r.Context(), `UPDATE sources SET enabled=NOT enabled,updated_at=now() WHERE id=$1 RETURNING enabled`, id).Scan(&enabled); err != nil {
			writeErr(w, err)
			return
		}
		jsonOut(w, http.StatusOK, map[string]any{"id": id, "enabled": enabled})
	})
	mux.HandleFunc("POST /api/v1/admin/queue/retry", func(w http.ResponseWriter, r *http.Request) {
		var n int64
		d.DB.QueryRow(r.Context(), `SELECT count(*) FROM telegram_publish_jobs WHERE status='failed'`).Scan(&n)
		_, err := d.DB.Exec(r.Context(), `DELETE FROM publish_attempts pa USING telegram_publish_jobs j WHERE pa.job_id=j.id AND j.status='failed'`)
		if err != nil {
			writeErr(w, err)
			return
		}
		_, err = d.DB.Exec(r.Context(), `DELETE FROM telegram_publish_jobs WHERE status='failed'`)
		if err != nil {
			writeErr(w, err)
			return
		}
		jsonOut(w, http.StatusOK, map[string]any{"deleted": n})
	})
	// Order matters: the limiter runs before the token check so a brute-force
	// attempt is throttled, and the audit wrapper records the outcome of every
	// mutating call.
	// Everything text leaves gzipped: nothing on this deployment compressed
	// anything, and the site is served over a tunnel that moves a few KB/s.
	return gzipHandler(withJSON(adminGuard(d.DB, adminAuth(mux))))
}

// adminAuth guards every mutating API route. The shared secret comes from
// ADMIN_TOKEN and is compared in constant time. When ADMIN_TOKEN is unset the
// guard fails closed (503) so a misconfigured deployment can never expose
// article deletion, source toggling or queue resets to anonymous callers.
// Public read endpoints and the contact-form ticket endpoint stay open.
func adminAuth(next http.Handler) http.Handler {
	token := strings.TrimSpace(os.Getenv("ADMIN_TOKEN"))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !isProtectedRoute(r) {
			next.ServeHTTP(w, r)
			return
		}
		if token == "" {
			writeErrStatus(w, http.StatusServiceUnavailable, "admin API disabled: ADMIN_TOKEN is not configured")
			return
		}
		got := strings.TrimSpace(r.Header.Get("X-Admin-Token"))
		if got == "" {
			if auth := r.Header.Get("Authorization"); strings.HasPrefix(auth, "Bearer ") {
				got = strings.TrimSpace(strings.TrimPrefix(auth, "Bearer "))
			}
		}
		if subtle.ConstantTimeCompare([]byte(got), []byte(token)) != 1 {
			writeErrStatus(w, http.StatusUnauthorized, "unauthorized: valid admin token required")
			return
		}
		next.ServeHTTP(w, r)
	})
}

// isProtectedRoute reports whether a request mutates platform state. Reads are
// always public; the support ticket form is the only anonymous write.
func isProtectedRoute(r *http.Request) bool {
	p := r.URL.Path
	// Everything under /api/v1/admin/ is admin surface, whatever the method:
	// treating GET as public would expose admin reads (queue health, audit
	// trail) to anonymous callers.
	if strings.HasPrefix(p, "/api/v1/admin/") {
		return true
	}
	switch r.Method {
	case http.MethodGet, http.MethodHead, http.MethodOptions:
		return false
	}
	if p == "/api/v1/support/tickets" {
		return false
	}
	return strings.HasPrefix(p, "/api/v1/")
}
func articles(db *pgxpool.Pool, mediaRoot string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		limit := 50
		if v, err := strconv.Atoi(r.URL.Query().Get("limit")); err == nil && v > 0 && v < 200 {
			limit = v
		}
		offset := 0
		if v, err := strconv.Atoi(r.URL.Query().Get("offset")); err == nil && v >= 0 && v < 5000 {
			offset = v
		}
		var category any
		if cat := strings.TrimSpace(r.URL.Query().Get("category")); cat != "" {
			category = cat
		}
		rows, err := db.Query(r.Context(), `
			WITH RECURSIVE scope(slug) AS (
				SELECT $2::text
				UNION ALL
				SELECT c.slug FROM categories c JOIN scope s
				  ON c.parent_id = (SELECT id FROM categories WHERE slug = s.slug)
			)
			SELECT a.id, o.fa_title, a.url, a.source_image_url, COALESCE(si.local_path,''), a.published_at, src.name
			FROM articles a
			JOIN sources src ON src.id = a.source_id
			LEFT JOIN source_images si ON si.article_id = a.id AND si.validated_at IS NOT NULL
			JOIN LATERAL (
				SELECT co.title AS fa_title
				FROM content_outputs co
				WHERE co.article_id = a.id AND co.validation_status = 'approved'
				ORDER BY co.id DESC LIMIT 1
			) o ON true
			WHERE ($2::text IS NULL OR src.category = $2 OR src.category IN (SELECT slug FROM scope))
			ORDER BY a.published_at DESC NULLS LAST, a.id DESC LIMIT $1 OFFSET $3`, limit, category, offset)
		if err != nil {
			writeErr(w, err)
			return
		}
		defer rows.Close()
		out := []map[string]any{}
		for rows.Next() {
			var id int64
			var title, url, img, localImg, srcName string
			var pub any
			if err := rows.Scan(&id, &title, &url, &img, &localImg, &pub, &srcName); err != nil {
				writeErr(w, err)
				return
			}
			out = append(out, map[string]any{"id": id, "title": title, "url": url,
				"image_url":    servedImage(mediaRoot, localImg, img),
				"image_thumb":  thumbURL(mediaRoot, localImg),
				"published_at": pub, "source_name": srcName})
		}
		jsonOut(w, http.StatusOK, out)
	}
}

// articleDetail renders the full article record for the public site,
// preferring the latest approved AI-generated Persian rewrite when present.
func articleDetail(db *pgxpool.Pool, mediaRoot string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err != nil || id <= 0 {
			writeErrStatus(w, http.StatusBadRequest, "invalid article id")
			return
		}
		var out struct {
			ID            int64  `json:"id"`
			Ready         bool   `json:"ready"`
			Title         string `json:"title"` // Persian rewrite when ready
			Body          string `json:"body"`  // Persian rewrite when ready
			OriginalTitle string `json:"original_title"`
			OriginalURL   string `json:"url"`
			ImageURL      string `json:"image_url"`
			ImageCaption  string `json:"image_caption"`
			PublishedAt   any    `json:"published_at"`
			SourceName    string `json:"source_name"`
			Category      string `json:"category,omitempty"`
			CategoryLabel string `json:"category_label,omitempty"`
			FATitle       string `json:"fa_title"`
			FABody        string `json:"fa_body"`
			ViewPolitical string `json:"fa_political_view,omitempty"`
			ViewMilitary  string `json:"fa_military_view,omitempty"`
			ViewEconomic  string `json:"fa_economic_view,omitempty"`
		}
		var localImage string
		err = db.QueryRow(r.Context(), `
			SELECT a.id,
			       COALESCE(o.fa_title, ''), COALESCE(o.fa_body, ''),
			       COALESCE(o.view_political, ''), COALESCE(o.view_military, ''), COALESCE(o.view_economic, ''),
			       COALESCE(src.category, ''), COALESCE(c.label, ''),
			       a.title, a.url, a.source_image_url, COALESCE(si.local_path, ''),
			       COALESCE(si.caption, ''), a.published_at, src.name
			FROM articles a
			JOIN sources src ON src.id = a.source_id
			LEFT JOIN categories c ON c.slug = src.category
			LEFT JOIN source_images si ON si.article_id = a.id AND si.validated_at IS NOT NULL
			LEFT JOIN LATERAL (
				SELECT co.title AS fa_title, co.body AS fa_body,
				       co.view_political, co.view_military, co.view_economic
				FROM content_outputs co
				WHERE co.article_id = a.id AND co.validation_status = 'approved'
				ORDER BY co.id DESC LIMIT 1
			) o ON true
			WHERE a.id = $1`, id).Scan(&out.ID, &out.FATitle, &out.FABody, &out.ViewPolitical, &out.ViewMilitary, &out.ViewEconomic,
			&out.Category, &out.CategoryLabel, &out.OriginalTitle, &out.OriginalURL, &out.ImageURL, &localImage, &out.ImageCaption, &out.PublishedAt, &out.SourceName)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				writeErrStatus(w, http.StatusNotFound, "article not found")
				return
			}
			writeErr(w, err)
			return
		}
		out.ImageURL = servedImage(mediaRoot, localImage, out.ImageURL)
		out.Ready = out.FATitle != ""
		// The site is Persian-only: while the rewrite is pending, do not leak
		// the untranslated source text as article content.
		if out.Ready {
			out.Title = out.FATitle
			out.Body = out.FABody
		}
		jsonOut(w, http.StatusOK, out)
	}
}

// recentPublications lists the latest publication queue activity for the
// public status page.
func recentPublications(db *pgxpool.Pool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		limit := 12
		if v, err := strconv.Atoi(r.URL.Query().Get("limit")); err == nil && v > 0 && v < 50 {
			limit = v
		}
		rows, err := db.Query(r.Context(), `
			SELECT j.id, j.status, j.content_output_id, co.article_id, co.title,
			       j.scheduled_at, j.published_at, COALESCE(j.telegram_message_id, 0),
			       COALESCE(j.last_error, '')
			FROM telegram_publish_jobs j
			JOIN content_outputs co ON co.id = j.content_output_id
			ORDER BY j.id DESC LIMIT $1`, limit)
		if err != nil {
			writeErr(w, err)
			return
		}
		defer rows.Close()
		out := []map[string]any{}
		for rows.Next() {
			var id, outputID, articleID, telegramMsgID int64
			var status, title, lastErr string
			var scheduledAt, publishedAt any
			if err := rows.Scan(&id, &status, &outputID, &articleID, &title, &scheduledAt, &publishedAt, &telegramMsgID, &lastErr); err != nil {
				writeErr(w, err)
				return
			}
			out = append(out, map[string]any{
				"id": id, "status": status, "content_output_id": outputID, "article_id": articleID,
				"title": title, "scheduled_at": scheduledAt, "published_at": publishedAt,
				"telegram_message_id": telegramMsgID, "last_error": lastErr,
			})
		}
		jsonOut(w, http.StatusOK, out)
	}
}

// categoriesHandler returns the full editorial category tree (nested, sorted)
// from the database. Each node: slug, label, desc, icon, children.
func categoriesHandler(db *pgxpool.Pool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		rows, err := db.Query(r.Context(), `SELECT id, slug, label, description, icon, parent_id FROM categories ORDER BY sort, id`)
		if err != nil {
			writeErr(w, err)
			return
		}
		defer rows.Close()
		type node struct {
			Slug     string  `json:"slug"`
			Label    string  `json:"label"`
			Desc     string  `json:"desc"`
			Icon     string  `json:"icon"`
			Count    int64   `json:"count"`
			Children []*node `json:"children,omitempty"`
		}
		nodes := map[int64]*node{}
		order := []int64{}
		parent := map[int64]int64{}
		for rows.Next() {
			var id int64
			var n node
			var pid *int64
			if err := rows.Scan(&id, &n.Slug, &n.Label, &n.Desc, &n.Icon, &pid); err != nil {
				writeErr(w, err)
				return
			}
			n.Children = []*node{}
			nodes[id] = &n
			order = append(order, id)
			if pid != nil {
				parent[id] = *pid
			}
		}
		if err := rows.Err(); err != nil {
			writeErr(w, err)
			return
		}
		// Attach every node to its parent. Children are POINTERS, so no value
		// copy is ever taken mid-append (a copied slice header would go stale
		// when the parent's slice reallocates).
		for _, id := range order {
			n := nodes[id]
			if p, ok := parent[id]; ok {
				if pn := nodes[p]; pn != nil {
					pn.Children = append(pn.Children, n)
				}
			}
		}
		var roots []*node
		for _, id := range order {
			if _, ok := parent[id]; ok {
				continue
			}
			roots = append(roots, nodes[id])
		}
		// Article counts per category subtree. Sources carry the category slug,
		// so one grouped query is enough; the loop then rolls each leaf count up
		// through its ancestors (a domain node shows everything beneath it).
		bySlug := map[string]int64{}
		for id, n := range nodes {
			bySlug[n.Slug] = id
		}
		countRows, err := db.Query(r.Context(), `
			SELECT COALESCE(s.category,''), count(*)
			FROM articles a JOIN sources s ON s.id=a.source_id
			GROUP BY 1`)
		if err != nil {
			writeErr(w, err)
			return
		}
		defer countRows.Close()
		for countRows.Next() {
			var slug string
			var n int64
			if err := countRows.Scan(&slug, &n); err != nil {
				writeErr(w, err)
				return
			}
			id, ok := bySlug[slug]
			if !ok {
				continue
			}
			nodes[id].Count += n
			for p, ok := parent[id]; ok; p, ok = parent[p] {
				nodes[p].Count += n
			}
		}
		jsonOut(w, http.StatusOK, roots)
	}
}

// createTicket is a thin adapter over support.Store: decoding, status mapping
// and nothing else. The ticket logic lives in internal/support.
func createTicket(db *pgxpool.Pool) http.HandlerFunc {
	store := support.Store{DB: db}
	return func(w http.ResponseWriter, r *http.Request) {
		var in struct{ Subject, Body, Email string }
		if json.NewDecoder(r.Body).Decode(&in) != nil {
			writeErrStatus(w, http.StatusBadRequest, "subject and body are required")
			return
		}
		ticket, err := store.Create(r.Context(), in.Subject, in.Body)
		if errors.Is(err, support.ErrInvalid) {
			writeErrStatus(w, http.StatusBadRequest, "subject and body are required")
			return
		}
		if err != nil {
			writeErr(w, err)
			return
		}
		jsonOut(w, http.StatusCreated, ticket)
	}
}
func withJSON(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		next.ServeHTTP(w, r)
	})
}
func jsonOut(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
func writeErr(w http.ResponseWriter, err error) {
	writeErrStatus(w, http.StatusInternalServerError, err.Error())
}
func writeErrStatus(w http.ResponseWriter, status int, msg string) {
	jsonOut(w, status, map[string]string{"error": msg})
}
