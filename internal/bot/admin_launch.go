package bot

import (
 "encoding/json"
 "net/url"
 "os"
 "strconv"

 tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
)

func adminLaunchURL(raw string) string {
 u, err := url.Parse(raw)
 if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.Path != "" || u.RawQuery != "" || u.Fragment != "" || u.ForceQuery {
  return ""
 }
 return u.String()
}

func (b *Bot) adminAppURL() string {
 if os.Getenv("ADMIN_API_ENABLED") != "true" || b.cfg == nil || !b.cfg.SmartQueueEnabled || b.cfg.InstagramPostsEnabled || len(b.cfg.AdminTelegramIDs) == 0 {
  return ""
 }
 return adminLaunchURL(os.Getenv("ADMIN_APP_ORIGIN"))
}

// The pinned Telegram library predates the WebAppInfo field on inline
// keyboards. Use the existing Bot API client with a narrow JSON payload.
func (b *Bot) sendAdminApp(chatID int64, msg *tgbotapi.Message) {
 if !statsAuthorized(msg, b.cfg.AdminTelegramIDs) { return }
 origin := b.adminAppURL()
 if origin == "" || b.adminSettings.Load() == nil {
  b.sender.Text(chatID, "Панель управления пока недоступна.")
  return
 }
 markup, err := json.Marshal(map[string]any{
  "inline_keyboard": [][]map[string]any{{{"text": "Открыть XA4Y Control", "web_app": map[string]string{"url": origin}}}},
 })
 if err != nil { return }
 _, err = b.api.MakeRequest("sendMessage", tgbotapi.Params{"chat_id": strconv.FormatInt(chatID, 10), "text": "Панель управления ботом", "reply_markup": string(markup)})
 if err != nil {
  // Do not log raw Telegram transport errors, which may contain the bot token.
  b.log.Warn("cannot send admin Mini App entry")
  b.sender.Text(chatID, "Не удалось открыть панель. Попробуй позже.")
 }
}
