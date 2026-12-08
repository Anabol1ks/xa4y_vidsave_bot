# Stage 8 — technical contract

- Three global slots shared by public video and TikTok photo jobs; a job
  holds its slot through first Telegram delivery and cache publication.
- Six waiting unique jobs by default, FIFO order, bounded waiting (default
  120 seconds for smart mode), existing execution deadline 240 seconds.
  No persistent queue or automatic retry after restart.
- Cache hits need no media slot; bounded per-user admissions and per-chat
  duplicate cooldown remain. Allow up to 3 active requests per account
  across chats; maximum 48 admitted requests overall, 10/user/minute,
  existing group quota 20/minute. Same user/source in different chats
  accepted; same user/source in same chat still suppressed.
- One active public job per canonical platform/media ID (photo namespace
  separate). Joiners await the leader's result, send its Telegram file IDs
  to their own chat/reply, do not download/upload the file again. Failure
  is shared; no retry on ambiguous first send failure. Successful file IDs
  can be delivered to joiners even if the cache write fails. Each recipient
  has its own analytics event. Joiners use existing status UI.
- Check cache before queue; recheck after becoming leader to close the
  cache publication race. No media cache deletion or historical migration.
- Resolve trusted TikTok share links to numeric video/photo IDs, with a
  bounded HEAD operation, no credentials/nonstandard ports/foreign hosts.
  Keep unresolved short URL behavior if resolution fails (cross-form
  deduplication not guaranteed in that case). Existing legacy short-key
  cache records remain; no speculative alias migration.
- Accept explicit /shorts/ links only, ignore unsupported YouTube in groups,
  give a helpful explanation in private. A youtu.be link cannot establish
  that a video is a Short.
- Keep existing widget/text UI and fallback, source captions/replies,
  photo album order, error codes, SHA256 and cache behavior.
- Log queue wait, join and terminal outcomes without new private IDs;
  aggregate operational dashboard and persistent metrics belong to Stage 9.
- SMART_QUEUE_ENABLED defaults false for safe rollback. When enabled it
  applies independently of widget flags. Verify CI, race, mock Telegram +
  disposable PostgreSQL integration, three-slot load/cancellation/cleanup,
  real production smoke before wider rollout. No automatic production
  change in this PR. No new credentials, services or payment functionality.

## Rollout details

The three-slot limit applies to unique media jobs, including first delivery.
Short-link resolution uses up to three lightweight HEAD operations separately,
with bounded admission and a 15-second deadline. Queue order begins after
canonicalization and cache lookup. In-memory jobs do not survive restart.
A failure of the first Telegram delivery without a returned file ID fails
the joined requests too; cross-recipient retry is intentionally not attempted.
Telegram requests now have a 90-second HTTP timeout per attempt.
Successful joined deliveries use cache_kind=shared, exposed as
successful_shared_deliveries in aggregate stats and in /stats_text.
The smart queue feature flag rolls back the queue/normalization, not the
independent explicit Shorts filter or HTTP timeout; reverting the PR restores
the earlier behavior.
