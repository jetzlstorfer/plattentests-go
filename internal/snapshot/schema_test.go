package snapshot

import (
	"testing"
	"time"

	"github.com/jetzlstorfer/plattentests-go/cmd/crawler"
)

func TestNewMapsRecordsAndTracks(t *testing.T) {
	now := time.Date(2026, 12, 8, 13, 30, 0, 0, time.FixedZone("CET", 3600))
	value, err := New([]crawler.Record{{
		Band:       "  Artist ",
		Recordname: " Album ",
		Link:       "https://www.plattentests.de/rezi.php?show=123",
		Tracks: []crawler.Track{{
			Band:        "Artist",
			Trackname:   "Highlight",
			Tracklink:   "https://open.spotify.com/track/1",
			Found:       true,
			IsHighlight: true,
		}},
	}}, now)
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	if value.WeekID != "2026-W50" || value.SchemaVersion != SchemaVersion {
		t.Fatalf("snapshot metadata = (%q, %d), want (2026-W50, %d)", value.WeekID, value.SchemaVersion, SchemaVersion)
	}
	if value.GeneratedAt.Location() != time.UTC || !value.GeneratedAt.Equal(now) {
		t.Fatalf("GeneratedAt = %v, want UTC representation of %v", value.GeneratedAt, now)
	}
	record := value.Records[0]
	if record.ID != record.Link || record.Band != "Artist" || record.RecordName != "Album" {
		t.Fatalf("mapped record = %+v", record)
	}
	if len(record.Tracks) != 1 || record.Tracks[0].Name != "Highlight" || !record.Tracks[0].Found || !record.Tracks[0].IsHighlight {
		t.Fatalf("mapped tracks = %+v", record.Tracks)
	}
}

func TestSnapshotValidateRejectsInvalidRecords(t *testing.T) {
	now := time.Date(2026, 12, 8, 0, 0, 0, 0, time.UTC)
	valid := Snapshot{
		SchemaVersion:   SchemaVersion,
		WeekID:          "2026-W50",
		GeneratedAt:     now,
		SourceCrawledAt: now,
		Records: []Record{{
			ID:         "https://example.test/1",
			Link:       "https://example.test/1",
			Band:       "Artist",
			RecordName: "Album",
		}},
	}
	tests := []struct {
		name   string
		change func(*Snapshot)
	}{
		{
			name: "empty snapshot",
			change: func(value *Snapshot) {
				value.Records = nil
			},
		},
		{
			name: "missing artist",
			change: func(value *Snapshot) {
				value.Records[0].Band = ""
			},
		},
		{
			name: "duplicate id",
			change: func(value *Snapshot) {
				value.Records = append(value.Records, value.Records[0])
			},
		},
		{
			name: "negative revision",
			change: func(value *Snapshot) {
				value.Revision = -1
			},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			value := valid
			value.Records = append([]Record(nil), valid.Records...)
			test.change(&value)
			if err := value.Validate(); err == nil {
				t.Fatal("Validate() error = nil, want validation error")
			}
		})
	}
}

func TestCurrentPointerValidate(t *testing.T) {
	now := time.Date(2026, 12, 8, 0, 0, 0, 0, time.UTC)
	pointer := CurrentPointer{
		SchemaVersion:   SchemaVersion,
		Revision:        1,
		WeekID:          "2026-W50",
		GeneratedAt:     now,
		SourceCrawledAt: now,
		ETagOfData:      `"abc"`,
		DataPath:        "snapshots/weeks/2026-W50/1-abc.json",
		RecordCount:     1,
	}
	if err := pointer.Validate(); err != nil {
		t.Fatalf("valid pointer rejected: %v", err)
	}
	pointer.DataPath = "snapshots/../private/token.json"
	if err := pointer.Validate(); err == nil {
		t.Fatal("invalid data path accepted")
	}
}
