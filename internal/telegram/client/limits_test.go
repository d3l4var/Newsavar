package client

import (
	"strings"
	"testing"
	"unicode/utf8"
)

func TestMessageLimits(t *testing.T) {
	if err := ValidateMessage(strings.Repeat("a", MaxMessageRunes)); err != nil {
		t.Fatal(err)
	}
	if err := ValidateMessage(strings.Repeat("a", MaxMessageRunes+1)); err != ErrMessageTooLong {
		t.Fatalf("got %v", err)
	}
	if err := ValidateCaption(strings.Repeat("a", MaxPhotoCaptionRunes)); err != nil {
		t.Fatal(err)
	}
	if err := ValidateCaption(strings.Repeat("a", MaxPhotoCaptionRunes+1)); err != ErrCaptionTooLong {
		t.Fatalf("got %v", err)
	}
}

// TestFitBodyWithSuffixReservesRoom ensures the attribution footer is never
// truncated: the body is shortened so title+body+footer fit the 1024-rune cap.
func TestFitBodyWithSuffixReservesRoom(t *testing.T) {
	title := "عنوان خبر"
	footer := "🗂 دسته: توسعه، کدنویسی و نوآوری\n📰 منبع: TechCrunch"
	body := strings.Repeat("متن ", 400) // 2000 runes, far over the caption limit
	fitted, ok := FitBodyWithSuffix(title, body, footer)
	if !ok {
		t.Fatal("expected a publishable caption")
	}
	caption := NormalizeText(title + "\n\n" + fitted + "\n\n" + footer)
	if n := utf8.RuneCountInString(caption); n > MaxPhotoCaptionRunes {
		t.Fatalf("caption %d runes exceeds limit %d", n, MaxPhotoCaptionRunes)
	}
	if !strings.HasSuffix(caption, footer) {
		t.Fatalf("footer was truncated: %q", caption)
	}
	if !strings.HasSuffix(fitted, "…") {
		t.Fatalf("expected ellipsis on trimmed body: %q", fitted)
	}
}

// TestFitBodyWithSuffixRejectsOversizedTitle fails closed when the title plus
// footer alone cannot fit, instead of publishing a truncated credit.
func TestFitBodyWithSuffixRejectsOversizedTitle(t *testing.T) {
	title := strings.Repeat("ط", MaxPhotoCaptionRunes)
	footer := "📰 منبع: X"
	if _, ok := FitBodyWithSuffix(title, "body", footer); ok {
		t.Fatal("expected ok=false for an oversized title")
	}
}

// TestFitBodyUnchangedWithoutSuffix guards the legacy behaviour.
func TestFitBodyUnchangedWithoutSuffix(t *testing.T) {
	got, ok := FitBody("T", "B")
	if !ok || got != "B" {
		t.Fatalf("got %q ok=%v", got, ok)
	}
}
