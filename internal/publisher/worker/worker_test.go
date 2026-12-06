package worker

import (
	"context"
	"errors"
	"github.com/d3l4var/Newsavar/internal/publisher/queue"
	"github.com/d3l4var/Newsavar/internal/telegram/client"
	"strings"
	"testing"
	"time"
)

type fakeQueue struct {
	job                        *queue.Claimed
	published, failed, retried bool
	lastErr                    string
}

func (f *fakeQueue) Claim(context.Context, string, time.Duration) (*queue.Claimed, error) {
	j := f.job
	f.job = nil
	return j, nil
}
func (f *fakeQueue) MarkPublished(context.Context, int64, int64) error {
	f.published = true
	return nil
}
func (f *fakeQueue) MarkRetry(_ context.Context, _ int64, msg string, _ time.Time) error {
	f.retried = true
	f.lastErr = msg
	return nil
}
func (f *fakeQueue) MarkFailed(_ context.Context, _ int64, msg string) error {
	f.failed = true
	f.lastErr = msg
	return nil
}

type fakeContent struct {
	title, body, img, chat, token string
	err                           error
}

func (f fakeContent) Resolve(context.Context, int64) (string, string, string, string, string, string, error) {
	return f.title, f.body, f.img, "", f.chat, f.token, f.err
}

type fakeTelegram struct {
	msgID   int64
	err     error
	sent    bool
	token   string
	caption string
}

func (f *fakeTelegram) SendPhoto(_ context.Context, _, _, _, caption string) (int64, error) {
	f.sent = true
	f.caption = caption
	return f.msgID, f.err
}
func (f *fakeTelegram) SendMessage(context.Context, string, string) (int64, error) { return 0, nil }
func TestWorkerPublishesImageJob(t *testing.T) {
	q := &fakeQueue{job: &queue.Claimed{ID: 1, ContentID: 2, Attempts: 1, MaxAttempts: 5}}
	tg := &fakeTelegram{msgID: 77}
	w := Worker{Store: q, Telegram: tg, Content: fakeContent{title: "T", body: "B", img: "https://img/x.jpg", chat: "@c"}}
	if err := w.step(context.Background()); err != nil {
		t.Fatal(err)
	}
	if !q.published || !tg.sent {
		t.Fatalf("q=%+v tg=%+v", q, tg)
	}
}
func TestWorkerBlocksMissingImage(t *testing.T) {
	q := &fakeQueue{job: &queue.Claimed{ID: 1, ContentID: 2, Attempts: 1, MaxAttempts: 5}}
	tg := &fakeTelegram{}
	w := Worker{Store: q, Telegram: tg, Content: fakeContent{title: "T", body: "B", chat: "@c"}}
	if err := w.step(context.Background()); err != nil {
		t.Fatal(err)
	}
	if !q.failed || tg.sent {
		t.Fatalf("q=%+v tg=%+v", q, tg)
	}
}
func TestWorkerRetryableTransport(t *testing.T) {
	q := &fakeQueue{job: &queue.Claimed{ID: 1, ContentID: 2, Attempts: 1, MaxAttempts: 5}}
	tg := &fakeTelegram{err: errors.New("temporary")}
	w := Worker{Store: q, Telegram: tg, Content: fakeContent{title: "T", body: "B", img: "https://img/x.jpg", chat: "@c"}}
	_ = w.step(context.Background())
	if !q.failed && !q.retried {
		t.Fatalf("expected terminal or retry handling")
	}
}

// TestWorkerUsesChannelBotToken ensures a job whose channel owns a bot token
// publishes through the per-token client, not the default one.
func TestWorkerUsesChannelBotToken(t *testing.T) {
	q := &fakeQueue{job: &queue.Claimed{ID: 1, ContentID: 2, Attempts: 1, MaxAttempts: 5}}
	defaultBot := &fakeTelegram{}
	channelBot := &fakeTelegram{msgID: 9}
	factory := func(token string) client.Sender { return channelBot }
	w := Worker{
		Store: q, Telegram: defaultBot, ClientFor: factory,
		Content: fakeContent{title: "T", body: "B", img: "https://img/x.jpg", chat: "@c", token: "111:chanbot"},
	}
	if err := w.step(context.Background()); err != nil {
		t.Fatal(err)
	}
	if defaultBot.sent || !channelBot.sent || !q.published {
		t.Fatalf("defaultBot.sent=%v channelBot.sent=%v published=%v", defaultBot.sent, channelBot.sent, q.published)
	}
}

// fakeAttributedContent also implements AttributionResolver.
type fakeAttributedContent struct {
	fakeContent
	source, category string
}

func (f fakeAttributedContent) ResolveAttribution(context.Context, int64) (string, string, error) {
	return f.source, f.category, nil
}

// TestWorkerCaptionCarriesAttribution ensures every published caption ends with
// the subcategory and source credit, in that order.
func TestWorkerCaptionCarriesAttribution(t *testing.T) {
	q := &fakeQueue{job: &queue.Claimed{ID: 1, ContentID: 2, Attempts: 1, MaxAttempts: 5}}
	tg := &fakeTelegram{msgID: 7}
	w := Worker{Store: q, Telegram: tg, Content: fakeAttributedContent{
		fakeContent: fakeContent{title: "عنوان", body: "متن خبر", img: "https://img/x.jpg", chat: "@c"},
		source:      "TechCrunch",
		category:    "توسعه، کدنویسی و نوآوری",
	}}
	if err := w.step(context.Background()); err != nil {
		t.Fatal(err)
	}
	if !q.published || !tg.sent {
		t.Fatalf("q=%+v tg=%+v", q, tg)
	}
	for _, want := range []string{"عنوان", "دسته: توسعه، کدنویسی و نوآوری", "منبع: TechCrunch"} {
		if !strings.Contains(tg.caption, want) {
			t.Fatalf("caption missing %q: %q", want, tg.caption)
		}
	}
	if strings.Index(tg.caption, "دسته:") > strings.Index(tg.caption, "منبع:") {
		t.Fatalf("subcategory must precede source: %q", tg.caption)
	}
}

// TestWorkerCaptionWithoutAttribution keeps the caption clean when the
// resolver cannot report a source or category.
func TestWorkerCaptionWithoutAttribution(t *testing.T) {
	q := &fakeQueue{job: &queue.Claimed{ID: 1, ContentID: 2, Attempts: 1, MaxAttempts: 5}}
	tg := &fakeTelegram{msgID: 7}
	w := Worker{Store: q, Telegram: tg, Content: fakeContent{title: "T", body: "B", img: "https://img/x.jpg", chat: "@c"}}
	if err := w.step(context.Background()); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(tg.caption, "منبع:") || strings.Contains(tg.caption, "دسته:") {
		t.Fatalf("unexpected attribution: %q", tg.caption)
	}
}

// TestWorkerRedactsBotTokenInStoredError is the regression guard for the token
// leak: net/http quotes the request URL in transport errors, and that URL
// carries the bot token, so whatever reaches the queue must be masked.
func TestWorkerRedactsBotTokenInStoredError(t *testing.T) {
	leak := `Post "https://api.telegram.org/bot8806662230:AAHKRes9xkQs3b9P85azRdYQU/sendPhoto": dial tcp: i/o timeout`
	q := &fakeQueue{job: &queue.Claimed{ID: 1, ContentID: 2, Attempts: 5, MaxAttempts: 5}}
	tg := &fakeTelegram{err: &client.TransportError{Err: errors.New(leak)}}
	w := Worker{Store: q, Telegram: tg, Content: fakeContent{title: "T", body: "B", img: "https://img/x.jpg", chat: "@c"}}
	if err := w.step(context.Background()); err != nil {
		t.Fatal(err)
	}
	if !q.failed {
		t.Fatalf("expected terminal failure, q=%+v", q)
	}
	if strings.Contains(q.lastErr, "AAHKRes9xkQs3b9P85azRdYQU") {
		t.Fatalf("bot token leaked into the queue: %q", q.lastErr)
	}
	if !strings.Contains(q.lastErr, "bot***:***") {
		t.Fatalf("expected masked placeholder, got %q", q.lastErr)
	}
}
