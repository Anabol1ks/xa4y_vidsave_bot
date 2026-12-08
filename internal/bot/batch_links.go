package bot

import (
	"sort"
	"unicode/utf16"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
	"xa4yy_vidsave/internal/link"
)

type batchCandidate struct {
	start int
	raw string
}

type batchKey struct {
	platform link.Type
	id string
	kind string
}

// supportedBatchLinks preserves message order, including hidden Telegram links,
// and suppresses duplicate entities and visible URLs before admission.
func supportedBatchLinks(msg *tgbotapi.Message, allowedHosts map[string]struct{}, limit int) ([]link.Parsed, bool) {
	if msg == nil || limit <= 0 {
		return nil, false
	}
	seen := make(map[batchKey]struct{})
	result := make([]link.Parsed, 0, limit)
	parts := []struct {
		text string
		entities []tgbotapi.MessageEntity
	}{
		{msg.Text, msg.Entities},
		{msg.Caption, msg.CaptionEntities},
	}
	for _, part := range parts {
		var candidates []batchCandidate
		var hidden [][2]int
		for _, entity := range part.entities {
			label := utf16Slice(part.text, entity.Offset, entity.Length)
			if label == "" {
				continue
			}
			switch {
			case entity.IsTextLink():
				candidates = append(candidates, batchCandidate{entity.Offset, entity.URL})
				hidden = append(hidden, [2]int{entity.Offset, entity.Offset + entity.Length})
			case entity.IsURL():
				candidates = append(candidates, batchCandidate{entity.Offset, label})
			}
		}
		for _, span := range httpURLPattern.FindAllStringIndex(part.text, -1) {
			start := len(utf16.Encode([]rune(part.text[:span[0]])))
			end := start + len(utf16.Encode([]rune(part.text[span[0]:span[1]])))
			overlaps := false
			for _, h := range hidden {
				if start < h[1] && end > h[0] {
					overlaps = true
					break
				}
			}
			if !overlaps {
				candidates = append(candidates, batchCandidate{start, part.text[span[0]:span[1]]})
			}
		}
		sort.SliceStable(candidates, func(i, j int) bool { return candidates[i].start < candidates[j].start })
		for _, candidate := range candidates {
			p, ok := parseSupportedCandidate(candidate.raw, allowedHosts)
			if !ok {
				continue
			}
			key := batchKey{platform: p.LinkType, id: p.VideoID}
			switch {
			case link.IsTikTokShort(p):
				key.kind = "short"
			case p.IsPhoto:
				key.kind = "photo"
			case p.IsInstagramPost:
				key.kind = "post"
			}
			if _, duplicate := seen[key]; duplicate {
				continue
			}
			if len(result) == limit {
				return result, true
			}
			seen[key] = struct{}{}
			result = append(result, p)
		}
	}
	return result, false
}
