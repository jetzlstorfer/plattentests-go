export function deriveStatus({
  online,
  hasData,
  saved,
  verifiedAt,
  syncing = false,
  error = false,
  storageError = false,
  now = Date.now(),
  freshnessMs = 24 * 60 * 60 * 1000
}) {
  if (syncing) return { state: "syncing", label: "Syncing" };
  if (!hasData) {
    return online
      ? { state: "missing", label: "First visit" }
      : { state: "missing", label: "Not available offline" };
  }
  if (!online) return { state: "offline", label: "Offline" };
  if (error) return { state: "attention", label: "Needs attention" };
  if (storageError || !saved) return { state: "attention", label: "Not saved offline" };
  const checkedAt = verifiedAt ? Date.parse(verifiedAt) : NaN;
  if (!Number.isFinite(checkedAt) || checkedAt > now) return { state: "attention", label: "Needs sync" };
  if (now - checkedAt <= freshnessMs) return { state: "current", label: "Up to date" };
  return { state: "outdated", label: "Outdated" };
}
