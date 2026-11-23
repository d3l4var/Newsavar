package client

import (
	"errors"
	"strings"
	"unicode/utf8"
)

const MaxPhotoCaptionRunes = 1024
const MaxMessageRunes = 4096

var ErrMessageTooLong = errors.New("telegram message exceeds 4096 characters")
var ErrCaptionTooLong = errors.New("telegram photo caption exceeds 1024 characters")

func ValidateMessage(text string) error {
	if utf8.RuneCountInString(text) > MaxMessageRunes {
		return ErrMessageTooLong
	}
	return nil
}
func ValidateCaption(caption string) error {
	if utf8.RuneCountInString(caption) > MaxPhotoCaptionRunes {
		return ErrCaptionTooLong
	}
	return nil
}
func NormalizeText(s string) string { return strings.TrimSpace(strings.ReplaceAll(s, "\u0000", "")) }

// FitBody trims body so title+"\n\n"+body stays within Telegram's photo
// caption limit (1024 runes). ok is false when not even the title fits, in
// which case the caller must not publish the output. The returned body is
// what the caption should use; it never mutates the stored full body.
func FitBody(title, body string) (string, bool) {
	return FitBodyWithSuffix(title, body, "")
}

// FitBodyWithSuffix behaves like FitBody but reserves room for a fixed suffix
// (the source/subcategory attribution footer). The suffix is never truncated:
// if title+suffix alone exceed the caption limit the output is unpublishable
// and ok is false.
func FitBodyWithSuffix(title, body, suffix string) (string, bool) {
	suffix = NormalizeText(suffix)
	suffixCost := 0
	if suffix != "" {
		suffixCost = utf8.RuneCountInString(suffix) + 2 // "\n\n" separator
	}
	caption := NormalizeText(title + "\n\n" + body)
	if utf8.RuneCountInString(caption)+suffixCost <= MaxPhotoCaptionRunes {
		return NormalizeText(body), true
	}
	t := NormalizeText(title)
	if utf8.RuneCountInString(t)+2+suffixCost >= MaxPhotoCaptionRunes {
		return "", false
	}
	room := MaxPhotoCaptionRunes - utf8.RuneCountInString(t) - 2 - suffixCost
	b := []rune(NormalizeText(body))
	if room <= 1 {
		return "", false
	}
	if len(b) > room-1 {
		b = b[:room-1]
	}
	return strings.TrimSpace(string(b)) + "…", true
}
