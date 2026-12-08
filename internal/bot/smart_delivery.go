package bot

import (
	"context"
	"time"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
	"go.uber.org/zap"
	"xa4yy_vidsave/internal/link"
)

func (b *Bot) sendSharedVideo(chatID int64, replyID int, sourceKey, id string) string {
	video := tgbotapi.NewVideo(chatID, tgbotapi.FileID(id))
	video.Caption = videoCaption
	video.SupportsStreaming = true
	video.ReplyMarkup = shareKeyboard(sourceKey)
	setReply(&video.BaseChat, replyID)
	if err := b.sender.Send(video); err != nil {
		b.recordCacheSendFailure(err, true)
		b.log.Warn("shared video send failed", zap.Error(err))
		return "send_error"
	}
	return "success"
}

func sharedFailure(progress *downloadStatus, r sharedResult, err error) string {
	if err != nil {
		progress.showError("busy", "⏳ Время ожидания загрузки истекло. Попробуй позже.")
		return "busy"
	}
	if r.status == "" || r.status == "success" {
		r.status = "send_error"
	}
	if r.code == "" {
		r.code = "send_error"
		r.text = "Не удалось получить результат загрузки 😕"
	}
	progress.showError(r.code, r.text)
	return r.status
}

func (b *Bot) deliverSharedVideo(ctx context.Context, j *smartJob, chatKind string, chatID int64, replyID int, parsed link.Parsed, key string) (status, cache string) {
	status, cache = "internal_error", "none"
	progress := b.beginDownloadStatus(ctx, chatKind, chatID, replyID, parsed.LinkType)
	defer func() { progress.finish(status == "success") }()
	started := time.Now()
	progress.stage("downloading")
	r, err := b.waitShared(ctx, j)
	b.log.Info("smart queue joined video", zap.Duration("wait", time.Since(started)), zap.String("status", r.status))
	if err != nil || r.videoID == "" {
		status = sharedFailure(progress, r, err)
		return
	}
	progress.stage("sending")
	status = b.sendSharedVideo(chatID, replyID, key, r.videoID)
	if status == "success" {
		cache = "shared"
	} else {
		progress.showError("send_error", "не удалось отправить видео 😢")
	}
	return
}

func (b *Bot) deliverSharedPhotos(ctx context.Context, j *smartJob, chatKind string, chatID int64, replyID int) (status, cache string) {
	status, cache = "internal_error", "none"
	progress := b.beginPhotoStatus(ctx, chatKind, chatID, replyID)
	defer func() { progress.finish(status == "success") }()
	started := time.Now()
	progress.stage("downloading")
	r, err := b.waitShared(ctx, j)
	b.log.Info("smart queue joined photos", zap.Duration("wait", time.Since(started)), zap.String("status", r.status))
	if err != nil || len(r.photoIDs) == 0 {
		status = sharedFailure(progress, r, err)
		return
	}
	progress.stage("sending")
	if _, err := b.sendPhotoAlbum(chatID, replyID, nil, r.photoIDs); err != nil {
		b.recordCacheSendFailure(err, false)
		status = "send_error"
		progress.showError("send_error", "Не удалось отправить фотографии 😕")
		return
	}
	status, cache = "success", "shared"
	return
}
