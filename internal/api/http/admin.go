package httpapi

import (
	"context"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// adminRatePerMinute is the per-client budget for mutating admin calls. It is
// generous for the admin UI (which sends one call per action) and small enough
// that a shared token cannot be brute-forced.
const adminRatePerMinute = 60

// bucket is a token bucket for one client key.
type bucket struct {
	tokens float64
	last   time.Time
}

// adminLimiter throttles mutating admin requests per client. The state is
// in-memory: a restart resets it, which is acceptable for a single-process
// deployment and keeps the hot path lock-cheap.
type adminLimiter struct {
	mu      sync.Mutex
	buckets map[string]*bucket
	rate    float64 // tokens per second
	burst   float64
	now     func() time.Time
}

func newAdminLimiter(perMinute int) *adminLimiter {
	if perMinute <= 0 {
		perMinute = adminRatePerMinute
	}
	return &adminLimiter{
		buckets: map[string]*bucket{},
		rate:    float64(perMinute) / 60,
		burst:   float64(perMinute),
		now:     time.Now,
	}
}

// allow consumes one token for key, refilling according to elapsed time.
func (l *adminLimiter) allow(key string) bool {
	now := l.now()
	l.mu.Lock()
	defer l.mu.Unlock()
	b, ok := l.buckets[key]
	if !ok {
		b = &bucket{tokens: l.burst, last: now}
		l.buckets[key] = b
		if len(l.buckets) > 1024 {
			l.pruneLocked(now)
		}
	}
	b.tokens += now.Sub(b.last).Seconds() * l.rate
	if b.tokens > l.burst {
		b.tokens = l.burst
	}
	b.last = now
	if b.tokens < 1 {
		return false
	}
	b.tokens--
	return true
}

// pruneLocked drops buckets that have been idle long enough to be full again.
func (l *adminLimiter) pruneLocked(now time.Time) {
	idle := time.Duration(float64(time.Second) * l.burst / l.rate)
	for k, b := range l.buckets {
		if now.Sub(b.last) > idle {
			delete(l.buckets, k)
		}
	}
}

// clientKey identifies the caller. Behind the public tunnel every request
// arrives from loopback, so X-Forwarded-For is only trusted for loopback peers;
// otherwise a client could spoof the header and dodge the limit.
func clientKey(r *http.Request) string {
	peer := r.RemoteAddr
	if host, _, err := net.SplitHostPort(peer); err == nil {
		peer = host
	}
	if ip := net.ParseIP(peer); ip != nil && ip.IsLoopback() {
		if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
			if first := strings.TrimSpace(strings.Split(xff, ",")[0]); first != "" {
				return first
			}
		}
	}
	return peer
}

// statusRecorder captures the status code for the audit trail.
type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (s *statusRecorder) WriteHeader(code int) {
	s.status = code
	s.ResponseWriter.WriteHeader(code)
}

func (s *statusRecorder) Write(b []byte) (int, error) {
	if s.status == 0 {
		s.status = http.StatusOK
	}
	return s.ResponseWriter.Write(b)
}

// adminGuard wraps the router: it rate-limits and audits every mutating request.
// Reads and the anonymous support form pass straight through.
func adminGuard(db *pgxpool.Pool, next http.Handler) http.Handler {
	limiter := newAdminLimiter(adminRatePerMinute)
	if v := strings.TrimSpace(os.Getenv("ADMIN_RATE_PER_MINUTE")); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			limiter = newAdminLimiter(n)
		}
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !isProtectedRoute(r) {
			next.ServeHTTP(w, r)
			return
		}
		if !limiter.allow(clientKey(r)) {
			w.Header().Set("Retry-After", "60")
			writeErrStatus(w, http.StatusTooManyRequests, "too many admin requests")
			return
		}
		rec := &statusRecorder{ResponseWriter: w}
		next.ServeHTTP(rec, r)
		if db == nil {
			return
		}
		status := rec.status
		if status == 0 {
			status = http.StatusOK
		}
		// The audit write must survive the request being cancelled.
		ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 2*time.Second)
		defer cancel()
		_, _ = db.Exec(ctx, `INSERT INTO admin_audit_log(method,path,status,remote_addr,user_agent)
			VALUES($1,$2,$3,$4,$5)`, r.Method, r.URL.Path, status, clientKey(r), r.UserAgent())
	})
}
