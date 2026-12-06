package repository

import (
	"context"
	"fmt"

	"github.com/d3l4var/Newsavar/internal/collector/service"
	mediadomain "github.com/d3l4var/Newsavar/internal/media/domain"
	"github.com/d3l4var/Newsavar/internal/media/storage"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Repository struct {
	DB      *pgxpool.Pool
	Storage storage.Store
}

func (r Repository) Upsert(ctx context.Context, articleID int64, image mediadomain.SourceImage) error {
	_, err := r.DB.Exec(ctx, `INSERT INTO source_images(article_id,source_url,local_path,mime_type,width,height,sha256,caption,credit_source,validated_at) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,CASE WHEN $10 THEN now() ELSE NULL END) ON CONFLICT(article_id) DO UPDATE SET source_url=EXCLUDED.source_url,local_path=EXCLUDED.local_path,mime_type=EXCLUDED.mime_type,width=EXCLUDED.width,height=EXCLUDED.height,sha256=EXCLUDED.sha256,caption=EXCLUDED.caption,credit_source=EXCLUDED.credit_source,validated_at=EXCLUDED.validated_at`, articleID, image.URL, image.LocalPath, image.MIMEType, image.Width, image.Height, image.SHA256, image.Caption, image.Source, image.Publishable())
	return err
}

func (r Repository) SaveRemote(ctx context.Context, image mediadomain.SourceImage) (mediadomain.SourceImage, error) {
	saved, err := r.Storage.SaveRemote(ctx, image.URL, image.MIMEType, image.SHA256)
	if err != nil {
		return image, fmt.Errorf("persist source image: %w", err)
	}
	// Take every attribute from what was actually written: an oversized image is
	// cropped/scaled and re-encoded, so the validator's original dimensions and
	// digest no longer describe the file on disk.
	image.LocalPath = saved.Path
	image.SHA256 = saved.Digest
	image.Width = saved.Width
	image.Height = saved.Height
	image.MIMEType = saved.MIMEType
	image.Valid = true
	return image, nil
}

var _ service.ImageStore = Repository{}
var _ service.RemoteImageStore = Repository{}
