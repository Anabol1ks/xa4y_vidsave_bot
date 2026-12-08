# Stage 7 — authenticated source pilot

## Scope and rollout

Public extraction is first. A successful public extraction never reads an
account session. Only an explicit login-required diagnostic can trigger one
authenticated fallback, within the original request deadline (up to 90s).
Do not use the fallback for private, age/audience/region restrictions,
403/access denial, rate limiting, anti-bot challenges, network errors,
generic cookie suggestions, size errors, or cancellation.

HTTP 401 alone cannot establish that a post is public or that downloading
and sharing it is permitted. Initially, only independently verified public
sources the owner is authorized to download may be configured. No automated
public rollout or login-wall classification from a 401 alone.

- Requires SMART_QUEUE_ENABLED and AUTH_PILOT_ENABLED, both existing admin
  allowlist membership and a private chat matching the requesting admin ID.
- Independent AUTH_PILOT_INSTAGRAM and AUTH_PILOT_TIKTOK flags (default false).
- AUTH_PILOT_SOURCES contains exact source keys, not arbitrary URLs:
  instagram-p:<shortcode>, instagram-reel:<shortcode>, tiktok-video:<numeric id>.
  No wildcard, profiles, stories, unresolved short links or TikTok photo posts.
- Existing public handlers and their caches remain unchanged for everyone else.
- Pilot uses the same three-worker queue; no public coalescing, public cache,
  SHA256 deduplication, or inline share button. No authenticated result is
  persisted in the media caches, including pilot public-success results.
- Approved source checks must be maintained independently. If a publication
  becomes private/restricted or permissions change, remove the source.
- Pilot uses yt-dlp for Reels/TikTok videos and gallery-dl for Instagram /p/.
  Existing Stage 10 size/validation/encoding policy applies; album limits
  remain those of Stage 11. No additional extractor retry after session
  failure. This does not claim public visibility of the media at fetch time.
- Both platforms' terms/permissions must be respected. The pilot cannot be
  used as a shared account for third parties or to defeat access restrictions.

## Session storage

The VPS directory /home/chatgpt-work/.config/vidsave/auth-sessions is prepared
with mode 0700. No credentials were collected, copied from a browser or
installed during development. Owner supplies only their own approved
platform-scoped session material via a secure supported workflow, not chat,
GitHub, .env, command-line values or logs.

Optional Compose override compose.auth-pilot.yml mounts AUTH_SESSION_DIR
read-only at /run/xa4y-auth and a separate 2 MiB mode-0700 tmpfs at
/run/xa4y-auth-tmp. Existing Compose/CD is unchanged until an approved
configuration selects the override via COMPOSE_FILE. Two independent files:
instagram.cookies and tiktok.cookies, mode 0600, regular files <=256 KiB,
Netscape-format and only matching platform domain cookies. Symlinks and
cross-platform jars are rejected. Never export an entire personal browser
profile. The source files are never modified. The application opens a private
disposable copy in tmpfs only when fallback is eligible and removes it
after the attempt; normal restarts clear tmpfs. yt-dlp ignores external
config in the pilot. Raw authenticated diagnostic output is not logged.
No secrets in env variables, repository or Docker build context.

## Monitoring

Owner /ops and loopback /operations report the effective pilot flag,
presence of permission-checked session files independently, public attempts,
fallback requests, successful and failed fallback extractions. Presence is
NOT proof of valid authorization or session freshness. Counters are
process-local; a missing file is a failed fallback request, not a network call.
No background login, refresh, automatic reauthorization, or new paid service.
If login fails, do not loop; owner renews/revokes the session through an
approved workflow.

## Tests and status

Stacked on the Stage 11 draft (PR #25); its CI was verified green but live
anonymous Instagram extraction remains blocked. Tests use synthetic session
fixtures only: exact login classification, deny restricted/mixed errors,
single fallback, public success without session, scope/owner checks,
private-copy cleanup, platform/domain checks, file permissions, no public
cache publication. Disposable PostgreSQL integration test verifies public
pilot result, missing-session failure and no public cache. Existing real
FFmpeg/Postgres CI remains in effect. Compose default/optional config
validated with dummy values, no container deployed. Production remains
Stage 10, pilot disabled. Real authenticated extraction not yet validated.
