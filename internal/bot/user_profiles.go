package bot

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"go.uber.org/zap"
	"xa4yy_vidsave/internal/storage"
)

// Query only the official Bot API for users who already interacted with us.
// Never use a user session, send a message or retain unrelated ChatFullInfo fields.
func lookupUserProfile(ctx context.Context, client *http.Client, endpoint string, id int64) (*storage.UserProfile, bool) {
	form := url.Values{"chat_id": {strconv.FormatInt(id, 10)}}
	req, e := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(form.Encode()))
	if e != nil {
		return nil, false
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	res, e := client.Do(req)
	if e != nil {
		return nil, false
	}
	defer res.Body.Close()
	var reply struct {
		OK        bool `json:"ok"`
		ErrorCode int  `json:"error_code"`
		Result    struct {
			ID        int64  `json:"id"`
			Type      string `json:"type"`
			Username  string `json:"username"`
			FirstName string `json:"first_name"`
			LastName  string `json:"last_name"`
		} `json:"result"`
	}
	if json.NewDecoder(io.LimitReader(res.Body, 256<<10)).Decode(&reply) != nil {
		return nil, false
	}
	if !reply.OK {
		// Rate limits, authorization errors and transport failures stop this run.
		return nil, reply.ErrorCode == 400 || reply.ErrorCode == 403
	}
	if res.StatusCode != 200 || reply.Result.ID != id || reply.Result.Type != "private" {
		return nil, false
	}
	return &storage.UserProfile{Username: reply.Result.Username, FirstName: reply.Result.FirstName, LastName: reply.Result.LastName}, true
}

func (b *Bot) backfillUserProfiles(ctx context.Context) {
	ids, e := b.store.PendingUserProfiles(ctx, 100)
	if e != nil {
		b.log.Warn("profile backfill selection failed")
		return
	}
	if len(ids) == 0 {
		return
	}
	client := &http.Client{Timeout: 8 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	endpoint := fmt.Sprintf("https://api.telegram.org/bot%s/getChat", b.cfg.BotToken)
	completed, unavailable := 0, 0
	for _, id := range ids {
		if ctx.Err() != nil {
			break
		}
		p, terminal := lookupUserProfile(ctx, client, endpoint, id)
		if !terminal {
			b.log.Warn("profile backfill paused after transient Telegram failure")
			break
		}
		if e = b.store.CompleteUserBackfill(ctx, id, p); e != nil {
			b.log.Warn("profile backfill write failed")
			break
		}
		if p == nil {
			unavailable++
		} else {
			completed++
		}
		timer := time.NewTimer(time.Second)
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
		}
	}
	b.log.Info("profile backfill finished", zap.Int("available", completed), zap.Int("unavailable", unavailable), zap.Int("selected", len(ids)))
}
