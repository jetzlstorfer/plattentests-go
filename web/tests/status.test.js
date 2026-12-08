import test from "node:test";
import assert from "node:assert/strict";
import { deriveStatus } from "../js/status.js";

const now = Date.parse("2026-12-08T12:00:00.000Z");

test("first use is not represented as a successful empty snapshot", () => {
  assert.equal(deriveStatus({ online: true, hasData: false, saved: false, now }).state, "missing");
  assert.equal(deriveStatus({ online: false, hasData: false, saved: false, now }).label, "Not available offline");
});

test("offline saved data stays available but does not claim freshness", () => {
  const result = deriveStatus({
    online: false,
    hasData: true,
    saved: true,
    verifiedAt: new Date(now).toISOString(),
    now
  });
  assert.deepEqual(result, { state: "offline", label: "Offline" });
});

test("only a recent successful check is up to date", () => {
  const recent = deriveStatus({
    online: true,
    hasData: true,
    saved: true,
    verifiedAt: new Date(now - 1000).toISOString(),
    now
  });
  const stale = deriveStatus({
    online: true,
    hasData: true,
    saved: true,
    verifiedAt: new Date(now - 25 * 60 * 60 * 1000).toISOString(),
    now
  });
  const failed = deriveStatus({
    online: true,
    hasData: true,
    saved: true,
    verifiedAt: new Date(now - 1000).toISOString(),
    error: true,
    now
  });
  assert.equal(recent.state, "current");
  assert.equal(stale.state, "outdated");
  assert.equal(failed.state, "attention");
});
