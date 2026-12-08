package httpapi

import (
	"fmt"
	"net/http"
	"sort"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// metricsCacheTTL keeps a scrape storm from turning into a query storm. The
// numbers are counts over small tables, but /metrics is public and cheap to
// hammer.
const metricsCacheTTL = 15 * time.Second

type metricsCache struct {
	mu      sync.Mutex
	body    string
	fetched time.Time
}

// metricsHandler exposes the pipeline's counts in the Prometheus text format so
// an external scraper can alert on a stalled queue without reading the database.
// Only aggregates are exposed: no titles, URLs or channel ids.
func metricsHandler(pool *pgxpool.Pool, cache *metricsCache) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if pool == nil {
			http.Error(w, "metrics unavailable", http.StatusServiceUnavailable)
			return
		}
		cache.mu.Lock()
		body, fetched := cache.body, cache.fetched
		cache.mu.Unlock()

		if body == "" || time.Since(fetched) > metricsCacheTTL {
			rendered, err := renderMetrics(r, pool)
			if err != nil {
				http.Error(w, "metrics unavailable", http.StatusServiceUnavailable)
				return
			}
			cache.mu.Lock()
			cache.body, cache.fetched = rendered, time.Now()
			cache.mu.Unlock()
			body = rendered
		}
		w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
		_, _ = w.Write([]byte(body))
	}
}

func renderMetrics(r *http.Request, pool *pgxpool.Pool) (string, error) {
	ctx := r.Context()
	var b []byte
	add := func(format string, args ...any) {
		b = append(b, fmt.Sprintf(format, args...)...)
	}

	groups := []struct {
		name  string
		help  string
		query string
	}{
		{"newsavar_publish_jobs", "Publish jobs by status.",
			`SELECT status, count(*) FROM telegram_publish_jobs GROUP BY 1`},
		{"newsavar_content_outputs", "Generated outputs by validation status.",
			`SELECT validation_status, count(*) FROM content_outputs GROUP BY 1`},
		{"newsavar_collector_schedules", "Collector schedules by last status.",
			`SELECT coalesce(last_status,'never'), count(*) FROM collector_schedules GROUP BY 1`},
		{"newsavar_collector_runs_1h", "Collector runs in the last hour by status.",
			`SELECT status, count(*) FROM collector_runs WHERE started_at > now() - interval '1 hour' GROUP BY 1`},
	}
	for _, g := range groups {
		rows, err := pool.Query(ctx, g.query)
		if err != nil {
			return "", err
		}
		values := map[string]int64{}
		for rows.Next() {
			var label string
			var n int64
			if err := rows.Scan(&label, &n); err != nil {
				rows.Close()
				return "", err
			}
			values[label] = n
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return "", err
		}
		labels := make([]string, 0, len(values))
		for k := range values {
			labels = append(labels, k)
		}
		sort.Strings(labels)
		add("# HELP %s %s\n# TYPE %s gauge\n", g.name, g.help, g.name)
		for _, k := range labels {
			add("%s{status=%q} %d\n", g.name, k, values[k])
		}
	}

	var articles, media int64
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM articles`).Scan(&articles); err != nil {
		return "", err
	}
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM source_images WHERE coalesce(local_path,'') <> ''`).Scan(&media); err != nil {
		return "", err
	}
	add("# HELP newsavar_articles_total Articles stored.\n# TYPE newsavar_articles_total gauge\nnewsavar_articles_total %d\n", articles)
	add("# HELP newsavar_media_files Media files referenced by a row.\n# TYPE newsavar_media_files gauge\nnewsavar_media_files %d\n", media)
	return string(b), nil
}
