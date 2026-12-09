// Package adminapi is a separate, opt-in, owner-only HTTP surface.
// The existing unauthenticated loopback analytics routes must never be exposed.
package adminapi

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net"
	"net/http"
	"net/url"
	"time"
)

const Prefix = "/api/admin/v1"

type Provider interface {
	Overview(context.Context, Query) (any, error)
	Analytics(context.Context, Query) (any, error)
	Users(context.Context, UsersQuery) (any, error)
	Bot(context.Context) (any, error)
	Settings(context.Context) (any, error)
	Audit(context.Context, int64, int) (any, error)
	Deployments(context.Context, int64, int) (any, error)
	Cache(context.Context, int64, int, string) (any, error)
	InvalidateCache(context.Context, int64, int64) (any, error)
	UpdateSettings(context.Context, int64, SettingsPatch) (any, error)
}
type Options struct {
	BotToken string
	Origin   string
	Owners   map[int64]struct{}
	Provider Provider
	Now      func() time.Time
}
type Server struct {
	opt      Options
	sessions *sessions
	gate     chan struct{}
}

func New(opt Options) (*Server, error) {
	u, e := url.Parse(opt.Origin)
	if e != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.Path != "" || u.RawQuery != "" || u.Fragment != "" || u.ForceQuery || opt.BotToken == "" || len(opt.Owners) == 0 || opt.Provider == nil {
		return nil, errors.New("invalid admin API configuration")
	}
	owners := make(map[int64]struct{}, len(opt.Owners))
	for id := range opt.Owners {
		if id <= 0 {
			return nil, errors.New("invalid owner ID")
		}
		owners[id] = struct{}{}
	}
	opt.Owners = owners
	if opt.Now == nil {
		opt.Now = time.Now
	}
	return &Server{opt: opt, sessions: newSessions(), gate: make(chan struct{}, 4)}, nil
}
func (s *Server) isOwner(id int64) bool { _, ok := s.opt.Owners[id]; return ok }
func reply(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(data)
}
func fail(w http.ResponseWriter, status int, code string) {
	reply(w, status, map[string]string{"error": code})
}
func decode(w http.ResponseWriter, r *http.Request, target any) bool {
	media, _, e := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if e != nil || media != "application/json" {
		fail(w, 415, "json_required")
		return false
	}
	r.Body = http.MaxBytesReader(w, r.Body, 16384)
	d := json.NewDecoder(r.Body)
	d.DisallowUnknownFields()
	if e = d.Decode(target); e != nil {
		fail(w, 400, "invalid_body")
		return false
	}
	var extra any
	if d.Decode(&extra) != io.EOF {
		fail(w, 400, "invalid_body")
		return false
	}
	return true
}
func (s *Server) cookie(r *http.Request) string {
	c, e := r.Cookie(cookieName)
	if e != nil {
		return ""
	}
	return c.Value
}
func setCookie(w http.ResponseWriter, token string, maxAge int) {
	http.SetCookie(w, &http.Cookie{Name: cookieName, Value: token, Path: "/", Secure: true, HttpOnly: true, SameSite: http.SameSiteStrictMode, MaxAge: maxAge})
}
func (s *Server) auth(w http.ResponseWriter, r *http.Request) {
	if !s.sessions.allowAttempt(s.opt.Now()) {
		fail(w, 429, "auth_busy")
		return
	}
	var input struct {
		InitData string `json:"init_data"`
	}
	if !decode(w, r, &input) {
		return
	}
	now := s.opt.Now()
	actor, digest, e := verifyInitData(input.InitData, s.opt.BotToken, now)
	if e != nil {
		if errors.Is(e, errForbidden) {
			fail(w, 403, "owner_required")
		} else {
			fail(w, 401, "invalid_init_data")
		}
		return
	}
	if !s.isOwner(actor) {
		fail(w, 403, "owner_required")
		return
	}
	if existing, ok := s.sessions.lookup(s.cookie(r), now); ok && existing.actor == actor {
		reply(w, 200, map[string]any{"authenticated": true, "expires_at": existing.issued.Add(absoluteTTL)})
		return
	}
	token, e := s.sessions.exchange(actor, digest, now)
	if e != nil {
		if errors.Is(e, errReplay) {
			fail(w, 409, "reopen_mini_app")
		} else {
			fail(w, 503, "auth_busy")
		}
		return
	}
	setCookie(w, token, int(absoluteTTL/time.Second))
	reply(w, 200, map[string]any{"authenticated": true, "expires_at": now.Add(absoluteTTL)})
}
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store, max-age=0")
	w.Header().Set("Pragma", "no-cache")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("X-Frame-Options", "DENY")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; frame-ancestors 'none'")
	// No wildcard CORS. All state changes must come from the configured Vercel origin.
	if r.Method != "GET" && r.Method != "POST" && r.Method != "PATCH" {
		fail(w, 405, "method_not_allowed")
		return
	}
	if r.Method != "GET" {
		if r.Header.Get("Origin") != s.opt.Origin || r.Header.Get("Sec-Fetch-Site") == "cross-site" {
			fail(w, 403, "origin_denied")
			return
		}
	} else if origin := r.Header.Get("Origin"); origin != "" && origin != s.opt.Origin {
		fail(w, 403, "origin_denied")
		return
	}
	if r.URL.Path == Prefix+"/auth/telegram" && r.Method == "POST" {
		s.auth(w, r)
		return
	}
	token := s.cookie(r)
	sess, ok := s.sessions.lookup(token, s.opt.Now())
	if !ok {
		fail(w, 401, "authentication_required")
		return
	}
	if !s.isOwner(sess.actor) {
		s.sessions.revoke(token)
		fail(w, 403, "owner_required")
		return
	}
	if r.URL.Path == Prefix+"/auth/logout" && r.Method == "POST" {
		s.sessions.revoke(token)
		setCookie(w, "", -1)
		reply(w, 200, map[string]bool{"authenticated": false})
		return
	}
	if r.URL.Path == Prefix+"/auth/session" && r.Method == "GET" {
		reply(w, 200, map[string]any{"authenticated": true, "expires_at": sess.issued.Add(absoluteTTL)})
		return
	}
	select {
	case s.gate <- struct{}{}:
		defer func() { <-s.gate }()
	default:
		fail(w, 429, "api_busy")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
	defer cancel()
	var data any
	var e error
	switch {
	case r.Method == "GET" && (r.URL.Path == Prefix+"/overview" || r.URL.Path == Prefix+"/analytics"):
		q, err := parseQuery(r.URL.Query())
		if err != nil {
			fail(w, 400, "invalid_filter")
			return
		}
		if r.URL.Path == Prefix+"/overview" {
			data, e = s.opt.Provider.Overview(ctx, q)
		} else {
			data, e = s.opt.Provider.Analytics(ctx, q)
		}
	case r.Method == "GET" && r.URL.Path == Prefix+"/users":
		q, err := parseUsersQuery(r.URL.Query())
		if err != nil {
			fail(w, 400, "invalid_filter")
			return
		}
		data, e = s.opt.Provider.Users(ctx, q)
	case r.Method == "GET" && r.URL.Path == Prefix+"/bot":
		data, e = s.opt.Provider.Bot(ctx)
	case r.Method == "GET" && r.URL.Path == Prefix+"/settings":
		data, e = s.opt.Provider.Settings(ctx)
	case r.Method == "GET" && r.URL.Path == Prefix+"/audit":
		after, limit, err := parsePage(r.URL.Query())
		if err != nil {
			fail(w, 400, "invalid_filter")
			return
		}
		data, e = s.opt.Provider.Audit(ctx, after, limit)
	case r.Method == "GET" && r.URL.Path == Prefix+"/deployments":
		after, limit, err := parsePage(r.URL.Query())
		if err != nil {
			fail(w, 400, "invalid_filter")
			return
		}
		data, e = s.opt.Provider.Deployments(ctx, after, limit)
	case r.Method == "GET" && r.URL.Path == Prefix+"/cache":
		after, limit, platform, err := parseCacheQuery(r.URL.Query())
		if err != nil {
			fail(w, 400, "invalid_filter")
			return
		}
		data, e = s.opt.Provider.Cache(ctx, after, limit, platform)
	case r.Method == "POST" && r.URL.Path == Prefix+"/cache/invalidate":
		var patch CachePatch
		if !decode(w, r, &patch) {
			return
		}
		if patch.ID <= 0 || !patch.Confirm {
			fail(w, 400, "invalid_cache_request")
			return
		}
		data, e = s.opt.Provider.InvalidateCache(ctx, sess.actor, patch.ID)
	case r.Method == "PATCH" && r.URL.Path == Prefix+"/settings":
		var patch SettingsPatch
		if !decode(w, r, &patch) {
			return
		}
		if patch.Validate() != nil {
			fail(w, 400, "invalid_settings")
			return
		}
		data, e = s.opt.Provider.UpdateSettings(ctx, sess.actor, patch)
	default:
		fail(w, 404, "not_found")
		return
	}
	if e != nil {
		switch {
		case errors.Is(e, ErrCacheBusy):
			fail(w, 409, "cache_busy")
		case errors.Is(e, ErrConflict):
			fail(w, 409, "settings_version_conflict")
		case errors.Is(e, ErrInvalid):
			fail(w, 400, "invalid_settings")
		default:
			fail(w, 503, "temporarily_unavailable")
		}
		return
	}
	reply(w, 200, data)
}

// Listen separately, never bind the public interface; Nginx will expose only this prefix.
func Serve(ctx context.Context, address string, handler http.Handler) error {
	host, port, e := net.SplitHostPort(address)
	ip := net.ParseIP(host)
	if e != nil || ip == nil || !ip.IsLoopback() || port == "" {
		return errors.New("admin API requires a literal loopback address")
	}
	listener, e := net.Listen("tcp", address)
	if e != nil {
		return e
	}
	server := &http.Server{Handler: handler, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second, WriteTimeout: 12 * time.Second, IdleTimeout: 30 * time.Second, MaxHeaderBytes: 16384}
	done := make(chan struct{})
	defer close(done)
	go func() {
		select {
		case <-ctx.Done():
			c, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			_ = server.Shutdown(c)
		case <-done:
		}
	}()
	e = server.Serve(listener)
	if errors.Is(e, http.ErrServerClosed) {
		return nil
	}
	return e
}
