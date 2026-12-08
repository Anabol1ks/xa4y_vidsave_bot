# Stage 9 — Reliability & Observability

## Contract (2026-12-08)

Keep three media workers, six pending jobs, existing public bot UX, existing
PostgreSQL and VPS. No Redis, Prometheus, public dashboard or external service.
Owner Mini App is future Stage 13; this stage provides its aggregate data
contract. Stage 8 production manual Telegram smoke is still pending.

### Read-only surfaces

- /ops in owner's private chat, checked by existing statsAuthorized and
  ADMIN_TELEGRAM_IDS. Never exposed as a public command. /stats unchanged.
- GET http://127.0.0.1:18873/operations: schema_version=1, aggregate JSON.
  Literal loopback only, no public proxy, no CORS, one concurrent HTTP snapshot,
  DB query deadline 8s, no-store. This is local administrative access, not
  independently authenticated; a future Mini App must authenticate server-side
  (Telegram signed initData and owner allowlist) before proxying these values.
- GET /readyz: PostgreSQL ping with 2-second timeout; 503 on failure.
  Existing /healthz remains liveness only. Neither implies Telegram availability.
- No raw IDs, URLs, credentials, cookies, file IDs, stderr or private messages
  in these new outputs.

### Metrics and meaning

- history: trailing 24h successful handler latency p50/p95 (discrete percentile),
  sample count by platform and fresh/cache/shared delivery; includes handler
  processing/queue/send, not pre-handler short URL resolution. Failures by
  status in same window. Distinct accounts with at least one successful
  delivery since tracking started (not historical all-time users).
- Video/album cache counts and physical PostgreSQL relation size (tables,
  indexes, TOAST; not original media size). All-time successful users and
  existing persisted analytics survive restart.
- Queue current workers, pending, limit, admissions, total joins/rejections/
  timeouts since process start. Counts admission/unique queue rejects and
  leader slot timeouts, not all resolver/follower rejections. Queue wait p50/p95
  over last 256 successful slot acquisitions, not end-to-end delay.
- Runtime fallback: eligibility, unresolved canonical skips, actual gallery-dl
  attempts, extraction success/failure. Does not imply Telegram send success.
  Passive yt-dlp per-platform and gallery-dl photo outcomes + last timestamps;
  no synthetic requests, no automated claim of upstream uptime.
- Cache send failures including shared file-ID delivery, stale video-ID
  candidates only on explicit Telegram 400 invalid-ID messages. No cache
  removal or auto-resend introduced. Existing SHA256 fallback behavior retained.
- CPU count, Linux /proc load and memory view (host-visible, not cgroup
  accounting), free space of temporary filesystem (not a recursive disk audit),
  Go heap and goroutines. Temp directory count and old (>1h) candidates,
  bounded scan of 1024 top-level entries, no traversal/symlinks/deletion.
  Disk warning in /ops when free <15%. No proactive alert or scheduled probe.
- Runtime counters reset on restart, started_at identifies interval. Revision
  read from Go VCS build metadata if available; otherwise omitted. Unknown
  metrics remain null/absent instead of being fabricated.

### Deferred reliability tasks

Automatic stale cache recovery requires explicit invalid-ID classification,
race-safe refresh and photo partial-send handling. Do not retry ambiguous
Telegram transport errors. Temp cleanup remains existing per-task cleanup;
old-dir monitoring is not evidence that a job is safe to delete. Any
automated janitor must protect active jobs and test cancellation. Proactive
alerts, durable runtime time series, polling health and Mini App are separate
follow-ups. No production config changes are required for Stage 9; existing
loopback stats server hosts the endpoints.

### Acceptance

Unit tests for bounded distributions, concurrent metrics, fixed extractor
cardinality, stale classifier, temp scan, read-only endpoints/readiness errors.
Integration test in disposable PostgreSQL validates cache physical size,
distinct successful users, latency grouping, errors and queue snapshot.
Run go test, race, vet, build, Docker CI. After merge verify /readyz,
/operations, /stats, /healthz and owner /ops with real Telegram; check that
three slots and previous behavior remain unchanged.
