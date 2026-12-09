# XA4Y — roadmap (2026-12-08)

## Product decisions

Reliability, fast delivery and minimal chat noise before growth or monetization.
Keep the existing VPS, Go, PostgreSQL and Docker. Exactly three global media
jobs; no Redis/Kafka. Keep cache as Telegram file IDs, not permanent media.
Groups: one temporary "⏳ сек, качаю" message per accepted non-cached request,
delete only the bot's status after delivery/failure; keep user messages/media.
No retry buttons. Explicit YouTube Shorts only; ordinary YouTube ignored in groups.
Existing widgets and text fallback remain intact.

## Implementation order

| Stage | Scope | Status |
| --- | --- | --- |
| 6 | TikTok multi-extractor fallback | Production |
| 7 | Authenticated downloads for authorized, permitted media; separate session/cache, owner pilot | Deferred by owner; implementation removed; not a prerequisite |
| 8 | Concurrency, smart FIFO queue, coalescing, normalization, Shorts filter | Production; owner confirmed queue and three-worker Telegram smoke |
| 9 | Reliability/observability: latency, queue depth/wait, fallback, resource use, stale cache, temporary files | Production; owner confirmed /ops |
| 10 | Smart compression: select size-fitting formats first; bounded FFmpeg, one transcode at a time; primary source up to 200 MiB, target up to 46 MiB | Production; real large-video Telegram smoke pending |
| 11 | Public Instagram posts, photos, videos and ordered mixed carousels | Experimental anonymous-only implementation; enable only after successful public extraction tests |
| 12 | Batch links per message using common bounded queue | Production; owner confirmed three-link smoke |
| 13 | Owner-only Telegram Mini App: authenticated operational dashboard and controls | Production; owner confirmed Telegram launch |\n| 14 | User profiles and subscription foundation | In development; no payments |

## Owner Mini App (production)

Private owner-only dashboard, independent of HTML message widgets: daily/weekly
active users, first successful downloads, success by platform, failure reasons,
p50/p95 latency, queue/running/merged requests, cache hits, extractor health,
bot readiness and runtime revision; no VPS resource telemetry in the Mini App. Validate signed
Telegram initData on server, short-lived session and owner allowlist; never
expose raw tokens, cookies, private URLs or unrestricted admin endpoints.
Frontend runs on Vercel; owner-only Go API via exact HTTPS ingress.

## Deferred / excluded

Group-specific configuration only on demand; no language picker, download
history or audio extraction now. New platforms deferred. Transcription/AI,
public Mini App, Telegram Stars and subscriptions deferred until growth and
resource capacity justify them. Future migration to own server is a separate
infrastructure project; assess network accessibility and platform rules then.

Stage 8 implementation contract: [STAGE8_SMART_QUEUE.md](STAGE8_SMART_QUEUE.md).

Stage 9 implementation contract: [STAGE9_OBSERVABILITY.md](STAGE9_OBSERVABILITY.md).

Stage 10 implementation contract: [STAGE10_SMART_COMPRESSION.md](STAGE10_SMART_COMPRESSION.md).

Stage 11 contract and source-access blocker: [STAGE11_INSTAGRAM_POSTS.md](STAGE11_INSTAGRAM_POSTS.md).

Stage 12 implementation contract: [STAGE12_BATCH_LINKS.md](STAGE12_BATCH_LINKS.md).

Stage 14 contract: [STAGE14_USER_PROFILES.md](STAGE14_USER_PROFILES.md).
