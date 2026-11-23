package validator

import (
	"context"
	collectservice "example.com/news-platform/internal/collector/service"
	"example.com/news-platform/internal/media/domain"
)

type ServiceAdapter struct{ Validator }

func (a ServiceAdapter) ValidateRemote(ctx context.Context, src domain.SourceImage) (domain.SourceImage, error) {
	r, err := a.Validator.ValidateRemote(ctx, src)
	if err != nil {
		return domain.SourceImage{}, err
	}
	return r.Image, nil
}

var _ collectservice.ImageValidationResult = ServiceAdapter{}
