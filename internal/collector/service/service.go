package service

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/d3l4var/Newsavar/internal/collector"
	"github.com/d3l4var/Newsavar/internal/collector/domain"
	mediadomain "github.com/d3l4var/Newsavar/internal/media/domain"
)

// itemConcurrency bounds the per-item image fetch/validate/store pipeline.
const itemConcurrency = 6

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
	// Items are independent, and each one downloads and validates an image. Doing
	// that serially took ~7 minutes per feed (measured: avg 426s for completed
	// runs), which is longer than the 10-minute schedule, so the collector could
	// never keep up with 59 sources. Bounded parallelism fixes the rate without
	// unbounded load on the network or the pool.
	itemCtx, cancelItems := context.WithCancel(ctx)
	defer cancelItems()
	var (
		mu       sync.Mutex
		firstErr error
	)
	sem := make(chan struct{}, itemConcurrency)
	var wg sync.WaitGroup
	for _, item := range items {
		mu.Lock()
		failed := firstErr != nil
		mu.Unlock()
		if failed {
			break
		}
		sem <- struct{}{}
		wg.Add(1)
		go func(item domain.Item) {
			defer wg.Done()
			defer func() { <-sem }()
			fail := func(err error) {
				mu.Lock()
				if firstErr == nil {
					firstErr = err
				}
				mu.Unlock()
				cancelItems()
			}
			if err := item.Image.Validate(); err != nil {
				mu.Lock()
				result.ItemsSkipped++
				mu.Unlock()
				return
			}
			if s.ImageCheck == nil {
				fail(fmt.Errorf("image validator is required for persisted collector runs"))
				return
			}
			checked, err := s.ImageCheck.ValidateRemote(itemCtx, item.Image)
			if err != nil {
				mu.Lock()
				result.ItemsSkipped++
				mu.Unlock()
				return
			}
			item.Image = checked
			if rs, ok := s.Images.(RemoteImageStore); ok {
				stored, storeErr := rs.SaveRemote(itemCtx, item.Image)
				if storeErr != nil {
					mu.Lock()
					result.ItemsSkipped++
					mu.Unlock()
					return
				}
				item.Image = stored
			}
			articleID, _, err := s.Sources.UpsertArticle(itemCtx, sourceID, item)
			if err != nil {
				fail(err)
				return
			}
			if s.Images != nil {
				if err := s.Images.Upsert(itemCtx, articleID, item.Image); err != nil {
					fail(err)
					return
				}
			}
			mu.Lock()
			result.ItemsStored++
			result.ItemsReady++
			mu.Unlock()
		}(item)
	}
	wg.Wait()
	if firstErr != nil {
		result.FinishedAt = time.Now()
		s.finish(ctx, runID, result, firstErr)
		return result, firstErr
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
