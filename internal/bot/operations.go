package bot

import (
	"context"
	"errors"
	"fmt"
	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
	"runtime/debug"
	"strings"
	"time"
	"xa4yy_vidsave/internal/download"
	"xa4yy_vidsave/internal/link"
	"xa4yy_vidsave/internal/operations"
	"xa4yy_vidsave/internal/storage"
)

type OperationalSnapshot struct {
	AuthPilotEnabled        bool                       `json:"auth_pilot_enabled"`
	InstagramSessionPresent bool                       `json:"instagram_session_present"`
	TikTokSessionPresent    bool                       `json:"tiktok_session_present"`
	InstagramSessionStatus  string                     `json:"instagram_session_status"`
	TikTokSessionStatus     string                     `json:"tiktok_session_status"`
	SchemaVersion           int                        `json:"schema_version"`
	GeneratedAt             time.Time                  `json:"generated_at"`
	StartedAt               time.Time                  `json:"started_at"`
	Revision                string                     `json:"revision,omitempty"`
	Queue                   operations.Queue           `json:"queue"`
	Runtime                 operations.RuntimeCounters `json:"runtime_since_start"`
	Resources               operations.Resources       `json:"resources"`
	History                 storage.OperationalHistory `json:"history"`
	InstagramPostsEnabled   bool                       `json:"instagram_posts_enabled"`
	CompressionEnabled      bool                       `json:"compression_enabled"`
}

func revision() string {
	if info, ok := debug.ReadBuildInfo(); ok {
		for _, s := range info.Settings {
			if s.Key == "vcs.revision" {
				return s.Value
			}
		}
	}
	return ""
}
// Provisioning status is independent of rollout flags. A valid file is not
// evidence that the remote account is still authenticated.
func sessionProvisioningStatus(path string, platform link.Type, now time.Time) (bool, string) {
	return download.SessionFileReady(path), string(download.InspectSession(path, platform, now))
}

func (b *Bot) Operations(ctx context.Context) (OperationalSnapshot, error) {
	a := OperationalSnapshot{SchemaVersion: 1, InstagramPostsEnabled: b.instagramPostsActive(), CompressionEnabled: b.compressionEnabled(), GeneratedAt: time.Now().UTC(), StartedAt: b.startedAt.UTC(), Revision: revision(), Runtime: b.ops.Snapshot(), Resources: operations.ResourcesSnapshot()}
	a.AuthPilotEnabled = b.cfg.AuthPilotEnabled && b.cfg.SmartQueueEnabled
	a.InstagramSessionPresent, a.InstagramSessionStatus = sessionProvisioningStatus(instagramSessionPath, link.TypeInstagram, a.GeneratedAt)
	a.TikTokSessionPresent, a.TikTokSessionStatus = sessionProvisioningStatus(tiktokSessionPath, link.TypeTikTok, a.GeneratedAt)
	if b.cfg.SmartQueueEnabled {
		q := b.smart()
		q.mu.Lock()
		a.Queue = operations.Queue{Enabled: true, Workers: smartWorkers, Running: q.running, Pending: len(q.pending), PendingLimit: q.waitingLimit, Admitted: q.requests, JoinedTotal: q.joinedTotal, RejectedTotal: q.rejectedTotal, TimedOutTotal: q.timedOutTotal}
		q.mu.Unlock()
	} else {
		a.Queue = operations.Queue{Workers: cap(b.downloadSlots), Running: len(b.downloadSlots)}
	}
	h, e := b.store.OperationalHistory(ctx)
	if e != nil {
		return a, e
	}
	a.History = h
	return a, nil
}
func latencyText(d operations.Distribution) string {
	if d.P50MS == nil || d.P95MS == nil {
		return "нет данных"
	}
	return fmt.Sprintf("p50 %.2f с / p95 %.2f с (n=%d)", float64(*d.P50MS)/1000, float64(*d.P95MS)/1000, d.Samples)
}
func formatOperations(a OperationalSnapshot) string {
	var s strings.Builder
	fmt.Fprintf(&s, "Состояние XA4Y\n\nОчередь: %d/%d активно, %d/%d ожидают\nПринято: %d · Объединено: %d · Отказов: %d · Тайм-аутов: %d\nОжидание: %s\n\nРезервный загрузчик (с запуска)\nУспех: %d/%d · Пропущено: %d · Ошибок: %d\n\nКэш: %d видео, %d фотоальбомов (%.2f МиБ в БД)\nОшибок отправки кэша: %d · Невалидных video file_id: %d\n\nПользователей с успешной загрузкой: %d\n\nЗадержки за 24 ч:\n", a.Queue.Running, a.Queue.Workers, a.Queue.Pending, a.Queue.PendingLimit, a.Queue.Admitted, a.Queue.JoinedTotal, a.Queue.RejectedTotal, a.Queue.TimedOutTotal, latencyText(a.Runtime.QueueWait), a.Runtime.FallbackSuccess, a.Runtime.FallbackAttempts, a.Runtime.FallbackSkipped, a.Runtime.FallbackFailure, a.History.VideoCacheRows, a.History.PhotoCacheRows, float64(a.History.CachePhysicalBytes)/1048576, a.Runtime.CacheSendFailures, a.Runtime.StaleVideoIDs, a.History.SuccessfulUsers)
	if len(a.History.Latency) == 0 {
		s.WriteString("нет данных\n")
	}
	for _, row := range a.History.Latency {
		fmt.Fprintf(&s, "%s / %s: p50 %.2f с, p95 %.2f с (n=%d)\n", row.Platform, row.Delivery, float64(row.P50MS)/1000, float64(row.P95MS)/1000, row.Samples)
	}
	s.WriteString("\nОшибки за 24 ч:\n")
	if len(a.History.Errors) == 0 {
		s.WriteString("нет\n")
	}
	for _, row := range a.History.Errors {
		fmt.Fprintf(&s, "%s: %d\n", row.Status, row.Count)
	}
	s.WriteString("\nЗагрузчики (с запуска, по фактическим запросам):\n")
	if len(a.Runtime.Extractors) == 0 {
		s.WriteString("нет данных\n")
	}
	for _, v := range a.Runtime.Extractors {
		fmt.Fprintf(&s, "%s / %s: %d / %d\n", v.Name, v.Platform, v.Success, v.Attempts)
	}
	fmt.Fprintf(&s, "\nСжатие: %t · активно %d/1 · успех %d/%d · ошибки %d\n", a.CompressionEnabled, a.Runtime.CompressionActive, a.Runtime.CompressionSuccess, a.Runtime.CompressionAttempts, a.Runtime.CompressionFailure)
	fmt.Fprintf(&s, "Объём успешных сжатий: %.1f → %.1f МиБ\nДлительность: %s\n", float64(a.Runtime.CompressionInputBytes)/1048576, float64(a.Runtime.CompressionOutputBytes)/1048576, latencyText(a.Runtime.CompressionTime))
	fmt.Fprintf(&s, "\nInstagram-посты: %t · в кэше %d\n", a.InstagramPostsEnabled, a.History.InstagramPostCacheRows)
	fmt.Fprintf(&s, "\nAuth-пилот: %t · файлы сессий IG/TikTok: %t/%t\nСостояние IG/TikTok: %s/%s\nПубличных попыток %d · вход: %d/%d · ошибки %d\n", a.AuthPilotEnabled, a.InstagramSessionPresent, a.TikTokSessionPresent, a.InstagramSessionStatus, a.TikTokSessionStatus, a.Runtime.AuthPilotPublic, a.Runtime.AuthPilotSuccess, a.Runtime.AuthPilotAttempts, a.Runtime.AuthPilotFailures)
	s.WriteString("\n" + resourceText(a.Resources))
	if a.Revision != "" {
		fmt.Fprintf(&s, "\nВерсия: %.12s", a.Revision)
	}
	return s.String()
}
func (b *Bot) sendOperations(chatID int64) {
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	a, e := b.Operations(ctx)
	if e != nil {
		b.sender.Text(chatID, "Мониторинг временно недоступен")
		return
	}
	b.sender.Text(chatID, formatOperations(a))
}

// Count only explicit Telegram 400 file-ID errors as stale candidates.
// No cache deletion or resend on ambiguous transport/permission failures.
func isInvalidVideoFileID(err error) bool {
	var apiErr *tgbotapi.Error
	if !errors.As(err, &apiErr) || apiErr.Code != 400 {
		return false
	}
	msg := strings.ToLower(apiErr.Message)
	return strings.Contains(msg, "wrong file identifier") || strings.Contains(msg, "invalid file_id") || strings.Contains(msg, "file reference expired")
}
func (b *Bot) recordCacheSendFailure(err error, video bool) {
	b.ops.CacheSendFailures.Add(1)
	if video && isInvalidVideoFileID(err) {
		b.ops.StaleVideoIDs.Add(1)
	}
}
