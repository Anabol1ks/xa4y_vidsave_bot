# Stage 10 — Smart Video Compression (2026-12-08)

## Product and rollout contract

Owner confirmed Stage 8/9 Telegram load smoke: three workers, queue and
/ops work. Keep three global media jobs; one encoder within these jobs.
No public UI change: existing preparing stage and group temporary status,
then final video or one error. Cache hits and coalesced recipients do not
perform extraction or transcoding. Photo albums unchanged.

SMART_COMPRESSION_ENABLED=false by default, effective only with
SMART_QUEUE_ENABLED=true. No production config changes in this PR.
Disabling flag restores original yt-dlp arguments and 50M extractor limit.

## Pipeline

- On a public video cache miss, prefer the best matching known or estimated
  size-fitting yt-dlp format (budget <=46 MiB); YouTube keeps separate
  audio/video budgets, MP4 preference, Shorts 180s/non-live restriction.
  Unknown sizes fall back to the existing selector. No extra metadata network
  call or retry on access/auth/rate/network restrictions.
- Primary input cap min(MAX_DOWNLOAD_MB,200 MiB). Require >=2 GiB free in
  temporary filesystem. yt-dlp max-filesize plus periodic per-file and total
  workdir guard (2x input cap +32 MiB to account for merge intermediates).
  Only a reported regular final file inside its private directory is accepted
  in this mode, never a partial file. Exact size checked after exit.
- Stage 6 gallery-dl fallback intentionally retains its existing 50 MiB cap;
  this release expands primary yt-dlp, not gallery-dl fallback source limits.
- If final file <= configured Telegram limit (min(MAX_DOWNLOAD_MB,50 MiB)),
  deliver unchanged. Otherwise wait <=45s for the single encoding slot,
  still within the existing shared 240s media execution deadline.
- Require >=2 GiB disk and >=256 MiB host-visible available RAM before encode.
  FFmpeg/ffprobe run locally, no network protocol or shell. Limit oversized
  video inputs to 180 seconds, dimensions <=2560 each and <=4M pixels,
  display aspect ratio from 1:5 to 5:1. One decoder/encoder/filter thread,
  veryfast x264, <=1280 each dimension, <=30 fps, H.264 yuv420p/AAC (first audio
  track when present), MP4 faststart. Apply display aspect and autorotation.
  Duration-based CRF/VBV target <=46 MiB, 6 Mbps bitrate ceiling; not a promise
  of exact size or unchanged resolution/FPS. No multi-pass/automatic retry.
  Encoding+probes <=150s within remaining shared deadline. No truncating -fs.
- Working set checked every 100ms and exact output size validated. Polling is
  not a kernel hard quota: transient overshoot is possible. Linux dedicated
  process group killed on cancellation/budget violation. Reject unreadable,
  missing-stream, changed orientation, shortened duration or oversized
  output. Keep original untouched until handler cleanup; failed preparation
  cleans the task directory. No file above configured send limit is uploaded.
- Hash and persist the actual delivered bytes, not original bytes. First
  successful Telegram file_id serves all waiting recipients; no migration or
  change to existing cached entries. No extra request analytics event.
- /ops + /operations: effective flag, active encoders, attempts (including
  slot-wait timeout), successful/failed preparation, total bytes before/after
  successful encodes and recent encoding/probe latency. Runtime-only counters.
  resource_limit, compression_error and existing too_large distinguish failures.

## Acceptance

Unit tests for selection/legacy behavior, partial and oversize rejection,
process-group cancellation, one encoder, small input bypass, failure cleanup,
duration/audio/aspect validation. Real FFmpeg fixture on CI (required) encodes
a portrait source with audio, checks size/duration and decodes all frames.
Disposable PostgreSQL integration exercises 51 MiB sparse valid MP4 with
two chats, one extraction/encoding/upload, two deliveries, compressed SHA256
and size, analytics, cleanup and telemetry. CI Go/vet/Docker; real production
large-video test only after approved deployment. VPS has 1 vCPU and ~825 MiB
available RAM, but exact runtime encode performance still needs live smoke.
