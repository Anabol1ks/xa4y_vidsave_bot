# XA4Y Control — Stage 13.3 prototype

Pulse overview, Console analytics/people/bot/management. Russian mobile-first UI, approved core palette, Geist, Recharts and shadcn-style source components adapted from MIT shadcn/ui (Radix primitives). All data synthetic; no production API or Telegram auth connected. Settings and audit only in current React session. Stage 7 stays removed; Stage 11 locked off. No VPS resource screen. Vercel target, no deployment during this stage.

Run: npm install; npm run dev. Build: npm run build. Tests: npx playwright install chromium; npm test (after build). CI artifact includes dist, screenshots, test report and resolved lockfile. Until a tested lockfile is committed, dependency resolution is provisional. No live credentials in browser. Hash navigation and local state intentionally used for mock; TanStack Query/Router and authenticated API integration will be evaluated during integration. Do not deploy this demo as the production admin application.

Component origins: https://ui.shadcn.com/docs/components/button, https://ui.shadcn.com/docs/components/radix/switch, https://ui.shadcn.com/docs/components/radix/alert-dialog (MIT). Chart engine Recharts (MIT), Geist font (OFL), Lucide (ISC). Original licenses/attributions required before production. Palette source: ../docs/design/xa4y-control.tokens.json. Focus, borders, warning and light surface are supplemental provisional semantic tokens.

