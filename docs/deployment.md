# Deployment and provisioning

The deployment workflows update existing Azure resources; they do not create an
Azure subscription, Static Web App, Container Apps environment, identity,
storage account, queue, App Registration, custom domain, or role assignments.
Provision those resources and configure GitHub before enabling the workflows.
No Azure deployment or DNS change is performed by this repository change.

## Required resources

1. **Azure Static Web App (Free)** for the `web/` PWA. Configure its custom
   domain and HTTPS certificate.
2. **Container Apps API** named `plattentests-api` (or set the workflow variable)
   with ingress enabled, port `8080`, Easy Auth configured, and a managed identity.
3. **Two Container Apps Jobs** using the worker image:
   - `plattentests-ingest`: scheduled every six hours, environment
     `WORKER_TASK=ingest`.
   - `plattentests-playlist`: event-driven on the `playlist-runs` Storage Queue,
     one message per execution, environment `WORKER_TASK=playlist`.
4. **Storage account** with separate `snapshots` and `runs` Blob containers and
   a `playlist-runs` Queue. Keep the existing Spotify token container private.
5. **Single-tenant Entra application registrations** for the PWA SPA and the API.
   Expose an API scope such as `api://<api-app-id>/playlist.create`; register
   the PWA custom-domain redirect URI as a SPA redirect URI. Configure the API's
   allowed audience to match the exposed API scope's audience.

Configure the API's CORS origin to the exact PWA origin (scheme and host, no
trailing slash). Easy Auth must allow the public GET routes and CORS `OPTIONS`
preflight while validating a supplied bearer token. The API itself rejects
playlist writes without the platform-injected principal and checks the owner
allow-list. Do not rely on the allow-list alone if Easy Auth is disabled.

## Identity and application settings

Assign managed identities and least-privilege data roles:

| Component | Required access |
| --- | --- |
| API | Blob Data Reader on `snapshots` and `runs`; Queue Data Message Sender on `playlist-runs` |
| Ingest job | Blob Data Contributor on `snapshots` |
| Playlist job | Blob Data Contributor on `snapshots` and `runs`; Queue Data Message Processor on `playlist-runs` |

Set these variables on the API Container App:

```text
AZ_ACCOUNT=<storage-account-name>
SNAPSHOT_CONTAINER=snapshots
RUNS_CONTAINER=runs
PLAYLIST_QUEUE=playlist-runs
PLAYLIST_ALLOWED_USERS=<owner UPN(s), comma-separated>
PWA_ORIGIN=https://<PWA custom host>
PORT=8080
```

Set these variables on the ingest job:

```text
WORKER_TASK=ingest
AZ_ACCOUNT=<storage-account-name>
SNAPSHOT_CONTAINER=snapshots
```

The playlist job additionally needs:

```text
WORKER_TASK=playlist
RUNS_CONTAINER=runs
PLAYLIST_QUEUE=playlist-runs
PLAYLIST_ID=<test playlist id>
PLAYLIST_ID_PROD=<production playlist id>
SPOTIFY_ID=<Spotify client id>
SPOTIFY_SECRET=<Spotify client secret>
AZ_CONTAINER=<private token container>
AZ_KEY=<existing token-storage key>
TOKEN_FILE=token.txt
```

Keep Spotify secrets and `AZ_KEY` in Container Apps secrets, not in GitHub
variables, source files, or PWA config. The existing token storage still uses
the account key; migrating that legacy path to managed identity is not part of
this change.

Set the PWA build variables in GitHub repository **Variables**:

| Variable | Value |
| --- | --- |
| `PWA_API_BASE_URL` | `https://<API custom host>` |
| `PWA_CLIENT_ID` | PWA SPA application client ID |
| `PWA_AUTHORITY` | `https://login.microsoftonline.com/<tenant-id>` |
| `PWA_API_SCOPE` | Exposed API scope, for example `api://<api-app-id>/playlist.create` |
| `PWA_REDIRECT_URI` | Optional; defaults to the PWA origin |
| `PWA_SNAPSHOT_BASE_URL` | Optional anonymous Blob container URL; leave empty to use API snapshot routes |

The build embeds only public client configuration (client ID, authority, API
scope, and endpoint URLs). It does not embed credentials or tokens.

## GitHub Actions

Required repository **Secrets**:

- `AZURE_STATIC_WEB_APPS_API_TOKEN`
- `PLATTENTESTS_REGISTRY_USERNAME`
- `PLATTENTESTS_REGISTRY_PASSWORD`
- `PLATTENTESTS_AZURE_CLIENT_ID`
- `PLATTENTESTS_AZURE_TENANT_ID`
- `PLATTENTESTS_AZURE_SUBSCRIPTION_ID`

The Azure deployment identity needs permission to update the existing API
Container App and the two Container Apps Jobs, plus permission to push the two
images to Docker Hub. Add repository **Variables** to override
`AZURE_RESOURCE_GROUP` (default `aca-plattentests`),
`PLATTENTESTS_API_APP_NAME` (default `plattentests-api`),
`PLATTENTESTS_PLAYLIST_JOB_NAME` (default `plattentests-playlist`), and
`PLATTENTESTS_INGEST_JOB_NAME` (default `plattentests-ingest`) if needed.

- `deploy-pwa.yml` builds `web/` and deploys to Static Web Apps when manually
  run from `main`. It fails early when required PWA variables are missing.
- `deploy-backend.yml` builds and pushes the API and worker images, then updates
  the existing Container App and Jobs when manually run from `main`.
- `lint.yml` runs Go lint plus the PWA Node tests and bundle build.
- `deploy-aca.yml` is now manual/PR-only and retained for legacy rollback; it no
  longer deploys the old web image automatically on `main`. The new deployment
  workflows are manual to avoid changing Azure resources merely because a PR is
  merged; run them only after the documented resources/settings exist.

The legacy Container App can remain online while the new resources are
provisioned and tested. After validating scheduled ingest, PWA sign-in, API
authorization, and one test playlist run, switch the custom domain to Static Web
Apps and then retire the legacy web deployment. Set `PWA_ORIGIN`,
`PWA_API_BASE_URL`, the Entra redirect URI, CORS origin, and domain routing to
the actual chosen hosts; this repo intentionally does not guess those names.

## Snapshot Blob access

The PWA can read snapshots through the API by leaving
`PWA_SNAPSHOT_BASE_URL` empty. If anonymous Blob reads are permitted and direct
delivery is desired, enable public blob access only for the `snapshots`
container and configure Blob CORS for the PWA origin (`GET`, `OPTIONS`, expose
`ETag`). Never make the `runs` or Spotify token containers public. If tenant
policy blocks anonymous Blob access, the API route is the supported fallback.
