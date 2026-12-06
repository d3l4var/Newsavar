package domain

import (
	"errors"
	"fmt"
	"strings"
)

var (
	ErrMissingSourceImage = errors.New("source image is required")
	ErrInvalidSourceImage = errors.New("source image is invalid")
	// ErrPhotoTooLarge / ErrPhotoAspect describe images that are valid files but
	// that Telegram's sendPhoto endpoint rejects server-side.
	ErrPhotoTooLarge  = errors.New("source image exceeds telegram photo dimensions")
	ErrPhotoAspectBad = errors.New("source image aspect ratio exceeds telegram photo limit")
)

// Telegram's sendPhoto server-side limits. An image outside them is rejected
// with PHOTO_INVALID_DIMENSIONS, which is NOT retryable — the job would become a
// permanent dead letter after burning every attempt. Rejecting it here keeps it
// out of the publish queue entirely.
const (
	TelegramMaxPhotoDimensionSum = 10000 // width + height
	TelegramMaxPhotoAspectRatio  = 20    // longest side / shortest side
)

type SourceImage struct {
	URL       string
	LocalPath string
	MIMEType  string
	Width     int
	Height    int
	SHA256    string
	Caption   string
	Source    string
	Valid     bool
}

func (i SourceImage) Publishable() bool {
	return i.Valid && strings.TrimSpace(i.URL) != ""
}

func (i SourceImage) Validate() error {
	if strings.TrimSpace(i.URL) == "" {
		return ErrMissingSourceImage
	}
	if !i.Valid {
		return ErrInvalidSourceImage
	}
	return nil
}

// CheckTelegramPhotoDimensions reports whether an image of width x height can be
// sent with sendPhoto. Unknown (non-positive) dimensions are treated as
// unverifiable and pass, so a decoder that cannot report size never blocks an
// otherwise valid image.
func CheckTelegramPhotoDimensions(width, height int) error {
	if width <= 0 || height <= 0 {
		return nil
	}
	if width+height > TelegramMaxPhotoDimensionSum {
		return fmt.Errorf("%w: %dx%d (sum %d > %d)", ErrPhotoTooLarge, width, height, width+height, TelegramMaxPhotoDimensionSum)
	}
	long, short := width, height
	if short > long {
		long, short = short, long
	}
	if long/short > TelegramMaxPhotoAspectRatio {
		return fmt.Errorf("%w: %dx%d (ratio %d > %d)", ErrPhotoAspectBad, width, height, long/short, TelegramMaxPhotoAspectRatio)
	}
	return nil
}
