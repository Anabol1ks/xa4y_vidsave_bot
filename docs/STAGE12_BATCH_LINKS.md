# Stage 12 — bounded batch links (experimental)

- Opt-in BATCH_LINKS_ENABLED, effective only with SMART_QUEUE_ENABLED. Default off.
- Up to three distinct supported links per message, matching the existing per-user concurrency limit. Excess links receive one notice (group notice is throttled).
- Preserve textual order, including UTF-16 Telegram URL/text_link entities and caption links; ignore unsupported URLs and ordinary YouTube.
- Deduplicate equivalent platform/media IDs before admission; unresolved TikTok short URLs may only be deduplicated further by existing normalization/cooldown.
- Process each item sequentially within the existing update handler; no new parallel batch workers, no queue or rate-limit bypass. Each item retains existing cache, queue admission, status, analytics and error handling. Failure of an ordinary item does not stop the rest. Cancellation stops remaining items.
- Existing single-link path remains unchanged while flag off. Instagram post expansion stays separately disabled. No authentication or session storage.
- Validate unit tests, Go vet, Docker CI, then enable only after review and owner Telegram smoke; test mixed platforms, duplicates, unsupported links, overflow, one unavailable item, cache hits and group reply behavior.
