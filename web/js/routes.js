export const routes = ["highlights", "search", "playlist"];

export function routeFromHash(hash) {
  const candidate = String(hash || "").replace(/^#/, "");
  return routes.includes(candidate) ? candidate : "highlights";
}

// Entra returns redirect sign-in results in the URL fragment, which this app
// otherwise uses for routing.
export function isAuthRedirectHash(hash) {
  const params = new URLSearchParams(String(hash || "").replace(/^#\/?/, ""));
  return params.has("state") && (params.has("code") || params.has("error"));
}
