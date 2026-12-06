package automation

import (
	"strings"
	"testing"
	"unicode/utf8"

	telegram "github.com/d3l4var/Newsavar/internal/telegram/client"
)

func TestFitBodyLeavesShortBodiesUntouched(t *testing.T) {
	title := "عنوان کوتاه"
	body := "متن کوتاه خبر"
	got, ok := telegram.FitBody(title, body)
	if !ok {
		t.Fatalf("FitBody(%q, %q) = ok=false, want true", title, body)
	}
	if got != telegram.NormalizeText(body) {
		t.Fatalf("FitBody = %q, want %q", got, body)
	}
}

func TestFitBodyTruncatesToCaptionLimit(t *testing.T) {
	title := strings.Repeat("ت", 50)
	body := strings.Repeat("ب", 2000)
	got, ok := telegram.FitBody(title, body)
	if !ok {
		t.Fatalf("FitBody = ok=false, want true")
	}
	caption := telegram.NormalizeText(title + "\n\n" + got)
	if n := utf8.RuneCountInString(caption); n > telegram.MaxPhotoCaptionRunes {
		t.Fatalf("caption has %d runes, limit %d", n, telegram.MaxPhotoCaptionRunes)
	}
	if !strings.HasSuffix(got, "…") {
		t.Fatalf("truncated body should end with ellipsis, got %q", got)
	}
}

func TestFitBodyRejectsWhenTitleAloneIsTooLong(t *testing.T) {
	title := strings.Repeat("ت", telegram.MaxPhotoCaptionRunes)
	if _, ok := telegram.FitBody(title, "بدن"); ok {
		t.Fatalf("FitBody should fail when the title alone exceeds the caption limit")
	}
}

func TestFitBodyParsedOutputFitsExactly(t *testing.T) {
	// Body shaped like a real Persian editor reply (see seed demo profile).
	title := strings.Repeat("ت", 90)
	body := strings.Repeat("ب", 960)
	got, ok := telegram.FitBody(title, body)
	if !ok {
		t.Fatalf("FitBody = ok=false, want true")
	}
	if n := utf8.RuneCountInString(telegram.NormalizeText(title + "\n\n" + got)); n > telegram.MaxPhotoCaptionRunes {
		t.Fatalf("resulting caption has %d runes, limit %d", n, telegram.MaxPhotoCaptionRunes)
	}
}
