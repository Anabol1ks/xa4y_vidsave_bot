package storage

import (
	"encoding/json"
	"errors"
	"strings"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type InstagramFile struct {
	Kind   string `json:"kind"`
	FileID string `json:"file_id"`
}
type InstagramPostCache struct {
	SourceKey  string `gorm:"primaryKey;size:100"`
	ItemsJSON  string `gorm:"type:text;not null"`
	CreatedAt  time.Time
	LastUsedAt time.Time
	HitCount   int64 `gorm:"not null;default:0"`
}

func validateInstagramFiles(items []InstagramFile) error {
	if len(items) < 1 || len(items) > 20 {
		return errors.New("invalid Instagram album count")
	}
	for _, item := range items {
		if (item.Kind != "photo" && item.Kind != "video") || item.FileID == "" || len(item.FileID) > 1024 {
			return errors.New("invalid Instagram media reference")
		}
	}
	return nil
}
func (s *Storage) LookupInstagramPost(key string) ([]InstagramFile, error) {
	var row InstagramPostCache
	e := s.db.Where("source_key = ?", key).First(&row).Error
	if errors.Is(e, gorm.ErrRecordNotFound) {
		return nil, ErrNotFound
	}
	if e != nil {
		return nil, e
	}
	var items []InstagramFile
	if e = json.Unmarshal([]byte(row.ItemsJSON), &items); e != nil {
		return nil, e
	}
	if e = validateInstagramFiles(items); e != nil {
		return nil, e
	}
	_ = s.db.Model(&InstagramPostCache{}).Where("source_key = ?", key).Updates(map[string]interface{}{"last_used_at": time.Now().UTC(), "hit_count": gorm.Expr("hit_count + 1")}).Error
	return items, nil
}
func (s *Storage) SaveInstagramPost(key string, items []InstagramFile) error {
	if !strings.HasPrefix(key, "instagram-post:") || len(key) > 100 {
		return errors.New("invalid Instagram post key")
	}
	if e := validateInstagramFiles(items); e != nil {
		return e
	}
	raw, e := json.Marshal(items)
	if e != nil {
		return e
	}
	now := time.Now().UTC()
	return s.db.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "source_key"}}, DoUpdates: clause.Assignments(map[string]interface{}{"items_json": string(raw), "last_used_at": now})}).Create(&InstagramPostCache{SourceKey: key, ItemsJSON: string(raw), CreatedAt: now, LastUsedAt: now}).Error
}
