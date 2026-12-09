package storage

import (
	"context"
	"encoding/json"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"xa4yy_vidsave/internal/adminapi"
)

type AdminCacheEntry struct {
	ID         int64     `json:"id"`
	Platform   string    `json:"platform"`
	HitCount   int64     `json:"hit_count"`
	CreatedAt  time.Time `json:"created_at"`
	LastUsedAt time.Time `json:"last_used_at"`
}

// Only video cache has a numeric surrogate ID. Never return source keys or Telegram file IDs.
func (s *Storage) AdminCache(ctx context.Context, cursor int64, limit int, platform string) (any, error) {
	if cursor < 0 || limit < 1 || limit > 50 {
		return nil, adminapi.ErrInvalid
	}
	d := s.db.WithContext(ctx).Model(&MediaCache{}).Select("id,split_part(source_key, ':', 1) AS platform,hit_count,created_at,last_used_at").Order("id DESC").Limit(limit + 1)
	if cursor > 0 {
		d = d.Where("id < ?", cursor)
	}
	if platform != "" {
		d = d.Where("split_part(source_key, ':', 1) = ?", platform)
	}
	var rows []AdminCacheEntry
	if e := d.Scan(&rows).Error; e != nil {
		return nil, e
	}
	var next *int64
	if len(rows) > limit {
		rows = rows[:limit]
		v := rows[len(rows)-1].ID
		next = &v
	}
	if rows == nil {
		rows = []AdminCacheEntry{}
	}
	return struct {
		Items []AdminCacheEntry `json:"items"`
		Next  *int64            `json:"next_cursor"`
		Kind  string            `json:"kind"`
	}{rows, next, "video"}, nil
}

// Caller holds the smart queue admission mutex and verified queue is idle.
// Hard delete the single metadata row: soft deletion leaves the unique source
// key occupied and prevents the existing Save/Upsert path from rebuilding it.
func (s *Storage) InvalidateAdminCache(ctx context.Context, actor, id int64) (bool, error) {
	if actor <= 0 || id <= 0 {
		return false, adminapi.ErrInvalid
	}
	removed := false
	e := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var row MediaCache
		e := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Select("id").First(&row, "id = ?", id).Error
		if e == gorm.ErrRecordNotFound {
			return nil
		}
		if e != nil {
			return e
		}
		if e = tx.Unscoped().Delete(&MediaCache{}, "id = ?", id).Error; e != nil {
			return e
		}
		before, _ := json.Marshal(map[string]int64{"cache_id": id})
		if e = tx.Create(&AdminAuditRow{ActorID: actor, Action: "video_cache_invalidated", BeforeJSON: string(before), AfterJSON: "{}", CreatedAt: time.Now().UTC()}).Error; e != nil {
			return e
		}
		removed = true
		return nil
	})
	return removed, e
}

type AdminRuntimeStart struct {
	ID        int64     `gorm:"primaryKey;autoIncrement" json:"id"`
	Revision  string    `gorm:"size:64;not null" json:"revision"`
	StartedAt time.Time `gorm:"not null" json:"started_at"`
}

func (s *Storage) RecordAdminRuntimeStart(ctx context.Context, revision string, started time.Time) error {
	if len(revision) > 64 {
		return adminapi.ErrInvalid
	}
	return s.db.WithContext(ctx).Create(&AdminRuntimeStart{Revision: revision, StartedAt: started.UTC()}).Error
}
func (s *Storage) AdminRuntimeHistory(ctx context.Context, cursor int64, limit int) (any, error) {
	if cursor < 0 || limit < 1 || limit > 50 {
		return nil, adminapi.ErrInvalid
	}
	d := s.db.WithContext(ctx).Order("id DESC").Limit(limit + 1)
	if cursor > 0 {
		d = d.Where("id < ?", cursor)
	}
	var rows []AdminRuntimeStart
	if e := d.Find(&rows).Error; e != nil {
		return nil, e
	}
	var next *int64
	if len(rows) > limit {
		rows = rows[:limit]
		v := rows[len(rows)-1].ID
		next = &v
	}
	if rows == nil {
		rows = []AdminRuntimeStart{}
	}
	return struct {
		Items []AdminRuntimeStart `json:"items"`
		Next  *int64              `json:"next_cursor"`
		Kind  string              `json:"kind"`
	}{rows, next, "runtime_start"}, nil
}
