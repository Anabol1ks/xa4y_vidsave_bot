package bot

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
	"go.uber.org/zap"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"xa4yy_vidsave/internal/config"
	"xa4yy_vidsave/internal/link"
	"xa4yy_vidsave/internal/storage"
)

type stage8Delivery struct {
	chat   int64
	reply  int
	cached bool
}
type stage8Telegram struct {
	mu                sync.Mutex
	media             []stage8Delivery
	statuses, deletes int
}

func (m *stage8Telegram) Send(item tgbotapi.Chattable) (tgbotapi.Message, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	switch v := item.(type) {
	case tgbotapi.VideoConfig:
		_, cached := v.File.(tgbotapi.FileID)
		m.media = append(m.media, stage8Delivery{v.ChatID, v.ReplyToMessageID, cached})
		return tgbotapi.Message{MessageID: 100, Video: &tgbotapi.Video{FileID: "video-cached", FileUniqueID: "video-unique"}}, nil
	default:
		m.statuses++
		return tgbotapi.Message{MessageID: m.statuses}, nil
	}
}
func (m *stage8Telegram) Request(tgbotapi.Chattable) (*tgbotapi.APIResponse, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.deletes++
	return &tgbotapi.APIResponse{Ok: true}, nil
}
func (m *stage8Telegram) SendMediaGroup(g tgbotapi.MediaGroupConfig) ([]tgbotapi.Message, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	_, cached := g.Media[0].(tgbotapi.InputMediaPhoto).Media.(tgbotapi.FileID)
	m.media = append(m.media, stage8Delivery{g.ChatID, g.ReplyToMessageID, cached})
	messages := make([]tgbotapi.Message, len(g.Media))
	for i := range messages {
		messages[i].Photo = []tgbotapi.PhotoSize{{FileID: fmt.Sprintf("photo-%d", i)}}
	}
	return messages, nil
}

func stage8Storage(t *testing.T) *storage.Storage {
	t.Helper()
	dsn := os.Getenv("VIDSAVE_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("requires disposable PostgreSQL test database")
	}
	u, e := url.Parse(dsn)
	if e != nil || !strings.Contains(u.Path, "test") {
		t.Fatal("not a test database")
	}
	root, e := gorm.Open(postgres.Open(dsn), &gorm.Config{})
	if e != nil {
		t.Fatal(e)
	}
	db, e := root.DB()
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { _ = db.Close() })
	schema := fmt.Sprintf("vidsave_stage8_%d", time.Now().UnixNano())
	if e = root.Exec("CREATE SCHEMA " + schema).Error; e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { _ = root.Exec("DROP SCHEMA " + schema + " CASCADE").Error })
	query := u.Query()
	query.Set("search_path", schema)
	u.RawQuery = query.Encode()
	st, e := storage.New(u.String(), zap.NewNop())
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { _ = st.Close() })
	return st
}

func eventuallyStage8(t *testing.T, f func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if f() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("condition not reached")
}

func TestSmartQueueFanoutPostgres(t *testing.T) {
	for _, photo := range []bool{false, true} {
		name := "video"
		if photo {
			name = "photo"
		}
		t.Run(name, func(t *testing.T) {
			store := stage8Storage(t)
			dir := t.TempDir()
			marker := filepath.Join(dir, "calls")
			release := filepath.Join(dir, "release")
			var script string
			executable := "yt-dlp"
			if photo {
				executable = "gallery-dl"
				script = `#!/bin/sh
out=""
while [ "$#" -gt 0 ]; do
 if [ "$1" = "--directory" ]; then shift; out="$1"; fi
 shift
done
printf 'called\n' >> "` + marker + `"
while [ ! -f "` + release + `" ]; do sleep 0.02; done
printf 'photo-one' > "$out/01.jpg"
printf 'photo-two' > "$out/02.jpg"
`
			} else {
				script = `#!/bin/sh
out=""
while [ "$#" -gt 0 ]; do
 if [ "$1" = "-o" ]; then shift; out="$1"; fi
 shift
done
printf 'called\n' >> "` + marker + `"
while [ ! -f "` + release + `" ]; do sleep 0.02; done
file=$(printf '%s' "$out" | sed 's/%(ext)s/mp4/g')
printf 'stage8-test-video' > "$file"
printf '%s\n' "$file"
`
			}
			if e := os.WriteFile(filepath.Join(dir, executable), []byte(script), 0700); e != nil {
				t.Fatal(e)
			}
			t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
			cfg := &config.Config{SmartQueueEnabled: true, TikTokPhotosEnabled: true, SmartQueueTimeout: 5 * time.Second, DownloadExecutionTimeout: 10 * time.Second, MaxDownloadBytes: 50 * 1024 * 1024, DownloadSourceCooldown: time.Second}
			mock := &stage8Telegram{}
			b := &Bot{cfg: cfg, store: store, log: zap.NewNop(), sender: &Sender{api: mock, log: zap.NewNop(), sleep: func(time.Duration) {}}, downloadGate: newDownloadGate(cfg)}
			path := "/video/"
			key := "tiktok:123"
			if photo {
				path = "/photo/"
				key = "tiktok-photo:123"
			}
			p := link.Parsed{Raw: "https://www.tiktok.com/@test" + path + "123", LinkType: link.TypeTikTok, VideoID: "123", IsPhoto: photo}
			ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
			defer cancel()
			var wg sync.WaitGroup
			defer wg.Wait()
			run := func(chat int64, reply int) {
				wg.Add(1)
				go func() {
					defer wg.Done()
					if photo {
						b.handleTikTokPhotos(ctx, 42, "group", chat, reply, p)
					} else {
						b.handleDownload(ctx, 42, "group", chat, reply, p)
					}
				}()
			}
			run(-100, 101)
			eventuallyStage8(t, func() bool { _, e := os.Stat(marker); return e == nil })
			run(-200, 202)
			eventuallyStage8(t, func() bool {
				q := b.smart()
				q.mu.Lock()
				defer q.mu.Unlock()
				j := q.flights[key]
				return j != nil && j.joined == 1
			})
			if e := os.WriteFile(release, []byte("go"), 0600); e != nil {
				t.Fatal(e)
			}
			wg.Wait()
			calls, e := os.ReadFile(marker)
			if e != nil || string(calls) != "called\n" {
				t.Fatalf("expected one extractor: %q %v", calls, e)
			}
			if len(mock.media) != 2 || mock.media[0] != (stage8Delivery{-100, 101, false}) || mock.media[1] != (stage8Delivery{-200, 202, true}) {
				t.Fatalf("bad fanout: %+v", mock.media)
			}
			if mock.statuses != 2 || mock.deletes != 2 {
				t.Fatalf("status cleanup: %d %d", mock.statuses, mock.deletes)
			}
			report, e := store.Analytics(ctx)
			if e != nil || report.Requests != 2 || report.Success != 2 || report.SharedCache != 1 {
				t.Fatalf("analytics: %+v %v", report, e)
			}
			// Third chat receives cache immediately, without a new status or extractor.
			run(-300, 303)
			wg.Wait()
			if len(mock.media) != 3 || mock.media[2] != (stage8Delivery{-300, 303, true}) || mock.statuses != 2 {
				t.Fatal("cache did not bypass queue")
			}
			q := b.smart()
			q.mu.Lock()
			defer q.mu.Unlock()
			if q.running != 0 || q.requests != 0 || len(q.flights) != 0 {
				t.Fatal("queue state leaked")
			}
		})
	}
}
