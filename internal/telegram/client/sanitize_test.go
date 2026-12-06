package client

import (
	"strings"
	"testing"
)

func TestSanitizeErrorRedactsBotToken(t *testing.T) {
	in := `telegram transport: Post "https://api.telegram.org/bot8806662230:AAHKRes9xkQs3b9P85azRdYQU/sendPhoto": dial tcp 10.0.0.1:443: i/o timeout`
	got := SanitizeError(in)
	if strings.Contains(got, "AAHKRes9xkQs3b9P85azRdYQU") || strings.Contains(got, "8806662230:") {
		t.Fatalf("token survived sanitization: %q", got)
	}
	if !strings.Contains(got, "bot***:***") {
		t.Fatalf("expected placeholder in %q", got)
	}
	if !strings.Contains(got, "dial tcp 10.0.0.1:443: i/o timeout") {
		t.Fatalf("diagnostic detail was dropped: %q", got)
	}
}

func TestSanitizeErrorLeavesPlainMessagesAlone(t *testing.T) {
	in := "telegram API 400: Bad Request: PHOTO_INVALID_DIMENSIONS"
	if got := SanitizeError(in); got != in {
		t.Fatalf("SanitizeError changed a token-free message: %q", got)
	}
}
