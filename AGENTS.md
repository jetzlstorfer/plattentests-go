# Agent Instructions

## Project summary

This Go 1.27 application crawls weekly highlights from Plattentests.de, matches
highlighted tracks on Spotify, and builds playlists. The phone-first PWA serves a
static shell and local snapshot; playlist processing is independent of the UI.

## Repository layout

```text
cmd/crawler/       Plattentests scraper and shared Record/Track types
cmd/creator/       Spotify search, matching, and playlist creation
cmd/api/           Stateless Gin JSON API
cmd/worker/        Scheduled ingestion and queue-driven playlist jobs
cmd/token/         Initial Spotify token CLI
internal/auth/     Spotify OAuth and existing private token persistence
internal/snapshot/ Versioned snapshot models and validation
internal/store/    Blob/Queue adapters and snapshot publisher
web/               Static PWA, IndexedDB, service worker, and build
webui/             Legacy app kept for rollback during infrastructure cut-over
```

## Build and test

```bash
go test ./...
go test ./cmd/creator/... -run TestSanitizeTrackname
make lint
make web-install
make web-test
make web-build
make run-api
make run-worker-ingest
make run-worker-playlist
make token
```

Run `gofmt` on Go changes. Start with the narrowest relevant tests, then run
`go test ./...` for cross-package changes. `web-build` writes deployable files
to ignored `web/dist/`.

## Data flow and invariants

- The PWA renders IndexedDB data before network sync. The service worker caches
  shell assets only; never cache API responses or private data.
- Snapshot payloads are validated and published as immutable revisioned blobs;
  update `snapshots/current.json` with ETag compare-and-swap only after the data
  blob is written.
- Plattentests responses are ISO-8859-1. Decode with
  `newDocumentFromPlattentestsResponse`; never parse the response body as UTF-8.
- Use `GetRecordsOfTheWeekSafe()` or its context-aware variant when errors can
  be surfaced. Do not publish empty or malformed crawls.
- Preserve deterministic ordering around concurrent fetches; crawler and creator
  fan-out use goroutines and `sync.WaitGroup`.
- Sanitize artist and track names separately before Spotify searches. Candidate
  tracks must match both artist and title; preserve `MISS` logging and not-found
  run summaries.
- Playlist work is submitted with a stable idempotency key and processed from
  Storage Queue. Use ETag conditions when claiming queued runs so duplicate
  deliveries cannot run Spotify concurrently.
- Easy Auth must validate bearer tokens on the API container. The API trusts
  platform-injected `X-MS-CLIENT-PRINCIPAL-ID` (preferred) or
  `X-MS-CLIENT-PRINCIPAL-NAME` for the owner allow-list; never expose the API
  without Easy Auth.
- Keep Spotify credentials and the existing token blob private and worker-side.
  Never commit `.env`, tokens, client secrets, or Azure keys.

## Configuration and delivery

Copy `env.sample` to `.env`; Make includes and exports it. Keep runtime settings
in the consuming package's envconfig struct. `PWA_*` settings are public browser
configuration and must not contain credentials.

`.github/workflows/lint.yml` runs Go lint and PWA tests/build. `infra/main.bicep`
provisions the API, jobs, identities, roles, storage containers, and Static Web
App; the PWA and backend deployment workflows only update those resources. See
`docs/deployment.md`. The old `webui` deployment is manual-only legacy code.
