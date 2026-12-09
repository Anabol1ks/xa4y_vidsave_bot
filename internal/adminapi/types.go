package adminapi

import (
	"errors"
	"net/url"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

var ErrConflict = errors.New("settings version conflict")
var ErrInvalid = errors.New("invalid settings")
var ErrCacheBusy = errors.New("cache invalidation requires idle queue")

type CachePatch struct {
	ID      int64 `json:"id"`
	Confirm bool  `json:"confirm"`
}
type Query struct{ Period, Platform, Chat string }
type UsersQuery struct {
	After   int64
	Limit   int
	Search  string
	NewOnly bool
	Period  string
}

func single(v url.Values, keys ...string) bool {
	allowed := map[string]bool{}
	for _, k := range keys {
		allowed[k] = true
	}
	for k, x := range v {
		if !allowed[k] || len(x) != 1 {
			return false
		}
	}
	return true
}
func period(v string) (string, bool) {
	if v == "" {
		v = "7d"
	}
	switch v {
	case "24h", "7d", "30d", "all":
		return v, true
	}
	return "", false
}
func parseQuery(v url.Values) (Query, error) {
	p, ok := period(v.Get("period"))
	if !ok || !single(v, "period", "platform", "chat_kind") {
		return Query{}, ErrInvalid
	}
	q := Query{Period: p, Platform: v.Get("platform"), Chat: v.Get("chat_kind")}
	switch q.Platform {
	case "", "all":
		q.Platform = ""
	case "tiktok", "instagram", "youtube":
	default:
		return Query{}, ErrInvalid
	}
	switch q.Chat {
	case "", "all":
		q.Chat = ""
	case "private", "group":
	default:
		return Query{}, ErrInvalid
	}
	return q, nil
}
func page(v url.Values) (int64, int, error) {
	var after int64
	limit := 25
	var e error
	if v.Get("cursor") != "" {
		after, e = strconv.ParseInt(v.Get("cursor"), 10, 64)
		if e != nil || after < 0 {
			return 0, 0, ErrInvalid
		}
	}
	if v.Get("limit") != "" {
		limit, e = strconv.Atoi(v.Get("limit"))
		if e != nil || limit < 1 || limit > 50 {
			return 0, 0, ErrInvalid
		}
	}
	return after, limit, nil
}
func parseCacheQuery(v url.Values) (int64, int, string, error) {
	if !single(v, "cursor", "limit", "platform") {
		return 0, 0, "", ErrInvalid
	}
	c, l, e := page(v)
	if e != nil {
		return 0, 0, "", e
	}
	p := v.Get("platform")
	switch p {
	case "", "all":
		p = ""
	case "tiktok", "instagram", "youtube":
	default:
		return 0, 0, "", ErrInvalid
	}
	return c, l, p, nil
}
func parsePage(v url.Values) (int64, int, error) {
	if !single(v, "cursor", "limit") {
		return 0, 0, ErrInvalid
	}
	return page(v)
}
func parseUsersQuery(v url.Values) (UsersQuery, error) {
	if !single(v, "cursor", "limit", "search", "new", "period") {
		return UsersQuery{}, ErrInvalid
	}
	after, limit, e := page(v)
	if e != nil {
		return UsersQuery{}, e
	}
	p, ok := period(v.Get("period"))
	if !ok {
		return UsersQuery{}, ErrInvalid
	}
	search := strings.TrimSpace(v.Get("search"))
	search = strings.TrimPrefix(search, "@")
	if !utf8.ValidString(search) || utf8.RuneCountInString(search) > 100 || len(search) > 400 {
		return UsersQuery{}, ErrInvalid
	}
	for _, c := range search {
		if unicode.IsControl(c) {
			return UsersQuery{}, ErrInvalid
		}
	}
	n := v.Get("new")
	if n != "" && n != "true" && n != "false" {
		return UsersQuery{}, ErrInvalid
	}
	return UsersQuery{After: after, Limit: limit, Search: search, NewOnly: n == "true", Period: p}, nil
}

// Explicit allowlist. No credentials, worker ceilings, arbitrary configuration or Stage 11 activation.
type SettingsPatch struct {
	ExpectedVersion int64 `json:"expected_version"`
	Maintenance     *bool `json:"maintenance,omitempty"`
	TikTok          *bool `json:"tiktok,omitempty"`
	Instagram       *bool `json:"instagram,omitempty"`
	YouTube         *bool `json:"youtube,omitempty"`
	Photos          *bool `json:"photos,omitempty"`
	Fallback        *bool `json:"fallback,omitempty"`
	Compression     *bool `json:"compression,omitempty"`
	Batch           *bool `json:"batch,omitempty"`
	BatchLimit      *int  `json:"batch_limit,omitempty"`
	UserLimit       *int  `json:"user_limit,omitempty"`
	Confirm         bool  `json:"confirm,omitempty"`
}

func (p SettingsPatch) Validate() error {
	if p.ExpectedVersion < 1 || p.BatchLimit != nil && (*p.BatchLimit < 1 || *p.BatchLimit > 3) || p.UserLimit != nil && (*p.UserLimit < 1 || *p.UserLimit > 10) {
		return ErrInvalid
	}
	if p.Maintenance == nil && p.TikTok == nil && p.Instagram == nil && p.YouTube == nil && p.Photos == nil && p.Fallback == nil && p.Compression == nil && p.Batch == nil && p.BatchLimit == nil && p.UserLimit == nil {
		return ErrInvalid
	}
	if p.Maintenance != nil || p.TikTok != nil && !*p.TikTok || p.Instagram != nil && !*p.Instagram || p.YouTube != nil && !*p.YouTube {
		if !p.Confirm {
			return ErrInvalid
		}
	}
	return nil
}
