package worker

import (
	"context"
	"log"
	"math/rand"
	"strings"
	"sync/atomic"
	"time"

	"github.com/d3l4var/Newsavar/internal/publisher/queue"
	"github.com/d3l4var/Newsavar/internal/telegram/client"
)

type Queue interface {
	Claim(context.Context, string, time.Duration) (*queue.Claimed, error)
	MarkPublished(context.Context, int64, int64) error
	MarkRetry(context.Context, int64, string, time.Time) error
	MarkFailed(context.Context, int64, string) error
}
type ContentResolver interface {
	Resolve(ctx context.Context, contentID int64) (title, body, imageURL, imagePath, chatID, botToken string, err error)
}

// AttributionResolver is an optional extension of ContentResolver. When the
// resolver can also report the source name and the editorial subcategory, the
// worker appends them to the caption so every published post names its origin.
type AttributionResolver interface {
	ResolveAttribution(ctx context.Context, contentID int64) (sourceName, categoryLabel string, err error)
}
type Worker struct {
	Store    Queue
	Telegram client.Sender
	// ClientFor builds a Telegram client for a channel's own bot token
	// (per-page bots). When nil (or the token is empty), the default
	// Telegram client (env TELEGRAM_BOT_TOKEN) is used.
	ClientFor               func(token string) client.Sender
	Content                 ContentResolver
	WorkerID                string
	Lease, Poll, MaxBackoff time.Duration
	// Heartbeat is stamped after every loop iteration so /health can tell a
	// running worker from a dead one.
	Heartbeat *atomic.Int64

	clients map[string]client.Sender // lazy per-token cache (single goroutine)
}

func (w Worker) Run(ctx context.Context) error {
	if w.WorkerID == "" {
		w.WorkerID = "publisher-1"
	}
	if w.Lease <= 0 {
		w.Lease = 2 * time.Minute
	}
	if w.Poll <= 0 {
		w.Poll = 2 * time.Second
	}
	if w.MaxBackoff <= 0 {
		w.MaxBackoff = 10 * time.Minute
	}
	ticker := time.NewTicker(w.Poll)
	defer ticker.Stop()
	for {
		if err := w.step(ctx); err != nil {
			log.Printf("publisher worker: %v", err)
		}
		if w.Heartbeat != nil {
			w.Heartbeat.Store(time.Now().Unix())
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
		}
	}
}
func (w Worker) step(ctx context.Context) error {
	if w.Store == nil || w.Telegram == nil || w.Content == nil {
		return context.Canceled
	}
	j, err := w.Store.Claim(ctx, w.WorkerID, w.Lease)
	if err != nil {
		return err
	}
	if j == nil {
		return nil
	}
	title, body, img, imagePath, chat, botToken, err := w.Content.Resolve(ctx, j.ContentID)
	if err != nil {
		return w.retryOrFail(ctx, j, err)
	}
	if img == "" {
		return w.Store.MarkFailed(ctx, j.ID, "publish blocked: missing source image")
	}
	// The stored body stays FULL (the site renders it); the caption is fit to
	// Telegram's photo-caption limit here, at send time. The attribution footer
	// (subcategory + source) is reserved up front so it is never truncated.
	sourceName, categoryLabel := "", ""
	if ar, ok := w.Content.(AttributionResolver); ok {
		if sn, cl, aerr := ar.ResolveAttribution(ctx, j.ContentID); aerr != nil {
			log.Printf("publisher worker: attribution for content %d: %v", j.ContentID, aerr)
		} else {
			sourceName, categoryLabel = sn, cl
		}
	}
	footer := attributionFooter(sourceName, categoryLabel)
	fitted, ok := client.FitBodyWithSuffix(title, body, footer)
	if !ok {
		return w.Store.MarkFailed(ctx, j.ID, client.ErrCaptionTooLong.Error())
	}
	caption := client.NormalizeText(title + "\n\n" + fitted)
	if footer != "" {
		caption = client.NormalizeText(caption + "\n\n" + footer)
	}
	if err := client.ValidateCaption(caption); err != nil {
		return w.Store.MarkFailed(ctx, j.ID, err.Error())
	}
	sender := w.Telegram
	if w.ClientFor != nil && strings.TrimSpace(botToken) != "" {
		if w.clients == nil {
			w.clients = map[string]client.Sender{}
		}
		var ok bool
		if sender, ok = w.clients[botToken]; !ok {
			sender = w.ClientFor(botToken)
			w.clients[botToken] = sender
		}
	}
	msgID, err := sender.SendPhoto(ctx, chat, img, imagePath, caption)
	if err != nil {
		return w.retryOrFail(ctx, j, err)
	}
	return w.Store.MarkPublished(ctx, j.ID, msgID)
}
func (w Worker) retryOrFail(ctx context.Context, j *queue.Claimed, cause error) error {
	// Redact the bot token before the message reaches the database or the log:
	// transport errors quote the full request URL, which embeds the credential.
	msg := client.SanitizeError(cause.Error())
	if !client.Retryable(cause) || j.Attempts >= j.MaxAttempts {
		return w.Store.MarkFailed(ctx, j.ID, msg)
	}
	if wait, ok := client.RetryAfter(cause); ok && wait > 0 {
		return w.Store.MarkRetry(ctx, j.ID, msg, time.Now().Add(wait))
	}
	base := time.Duration(1<<min(j.Attempts, 8)) * time.Second
	jitter := time.Duration(rand.Int63n(int64(2 * time.Second)))
	wait := base + jitter
	if wait > w.MaxBackoff {
		wait = w.MaxBackoff
	}
	return w.Store.MarkRetry(ctx, j.ID, msg, time.Now().Add(wait))
}
func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// attributionFooter renders the trailing credit block: editorial subcategory
// first, then the source name. Both are optional, and the block is empty when
// neither is known so the caption never ends with stray separators.
func attributionFooter(sourceName, categoryLabel string) string {
	parts := make([]string, 0, 2)
	if s := strings.TrimSpace(categoryLabel); s != "" {
		parts = append(parts, "🗂 دسته: "+s)
	}
	if s := strings.TrimSpace(sourceName); s != "" {
		parts = append(parts, "📰 منبع: "+s)
	}
	return strings.Join(parts, "\n")
}

// StepForTest runs exactly one worker iteration. It is intentionally a thin wrapper
// around the production step so integration tests exercise the same state machine.
func (w Worker) StepForTest(ctx context.Context) error { return w.step(ctx) }
