package service

import (
	"context"
	"fmt"
	"time"

	"github.com/d3l4var/Newsavar/internal/collector"
	"github.com/d3l4var/Newsavar/internal/collector/domain"
	mediadomain "github.com/d3l4var/Newsavar/internal/media/domain"
)

type RunResult struct {
	Source       string    `json:"source"`
	StartedAt    time.Time `json:"started_at"`
	FinishedAt   time.Time `json:"finished_at"`
	ItemsSeen    int       `json:"items_seen"`
	ItemsSkipped int       `json:"items_skipped"`
	ItemsStored  int       `json:"items_stored"`
	ItemsReady   int       `json:"items_ready"`
}
type RunRecorder interface {
	StartRun(context.Context, string, time.Time) (int64, error)
	FinishRun(context.Context, int64, RunResult, error) error
}
type SourceStore interface {
	GetID(context.Context, string) (int64, error)
	UpsertArticle(context.Context, int64, domain.Item) (int64, bool, error)
}
type ImageStore interface {
	Upsert(context.Context, int64, mediadomain.SourceImage) error
}
type RemoteImageStore interface {
	SaveRemote(context.Context, mediadomain.SourceImage) (mediadomain.SourceImage, error)
}
type ImageValidationResult interface {
	ValidateRemote(context.Context, mediadomain.SourceImage) (mediadomain.SourceImage, error)
}
type Service struct {
	Registry   *collector.Registry
	Runs       RunRecorder
	Sources    SourceStore
	Images     ImageStore
	ImageCheck ImageValidationResult
}

func (s Service) Run(ctx context.Context, source string) (RunResult, error) {
	started := time.Now()
	result := RunResult{Source: source, StartedAt: started}
	if s.Registry == nil {
		return result, fmt.Errorf("collector registry is required")
	}
	c, ok := s.Registry.Get(source)
	if !ok {
		result.FinishedAt = time.Now()
		return result, fmt.Errorf("collector %q not found", source)
	}
	var runID int64
	if s.Runs != nil {
		if id, err := s.Runs.StartRun(ctx, source, started); err == nil {
			runID = id
		}
	}
	items, err := c.Collect(ctx)
	result.ItemsSeen = len(items)
	if err != nil {
		result.FinishedAt = time.Now()
		s.finish(ctx, runID, result, err)
		return result, err
	}
	if s.Sources == nil {
		for _, item := range items {
			if item.Image.Validate() != nil {
				result.ItemsSkipped++
				continue
			}
			result.ItemsReady++
		}
		result.FinishedAt = time.Now()
		s.finish(ctx, runID, result, nil)
		return result, nil
	}
	sourceID, err := s.Sources.GetID(ctx, source)
	if err != nil {
		result.FinishedAt = time.Now()
		s.finish(ctx, runID, result, err)
		return result, err
	}
	for _, item := range items {
		if err := item.Image.Validate(); err != nil {
			result.ItemsSkipped++
			continue
		}
		if s.ImageCheck == nil {
			result.FinishedAt = time.Now()
			err := fmt.Errorf("image validator is required for persisted collector runs")
			s.finish(ctx, runID, result, err)
			return result, err
		}
		checked, err := s.ImageCheck.ValidateRemote(ctx, item.Image)
		if err != nil {
			result.ItemsSkipped++
			continue
		}
		item.Image = checked
		if rs, ok := s.Images.(RemoteImageStore); ok {
			stored, storeErr := rs.SaveRemote(ctx, item.Image)
			if storeErr != nil {
				result.ItemsSkipped++
				continue
			}
			item.Image = stored
		}
		articleID, _, err := s.Sources.UpsertArticle(ctx, sourceID, item)
		if err != nil {
			result.FinishedAt = time.Now()
			s.finish(ctx, runID, result, err)
			return result, err
		}
		if s.Images != nil {
			if err := s.Images.Upsert(ctx, articleID, item.Image); err != nil {
				result.FinishedAt = time.Now()
				s.finish(ctx, runID, result, err)
				return result, err
			}
		}
		result.ItemsStored++
		result.ItemsReady++
	}
	result.FinishedAt = time.Now()
	s.finish(ctx, runID, result, nil)
	return result, nil
}
func (s Service) finish(ctx context.Context, id int64, r RunResult, err error) {
	if s.Runs != nil && id != 0 {
		_ = s.Runs.FinishRun(ctx, id, r, err)
	}
}

var _ domain.Collector
