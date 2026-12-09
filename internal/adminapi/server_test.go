package adminapi

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sort"
	"strings"
	"testing"
	"time"
)

const testToken = "12345:synthetic-test-token"
const testOrigin = "https://xa4y-test.example"

func signedData(id int64, when time.Time, extra url.Values) string {
	v := url.Values{"auth_date": {fmt.Sprint(when.Unix())}, "user": {fmt.Sprintf("{\"id\":%d}", id)}, "query_id": {"test"}}
	for k, x := range extra {
		v[k] = x
	}
	var parts []string
	for k, x := range v {
		parts = append(parts, k+"="+x[0])
	}
	sort.Strings(parts)
	secret := hmac.New(sha256.New, []byte("WebAppData"))
	secret.Write([]byte(testToken))
	hash := hmac.New(sha256.New, secret.Sum(nil))
	hash.Write([]byte(strings.Join(parts, "\n")))
	v.Set("hash", hex.EncodeToString(hash.Sum(nil)))
	return v.Encode()
}

type fakeProvider struct{ writes int }

func (*fakeProvider) Overview(context.Context, Query) (any, error) {
	return map[string]int{"requests": 3}, nil
}
func (*fakeProvider) Analytics(context.Context, Query) (any, error)          { return []int{1, 2}, nil }
func (*fakeProvider) Users(context.Context, UsersQuery) (any, error)         { return []int{1, 2}, nil }
func (*fakeProvider) Bot(context.Context) (any, error)                       { return map[string]bool{"ready": true}, nil }
func (*fakeProvider) Settings(context.Context) (any, error)                  { return Settings{Version: 1}, nil }
func (*fakeProvider) Audit(context.Context, int64, int) (any, error)         { return []int{}, nil }
func (*fakeProvider) Deployments(context.Context, int64, int) (any, error)   { return []int{}, nil }
func (*fakeProvider) Cache(context.Context, int64, int, string) (any, error) { return []int{}, nil }
func (*fakeProvider) InvalidateCache(context.Context, int64, int64) (any, error) {
	return map[string]bool{"removed": true}, nil
}
func (p *fakeProvider) UpdateSettings(_ context.Context, actor int64, patch SettingsPatch) (any, error) {
	if actor != 42 {
		return nil, ErrInvalid
	}
	p.writes++
	if patch.ExpectedVersion != 1 {
		return nil, ErrConflict
	}
	return Settings{Version: 2}, nil
}

func TestAdminAuthorizationAndSession(t *testing.T) {
	now := time.Unix(1800000000, 0)
	p := &fakeProvider{}
	s, e := New(Options{BotToken: testToken, Origin: testOrigin, Owners: map[int64]struct{}{42: {}}, Provider: p, Now: func() time.Time { return now }})
	if e != nil {
		t.Fatal(e)
	}
	call := func(method, path, body, origin string, cookie *http.Cookie) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, "https://internal.example"+Prefix+path, strings.NewReader(body))
		if origin != "" {
			r.Header.Set("Origin", origin)
		}
		r.Header.Set("Content-Type", "application/json")
		if cookie != nil {
			r.AddCookie(cookie)
		}
		w := httptest.NewRecorder()
		s.ServeHTTP(w, r)
		return w
	}
	login := func(raw string) *httptest.ResponseRecorder {
		b, _ := json.Marshal(map[string]string{"init_data": raw})
		return call("POST", "/auth/telegram", string(b), testOrigin, nil)
	}
	check := func(w *httptest.ResponseRecorder, want int) {
		t.Helper()
		if w.Code != want {
			t.Fatalf("status %d want %d: %s", w.Code, want, w.Body.String())
		}
	}
	check(call("GET", "/overview", "", "", nil), 401)
	check(login(signedData(99, now, nil)), 403)
	check(login(signedData(42, now.Add(-6*time.Minute), nil)), 401)
	check(login(signedData(42, now.Add(time.Minute), nil)), 401)
	check(login(signedData(42, now, url.Values{"chat_type": {"group"}})), 403)
	raw := signedData(42, now, url.Values{"signature": {"synthetic"}})
	check(login(raw+"&user=%7B%22id%22%3A42%7D"), 401)
	check(login(strings.Replace(raw, "synthetic", "tampered", 1)), 401)
	w := login(raw)
	check(w, 200)
	cookies := w.Result().Cookies()
	if len(cookies) != 1 {
		t.Fatal("missing cookie")
	}
	c := cookies[0]
	if !c.Secure || !c.HttpOnly || c.Path != "/" || c.SameSite != http.SameSiteStrictMode || c.Domain != "" {
		t.Fatal("unsafe cookie attributes")
	}
	check(login(raw), 409)
	check(call("GET", "/overview?period=7d", "", "", c), 200)
	check(call("GET", "/analytics?period=bad", "", "", c), 400)
	check(call("GET", "/users?limit=51", "", "", c), 400)
	check(call("GET", "/users?cursor=1&search=abc", "", "", c), 200)
	check(call("GET", "/bot", "", "https://evil.example", c), 403)
	check(call("PATCH", "/settings", `{"expected_version":1,"maintenance":true,"confirm":true}`, "https://evil.example", c), 403)
	check(call("PATCH", "/settings", `{"expected_version":1,"maintenance":true}`, testOrigin, c), 400)
	check(call("PATCH", "/settings", `{"expected_version":1,"batch_limit":4}`, testOrigin, c), 400)
	check(call("PATCH", "/settings", `{"expected_version":1,"instagram_posts":true}`, testOrigin, c), 400)
	check(call("PATCH", "/settings", `{"expected_version":1,"maintenance":true,"confirm":true}`, testOrigin, c), 200)
	check(call("PATCH", "/settings", `{"expected_version":2,"batch_limit":2}`, testOrigin, c), 409)
	check(call("GET", "/deployments", "", "", c), 200)
	check(call("GET", "/cache?platform=tiktok", "", "", c), 200)
	check(call("POST", "/cache/invalidate", `{"id":1}`, testOrigin, c), 400)
	check(call("POST", "/cache/invalidate", `{"id":1,"confirm":true}`, testOrigin, c), 200)
	if p.writes != 2 {
		t.Fatalf("provider calls: %d", p.writes)
	}
	now = now.Add(31 * time.Minute)
	check(call("GET", "/bot", "", "", c), 401)
}
func TestAdminSessionAbsoluteExpiry(t *testing.T) {
	s := newSessions()
	now := time.Unix(1800000000, 0)
	token, e := s.exchange(42, [32]byte{1}, now)
	if e != nil {
		t.Fatal(e)
	}
	for i := 1; i < 6; i++ {
		if _, ok := s.lookup(token, now.Add(time.Duration(i)*20*time.Minute)); !ok {
			t.Fatal("premature expiry")
		}
	}
	if _, ok := s.lookup(token, now.Add(2*time.Hour)); ok {
		t.Fatal("absolute expiry not enforced")
	}
}
