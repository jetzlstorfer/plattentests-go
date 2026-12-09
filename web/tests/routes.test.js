import test from "node:test";
import assert from "node:assert/strict";
import { isAuthRedirectHash, routeFromHash } from "../js/routes.js";

test("known routes are selected from the hash", () => {
  assert.equal(routeFromHash("#playlist"), "playlist");
  assert.equal(routeFromHash("#search"), "search");
  assert.equal(routeFromHash("#record?id=https%3A%2F%2Fwww.plattentests.de%2Frezi.php%3Fshow%3D1"), "record");
  assert.equal(routeFromHash(""), "highlights");
  assert.equal(routeFromHash("#code=abc&state=xyz"), "highlights");
});

test("Entra redirect responses are recognized in the fragment", () => {
  assert.equal(isAuthRedirectHash("#code=abc&client_info=def&state=xyz&session_state=s"), true);
  assert.equal(isAuthRedirectHash("#error=access_denied&error_description=nope&state=xyz"), true);
  assert.equal(isAuthRedirectHash("#playlist"), false);
  assert.equal(isAuthRedirectHash("#code=abc"), false);
  assert.equal(isAuthRedirectHash(""), false);
});
