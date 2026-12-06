package validator

import (
	"context"
	collectservice "github.com/d3l4var/Newsavar/internal/collector/service"
	"github.com/d3l4var/Newsavar/internal/media/domain"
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
