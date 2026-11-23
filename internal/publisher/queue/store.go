package queue

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Store struct{ DB *pgxpool.Pool }

var (
	ErrPublicationUnavailable = errors.New("publication is unavailable: content must be approved with a validated source image and the channel must be enabled")
)

func (s Store) Enqueue(ctx context.Context, contentID, channelID int64, when time.Time) error {
	if contentID <= 0 || channelID <= 0 {
		return fmt.Errorf("contentID and channelID are required")
	}
	tag, err := s.DB.Exec(ctx, `
        INSERT INTO telegram_publish_jobs(content_output_id,channel_id,status,scheduled_at,available_at)
        SELECT $1,$2,CASE WHEN $3<=now() THEN 'ready' ELSE 'scheduled' END,$3,$3
        WHERE EXISTS (
            SELECT 1 FROM content_outputs co
            JOIN source_images si ON si.article_id=co.article_id
            WHERE co.id=$1
              AND co.validation_status='approved'
              AND length(trim(co.source_image_url))>0
              AND si.validated_at IS NOT NULL
        )
        AND EXISTS (SELECT 1 FROM telegram_channels WHERE id=$2 AND enabled=true)
        ON CONFLICT DO NOTHING`, contentID, channelID, when)
	if err != nil {
		return fmt.Errorf("enqueue publication: %w", err)
	}
	if tag.RowsAffected() == 1 {
		return nil
	}
	var active bool
	if err := s.DB.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM telegram_publish_jobs WHERE content_output_id=$1 AND channel_id=$2 AND status IN ('scheduled','ready','processing','retry_wait','published'))`, contentID, channelID).Scan(&active); err != nil {
		return fmt.Errorf("check existing publication: %w", err)
	}
	if active {
		return nil // idempotent enqueue
	}
	return ErrPublicationUnavailable
}

type Claimed struct {
	ID          int64
	ContentID   int64
	ChannelID   int64
	Attempts    int
	MaxAttempts int
	ScheduledAt time.Time
}

func (s Store) Claim(ctx context.Context, worker string, lease time.Duration) (*Claimed, error) {
	tx, err := s.DB.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	var j Claimed
	err = tx.QueryRow(ctx, `
        UPDATE telegram_publish_jobs
        SET status='processing', locked_at=now(), lock_owner=$1, attempts=attempts+1, updated_at=now()
        WHERE id=(SELECT id FROM telegram_publish_jobs
                  WHERE status IN ('ready','retry_wait','scheduled')
                    AND available_at<=now() AND scheduled_at<=now()
                    AND attempts < max_attempts
                    AND (locked_at IS NULL OR locked_at < now()-$2::interval)
                  ORDER BY scheduled_at,id FOR UPDATE SKIP LOCKED LIMIT 1)
        RETURNING id, content_output_id, channel_id, attempts, max_attempts, scheduled_at`, worker, fmt.Sprintf("%d seconds", int(lease.Seconds()))).Scan(&j.ID, &j.ContentID, &j.ChannelID, &j.Attempts, &j.MaxAttempts, &j.ScheduledAt)
	if err == pgx.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if err = tx.Commit(ctx); err != nil {
		return nil, err
	}
	return &j, nil
}

func (s Store) MarkPublished(ctx context.Context, id, telegramMsgID int64) error {
	tx, err := s.DB.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	var attempt int
	if err := tx.QueryRow(ctx, `SELECT attempts FROM telegram_publish_jobs WHERE id=$1 AND status='processing' FOR UPDATE`, id).Scan(&attempt); err != nil {
		return fmt.Errorf("publication job %d: %w", id, err)
	}
	if _, err := tx.Exec(ctx, `UPDATE telegram_publish_jobs SET status='published', telegram_message_id=$2, published_at=now(), updated_at=now(), locked_at=NULL, lock_owner=NULL WHERE id=$1 AND status='processing'`, id, telegramMsgID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO publish_attempts(job_id,attempt_no,status) VALUES($1,$2,'published') ON CONFLICT DO NOTHING`, id, attempt); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
func (s Store) MarkRetry(ctx context.Context, id int64, errText string, retryAt time.Time) error {
	tx, err := s.DB.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	var attempt int
	if err := tx.QueryRow(ctx, `SELECT attempts FROM telegram_publish_jobs WHERE id=$1 AND status='processing' FOR UPDATE`, id).Scan(&attempt); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE telegram_publish_jobs SET status='retry_wait', available_at=$2, last_error=$3, updated_at=now(), locked_at=NULL, lock_owner=NULL WHERE id=$1 AND status='processing'`, id, retryAt, errText); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO publish_attempts(job_id,attempt_no,status,error_message) VALUES($1,$2,'failed',$3) ON CONFLICT DO NOTHING`, id, attempt, errText); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
func (s Store) MarkFailed(ctx context.Context, id int64, errText string) error {
	tx, err := s.DB.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	var attempt int
	if err := tx.QueryRow(ctx, `SELECT attempts FROM telegram_publish_jobs WHERE id=$1 AND status='processing' FOR UPDATE`, id).Scan(&attempt); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE telegram_publish_jobs SET status='failed', last_error=$2, updated_at=now(), locked_at=NULL, lock_owner=NULL WHERE id=$1 AND status='processing'`, id, errText); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO publish_attempts(job_id,attempt_no,status,error_message) VALUES($1,$2,'failed',$3) ON CONFLICT DO NOTHING`, id, attempt, errText); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
func (s Store) RecoverStale(ctx context.Context, lease time.Duration) (int64, error) {
	tag, err := s.DB.Exec(ctx, `UPDATE telegram_publish_jobs SET status='retry_wait', available_at=now(), updated_at=now(), locked_at=NULL, lock_owner=NULL, last_error=concat_ws(' ',NULLIF(last_error,''),'[lease recovered]') WHERE status='processing' AND locked_at IS NOT NULL AND locked_at < now()-$1::interval`, fmt.Sprintf("%d seconds", int(lease.Seconds())))
	return tag.RowsAffected(), err
}

type Metrics struct{ Ready, Processing, RetryWait, Failed, Published int64 }

func (s Store) Metrics(ctx context.Context) (Metrics, error) {
	var m Metrics
	err := s.DB.QueryRow(ctx, `SELECT count(*) FILTER(WHERE status IN ('ready','scheduled')),count(*) FILTER(WHERE status='processing'),count(*) FILTER(WHERE status='retry_wait'),count(*) FILTER(WHERE status='failed'),count(*) FILTER(WHERE status='published') FROM telegram_publish_jobs`).Scan(&m.Ready, &m.Processing, &m.RetryWait, &m.Failed, &m.Published)
	return m, err
}
