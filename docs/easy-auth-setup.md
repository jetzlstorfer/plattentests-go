# Easy Auth and PWA sign-in

The static PWA uses MSAL.js for interactive sign-in and requests an access token
for the playlist API. Azure Container Apps Easy Auth validates that bearer token
before the API handler receives the request. The API reads the injected
`X-MS-CLIENT-PRINCIPAL-NAME` and checks it against `PLAYLIST_ALLOWED_USERS`.
The UI itself and public snapshot/search reads remain anonymous.

The API trusts this platform-injected identity header. Keep Easy Auth enabled on
the API Container App and do not route around it or expose the container through
another ingress. CORS is not an authentication mechanism.

## Entra application registrations

Use the same tenant for the PWA SPA and the API unless a separate identity
design is intentionally configured.

1. Register a single-tenant **API** application. Under **Expose an API**, set an
   Application ID URI (for example `api://<api-client-id>`) and add a delegated
   scope such as `playlist.create`.
2. Register a single-tenant **SPA** application. Add the PWA origin's redirect
   URI, for example `https://<PWA-host>/`. Grant delegated permission to the
   API scope. Admin consent may be required by tenant policy.
3. Configure the API Container App's Microsoft identity provider to validate
   access tokens for the API audience. Include the Application ID URI/client ID
   as accepted audiences as appropriate for the selected token version.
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

Set these Container App environment variables:

```text
PWA_ORIGIN=https://<PWA-host>
PLAYLIST_ALLOWED_USERS=<owner UPN(s), comma-separated>
```

The CORS origin must be the exact PWA origin, without a trailing slash. See
[`deployment.md`](deployment.md) for all API/worker settings and required roles.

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
- a valid token produces the expected `X-MS-CLIENT-PRINCIPAL-NAME`;
- an identity outside `PLAYLIST_ALLOWED_USERS` receives 403;
- a token with the wrong audience is rejected by Easy Auth;
- CORS preflight works without a token and no other origin is allowed.

Do not validate Easy Auth by opening its callback endpoint directly. It only
works as part of the corresponding sign-in flow.

## Legacy rollback app

The retained `webui` rollback deployment has its own Easy Auth setup from the
legacy `/createPlaylist` flow. It remains manual-only until the PWA custom
domain is cut over. Do not copy its cookie-based browser flow to the JSON API.
