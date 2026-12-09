package adminapi

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

var errUnauthorized = errors.New("invalid or expired Telegram credentials")
var errForbidden = errors.New("owner access required")
var errReplay = errors.New("Telegram credentials already exchanged")
var errCapacity = errors.New("authentication temporarily busy")

const initMaxAge = 5 * time.Minute
const clockSkew = 30 * time.Second
const idleTTL = 30 * time.Minute
const absoluteTTL = 2 * time.Hour
const cookieName = "__Host-xa4y_admin"

// Telegram's HMAC includes every field except hash, including signature when supplied.
// Never trust initDataUnsafe or a client-supplied user ID.
func verifyInitData(raw, botToken string, now time.Time) (int64, [32]byte, error) {
	var digest [32]byte
	if len(raw) == 0 || len(raw) > 8192 || botToken == "" {
		return 0, digest, errUnauthorized
	}
	values, err := url.ParseQuery(raw)
	if err != nil || len(values) > 32 {
		return 0, digest, errUnauthorized
	}
	keys := make([]string, 0, len(values))
	for k, v := range values {
		if len(v) != 1 || k == "" || strings.ContainsAny(k, "\r\n=") || strings.ContainsAny(v[0], "\r\n") {
			return 0, digest, errUnauthorized
		}
		if k != "hash" {
			keys = append(keys, k)
		}
	}
	decoded, err := hex.DecodeString(values.Get("hash"))
	if err != nil || len(decoded) != 32 {
		return 0, digest, errUnauthorized
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		parts = append(parts, k+"="+values.Get(k))
	}
	secret := hmac.New(sha256.New, []byte("WebAppData"))
	secret.Write([]byte(botToken))
	mac := hmac.New(sha256.New, secret.Sum(nil))
	mac.Write([]byte(strings.Join(parts, "\n")))
	if !hmac.Equal(decoded, mac.Sum(nil)) {
		return 0, digest, errUnauthorized
	}
	ts, err := strconv.ParseInt(values.Get("auth_date"), 10, 64)
	if err != nil || ts <= 0 {
		return 0, digest, errUnauthorized
	}
	issued := time.Unix(ts, 0)
	if issued.After(now.Add(clockSkew)) || !issued.After(now.Add(-initMaxAge)) {
		return 0, digest, errUnauthorized
	}
	var user struct {
		ID    int64 `json:"id"`
		IsBot bool  `json:"is_bot"`
	}
	if json.Unmarshal([]byte(values.Get("user")), &user) != nil || user.ID <= 0 || user.IsBot {
		return 0, digest, errUnauthorized
	}
	// Owner entry points are private-chat menu/inline buttons, not group launches.
	switch values.Get("chat_type") {
	case "", "private", "sender":
	default:
		return 0, digest, errForbidden
	}
	if values.Has("chat") {
		return 0, digest, errForbidden
	}
	copy(digest[:], decoded)
	return user.ID, digest, nil
}

type session struct {
	actor        int64
	issued, last time.Time
}
type sessions struct {
	mu       sync.Mutex
	live     map[[32]byte]session
	used     map[[32]byte]time.Time
	window   time.Time
	attempts int
}

func newSessions() *sessions {
	return &sessions{live: make(map[[32]byte]session), used: make(map[[32]byte]time.Time)}
}
func (s *sessions) cleanup(now time.Time) {
	for k, v := range s.live {
		if !now.Before(v.last.Add(idleTTL)) || !now.Before(v.issued.Add(absoluteTTL)) {
			delete(s.live, k)
		}
	}
	for k, expiry := range s.used {
		if !now.Before(expiry) {
			delete(s.used, k)
		}
	}
}
func (s *sessions) allowAttempt(now time.Time) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.window.IsZero() || now.Sub(s.window) >= time.Minute {
		s.window = now
		s.attempts = 0
	}
	if s.attempts >= 30 {
		return false
	}
	s.attempts++
	return true
}
func (s *sessions) exchange(actor int64, digest [32]byte, now time.Time) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.cleanup(now)
	if _, ok := s.used[digest]; ok {
		return "", errReplay
	}
	if len(s.live) >= 32 || len(s.used) >= 256 {
		return "", errCapacity
	}
	var b [32]byte
	if _, e := rand.Read(b[:]); e != nil {
		return "", e
	}
	token := base64.RawURLEncoding.EncodeToString(b[:])
	s.live[sha256.Sum256([]byte(token))] = session{actor: actor, issued: now, last: now}
	s.used[digest] = now.Add(initMaxAge + clockSkew)
	return token, nil
}
func (s *sessions) lookup(token string, now time.Time) (session, bool) {
	if len(token) != 43 {
		return session{}, false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.cleanup(now)
	k := sha256.Sum256([]byte(token))
	v, ok := s.live[k]
	if ok {
		v.last = now
		s.live[k] = v
	}
	return v, ok
}
func (s *sessions) revoke(token string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.live, sha256.Sum256([]byte(token)))
}
