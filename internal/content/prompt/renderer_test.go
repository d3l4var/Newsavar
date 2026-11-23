package prompt

import "testing"

func TestRenderer(t *testing.T) {
	sys, user, err := (Renderer{}).Render("Language={{.Language}}", "Title={{.Title}}\n{{.Body}}", Input{Language: "fa", Title: "Hello", Body: "Body"})
	if err != nil {
		t.Fatal(err)
	}
	if sys != "Language=fa" || user != "Title=Hello\nBody" {
		t.Fatalf("unexpected prompts: %q / %q", sys, user)
	}
}

func TestRendererMissingKeyFails(t *testing.T) {
	_, _, err := (Renderer{}).Render("{{.Unknown}}", "ok", Input{})
	if err == nil {
		t.Fatal("expected missing-key error")
	}
}
