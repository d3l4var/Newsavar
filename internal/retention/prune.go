// Package retention keeps the platform light by pruning old content,
// media files, and operational history. It prevents the database and the
// media directory from growing without bound when the pipeline is left
// running unattended.
package retention

import (
	"context"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Config controls pruning behaviour.
type Config struct {
	// MaxArticlesPerSource is the newest-N cap kept per feed. Older rows
	// (and their outputs, jobs, images and media files) are deleted.
	// 0 disables article pruning.
	MaxArticlesPerSource int
	// MaxRunsAge is how long collector_runs history is kept. 0 keeps all.
	MaxRunsAge time.Duration
	// MaxAttemptsAge is how long publish_attempts history is kept. 0 keeps all.
	MaxAttemptsAge time.Duration
	// Interval between prune passes. 0 uses the default (1 hour).
	Interval time.Duration
	// MediaRoot is the file-system root that holds downloaded images.
	MediaRoot string
	// SweepOrphans removes media files that no row references any more. Files
	// younger than orphanGrace are left alone: a row may still be in flight.
	SweepOrphans bool
}

type Report struct {
	ArticlesDeleted   int
	OutputsDeleted    int
	JobsDeleted       int
	RunsDeleted       int
	AttemptsDeleted   int
	MediaFilesRemoved int
}

func (r Report) IsZero() bool {
	return r.ArticlesDeleted == 0 && r.OutputsDeleted == 0 && r.JobsDeleted == 0 && r.RunsDeleted == 0 && r.AttemptsDeleted == 0 && r.MediaFilesRemoved == 0
}

// Pruner removes old content in safe FK order.
type Pruner struct {
	DB   *pgxpool.Pool
	Conf Config
}

// Run blocks until ctx is done, running a prune pass immediately and then
// every Interval.
func (p Pruner) Run(ctx context.Context) error {
	if p.DB == nil {
		return fmt.Errorf("retention pruner requires database")
	}
	interval := p.Conf.Interval
	if interval <= 0 {
		interval = time.Hour
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		rep, err := p.Prune(ctx)
		if err != nil {
			log.Printf("retention prune: %v", err)
		} else if !rep.IsZero() {
			log.Printf("retention prune: %+v", rep)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
		}
	}
}

// Prune executes a single retention pass. Deletes happen in FK order:
// attempts -> jobs -> outputs -> articles -> runs, and media files on disk
// are removed for the articles that were pruned.
func (p Pruner) Prune(ctx context.Context) (Report, error) {
	var rep Report
	conf := p.Conf
	if conf.MaxArticlesPerSource > 0 {
		if err := p.pruneArticles(ctx, &rep); err != nil {
			return rep, err
		}
	}
	if conf.SweepOrphans && conf.MediaRoot != "" {
		if err := p.sweepOrphanMedia(ctx, &rep); err != nil {
			return rep, err
		}
	}
	if conf.MaxRunsAge > 0 {
		if err := p.pruneRuns(ctx, &rep); err != nil {
			return rep, err
		}
	}
	if conf.MaxAttemptsAge > 0 {
		if err := p.pruneAttempts(ctx, &rep); err != nil {
			return rep, err
		}
	}
	return rep, nil
}

// pruneArticles keeps the newest N articles per source (by published_at,
// newest first; NULLs last) and deletes everything older. Media files whose
// digest is no longer referenced by any remaining article are removed from
// disk.
func (p Pruner) pruneArticles(ctx context.Context, rep *Report) error {
	// Collect the article ids to prune, per source, with their media paths.
	// The media path lives in source_images.local_path: articles.source_image_path
	// is a legacy column the collector never writes, so reading it meant no media
	// file was ever deleted (2.3 GB of orphans on this instance).
	rows, err := p.DB.Query(ctx, `
		SELECT a.id, COALESCE(si.local_path,'')
		FROM articles a
		LEFT JOIN source_images si ON si.article_id = a.id
		WHERE a.id NOT IN (
			SELECT id FROM (
				SELECT id FROM articles
				WHERE source_id = a.source_id
				ORDER BY published_at DESC NULLS LAST, id DESC
				LIMIT $1
			) keep
		)`, p.Conf.MaxArticlesPerSource)
	if err != nil {
		return err
	}
	type doomed struct {
		id      int64
		imgPath string
	}
	var doomedRows []doomed
	for rows.Next() {
		var d doomed
		if err := rows.Scan(&d.id, &d.imgPath); err != nil {
			rows.Close()
			return err
		}
		doomedRows = append(doomedRows, d)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	if len(doomedRows) == 0 {
		return nil
	}
	ids := make([]int64, 0, len(doomedRows))
	for _, d := range doomedRows {
		ids = append(ids, d.id)
	}
	tx, err := p.DB.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	// 1) attempts for jobs of outputs of doomed articles
	tag, err := tx.Exec(ctx, `
		DELETE FROM publish_attempts pa
		USING telegram_publish_jobs j
		JOIN content_outputs co ON co.id = j.content_output_id
		WHERE pa.job_id = j.id AND co.article_id = ANY($1)`, ids)
	if err != nil {
		return fmt.Errorf("prune attempts: %w", err)
	}
	rep.AttemptsDeleted += int(tag.RowsAffected())
	// 2) jobs for outputs of doomed articles
	tag, err = tx.Exec(ctx, `
		DELETE FROM telegram_publish_jobs j
		USING content_outputs co
		WHERE j.content_output_id = co.id AND co.article_id = ANY($1)`, ids)
	if err != nil {
		return fmt.Errorf("prune jobs: %w", err)
	}
	rep.JobsDeleted += int(tag.RowsAffected())
	// 3) outputs of doomed articles
	tag, err = tx.Exec(ctx, `DELETE FROM content_outputs WHERE article_id = ANY($1)`, ids)
	if err != nil {
		return fmt.Errorf("prune outputs: %w", err)
	}
	rep.OutputsDeleted += int(tag.RowsAffected())
	// 4) the articles themselves (source_images cascade via FK)
	tag, err = tx.Exec(ctx, `DELETE FROM articles WHERE id = ANY($1)`, ids)
	if err != nil {
		return fmt.Errorf("prune articles: %w", err)
	}
	rep.ArticlesDeleted += int(tag.RowsAffected())
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit prune: %w", err)
	}
	// 5) media files: remove only paths no longer referenced anywhere.
	for _, d := range doomedRows {
		if strings.TrimSpace(d.imgPath) == "" {
			continue
		}
		ref, err := p.referenced(ctx, d.imgPath)
		if err != nil {
			log.Printf("retention media check %s: %v", d.imgPath, err)
			continue
		}
		if ref {
			continue
		}
		if err := removeMediaFile(p.Conf.MediaRoot, d.imgPath); err == nil {
			rep.MediaFilesRemoved++
		} else {
			// Silent failures left orphaned files accumulating on disk with no
			// trace; the pruner is the only thing that ever deletes media.
			log.Printf("retention media remove %s: %v", d.imgPath, err)
		}
	}
	return nil
}

// orphanGrace protects files whose row has not been written yet.
const orphanGrace = time.Hour

// sweepOrphanMedia deletes files in the media root that no row references. The
// per-article prune can only clean files of rows it deletes in that pass; files
// whose article was pruned before the fix (or removed by hand) stayed on disk
// forever — 2435 files / 609 MB on this instance.
func (p Pruner) sweepOrphanMedia(ctx context.Context, rep *Report) error {
	root := p.Conf.MediaRoot
	if root == "" {
		root = "./var/media"
	}
	absRoot, err := filepath.Abs(root)
	if err != nil {
		return err
	}
	if _, err := os.Stat(absRoot); err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	rows, err := p.DB.Query(ctx, `
		SELECT local_path FROM source_images WHERE COALESCE(local_path,'') <> ''
		UNION
		SELECT source_image_path FROM articles WHERE COALESCE(source_image_path,'') <> ''`)
	if err != nil {
		return err
	}
	refs := map[string]bool{}
	for rows.Next() {
		var stored string
		if err := rows.Scan(&stored); err != nil {
			rows.Close()
			return err
		}
		if abs, err := filepath.Abs(stored); err == nil {
			refs[abs] = true
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}

	cutoff := time.Now().Add(-orphanGrace)
	return filepath.Walk(absRoot, func(path string, info os.FileInfo, walkErr error) error {
		if walkErr != nil {
			return nil
		}
		if info.IsDir() {
			return nil
		}
		if info.ModTime().After(cutoff) || refs[path] {
			return nil
		}
		if err := os.Remove(path); err != nil {
			log.Printf("retention orphan remove %s: %v", path, err)
			return nil
		}
		rep.MediaFilesRemoved++
		return nil
	})
}

// referenced reports whether any remaining row still points at a media path.
func (p Pruner) referenced(ctx context.Context, path string) (bool, error) {
	var n int
	err := p.DB.QueryRow(ctx, `
		SELECT (
			(SELECT count(*) FROM articles WHERE source_image_path = $1) +
			(SELECT count(*) FROM source_images WHERE local_path = $1)
		)`, path).Scan(&n)
	return n > 0, err
}

// pruneRuns removes collector_runs older than MaxRunsAge.
func (p Pruner) pruneRuns(ctx context.Context, rep *Report) error {
	tag, err := p.DB.Exec(ctx,
		`DELETE FROM collector_runs WHERE started_at < now() - $1::interval`,
		fmt.Sprintf("%d seconds", int(p.Conf.MaxRunsAge.Seconds())))
	if err != nil {
		return fmt.Errorf("prune runs: %w", err)
	}
	rep.RunsDeleted += int(tag.RowsAffected())
	return nil
}

// pruneAttempts removes publish_attempts older than MaxAttemptsAge.
func (p Pruner) pruneAttempts(ctx context.Context, rep *Report) error {
	tag, err := p.DB.Exec(ctx,
		`DELETE FROM publish_attempts WHERE created_at < now() - $1::interval`,
		fmt.Sprintf("%d seconds", int(p.Conf.MaxAttemptsAge.Seconds())))
	if err != nil {
		return fmt.Errorf("prune attempts: %w", err)
	}
	rep.AttemptsDeleted += int(tag.RowsAffected())
	return nil
}

// removeMediaFile deletes a stored image path. Storage paths come from
// media/storage.SaveRemote, which joins the configured root into the path
// (MEDIA_DIR=./var/media yields "var/media/ab/cd/digest.jpg"). Removal must
// resolve exactly like storage wrote the file: relative paths are resolved
// against the same working directory the process runs in, absolute paths
// must stay under the media root. Parent traversal ("..") is refused.
func removeMediaFile(root, path string) error {
	if strings.TrimSpace(path) == "" {
		return nil
	}
	if containsDotDot(path) {
		return fmt.Errorf("refusing path with parent traversal: %s", path)
	}
	cleaned := filepathClean(path)
	rootClean := ""
	if root != "" {
		rootClean = filepathClean(root)
	}
	if strings.HasPrefix(cleaned, "/") {
		if rootClean != "" {
			rootAbs := strings.HasPrefix(rootClean, "/")
			var prefix string
			if rootAbs {
				prefix = rootClean
			} else {
				prefix = filepath.Join(workingDir(), rootClean)
			}
			if cleaned != prefix && !strings.HasPrefix(cleaned, prefix+"/") {
				return fmt.Errorf("refusing to remove file outside media root: %s", path)
			}
		}
		if err := removeIfExists(cleaned); err != nil {
			return err
		}
		return nil
	}
	// Relative stored path: it already carries the root prefix when the root
	// itself is relative (the production default). Resolve against CWD.
	full := cleaned
	if rootClean != "" && strings.HasPrefix(rootClean, "/") {
		// Absolute media root with a relative stored path: join them.
		full = filepath.Join(rootClean, cleaned)
	}
	if err := removeIfExists(full); err != nil {
		return err
	}
	return nil
}

func removeIfExists(path string) error {
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

func containsDotDot(p string) bool {
	for _, part := range strings.Split(p, "/") {
		if part == ".." {
			return true
		}
	}
	return false
}

var workingDir = func() string {
	if wd, err := os.Getwd(); err == nil {
		return wd
	}
	return "."
}

func filepathClean(p string) string {
	abs := strings.HasPrefix(p, "/")
	parts := strings.Split(p, "/")
	var out []string
	for _, part := range parts {
		switch part {
		case "", ".":
			continue
		case "..":
			if len(out) > 0 {
				out = out[:len(out)-1]
			}
			continue
		default:
			out = append(out, part)
		}
	}
	joined := strings.Join(out, "/")
	if abs {
		return "/" + joined
	}
	return joined
}
