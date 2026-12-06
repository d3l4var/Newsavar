package rss

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	mediadomain "github.com/d3l4var/Newsavar/internal/media/domain"
)

var metaImageRE = regexp.MustCompile(`(?is)<meta[^>]+(?:property|name)=["'](?:og:image|twitter:image|twitter:image:src)["'][^>]+content=["']([^"']+)["'][^>]*>`)

func findPageImage(ctx context.Context, client *http.Client, articleURL string, maxBody int64) (mediadomain.SourceImage, error) {
	if client == nil {
		client = &http.Client{Timeout: 15 * time.Second}
	}
	u, err := url.Parse(articleURL)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return mediadomain.SourceImage{}, fmt.Errorf("invalid article URL")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, articleURL, nil)
	if err != nil {
		return mediadomain.SourceImage{}, err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120 Safari/537.36")
	req.Header.Set("Accept", "text/html,application/xhtml+xml")
	resp, err := client.Do(req)
	if err != nil {
		return mediadomain.SourceImage{}, fmt.Errorf("fetch article page: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return mediadomain.SourceImage{}, fmt.Errorf("article page returned HTTP %d", resp.StatusCode)
	}
	limit := maxBody
	if limit <= 0 {
		limit = 3 << 20
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, limit))
	if err != nil {
		return mediadomain.SourceImage{}, err
	}
	match := metaImageRE.FindSubmatch(data)
	if len(match) < 2 {
		return mediadomain.SourceImage{}, fmt.Errorf("source image metadata not found")
	}
	imageURL := strings.TrimSpace(string(match[1]))
	imageURL = htmlEntityUnescape(imageURL)
	base, _ := url.Parse(articleURL)
	imageRef, err := url.Parse(imageURL)
	if err != nil {
		return mediadomain.SourceImage{}, fmt.Errorf("invalid source image URL")
	}
	imageURL = base.ResolveReference(imageRef).String()
	if !strings.HasPrefix(imageURL, "http://") && !strings.HasPrefix(imageURL, "https://") {
		return mediadomain.SourceImage{}, fmt.Errorf("unsupported source image scheme")
	}
	return mediadomain.SourceImage{URL: imageURL, Valid: true}, nil
}

func htmlEntityUnescape(s string) string {
	s = strings.ReplaceAll(s, "&amp;", "&")
	s = strings.ReplaceAll(s, "&quot;", "\"")
	s = strings.ReplaceAll(s, "&#39;", "'")
	return s
}
