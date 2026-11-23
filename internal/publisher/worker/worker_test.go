package worker

import (
	"context"
	"errors"
	"example.com/news-platform/internal/publisher/queue"
	"example.com/news-platform/internal/telegram/client"
	"strings"
	"testing"
	"time"
)

type fakeQueue struct {
	job                        *queue.Claimed
	published, failed, retried bool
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
func (f *fakeQueue) MarkRetry(context.Context, int64, string, time.Time) error {
	f.retried = true
	return nil
}
func (f *fakeQueue) MarkFailed(context.Context, int64, string) error { f.failed = true; return nil }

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
