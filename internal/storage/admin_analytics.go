package storage

import (
	"context"
	"strings"
	"time"

	"gorm.io/gorm"
	"xa4yy_vidsave/internal/adminapi"
)

type AdminCounts struct {
	Requests int64 `json:"requests"`
	Success  int64 `json:"success"`
	Failed   int64 `json:"failed"`
}
type AdminPoint struct {
	Start time.Time `json:"start"`
	AdminCounts
}
type AdminBreakdown struct {
	Key string `json:"key"`
	AdminCounts
}
type AdminLatency struct {
	Samples int64  `json:"samples"`
	P50MS   *int64 `json:"p50_ms"`
	P95MS   *int64 `json:"p95_ms"`
}
type AdminAnalytics struct {
	Period        string           `json:"period"`
	GeneratedAt   time.Time        `json:"generated_at"`
	Start         time.Time        `json:"start"`
	TrackingSince *time.Time       `json:"tracking_since"`
	Counts        AdminCounts      `json:"counts"`
	Previous      *AdminCounts     `json:"previous,omitempty"`
	SuccessRate   *float64         `json:"success_rate"`
	Timeline      []AdminPoint     `json:"timeline"`
	Platforms     []AdminBreakdown `json:"platforms"`
	Delivery      []AdminBreakdown `json:"delivery"`
	Errors        []ErrorStat      `json:"errors"`
	Latency       AdminLatency     `json:"latency"`
}

const countsSQL = "count(*) AS requests,count(*) FILTER(WHERE status='success') AS success,count(*) FILTER(WHERE status<>'success') AS failed"

func rangeStart(period string, now time.Time) (time.Time, int) {
	switch period {
	case "24h":
		return now.Add(-24 * time.Hour), 24
	case "7d":
		return now.Add(-7 * 24 * time.Hour), 7
	case "30d":
		return now.Add(-30 * 24 * time.Hour), 30
	}
	return time.Time{}, 30
}
func (s *Storage) AdminAnalytics(ctx context.Context, q adminapi.Query) (AdminAnalytics, error) {
	now := time.Now().UTC()
	start, n := rangeStart(q.Period, now)
	out := AdminAnalytics{Period: q.Period, GeneratedAt: now, Platforms: []AdminBreakdown{}, Delivery: []AdminBreakdown{}, Errors: []ErrorStat{}}
	var first struct{ Since *time.Time }
	d := s.db.WithContext(ctx)
	if e := d.Raw("SELECT min(created_at) AS since FROM media_requests").Scan(&first).Error; e != nil {
		return out, e
	}
	out.TrackingSince = first.Since
	if start.IsZero() {
		start = now.Add(-time.Hour)
		if first.Since != nil && first.Since.Before(now) {
			start = *first.Since
		}
	}
	out.Start = start
	base := func(lo, hi time.Time) *gorm.DB {
		b := s.db.WithContext(ctx).Table("media_requests").Where("created_at >= ? AND created_at < ?", lo, hi)
		if q.Platform != "" {
			b = b.Where("platform = ?", q.Platform)
		}
		if q.Chat != "" {
			b = b.Where("chat_kind = ?", q.Chat)
		}
		return b
	}
	if e := base(start, now).Select(countsSQL).Scan(&out.Counts).Error; e != nil {
		return out, e
	}
	if out.Counts.Requests > 0 {
		v := 100 * float64(out.Counts.Success) / float64(out.Counts.Requests)
		out.SuccessRate = &v
	}
	if q.Period != "all" && first.Since != nil && !first.Since.After(start.Add(-now.Sub(start))) {
		var prev AdminCounts
		if e := base(start.Add(-now.Sub(start)), start).Select(countsSQL).Scan(&prev).Error; e != nil {
			return out, e
		}
		out.Previous = &prev
	}
	if e := base(start, now).Select("platform AS key," + countsSQL).Group("platform").Order("requests DESC, key").Scan(&out.Platforms).Error; e != nil {
		return out, e
	}
	if e := base(start, now).Where("status='success'").Select("CASE WHEN cache_kind='shared' THEN 'shared' WHEN cache_kind='sha256' THEN 'hash' WHEN cache_kind IN ('source','photo','instagram_post') THEN 'source' ELSE 'fresh' END AS key," + countsSQL).Group("key").Order("key").Scan(&out.Delivery).Error; e != nil {
		return out, e
	}
	if e := base(start, now).Where("status<>'success'").Select("status,count(*) AS count").Group("status").Order("count DESC,status").Scan(&out.Errors).Error; e != nil {
		return out, e
	}
	if e := base(start, now).Where("status='success'").Select("count(*) AS samples,percentile_disc(0.5) WITHIN GROUP (ORDER BY duration_ms) AS p50_ms,percentile_disc(0.95) WITHIN GROUP (ORDER BY duration_ms) AS p95_ms").Scan(&out.Latency).Error; e != nil {
		return out, e
	}
	n = max(1, min(n, int(now.Sub(start)/time.Second)))
	step := max(time.Second, now.Sub(start)/time.Duration(n))
	out.Timeline = make([]AdminPoint, n)
	for i := range out.Timeline {
		out.Timeline[i].Start = start.Add(time.Duration(i) * step)
	}
	var buckets []struct {
		Idx int
		AdminCounts
	}
	if e := base(start, now).Select("LEAST(?,GREATEST(0,FLOOR(EXTRACT(EPOCH FROM (created_at - ?::timestamptz)) / ?)::int)) AS idx,"+countsSQL, n-1, start, step.Seconds()).Group("idx").Order("idx").Scan(&buckets).Error; e != nil {
		return out, e
	}
	for _, b := range buckets {
		if b.Idx >= 0 && b.Idx < n {
			out.Timeline[b.Idx].AdminCounts = b.AdminCounts
		}
	}
	return out, nil
}

type AdminOverview struct {
	Analytics             AdminAnalytics `json:"analytics"`
	Users                 int64          `json:"users_since_tracking"`
	Active                int64          `json:"active_users"`
	New                   int64          `json:"new_users"`
	DAU                   int64          `json:"dau"`
	WAU                   int64          `json:"wau"`
	MAU                   int64          `json:"mau"`
	HistoricalCachedLinks int64          `json:"historical_cached_links"`
}

func (s *Storage) AdminOverview(ctx context.Context, q adminapi.Query) (AdminOverview, error) {
	a, e := s.AdminAnalytics(ctx, q)
	if e != nil {
		return AdminOverview{}, e
	}
	// User metrics describe bot-wide interactions, not the filtered request slice.
	now := a.GeneratedAt
	start, _ := rangeStart(q.Period, now)
	var out AdminOverview
	out.Analytics = a
	var counts struct{ Users, Active, New, DAU, WAU, MAU int64 }
	if e = s.db.WithContext(ctx).Raw("SELECT count(*) AS users,count(*) FILTER(WHERE last_seen_at >= ?) AS active,count(*) FILTER(WHERE first_seen_at >= ?) AS new,count(*) FILTER(WHERE last_seen_at >= ?) AS dau,count(*) FILTER(WHERE last_seen_at >= ?) AS wau,count(*) FILTER(WHERE last_seen_at >= ?) AS mau FROM bot_users", start, start, now.Add(-24*time.Hour), now.Add(-7*24*time.Hour), now.Add(-30*24*time.Hour)).Scan(&counts).Error; e != nil {
		return out, e
	}
	out.Users, out.Active, out.New, out.DAU, out.WAU, out.MAU = counts.Users, counts.Active, counts.New, counts.DAU, counts.WAU, counts.MAU
	if e = s.db.WithContext(ctx).Model(&MediaCache{}).Count(&out.HistoricalCachedLinks).Error; e != nil {
		return out, e
	}
	return out, nil
}

type AdminUser struct {
	ID                int64      `json:"id"`
	TelegramUserID    int64      `json:"telegram_user_id"`
	Username          string     `json:"username"`
	FirstName         string     `json:"first_name"`
	LastName          string     `json:"last_name"`
	TelegramLanguage  string     `json:"telegram_language"`
	InterfaceLanguage string     `json:"interface_language"`
	ProfileUpdatedAt  *time.Time `json:"profile_updated_at"`
	FirstSeenAt       time.Time  `json:"first_seen_at"`
	LastSeenAt        time.Time  `json:"last_seen_at"`
	Requests          int64      `json:"requests"`
	Success           int64      `json:"success"`
}

func (s *Storage) AdminUsers(ctx context.Context, q adminapi.UsersQuery) (any, error) {
	if q.Limit < 1 || q.Limit > 50 || q.After < 0 {
		return nil, adminapi.ErrInvalid
	}
	d := s.db.WithContext(ctx).Table("admin_user_refs AS r").Joins("JOIN bot_users AS u ON u.telegram_user_id=r.telegram_user_id")
	if q.After > 0 {
		d = d.Where("r.id < ?", q.After)
	}
	if q.Search != "" {
		term := "%" + strings.NewReplacer("!", "!!", "%", "!%", "_", "!_").Replace(q.Search) + "%"
		d = d.Where("(CAST(r.id AS text) LIKE ? ESCAPE '!' OR CAST(u.telegram_user_id AS text) LIKE ? ESCAPE '!' OR u.username ILIKE ? ESCAPE '!' OR concat_ws(' ',u.first_name,u.last_name) ILIKE ? ESCAPE '!')", term, term, term, term)
	}
	if q.NewOnly && q.Period != "all" {
		start, _ := rangeStart(q.Period, time.Now().UTC())
		d = d.Where("u.first_seen_at >= ?", start)
	}
	var rows []AdminUser
	// Owner-only identity projection; page before request aggregation.
	sub := d.Select("r.id,r.telegram_user_id,u.first_seen_at,u.last_seen_at,u.username,u.first_name,u.last_name,u.telegram_language,u.interface_language,u.profile_updated_at").Order("r.id DESC").Limit(q.Limit + 1)
	e := s.db.WithContext(ctx).Table("(?) AS p", sub).Select("p.id,p.telegram_user_id,p.first_seen_at,p.last_seen_at,p.username,p.first_name,p.last_name,p.telegram_language,p.interface_language,p.profile_updated_at,counts.requests,counts.success").Joins("CROSS JOIN LATERAL (SELECT count(*) AS requests,count(*) FILTER(WHERE status='success') AS success FROM media_requests WHERE telegram_user_id=p.telegram_user_id) AS counts").Order("p.id DESC").Scan(&rows).Error
	if e != nil {
		return nil, e
	}
	var next *int64
	if len(rows) > q.Limit {
		rows = rows[:q.Limit]
		v := rows[len(rows)-1].ID
		next = &v
	}
	if rows == nil {
		rows = []AdminUser{}
	}
	return struct {
		Items       []AdminUser `json:"items"`
		Next        *int64      `json:"next_cursor"`
		CountsScope string      `json:"counts_scope"`
	}{rows, next, "since_tracking"}, nil
}
