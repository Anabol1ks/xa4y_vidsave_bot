package bot

import (
	"context"
	"errors"
	"fmt"
	"time"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
	"go.uber.org/zap"
	"xa4yy_vidsave/internal/download"
	"xa4yy_vidsave/internal/link"
	"xa4yy_vidsave/internal/operations"
	"xa4yy_vidsave/internal/storage"
)

func (b *Bot) instagramPostsActive() bool {
	return b.cfg != nil && b.cfg.SmartQueueEnabled && b.cfg.InstagramPostsEnabled
}

// Generic temporary status, since the current widgets describe either a
// video or a TikTok photo-only post, not a mixed Instagram album.
func (b *Bot) beginInstagramStatus(chatID int64, replyID int) *downloadStatus {
	return &downloadStatus{b: b, chatID: chatID, replyID: replyID, textMessage: b.sender.TextWithResponseReply(chatID, replyID, "⏳ сек, качаю")}
}

func (b *Bot) handleInstagramPost(ctx context.Context, userID int64, chatKind string, chatID int64, replyID int, p link.Parsed) {
	if !b.instagramPostsActive() || !p.IsInstagramPost {
		return
	}
	start := time.Now()
	status, cache := "internal_error", "none"
	defer func() {
		if userID <= 0 {
			return
		}
		c, cancel := context.WithTimeout(context.Background(), 4*time.Second)
		defer cancel()
		if e := b.store.RecordRequest(c, storage.MediaRequest{TelegramUserID: userID, Platform: "instagram", ChatKind: chatKind, Status: status, CacheKind: cache, DurationMS: time.Since(start).Milliseconds()}); e != nil {
			b.log.Warn("Instagram post analytics failed", zap.Error(e))
		}
	}()
	key := "instagram-post:" + p.VideoID
	release, e := b.admitMedia(userID, chatID, key, chatKind == "group", true)
	if e != nil {
		status = "busy"
		if b.downloadGate.shouldNotify(chatID) {
			b.errorWidgetOrText(chatID, replyID, "instagram", "busy", "⏳ Сейчас много запросов. Попробуй чуть позже.", chatKind == "private")
		}
		return
	}
	defer release()
	sendCached := func(ids []storage.InstagramFile) {
		if _, e := b.sendInstagramAlbum(chatID, replyID, nil, ids); e != nil {
			status = "send_error"
			b.recordCacheSendFailure(e, false)
			b.errorWidgetOrText(chatID, replyID, "instagram", "send_error", "Не удалось отправить публикацию Instagram.", chatKind == "private")
			return
		}
		status, cache = "success", "instagram_post"
	}
	if ids, e := b.store.LookupInstagramPost(key); e == nil {
		sendCached(ids)
		return
	}
	job, leader, e := b.smart().join(key)
	if e != nil {
		status = "busy"
		if b.downloadGate.shouldNotify(chatID) {
			b.errorWidgetOrText(chatID, replyID, "instagram", "busy", "⏳ Очередь заполнена. Попробуй позже.", chatKind == "private")
		}
		return
	}
	if !leader {
		progress := b.beginInstagramStatus(chatID, replyID)
		defer func() { progress.finish(status == "success") }()
		r, e := b.waitShared(ctx, job)
		if e != nil || len(r.instagramItems) == 0 {
			status = sharedFailure(progress, r, e)
			return
		}
		if _, e = b.sendInstagramAlbum(chatID, replyID, nil, r.instagramItems); e != nil {
			status = "send_error"
			b.recordCacheSendFailure(e, false)
			progress.showError("send_error", "Не удалось отправить публикацию Instagram.")
			return
		}
		status, cache = "success", "shared"
		return
	}
	var shared sharedResult
	defer func() { shared.status = status; b.smart().finish(job, shared) }()
	if ids, e := b.store.LookupInstagramPost(key); e == nil {
		shared.instagramItems = ids
		sendCached(ids)
		return
	}
	progress := b.beginInstagramStatus(chatID, replyID)
	defer func() {
		shared.code, shared.text = progress.sharedErrorCode, progress.sharedErrorText
		progress.finish(status == "success")
	}()
	if e = b.waitSmartSlot(ctx, job); e != nil {
		status = "busy"
		progress.showError("busy", "⏳ Время ожидания в очереди истекло. Попробуй позже.")
		return
	}
	c, cancel := context.WithTimeout(ctx, b.mediaTimeout())
	defer cancel()
	r, e := download.DownloadInstagramPost(operations.WithCounters(c, &b.ops), p.Raw, b.cfg.Proxy)
	if e != nil {
		switch {
		case errors.Is(e, download.ErrYtDlpAuth):
			status = "auth_required"
			progress.showError("auth_required", "Instagram требует авторизацию. В публичном режиме получить пост не удалось.")
		case errors.Is(e, download.ErrYtDlpPrivate):
			status = "private_video"
			progress.showError("private_video", "Публикация закрыта настройками приватности.")
		case errors.Is(e, download.ErrYtDlpRateLimited):
			status = "source_rate_limited"
			progress.showError("source_rate_limited", "Instagram временно ограничил запросы. Попробуй позже.")
		case errors.Is(e, download.ErrInstagramTooMany), errors.Is(e, download.ErrVideoTooLarge):
			status = "too_large"
			progress.showError("too_large", "Публикация превышает лимит: 20 элементов, 10 МиБ на фото, 50 МиБ на видео, 80 МиБ на пост.")
		case errors.Is(e, download.ErrVideoResources):
			status = "resource_limit"
			progress.showError("resource_limit", "Сейчас недостаточно ресурсов сервера. Попробуй позже.")
		case errors.Is(e, context.DeadlineExceeded), errors.Is(e, context.Canceled):
			status = "network_error"
			progress.showError("network_error", "Время получения публикации истекло.")
		default:
			status = "post_unavailable"
			progress.showError("download_error", "Не удалось получить публикацию целиком. Попробуй другую публичную ссылку.")
		}
		return
	}
	defer r.Cleanup()
	ids, e := b.sendInstagramAlbum(chatID, replyID, r.Items, nil)
	if e != nil {
		status = "send_error"
		progress.showError("send_error", "Не удалось отправить публикацию целиком.")
		return
	}
	status = "success"
	shared.instagramItems = ids
	if e = b.store.SaveInstagramPost(key, ids); e != nil {
		b.log.Warn("Instagram post cache write failed", zap.Error(e))
	}
}

// Use paths rather than buffering an entire carousel in Go heap. All input
// media are validated before the first send. Never resend an ambiguous chunk.
func (b *Bot) sendInstagramAlbum(chatID int64, replyID int, items []download.InstagramItem, cached []storage.InstagramFile) ([]storage.InstagramFile, error) {
	count := len(items)
	if len(cached) > 0 {
		count = len(cached)
	}
	if count < 1 || count > download.MaxInstagramItems {
		return nil, errors.New("invalid post count")
	}
	kinds := make([]string, count)
	files := make([]tgbotapi.RequestFileData, count)
	for i := range kinds {
		if len(cached) > 0 {
			kinds[i] = cached[i].Kind
			files[i] = tgbotapi.FileID(cached[i].FileID)
		} else {
			kinds[i] = items[i].Kind
			files[i] = tgbotapi.FilePath(items[i].Path)
		}
		if kinds[i] != "photo" && kinds[i] != "video" {
			return nil, errors.New("invalid media kind")
		}
	}
	out := make([]storage.InstagramFile, 0, count)
	for start := 0; start < count; start += 10 {
		end := min(start+10, count)
		reply := 0
		caption := ""
		if start == 0 {
			reply = replyID
			caption = "@XA4yy"
		}
		var messages []tgbotapi.Message
		if end-start == 1 {
			var msg *tgbotapi.Message
			var e error
			if kinds[start] == "photo" {
				p := tgbotapi.NewPhoto(chatID, files[start])
				p.Caption = caption
				setReply(&p.BaseChat, reply)
				msg, e = b.sender.SendWithResponse(p)
			} else {
				v := tgbotapi.NewVideo(chatID, files[start])
				v.Caption = caption
				v.SupportsStreaming = true
				setReply(&v.BaseChat, reply)
				msg, e = b.sender.SendWithResponse(v)
			}
			if e != nil {
				return nil, e
			}
			if msg == nil {
				return nil, errors.New("empty media response")
			}
			messages = []tgbotapi.Message{*msg}
		} else {
			media := make([]interface{}, 0, end-start)
			for i := start; i < end; i++ {
				cap := ""
				if i == start {
					cap = caption
				}
				if kinds[i] == "photo" {
					p := tgbotapi.NewInputMediaPhoto(files[i])
					p.Caption = cap
					media = append(media, p)
				} else {
					v := tgbotapi.NewInputMediaVideo(files[i])
					v.Caption = cap
					v.SupportsStreaming = true
					media = append(media, v)
				}
			}
			group := tgbotapi.NewMediaGroup(chatID, media)
			group.ReplyToMessageID = reply
			var e error
			messages, e = b.sender.SendPhotosGroup(group)
			if e != nil {
				return nil, e
			}
		}
		if len(messages) != end-start {
			return nil, errors.New("unexpected media response count")
		}
		for i, msg := range messages {
			kind := kinds[start+i]
			var id string
			if kind == "photo" {
				var e error
				id, e = bestPhotoFileID(msg)
				if e != nil {
					return nil, e
				}
			} else if msg.Video != nil {
				id = msg.Video.FileID
			}
			if id == "" {
				return nil, fmt.Errorf("missing %s file ID", kind)
			}
			out = append(out, storage.InstagramFile{Kind: kind, FileID: id})
		}
	}
	return out, nil
}
