# Deployment and provisioning

`infra/main.bicep` provisions the PWA backend into an existing Container Apps
environment and storage account. The GitHub deployment workflows only roll new
code onto those resources; they never create Azure resources, role
assignments, App Registrations, or DNS records.

## Cost-efficient layout

| Component | Resource | Cost notes |
| --- | --- | --- |
| PWA | Static Web Apps **Free** (`swa-plattentests`) | Free tier; global static hosting and HTTPS. |
| API | Container App `plattentests-api`, 0.25 vCPU, scale 0-1 | Scales to zero; the PWA never waits for it to render. |
| Ingest | Scheduled job `plattentests-ingest` (every six hours) | Runs for seconds; within the Container Apps free grant. |
| Playlist | Queue-triggered job `plattentests-playlist` | Starts only when a run is queued. |
| Data | `snapshots` (anonymous blob read), `runs` (private), queue `playlist-runs` | Existing storage account. |
| Images | Public Docker Hub `jetzlstorfer/plattentests-{api,worker}` | No registry charge. |

Each component gets its own user-assigned managed identity with
least-privilege data roles:

| Identity | Access |
| --- | --- |
| `id-plattentests-api` | Blob Data Reader on `snapshots`; Blob Data Contributor on `runs` (it saves the queued run); Queue Data Message Sender on `playlist-runs` |
| `id-plattentests-ingest` | Blob Data Contributor on `snapshots` |
| `id-plattentests-playlist` | Blob Data Contributor on `snapshots` and `runs`; Queue Data Message Processor and Queue Data Reader (KEDA scaler) on `playlist-runs` |

## One-time prerequisites

These are not created by the template:

1. The Container Apps environment and storage account referenced by the
   `environmentName` and `storageAccountName` parameters. The storage account
   must allow anonymous blob access if the PWA reads snapshots directly.
2. The `plattentests-api` and `plattentests-pwa` Entra applications described
   in [Easy Auth setup](easy-auth-setup.md).
3. A Spotify token in the private token container (`make token`). The playlist
   job reads it with the storage account key, which the template copies into a
   Container Apps secret.

## Provision or update infrastructure

Create a parameters file outside the repository (it contains the Spotify client
secret) and deploy:

```bash
az deployment group create \
  --resource-group aca-plattentests \
  --name plattentests-pwa-backend \
  --template-file infra/main.bicep \
  --parameters @/path/outside/repo/params.json
```

| Parameter | Value |
| --- | --- |
| `apiImage`, `workerImage` | Current image tags; a redeploy resets the images to these values |
| `apiClientId` | Client ID of the `plattentests-api` application |
| `pwaOrigins` | JSON array of exact PWA origins without trailing slash, for example the custom domain and the default `*.azurestaticapps.net` host |
| `playlistAllowedUsers` | Comma-separated Entra object IDs (preferred) or principal names allowed to create playlists |
| `playlistIdTest`, `playlistIdProd` | Spotify playlist IDs (`PLAYLIST_ID`, `PLAYLIST_ID_PROD`) |
| `spotifyClientId`, `spotifyClientSecret` | Spotify app credentials (`SPOTIFY_ID`, `SPOTIFY_SECRET`) |
| `tokenContainer`, `tokenFile` | Private token blob location (`AZ_CONTAINER`, `TOKEN_FILE`) |
| `registryServer` | Optional private registry pulled with the managed identities; leave empty for Docker Hub |
| `customDomain` | Optional PWA custom domain; set only after its CNAME exists |

Find your object ID with `az ad signed-in-user show --query id -o tsv`.
Object IDs are immutable and match Easy Auth's `X-MS-CLIENT-PRINCIPAL-ID`
header; principal names differ by account type (for example Microsoft
account guests).

The outputs `apiBaseUrl`, `staticWebAppHost`, and `snapshotBaseUrl` feed the
PWA build variables below. Run the ingest job once after provisioning so the
PWA has data immediately:

```bash
az containerapp job start -g aca-plattentests -n plattentests-ingest
curl https://<storage-account>.blob.core.windows.net/snapshots/current.json
```

## GitHub configuration

Repository **Variables** for the PWA build (public values only):

| Variable | Value |
| --- | --- |
| `PWA_API_BASE_URL` | `apiBaseUrl` output |
| `PWA_SNAPSHOT_BASE_URL` | `snapshotBaseUrl` output; leave empty to read snapshots through the API |
| `PWA_SPOTIFY_PLAYLIST_ID` | Optional public Spotify playlist ID for the embedded preview; defaults to the existing weekly fan-project playlist (`2Bc5TRdMTj6OHwt32x5T6Y`). This does not change the worker's playlist targets. |
| `PWA_CLIENT_ID` | `plattentests-pwa` client ID |
| `PWA_AUTHORITY` | `https://login.microsoftonline.com/<tenant-id>` |
| `PWA_API_SCOPE` | `api://<api-client-id>/playlist.create` |
| `PWA_REDIRECT_URI` | Optional; defaults to the current PWA origin |

Repository **Secrets**:

| Secret | Purpose |
| --- | --- |
| `AZURE_STATIC_WEB_APPS_API_TOKEN` | `az staticwebapp secrets list -n swa-plattentests --query properties.apiKey -o tsv` |
| `PLATTENTESTS_REGISTRY_USERNAME`, `PLATTENTESTS_REGISTRY_PASSWORD` | Docker Hub push credentials |
| `PLATTENTESTS_AZURE_CLIENT_ID`, `PLATTENTESTS_AZURE_TENANT_ID`, `PLATTENTESTS_AZURE_SUBSCRIPTION_ID` | OIDC identity with Contributor on the resource group, federated for `refs/heads/main` |

Optional variables override `AZURE_RESOURCE_GROUP` (default
`aca-plattentests`), `PLATTENTESTS_API_APP_NAME`,
`PLATTENTESTS_PLAYLIST_JOB_NAME`, and `PLATTENTESTS_INGEST_JOB_NAME`.

## Workflows

- `deploy-pwa.yml` builds `web/` and deploys it to Static Web Apps on every push
  to `main`, including merged pull requests. It can also be run manually from
  `main` and fails early when a required PWA variable is missing.
- `deploy-backend.yml` is run manually from `main`. It pushes the API and worker
  images to Docker Hub, checks that both can be pulled anonymously, and then
  updates the API and both jobs.
  Docker Hub creates a repository on first push; if your account defaults to
  private repositories, make both public and rerun the workflow. Container Apps
  pulls them without registry credentials.
- `lint.yml` runs Go lint plus the PWA Node tests and bundle build.

The API and worker builders use Go 1.27.5, matching the minimum version in
`go.mod`. Go standard-library security fixes require rebuilding binaries:
after merging a compiler update, run `deploy-backend.yml` from `main` to
rebuild and redeploy the API and both worker jobs. Updating the source or
restarting existing images alone does not patch their compiled-in standard
library.

## Reconnect Spotify

If a playlist run reports that Spotify authorization expired or was revoked,
retrying will not restore the stored refresh token. In a trusted local
environment, configure `.env` with the Spotify client credentials and the
production `AZ_ACCOUNT`, `AZ_KEY`, `AZ_CONTAINER`, and `TOKEN_FILE` values.
The container and token file must match the playlist worker's configuration.
Run `make token`, open the printed Spotify authorization URL, and sign in as
the account that owns the target playlists. The callback saves the new token
locally and uploads it to the private token blob. Keep the local token and
credentials private. Then retry the playlist run; no backend redeployment is
needed to replace the token.

## Custom domain

1. Point a DNS-only (not proxied) `CNAME` for the PWA host at the
   `staticWebAppHost` output.
2. Add it to Static Web Apps, either with the `customDomain` parameter or
   `az staticwebapp hostname set -n swa-plattentests --hostname <host>`.
3. Ensure the origin is in `pwaOrigins` and registered as a SPA redirect URI
   (`https://<host>`, no trailing slash) on the `plattentests-pwa` application.

## Snapshot Blob access

With `PWA_SNAPSHOT_BASE_URL` set, the PWA reads `current.json` and the
immutable revision blobs anonymously, so it never waits for the API to scale
up. Blob CORS allows only `pwaOrigins`, and only the `snapshots` container is
public; `runs` and the token container stay private. Anonymous responses use an
old storage service version with unquoted ETags, so the PWA verifies revisions
by the pointer's revision rather than by comparing ETags. If tenant policy
blocks anonymous Blob access, leave `PWA_SNAPSHOT_BASE_URL` empty to use the
API's snapshot routes instead.
