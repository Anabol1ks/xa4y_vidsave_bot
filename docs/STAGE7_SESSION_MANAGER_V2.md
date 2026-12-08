# Stage 7 — session manager v2 (draft)

## Scope
Distinguish local session provisioning from remote authentication. A file with
correct metadata is unchecked, not authenticated. No credentials in logs, chat,
the repository or operational responses. Keep existing owner-only source
restrictions, public-first flow and fail-closed access-denial handling.

## Provider evaluation (2026-12-08)
- TikTok Login Kit: supported OAuth authorization/refresh for approved scopes.
  Display API returns metadata and share/embed URLs, not a general media downloader.
- TikTok Data Portability API: authorized export of the account owner's posts,
  including media download links; EEA/UK eligibility and app approval required.
- TikTok's native save function respects creator download settings.
- Instagram API with Instagram Login: professional accounts, approved scopes.
  For personal accounts prefer official account settings/export or owner login
  in an ordinary browser. Do not equate browser cookies with OAuth tokens.
- Existing yt-dlp/gallery-dl public extraction remains unchanged.

References:
https://developers.tiktok.com/docs/en/login-kit-overview
https://developers.tiktok.com/docs/en/display-api-get-started
https://developers.tiktok.com/docs/en/data-portability-data-types
https://developers.tiktok.com/products/data-portability-api/
https://support.tiktok.com/en/using-tiktok/exploring-videos/video-downloads/

## Lifecycle
- missing_or_invalid: local provisioning check failed.
- unchecked: local file present; no claim about remote account.
- active: only after successful supported account identity/authorization check.
- expired / reauth_required: explicit provider signal; owner reauthorizes through
  the provider's normal login or supported OAuth flow.
- restricted / checkpoint: stop and notify; do not retry access denial,
  anti-bot challenges, private/age/region restrictions or rate limits.
- transient_error: service/network error; not evidence of invalid credentials.

Provider-specific supported authorization checks are separate from extraction.
Store only sanitized state and timestamps in operational metrics. Use official
token refresh where supported; no background password-based browser login.
Keep secrets in an owner-controlled restricted store; isolate provider sessions.
Do not publish authenticated results into shared caches.

## Acceptance
1. Local provisioning status visible even with pilot disabled (first change).
2. Unit tests use synthetic files, never actual credentials.
3. Supported account verification and reauthorization flow independently tested.
4. Only permitted media and permitted access methods; anonymous success never
   requires authorization. Access-denied tests must remain fail closed.
5. Existing public download regression tests pass. Production rollout remains
   disabled until these conditions are met.
