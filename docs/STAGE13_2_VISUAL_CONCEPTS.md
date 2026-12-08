# Stage 13.2 — XA4Y Control visual concepts

Date: 2026-12-09. Status: concepts presented for owner selection; not approved or deployed. Owner approved Stage 13.1 scope, Vercel frontend, native Telegram authentication and palette. Preserve docs/design/xa4y-control.tokens.json. All directions use identical synthetic analytics: 2,460 requests, 2,392 deliveries, 97.2% success, 342 active and 86 new users (7d); platform requests 1,353 TikTok / 812 Instagram / 295 YouTube. No host CPU/RAM/disk.

| Direction | Layout and emphasis | Ready-component candidates | References |
|---|---|---|---|
| A — Pulse | Flat composition; large delivery KPI, main time-series chart, compact three-metric row, platform ranking, discreet bot status | shadcn area chart, period selector, Tremor Bar List pattern | https://plausible.io/docs/guided-tour ; https://ui.shadcn.com/charts/area |
| B — Console | Operational status and queue first, four compact analytics metrics, extractor outcomes, daily requests chart | shadcn Card/Separator, Tremor Tracker pattern, Recharts bar chart | https://linear.app/changelog/2025-10-16-mobile-app-redesign ; https://www.tremor.so/ |
| C — Studio | Four KPI cards, chart panel, platform list panel, compact queue panel | shadcn dashboard blocks, Recharts bar chart, Tremor Bar List pattern | https://ui.shadcn.com/blocks/dashboard ; https://vercel.com/docs/analytics/using-web-analytics |

Recommendation: A for overview and B's operational hierarchy on the Bot tab; C is a conventional alternative. No combination or visual direction is approved until owner selects. All concepts retain five tabs (Overview, Analytics, People, Bot, Management), mobile-first, Russian interface, original dark/light palette. White light surface and neutral border tokens are provisional extensions. 

A standalone HTML visual comparison with theme switching and PNG previews was generated in chat (not production or tracked frontend source). Both themes rendered with Playwright/Chromium; three concepts present and no document-level horizontal overflow at 320/360/390/430/1280px. Visual review of desktop comparison images performed. Charts are illustrative SVG, system font fallback rather than Geist; actual component-library installation, component comparison, accessibility audit, native Telegram WebView, all five interactive tabs and real data are not yet tested. No external reference screenshots archived yet; official reference pages linked above. Preserve selected visual target in repo before Stage 13.3 implementation; then implement with shadcn/Recharts, validate font/contrast/touch/safe-area and responsive behavior. 

No Vercel project or VPS changes, no package install in bot repo, no merge. Stage 13.3 begins only after owner selects visual direction.
