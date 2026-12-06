package collector

import (
	"context"
	"testing"

	"github.com/d3l4var/Newsavar/internal/collector/domain"
	mediadomain "github.com/d3l4var/Newsavar/internal/media/domain"
)

type fakeCollector struct{ name string }

func (f fakeCollector) Name() string { return f.name }
func (f fakeCollector) Collect(context.Context) ([]domain.Item, error) {
	return []domain.Item{{ExternalID: "1", Image: mediadomain.SourceImage{URL: "https://x/i.jpg", Valid: true}}}, nil
}

func TestRegistryRegisterAndRun(t *testing.T) {
	r := NewRegistry()
	if err := r.Register(fakeCollector{name: "source-a"}); err != nil {
		t.Fatal(err)
	}
	if err := r.Register(fakeCollector{name: "source-a"}); err == nil {
		t.Fatal("expected duplicate error")
	}
	items, err := r.Run(context.Background(), "source-a")
	if err != nil || len(items) != 1 {
		t.Fatalf("run failed: %v %#v", err, items)
	}
}
