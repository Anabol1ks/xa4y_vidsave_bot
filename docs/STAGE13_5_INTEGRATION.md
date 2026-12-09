# Stage 13.5 — Frontend / Go integration

Date: 2026-12-09. Owner approved Stage 13.3 and requested improved dropdowns; Stage 13.4 final CI passed. This stage connects the approved UI to the Go contract without deploying or enabling the admin API.

## Implemented
- All five sections use typed API DTOs and TanStack Query. Production code has no mock-data fallback. Browser tests intercept requests with synthetic fixtures only. No browser storage of tokens or private query results; query cache cleared on expiry/logout. All browser requests relative to /api/admin/v1 with same-origin credentials, no-store and no redirect.
- Official Telegram bridge initializes theme, ready/expand, safe-area events, native back button and signed initData exchange. A session probe must succeed before mounting private screens. Outside Telegram, denied/expired/error states fail closed. No client-side trust in initDataUnsafe. Logout reports whether revocation was confirmed; on failure private data is still cleared locally.
- Overview shows recorded deliveries, comparison only when previous data exists, real timeline, user counts and platform breakdown. No fabricated historical data. Analytics period/platform/chat filters, requests/deliveries/errors, delivery breakdown, actual latency/sample counts. People uses cursor pagination, numeric pseudonym search and detail. Bot shows readiness, queue, passive extractor results, cache, fallback/compression and runtime starts (not CI/CD success). No CPU/RAM/disk.
- Management reads desired/effective settings and deployment ceilings, sends expected_version with each PATCH, confirms maintenance and platform disable; no optimistic writes, handles 409 and refreshes. Video-cache list with platform filter and confirmed single-row invalidation, journal with sanitized differences. Stage 11 locked off; no Stage 7.
- Improved dropdowns with Radix Select (shadcn style), keyboard support, selected checkmark, collision handling, both themes, 44px item height. Kept Pulse + Console and approved palette. Official bridge script from telegram.org.
- Owner-only /admin command with native web_app inline button; command menu entry added only for owners when configured. API remains off by default. Existing Telegram library sends narrow Bot API payload using MakeRequest; no actual launch tested yet.
- Dependency lockfile captured from successful frontend CI artifact; npm ci is mandatory. Temporary lockfile transfer on VPS used /tmp only and was removed. No working bot/container/config changes.

## Checks
Initial integrated frontend build + seven Playwright tests passed on e1724ac12ab10977a91d99ad0236695dfe2f1a56; Go tests, disposable PostgreSQL integration, vet and Docker build passed on 144f80ef6bf9c67639bdde4b46e139b6b5d789ea. Tests cover outside Telegram, denied owner, cookie/session failure, exchange and filter, expiry, retry and pagination, version conflict and confirmed cache invalidation, both themes and five viewport widths. Final dependency-locked revision requires CI verification. HTTP fixture tests do NOT establish successful connection to deployed Go or Telegram WebView.
- https://core.telegram.org/bots/webapps
- https://vercel.com/docs/routing/rewrites

## Remaining gates
13.6: test real Go HTTP + PostgreSQL end-to-end, visual and accessibility QA on iOS/Android/Desktop Telegram, confirm cookie transport and auth expiry/replay, proxy Origin, safe areas, mutation races and session logout. Review dependency/security notices and measure bundle. 13.7: provision Vercel project and HTTPS Nginx API origin, add exact external rewrite for admin path only, confirm production origin and secure headers, enable owner-only access after validation; no public exposure of /stats or /operations. Vercel rewrite destination cannot be finalized until the actual API origin is selected. Runtime starts are not verified CD history. No merge, public deployment or production migration in this stage.
