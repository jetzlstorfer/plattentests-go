import { PublicClientApplication, InteractionRequiredAuthError } from "@azure/msal-browser";

let client;
let ready;

async function getClient(config) {
  if (!config?.clientId || !config?.authority || !config?.apiScope) {
    throw new Error("Sign-in is not configured for this deployment.");
  }
  if (!ready) {
    client = new PublicClientApplication({
      auth: {
        clientId: config.clientId,
        authority: config.authority,
        redirectUri: config.redirectUri || location.origin,
        // The app routes with the fragment, so MSAL's hash-only navigation back
        // to the starting route would leave the response unprocessed.
        navigateToLoginRequestUrl: false
      },
      cache: {
        cacheLocation: "sessionStorage",
        storeAuthStateInCookie: false
      }
    });
    ready = client.initialize().then(async () => {
      const response = await client.handleRedirectPromise();
      const account = response?.account || client.getAllAccounts()[0] || null;
      if (account) client.setActiveAccount(account);
      return client;
    }).catch((error) => {
      client = undefined;
      ready = undefined;
      throw error;
    });
  }
  return ready;
}

export async function initialize(config) {
  const instance = await getClient(config);
  return instance.getActiveAccount();
}

export async function login(config) {
  const instance = await getClient(config);
  await instance.loginRedirect({ scopes: [config.apiScope] });
}

export async function acquireToken(config) {
  const instance = await getClient(config);
  const account = instance.getActiveAccount();
  if (!account) throw new Error("Sign in before creating a playlist.");
  try {
    const result = await instance.acquireTokenSilent({ account, scopes: [config.apiScope] });
    return result.accessToken;
  } catch (error) {
    if (!(error instanceof InteractionRequiredAuthError)) throw error;
    await instance.acquireTokenRedirect({ account, scopes: [config.apiScope] });
    return "";
  }
}

export async function logout(config) {
  const instance = await getClient(config);
  const account = instance.getActiveAccount();
  await instance.logoutRedirect({ account });
}
