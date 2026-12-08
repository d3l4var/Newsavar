package main

import (
	"context"
	"log"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"strconv"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	httpapi "github.com/d3l4var/Newsavar/internal/api/http"
	"github.com/d3l4var/Newsavar/internal/automation"
	"github.com/d3l4var/Newsavar/internal/collector"
	collectorrepo "github.com/d3l4var/Newsavar/internal/collector/repository"
	"github.com/d3l4var/Newsavar/internal/collector/rss"
	collectorscheduler "github.com/d3l4var/Newsavar/internal/collector/scheduler"
	collectorservice "github.com/d3l4var/Newsavar/internal/collector/service"
	"github.com/d3l4var/Newsavar/internal/config"
	contentapp "github.com/d3l4var/Newsavar/internal/content/application"
	contentproviders "github.com/d3l4var/Newsavar/internal/content/providers"
	contentrepo "github.com/d3l4var/Newsavar/internal/content/repository"
	"github.com/d3l4var/Newsavar/internal/database"
	"github.com/d3l4var/Newsavar/internal/health"
	mediarepo "github.com/d3l4var/Newsavar/internal/media/repository"
	mediavalidator "github.com/d3l4var/Newsavar/internal/media/validator"
	"github.com/d3l4var/Newsavar/internal/publisher/queue"
	"github.com/d3l4var/Newsavar/internal/publisher/worker"
	"github.com/d3l4var/Newsavar/internal/retention"
	scheduler "github.com/d3l4var/Newsavar/internal/scheduler"
	"github.com/d3l4var/Newsavar/internal/supervisor"
	telegram "github.com/d3l4var/Newsavar/internal/telegram/client"
)

// feedSource is one enabled RSS source read from the database.
type feedSource struct{ slug, feed string }

func main() {
	cfg := config.Load()
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	dbctx, cancelDB := context.WithTimeout(ctx, 10*time.Second)
	defer cancelDB()
	pool, err := database.Open(dbctx, cfg.DatabaseURL)
	if err != nil {
		log.Fatalf("database: %v", err)
	}
	defer pool.Close()
	migrateCtx, cancelMigrate := context.WithTimeout(ctx, 30*time.Second)
	defer cancelMigrate()
	if err := database.ApplyMigrations(migrateCtx, pool); err != nil {
		log.Fatalf("database migrations: %v", err)
	}
	registry := collector.NewRegistry()
	// Register RSS collectors from enabled database sources first
	// (kind='rss', collector='rss'), so adding a source row + schedule is
	// enough to start collecting it. The single-source env vars below remain
	// as a fallback for deployments that seed sources outside the database.
	{
		regCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
		rows, err := pool.Query(regCtx, `SELECT slug, config->>'feed_url' FROM sources
			WHERE enabled AND (kind='rss' OR config->>'collector'='rss')
			  AND length(trim(config->>'feed_url')) > 0
			ORDER BY id`)
		if err != nil {
			log.Fatalf("rss sources: %v", err)
		}
		var feeds []feedSource
		for rows.Next() {
			var f feedSource
			if err := rows.Scan(&f.slug, &f.feed); err != nil {
				rows.Close()
				log.Fatalf("rss source row: %v", err)
			}
			feeds = append(feeds, f)
		}
		rows.Close()
		cancel()
		// Validate concurrently. Each source costs a DNS lookup, and doing that
		// sequentially turned a broken resolver into a multi-minute startup
		// (4m39s for 59 sources) during which the HTTP server was not listening.
		var (
			wg        sync.WaitGroup
			skippedMu sync.Mutex
			skipped   []feedSource
		)
		sem := make(chan struct{}, 16)
		for _, f := range feeds {
			if _, exists := registry.Get(f.slug); exists {
				continue
			}
			sem <- struct{}{}
			wg.Add(1)
			go func(f feedSource) {
				defer wg.Done()
				defer func() { <-sem }()
				vctx, vcancel := context.WithTimeout(ctx, 5*time.Second)
				defer vcancel()
				c, e := rss.NewWithContext(vctx, rss.Config{Name: f.slug, FeedURL: f.feed, AllowPageImageFallback: true})
				if e != nil {
					// One unreachable or DNS-poisoned feed must never take the
					// whole platform down (ADR-003): skip it, keep the rest.
					// A resolver blip at boot used to drop the source until the
					// next restart, so remember it for the retry loop below.
					log.Printf("rss collector %s skipped: %v", f.slug, e)
					skippedMu.Lock()
					skipped = append(skipped, f)
					skippedMu.Unlock()
					return
				}
				if e := registry.Register(c); e != nil {
					log.Printf("rss collector %s not registered: %v", f.slug, e)
				}
			}(f)
		}
		wg.Wait()
		// Retry the sources whose DNS lookup failed at boot: the resolver is
		// flaky here, and dropping a source until the next restart loses feeds
		// that are perfectly reachable a minute later.
		if len(skipped) > 0 {
			go retrySkippedFeeds(ctx, registry, skipped, &skippedMu)
		}
	}
	if feed := os.Getenv("RSS_FEED_URL"); feed != "" {
		name := os.Getenv("RSS_SOURCE_SLUG")
		if name == "" {
			name = "rss-default"
		}
		if _, exists := registry.Get(name); exists {
			log.Printf("rss collector %q already registered from database sources; skipping env source", name)
		} else {
			c, e := rss.New(rss.Config{Name: name, FeedURL: feed, AllowPageImageFallback: true})
			if e != nil {
				log.Printf("rss collector %s skipped: %v", name, e)
			} else if e = registry.Register(c); e != nil {
				log.Printf("rss collector %s not registered: %v", name, e)
			}
		}
	}
	sourceRepo := collectorrepo.SourceRepository{DB: pool}
	mediaRepo := mediarepo.Repository{DB: pool}
	mediaRepo.Storage.Root = cfg.MediaDir
	runRepo := collectorrepo.RunRepository{DB: pool}
	imageCheck := mediavalidator.ServiceAdapter{Validator: mediavalidator.Validator{Client: &http.Client{Timeout: 30 * time.Second}, MaxBytes: 10 << 20, MinWidth: 320, MinHeight: 180}}
	collectorSvc := &collectorservice.Service{Registry: registry, Runs: runRepo, Sources: sourceRepo, Images: mediaRepo, ImageCheck: imageCheck}
	// Per-page bots: build a client per bot token. The general/home channel
	// uses TELEGRAM_BOT_TOKEN; each dedicated page channel supplies its own
	// token (telegram_channels.bot_token) and gets its own client here.
	// Route ONLY Telegram traffic through the SOCKS5 proxy (Tor); RSS, media
	// and AI-provider traffic stay on the direct path.
	newTelegramClient := func(token string) telegram.Sender {
		c := telegram.New(token)
		if base := os.Getenv("TELEGRAM_API_BASE_URL"); base != "" {
			c.BaseURL = base
		}
		if proxyURL := os.Getenv("TELEGRAM_PROXY_URL"); proxyURL != "" {
			if pu, err := url.Parse(proxyURL); err != nil {
				log.Printf("telegram proxy url ignored: %v", err)
			} else {
				c.HTTP = &http.Client{Timeout: 90 * time.Second, Transport: &http.Transport{Proxy: http.ProxyURL(pu)}}
			}
		}
		return c
	}
	tg := newTelegramClient(os.Getenv("TELEGRAM_BOT_TOKEN"))
	content := contentrepo.Repository{DB: pool}
	var contentGenerator contentapp.Generator
	if cfg.AIBaseURL != "" && cfg.AIAPIKey != "" && cfg.AIModel != "" {
		contentGenerator = contentproviders.NewOpenAICompatible(cfg.AIBaseURL, cfg.AIAPIKey, cfg.AIModel)
	}
	workflowPersistence := contentapp.WorkflowService{Articles: content, Profiles: content, Generator: contentGenerator, Outputs: content}
	q := queue.Store{DB: pool}
	// Stamped by the publisher worker on every loop; /health reports it as stale
	// when the worker has stopped ticking.
	workerHeartbeat := &atomic.Int64{}
	// Long-running components are supervised: if one returns on its own it is
	// restarted and /health reports it as down in the meantime.
	sup := supervisor.New()
	if os.Getenv("TELEGRAM_BOT_TOKEN") != "" {
		w := worker.Worker{Store: q, Telegram: tg, ClientFor: newTelegramClient, Content: content, WorkerID: os.Getenv("HOSTNAME"), Lease: 2 * time.Minute, Poll: 2 * time.Second, Heartbeat: workerHeartbeat}
		sup.Go(ctx, "publisher-worker", w.Run)
	}
	sched := scheduler.Scheduler{Queue: q, Lease: 2 * time.Minute, Interval: 15 * time.Second}
	sup.Go(ctx, "publisher-scheduler", sched.Run)
	collectorSched := collectorscheduler.Scheduler{DB: pool, Service: collectorSvc, WorkerID: os.Getenv("HOSTNAME"), Lease: 16 * time.Minute, Interval: 15 * time.Second, Batch: 6, Concurrency: 4}
	sup.Go(ctx, "collector-scheduler", collectorSched.Run)
	// Retention: keep the platform light under unattended running. Prunes
	// old articles (and their outputs, jobs, images and media files) beyond
	// the per-source cap, plus aged collector/publish history. All knobs are
	// off (0) by default; enable via RETENTION_MAX_ARTICLES_PER_SOURCE and
	// RETENTION_RUNS_AGE / RETENTION_ATTEMPTS_AGE.
	if cfg.Retention.MaxArticlesPerSource > 0 || cfg.Retention.RunsAge > 0 || cfg.Retention.AttemptsAge > 0 {
		go func() {
			p := retention.Pruner{DB: pool, Conf: retention.Config{
				MaxArticlesPerSource: cfg.Retention.MaxArticlesPerSource,
				MaxRunsAge:           cfg.Retention.RunsAge,
				MaxAttemptsAge:       cfg.Retention.AttemptsAge,
				Interval:             cfg.Retention.Interval,
				MediaRoot:            cfg.Retention.MediaRoot,
				SweepOrphans:         true,
			}}
			if e := p.Run(ctx); e != nil && e != context.Canceled {
				log.Printf("retention pruner stopped: %v", e)
			}
		}()
	}
	// Unattended mode: generate, auto-approve and enqueue one publication
	// every AUTO_PUBLISH_INTERVAL (default 6m) so the news feed keeps moving
	// with nobody watching. Disable explicitly with AUTO_PUBLISH=false.
	if os.Getenv("AUTO_PUBLISH") != "false" && os.Getenv("TELEGRAM_BOT_TOKEN") != "" {
		driver := &automation.Driver{DB: pool, Workflow: workflowPersistence, Queue: q}
		if v := os.Getenv("AUTO_PUBLISH_INTERVAL"); v != "" {
			if dur, err := time.ParseDuration(v); err == nil && dur > 0 {
				driver.PublishInterval = dur
			}
		}
		if v := os.Getenv("AUTO_PUBLISH_STOCK"); v != "" {
			if n, err := strconv.Atoi(v); err == nil && n > 0 {
				driver.MaxStock = n
			}
		}
		// AUTO_PUBLISH_STOCK is per editorial domain; this caps the buffer across
		// all domains so the model is not paid to rewrite content that will sit
		// unpublished for days.
		if v := os.Getenv("AUTO_PUBLISH_TOTAL_STOCK"); v != "" {
			if n, err := strconv.Atoi(v); err == nil && n > 0 {
				driver.MaxTotalStock = n
			}
		}
		sup.Go(ctx, "automation-driver", driver.Run)
	}
	srv := &http.Server{Addr: cfg.HTTPAddr, Handler: httpapi.NewRouter(httpapi.Dependencies{DB: pool, MediaDir: cfg.MediaDir, Collector: collectorSvc, Workflow: workflowPersistence, Queue: q, Health: health.Options{DB: pool, MediaDir: cfg.MediaDir, WorkerHeartbeat: workerHeartbeat, Components: sup}}), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second, WriteTimeout: 30 * time.Second, IdleTimeout: 60 * time.Second}
	go func() {
		<-ctx.Done()
		sdCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = srv.Shutdown(sdCtx)
	}()
	log.Printf("news-platform listening on %s", cfg.HTTPAddr)
	if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatal(err)
	}
}
