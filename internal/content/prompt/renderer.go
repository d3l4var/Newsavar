package prompt

import (
	"fmt"
	"regexp"
	"strings"
)

type Input struct{ Language, Title, Body string }
type Renderer struct{}

var keyRE = regexp.MustCompile(`\{\{\s*\.?([a-zA-Z0-9_-]+)\s*\}\}`)

func (Renderer) Render(system, user string, input Input) (string, string, error) {
	return Renderer{}.RenderWithVars(system, user, map[string]string{
		"Language": input.Language, "Title": input.Title, "Body": input.Body,
	})
}
func (Renderer) RenderWithVars(system, user string, vars map[string]string) (string, string, error) {
	render := func(in string) (string, error) {
		missing := ""
		out := keyRE.ReplaceAllStringFunc(in, func(tok string) string {
			m := keyRE.FindStringSubmatch(tok)
			key := m[1]
			// Accept both {{.Title}} and {{Title}} forms.
			v, ok := vars[key]
			if !ok {
				missing = key
				return tok
			}
			return v
		})
		if missing != "" {
			return "", fmt.Errorf("prompt variable %q is missing", missing)
		}
		return strings.TrimSpace(out), nil
	}
	a, e := render(system)
	if e != nil {
		return "", "", e
	}
	b, e := render(user)
	if e != nil {
		return "", "", e
	}
	return a, b, nil
}
