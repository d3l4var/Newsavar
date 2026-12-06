// Package automation keeps the publish pipeline moving with no human in the
// loop: it tops up a stock of approved content, auto-approves generated
// outputs, enqueues one publication every cadence, and re-drives jobs that
// failed only because of transient Telegram transport errors.
package automation

import (
	"context"
	"errors"
	"fmt"
	"log"
	"sync"
	"time"

	contentapp "github.com/d3l4var/Newsavar/internal/content/application"
	mediadomain "github.com/d3l4var/Newsavar/internal/media/domain"
	"github.com/d3l4var/Newsavar/internal/publisher/queue"
	telegram "github.com/d3l4var/Newsavar/internal/telegram/client"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	defaultTick            = 30 * time.Second
	defaultPublishInterval = 6 * time.Minute
	defaultStock           = 5
	// defaultMaxTotalStock is the global buffer: enough to cover a publish
	// backlog without paying the model to rewrite content that will sit unused.
	defaultMaxTotalStock   = 12
	defaultGeneratePerTick = 4
	// defaultGenerateConcurrency runs several rewrites at once: one generation
	// takes ~150s, so a sequential loop could not keep the stock topped up.
	defaultGenerateConcurrency = 3
	defaultRedriveInterval     = 20 * time.Minute
	redriveMinAge              = 15 * time.Minute
	generationRetryBackoff     = 3 * time.Minute
)

// activeJobStatuses mirrors the states queue.Store treats as "this output is
// already in flight", so a content output is never enqueued twice.
var activeJobStatuses = []string{"scheduled", "ready", "processing", "retry_wait", "published"}

// publishableOutput selects approved outputs whose article has a validated
// source image persisted locally. Telegram's server-side URL fetch is
// unreliable (and demo/test rows point at unreachable URLs), so the pipeline
// only ever sends bytes it holds on disk.
const publishableOutput = `
	co.validation_status='approved'
	AND EXISTS (SELECT 1 FROM source_images si
	            WHERE si.article_id=co.article_id AND si.validated_at IS NOT NULL
	              AND length(trim(COALESCE(si.local_path,'')))>0)
	AND NOT EXISTS (SELECT 1 FROM telegram_publish_jobs j
	                WHERE j.content_output_id=co.id AND j.status = ANY($1::text[]))`

// Driver runs the unattended pipeline loop. Zero-value durations/limits fall
// back to the package defaults; Run resolves the enabled content profile and
// Telegram channel once at startup.
type Driver struct {
	DB              *pgxpool.Pool
	Workflow        contentapp.WorkflowService
	Queue           queue.Store
	Tick            time.Duration
	PublishInterval time.Duration
	MaxStock        int
	// MaxTotalStock caps the approved-but-unpublished outputs across ALL
	// editorial domains. MaxStock applies per top-level domain (tech, health,
	// work), so the per-domain target alone is only a floor: concurrent workers
	// can overshoot it, and a raised MaxStock would multiply by the domain count.
	// 0 falls back to defaultMaxTotalStock.
	MaxTotalStock   int
	GeneratePerTick int
	// GenerateConcurrency is how many articles are rewritten at once. The
	// provider takes ~150s per article, so a sequential loop could not keep up
	// with the publish cadence; 0 falls back to defaultGenerateConcurrency.
	GenerateConcurrency int
	RedriveInterval     time.Duration

	// Per-category content personas: category slug -> enabled profile id.
	// generalProfileID is the profile with NULL category — the fallback for
	// categories without their own persona. profileFor walks the category
	// tree up (leaf -> parent -> ... -> general) when no exact persona exists.
	profileByCat     map[string]int64
	generalProfileID int64
	// Category tree snapshot: slug -> parent slug, and parent -> children.
	// Loaded once at startup so per-page channels/personas can expand a node
	// to all of its descendant categories.
	cats     map[string]string
	children map[string][]string
	// Editorial category rotation: top-level category slugs (parent_id NULL)
	// in sort order, used by the general channel to keep published output
	// proportional across the editorial sections.
	catOrder []string
	catSpin  map[int64]int
	// Per-page Telegram routing: telegram_channels.id -> category slug
	// ("" = general/home). Articles are routed to the channel whose category
	// matches their source's category; uncategorized articles go to general.
	channels    map[int64]string
	generalID   int64
	nextPublish time.Time
	nextRedrive time.Time
	// genRetry parks an article-id after a failed generation so the driver
	// does not hammer the AI provider (or spin on a permanently bad article).
	genRetry map[int64]time.Time
	// genMu guards genRetry and genInFlight: generation runs concurrently, so
	// article selection and the retry bookkeeping must be serialised.
	genMu sync.Mutex
	// genInFlight marks articles handed to a running generation so two workers
	// never rewrite the same article.
	genInFlight map[int64]bool
	// lastStockErr throttles stock-generation error logs during provider
	// outages so a broken AI endpoint does not flood the journal.
	lastStockErr time.Time
}

func (d *Driver) Run(ctx context.Context) error {
	if d.DB == nil {
		return fmt.Errorf("automation requires a database pool")
	}
	if d.Tick <= 0 {
		d.Tick = defaultTick
	}
	if d.PublishInterval <= 0 {
		d.PublishInterval = defaultPublishInterval
	}
	if d.MaxStock <= 0 {
		d.MaxStock = defaultStock
	}
	if d.GeneratePerTick <= 0 {
		d.GeneratePerTick = defaultGeneratePerTick
	}
	if d.RedriveInterval <= 0 {
		d.RedriveInterval = defaultRedriveInterval
	}
	d.genRetry = map[int64]time.Time{}
	d.genInFlight = map[int64]bool{}
	d.channels = map[int64]string{}
	d.resolveTargets(ctx)
	d.nextPublish = time.Now()
	d.nextRedrive = time.Now().Add(d.RedriveInterval)
	d.retireUnpublishable(ctx)
	log.Printf("automation: running (publish every %s, target stock %d, generate %d/tick x%d concurrent, redrive every %s)", d.PublishInterval, d.MaxStock, d.GeneratePerTick, d.generateWorkers(), d.RedriveInterval)
	ticker := time.NewTicker(d.Tick)
	defer ticker.Stop()
	for {
		d.step(ctx)
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
		}
	}
}

func (d *Driver) step(ctx context.Context) {
	d.approveReady(ctx)
	if err := d.generateStock(ctx); err != nil {
		if time.Since(d.lastStockErr) > 5*time.Minute {
			log.Printf("automation: stock: %v", err)
			d.lastStockErr = time.Now()
		}
	}
	if !time.Now().Before(d.nextPublish) {
		d.publishTick(ctx)
		d.nextPublish = time.Now().Add(d.PublishInterval)
	}
	if !time.Now().Before(d.nextRedrive) {
		d.redriveFailed(ctx)
		d.nextRedrive = time.Now().Add(d.RedriveInterval)
	}
}

// publishTick enqueues one ready output per enabled Telegram channel,
// routing each output to the channel that owns its article's category
// (uncategorized articles go to the general/home channel). On the general
// channel, publish ticks rotate through the top-level editorial categories
// so published output stays proportional across them. When a channel/category
// has no approved stock left it mints one output for its scope first so the
// cadence holds even after a long backlog has drained.
func (d *Driver) publishTick(ctx context.Context) {
	if len(d.channels) == 0 {
		return
	}
	budget := d.GeneratePerTick
	for chID, cat := range d.channels {
		scope := d.spinCategory(chID, cat)
		enqueued, err := d.enqueueNext(ctx, chID, scope)
		if err != nil {
			log.Printf("automation: enqueue(channel %d): %v", chID, err)
			continue
		}
		if enqueued {
			continue
		}
		if budget <= 0 {
			continue
		}
		var catArg any
		if scope != "" {
			catArg = scope
		}
		if _, err := d.generateOne(ctx, catArg); err != nil {
			log.Printf("automation: publish tick generation: %v", err)
			continue
		}
		budget--
		if _, err := d.enqueueNext(ctx, chID, scope); err != nil {
			log.Printf("automation: enqueue(channel %d): %v", chID, err)
		}
	}
}

// spinCategory returns the category scope for a channel on this tick. A
// channel with its own category always publishes within it; the general
// channel (cat=="") rotates through top-level categories so output weights
// stay balanced when no category is pinned to the channel.
func (d *Driver) spinCategory(chID int64, cat string) string {
	if cat != "" || len(d.catOrder) == 0 {
		return cat
	}
	if d.catSpin == nil {
		d.catSpin = map[int64]int{}
	}
	i := d.catSpin[chID] % len(d.catOrder)
	d.catSpin[chID] = i + 1
	return d.catOrder[i]
}

// generateStock tops the approved-but-unpublished stock up toward MaxStock,
// always topping up the category with the LEAST approved output so generated
// content stays balanced across editorial categories instead of letting one
// category drain the budget. When no category scopes exist it tops the global
// stock (same behaviour as a single general scope).
func (d *Driver) generateStock(ctx context.Context) error {
	if d.Workflow.Generator == nil || (d.generalProfileID <= 0 && len(d.profileByCat) == 0) {
		return nil
	}
	workers := d.GenerateConcurrency
	if workers <= 0 {
		workers = defaultGenerateConcurrency
	}
	if workers > d.GeneratePerTick {
		workers = d.GeneratePerTick
	}
	if workers < 1 {
		workers = 1
	}

	var (
		wg    sync.WaitGroup
		mu    sync.Mutex
		first error
	)
	sem := make(chan struct{}, workers)
	spawned := 0
loop:
	for ; spawned < d.GeneratePerTick; spawned++ {
		scope, stock, err := d.leanestScope(ctx)
		if err != nil {
			wg.Wait()
			return err
		}
		if stock >= d.MaxStock {
			break
		}
		total, err := d.totalStock(ctx)
		if err != nil {
			wg.Wait()
			return err
		}
		if total >= d.maxTotalStock() {
			break
		}
		select {
		case sem <- struct{}{}:
		case <-ctx.Done():
			break loop
		}
		wg.Add(1)
		go func(scope any) {
			defer wg.Done()
			defer func() { <-sem }()
			_, err := d.generateOne(ctx, scope)
			if err == nil {
				return
			}
			mu.Lock()
			if first == nil {
				first = err
			}
			mu.Unlock()
		}(scope)
	}
	wg.Wait()
	return first
}

// generateWorkers is the effective generation concurrency.
func (d *Driver) generateWorkers() int {
	w := d.GenerateConcurrency
	if w <= 0 {
		w = defaultGenerateConcurrency
	}
	if w > d.GeneratePerTick && d.GeneratePerTick > 0 {
		w = d.GeneratePerTick
	}
	if w < 1 {
		w = 1
	}
	return w
}

// maxTotalStock is the effective global stock cap.
func (d *Driver) maxTotalStock() int {
	if d.MaxTotalStock > 0 {
		return d.MaxTotalStock
	}
	return defaultMaxTotalStock
}

// totalStock counts every approved, publishable output with no active job,
// regardless of category — the number the global cap is applied to.
func (d *Driver) totalStock(ctx context.Context) (int, error) {
	var n int
	err := d.DB.QueryRow(ctx, `SELECT count(*) FROM content_outputs co WHERE `+publishableOutput, activeJobStatuses).Scan(&n)
	return n, err
}

// leanestScope returns the category with the fewest approved, unpublished
// outputs (nil = any category) together with that count, so generation always
// tops up the section that is furthest behind.
func (d *Driver) leanestScope(ctx context.Context) (any, int, error) {
	cats := d.catOrder
	if len(cats) == 0 {
		cats = []string{""}
	}
	leanest := ""
	leanestCount := -1
	for _, c := range cats {
		n, err := d.approvedStockFor(ctx, c)
		if err != nil {
			return nil, 0, err
		}
		if leanestCount < 0 || n < leanestCount {
			leanest, leanestCount = c, n
		}
	}
	var arg any
	if leanest != "" {
		arg = leanest
	}
	return arg, leanestCount, nil
}

// approvedStockFor counts approved, unpublished, publishable outputs whose
// article's source category is within scope (nil = any category).
func (d *Driver) approvedStockFor(ctx context.Context, category string) (int, error) {
	scope := d.categoryScope(category)
	var n int
	err := d.DB.QueryRow(ctx, `
		SELECT count(*) FROM content_outputs co
		JOIN articles a ON a.id = co.article_id
		JOIN sources src ON src.id = a.source_id
		WHERE `+publishableOutput+`
		  AND ($2::text[] IS NULL OR src.category = ANY($2))`,
		activeJobStatuses, scope).Scan(&n)
	return n, err
}

// generateOne writes a Persian output for the freshest eligible article,
// scoped to a category scope when category is non-nil (per-channel fallback).
func (d *Driver) generateOne(ctx context.Context, category any) (int64, error) {
	if d.Workflow.Generator == nil || (d.generalProfileID <= 0 && len(d.profileByCat) == 0) {
		return 0, nil
	}
	articleID, err := d.claimArticle(ctx, d.categoryScope(category))
	if err != nil {
		return 0, err
	}
	if articleID == 0 {
		return 0, nil
	}
	defer d.releaseArticle(articleID)
	profileID := d.profileFor(ctx, articleID)
	if profileID <= 0 {
		return 0, nil
	}
	outID, err := d.Workflow.Generate(ctx, articleID, profileID)
	if err != nil {
		d.genMu.Lock()
		d.genRetry[articleID] = time.Now().Add(generationRetryBackoff)
		d.genMu.Unlock()
		return 0, fmt.Errorf("generate article %d: %w", articleID, err)
	}
	d.fitAndApprove(ctx, outID)
	return outID, nil
}

// claimArticle picks the next eligible article and marks it in flight, so two
// concurrent workers never rewrite the same article. Selection is serialised;
// the model call itself runs outside the lock.
func (d *Driver) claimArticle(ctx context.Context, scope any) (int64, error) {
	d.genMu.Lock()
	defer d.genMu.Unlock()
	id, err := d.nextArticleForGeneration(ctx, scope)
	if err != nil || id == 0 {
		return 0, err
	}
	if d.genInFlight == nil {
		d.genInFlight = map[int64]bool{}
	}
	d.genInFlight[id] = true
	return id, nil
}

func (d *Driver) releaseArticle(id int64) {
	d.genMu.Lock()
	delete(d.genInFlight, id)
	d.genMu.Unlock()
}

// profileFor resolves the persona for an article: the profile bound exactly
// to its source category, then the closest ancestor persona, then the general
// profile (NULL category).
func (d *Driver) profileFor(ctx context.Context, articleID int64) int64 {
	var cat string
	if err := d.DB.QueryRow(ctx, `SELECT COALESCE(src.category,'') FROM articles a JOIN sources src ON src.id=a.source_id WHERE a.id=$1`, articleID).Scan(&cat); err != nil {
		return d.generalProfileID
	}
	for cat != "" {
		if id, ok := d.profileByCat[cat]; ok {
			return id
		}
		cat = d.cats[cat]
	}
	return d.generalProfileID
}

// categoryScope converts a channel/generation category argument into a
// PostgreSQL text[] of the category and all of its descendants (nil = any
// category, for the general channel and stock generation).
func (d *Driver) categoryScope(category any) any {
	cat, ok := category.(string)
	if !ok || cat == "" {
		return nil
	}
	out := []string{cat}
	for i := 0; i < len(out); i++ {
		out = append(out, d.children[out[i]]...)
	}
	return out
}

// nextArticleForGeneration returns the freshest article that has a validated
// source image and no content output yet, skipping articles whose generation
// is still in its backoff window. scope is a category slug expansion (nil =
// any category) restricting the pool to one site page/category and all of its
// descendants.
func (d *Driver) nextArticleForGeneration(ctx context.Context, scope any) (int64, error) {
	rows, err := d.DB.Query(ctx, `
		SELECT a.id FROM articles a
		JOIN sources src ON src.id = a.source_id
		WHERE NOT EXISTS (SELECT 1 FROM content_outputs co WHERE co.article_id=a.id)
		  AND EXISTS (SELECT 1 FROM source_images si
		              WHERE si.article_id=a.id AND si.validated_at IS NOT NULL
		                AND length(trim(COALESCE(si.local_path,'')))>0)
		  AND length(trim(a.source_image_url))>0
		  AND ($1::text[] IS NULL OR src.category = ANY($1))
		ORDER BY a.published_at DESC NULLS LAST, a.id DESC
		LIMIT 20`, scope)
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return 0, err
		}
		if retryAt, ok := d.genRetry[id]; ok && time.Now().Before(retryAt) {
			continue
		}
		if d.genInFlight[id] {
			continue // another worker is already rewriting it
		}
		return id, nil
	}
	return 0, rows.Err()
}

// enqueueNext publishes the oldest approved output of the channel's scope
// (category slug expanded to its descendants; "" = any category for the
// general/home channel) that is not already active on THIS channel. Outputs
// whose combined caption cannot fit Telegram's limit are rejected so they
// never wedge the queue.
func (d *Driver) enqueueNext(ctx context.Context, channelID int64, category string) (bool, error) {
	if channelID <= 0 {
		return false, nil
	}
	catArg := d.categoryScope(category)
	for {
		var id int64
		var title, body string
		err := d.DB.QueryRow(ctx, `
			SELECT co.id, co.title, co.body FROM content_outputs co
			JOIN articles a ON a.id = co.article_id
			JOIN sources src ON src.id = a.source_id
			WHERE co.validation_status='approved'
			  AND EXISTS (SELECT 1 FROM source_images si
			              WHERE si.article_id=co.article_id AND si.validated_at IS NOT NULL
			                AND length(trim(COALESCE(si.local_path,'')))>0)
			  AND NOT EXISTS (SELECT 1 FROM telegram_publish_jobs j
			                  WHERE j.content_output_id=co.id AND j.channel_id=$1
			                    AND j.status = ANY($2::text[]))
			  AND ($3::text[] IS NULL OR src.category = ANY($3))
			ORDER BY co.id
			LIMIT 1`, channelID, activeJobStatuses, catArg).Scan(&id, &title, &body)
		if errors.Is(err, pgx.ErrNoRows) {
			return false, nil
		}
		if err != nil {
			return false, err
		}
		// Fit check only: the stored body stays FULL for the site; the
		// publisher worker fits the caption at send time.
		if _, ok := telegram.FitBody(title, body); !ok {
			if _, err := d.DB.Exec(ctx, `UPDATE content_outputs SET validation_status='rejected' WHERE id=$1`, id); err != nil {
				return false, err
			}
			log.Printf("automation: output %d rejected (caption cannot fit Telegram limit)", id)
			continue
		}
		if err := d.Queue.Enqueue(ctx, id, channelID, time.Now()); err != nil {
			if errors.Is(err, queue.ErrPublicationUnavailable) {
				// Approved with a validated image, yet the enqueue guard
				// refuses: the output is dead for publication; block it so the
				// loop does not retry it forever.
				if _, uerr := d.DB.Exec(ctx, `UPDATE content_outputs SET validation_status='blocked' WHERE id=$1`, id); uerr != nil {
					return false, uerr
				}
				log.Printf("automation: output %d blocked by enqueue guard: %v", id, err)
				continue
			}
			return false, err
		}
		log.Printf("automation: enqueued content_output %d on channel %d for immediate publication", id, channelID)
		return true, nil
	}
}

// approveReady auto-approves every pending output, fitting over-long bodies
// first. This is what makes the pipeline run without a human approver.
func (d *Driver) approveReady(ctx context.Context) {
	rows, err := d.DB.Query(ctx, `SELECT id,title,body FROM content_outputs WHERE validation_status='pending' ORDER BY id`)
	if err != nil {
		log.Printf("automation: approve: %v", err)
		return
	}
	type pending struct {
		id    int64
		title string
		body  string
	}
	var outs []pending
	for rows.Next() {
		var o pending
		if err := rows.Scan(&o.id, &o.title, &o.body); err != nil {
			rows.Close()
			log.Printf("automation: approve: %v", err)
			return
		}
		outs = append(outs, o)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		log.Printf("automation: approve: %v", err)
		return
	}
	for _, o := range outs {
		d.fitAndApprove(ctx, o.id)
	}
}

// fitAndApprove validates that title+body can fit a Telegram caption and
// marks the output approved WITHOUT shortening the stored body: the site
// renders the full long-form text, and the publisher worker fits the caption
// at send time. Outputs whose title alone exceeds the limit are rejected.
func (d *Driver) fitAndApprove(ctx context.Context, outputID int64) {
	var title, body string
	if err := d.DB.QueryRow(ctx, `SELECT title,body FROM content_outputs WHERE id=$1`, outputID).Scan(&title, &body); err != nil {
		log.Printf("automation: fit output %d: %v", outputID, err)
		return
	}
	if _, ok := telegram.FitBody(title, body); !ok {
		if _, err := d.DB.Exec(ctx, `UPDATE content_outputs SET validation_status='rejected' WHERE id=$1`, outputID); err != nil {
			log.Printf("automation: reject output %d: %v", outputID, err)
			return
		}
		log.Printf("automation: output %d rejected (title does not fit Telegram caption)", outputID)
		return
	}
	if _, err := d.DB.Exec(ctx, `UPDATE content_outputs SET validation_status='approved' WHERE id=$1`, outputID); err != nil {
		log.Printf("automation: approve output %d: %v", outputID, err)
		return
	}
	log.Printf("automation: approved content_output %d", outputID)
}

// retireUnpublishable blocks approved outputs that can never be published, so
// the enqueue loop stops minting a fresh job for them every cadence. Two cases:
//   - the stored source image violates Telegram's sendPhoto dimension limits
//     (PHOTO_INVALID_DIMENSIONS is not retryable, so every attempt fails);
//   - a previous job already failed with that error, which also covers images
//     whose stored width/height are missing.
//
// Blocking is terminal: the output leaves the publishable set and the article
// stays readable on the site.
func (d *Driver) retireUnpublishable(ctx context.Context) {
	tag, err := d.DB.Exec(ctx, `
		UPDATE content_outputs co
		SET validation_status='blocked'
		FROM articles a
		JOIN source_images si ON si.article_id=a.id
		WHERE co.article_id=a.id AND co.validation_status='approved'
		  AND si.width > 0 AND si.height > 0
		  AND (si.width+si.height > $1
		       OR GREATEST(si.width,si.height)/LEAST(si.width,si.height) > $2)`,
		mediadomain.TelegramMaxPhotoDimensionSum, mediadomain.TelegramMaxPhotoAspectRatio)
	if err != nil {
		log.Printf("automation: retire oversized outputs: %v", err)
	} else if n := tag.RowsAffected(); n > 0 {
		log.Printf("automation: blocked %d output(s) whose image exceeds Telegram photo limits", n)
	}

	tag, err = d.DB.Exec(ctx, `
		UPDATE content_outputs co
		SET validation_status='blocked'
		WHERE co.validation_status='approved'
		  AND EXISTS (SELECT 1 FROM telegram_publish_jobs j
		              WHERE j.content_output_id=co.id
		                AND j.last_error LIKE '%PHOTO_INVALID_DIMENSIONS%')`)
	if err != nil {
		log.Printf("automation: retire photo-rejected outputs: %v", err)
	} else if n := tag.RowsAffected(); n > 0 {
		log.Printf("automation: blocked %d output(s) previously rejected with PHOTO_INVALID_DIMENSIONS", n)
	}
}

// redriveFailed wakes transport-failed jobs (e.g. a Tor/network blip) after a
// quiet period so a healthy connection heals them without manual action.
// Permanent failures (bad caption, forbidden message, ...) stay dead.
//
// The unique partial index uq_active_telegram_publication allows several
// 'failed' rows for the same (content_output_id, channel_id) — that history is
// deliberate — but only one row of a pair may re-enter an active state. Reviving
// both rows in a single UPDATE therefore aborts the whole statement with a
// duplicate-key error, which is why this runs in two steps: first collapse the
// older duplicates to the terminal 'superseded' state, then revive what is left.
func (d *Driver) redriveFailed(ctx context.Context) {
	age := fmt.Sprintf("%d seconds", int(redriveMinAge.Seconds()))
	if _, err := d.DB.Exec(ctx, `
		UPDATE telegram_publish_jobs j
		SET status='superseded', updated_at=now(),
		    last_error='[automation supersede] '||coalesce(j.last_error,'')
		WHERE j.status='failed' AND j.last_error LIKE 'telegram transport:%'
		  AND j.updated_at < now()-$1::interval
		  AND EXISTS (SELECT 1 FROM telegram_publish_jobs x
		              WHERE x.content_output_id=j.content_output_id
		                AND x.channel_id=j.channel_id AND x.id>j.id
		                AND x.status='failed'
		                AND x.last_error LIKE 'telegram transport:%'
		                AND x.updated_at < now()-$1::interval)`, age); err != nil {
		log.Printf("automation: redrive supersede: %v", err)
		return
	}
	tag, err := d.DB.Exec(ctx, `
		UPDATE telegram_publish_jobs j
		SET status='retry_wait', attempts=0, available_at=now(), updated_at=now(),
		    last_error='[automation redrive] '||coalesce(j.last_error,'')
		WHERE j.status='failed' AND j.last_error LIKE 'telegram transport:%'
		  AND j.updated_at < now()-$1::interval
		  AND NOT EXISTS (SELECT 1 FROM telegram_publish_jobs x
		                  WHERE x.content_output_id=j.content_output_id
		                    AND x.channel_id=j.channel_id AND x.id<>j.id
		                    AND x.status IN ('scheduled','ready','processing','retry_wait','published'))`, age)
	if err != nil {
		log.Printf("automation: redrive: %v", err)
		return
	}
	if n := tag.RowsAffected(); n > 0 {
		log.Printf("automation: redrived %d transport-failed publication job(s)", n)
	}
}

func (d *Driver) resolveTargets(ctx context.Context) {
	// Per-category personas: every enabled profile, keyed by its category
	// ("" = general/home persona, used when no category-specific one exists).
	d.profileByCat = map[string]int64{}
	d.generalProfileID = 0
	profiles, err := d.DB.Query(ctx, `SELECT id, COALESCE(category,'') FROM content_profiles WHERE enabled=true ORDER BY id`)
	if err != nil {
		log.Printf("automation: content profiles: %v", err)
	} else {
		for profiles.Next() {
			var id int64
			var cat string
			if err := profiles.Scan(&id, &cat); err != nil {
				log.Printf("automation: content profile row: %v", err)
				break
			}
			if cat == "" {
				if d.generalProfileID == 0 {
					d.generalProfileID = id
				}
			} else {
				d.profileByCat[cat] = id
			}
		}
		profiles.Close()
		if d.generalProfileID == 0 && len(d.profileByCat) == 0 {
			log.Printf("automation: no enabled content profile")
		}
	}
	// Category tree snapshot: used to expand a category node to all of its
	// descendants for channel routing and generation scoping.
	d.cats = map[string]string{}
	d.children = map[string][]string{}
	catRows, err := d.DB.Query(ctx, `SELECT c.slug, COALESCE(p.slug,'') FROM categories c LEFT JOIN categories p ON p.id=c.parent_id`)
	if err != nil {
		log.Printf("automation: categories: %v", err)
	} else {
		for catRows.Next() {
			var slug, parent string
			if err := catRows.Scan(&slug, &parent); err != nil {
				log.Printf("automation: category row: %v", err)
				break
			}
			d.cats[slug] = parent
			if parent != "" {
				d.children[parent] = append(d.children[parent], slug)
			}
		}
		catRows.Close()
	}
	// Editorial category rotation for proportional publishing on the general
	// channel: top-level categories (parent_id NULL) ordered by sort.
	d.catOrder = nil
	d.catSpin = map[int64]int{}
	catRows2, err := d.DB.Query(ctx, `SELECT slug FROM categories WHERE parent_id IS NULL ORDER BY sort, slug`)
	if err != nil {
		log.Printf("automation: category rotation: %v", err)
	} else {
		for catRows2.Next() {
			var slug string
			if err := catRows2.Scan(&slug); err != nil {
				log.Printf("automation: category rotation row: %v", err)
				break
			}
			d.catOrder = append(d.catOrder, slug)
		}
		catRows2.Close()
	}
	// Every enabled channel is a publish target. Its category determines the
	// scope: "" = general/home channel (uncategorized + everything), a slug =
	// that site page's dedicated channel. Per-page bots are attached to
	// channel rows via bot_token and resolved by the publisher worker.
	rows, err := d.DB.Query(ctx, `SELECT id, COALESCE(category,'') FROM telegram_channels WHERE enabled=true ORDER BY (category IS NULL OR category='') DESC, id`)
	if err != nil {
		log.Printf("automation: telegram channels: %v", err)
		return
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var cat string
		if err := rows.Scan(&id, &cat); err != nil {
			log.Printf("automation: telegram channel row: %v", err)
			return
		}
		d.channels[id] = cat
		if cat == "" && d.generalID == 0 {
			d.generalID = id
		}
	}
	if err := rows.Err(); err != nil {
		log.Printf("automation: telegram channels: %v", err)
	}
	if len(d.channels) == 0 {
		log.Printf("automation: no enabled telegram channel")
		return
	}
	log.Printf("automation: profiles=%d (general=%d) channels=%d general_channel_id=%d categories=%d", len(d.profileByCat), d.generalProfileID, len(d.channels), d.generalID, len(d.cats))
}
