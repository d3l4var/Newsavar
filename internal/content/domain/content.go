package domain

import (
	"errors"
	"strings"
	"unicode"

	mediadomain "github.com/d3l4var/Newsavar/internal/media/domain"
)

var ErrPublishBlocked = errors.New("content is not publishable")

// ErrNotPersian reports model output that did not follow the Persian-only rule.
var ErrNotPersian = errors.New("generated content is not Persian")

// Generation is the full structured output of one content generation:
// the Persian rewrite (title/body) plus the two interpretive sections.
type Generation struct {
	Title string
	Body  string
	// Deprecated: the three institutional views are retired (migration 025).
	// They stay in the struct so stored rows and the API contract remain
	// readable, but no profile asks for them and the site no longer renders them.
	PoliticalView string
	MilitaryView  string
	EconomicView  string
}

func (g Generation) Valid() bool {
	return strings.TrimSpace(g.Title) != "" && strings.TrimSpace(g.Body) != ""
}

// IsPersianText reports whether a text is written in Persian/Arabic script.
// Latin proper nouns and brand names inside Persian prose are tolerated by the
// generous threshold; a purely English output falls far below it.
func IsPersianText(s string) bool {
	letters, persian := 0, 0
	for _, r := range s {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			letters++
			if (r >= 0x0600 && r <= 0x06FF) || (r >= 0xFB50 && r <= 0xFDFF) || (r >= 0xFE70 && r <= 0xFEFF) {
				persian++
			}
		}
	}
	if letters == 0 {
		return false
	}
	return float64(persian)/float64(letters) >= 0.35
}

type Style struct {
	Name        string
	Tone        string
	Length      string
	Language    string
	EmojiPolicy string
}

type Profile struct {
	Name         string
	SystemPrompt string
	UserPrompt   string
	Style        Style
	MaxTokens    int
}

type Output struct {
	Title         string
	Body          string
	PoliticalView string
	MilitaryView  string
	EconomicView  string
	Image         mediadomain.SourceImage
}

func (o Output) ValidateForPublish(maxTelegramChars int) error {
	if strings.TrimSpace(o.Title) == "" || strings.TrimSpace(o.Body) == "" {
		return ErrPublishBlocked
	}
	if !o.Image.Publishable() {
		return mediadomain.ErrMissingSourceImage
	}
	if maxTelegramChars > 0 && len([]rune(o.Body)) > maxTelegramChars {
		return ErrPublishBlocked
	}
	return nil
}

func (s Style) NameOrDefaultAllowed() bool {
	return s.Name != "" || (s.Tone != "" || s.Length != "" || s.Language != "" || s.EmojiPolicy != "")
}
