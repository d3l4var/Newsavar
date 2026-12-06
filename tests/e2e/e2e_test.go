package e2e

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/d3l4var/Newsavar/internal/collector"
	collectordomain "github.com/d3l4var/Newsavar/internal/collector/domain"
	"github.com/d3l4var/Newsavar/internal/collector/rss"
	collectorservice "github.com/d3l4var/Newsavar/internal/collector/service"
	"github.com/d3l4var/Newsavar/internal/content/application"
	contentdomain "github.com/d3l4var/Newsavar/internal/content/domain"
	contentproviders "github.com/d3l4var/Newsavar/internal/content/providers"
	"github.com/d3l4var/Newsavar/internal/content/repository"
	"github.com/d3l4var/Newsavar/internal/database"
	mediadomain "github.com/d3l4var/Newsavar/internal/media/domain"
	mediarepo "github.com/d3l4var/Newsavar/internal/media/repository"
	"github.com/d3l4var/Newsavar/internal/media/storage"
	"github.com/d3l4var/Newsavar/internal/media/validator"
	"github.com/d3l4var/Newsavar/internal/publisher/queue"
	"github.com/d3l4var/Newsavar/internal/publisher/worker"
	telegram "github.com/d3l4var/Newsavar/internal/telegram/client"
	"github.com/jackc/pgx/v5/pgxpool"
)

// TestEndToEnd is intentionally opt-in because it requires a disposable PostgreSQL database.
// Set NEWS_PLATFORM_TEST_DATABASE_URL before running it.
func TestEndToEnd(t *testing.T) {
	dsn := strings.TrimSpace(os.Getenv("NEWS_PLATFORM_TEST_DATABASE_URL"))
	if dsn == "" {
		t.Skip("set NEWS_PLATFORM_TEST_DATABASE_URL to run the PostgreSQL E2E test")
	}

	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	if err := pool.Ping(ctx); err != nil {
		t.Fatal(err)
	}
	resetDatabase(t, pool)
	if err := database.ApplyMigrations(ctx, pool); err != nil {
		t.Fatal(err)
	}

	jpegBytes := makeJPEG(t, 640, 360)
	var telegramCalls atomic.Int32
	var baseURL string

	mock := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/feed.xml":
			w.Header().Set("Content-Type", "application/rss+xml")
			fmt.Fprintf(w, `<?xml version="1.0"?><rss version="2.0"><channel><item><guid>e2e-1</guid><link>http://example.test/article/1</link><title>خبر آزمایشی</title><description>متن آزمایشی خبر</description><pubDate>Mon, 31 Aug 2026 18:00:00 GMT</pubDate><enclosure url="%s/image.jpg" type="image/jpeg"/></item></channel></rss>`, baseURL)
		case r.URL.Path == "/image.jpg":
			w.Header().Set("Content-Type", "image/jpeg")
			_, _ = w.Write(jpegBytes)
		case r.URL.Path == "/v1/chat/completions":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"{\"title\":\"عنوان بازتولید شده\",\"body\":\"متن بازتولید شده\"}"}}]}`))
		case strings.HasPrefix(r.URL.Path, "/botTOKEN/"):
			telegramCalls.Add(1)
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"ok":true,"result":{"message_id":9001}}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer mock.Close()
	baseURL = mock.URL

	feedURL := baseURL + "/feed.xml"
	collectorInstance, err := rss.New(rss.Config{Name: "e2e-source", FeedURL: feedURL, AllowPrivateHosts: true, HTTPClient: mock.Client()})
	if err != nil {
		t.Fatal(err)
	}
	registry := collector.NewRegistry()
	if err := registry.Register(collectorInstance); err != nil {
		t.Fatal(err)
	}

	if _, err := pool.Exec(ctx, `INSERT INTO sources(slug,name,kind,enabled) VALUES('e2e-source','E2E Source','rss',true)`); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO content_profiles(name,style,system_prompt,user_prompt,max_tokens) VALUES('e2e', '{"style_id":null}', 'system', 'title={{title}} body={{body}} image={{source_image_url}}', 500)`); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO telegram_channels(external_chat_id,name,enabled) VALUES('@e2e','E2E',true)`); err != nil {
		t.Fatal(err)
	}

	media := mediarepo.Repository{DB: pool, Storage: storage.Store{Root: t.TempDir(), HTTPClient: mock.Client(), MaxBytes: 2 << 20, AllowPrivateHosts: true}}
	runs := &runRepo{db: pool}
	sources := &sourceRepo{db: pool}
	imageValidator := validator.ServiceAdapter{Validator: validator.Validator{Client: mock.Client(), MaxBytes: 2 << 20, MinWidth: 320, MinHeight: 180, AllowPrivateHosts: true}}
	service := collectorservice.Service{Registry: registry, Runs: runs, Sources: sources, Images: media, ImageCheck: imageValidator}

	result, err := service.Run(ctx, "e2e-source")
	if err != nil {
		t.Fatal(err)
	}
	if result.ItemsStored != 1 || result.ItemsReady != 1 {
		t.Fatalf("collector result: %+v", result)
	}

	var articleID, imageID int64
	if err := pool.QueryRow(ctx, `SELECT id FROM articles WHERE external_id='e2e-1'`).Scan(&articleID); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `SELECT id FROM source_images WHERE article_id=$1 AND validated_at IS NOT NULL`, articleID).Scan(&imageID); err != nil {
		t.Fatal(err)
	}
	if imageID == 0 {
		t.Fatal("validated source image not persisted")
	}

	contentRepo := repository.Repository{DB: pool}
	ai := contentproviders.NewOpenAICompatible(mock.URL+"/v1", "key", "mock")
	ai.HTTP = mock.Client()
	workflow := application.WorkflowService{Articles: contentRepo, Profiles: contentRepo, Generator: ai, Outputs: contentRepo}
	var profileID int64
	if err := pool.QueryRow(ctx, `SELECT id FROM content_profiles WHERE name='e2e'`).Scan(&profileID); err != nil {
		t.Fatal(err)
	}
	contentID, err := workflow.Generate(ctx, articleID, profileID)
	if err != nil {
		t.Fatal(err)
	}
	if contentID == 0 {
		t.Fatal("content output was not created")
	}
	if _, err := pool.Exec(ctx, `UPDATE content_outputs SET validation_status='approved' WHERE id=$1`, contentID); err != nil {
		t.Fatal(err)
	}

	var channelID int64
	if err := pool.QueryRow(ctx, `SELECT id FROM telegram_channels WHERE name='E2E'`).Scan(&channelID); err != nil {
		t.Fatal(err)
	}
	q := queue.Store{DB: pool}
	if err := q.Enqueue(ctx, contentID, channelID, time.Now().UTC()); err != nil {
		t.Fatal(err)
	}
	// Idempotency: the same publication request must not create a second active job.
	if err := q.Enqueue(ctx, contentID, channelID, time.Now().UTC()); err != nil {
		t.Fatal(err)
	}
	var jobs int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM telegram_publish_jobs WHERE content_output_id=$1`, contentID).Scan(&jobs); err != nil {
		t.Fatal(err)
	}
	if jobs != 1 {
		t.Fatalf("expected 1 publication job, got %d", jobs)
	}

	tg := telegram.New("TOKEN")
	tg.BaseURL = mock.URL
	tg.HTTP = mock.Client()
	w := worker.Worker{Store: q, Telegram: tg, Content: contentRepo, WorkerID: "e2e", Lease: time.Minute, Poll: time.Second}
	if err := w.StepForTest(ctx); err != nil {
		t.Fatal(err)
	}
	if telegramCalls.Load() != 1 {
		t.Fatalf("telegram calls=%d", telegramCalls.Load())
	}
	var status string
	if err := pool.QueryRow(ctx, `SELECT status FROM telegram_publish_jobs WHERE content_output_id=$1`, contentID).Scan(&status); err != nil {
		t.Fatal(err)
	}
	if status != "published" {
		t.Fatalf("job status=%s", status)
	}
}

type sourceRepo struct{ db *pgxpool.Pool }

func (r *sourceRepo) GetID(ctx context.Context, slug string) (int64, error) {
	var id int64
	err := r.db.QueryRow(ctx, `SELECT id FROM sources WHERE slug=$1 AND enabled=true`, slug).Scan(&id)
	return id, err
}
func (r *sourceRepo) UpsertArticle(ctx context.Context, sourceID int64, item collectordomain.Item) (int64, bool, error) {
	var id int64
	// SHA-256, like the production repository: an md5 stub here meant the e2e
	// test never exercised the real dedup hash.
	sum := sha256.Sum256([]byte(item.URL + item.Title + item.Body))
	hash := hex.EncodeToString(sum[:])
	err := r.db.QueryRow(ctx, `INSERT INTO articles(source_id,external_id,url,title,body,source_image_url,published_at,content_hash) VALUES($1,$2,$3,$4,$5,$6,$7,$8) ON CONFLICT(source_id,external_id) DO UPDATE SET title=EXCLUDED.title,body=EXCLUDED.body,source_image_url=EXCLUDED.source_image_url RETURNING id`, sourceID, item.ExternalID, item.URL, item.Title, item.Body, item.Image.URL, item.PublishedAt, hash).Scan(&id)
	return id, err == nil, err
}

type runRepo struct{ db *pgxpool.Pool }

func (r *runRepo) StartRun(ctx context.Context, slug string, started time.Time) (int64, error) {
	var id, sourceID int64
	if err := r.db.QueryRow(ctx, `SELECT id FROM sources WHERE slug=$1`, slug).Scan(&sourceID); err != nil {
		return 0, err
	}
	err := r.db.QueryRow(ctx, `INSERT INTO collector_runs(source_id,status,started_at) VALUES($1,'running',$2) RETURNING id`, sourceID, started).Scan(&id)
	return id, err
}
func (r *runRepo) FinishRun(ctx context.Context, id int64, rr collectorservice.RunResult, runErr error) error {
	status := "completed"
	e := ""
	if runErr != nil {
		status = "failed"
		e = runErr.Error()
	}
	_, err := r.db.Exec(ctx, `UPDATE collector_runs SET status=$2,finished_at=$3,items_seen=$4,items_stored=$5,items_skipped=$6,error=NULLIF($7,'') WHERE id=$1`, id, status, rr.FinishedAt, rr.ItemsSeen, rr.ItemsStored, rr.ItemsSkipped, e)
	return err
}

func resetDatabase(t *testing.T, db *pgxpool.Pool) {
	t.Helper()
	_, err := db.Exec(context.Background(), `DROP SCHEMA public CASCADE; CREATE SCHEMA public;`)
	if err != nil {
		t.Fatal(err)
	}
}

func makeJPEG(t *testing.T, width, height int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			img.Set(x, y, color.RGBA{R: uint8(x % 255), G: uint8(y % 255), B: 100, A: 255})
		}
	}
	var path = filepath.Join(t.TempDir(), "fixture.jpg")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := jpeg.Encode(f, img, &jpeg.Options{Quality: 85}); err != nil {
		t.Fatal(err)
	}
	_ = f.Close()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

var _ contentdomain.Profile
var _ mediadomain.SourceImage
var _ json.RawMessage
