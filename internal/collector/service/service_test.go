package service

import (
	"context"
	"testing"

	"github.com/d3l4var/Newsavar/internal/collector"
	collectordomain "github.com/d3l4var/Newsavar/internal/collector/domain"
	mediadomain "github.com/d3l4var/Newsavar/internal/media/domain"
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
