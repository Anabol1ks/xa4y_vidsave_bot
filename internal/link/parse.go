package link

import (
	"errors"
	"net/url"
	"regexp"
	"strings"
)

var (
	ErrNotURL         = errors.New("not a valid url")
	ErrNotAllowedHost = errors.New("host not allowed")
	ErrUnknownFormat  = errors.New("unknown link format")
)

type Type string

const (
	TypeTikTok    Type = "tiktok"
	TypeInstagram Type = "instagram"
	TypeYouTube   Type = "youtube"
)

type Parsed struct {
	Raw      string
	Scheme   string
	Host     string
	Hostname string
	Port     string
	Path     string

	LinkType        Type
	VideoID         string
	IsPhoto         bool // TikTok image post, distinct from a video
	IsInstagramPost bool
}

var (
	// TikTok стандартный: /@user/video/12345
	reTikTok      = regexp.MustCompile(`^/@([^/]+)/video/(\d+)/?$`)
	reTikTokPhoto = regexp.MustCompile(`^/@([^/]+)/photo/(\d+)/?$`)
	// TikTok короткая ссылка на www/основном домене: /t/CODE
	reTikTokShort = regexp.MustCompile(`^/t/(\w+)/?$`)
	// TikTok короткая ссылка на vm/vt поддоменах: /CODE
	reTikTokVM = regexp.MustCompile(`^/(\w+)/?$`)
	// Instagram
	reInstagram = regexp.MustCompile(`^/(?:reels?|p)/([A-Za-z0-9_-]+)/?$`)
	// YouTube Shorts video IDs consist of 11 URL-safe characters.
	reYouTubeShorts = regexp.MustCompile(`^/shorts/([A-Za-z0-9_-]{11})/?$`)
)

// tikTokShortDomains — поддомены, на которых код видео идёт прямо в корне пути.
var tikTokShortDomains = map[string]bool{
	"vm.tiktok.com": true,
	"vt.tiktok.com": true,
}

func isTikTokDomain(hostname string) bool {
	return hostname == "tiktok.com" || strings.HasSuffix(hostname, ".tiktok.com")
}

func isInstagramDomain(hostname string) bool {
	return hostname == "instagram.com" || strings.HasSuffix(hostname, ".instagram.com")
}

func isYouTubeDomain(hostname string) bool {
	return hostname == "youtube.com" || strings.HasSuffix(hostname, ".youtube.com")
}

func isYouTubeShortDomain(hostname string) bool {
	return hostname == "youtu.be" || hostname == "www.youtu.be"
}

func Parse(raw string, allowedHosts map[string]struct{}) (Parsed, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return Parsed{}, ErrNotURL
	}

	u, err := url.Parse(raw)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return Parsed{}, ErrNotURL
	}

	if (u.Scheme != "http" && u.Scheme != "https") || u.User != nil || u.Port() != "" {
		return Parsed{}, ErrNotURL
	}

	p := Parsed{
		Raw:      raw,
		Scheme:   u.Scheme,
		Host:     strings.ToLower(u.Host),
		Hostname: strings.ToLower(u.Hostname()),
		Port:     u.Port(),
		Path:     u.Path,
	}

	// Определяем платформу по домену
	switch {
	case isTikTokDomain(p.Hostname):
		return parseTikTok(p)
	case isInstagramDomain(p.Hostname):
		return parseInstagram(p)
	case isYouTubeDomain(p.Hostname), isYouTubeShortDomain(p.Hostname):
		return parseYouTube(p)
	}

	// Проверяем legacy allowed hosts (для совместимости)
	if isAllowed(p, allowedHosts) {
		return Parsed{}, ErrUnknownFormat
	}

	return Parsed{}, ErrNotAllowedHost
}

func parseTikTok(p Parsed) (Parsed, error) {
	if m := reTikTokPhoto.FindStringSubmatch(p.Path); len(m) == 3 {
		p.LinkType = TypeTikTok
		p.VideoID = m[2]
		p.IsPhoto = true
		return p, nil
	}
	// Стандартная ссылка: /@user/video/12345
	if m := reTikTok.FindStringSubmatch(p.Path); len(m) == 3 {
		p.LinkType = TypeTikTok
		p.VideoID = m[2]
		return p, nil
	}

	// Короткая ссылка на основном домене: /t/CODE
	if m := reTikTokShort.FindStringSubmatch(p.Path); len(m) == 2 {
		p.LinkType = TypeTikTok
		p.VideoID = m[1]
		return p, nil
	}

	// Короткая ссылка на vm/vt поддоменах: /CODE
	if tikTokShortDomains[p.Hostname] {
		if m := reTikTokVM.FindStringSubmatch(p.Path); len(m) == 2 {
			p.LinkType = TypeTikTok
			p.VideoID = m[1]
			return p, nil
		}
	}

	return Parsed{}, ErrUnknownFormat
}

func parseInstagram(p Parsed) (Parsed, error) {
	if m := reInstagram.FindStringSubmatch(p.Path); len(m) == 2 {
		p.LinkType = TypeInstagram
		p.VideoID = m[1]
		p.IsInstagramPost = strings.HasPrefix(p.Path, "/p/") && len(p.VideoID) <= 28 && (p.Hostname == "instagram.com" || p.Hostname == "www.instagram.com")
		return p, nil
	}
	return Parsed{}, ErrUnknownFormat
}

// parseYouTube accepts individual Shorts and short share links, but not playlists.
func parseYouTube(p Parsed) (Parsed, error) {
	// youtu.be is an ambiguous share URL, not proof of a Short.
	if isYouTubeShortDomain(p.Hostname) {
		return Parsed{}, ErrUnknownFormat
	}
	match := reYouTubeShorts.FindStringSubmatch(p.Path)
	if len(match) != 2 {
		return Parsed{}, ErrUnknownFormat
	}
	p.LinkType = TypeYouTube
	p.VideoID = match[1]
	return p, nil
}

func isAllowed(p Parsed, allowed map[string]struct{}) bool {
	if _, ok := allowed[p.Host]; ok {
		return true
	}
	if _, ok := allowed[p.Hostname]; ok {
		return true
	}
	if p.Port != "" {
		if _, ok := allowed[p.Hostname+":"+p.Port]; ok {
			return true
		}
	}
	return false
}

// IsNonShortYouTubeURL recognizes a YouTube URL rejected by the Shorts-only policy.
func IsNonShortYouTubeURL(raw string) bool {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Host == "" {
		return false
	}
	h := strings.ToLower(u.Hostname())
	return (isYouTubeDomain(h) || isYouTubeShortDomain(h)) && (isYouTubeShortDomain(h) || !reYouTubeShorts.MatchString(u.Path))
}
