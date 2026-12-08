# Easy Auth and PWA sign-in

The static PWA uses MSAL.js for interactive sign-in and requests an access token
for the playlist API. Azure Container Apps Easy Auth validates that bearer token
before the API handler receives the request. The API checks the injected
`X-MS-CLIENT-PRINCIPAL-ID` (Entra object ID) or `X-MS-CLIENT-PRINCIPAL-NAME`
against `PLAYLIST_ALLOWED_USERS`. The UI itself and public snapshot/search reads
remain anonymous.

The API trusts this platform-injected identity header. Keep Easy Auth enabled on
the API Container App and do not route around it or expose the container through
another ingress. CORS is not an authentication mechanism.

## Entra application registrations

Use the same tenant for the PWA SPA and the API unless a separate identity
design is intentionally configured.

1. Register a single-tenant **API** application (`plattentests-api`). Under
   **Expose an API**, set the Application ID URI to `api://<api-client-id>`,
   add the delegated scope `playlist.create`, and set
   `requestedAccessTokenVersion` to `2` in the manifest.
2. Register a single-tenant **SPA** application (`plattentests-pwa`). Add a SPA
   redirect URI for every PWA origin, without a trailing slash, for example
   `https://<PWA-host>` and `https://<default-host>.azurestaticapps.net`; MSAL
   uses `location.origin` unless `PWA_REDIRECT_URI` is set. Grant delegated
   permission to the API scope. Admin consent may be required by tenant policy.
3. `infra/main.bicep` configures the API Container App's Microsoft identity
   provider with the v2.0 issuer and accepts both `api://<api-client-id>` and
   the bare client ID as audiences.
4. Require assignments or otherwise restrict who can sign in where supported;
   the application allow-list remains the final playlist authorization check.

Set the PWA build variables in GitHub repository **Variables**:

```text
PWA_CLIENT_ID=<SPA application client ID>
PWA_AUTHORITY=https://login.microsoftonline.com/<tenant ID>
PWA_API_SCOPE=api://<API application client ID>/playlist.create
PWA_REDIRECT_URI=https://<PWA-host>/
PWA_API_BASE_URL=https://<API-host>
```

`PWA_REDIRECT_URI` may be omitted to use the current PWA origin. These values
are public client configuration, not credentials. The app registration's SPA
redirect URI must exactly match the deployed origin/path.

The template sets these Container App environment variables from its
`pwaOrigins` and `playlistAllowedUsers` parameters:

```text
PWA_ORIGIN=https://<PWA-host>,https://<default-host>.azurestaticapps.net
PLAYLIST_ALLOWED_USERS=<object ID(s) or principal name(s), comma-separated>
```

Each CORS origin must be exact, without a trailing slash. Prefer object IDs in
the allow-list (`az ad signed-in-user show --query id -o tsv`): they are
immutable, while the principal name of a Microsoft account guest does not match
its email or guest UPN. See [`deployment.md`](deployment.md) for all API/worker
settings and required roles.

## Easy Auth behavior

Configure the API Container App with Easy Auth enabled and anonymous access
allowed for public GET routes and CORS preflight. A valid supplied bearer token
must still be validated and forwarded as the platform identity header. The API
returns 401 for a playlist write without that identity and 403 when the identity
is not in the allow-list. A signed-in but unauthorized user must not be able to
create either test or production runs.

The API returns JSON and never starts a browser login redirect. The PWA handles
sign-in, token acquisition, and token renewal through MSAL. Easy Auth must permit
unauthenticated `OPTIONS` preflight requests so browsers can send the
cross-origin `Authorization` header; the API CORS middleware allows only the
configured PWA origin.

Verify in a real browser that:

- the PWA obtains an API access token and redirects back to the configured SPA
  URI;
- an API request without a token reaches the app but cannot create a run;
- a valid token from an allow-listed identity creates a test run;
- an identity outside `PLAYLIST_ALLOWED_USERS` receives 403 and the API logs
  its rejected `principal_id`;
- a token with the wrong audience is rejected by Easy Auth;
- CORS preflight works without a token and no other origin is allowed.

Do not validate Easy Auth by opening its callback endpoint directly. It only
works as part of the corresponding sign-in flow.

## Legacy rollback app

The retained `webui` rollback deployment has its own Easy Auth setup from the
legacy `/createPlaylist` flow. It remains manual-only until the PWA custom
domain is cut over. Do not copy its cookie-based browser flow to the JSON API.
