# Stage 11 — Instagram Media Expansion

## Status / blocking source validation (2026-12-08)

Production remains Stage 10 (17987aa). No configuration or database was changed
on production during implementation. A disposable virtualenv on the same VPS
installed the runtime-pinned gallery-dl 1.32.19. Anonymous metadata-only
probes with standard configuration, no cookies/credentials, no retries:
- https://www.instagram.com/p/CtEE45fsgkG/ : HTTP 401 Unauthorized
- https://www.instagram.com/p/DbJLODStVAd/ : HTTP 401 Unauthorized
- https://www.instagram.com/p/B8J7zwhgC0T/ : HTTP 401 Unauthorized

The first is a published reference to a carousel; the actual current contents
of these posts could not be established. No media downloaded. The failures
demonstrate source access for this extractor/VPS is not validated; they do
not prove each post is private. Do not retry using access-control bypasses,
accounts or paid proxies. No activation until real permitted public photo,
video and mixed-carousel tests succeed. Treat this PR as experimental, not
a completed production feature.

## Implementation contract

- Only explicit instagram.com or www.instagram.com /p/ shortcode links
  route to this new path when INSTAGRAM_POSTS_ENABLED=true and the existing
  SMART_QUEUE_ENABLED=true. Default false; old /p/ handling and /reel(s)/
  remain unchanged with the flag off. No login, new dependency or service.
- Canonicalize query strings (including img_index) to the parent post ID.
  Do not handle profiles, stories, shares or arbitrary redirects.
- Existing three shared media workers, six pending unique jobs, admission,
  per-user/chat limits, singleflight and fan-out. Distinct instagram-post:
  namespace; do not reuse old single-video cache entries for a carousel.
- Pinned gallery-dl, one invocation, merged video mode, no separate audio
  tracks/previews; ascending item order. Manifest uses upstream num/count,
  extension and parent shortcode. Require complete contiguous manifest and
  matching files, reject duplicate, missing, wrong-post, extra or partial
  items before sending. Gallery-dl count can include separate music items
  not emitted with audio disabled; those posts are conservatively rejected
  until real extraction data supports a more accurate completeness contract.
- Up to 20 items, JPEG/PNG (<=10 MiB, <=8M pixels, Telegram aspect/dimension
  limits), MP4 H.264 with AAC if audio present (<=50 MiB), aggregate 80 MiB.
  Full image decode, MP4 header/ffprobe metadata validation (not full video
  decode). No WebP conversion or album-video recompression in this release;
  Stage 10's Reels/individual-video flow remains unchanged.
- Disk >=2 GiB and host-visible RAM >=256 MiB at extraction admission,
  bounded directory scan and process group cancellation (not hard quota),
  timeout <=150s within existing media deadline. Temp files cleaned on
  completion/failure. Only allowlisted extensions, no symlinks or traversal.
- Fresh sends use Telegram FilePath streaming instead of buffering the whole
  album in Go memory. SendPhoto/SendVideo for single item, mixed sendMediaGroup
  for 2–10, split at 10 in original order. Only first chunk replies to source
  and has caption. One temporary status per noncached recipient, text also
  in private chats because existing widgets are video/TikTok photo-specific.
  Partial Telegram delivery cannot be rolled back; never cache incomplete
  sends or retry ambiguous failures.
- New additive instagram_post_caches table with ordered typed file IDs.
  Original media not persisted. Cache hits bypass workers; joined recipients
  use returned file IDs; one analytics event per request. No existing table
  migration beyond adding new table. /ops and /operations report effective
  flag, cache count, physical cache size, passive extractor results, latency.
- No production activation, no authorization, no change to other platforms.
  After verified source access, test owner first before public rollout.

## Tests

Local unit: canonical routing, full/partial manifest, real JPEG decoding,
401 classification, cleanup, mixed send type/order/splitting, single-video,
cache file IDs and no partial-send retry. CI uses existing disposable
PostgreSQL and real FFmpeg for synthetic photo/video/photo fan-out, cache,
analytics and cleanup. These tests do not establish Instagram availability.
