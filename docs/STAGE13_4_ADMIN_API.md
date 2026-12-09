# Stage 13.4 — Admin API and security

Owner approved the Stage 13.3 Pulse + Console prototype on 2026-12-09. Improve dropdown styling/accessibility with a shadcn/Radix Select during frontend integration (13.5); do not change the approved layout or core palette. Frontend hosting remains Vercel, backend and PostgreSQL on existing VPS. No host resources in Mini App.

## Implementation
- Opt-in ADMIN_API_ENABLED=true, exact ADMIN_APP_ORIGIN (HTTPS, no trailing slash), nonempty ADMIN_TELEGRAM_IDS, SMART_QUEUE_ENABLED=true and INSTAGRAM_POSTS_ENABLED=false. Separate listener 127.0.0.1:18874. Disabled by default. Existing /stats and /operations untouched as local-only routes. No public Nginx ingress or Vercel rewrite in this stage.
- Official Telegram HMAC-SHA256 validation (all received fields except hash), max initData age 5 minutes, future skew 30s, duplicate fields rejected, owner allowlist; group launch contexts rejected. Source: https://core.telegram.org/bots/webapps#validating-data-received-via-the-mini-app. No user ID accepted from unverified client. Native Telegram menu/inline launch to be wired during integration.
- POST auth exchange issues opaque random 256-bit session in __Host-xa4y_admin Secure HttpOnly SameSite=Strict cookie. Store token digest only in memory. Idle expiry 30 min, absolute 2h, bounded live sessions and replay ledger, auth attempt cap; exact Origin on writes, no wildcard CORS, bounded strict JSON, concurrent API work cap (4), no-store on all responses. Logout revokes server-side session. Session/replay ledger resets on process restart; short initData lifetime limits replay exposure. Real browser cookie transport through Vercel rewrite and WebView must be verified before rollout. No bot token in frontend.
- Additive opt-in migrations: admin_config_rows, admin_audit_rows, admin_user_refs, admin_runtime_starts. Startup backfills stable surrogate user IDs. Users API never returns Telegram IDs, usernames, URLs, messages or file IDs.
- Settings persistence and audit are one PostgreSQL transaction, with expected version and row lock. Immutable snapshots published atomically after commit; deployment flags are ceilings, so admin cannot enable a feature disabled in env. Existing smart queue hard ceilings remain 3 global workers, 3 concurrent/user, 10 requests/min/user, batch max 3. Maintenance and disabled platforms reject new media requests (including new inline lookups), already accepted work is not cancelled. No Stage 7/11 activation.
- Cache invalidation is deliberately video metadata only, by numeric row ID, explicit confirmation, idle smart queue required, idempotent and audited. Delete a single metadata record (hard delete needed to release existing unique source_key); no deletion of already delivered Telegram media; no bulk delete, no photo/album deletion. Existing Telegram client-side cached inline results may survive briefly; cannot revoke sent media.
- Runtime history records actual process starts with build revision from opt-in rollout. /deployments currently returns kind=runtime_start, NOT a verified GitHub Actions deployment history. Distinct CI/CD history is deferred until deployment wiring; do not present restart events as successful deploys.

## API prefix /api/admin/v1
All routes except auth exchange require valid owner session.
| Method | Path | Purpose |
|---|---|---|
| POST | /auth/telegram | {init_data}, exchange signed launch data |
| GET | /auth/session | Session status and absolute expiry |
| POST | /auth/logout | Revoke session |
| GET | /overview?period=7d | User metrics, analytics, historical cache count |
| GET | /analytics?period=7d&platform=tiktok&chat_kind=private | Requests/deliveries/errors, timeline, prior period if covered, platform/delivery breakdown, latency |
| GET | /users?cursor=&limit=25&search=&new=false&period=7d | Pseudonymous keyset page, lifetime request counts |
| GET | /bot | Bot readiness, revision, uptime timestamps, queue, extractor/compression counters, cache counts and 24h latency/errors; no resources |
| GET | /settings | Desired settings, effective settings, deployment ceilings and locked flags |
| PATCH | /settings | expected_version, allowlisted typed fields, confirm for maintenance/platform disable |
| GET | /audit?cursor=&limit=25 | Settings/cache actions, sanitized before/after |
| GET | /deployments?cursor=&limit=25 | Runtime start records only (kind=runtime_start) |
| GET | /cache?cursor=&limit=25&platform=tiktok | Video metadata, no source key/file ID |
| POST | /cache/invalidate | {id,confirm:true}; idle queue; single row |

Periods: 24h/7d/30d/all; filters lowercase tiktok/instagram/youtube, private/group, or all. Page limit 1–50. JSON errors have stable error codes; 401 missing/expired session, 403 forbidden owner/origin, 409 replay/settings version/cache busy, 429 bounded load, 503 temporary backend failure. No percent for zero denominator; tracking_since is earliest recorded request, not guaranteed exact rollout timestamp. Active users are bot-wide rolling windows, request counts use recorded/completion timestamps. Current prototype mock values will be replaced in 13.5.

## Acceptance and remaining tasks
Automated tests: signed synthetic Telegram fixtures, tamper/duplicate/expiry/non-owner/origin/replay, secure cookie attributes, limits/validation/conflicts, session expiry, PostgreSQL analytics/pagination/settings persistence/audit/cache invalidation/rebuild/runtime history, immutable snapshot and hard-limit regression. CI must pass on final revision. No live secrets, VPS migration, production mutation or public deployment during 13.4. Stage 13.5: bind React queries, loading/error/denied/expired states, use actual DTOs, improve dropdowns, integrate official Telegram bridge, lock frontend dependencies, replace mock values. Stage 13.6: security and real WebView tests including cookie/rewrite transport; stage 13.7: Vercel + Nginx and owner-only entry, verified CD history. Review privacy, API load and restart/replay semantics before enabling.
