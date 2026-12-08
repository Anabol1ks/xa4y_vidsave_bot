package bot

import (
	"testing"
	"xa4yy_vidsave/internal/config"
	"xa4yy_vidsave/internal/link"
)

func TestAuthPilotScope(t *testing.T) {
	b := &Bot{cfg: &config.Config{SmartQueueEnabled: true, AuthPilotEnabled: true, AuthPilotInstagram: true, AuthPilotTikTok: true, AdminTelegramIDs: map[int64]struct{}{42: {}}, AuthPilotSources: map[string]struct{}{"instagram-p:ABC": {}, "instagram-reel:DEF": {}, "tiktok-video:123": {}}}}
	for _, tc := range []struct {
		url, kind  string
		user, chat int64
		yes        bool
	}{
		{"https://www.instagram.com/p/ABC/?img_index=2", "private", 42, 42, true},
		{"https://www.instagram.com/reel/DEF/", "private", 42, 42, true},
		{"https://www.tiktok.com/@test/video/123", "private", 42, 42, true},
		{"https://www.instagram.com/p/ABC/", "group", 42, -100, false},
		{"https://www.instagram.com/p/ABC/", "private", 7, 7, false},
		{"https://www.instagram.com/p/ABC/", "private", 42, 7, false},
		{"https://www.instagram.com/p/OTHER/", "private", 42, 42, false},
		{"https://www.instagram.com/reel/ABC/", "private", 42, 42, false},
		{"https://foo.instagram.com/p/ABC/", "private", 42, 42, false},
		{"https://vt.tiktok.com/123/", "private", 42, 42, false},
		{"https://www.tiktok.com/@test/photo/123", "private", 42, 42, false},
		{"https://www.youtube.com/shorts/jNQXAC9IVRw", "private", 42, 42, false},
	} {
		p, e := link.Parse(tc.url, nil)
		if e != nil {
			t.Fatal(e)
		}
		_, raw, session, ok := b.approvedPilotSource(tc.user, tc.chat, tc.kind, p)
		if ok != tc.yes {
			t.Fatal(tc, ok)
		}
		if ok && (raw == "" || session == "") {
			t.Fatal("missing canonical source")
		}
	}
	p, _ := link.Parse("https://www.instagram.com/p/ABC/", nil)
	b.cfg.AuthPilotInstagram = false
	if _, _, _, ok := b.approvedPilotSource(42, 42, "private", p); ok {
		t.Fatal("disabled platform accepted")
	}
	b.cfg.AuthPilotInstagram = true
	b.cfg.SmartQueueEnabled = false
	if _, _, _, ok := b.approvedPilotSource(42, 42, "private", p); ok {
		t.Fatal("disabled queue accepted")
	}
}
