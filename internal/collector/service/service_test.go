package service

import (
	"context"
	"testing"

	"example.com/news-platform/internal/collector"
	collectordomain "example.com/news-platform/internal/collector/domain"
	mediadomain "example.com/news-platform/internal/media/domain"
)

type fake struct{}

func (fake) Name() string { return "source" }
func (fake) Collect(context.Context) ([]collectordomain.Item, error) {
	return []collectordomain.Item{{Image: mediadomain.SourceImage{URL: "https://example.com/a.jpg", Valid: true}}}, nil
}
func TestRun(t *testing.T) {
	r := collector.NewRegistry()
	if err := r.Register(fake{}); err != nil {
		t.Fatal(err)
	}
	got, err := (Service{Registry: r}).Run(context.Background(), "source")
	if err != nil {
		t.Fatal(err)
	}
	if got.ItemsReady != 1 {
		t.Fatalf("%+v", got)
	}
}
