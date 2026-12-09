package storage

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"xa4yy_vidsave/internal/adminapi"
)

type AdminConfigRow struct {
	ID                int `gorm:"primaryKey;autoIncrement:false"`
	adminapi.Settings `gorm:"embedded"`
}
type AdminAuditRow struct {
	ID         int64     `gorm:"primaryKey;autoIncrement"`
	ActorID    int64     `gorm:"not null"`
	Action     string    `gorm:"size:40;not null;default:settings_changed"`
	BeforeJSON string    `gorm:"type:text;not null"`
	AfterJSON  string    `gorm:"type:text;not null"`
	CreatedAt  time.Time `gorm:"not null"`
}
type AdminUserRef struct {
	ID             int64 `gorm:"primaryKey;autoIncrement"`
	TelegramUserID int64 `gorm:"uniqueIndex;not null"`
}
type AdminAuditEntry struct {
	ID        int64           `json:"id"`
	Action    string          `json:"action"`
	Before    json.RawMessage `json:"before"`
	After     json.RawMessage `json:"after"`
	CreatedAt time.Time       `json:"created_at"`
}

// Only opt-in startup calls this migration. The old bot schema remains unchanged
// with ADMIN_API_ENABLED off. Public IDs are unrelated to Telegram IDs.
func (s *Storage) InitAdmin(ctx context.Context, defaults adminapi.Settings) (adminapi.Settings, error) {
	if !defaults.Valid() {
		return defaults, adminapi.ErrInvalid
	}
	d := s.db.WithContext(ctx)
	if err := d.AutoMigrate(&AdminConfigRow{}, &AdminAuditRow{}, &AdminUserRef{}, &AdminRuntimeStart{}); err != nil {
		return defaults, err
	}
	if err := d.Clauses(clause.OnConflict{DoNothing: true}).Create(&AdminConfigRow{ID: 1, Settings: defaults}).Error; err != nil {
		return defaults, err
	}
	var row AdminConfigRow
	if err := d.First(&row, 1).Error; err != nil {
		return defaults, err
	}
	if !row.Settings.Valid() {
		return defaults, adminapi.ErrInvalid
	}
	if err := d.Exec("INSERT INTO admin_user_refs (telegram_user_id) SELECT telegram_user_id FROM bot_users ON CONFLICT (telegram_user_id) DO NOTHING").Error; err != nil {
		return defaults, err
	}
	s.adminTracking.Store(true)
	return row.Settings, nil
}

func (s *Storage) SaveAdminSettings(ctx context.Context, actor int64, p adminapi.SettingsPatch, ceiling adminapi.Settings) (adminapi.Settings, error) {
	var result adminapi.Settings
	if actor <= 0 || p.Validate() != nil {
		return result, adminapi.ErrInvalid
	}
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var row AdminConfigRow
		if e := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&row, 1).Error; e != nil {
			return e
		}
		if row.Version != p.ExpectedVersion {
			return adminapi.ErrConflict
		}
		next := row.Settings.Apply(p)
		// Never enable a feature disabled by the deployment ceiling; Stage 11 has no field.
		if !next.Valid() || p.Photos != nil && *p.Photos && !ceiling.Photos || p.Fallback != nil && *p.Fallback && !ceiling.Fallback || p.Batch != nil && *p.Batch && !ceiling.Batch || p.Compression != nil && *p.Compression && !ceiling.Compression {
			return adminapi.ErrInvalid
		}
		if next == row.Settings {
			result = next
			return nil
		}
		next.Version++
		if !next.Valid() {
			return adminapi.ErrInvalid
		}
		before, e := json.Marshal(row.Settings)
		if e != nil {
			return e
		}
		after, e := json.Marshal(next)
		if e != nil {
			return e
		}
		row.Settings = next
		if e = tx.Save(&row).Error; e != nil {
			return e
		}
		if e = tx.Create(&AdminAuditRow{ActorID: actor, Action: "settings_changed", BeforeJSON: string(before), AfterJSON: string(after), CreatedAt: time.Now().UTC()}).Error; e != nil {
			return e
		}
		result = next
		return nil
	})
	return result, err
}

func (s *Storage) AdminAudit(ctx context.Context, cursor int64, limit int) (any, error) {
	if limit < 1 || limit > 50 || cursor < 0 {
		return nil, adminapi.ErrInvalid
	}
	var rows []AdminAuditRow
	d := s.db.WithContext(ctx).Order("id DESC").Limit(limit + 1)
	if cursor > 0 {
		d = d.Where("id < ?", cursor)
	}
	if e := d.Find(&rows).Error; e != nil {
		return nil, e
	}
	entries := make([]AdminAuditEntry, 0, min(limit, len(rows)))
	var next *int64
	if len(rows) > limit {
		rows = rows[:limit]
		v := rows[len(rows)-1].ID
		next = &v
	}
	for _, r := range rows {
		entry := AdminAuditEntry{ID: r.ID, Action: r.Action, CreatedAt: r.CreatedAt}
		if !json.Valid([]byte(r.BeforeJSON)) || !json.Valid([]byte(r.AfterJSON)) {
			return nil, fmt.Errorf("invalid audit record")
		}
		entry.Before = json.RawMessage(r.BeforeJSON)
		entry.After = json.RawMessage(r.AfterJSON)
		entries = append(entries, entry)
	}
	return struct {
		Items []AdminAuditEntry `json:"items"`
		Next  *int64            `json:"next_cursor"`
	}{entries, next}, nil
}
