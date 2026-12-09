export function safeExternalURL(value) {
  try {
    const url = new URL(value);
    return url.protocol === "https:" ? url.href : "";
  } catch {
    return "";
  }
}

export function normalizeRecord(record) {
  return {
    band: record.band ?? record.Band ?? "",
    name: record.recordName ?? record.Recordname ?? "",
    link: record.link ?? record.Link ?? "",
    image: record.image ?? record.Image ?? "",
    score: record.score ?? record.Score,
    releaseDate: record.releaseDate ?? record.ReleaseDate ?? "",
    headline: record.headline ?? record.Headline ?? "",
    description: record.description ?? record.Description ?? "",
    isRecordOfTheWeek: record.isRecordOfTheWeek ?? record.IsRecordOfTheWeek ?? false,
    tracks: (record.tracks ?? record.Tracks ?? []).map((track) => ({
      name: track.name ?? track.trackname ?? track.Trackname ?? "",
      highlight: track.isHighlight ?? track.IsHighlight ?? false,
      found: track.found ?? track.Found ?? false
    }))
  };
}

export function weeklySelection(records) {
  const sorted = [...records].sort((a, b) => Number(normalizeRecord(b).score || 0) - Number(normalizeRecord(a).score || 0));
  const featured = sorted.find((record) => normalizeRecord(record).isRecordOfTheWeek) || sorted[0];
  return {
    featured,
    label: featured && normalizeRecord(featured).isRecordOfTheWeek ? "Record of the week" : "Featured record",
    records: sorted
  };
}

export function spotifyPlaylistURLs(id) {
  if (typeof id !== "string" || !/^[a-zA-Z0-9]{22}$/.test(id)) return null;
  return {
    link: `https://open.spotify.com/playlist/${id}`,
    embed: `https://open.spotify.com/embed/playlist/${id}?theme=0`
  };
}
