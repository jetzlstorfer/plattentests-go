# Plattentests.de - Highlights der Woche

[![Build and deploy to Azure Container Apps](https://github.com/jetzlstorfer/plattentests-go/actions/workflows/deploy-aca.yml/badge.svg)](https://github.com/jetzlstorfer/plattentests-go/actions/workflows/deploy-aca.yml)
[![CodeQL](https://github.com/jetzlstorfer/plattentests-go/actions/workflows/codeql.yml/badge.svg)](https://github.com/jetzlstorfer/plattentests-go/actions/workflows/codeql.yml)
[![Dependency Review](https://github.com/jetzlstorfer/plattentests-go/actions/workflows/dependency-review.yml/badge.svg)](https://github.com/jetzlstorfer/plattentests-go/actions/workflows/dependency-review.yml)


This project is a Go-based application for crawling and displaying music album reviews from Plattentests.de. It consists of multiple components, including a web crawler, playlist creator, token manager, and a modern web UI for browsing the data. The project is organized into separate directories for each component, with a clear structure for maintainability and scalability.

![Project Structure](./screenshots/screenshot-dark-mode.png)


## Requirements

- **Go 1.27.0** or later
- Environment variables configured in `.env` file (see `env` template)

## Project Layout

```
plattentests-go/
├── cmd/                    # Command-line applications
│   ├── crawler/           # Web crawler for fetching album reviews
│   │   └── main.go
│   ├── creator/           # Playlist creation functionality
│   │   ├── main.go
│   │   └── sanitize_test.go
│   └── token/             # Authentication token management
│       └── main.go
├── internal/              # Private application code
│   └── auth/             # Authentication logic
│       └── auth.go
├── webui/                # Web frontend
│   ├── main.go           # Web server
│   ├── Dockerfile        # Container image for web UI
│   ├── assets/           # Static web assets
│   │   └── css/          # Stylesheets
│   │       ├── modern.css
│   │       └── style.css
│   └── templates/        # HTML templates
│       ├── createPlaylist.tmpl
│       ├── playlist.tmpl
│       ├── records.tmpl
│       ├── search.tmpl
│       └── utils.tmpl
├── go.mod                # Go module definition
├── Makefile             # Build automation
├── LICENSE              # Project license
└── env                  # Environment configuration template
```

## Components

- **Crawler** (`cmd/crawler`): Fetches album reviews and data from Plattentests.de
- **Creator** (`cmd/creator`): Creates playlists based on crawled data with sanitization features
- **Token Manager** (`cmd/token`): Handles authentication tokens for external services
- **Web UI** (`webui`): Modern web interface for browsing and interacting with album data
- **Auth** (`internal/auth`): Internal authentication and authorization logic



## Authentication

The `/createPlaylist` endpoint is protected by **Azure AD Easy Auth** (Azure Container Apps
built-in authentication). The Azure platform validates the session before the request reaches the
container and injects the signed-in user's identity via the `X-MS-CLIENT-PRINCIPAL-NAME` header.
Requests without that header are rejected with HTTP 401.

See **[`docs/easy-auth-setup.md`](docs/easy-auth-setup.md)** for the full guide, including which manual steps are required (App Registration creation, GitHub secrets, etc.).



# Usage

💡 For your own convenience, make use of Codespaces or run it locally as devcontainer.

For Podman, start your Podman machine and set VS Code's **Dev Containers: Docker Path**
(`dev.containers.dockerPath`) to `podman`. Then run **Dev Containers: Rebuild and
Reopen in Container**.

The devcontainer does not bind-mount host credential files, so startup works on
Windows without a `HOME` environment variable or existing CLI credential files.
If needed, sign in inside the container with `gh auth login` and
`az login --use-device-code`. These CLI sign-ins must be repeated after a container
rebuild.

There is a `Makefile` with multiple targets to be used. 

- To create a token and store it in Azure:
    ```
    make token
    ```

- To run the project locally as Go binary:
    ```
    make run
    ```

- To run the web-frontend of the project (located in `./webui`):
    ```
    make run
    ```



