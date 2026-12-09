import test from "node:test";
import assert from "node:assert/strict";
import { normalizeRecord, safeExternalURL, spotifyPlaylistURLs, weeklySelection } from "../js/records.js";

test("the source's editorial pick wins over a higher score without reordering input", () => {
  const records = [
    { band: "First", score: 10, recordName: "Top score" },
    { band: "Second", score: 8, recordName: "Editorial pick", isRecordOfTheWeek: true },
    { band: "Third", score: 9, recordName: "Another record" }
  ];
  const selection = weeklySelection(records);
  assert.equal(selection.featured, records[1]);
  assert.equal(selection.label, "Record of the week");
  assert.deepEqual(selection.records, [records[0], records[2], records[1]]);
  assert.equal(records[1].band, "Second");
});

test("older snapshots with no editorial marker get an honest fallback label", () => {
  const selection = weeklySelection([{ score: 6 }, { score: 8 }]);
  assert.equal(selection.featured.score, 8);
  assert.equal(selection.label, "Featured record");
  assert.equal(weeklySelection([]).featured, undefined);
});

test("archive records use real covers and tracks with the same renderer", () => {
  const record = normalizeRecord({
    Band: "Artist", Recordname: "Album", Image: "https://www.plattentests.de/cover/album.jpg",
    IsRecordOfTheWeek: true, Tracks: [{ Trackname: "Song", IsHighlight: true }]
  });
  assert.equal(record.image, "https://www.plattentests.de/cover/album.jpg");
  assert.equal(record.isRecordOfTheWeek, true);
  assert.deepEqual(record.tracks[0], { name: "Song", highlight: true, found: false });
});

test("cover and review links accept only HTTPS and Spotify IDs cannot inject URLs", () => {
  for (const value of ["javascript:alert(1)", "data:image/svg+xml,test", "http://example.test", "no image found"]) {
    assert.equal(safeExternalURL(value), "");
  }
  assert.equal(spotifyPlaylistURLs("https://example.test"), null);
  assert.equal(spotifyPlaylistURLs("../../evil?x=1"), null);
  assert.equal(spotifyPlaylistURLs(""), null);
  assert.deepEqual(spotifyPlaylistURLs("2Bc5TRdMTj6OHwt32x5T6Y"), {
    link: "https://open.spotify.com/playlist/2Bc5TRdMTj6OHwt32x5T6Y",
    embed: "https://open.spotify.com/embed/playlist/2Bc5TRdMTj6OHwt32x5T6Y?theme=0"
  });
});
