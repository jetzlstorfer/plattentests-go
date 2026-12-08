# GitHub Copilot Instructions

## Project

This Go 1.27 application crawls Plattentests.de weekly album highlights, matches
their featured tracks on Spotify, and builds playlists. A static, phone-first
PWA uses a service-worker shell and IndexedDB snapshot so the UI opens without
waiting for the Go backend. `cmd/api` serves JSON; `cmd/worker` handles ingestion
and queued playlist jobs independently of the frontend.

## Commands

```bash
go test ./...
make lint
make web-install
make web-test
make web-build
make run-api
make run-worker-ingest
make run-worker-playlist
make token
```

Use `gofmt` for Go changes. Run targeted tests first, then `go test ./...` for
cross-package changes. `make web-build` writes static deployable output to
ignored `web/dist/`.

## Architecture

- `cmd/crawler` scrapes Plattentests and owns shared record/track types.
- `cmd/creator` searches Spotify, scores candidates, and updates the chosen
  playlist.
- `cmd/api` exposes current snapshot, archive search, and playlist-run APIs.
- `cmd/worker` publishes validated snapshots and consumes playlist requests.
- `internal/snapshot` defines versioned JSON; `internal/store` implements Blob
  and Queue access plus ETag-conditional publication.
- `internal/auth` and `cmd/token` retain the existing Spotify token flow.
- `web/` hosts the static PWA; `webui/` is legacy rollback code pending Azure
  resource and domain cut-over.

Playlist flow:

```text
PWA --MSAL bearer--> Easy Auth/API --Storage Queue--> worker
                                                  -> latest snapshot + Spotify
PWA <--run status/API-- Blob run state <-----------+
```

## Crawler and Spotify rules

- Plattentests serves ISO-8859-1. Decode via
  `newDocumentFromPlattentestsResponse` and `charset.NewReader`.
- Prefer `GetRecordsOfTheWeekSafe()` or its context-aware form; do not silently
  publish empty or malformed crawls.
- Preserve deterministic result ordering around concurrent fetches.
- Sanitize artist and track names separately before Spotify searches.
- A Spotify candidate must match both artist and title; preserve album ranking,
  not-found summaries, and `MISS` diagnostic logging.

## PWA and storage rules

- Render IndexedDB snapshot/run data before starting sync. Keep the saved copy
  visible if the network or storage refresh fails.
- Service worker caches versioned shell assets only; never cache `/api/` or
  personalized responses. Use the existing `web/staticwebapp.config.json`
  security headers and the `web/build.mjs` output contract.
- Store snapshot data in a unique revisioned blob, then switch the current
  pointer with ETag compare-and-swap. Never use device clocks to order snapshots.
- Persist a stable playlist idempotency key until the API accepts the operation.
  Claim run state with an ETag before starting Spotify work; acknowledge queue
  messages only after terminal run state is saved.
- Playlist creation is online-only and requires MSAL plus Easy Auth. Keep
  `PLAYLIST_ALLOWED_USERS` checks and the explicit production confirmation.
- Keep Spotify secrets and token blobs private and worker-side. Do not add
  offline write support or cache API responses.

## Configuration and deployment

Copy `env.sample` to `.env`; Make includes and exports it. Add Go runtime
settings to the package-local envconfig struct. `PWA_*` settings are public
configuration only; never place secrets or tokens in `web/config.js` or build
output.

`lint.yml` runs Go lint plus PWA Node tests/build. `infra/main.bicep` provisions
the API, jobs, identities, roles, storage containers, and Static Web App.
`deploy-pwa.yml` and `deploy-backend.yml` only update those resources; they do
not create Azure resources, role assignments, App Registrations, or DNS. Follow
`docs/architecture.md`, `docs/deployment.md`, and `docs/easy-auth-setup.md`.
`deploy-aca.yml` is manual-only legacy deployment.
