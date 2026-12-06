package domain

import (
	"context"
	"time"

	mediadomain "github.com/d3l4var/Newsavar/internal/media/domain"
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
