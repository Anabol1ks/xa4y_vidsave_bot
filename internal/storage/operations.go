package storage

import (
	"context"
	"time"
)

type LatencyRow struct {
	Platform string `json:"platform"`
	Delivery string `json:"delivery"`
	Samples  int64  `json:"samples"`
	P50MS    int64  `json:"p50_ms"`
	P95MS    int64  `json:"p95_ms"`
}
type OperationalHistory struct {
	WindowHours            int          `json:"window_hours"`
	Latency                []LatencyRow `json:"successful_latency"`
	Errors                 []ErrorStat  `json:"errors"`
	VideoCacheRows         int64        `json:"video_cache_rows"`
	PhotoCacheRows         int64        `json:"photo_cache_rows"`
	InstagramPostCacheRows int64        `json:"instagram_post_cache_rows"`
	CachePhysicalBytes     int64        `json:"cache_physical_bytes"`
	SuccessfulUsers        int64        `json:"users_with_success_since_tracking"`
}

func (s *Storage) OperationalHistory(ctx context.Context) (OperationalHistory, error) {
	h := OperationalHistory{WindowHours: 24, Latency: []LatencyRow{}, Errors: []ErrorStat{}}
	d := s.db.WithContext(ctx)
	cutoff := time.Now().UTC().Add(-24 * time.Hour)
	// Successful end-to-end handler duration, not just extraction. Cached
	// sends are separated from fresh and coalesced requests.
	if e := d.Raw(`
 SELECT platform, CASE WHEN cache_kind='shared' THEN 'shared'
 WHEN cache_kind IN ('source','photo','sha256','instagram_post') THEN 'cache' ELSE 'fresh' END AS delivery,
 count(*) AS samples,
 percentile_disc(0.5) WITHIN GROUP (ORDER BY duration_ms) AS p50_ms,
 percentile_disc(0.95) WITHIN GROUP (ORDER BY duration_ms) AS p95_ms
 FROM media_requests WHERE created_at>=? AND status='success'
 GROUP BY 1,2 ORDER BY 1,2`, cutoff).Scan(&h.Latency).Error; e != nil {
		return h, e
	}
	if e := d.Raw(`SELECT status,count(*) AS count FROM media_requests
 WHERE created_at>=? AND status<>'success' GROUP BY status ORDER BY count DESC,status`, cutoff).Scan(&h.Errors).Error; e != nil {
		return h, e
	}
	// Scan scalar aggregates into a separate SQL result; the API DTO also
	// contains slices that GORM would otherwise interpret as associations.
	var counts struct {
		VideoCacheRows         int64
		PhotoCacheRows         int64
		InstagramPostCacheRows int64
		CachePhysicalBytes     int64
		SuccessfulUsers        int64
	}
	if e := d.Raw(`SELECT
 (SELECT count(*) FROM media_cache WHERE deleted_at IS NULL) AS video_cache_rows,
 (SELECT count(*) FROM photo_album_caches) AS photo_cache_rows,
 (SELECT count(*) FROM instagram_post_caches) AS instagram_post_cache_rows,
 pg_total_relation_size('media_cache'::regclass)+pg_total_relation_size('photo_album_caches'::regclass)+pg_total_relation_size('instagram_post_caches'::regclass) AS cache_physical_bytes,
 (SELECT count(DISTINCT telegram_user_id) FROM media_requests WHERE status='success') AS successful_users`).Scan(&counts).Error; e != nil {
		return h, e
	}
	h.VideoCacheRows = counts.VideoCacheRows
	h.PhotoCacheRows = counts.PhotoCacheRows
	h.InstagramPostCacheRows = counts.InstagramPostCacheRows
	h.CachePhysicalBytes = counts.CachePhysicalBytes
	h.SuccessfulUsers = counts.SuccessfulUsers
	return h, nil
}
func (s *Storage) Ready(ctx context.Context) error {
	db, e := s.db.DB()
	if e != nil {
		return e
	}
	return db.PingContext(ctx)
}
