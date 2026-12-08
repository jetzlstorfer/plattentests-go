# Plattentests.de Weekly Highlights

[![PWA and Go checks](https://github.com/jetzlstorfer/plattentests-go/actions/workflows/lint.yml/badge.svg)](https://github.com/jetzlstorfer/plattentests-go/actions/workflows/lint.yml)
[![CodeQL](https://github.com/jetzlstorfer/plattentests-go/actions/workflows/codeql.yml/badge.svg)](https://github.com/jetzlstorfer/plattentests-go/actions/workflows/codeql.yml)
[![Dependency Review](https://github.com/jetzlstorfer/plattentests-go/actions/workflows/dependency-review.yml/badge.svg)](https://github.com/jetzlstorfer/plattentests-go/actions/workflows/dependency-review.yml)

This Go application crawls weekly album highlights from Plattentests.de, finds
their highlighted tracks on Spotify, and builds playlists. The phone-first PWA
renders the last validated weekly snapshot from IndexedDB immediately, including
offline. An independent API and queue-triggered worker handle playlist requests;
the static UI does not depend on a running Go container to open.

## Components

```text
cmd/crawler/       Plattentests scraper and shared Record/Track types
cmd/creator/       Spotify search, matching, and playlist updates
cmd/api/           JSON API for snapshots, archive search, and playlist runs
cmd/worker/        Scheduled ingestion and queue-driven playlist processing
cmd/token/         Initial Spotify token CLI
internal/auth/     Spotify OAuth and existing private token persistence
internal/snapshot/ Versioned snapshot schema and validation
internal/store/    Azure Blob/Queue adapters and snapshot publication
web/               Static PWA, service worker, IndexedDB, MSAL sign-in
webui/             Legacy server retained for rollback during cut-over
```

## Local development

Requirements: Go 1.27+, Node.js 22+, and `.env` copied from `env.sample`.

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

`make run-api` and worker commands need Azure/Spotify configuration from `.env`.
The PWA build places deployable static files in `web/dist/`; its browser config
is generated from `PWA_*` environment variables. Do not commit `.env`, Spotify
credentials, Azure keys, or OAuth tokens.

The devcontainer uses Go 1.27 and includes the Azure CLI and GitHub CLI. To use
it, open the repository in VS Code and choose **Dev Containers: Reopen in
Container**. Container CLI sign-ins are not carried across rebuilds; use
`gh auth login` and `az login --use-device-code` when needed.

## Authentication and deployment

Playlist creation is available only online, after MSAL sign-in and an API bearer
token validated by Azure Container Apps Easy Auth. The API additionally checks
the authenticated principal against `PLAYLIST_ALLOWED_USERS`. Spotify secrets
and tokens remain worker-side.

See [architecture](docs/architecture.md), [deployment and provisioning](docs/deployment.md),
and [Easy Auth setup](docs/easy-auth-setup.md). Deploy workflows update
pre-provisioned resources and require the GitHub secrets and variables in the
deployment guide. Azure resources and DNS are not created or changed by CI.
