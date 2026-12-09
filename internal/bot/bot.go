package bot

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"xa4yy_vidsave/internal/adminapi"
	"xa4yy_vidsave/internal/config"
	"xa4yy_vidsave/internal/link"
	"xa4yy_vidsave/internal/operations"
	"xa4yy_vidsave/internal/storage"

	"go.uber.org/zap"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
)

// Bot — основная структура бота.
type Bot struct {
	adminSettings     atomic.Pointer[adminapi.Settings]
	api               *tgbotapi.BotAPI
	cfg               *config.Config
	log               *zap.Logger
	sender            *Sender
	store             *storage.Storage
	downloadSlots     chan struct{}
	downloadWaitSlots chan struct{}
	downloadGate      *downloadGate
	smartOnce         sync.Once
	compressionOnce   sync.Once
	compressionSlot   chan struct{}
	smartQueue        *smartQueue
	ops               operations.Counters
	startedAt         time.Time
	downloadWidgetAPI *downloadWidgetAPI
}

// New создаёт экземпляр бота.
func New(cfg *config.Config, log *zap.Logger, store *storage.Storage) (*Bot, error) {
	api, err := tgbotapi.NewBotAPIWithClient(cfg.BotToken, tgbotapi.APIEndpoint, &http.Client{Timeout: 90 * time.Second})
	if err != nil {
		return nil, err
	}

	maxConcurrentDownloads := cfg.MaxConcurrentDownloads
	if maxConcurrentDownloads < 1 {
		maxConcurrentDownloads = 3
	}

	log.Info("bot authorized",
		zap.String("username", api.Self.UserName),
		zap.Bool("can_read_all_group_messages", api.Self.CanReadAllGroupMessages),
		zap.Int("max_concurrent_downloads", maxConcurrentDownloads),
	)
	if !api.Self.CanReadAllGroupMessages {
		log.Warn("Telegram privacy mode is enabled; disable it via BotFather /setprivacy to receive ordinary group messages")
	}

	bot := &Bot{
		startedAt:         time.Now(),
		api:               api,
		cfg:               cfg,
		log:               log,
		sender:            NewSender(api, log),
		store:             store,
		downloadSlots:     make(chan struct{}, maxConcurrentDownloads),
		downloadWaitSlots: make(chan struct{}, maxConcurrentDownloads+max(1, cfg.MaxWaitingDownloads)),
		downloadGate:      newDownloadGate(cfg),
		downloadWidgetAPI: newDownloadWidgetAPI(cfg.BotToken),
	}
	bot.installCommandMenu()
	return bot, nil
}

// Run запускает long-polling обработку обновлений.
// Блокирует до отмены ctx.
func (b *Bot) Run(ctx context.Context) {
	if b.adminSettings.Load() != nil { go b.backfillUserProfiles(ctx) }
	if b.cfg.AnalyticsWidgetsEnabled {
		// Exactly one long-poll session: the widget-aware decoder replaces
		// the legacy library's GetUpdatesChan while this feature is enabled.
		b.pollUpdates(ctx)
		b.log.Info("shutting down gracefully")
		return
	}
	// Feature disabled (default): preserve the unchanged production polling path.
	u := tgbotapi.NewUpdate(0)
	u.Timeout = 30
	updates := b.api.GetUpdatesChan(u)
	b.log.Info("bot started, waiting for updates...")
	for {
		select {
		case <-ctx.Done():
			b.log.Info("shutting down gracefully")
			return
		case upd := <-updates:
			go b.handleUpdate(ctx, upd)
		}
	}
}

// downloadWidgetActive gates Stage 3 for controlled owner pilots; no existing
// user is affected until the feature flag is enabled.
func (b *Bot) downloadWidgetActive(userID int64) bool {
	if b == nil || b.cfg == nil || !b.cfg.DownloadWidgetsEnabled {
		return false
	}
	if len(b.cfg.DownloadWidgetPilotIDs) == 0 {
		return true // explicit enable with empty pilot = full rollout
	}
	_, ok := b.cfg.DownloadWidgetPilotIDs[userID]
	return ok
}

// handleUpdate обрабатывает одно обновление (сообщение пользователя).
func (b *Bot) handleUpdate(ctx context.Context, upd tgbotapi.Update) {
	// Inline-запросы (кнопка «Поделиться»)
	if upd.InlineQuery != nil {
		b.handleInlineQuery(upd.InlineQuery)
		return
	}

	if upd.Message == nil {
		return
	}

	msg := upd.Message
	chatID := msg.Chat.ID
	isPrivate := msg.Chat.IsPrivate()
	isGroup := msg.Chat.IsGroup() || msg.Chat.IsSuperGroup()
	if !isPrivate && !isGroup {
		return
	}

	replyToMessageID := 0
	if isGroup {
		replyToMessageID = msg.MessageID
	}

	// Защита от паники в хендлерах
	defer func() {
		if r := recover(); r != nil {
			b.log.Error("panic in handler", zap.Any("recover", r), zap.Int64("chat_id", chatID))
			b.sender.TextReply(chatID, replyToMessageID, "что-то сломалось 😵 попробуй позже")
		}
	}()

	// Не реагируем на сообщения других ботов, чтобы избежать циклов в группах.
	if msg.From != nil && msg.From.IsBot {
		return
	}

	// Only direct interaction is counted; passive group messages are excluded.
	if isPrivate || msg.IsCommand() {
		b.trackUser(ctx, msg.From)
	}

	// Команды
	if msg.IsCommand() {
		b.handleCommand(chatID, msg)
		return
	}

	var parsedLinks []link.Parsed
	var truncated bool
	settings := b.currentAdminSettings()
	if settings.Batch {
		parsedLinks, truncated = supportedBatchLinks(msg, b.cfg.AllowedHosts, settings.BatchLimit)
	} else if parsed, ok := firstSupportedLink(msg, b.cfg.AllowedHosts); ok {
		parsedLinks = []link.Parsed{parsed}
	}
	if len(parsedLinks) == 0 {
		// В группах обычные сообщения и неподдерживаемые ссылки игнорируются без шума.
		if isGroup {
			return
		}

		text := strings.TrimSpace(messageText(msg))
		if text == "" {
			b.sender.Text(chatID, "кинь ссылку текстом 👇")
			return
		}

		_, err := link.Parse(text, b.cfg.AllowedHosts)
		b.handleParseError(chatID, text, err)
		return
	}

	if isGroup {
		b.trackUser(ctx, msg.From)
	}

	userID := int64(0)
	if msg.From != nil {
		userID = msg.From.ID
	}
	chatKind := "private"
	if isGroup {
		chatKind = "group"
	}
	if truncated && (isPrivate || b.downloadGate.shouldNotify(chatID)) {
		b.sender.TextReply(chatID, replyToMessageID, fmt.Sprintf("За одно сообщение обрабатываю до %d разных ссылок. Остальные пришли отдельно.", settings.BatchLimit))
	}
	for _, parsed := range parsedLinks {
		if ctx.Err() != nil {
			return
		}
		b.handleParsedLink(ctx, userID, chatKind, chatID, replyToMessageID, parsed)
	}
}

// Each batch item goes through the same admission, cache and queue as a single link.
func (b *Bot) handleParsedLink(ctx context.Context, userID int64, chatKind string, chatID int64, replyToMessageID int, parsed link.Parsed) {
	isPrivate := chatKind == "private"
	ctx = b.withRequestSettings(ctx)
	settings := b.requestSettings(ctx)
	if !settings.Allows(string(parsed.LinkType)) {
		if isPrivate || b.downloadGate.shouldNotify(chatID) {
			b.sender.TextReply(chatID, replyToMessageID, "Загрузка временно недоступна. Попробуй позже.")
		}
		return
	}
	// TikTok short links may point to /photo/ instead of /video/.
	// Resolve only trusted TikTok HTTPS redirects when photos are enabled.
	if b.cfg.SmartQueueEnabled && parsed.LinkType == link.TypeTikTok {
		if link.IsTikTokShort(parsed) {
			q := b.smart()
			// Bound pre-queue network resolution too. When busy, reject rather
			// than letting arbitrary update goroutines issue HEAD requests.
			var ok bool
			parsed, ok = b.normalizeShare(ctx, q, parsed)
			if !ok {
				if b.downloadGate.shouldNotify(chatID) {
					b.errorWidgetOrText(chatID, replyToMessageID, "tiktok", "busy", "⏳ Сейчас много ссылок. Попробуй чуть позже.", isPrivate)
				}
				return
			}
		} else {
			parsed = link.NormalizeTikTok(ctx, parsed, nil)
		}
	} else if settings.Photos && b.photoActive(userID) && link.IsTikTokShort(parsed) {
		parsed = link.ResolveTikTokShort(ctx, parsed, nil)
	}
	if parsed.IsInstagramPost && b.instagramPostsActive() {
		b.handleInstagramPost(ctx, userID, chatKind, chatID, replyToMessageID, parsed)
		return
	}
	if parsed.IsPhoto {
		if settings.Photos && b.photoActive(userID) {
			b.handleTikTokPhotos(ctx, userID, chatKind, chatID, replyToMessageID, parsed)
		} else {
			b.errorWidgetOrText(chatID, replyToMessageID, "tiktok", "unsupported_url", "📷 Скачивание TikTok-фотографий пока недоступно. Пришли ссылку на видео.", isPrivate)
		}
		return
	}

	b.log.Info("link accepted",
		zap.String("type", string(parsed.LinkType)),
		zap.String("video_id", parsed.VideoID),
		zap.String("host", parsed.Host),
	)

	switch parsed.LinkType {
	case link.TypeInstagram, link.TypeTikTok, link.TypeYouTube:
		b.handleDownload(ctx, userID, chatKind, chatID, replyToMessageID, parsed)
	default:
		b.sender.TextReply(chatID, replyToMessageID, "этот тип пока не поддерживаю 😕")
	}
}
