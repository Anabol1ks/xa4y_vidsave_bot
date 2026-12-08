package download

import (
	"bufio"
	"io"
	"os"
	"strconv"
	"strings"
	"time"

	"xa4yy_vidsave/internal/link"
)

// SessionStatus describes local provisioning only, never remote login validity.
type SessionStatus string

const (
	SessionMissingOrInvalid SessionStatus = "missing_or_invalid"
	SessionMalformed        SessionStatus = "malformed"
	SessionLoginCookieMissing SessionStatus = "login_cookie_missing"
	SessionLocallyExpired   SessionStatus = "locally_expired"
	SessionUnchecked        SessionStatus = "unchecked"
)

// InspectSession returns a sanitized status. No cookie value or account identity
// is returned or logged. A nonexpired session cookie is not proof of login.
func InspectSession(path string, platform link.Type, now time.Time) SessionStatus {
	if !SessionFileReady(path) {
		return SessionMissingOrInvalid
	}
	initial, err := os.Lstat(path)
	if err != nil {
		return SessionMissingOrInvalid
	}
	f, err := os.Open(path)
	if err != nil {
		return SessionMissingOrInvalid
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil || !os.SameFile(initial, st) || !st.Mode().IsRegular() ||
		st.Mode().Perm() != 0600 || st.Size() <= 0 || st.Size() > 256*1024 {
		return SessionMissingOrInvalid
	}
	var domain string
	switch platform {
	case link.TypeInstagram:
		domain = "instagram.com"
	case link.TypeTikTok:
		domain = "tiktok.com"
	default:
		return SessionMalformed
	}
	scan := bufio.NewScanner(io.LimitReader(f, 256*1024+1))
	scan.Buffer(make([]byte, 4096), 256*1024+1)
	var entries int
	var loginCookie, nonexpired bool
	for scan.Scan() {
		line := strings.TrimSuffix(scan.Text(), "\r")
		if strings.HasPrefix(line, "#HttpOnly_") {
			line = strings.TrimPrefix(line, "#HttpOnly_")
		} else if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		fields := strings.Split(line, "\t")
		if len(fields) != 7 {
			return SessionMalformed
		}
		host := strings.ToLower(strings.TrimPrefix(fields[0], "."))
		if host != domain && !strings.HasSuffix(host, "."+domain) {
			return SessionMalformed
		}
		expires, err := strconv.ParseInt(fields[4], 10, 64)
		if err != nil || expires < 0 || fields[5] == "" {
			return SessionMalformed
		}
		entries++
		name := strings.ToLower(fields[5])
		if name == "sessionid" || (platform == link.TypeTikTok && name == "sessionid_ss") {
			if fields[6] == "" {
				continue
			}
			loginCookie = true
			if expires == 0 || expires > now.Unix() {
				nonexpired = true
			}
		}
	}
	if scan.Err() != nil || entries == 0 {
		return SessionMalformed
	}
	if !loginCookie {
		return SessionLoginCookieMissing
	}
	if !nonexpired {
		return SessionLocallyExpired
	}
	return SessionUnchecked
}
