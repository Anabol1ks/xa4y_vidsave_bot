# Stage 13.1 — XA4Y Control: Research & Design Foundation

Date: 2026-12-09. Owner approved option B, toolkit, core palette, and exclusion of VPS resource monitoring. Audit base: a3a06f6fadd0045b6a0fc903d3a81fa51fe67bbe (Stage 12). Owner verified three links → three videos. This stage is documentation only, not a deployed application.

## Product scope
Private owner-only Telegram Mini App, Russian UI, responsive mobile-first and desktop. Option C (growth, cohorts, monetization, broadcast) deferred. Five tabs:
- Overview: period selector, successful deliveries, requests, success rate, active and new users; main chart; platform breakdown; bot status and data freshness.
- Analytics: requests/success/error timeline, platform and chat-type filters, cache/delivery breakdown, latency p50/p95 with samples, error categories; drill-down to aggregates.
- People: tracked users, DAU/WAU/MAU, new users and recent activity; paginated pseudonymous records with first/last seen and counts. No username/avatar or historical information not collected. No individual URLs, message content or file IDs.
- Bot: readiness, revision, uptime, queue workers/running/pending, extractor outcomes and last success/failure, fallback, compression, cache counts and delivery errors; deployments and status history. No CPU/RAM/disk, host load, OS info or server controls. Existing loopback /operations and /ops remain unchanged.
- Management: approved feature flags, platform switches, bounded limits, maintenance mode, selected cache invalidation with confirmation, audit history. No shell, arbitrary config editor, bulk destructive cache purge or credentials.

## Audit: existing backend and gaps
Reviewed cmd/bot/main.go, internal/statshttp/server.go, internal/storage/{analytics.go,analytics_window.go,operations.go,model.go}, internal/bot/{stats.go,operations.go,bot.go,smart_queue.go}, internal/operations/metrics.go, internal/config/config.go and docs/ANALYTICS.md. Existing HTTP routes are loopback-only, read-only and have no browser auth. Do not proxy them publicly.
| Capability | Existing source | Gap |
|---|---|---|
| Summary | Storage.Analytics, GET /stats | Protected versioned DTO, period semantics |
| Period aggregate and request buckets | Storage.AnalyticsWindow, 24h/7d/30d/all | Explicit timestamps, success/error series, previous-period deltas, complete error list, filters |
| People | bot_users, media_requests | Paginated pseudonymous projection and aggregates; no personal identity enrichment |
| Queue/extractors/fallback/compression | Bot.Operations, RuntimeCounters, GET /operations | Bot-only projection excluding Resources, freshness and counter-reset labels |
| Latency/errors/cache | Storage.OperationalHistory | Currently 24h latency/errors; period-aware queries and sample counts |
| Health/readiness | GET /healthz, GET /readyz | Distinguish process/DB readiness from passive extractor health; no fake independent Telegram connectivity claim |
| Revision | Go build metadata | Persistent deployment history, reliable CD source; no GitHub token in UI |
| Configuration | Config.Load, env flags, hard-coded smartWorkers/smartPerUser | Validated persistent settings, safe effective-state resolution and atomic application; no in-place unsynchronized Config mutation |
| Cache invalidation | media_cache, photo/Instagram cache models | Scoped authenticated mutation; active-job race and audit; no raw Telegram file ID returned |

Data definitions: one analytics request is a handled media request, not a unique file or message. Success means confirmed delivery, not merely extraction. DAU/WAU/MAU currently use rolling last-seen windows, not calendar days. Historical media_cache predates user tracking; never claim historical requests or people can be recovered. Request data starts at tracking rollout; missing data is not zero. Existing widget cache counts exclude shared delivery; explicitly define source/hash/shared independently in new DTOs. Current record timestamp is completion/recording time, not admission. No real-time queue history currently persisted. No arbitrary historical DAU series from last_seen alone; derive request-active series only with explicit label or collect additional events prospectively. No fake percentage comparisons. Null for rates with zero denominator. UTC storage; display timezone explicit, propose Europe/Moscow for consistency pending prototype approval.

## Proposed API (not implemented)
Same-origin HTTPS /admin/ app and /api/admin/v1/. Separate authenticated handler; do not expose existing port/routes via wildcard proxy.
- POST /auth/telegram: validate raw initData using official Telegram HMAC algorithm, constant-time comparison, freshness, positive exact allowlisted user ID, fail closed; issue short-lived server-side session with Secure HttpOnly SameSite cookie. Reject duplicates/malformed data, replay according to nonce/session policy; no initDataUnsafe trust. No raw initData/token logging. Browser outside Telegram shows access-denied state, no production demo bypass.
- GET /overview?period=24h|7d|30d|all; GET /analytics?period=&platform=&chat_kind=; GET /users?cursor=&limit=; GET /bot; GET /deployments?cursor=; GET /settings; GET /audit?cursor=.
- PATCH /settings with expected version and allowlisted fields, validated bounds, transactional audit and conflict response; POST /cache/invalidate with scoped opaque record key, explicit confirmation and idempotency.
- Session auth and allowlist checked on every endpoint; CSRF and same-origin checks for writes, bounded request body, rate limits, SQL parameters, pagination caps, no-store, CSP, security headers. Settings must preserve hard global ceilings and existing dependencies. Smart queue remains mandatory for batch/compression, Stage 7 excluded, Stage 11 locked off until separately approved. In-flight work finishes; maintenance blocks new admission, no abrupt shutdown. Proposed initial batch max 1–3, never exceed current ceilings. No broad Telegram user bans without separate design. Deployments read-only; no arbitrary deploy button.
- PostgreSQL additive settings and audit migrations; env bootstrap/fail-safe, validated immutable runtime snapshots and safe rollback. Config changes survive restart/CD. Audit actor, action, sanitized before/after, time, revision; no secret values. Exact migration, schema and endpoint shape finalized in 13.4.
- Suggested query cache 15–30s summary, 5–10s bot tab only when visible; stop polling when hidden; bound DB work; retain last successful data labeled stale. No websocket/Redis/Node runtime needed.

## Design contract
Canonical core palette: docs/design/xa4y-control.tokens.json. Do not replace approved values. Additional semantic border, focus, warning, destructive foreground, disabled and chart series tokens are derived in 13.2; contrast-test text and interactive controls (WCAG AA). Dark/light Telegram mode auto-selects corresponding XA4Y tokens; theme changes live. Geist self-hosted Cyrillic subset, system fallback, tabular figures. Russian labels; units and definitions explicit. Propose 8px spacing grid, 44px touch targets, compact typography, one main chart rather than KPI-card grid everywhere, flat dividers and restrained elevation. No decorative gradients, excessive shadows or endless animations. Liquid Glass optional only on bottom nav after QA; solid fallback. Respect reduced motion, safe/content safe area, viewport changes, Telegram back button, keyboard and desktop side navigation.

## Reference & component evaluation (official sources, checked 2026-12-09)
- Plausible dashboard: https://plausible.io/docs/guided-tour — period control, prominent selectable metric and timeline, breakdown hierarchy; reference only, no source copying.
- Vercel Analytics: https://vercel.com/docs/analytics/using-web-analytics — compact ranking rows and drilldowns; reference only.
- Linear: https://linear.app/ — compact navigation, settings and status hierarchy; reference only.
- shadcn Dashboard: https://ui.shadcn.com/blocks/dashboard — sidebar, chart and data table; starting source blocks, adapt mobile instead of copying whole desktop layout. MIT https://github.com/shadcn-ui/ui/blob/main/LICENSE.md
- Shadcn Admin: https://github.com/satnaing/shadcn-admin — MIT, React/Vite/router layout pattern, do not import demo auth/users or entire template.
- Chart: https://ui.shadcn.com/docs/components/base/chart — Recharts v3; Recharts MIT https://github.com/recharts/recharts/blob/main/LICENSE. Use single chart engine, area/line/bar and optional donut, accessible textual alternative and touch tooltip. No chart engine duplication.
- Tremor Raw: https://www.tremor.so/docs/getting-started/installation — React >=18.2, Tailwind >=4, built on Recharts/Radix. Apache-2.0 plus separately licensed subcomponents https://github.com/tremorlabs/tremor/blob/main/LICENSE. Select individual chart/ranking patterns only; preserve attribution.
- Astryx: https://github.com/meta/astryx — MIT, React 19+, StyleX, beta; not installed. Compare one screen against shadcn at 13.2 if justified; do not combine complete systems.
- Magic UI: https://github.com/magicuidesign/magicui — MIT OSS, separate paid offerings; use only purposeful transition/empty-state component. No animation-heavy monitoring dashboard.
- Telegram official: https://core.telegram.org/bots/webapps — theme, safe areas, initData validation. Use official bridge or minimal wrapper, not competing SDKs.
- Geist: https://github.com/vercel/geist-font — OFL; verify actual Cyrillic asset and license before copying.

Approved stack direction: Go, PostgreSQL, React/TypeScript/Vite, Tailwind, shadcn single UI base, Recharts, TanStack Query/Router, Lucide, optional Motion/Magic UI/Tremor snippets. Serve static build via same-origin Nginx/Go route, existing VPS and Docker, no always-running Node server. Exact package versions, lockfile, component license notices and compatibility checks required in prototype, not yet installed/tested.

## Toolkit & visual acceptance
Owner supplied AI Design & Frontend Toolkit v0.3 (2026-12-05), read in full. Follow its single-kit, reference-first, license review, isolated adoption and mandatory browser QA rules. UI UX Pro Max and Anthropic Frontend Design for ideation; Impeccable and Unslop UI critique; Vercel guidelines audit; Magic UI skill only for selected component. Hallmark source unknown, do not install; no VMA carousel instruction needed. Pin and inspect skills before use; no wholesale installation or remote script execution. Reference links above are not captured screenshots; collect actual visual examples and three distinct concepts in 13.2, using identical sample data and palette; owner chooses one. Store approved screenshot/design reference and tokens before coding. 13.3 interactive mock with all five tabs, no production data. QA at 320/360/390/430 and desktop widths; light/dark, iOS/Android/Desktop Telegram, keyboard navigation, loading/empty/error/offline/stale/access denied, contrast, reduced motion, clipping, chart touch, safe areas and destructive confirmation. Playwright screenshot comparison plus real Telegram WebView smoke. Proposed initial JS budget <=300 KiB gzip, route lazy-loading and measured performance; revise if evidence warrants. No visual acceptance solely from CI.

## Next stages
13.2 visual concepts; 13.3 interactive prototype; 13.4 API/security; 13.5 integration; 13.6 visual QA/E2E; 13.7 deployment. No frontend packages, DB migrations, live settings changes or public endpoint created in 13.1. No merge/deploy before owner approval. Remaining: screenshots and isolated component comparison, precise DTO/schema/API security implementation, domain/HTTPS preflight, exact dependency/license lock, visual acceptance.
