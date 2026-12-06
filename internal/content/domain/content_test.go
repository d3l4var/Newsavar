package domain

import (
	"testing"

	mediadomain "github.com/d3l4var/Newsavar/internal/media/domain"
)

func TestValidateForPublishRequiresSourceImage(t *testing.T) {
	output := Output{Title: "title", Body: "body"}
	if err := output.ValidateForPublish(1000); err == nil {
		t.Fatal("expected publication to be blocked without source image")
	}
}

func TestValidateForPublishAcceptsValidatedSourceImage(t *testing.T) {
	output := Output{
		Title: "title",
		Body:  "body",
		Image: mediadomain.SourceImage{URL: "https://example.test/image.jpg", Valid: true},
	}
	if err := output.ValidateForPublish(1000); err != nil {
		t.Fatalf("expected valid output, got %v", err)
	}
}

func TestValidateForPublishEnforcesLength(t *testing.T) {
	output := Output{
		Title: "title",
		Body:  "123456",
		Image: mediadomain.SourceImage{URL: "https://example.test/image.jpg", Valid: true},
	}
	if err := output.ValidateForPublish(5); err == nil {
		t.Fatal("expected length validation failure")
	}
}
