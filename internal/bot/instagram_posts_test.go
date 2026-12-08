package bot

import (
	"errors"
	"fmt"
	"sync"
	"testing"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
	"go.uber.org/zap"
	"xa4yy_vidsave/internal/config"
	"xa4yy_vidsave/internal/download"
)

type igDelivery struct {
	Chat    int64
	Reply   int
	Kinds   []string
	Cached  bool
	Caption string
}
type instagramTelegram struct {
	mu                sync.Mutex
	deliveries        []igDelivery
	statuses, deletes int
	failAt            int
}

func (m *instagramTelegram) sendMedia(chat int64, reply int, kinds []string, files []tgbotapi.RequestFileData, caption string) ([]tgbotapi.Message, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.failAt > 0 && len(m.deliveries)+1 == m.failAt {
		return nil, errors.New("simulated send failure")
	}
	d := igDelivery{Chat: chat, Reply: reply, Kinds: kinds, Cached: true, Caption: caption}
	msgs := make([]tgbotapi.Message, len(kinds))
	for i, k := range kinds {
		if files[i].NeedsUpload() {
			d.Cached = false
		}
		id := fmt.Sprintf("%s-%d-%d", k, len(m.deliveries), i)
		if k == "photo" {
			msgs[i].Photo = []tgbotapi.PhotoSize{{FileID: id}}
		} else {
			msgs[i].Video = &tgbotapi.Video{FileID: id}
		}
	}
	m.deliveries = append(m.deliveries, d)
	return msgs, nil
}
func (m *instagramTelegram) Send(item tgbotapi.Chattable) (tgbotapi.Message, error) {
	var msgs []tgbotapi.Message
	var e error
	switch x := item.(type) {
	case tgbotapi.PhotoConfig:
		msgs, e = m.sendMedia(x.ChatID, x.ReplyToMessageID, []string{"photo"}, []tgbotapi.RequestFileData{x.File}, x.Caption)
	case tgbotapi.VideoConfig:
		msgs, e = m.sendMedia(x.ChatID, x.ReplyToMessageID, []string{"video"}, []tgbotapi.RequestFileData{x.File}, x.Caption)
	default:
		m.mu.Lock()
		defer m.mu.Unlock()
		m.statuses++
		return tgbotapi.Message{MessageID: m.statuses}, nil
	}
	if e != nil {
		return tgbotapi.Message{}, e
	}
	return msgs[0], nil
}
func (m *instagramTelegram) SendMediaGroup(x tgbotapi.MediaGroupConfig) ([]tgbotapi.Message, error) {
	kinds := []string{}
	files := []tgbotapi.RequestFileData{}
	caption := ""
	for i, item := range x.Media {
		switch v := item.(type) {
		case tgbotapi.InputMediaPhoto:
			kinds = append(kinds, "photo")
			files = append(files, v.Media)
			if i == 0 {
				caption = v.Caption
			}
		case tgbotapi.InputMediaVideo:
			kinds = append(kinds, "video")
			files = append(files, v.Media)
			if i == 0 {
				caption = v.Caption
			}
		default:
			return nil, errors.New("unexpected media type")
		}
	}
	return m.sendMedia(x.ChatID, x.ReplyToMessageID, kinds, files, caption)
}
func (m *instagramTelegram) Request(tgbotapi.Chattable) (*tgbotapi.APIResponse, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.deletes++
	return &tgbotapi.APIResponse{Ok: true}, nil
}
func TestInstagramAlbumMixedOrderAndSplitting(t *testing.T) {
	for _, n := range []int{1, 2, 10, 11, 20} {
		t.Run(fmt.Sprint(n), func(t *testing.T) {
			api := &instagramTelegram{}
			b := &Bot{sender: &Sender{api: api, log: zap.NewNop()}}
			items := make([]download.InstagramItem, n)
			for i := range items {
				kind := "photo"
				if i%2 == 1 || n == 1 {
					kind = "video"
				}
				items[i] = download.InstagramItem{Kind: kind, Path: "/tmp/fixture"}
			}
			cached, e := b.sendInstagramAlbum(-100, 123, items, nil)
			if e != nil || len(cached) != n {
				t.Fatal(cached, e)
			}
			if len(api.deliveries) != (n+9)/10 {
				t.Fatal(api.deliveries)
			}
			offset := 0
			for i, d := range api.deliveries {
				if d.Cached || len(d.Kinds) > 10 || (i == 0 && d.Reply != 123) || (i > 0 && d.Reply != 0) {
					t.Fatal(d)
				}
				if i > 0 && d.Caption != "" {
					t.Fatal("duplicate caption")
				}
				for _, k := range d.Kinds {
					if k != items[offset].Kind || cached[offset].Kind != k || cached[offset].FileID == "" {
						t.Fatal(offset, k, cached)
					}
					offset++
				}
			}
			api.deliveries = nil
			if _, e = b.sendInstagramAlbum(-200, 456, nil, cached); e != nil {
				t.Fatal(e)
			}
			for _, d := range api.deliveries {
				if !d.Cached {
					t.Fatal("cache uploaded again")
				}
			}
		})
	}
}
func TestInstagramPartialSendNotRetried(t *testing.T) {
	api := &instagramTelegram{failAt: 2}
	b := &Bot{sender: &Sender{api: api, log: zap.NewNop()}}
	items := make([]download.InstagramItem, 11)
	for i := range items {
		items[i] = download.InstagramItem{Kind: "photo", Path: "/tmp/photo.jpg"}
	}
	ids, e := b.sendInstagramAlbum(-1, 1, items, nil)
	if e == nil || ids != nil || len(api.deliveries) != 1 {
		t.Fatal(ids, e, api.deliveries)
	}
}
func TestInstagramFeatureGate(t *testing.T) {
	b := &Bot{cfg: &config.Config{InstagramPostsEnabled: true}}
	if b.instagramPostsActive() {
		t.Fatal("must require smart queue")
	}
	b.cfg.SmartQueueEnabled = true
	if !b.instagramPostsActive() {
		t.Fatal("feature not active")
	}
	b.cfg.InstagramPostsEnabled = false
	if b.instagramPostsActive() {
		t.Fatal("flag ignored")
	}
}
