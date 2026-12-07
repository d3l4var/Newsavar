// Package health reports whether the service can actually do its job, not just
// whether PostgreSQL answers: an unattended pipeline also needs free disk for
// media, a queue that is not drowning in failures, and a publisher worker that
// is still ticking.
package health

import (
	"context"
	"encoding/json"
	"net/http"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Defaults chosen so a healthy instance never trips them.
const (
	defaultMinFreeBytes  = 1 << 30 // 1 GiB
	defaultMaxFailedJobs = 100
	defaultWorkerStale   = 5 * time.Minute
	// The publish cadence is six minutes; half an hour without a publish while
	// work is waiting means the Telegram path is broken (Tor circuit down, bot
	// revoked, ...), which no other check would notice.
	defaultPublishStale = 30 * time.Minute
)

// ComponentReporter reports which supervised components are not running.
type ComponentReporter interface {
	Down() []string
}

// Options configures the checks. Zero values fall back to the defaults; a nil
// pool or empty MediaDir simply skips that check.
type Options struct {
	DB              *pgxpool.Pool
	MediaDir        string
	WorkerHeartbeat *atomic.Int64     // unix seconds of the last publisher tick
	Components      ComponentReporter // supervised long-running components
	MinFreeBytes    int64
	MaxFailedJobs   int64
	WorkerStale     time.Duration
	// PublishStale is how long a publishable backlog may sit without a publish
	// before the service reports degraded.
	PublishStale time.Duration
}

type diskReport struct {
	OK        bool  `json:"ok"`
	FreeBytes int64 `json:"free_bytes"`
}

type queueReport struct {
	OK     bool  `json:"ok"`
	Failed int64 `json:"failed"`
}

type componentsReport struct {
	OK   bool     `json:"ok"`
	Down []string `json:"down"`
}

type workerReport struct {
	OK              bool  `json:"ok"`
	LastTickSeconds int64 `json:"last_tick_seconds_ago"`
}

type publishReport struct {
	OK              bool  `json:"ok"`
	LastPublishSecs int64 `json:"last_publish_seconds_ago"`
	Pending         int64 `json:"pending_jobs"`
}

type report struct {
	Status     string            `json:"status"`
	Database   string            `json:"database"`
	Disk       *diskReport       `json:"disk,omitempty"`
	Queue      *queueReport      `json:"queue,omitempty"`
	Worker     *workerReport     `json:"worker,omitempty"`
	Components *componentsReport `json:"components,omitempty"`
	Publish    *publishReport    `json:"publish,omitempty"`
}

// Handler serves /health. It returns 503 only when the database is unreachable:
// a degraded disk, queue or worker is reported in the body but keeps the HTTP
// status at 200, so the public tunnel does not reconnect over a warning.
func Handler(o Options) http.HandlerFunc {
	if o.MinFreeBytes <= 0 {
		o.MinFreeBytes = defaultMinFreeBytes
	}
	if o.MaxFailedJobs <= 0 {
		o.MaxFailedJobs = defaultMaxFailedJobs
	}
	if o.WorkerStale <= 0 {
		o.WorkerStale = defaultWorkerStale
	}
	if o.PublishStale <= 0 {
		o.PublishStale = defaultPublishStale
	}
	return func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()

		rep := report{Status: "ok", Database: "ok"}
		if o.DB != nil {
			if err := o.DB.Ping(ctx); err != nil {
				rep.Status, rep.Database = "fail", "down"
				write(w, http.StatusServiceUnavailable, rep)
				return
			}
		}

		degraded := false
		if o.MediaDir != "" {
			if free, err := freeBytes(o.MediaDir); err == nil {
				ok := free >= o.MinFreeBytes
				rep.Disk = &diskReport{OK: ok, FreeBytes: free}
				degraded = degraded || !ok
			}
		}
		if o.DB != nil {
			var failed int64
			if err := o.DB.QueryRow(ctx, `SELECT count(*) FROM telegram_publish_jobs WHERE status='failed'`).Scan(&failed); err == nil {
				ok := failed <= o.MaxFailedJobs
				rep.Queue = &queueReport{OK: ok, Failed: failed}
				degraded = degraded || !ok
			}
		}
		if o.WorkerHeartbeat != nil {
			last := o.WorkerHeartbeat.Load()
			// A zero heartbeat means "has not ticked yet", not "ticked in 1970":
			// reporting time.Since(epoch) produced a 1.7-billion-second age.
			var age time.Duration
			if last > 0 {
				age = time.Since(time.Unix(last, 0))
			}
			ok := last > 0 && age <= o.WorkerStale
			rep.Worker = &workerReport{OK: ok, LastTickSeconds: int64(age.Seconds())}
			degraded = degraded || !ok
		}
		if o.DB != nil {
			var lastPublish *time.Time
			var pending int64
			err := o.DB.QueryRow(ctx, `
				SELECT (SELECT max(published_at) FROM telegram_publish_jobs WHERE status='published'),
				       (SELECT count(*) FROM telegram_publish_jobs WHERE status IN ('ready','retry_wait','scheduled'))`).
				Scan(&lastPublish, &pending)
			if err == nil {
				age := time.Duration(0)
				if lastPublish != nil {
					age = time.Since(*lastPublish)
				}
				ok := publishHealthy(pending, lastPublish, o.PublishStale, time.Now())
				rep.Publish = &publishReport{OK: ok, LastPublishSecs: int64(age.Seconds()), Pending: pending}
				degraded = degraded || !ok
			}
		}
		if o.Components != nil {
			down := o.Components.Down()
			rep.Components = &componentsReport{OK: len(down) == 0, Down: down}
			degraded = degraded || len(down) > 0
		}
		if degraded {
			rep.Status = "degraded"
		}
		write(w, http.StatusOK, rep)
	}
}

// publishHealthy reports whether the pipeline is keeping up: a stale publish is
// only a problem when work is waiting (an empty backlog is a healthy idle
// pipeline).
func publishHealthy(pending int64, lastPublish *time.Time, stale time.Duration, now time.Time) bool {
	if pending == 0 {
		return true
	}
	if lastPublish == nil {
		return false
	}
	return now.Sub(*lastPublish) <= stale
}

func freeBytes(dir string) (int64, error) {
	var st syscall.Statfs_t
	if err := syscall.Statfs(dir, &st); err != nil {
		return 0, err
	}
	return int64(st.Bavail) * int64(st.Bsize), nil
}

func write(w http.ResponseWriter, status int, rep report) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(rep)
}
