# XA4Y Control — Stage 13.5 integration

Approved Pulse overview, Console analytics/people/bot/management, Russian UI, light/dark palette, Geist, Recharts, shadcn-derived Radix controls (including Select), TanStack Query. Production entry requires Telegram.WebApp.initData, verified by the Go API; no demo fallback and no production credentials in frontend. Browser outside Telegram is denied. Tests inject only synthetic bridge and HTTP responses through Playwright routing. Stage 7 removed, Stage 11 locked off, no VPS resource telemetry.

## Build and tests
npm ci; npm run build; npx playwright install chromium; npm test. Locked dependencies came from successful Stage 13.5 CI. CI archives dist, screenshots, Playwright report and lockfile. No credentials in fixtures.

## Integration
All requests use same-origin /api/admin/v1. A Telegram exchange then session probe must succeed before mounting the dashboard. Cookie is owned by Go; no localStorage tokens. Query cache is memory-only, cleared on expiry/logout; reads poll only visible active tabs, retry is manual. Mutations use server version, explicit confirmations and server results; no optimistic changes. Runtime-start history is not CD history. User numbers are pseudonyms. Missing historical data, zero-denominator and empty collections are not fabricated.

## Deployment gate (13.7)
Vercel root frontend, Vite static build. Add an exact external rewrite for /api/admin/v1/:path* to the verified HTTPS Nginx API origin on VPS, preserving path, Cookie, Set-Cookie and Origin. No forwarding of /stats, /operations, host services or arbitrary paths. Exact ADMIN_APP_ORIGIN must be the actual Vercel origin. ADMIN_API_ENABLED remains false until the 13.6/13.7 security and transport tests pass. No secrets in Vercel. Owner-only private /admin opens a native inline web_app button after enablement. SameSite=Strict cookie behavior in Telegram mobile and desktop/Web must be verified; do not weaken controls silently. Actual deployment/CD history still deferred.

Sources: https://core.telegram.org/bots/webapps ; https://vercel.com/docs/routing/rewrites ; https://ui.shadcn.com/docs/components/select ; https://ui.shadcn.com/docs/components/button ; https://ui.shadcn.com/docs/components/radix/switch ; https://ui.shadcn.com/docs/components/radix/alert-dialog. Component origins MIT shadcn/ui, Radix; Recharts MIT, Geist OFL, Lucide ISC. Original license notices and dependency security review before production. Palette source: ../docs/design/xa4y-control.tokens.json.
