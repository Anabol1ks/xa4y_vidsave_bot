package adminapi

// Settings are immutable values published atomically by the bot. Smart queue
// and worker ceilings are not mutable. Feature switches are bounded by env.
type Settings struct {
	Version     int64 `json:"version"`
	Maintenance bool  `json:"maintenance"`
	TikTok      bool  `json:"tiktok"`
	Instagram   bool  `json:"instagram"`
	YouTube     bool  `json:"youtube"`
	Photos      bool  `json:"photos"`
	Fallback    bool  `json:"fallback"`
	Compression bool  `json:"compression"`
	Batch       bool  `json:"batch"`
	BatchLimit  int   `json:"batch_limit"`
	UserLimit   int   `json:"user_limit"`
}

func (s Settings) Valid() bool {
	return s.Version >= 1 && s.BatchLimit >= 1 && s.BatchLimit <= 3 && s.UserLimit >= 1 && s.UserLimit <= 10
}
func (s Settings) Apply(p SettingsPatch) Settings {
	if p.Maintenance != nil {
		s.Maintenance = *p.Maintenance
	}
	if p.TikTok != nil {
		s.TikTok = *p.TikTok
	}
	if p.Instagram != nil {
		s.Instagram = *p.Instagram
	}
	if p.YouTube != nil {
		s.YouTube = *p.YouTube
	}
	if p.Photos != nil {
		s.Photos = *p.Photos
	}
	if p.Fallback != nil {
		s.Fallback = *p.Fallback
	}
	if p.Compression != nil {
		s.Compression = *p.Compression
	}
	if p.Batch != nil {
		s.Batch = *p.Batch
	}
	if p.BatchLimit != nil {
		s.BatchLimit = *p.BatchLimit
	}
	if p.UserLimit != nil {
		s.UserLimit = *p.UserLimit
	}
	return s
}
func (s Settings) Allows(platform string) bool {
	if s.Maintenance {
		return false
	}
	switch platform {
	case "tiktok":
		return s.TikTok
	case "instagram":
		return s.Instagram
	case "youtube":
		return s.YouTube
	}
	return false
}
