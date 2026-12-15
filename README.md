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
docs/legacy/       Screenshots of the retired server-rendered web UI
```

## Local development

Requirements: Go 1.27.5+, Node.js 22+, and `.env` copied from `env.sample`.

```bash
go test ./...
make lint
make web-install
make web-test
make web-build
make run-ui
make run-api
make run-worker-ingest
make run-worker-playlist
make token
```

`make run-api` and worker commands need Azure/Spotify configuration from `.env`.
The PWA build places deployable static files in `web/dist/`; its browser config
is generated from `PWA_*` environment variables. Do not commit `.env`, Spotify
credentials, Azure keys, or OAuth tokens.

After `make web-install`, run `make run-ui` to build and serve the UI at
http://127.0.0.1:5173. Stop with Ctrl+C; restart the command after UI changes.
The static server does not start or proxy the API. Set `PWA_API_BASE_URL` and
`PWA_SNAPSHOT_BASE_URL` in `.env` to connect to a configured backend.

The devcontainer installs Go 1.27.5 and Node.js 22 (including npm) using the Go
and Node Features, and includes the Azure CLI and GitHub CLI.
To use it, open the repository in VS Code and choose
**Dev Containers: Reopen in Container**. Rebuild an existing devcontainer to
apply these tools. If `npm` is not found, run **Dev Containers: Rebuild Container**,
then run `make web-install` and `make run-ui` in a new container terminal.
Container CLI sign-ins are not carried across rebuilds; use
`gh auth login` and `az login --use-device-code` when needed.

The devcontainer keeps `web/node_modules/` and `web/dist/` in container-managed
Linux volumes, owned by the container user. This avoids npm `chmod` and build
permission errors on Windows/WSL bind mounts with Podman. Rebuild the container
to apply the mounts, then run `make web-install` and `make run-ui` again.
Do not run npm with `sudo`; the setup command only uses it to set volume ownership.

Go 1.27.5 fixes the standard-library vulnerabilities reported in
GO-2026-7037, GO-2026-7038, GO-2026-7039, GO-2026-7049, GO-2026-7051, and
GO-2026-7052. Verify the compiler with `go version` and scan all packages and
tests with `go run golang.org/x/vuln/cmd/govulncheck@latest -test ./...`.
Keep the minimum Go version, container builders, and devcontainer Go Feature
version aligned when applying future Go security updates.

## Authentication and deployment

Playlist creation is available only online, after MSAL sign-in and an API bearer
token validated by Azure Container Apps Easy Auth. The API additionally checks
the authenticated principal against `PLAYLIST_ALLOWED_USERS`. Spotify secrets
and tokens remain worker-side.

See [architecture](docs/architecture.md), [deployment and provisioning](docs/deployment.md),
and [Easy Auth setup](docs/easy-auth-setup.md). `infra/main.bicep` provisions the
Azure resources; the deploy workflows only roll code onto them. DNS is not
changed by CI.
