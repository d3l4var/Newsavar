package repository

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/d3l4var/Newsavar/internal/collector/domain"
)

type SourceRepository struct{ DB *pgxpool.Pool }

func (r SourceRepository) GetID(ctx context.Context, slug string) (int64, error) {
	var id int64
	err := r.DB.QueryRow(ctx, `SELECT id FROM sources WHERE slug=$1 AND enabled=true`, slug).Scan(&id)
	if err != nil {
		return 0, fmt.Errorf("source %q: %w", slug, err)
	}
	return id, nil
}

type ArticleWriter interface {
	UpsertArticle(ctx context.Context, sourceID int64, item domain.Item) (id int64, created bool, err error)
}

func (r SourceRepository) UpsertArticle(ctx context.Context, sourceID int64, item domain.Item) (int64, bool, error) {
	hash := contentHash(item)
	// Exact-content deduplication is checked before the external-id upsert. The unique
	// index in migration 005 provides the final race-safety guard.
	var existing int64
	if err := r.DB.QueryRow(ctx, `SELECT id FROM articles WHERE source_id=$1 AND content_hash=$2 LIMIT 1`, sourceID, hash).Scan(&existing); err == nil {
		return existing, false, nil
	} else if err != pgx.ErrNoRows {
		return 0, false, err
	}
	var id int64
	var created bool
	err := r.DB.QueryRow(ctx, `
        INSERT INTO articles(source_id, external_id, url, title, body, source_image_url, published_at, content_hash)
        VALUES($1,$2,$3,$4,$5,$6,$7,$8)
        ON CONFLICT(source_id, external_id) DO UPDATE SET
            url=EXCLUDED.url,
            title=EXCLUDED.title,
            body=EXCLUDED.body,
            source_image_url=EXCLUDED.source_image_url,
            published_at=EXCLUDED.published_at,
            content_hash=EXCLUDED.content_hash,
            updated_at=now()
        RETURNING id, (xmax = 0) AS created`,
		sourceID, item.ExternalID, item.URL, item.Title, item.Body, item.Image.URL, item.PublishedAt, hash,
	).Scan(&id, &created)
	if err != nil {
		return 0, false, err
	}
	return id, created, nil
}

func contentHash(i domain.Item) string {
	h := sha256.New()
	_, _ = h.Write([]byte(i.URL))
	_, _ = h.Write([]byte("\x00"))
	_, _ = h.Write([]byte(i.Title))
	_, _ = h.Write([]byte("\x00"))
	_, _ = h.Write([]byte(i.Body))
	return hex.EncodeToString(h.Sum(nil))
}

var _ = pgx.ErrNoRows
