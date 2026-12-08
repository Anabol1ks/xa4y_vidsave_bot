package link

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"
)

var errUnsafeTikTokRedirect = errors.New("unsafe TikTok redirect")

// IsTikTokShort is limited to URL paths which Telegram users paste as share
// links. Never HEAD arbitrary URLs or follow untrusted hosts.
func IsTikTokShort(p Parsed) bool {
	if p.LinkType != TypeTikTok || p.IsPhoto {
		return false
	}
	if p.Hostname == "vm.tiktok.com" || p.Hostname == "vt.tiktok.com" {
		return true
	}
	return (p.Hostname == "tiktok.com" || p.Hostname == "www.tiktok.com") &&
		strings.HasPrefix(p.Path, "/t/")
}

// ResolveTikTokShort resolves only trusted TikTok redirects; if TikTok is
// unavailable it returns the unchanged parsed share URL and the legacy
// video flow can proceed. No credentials, arbitrary URL fetches or cookies.
func ResolveTikTokShort(ctx context.Context, p Parsed, transport http.RoundTripper) Parsed {
	resolved := NormalizeTikTok(ctx, p, transport)
	if resolved.IsPhoto {
		return resolved
	}
	return p
}

// NormalizeTikTok resolves video and photo share links to a single numeric
// source ID. If an anonymous HEAD cannot resolve a link, keep legacy behavior.
func NormalizeTikTok(ctx context.Context, p Parsed, transport http.RoundTripper) Parsed {
	if p.LinkType != TypeTikTok {
		return p
	}
	initial, err := url.Parse(p.Raw)
	if err != nil || !safeTikTokVideoURL(initial) {
		return p
	}
	if !IsTikTokShort(p) {
		return canonicalTikTok(initial, p)
	}
	if p.Scheme != "https" {
		return p
	}
	client := &http.Client{
		Timeout: 8 * time.Second,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 4 || !safeTikTokVideoURL(req.URL) {
				return errUnsafeTikTokRedirect
			}
			return nil
		},
	}
	if transport != nil {
		client.Transport = transport
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodHead, p.Raw, nil)
	if err != nil {
		return p
	}
	resp, err := client.Do(req)
	if err != nil {
		return p
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return p
	}
	final := *resp.Request.URL
	if !safeTikTokVideoURL(&final) {
		return p
	}
	return canonicalTikTok(&final, p)
}

func canonicalTikTok(u *url.URL, original Parsed) Parsed {
	if !safeTikTokVideoURL(u) {
		return original
	}
	canonical := (&url.URL{Scheme: "https", Host: "www.tiktok.com", Path: strings.TrimSuffix(u.Path, "/")}).String()
	parsed, err := Parse(canonical, nil)
	if err == nil && parsed.LinkType == TypeTikTok && !IsTikTokShort(parsed) {
		return parsed
	}
	return original
}
