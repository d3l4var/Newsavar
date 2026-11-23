package domain

import (
	"context"
	"time"

	mediadomain "example.com/news-platform/internal/media/domain"
)

type Item struct {
	ExternalID  string
	URL         string
	Title       string
	Body        string
	PublishedAt *time.Time
	Image       mediadomain.SourceImage
}

type Collector interface {
	Name() string
	Collect(ctx context.Context) ([]Item, error)
}
