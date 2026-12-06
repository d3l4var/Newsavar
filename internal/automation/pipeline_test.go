package automation

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	contentapp "github.com/d3l4var/Newsavar/internal/content/application"
	contentdomain "github.com/d3l4var/Newsavar/internal/content/domain"
	"github.com/d3l4var/Newsavar/internal/publisher/queue"
	telegram "github.com/d3l4var/Newsavar/internal/telegram/client"

	"github.com/jackc/pgx/v5/pgxpool"
)

// insertPipelineArticle creates a source + article with a validated local image,
// i.e. an article that is eligible for generation.
func insertPipelineArticle(t *testing.T, pool *pgxpool.Pool, title, body string) int64 {
	t.Helper()
	ctx := context.Background()
	tag := fmt.Sprintf("%d", time.Now().UnixNano())
	var sourceID, articleID int64
	if err := pool.QueryRow(ctx, `INSERT INTO sources(slug,name,kind) VALUES($1,'Pipeline Test','rss') RETURNING id`, "pipe-"+tag).Scan(&sourceID); err != nil {
		t.Fatalf("insert source: %v", err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO articles(source_id,external_id,url,title,body,source_image_url,content_hash)
		VALUES($1,$2,'https://example.test/p','t','b','https://example.test/i.jpg',$2) RETURNING id`, sourceID, tag).Scan(&articleID); err != nil {
		t.Fatalf("insert article: %v", err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO source_images(article_id,source_url,local_path,mime_type,width,height,sha256,caption,credit_source,validated_at)
		VALUES($1,'https://example.test/i.jpg','/tmp/i.jpg','image/jpeg',1200,800,'abc','','',now())`, articleID); err != nil {
		t.Fatalf("insert image: %v", err)
	}
	t.Cleanup(func() {
		c := context.Background()
		_, _ = pool.Exec(c, `DELETE FROM publish_attempts WHERE job_id IN (SELECT id FROM telegram_publish_jobs WHERE content_output_id IN (SELECT id FROM content_outputs WHERE article_id=$1))`, articleID)
		_, _ = pool.Exec(c, `DELETE FROM telegram_publish_jobs WHERE content_output_id IN (SELECT id FROM content_outputs WHERE article_id=$1)`, articleID)
		_, _ = pool.Exec(c, `DELETE FROM content_outputs WHERE article_id=$1`, articleID)
		_, _ = pool.Exec(c, `DELETE FROM source_images WHERE article_id=$1`, articleID)
		_, _ = pool.Exec(c, `DELETE FROM articles WHERE id=$1`, articleID)
		_, _ = pool.Exec(c, `DELETE FROM sources WHERE id=$1`, sourceID)
	})
	return articleID
}

// --- fakes for the content workflow -----------------------------------------

type fakeArticles struct{ a contentapp.Article }

func (f fakeArticles) GetForGeneration(context.Context, int64) (contentapp.Article, error) {
	return f.a, nil
}

type fakeProfiles struct{ p contentdomain.Profile }

func (f fakeProfiles) GetProfile(context.Context, int64) (contentdomain.Profile, error) {
	return f.p, nil
}

type fakeGenerator struct {
	calls int
	err   error
}

func (f *fakeGenerator) Generate(context.Context, string, string, int) (contentdomain.Generation, error) {
	f.calls++
	if f.err != nil {
		return contentdomain.Generation{}, f.err
	}
	return contentdomain.Generation{Title: "عنوان تولیدشده", Body: "متن تولیدشده برای آزمایش خط لوله."}, nil
}

// dbOutputs writes real rows so stock counting and approval see them.
type dbOutputs struct{ pool *pgxpool.Pool }

func (o dbOutputs) CreateOutput(ctx context.Context, articleID, profileID int64, title, body, _, _, _ string) (int64, error) {
	var id int64
	err := o.pool.QueryRow(ctx, `INSERT INTO content_outputs(article_id,profile_id,version,title,body,source_image_url,validation_status)
		SELECT $1,$2,1,$3,$4,a.source_image_url,'pending' FROM articles a WHERE a.id=$1 RETURNING id`,
		articleID, profileID, title, body).Scan(&id)
	return id, err
}

func newPipelineDriver(t *testing.T, pool *pgxpool.Pool, gen *fakeGenerator, profileID int64, maxStock, perTick int) *Driver {
	t.Helper()
	return &Driver{
		DB: pool,
		Workflow: contentapp.WorkflowService{
			Articles:  fakeArticles{a: contentapp.Article{ID: 1, Title: "t", Body: "b", ImageURL: "https://example.test/i.jpg"}},
			Profiles:  fakeProfiles{p: contentdomain.Profile{Name: "test", SystemPrompt: "s", UserPrompt: "u", MaxTokens: 100}},
			Generator: gen,
			Outputs:   dbOutputs{pool: pool},
		},
		MaxStock:         maxStock,
		GeneratePerTick:  perTick,
		generalProfileID: profileID,
		profileByCat:     map[string]int64{},
		channels:         map[int64]string{},
		genRetry:         map[int64]time.Time{},
	}
}

func insertProfile(t *testing.T, pool *pgxpool.Pool) int64 {
	t.Helper()
	var id int64
	if err := pool.QueryRow(context.Background(), `INSERT INTO content_profiles(name,system_prompt,user_prompt) VALUES($1,'s','u') RETURNING id`,
		fmt.Sprintf("pipe-profile-%d", time.Now().UnixNano())).Scan(&id); err != nil {
		t.Fatalf("insert profile: %v", err)
	}
	t.Cleanup(func() { _, _ = pool.Exec(context.Background(), `DELETE FROM content_profiles WHERE id=$1`, id) })
	return id
}

// --- tests ------------------------------------------------------------------

// TestApproveReadyApprovesFittingOutput: the auto-approver is what lets the
// pipeline run unattended, so it must promote a fitting pending output.
func TestApproveReadyApprovesFittingOutput(t *testing.T) {
	pool := newRedriveTestPool(t)
	articleID := insertPipelineArticle(t, pool, "t", "b")
	profileID := insertProfile(t, pool)
	var outputID int64
	if err := pool.QueryRow(context.Background(), `INSERT INTO content_outputs(article_id,profile_id,version,title,body,source_image_url,validation_status)
		VALUES($1,$2,1,'عنوان کوتاه','متن کوتاه خبر','https://example.test/i.jpg','pending') RETURNING id`, articleID, profileID).Scan(&outputID); err != nil {
		t.Fatalf("insert output: %v", err)
	}

	d := Driver{DB: pool}
	d.approveReady(context.Background())

	if got := outputStatus(t, pool, outputID); got != "approved" {
		t.Fatalf("status = %q, want approved", got)
	}
}

// TestApproveReadyRejectsOverlongTitle: an output whose title alone cannot fit a
// Telegram caption must be rejected instead of wedging the queue.
func TestApproveReadyRejectsOverlongTitle(t *testing.T) {
	pool := newRedriveTestPool(t)
	articleID := insertPipelineArticle(t, pool, "t", "b")
	profileID := insertProfile(t, pool)
	long := strings.Repeat("ت", telegram.MaxPhotoCaptionRunes+10)
	var outputID int64
	if err := pool.QueryRow(context.Background(), `INSERT INTO content_outputs(article_id,profile_id,version,title,body,source_image_url,validation_status)
		VALUES($1,$2,1,$3,'متن','https://example.test/i.jpg','pending') RETURNING id`, articleID, profileID, long).Scan(&outputID); err != nil {
		t.Fatalf("insert output: %v", err)
	}

	d := Driver{DB: pool}
	d.approveReady(context.Background())

	if got := outputStatus(t, pool, outputID); got != "rejected" {
		t.Fatalf("status = %q, want rejected", got)
	}
}

// TestEnqueueNextIsIdempotent: one approved output must produce exactly one job
// per channel, and a second tick must not mint a duplicate.
func TestEnqueueNextIsIdempotent(t *testing.T) {
	pool := newRedriveTestPool(t)
	f := insertRedriveFixture(t, pool) // approved output + channel + validated image
	d := Driver{DB: pool, Queue: queue.Store{DB: pool}}

	enqueued, err := d.enqueueNext(context.Background(), f.channelID, f.category)
	if err != nil {
		t.Fatalf("enqueueNext: %v", err)
	}
	if !enqueued {
		t.Fatal("expected the approved output to be enqueued")
	}
	again, err := d.enqueueNext(context.Background(), f.channelID, f.category)
	if err != nil {
		t.Fatalf("second enqueueNext: %v", err)
	}
	if again {
		t.Fatal("second tick must not enqueue the same output again")
	}
	var jobs int
	if err := pool.QueryRow(context.Background(), `SELECT count(*) FROM telegram_publish_jobs WHERE content_output_id=$1 AND channel_id=$2`,
		f.outputID, f.channelID).Scan(&jobs); err != nil {
		t.Fatalf("count jobs: %v", err)
	}
	if jobs != 1 {
		t.Fatalf("jobs = %d, want 1", jobs)
	}
}

// TestEnqueueNextRejectsUnfittableCaption: an approved output whose caption can
// never fit is rejected rather than retried forever.
func TestEnqueueNextRejectsUnfittableCaption(t *testing.T) {
	pool := newRedriveTestPool(t)
	f := insertRedriveFixture(t, pool)
	long := strings.Repeat("ت", telegram.MaxPhotoCaptionRunes+10)
	if _, err := pool.Exec(context.Background(), `UPDATE content_outputs SET title=$2 WHERE id=$1`, f.outputID, long); err != nil {
		t.Fatalf("update title: %v", err)
	}
	d := Driver{DB: pool, Queue: queue.Store{DB: pool}}

	enqueued, err := d.enqueueNext(context.Background(), f.channelID, f.category)
	if err != nil {
		t.Fatalf("enqueueNext: %v", err)
	}
	if enqueued {
		t.Fatal("unfittable output must not be enqueued")
	}
	if got := outputStatus(t, pool, f.outputID); got != "rejected" {
		t.Fatalf("status = %q, want rejected", got)
	}
}

// TestGenerateStockStopsAtMaxStock: generation tops the stock up to MaxStock and
// then stops, so a healthy provider cannot flood the queue.
func TestGenerateStockStopsAtMaxStock(t *testing.T) {
	pool := newRedriveTestPool(t)
	insertPipelineArticle(t, pool, "t", "b")
	profileID := insertProfile(t, pool)
	gen := &fakeGenerator{}
	// The test database is shared with the e2e suite, so the stock target is
	// derived from whatever is already approved instead of assuming an empty DB.
	probe := Driver{DB: pool}
	base, err := probe.approvedStockFor(context.Background(), "")
	if err != nil {
		t.Fatalf("baseline stock: %v", err)
	}
	d := newPipelineDriver(t, pool, gen, profileID, base+1, 4)

	if err := d.generateStock(context.Background()); err != nil {
		t.Fatalf("generateStock: %v", err)
	}
	if gen.calls != 1 {
		t.Fatalf("generator calls = %d, want 1 (stock target reached)", gen.calls)
	}
	var approved int
	if err := pool.QueryRow(context.Background(), `SELECT count(*) FROM content_outputs WHERE validation_status='approved'`).Scan(&approved); err != nil {
		t.Fatalf("count approved: %v", err)
	}
	if approved < 1 {
		t.Fatalf("approved outputs = %d, want >= 1", approved)
	}
}

// TestGenerateStockRecordsRetryBackoff: a failing provider must park the article
// in the backoff window so the next tick does not hammer it.
func TestGenerateStockRecordsRetryBackoff(t *testing.T) {
	pool := newRedriveTestPool(t)
	articleID := insertPipelineArticle(t, pool, "t", "b")
	profileID := insertProfile(t, pool)
	gen := &fakeGenerator{err: fmt.Errorf("provider down")}
	probe := Driver{DB: pool}
	base, err := probe.approvedStockFor(context.Background(), "")
	if err != nil {
		t.Fatalf("baseline stock: %v", err)
	}
	d := newPipelineDriver(t, pool, gen, profileID, base+1, 1)

	if err := d.generateStock(context.Background()); err == nil {
		t.Fatal("expected the generation error to surface")
	}
	if _, ok := d.genRetry[articleID]; !ok {
		t.Fatalf("article %d not parked in genRetry: %v", articleID, d.genRetry)
	}
}

// TestSpinCategoryRotates: the general channel must rotate through categories so
// published output stays balanced.
func TestSpinCategoryRotates(t *testing.T) {
	d := Driver{catOrder: []string{"tech", "health", "work"}}
	got := []string{d.spinCategory(1, ""), d.spinCategory(1, ""), d.spinCategory(1, ""), d.spinCategory(1, "")}
	want := []string{"tech", "health", "work", "tech"}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("rotation = %v, want %v", got, want)
		}
	}
	if c := d.spinCategory(2, "health"); c != "health" {
		t.Fatalf("pinned channel category = %q, want health", c)
	}
}

// slowGen is a thread-safe generator that simulates the ~150s provider call.
type slowGen struct {
	mu    sync.Mutex
	calls int
	delay time.Duration
}

func (s *slowGen) Generate(context.Context, string, string, int) (contentdomain.Generation, error) {
	s.mu.Lock()
	s.calls++
	s.mu.Unlock()
	time.Sleep(s.delay)
	return contentdomain.Generation{Title: "عنوان تولیدشده", Body: "متن تولیدشده برای آزمایش موازی‌سازی."}, nil
}

func (s *slowGen) Calls() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.calls
}

// TestGenerateStockRunsConcurrently: one generation takes ~150s against the real
// provider, so the stock top-up must overlap them instead of running serially.
func TestGenerateStockRunsConcurrently(t *testing.T) {
	pool := newRedriveTestPool(t)
	profileID := insertProfile(t, pool)
	for i := 0; i < 3; i++ {
		insertPipelineArticle(t, pool, "t", "b")
	}
	gen := &slowGen{delay: 150 * time.Millisecond}
	probe := Driver{DB: pool}
	base, err := probe.approvedStockFor(context.Background(), "")
	if err != nil {
		t.Fatalf("baseline stock: %v", err)
	}
	d := newPipelineDriver(t, pool, &fakeGenerator{}, profileID, base+3, 3)
	d.Workflow.Generator = gen
	d.GenerateConcurrency = 3

	start := time.Now()
	if err := d.generateStock(context.Background()); err != nil {
		t.Fatalf("generateStock: %v", err)
	}
	elapsed := time.Since(start)

	if got := gen.Calls(); got != 3 {
		t.Fatalf("generator calls = %d, want 3", got)
	}
	// Serial execution would need >= 450ms; three workers overlap into ~150ms.
	if elapsed > 400*time.Millisecond {
		t.Fatalf("generateStock took %s, expected concurrent execution (<400ms)", elapsed)
	}
}

// TestClaimArticleIsExclusive: two workers must never be handed the same
// article, and a claim after release must find work again.
func TestClaimArticleIsExclusive(t *testing.T) {
	pool := newRedriveTestPool(t)
	insertPipelineArticle(t, pool, "t", "b")
	insertPipelineArticle(t, pool, "t", "b")
	d := &Driver{DB: pool, genInFlight: map[int64]bool{}}

	a, err := d.claimArticle(context.Background(), nil)
	if err != nil || a == 0 {
		t.Fatalf("first claim = %d, %v", a, err)
	}
	b, err := d.claimArticle(context.Background(), nil)
	if err != nil || b == 0 {
		t.Fatalf("second claim = %d, %v", b, err)
	}
	if a == b {
		t.Fatalf("both workers were handed article %d", a)
	}
	d.releaseArticle(a)
	d.releaseArticle(b)
	if c, err := d.claimArticle(context.Background(), nil); err != nil || c == 0 {
		t.Fatalf("claim after release = %d, %v", c, err)
	}
}

// TestGenerateStockRespectsTotalCap: MaxStock is per category, so without a
// global cap the driver would rewrite enough content to fill all 22 sections.
// The total cap must stop generation even when the leanest category is empty.
func TestGenerateStockRespectsTotalCap(t *testing.T) {
	pool := newRedriveTestPool(t)
	profileID := insertProfile(t, pool)
	insertPipelineArticle(t, pool, "t", "b")
	// The cap is only meaningful with stock present; the fixture contributes one
	// approved, unpublished output.
	insertRedriveFixture(t, pool)
	gen := &fakeGenerator{}

	probe := Driver{DB: pool}
	total, err := probe.totalStock(context.Background())
	if err != nil {
		t.Fatalf("baseline total stock: %v", err)
	}
	if total == 0 {
		t.Fatal("fixture produced no baseline stock")
	}
	d := newPipelineDriver(t, pool, gen, profileID, 100, 4) // per-category target never reached
	d.MaxTotalStock = total                                 // already at the global cap

	if err := d.generateStock(context.Background()); err != nil {
		t.Fatalf("generateStock: %v", err)
	}
	if gen.calls != 0 {
		t.Fatalf("generator calls = %d, want 0 (global cap reached)", gen.calls)
	}

	// Raising the cap must let generation proceed again.
	d.MaxTotalStock = total + 1
	if err := d.generateStock(context.Background()); err != nil {
		t.Fatalf("generateStock: %v", err)
	}
	if gen.calls != 1 {
		t.Fatalf("generator calls = %d, want 1 after raising the cap", gen.calls)
	}
}
