# Architecture

The browser UI is a static, identity-free PWA. It does not wait for a Go
container, a crawler, or an authentication redirect to open:

```text
Static shell + IndexedDB snapshot -> render immediately
                 | online refresh
                 v
          Gin API -> Blob snapshots
              |
              +-> Storage Queue -> ACA playlist Job -> Spotify

ACA scheduled ingest Job -> Plattentests.de -> versioned Blob snapshot
```

## Browser and offline behavior

- Azure Static Web Apps hosts the shell, bundles, manifest, and service worker.
- The service worker caches only versioned application assets. It never caches
  API responses or snapshot data.
- IndexedDB holds the last validated weekly snapshot, check metadata, and the
  latest playlist run. The app renders these before starting background requests.
- Online sync checks the current snapshot pointer with `If-None-Match`, validates
  revisions and payload shape, then atomically saves the new data. A failed
  refresh keeps the last saved snapshot visible.
- Local search works offline. Archive search and playlist creation are online-only.
  Playlist creation requires MSAL sign-in and an API bearer token; production
  replacement always requires an explicit confirmation.
- First use requires a network connection. Browser storage may be evicted, and
  offline use cannot detect remote revocation.

The current freshness policy considers a successful shared-data check within
24 hours current. A recent crawl time and a successful device check are shown as
different facts.

## API and worker separation

`cmd/api` serves JSON only. Public snapshot and archive-search reads do not
perform ingestion. Archive search returns `502` when Plattentests.de cannot be
searched, so the PWA reports a failure instead of an empty result. Playlist
requests require an Easy Auth validated identity,
an allow-listed `PLAYLIST_ALLOWED_USERS` object ID or principal name, and an
`Idempotency-Key`. The API saves
the queued run and dispatch state before replying, allowing a retry with the
same key to recover a queue delivery that failed or whose response was lost.

`cmd/worker` has no frontend or HTTP dependency:

- `WORKER_TASK=ingest` crawls, validates, and publishes a new immutable snapshot.
- `WORKER_TASK=playlist` claims a queue run, refreshes the snapshot, creates the
  selected Spotify playlist, records the result, and acknowledges the message.
- A six-hour scheduled ACA Job runs ingestion. Each playlist job also refreshes
  the snapshot before using it.

Snapshot publication writes a unique revision first and then conditionally
updates `snapshots/current.json` with the prior ETag. Competing publishers cannot
roll the current pointer backwards. Playlist run state is stored in the separate
`RUNS_CONTAINER`.

## Azure boundaries

- The API and workers use managed identity for Blob Storage and Queue access.
- The API needs Blob read on the snapshot container, Blob write on the run
  container (it saves queued runs), and Queue message-send permission. The
  worker needs Blob write on snapshot/run containers and Queue processing
  permission.
- Spotify credentials and the existing token blob remain worker-only. They are
  never sent to the PWA or API.
- Easy Auth must remain enabled on the API container. The API trusts the
  platform-injected `X-MS-CLIENT-PRINCIPAL-ID` or `X-MS-CLIENT-PRINCIPAL-NAME`
  for the allow-list check; do not expose the container without Easy Auth.
- Public anonymous Blob reads are optional. If tenant policy prevents them, leave
  `PWA_SNAPSHOT_BASE_URL` empty; the PWA reads the public snapshot endpoints on
  the API instead. Keep the token container private in either configuration.

## Performance and known limits

Returning opens read IndexedDB and render without waiting on the API. The target
is a repeat open within one second on a mid-range phone; first use still needs
the network. This repository change does not constitute a measured Lighthouse
or real-device performance result. Background sync is best-effort and happens
on open, focus, reconnect, or an explicit sync action.

The playlist worker has a bounded execution time and queue visibility timeout.
If a run remains marked `running` beyond that limit, it is failed with a message
to check Spotify before retrying; the external Spotify side effect cannot be
made transactionally atomic with Blob Storage.

See [deployment](deployment.md) for Azure resources, settings, and release steps.
