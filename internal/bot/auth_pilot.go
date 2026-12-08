package bot

import (
	"context"
	"errors"
	"fmt"
	"os"
	"regexp"
	"strings"
	"time"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
	"go.uber.org/zap"
	"xa4yy_vidsave/internal/download"
	"xa4yy_vidsave/internal/link"
	"xa4yy_vidsave/internal/operations"
	"xa4yy_vidsave/internal/storage"
)

const instagramSessionPath = "/run/xa4y-auth/instagram.cookies"
const tiktokSessionPath = "/run/xa4y-auth/tiktok.cookies"

var pilotTikTokPath = regexp.MustCompile(`^/@[A-Za-z0-9._-]+/video/[0-9]+/?$`)
var pilotInstagramID = regexp.MustCompile(`^[A-Za-z0-9_-]{1,28}$`)

// An exact per-source allowlist is an operator attestation of independent
// public visibility and permission. A login error by itself is not evidence.
func (b *Bot) approvedPilotSource(userID, chatID int64, chatKind string, p link.Parsed) (key, raw, session string, ok bool) {
	if b.cfg == nil || !b.cfg.AuthPilotEnabled || !b.cfg.SmartQueueEnabled || chatKind != "private" || userID <= 0 || userID != chatID {
		return
	}
	if _, admin := b.cfg.AdminTelegramIDs[userID]; !admin {
		return
	}
	switch p.LinkType {
	case link.TypeInstagram:
		if !b.cfg.AuthPilotInstagram || !pilotInstagramID.MatchString(p.VideoID) || (p.Hostname != "www.instagram.com" && p.Hostname != "instagram.com") {
			return
		}
		kind := "reel"
		if p.IsInstagramPost {
			kind = "p"
		} else if !strings.HasPrefix(p.Path, "/reel/") && !strings.HasPrefix(p.Path, "/reels/") {
			return
		}
		key = "instagram-" + kind + ":" + p.VideoID
		raw = "https://www.instagram.com/" + kind + "/" + p.VideoID + "/"
		session = instagramSessionPath
	case link.TypeTikTok:
		if !b.cfg.AuthPilotTikTok || p.IsPhoto || !pilotTikTokPath.MatchString(p.Path) || (p.Hostname != "www.tiktok.com" && p.Hostname != "tiktok.com") {
			return
		}
		key = "tiktok-video:" + p.VideoID
		raw = "https://www.tiktok.com" + p.Path
		session = tiktokSessionPath
	default:
		return
	}
	_, ok = b.cfg.AuthPilotSources[key]
	return
}

// The pilot is deliberately not attached to the public cache, deduplication,
// inline sharing or public singleflight. One private owner request only.
func (b *Bot) handleAuthPilot(ctx context.Context, userID, chatID int64, replyID int, p link.Parsed, key, raw, session string) {
	started := time.Now()
	status := "internal_error"
	defer func() {
		c, cancel := context.WithTimeout(context.Background(), 4*time.Second)
		defer cancel()
		if e := b.store.RecordRequest(c, storage.MediaRequest{TelegramUserID: userID, Platform: string(p.LinkType), ChatKind: "private", Status: status, CacheKind: "none", DurationMS: time.Since(started).Milliseconds()}); e != nil {
			b.log.Warn("pilot analytics failed", zap.Error(e))
		}
	}()
	queueKey := fmt.Sprintf("auth-pilot:%d:%s", userID, key)
	release, e := b.admitMedia(userID, chatID, queueKey, false, true)
	if e != nil {
		status = "busy"
		b.sender.TextReply(chatID, replyID, "Очередь занята. Попробуй позже.")
		return
	}
	defer release()
	job, leader, e := b.smart().join(queueKey)
	if e != nil || !leader {
		status = "busy"
		b.sender.TextReply(chatID, replyID, "Проверка уже выполняется или очередь занята.")
		return
	}
	defer func() { b.smart().finish(job, sharedResult{status: status}) }()
	progress := b.beginInstagramStatus(chatID, replyID)
	defer func() { progress.finish(status == "success") }()
	if e = b.waitSmartSlot(ctx, job); e != nil {
		status = "busy"
		progress.showError("busy", "Время ожидания в очереди истекло.")
		return
	}
	c, cancel := context.WithTimeout(operations.WithCounters(ctx, &b.ops), b.mediaTimeout())
	defer cancel()
	b.ops.AuthPilotPublic.Add(1)
	fail := func(err error) {
		switch {
		case errors.Is(err, download.ErrSessionUnavailable):
			status = "auth_session_unavailable"
			progress.showError("auth_required", "Сессия пилота не подключена.")
		case errors.Is(err, download.ErrYtDlpAuth):
			status = "auth_required"
			progress.showError("auth_required", "Требуется действующая авторизация. Проверь сессию.")
		case errors.Is(err, download.ErrYtDlpRestricted), errors.Is(err, download.ErrYtDlpPrivate):
			status = "source_restricted"
			progress.showError("source_restricted", "Публикация ограничена. Повторять запрос не будем.")
		case errors.Is(err, download.ErrYtDlpRateLimited):
			status = "source_rate_limited"
			progress.showError("source_rate_limited", "Платформа ограничила запросы.")
		default:
			status = "download_error"
			progress.showError("download_error", "Не удалось получить разрешённую публикацию.")
		}
	}
	if p.IsInstagramPost {
		r, used, e := download.RunApprovedFallback(c, func(c context.Context) (*download.InstagramResult, error) {
			return download.DownloadInstagramPost(c, raw, b.cfg.Proxy)
		}, func(c context.Context) (*download.InstagramResult, error) {
			return download.DownloadInstagramPost(download.WithApprovedSession(c, p.LinkType, session), raw, b.cfg.Proxy)
		})
		b.recordAuthPilot(used, e)
		if e != nil {
			fail(e)
			return
		}
		defer r.Cleanup()
		if _, e = b.sendInstagramAlbum(chatID, replyID, r.Items, nil); e != nil {
			status = "send_error"
			progress.showError("send_error", "Не удалось отправить публикацию.")
			return
		}
	} else {
		c = download.WithVideoPolicy(c, b.cfg.MaxDownloadBytes, b.videoSendLimit())
		r, used, e := download.RunApprovedFallback(c, func(c context.Context) (*download.VideoResult, error) {
			return download.DownloadVideoWithProgress(download.WithAnonymousPilot(c), raw, b.cfg.Proxy, p.LinkType, b.log, nil)
		}, func(c context.Context) (*download.VideoResult, error) {
			return download.DownloadVideoWithProgress(download.WithApprovedSession(c, p.LinkType, session), raw, b.cfg.Proxy, p.LinkType, b.log, nil)
		})
		b.recordAuthPilot(used, e)
		if e != nil {
			fail(e)
			return
		}
		if b.compressionEnabled() {
			r, e = b.prepareSmartVideo(c, r)
			if e != nil {
				fail(e)
				return
			}
		}
		defer cleanup(r.FilePath, b.log)
		st, e := os.Stat(r.FilePath)
		if e != nil || st.Size() <= 0 || st.Size() > b.videoSendLimit() {
			fail(download.ErrVideoTooLarge)
			return
		}
		video := tgbotapi.NewVideo(chatID, tgbotapi.FilePath(r.FilePath))
		video.Caption = "@XA4yy"
		video.SupportsStreaming = true
		setReply(&video.BaseChat, replyID)
		if e = b.sender.Send(video); e != nil {
			status = "send_error"
			progress.showError("send_error", "Не удалось отправить видео.")
			return
		}
	}
	status = "success"
}

func (b *Bot) recordAuthPilot(used bool, e error) {
	if !used {
		return
	}
	b.ops.AuthPilotAttempts.Add(1)
	if e != nil {
		b.ops.AuthPilotFailures.Add(1)
	} else {
		b.ops.AuthPilotSuccess.Add(1)
	}
}
