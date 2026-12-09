package bot

import (
	"context"
	"errors"
	"sync"
	"time"

	"xa4yy_vidsave/internal/adminapi"
	"xa4yy_vidsave/internal/operations"
	"xa4yy_vidsave/internal/storage"
)

type adminContextKey struct{}

func (b *Bot) adminDefaults() adminapi.Settings {
	s := adminapi.Settings{Version: 1, TikTok: true, Instagram: true, YouTube: true, BatchLimit: smartPerUser, UserLimit: smartPerUserMinute}
	if b.cfg != nil {
		s.Photos = b.cfg.TikTokPhotosEnabled
		s.Fallback = b.cfg.TikTokVideoFallbackEnabled
		s.Compression = b.cfg.SmartQueueEnabled && b.cfg.SmartCompressionEnabled
		s.Batch = b.cfg.SmartQueueEnabled && b.cfg.BatchLinksEnabled
	}
	return s
}
func (b *Bot) currentAdminSettings() adminapi.Settings {
	ceiling := b.adminDefaults()
	p := b.adminSettings.Load()
	if p == nil {
		return ceiling
	}
	s := *p
	s.Photos = s.Photos && ceiling.Photos
	s.Fallback = s.Fallback && ceiling.Fallback
	s.Compression = s.Compression && ceiling.Compression
	s.Batch = s.Batch && ceiling.Batch
	return s
}
func (b *Bot) requestSettings(ctx context.Context) adminapi.Settings {
	if s, ok := ctx.Value(adminContextKey{}).(adminapi.Settings); ok {
		return s
	}
	return b.currentAdminSettings()
}
func (b *Bot) withRequestSettings(ctx context.Context) context.Context {
	return context.WithValue(ctx, adminContextKey{}, b.currentAdminSettings())
}

type AdminProvider struct {
	b  *Bot
	mu sync.Mutex
}

func (b *Bot) InitAdmin(ctx context.Context) (*AdminProvider, error) {
	if b.cfg == nil || !b.cfg.SmartQueueEnabled || b.cfg.InstagramPostsEnabled {
		return nil, errors.New("admin API requires smart queue and Stage 11 disabled")
	}
	if len(b.cfg.AdminTelegramIDs) == 0 {
		return nil, errors.New("admin owner allowlist required")
	}
	state, e := b.store.InitAdmin(ctx, b.adminDefaults())
	if e != nil {
		return nil, e
	}
	if e = b.store.RecordAdminRuntimeStart(ctx, revision(), b.startedAt); e != nil {
		return nil, e
	}
	b.adminSettings.Store(&state)
	return &AdminProvider{b: b}, nil
}
func (p *AdminProvider) Overview(ctx context.Context, q adminapi.Query) (any, error) {
	return p.b.store.AdminOverview(ctx, q)
}
func (p *AdminProvider) Analytics(ctx context.Context, q adminapi.Query) (any, error) {
	return p.b.store.AdminAnalytics(ctx, q)
}
func (p *AdminProvider) Users(ctx context.Context, q adminapi.UsersQuery) (any, error) {
	return p.b.store.AdminUsers(ctx, q)
}

type adminBotView struct {
	GeneratedAt            time.Time                  `json:"generated_at"`
	StartedAt              time.Time                  `json:"started_at"`
	Revision               string                     `json:"revision"`
	Ready                  bool                       `json:"ready"`
	Queue                  operations.Queue           `json:"queue"`
	Runtime                operations.RuntimeCounters `json:"runtime_since_start"`
	Latency                []storage.LatencyRow       `json:"successful_latency_24h"`
	Errors                 []storage.ErrorStat        `json:"errors_24h"`
	VideoCacheRows         int64                      `json:"video_cache_rows"`
	PhotoCacheRows         int64                      `json:"photo_cache_rows"`
	InstagramPostCacheRows int64                      `json:"instagram_post_cache_rows"`
	Settings               adminapi.Settings          `json:"effective_settings"`
}

func (p *AdminProvider) Bot(ctx context.Context) (any, error) {
	s, e := p.b.operationsSnapshot(ctx, false)
	if e != nil {
		return nil, e
	}
	if e = p.b.store.Ready(ctx); e != nil {
		return nil, e
	}
	// Explicit projection: no resource/host snapshot or DB physical size.
	return adminBotView{GeneratedAt: s.GeneratedAt, StartedAt: s.StartedAt, Revision: s.Revision, Ready: true, Queue: s.Queue, Runtime: s.Runtime, Latency: s.History.Latency, Errors: s.History.Errors, VideoCacheRows: s.History.VideoCacheRows, PhotoCacheRows: s.History.PhotoCacheRows, InstagramPostCacheRows: s.History.InstagramPostCacheRows, Settings: p.b.currentAdminSettings()}, nil
}

type adminSettingsView struct {
	Desired              adminapi.Settings `json:"desired"`
	Effective            adminapi.Settings `json:"effective"`
	Ceilings             adminapi.Settings `json:"deployment_ceilings"`
	SmartQueueLocked     bool              `json:"smart_queue_locked"`
	InstagramPostsLocked bool              `json:"instagram_posts_locked"`
}

func (p *AdminProvider) Settings(ctx context.Context) (any, error) {
	desired := p.b.adminSettings.Load()
	if desired == nil {
		return nil, errors.New("admin state unavailable")
	}
	return adminSettingsView{*desired, p.b.currentAdminSettings(), p.b.adminDefaults(), true, true}, nil
}
func (p *AdminProvider) Audit(ctx context.Context, cursor int64, limit int) (any, error) {
	return p.b.store.AdminAudit(ctx, cursor, limit)
}
func (p *AdminProvider) UpdateSettings(ctx context.Context, actor int64, patch adminapi.SettingsPatch) (any, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	state, e := p.b.store.SaveAdminSettings(ctx, actor, patch, p.b.adminDefaults())
	if e != nil {
		return nil, e
	}
	p.b.adminSettings.Store(&state)
	return p.Settings(ctx)
}
func (p *AdminProvider) Deployments(ctx context.Context, cursor int64, limit int) (any, error) {
	return p.b.store.AdminRuntimeHistory(ctx, cursor, limit)
}
func (p *AdminProvider) Cache(ctx context.Context, cursor int64, limit int, platform string) (any, error) {
	return p.b.store.AdminCache(ctx, cursor, limit, platform)
}
func (p *AdminProvider) InvalidateCache(ctx context.Context, actor, id int64) (any, error) {
	q := p.b.smart()
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.requests != 0 || q.running != 0 || len(q.pending) != 0 {
		return nil, adminapi.ErrCacheBusy
	}
	// Only cached metadata is deleted; already delivered Telegram media is unaffected.
	removed, e := p.b.store.InvalidateAdminCache(ctx, actor, id)
	if e != nil {
		return nil, e
	}
	return map[string]any{"removed": removed, "id": id}, nil
}

var _ adminapi.Provider = (*AdminProvider)(nil)
