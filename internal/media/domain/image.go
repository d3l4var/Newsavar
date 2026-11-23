package domain

import (
	"errors"
	"strings"
)

var (
	ErrMissingSourceImage = errors.New("source image is required")
	ErrInvalidSourceImage = errors.New("source image is invalid")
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
