package storage

import (
	"context"
	"strings"
	"time"
	"unicode"
)

type UserProfile struct {
	Username         string
	FirstName        string
	LastName         string
	TelegramLanguage string
}

func profileField(value string, limit int) string {
	value = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, value)
	chars := []rune(strings.TrimSpace(value))
	if len(chars) > limit {
		chars = chars[:limit]
	}
	return string(chars)
}

func (p UserProfile) normalized() UserProfile {
	return UserProfile{Username: profileField(p.Username, 128), FirstName: profileField(p.FirstName, 256), LastName: profileField(p.LastName, 256), TelegramLanguage: profileField(p.TelegramLanguage, 35)}
}

func (s *Storage) TouchUserProfile(ctx context.Context, id int64, p UserProfile) error {
	p = p.normalized()
	return s.touchUser(ctx, id, &p)
}

// Only already tracked users; a failed/unknown profile is not retried on every boot.
func (s *Storage) PendingUserProfiles(ctx context.Context, limit int) ([]int64, error) {
	if limit < 1 || limit > 100 {
		return nil, nil
	}
	var ids []int64
	e := s.db.WithContext(ctx).Model(&BotUser{}).Where("telegram_user_id > 0 AND profile_updated_at IS NULL AND profile_backfill_attempted_at IS NULL").Order("telegram_user_id").Limit(limit).Pluck("telegram_user_id", &ids).Error
	return ids, e
}

// Backfill never changes first/last seen, language preference, or a live profile.
// A nil profile marks a terminal unavailable chat, not a successful lookup.
func (s *Storage) CompleteUserBackfill(ctx context.Context, id int64, p *UserProfile) error {
	if id <= 0 {
		return nil
	}
	now := time.Now().UTC()
	values := map[string]any{"profile_backfill_attempted_at": now}
	if p != nil {
		clean := p.normalized()
		values["username"] = clean.Username
		values["first_name"] = clean.FirstName
		values["last_name"] = clean.LastName
		values["profile_updated_at"] = now
	}
	return s.db.WithContext(ctx).Model(&BotUser{}).Where("telegram_user_id = ? AND profile_updated_at IS NULL AND profile_backfill_attempted_at IS NULL", id).Updates(values).Error
}
