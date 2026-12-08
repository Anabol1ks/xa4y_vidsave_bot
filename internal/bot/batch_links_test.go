package bot

import (
	"testing"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
)

func TestSupportedBatchLinksOrderAndDedup(t *testing.T) {
	ig := "https://www.instagram.com/reel/DbJLODStVAd/"
	tt := "https://www.tiktok.com/@user/video/1234567890"
	yt := "https://www.youtube.com/shorts/jNQXAC9IVRw"
	text := "🔥 " + ig + " hidden " + tt + " " + ig + "?igsh=abc"
	msg := &tgbotapi.Message{Text: text, Entities: []tgbotapi.MessageEntity{
		{Type: "text_link", Offset: utf16Length("🔥 " + ig + " "), Length: 6, URL: yt},
		{Type: "url", Offset: utf16Length("🔥 " + ig + " hidden "), Length: utf16Length(tt)},
	}}
	got, truncated := supportedBatchLinks(msg, nil, 3)
	if truncated || len(got) != 3 {
		t.Fatalf("got %d, truncated=%t", len(got), truncated)
	}
	for i, want := range []string{"DbJLODStVAd", "jNQXAC9IVRw", "1234567890"} {
		if got[i].VideoID != want {
			t.Fatalf("item %d: %s, want %s", i, got[i].VideoID, want)
		}
	}
}

func TestSupportedBatchLinksCapAndUnsupported(t *testing.T) {
	msg := &tgbotapi.Message{Caption: "https://example.com/a https://youtube.com/watch?v=jNQXAC9IVRw https://tiktok.com/@u/video/1 https://tiktok.com/@u/video/1?x=1 https://tiktok.com/@u/photo/2 https://instagram.com/reel/a/ https://instagram.com/reel/b/"}
	got, truncated := supportedBatchLinks(msg, nil, 3)
	if !truncated || len(got) != 3 || got[0].VideoID != "1" || !got[1].IsPhoto || got[2].VideoID != "a" {
		t.Fatalf("unexpected batch: %+v, truncated=%t", got, truncated)
	}
}

func TestSupportedBatchLinksHiddenURLLabel(t *testing.T) {
	label := "https://instagram.com/reel/visible/"
	msg := &tgbotapi.Message{Text: label, Entities: []tgbotapi.MessageEntity{
		{Type: "text_link", Offset: 0, Length: utf16Length(label), URL: "https://instagram.com/reel/actual/"},
	}}
	got, truncated := supportedBatchLinks(msg, nil, 3)
	if truncated || len(got) != 1 || got[0].VideoID != "actual" {
		t.Fatalf("unexpected batch: %+v", got)
	}
}

func TestSupportedBatchLinksEmpty(t *testing.T) {
	got, truncated := supportedBatchLinks(&tgbotapi.Message{Text: "hello https://youtu.be/jNQXAC9IVRw"}, nil, 3)
	if len(got) != 0 || truncated {
		t.Fatal("unsupported message accepted")
	}
}
