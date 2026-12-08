package snapshot

import (
	"fmt"
	"strings"
	"time"

	"github.com/jetzlstorfer/plattentests-go/cmd/crawler"
)

// SchemaVersion is the snapshot and pointer schema version written by this build.
const SchemaVersion = 1

// Snapshot is an immutable, validated set of weekly records.
type Snapshot struct {
	SchemaVersion   int       `json:"schemaVersion"`
	Revision        int64     `json:"revision"`
	WeekID          string    `json:"weekId"`
	GeneratedAt     time.Time `json:"generatedAt"`
	SourceCrawledAt time.Time `json:"sourceCrawledAt"`
	Records         []Record  `json:"records"`
}

// Record is one reviewed album in a snapshot.
type Record struct {
	ID                string  `json:"id"`
	Image             string  `json:"image"`
	Band              string  `json:"band"`
	RecordName        string  `json:"recordName"`
	Link              string  `json:"link"`
	Score             int     `json:"score"`
	ReleaseDate       string  `json:"releaseDate"`
	ReleaseYear       string  `json:"releaseYear"`
	Tracks            []Track `json:"tracks"`
	Headline          string  `json:"headline"`
	Description       string  `json:"description"`
	IsRecordOfTheWeek bool    `json:"isRecordOfTheWeek"`
}

// Track is a track listed for a record.
type Track struct {
	Band        string `json:"band"`
	Name        string `json:"name"`
	TrackLink   string `json:"trackLink"`
	Found       bool   `json:"found"`
	IsHighlight bool   `json:"isHighlight"`
}

// CurrentPointer identifies the snapshot blob that clients should load.
type CurrentPointer struct {
	SchemaVersion   int       `json:"schemaVersion"`
	Revision        int64     `json:"revision"`
	WeekID          string    `json:"weekId"`
	GeneratedAt     time.Time `json:"generatedAt"`
	SourceCrawledAt time.Time `json:"sourceCrawledAt"`
	ETagOfData      string    `json:"etagOfData"`
	DataPath        string    `json:"dataPath"`
	RecordCount     int       `json:"recordCount"`
}

// New converts crawled records into a validated snapshot.
func New(records []crawler.Record, generatedAt time.Time) (Snapshot, error) {
	year, week := generatedAt.UTC().ISOWeek()
	snapshot := Snapshot{
		SchemaVersion:   SchemaVersion,
		WeekID:          fmt.Sprintf("%04d-W%02d", year, week),
		GeneratedAt:     generatedAt.UTC(),
		SourceCrawledAt: generatedAt.UTC(),
		Records:         make([]Record, len(records)),
	}
	for i, source := range records {
		record := Record{
			ID:                strings.TrimSpace(source.Link),
			Image:             source.Image,
			Band:              strings.TrimSpace(source.Band),
			RecordName:        strings.TrimSpace(source.Recordname),
			Link:              strings.TrimSpace(source.Link),
			Score:             source.Score,
			ReleaseDate:       source.ReleaseDate,
			ReleaseYear:       source.ReleaseYear,
			Headline:          source.Headline,
			Description:       source.Description,
			IsRecordOfTheWeek: source.IsRecordOfTheWeek,
			Tracks:            make([]Track, len(source.Tracks)),
		}
		for trackIndex, sourceTrack := range source.Tracks {
			record.Tracks[trackIndex] = Track{
				Band:        sourceTrack.Band,
				Name:        sourceTrack.Trackname,
				TrackLink:   sourceTrack.Tracklink,
				Found:       sourceTrack.Found,
				IsHighlight: sourceTrack.IsHighlight,
			}
		}
		snapshot.Records[i] = record
	}
	if err := snapshot.Validate(); err != nil {
		return Snapshot{}, err
	}
	return snapshot, nil
}

// Validate reports whether the snapshot is safe to publish.
func (s Snapshot) Validate() error {
	if s.SchemaVersion != SchemaVersion {
		return fmt.Errorf("unsupported snapshot schema version %d", s.SchemaVersion)
	}
	if s.Revision < 0 {
		return fmt.Errorf("snapshot revision must not be negative")
	}
	if strings.TrimSpace(s.WeekID) == "" {
		return fmt.Errorf("snapshot weekId is required")
	}
	if s.GeneratedAt.IsZero() || s.SourceCrawledAt.IsZero() {
		return fmt.Errorf("snapshot timestamps are required")
	}
	if len(s.Records) == 0 {
		return fmt.Errorf("snapshot must contain at least one record")
	}

	seen := make(map[string]struct{}, len(s.Records))
	for i, record := range s.Records {
		if strings.TrimSpace(record.ID) == "" || strings.TrimSpace(record.Link) == "" {
			return fmt.Errorf("record %d must have an id and link", i)
		}
		if strings.TrimSpace(record.Band) == "" || strings.TrimSpace(record.RecordName) == "" {
			return fmt.Errorf("record %d must have a band and recordName", i)
		}
		if _, exists := seen[record.ID]; exists {
			return fmt.Errorf("duplicate record id %q", record.ID)
		}
		seen[record.ID] = struct{}{}
		for trackIndex, track := range record.Tracks {
			if strings.TrimSpace(track.Name) == "" {
				return fmt.Errorf("record %d track %d must have a name", i, trackIndex)
			}
		}
	}
	return nil
}

// ToCrawlerRecords converts the snapshot back into crawler records.
func (s Snapshot) ToCrawlerRecords() []crawler.Record {
	records := make([]crawler.Record, len(s.Records))
	for i, source := range s.Records {
		record := crawler.Record{
			Image:             source.Image,
			Band:              source.Band,
			Recordname:        source.RecordName,
			Link:              source.Link,
			Score:             source.Score,
			ReleaseDate:       source.ReleaseDate,
			ReleaseYear:       source.ReleaseYear,
			Headline:          source.Headline,
			Description:       source.Description,
			IsRecordOfTheWeek: source.IsRecordOfTheWeek,
			Tracks:            make([]crawler.Track, len(source.Tracks)),
		}
		for trackIndex, sourceTrack := range source.Tracks {
			record.Tracks[trackIndex] = crawler.Track{
				Band:        sourceTrack.Band,
				Trackname:   sourceTrack.Name,
				Tracklink:   sourceTrack.TrackLink,
				Found:       sourceTrack.Found,
				IsHighlight: sourceTrack.IsHighlight,
			}
		}
		records[i] = record
	}
	return records
}

// Validate reports whether the pointer references a well-formed snapshot.
func (p CurrentPointer) Validate() error {
	if p.SchemaVersion != SchemaVersion {
		return fmt.Errorf("unsupported pointer schema version %d", p.SchemaVersion)
	}
	if p.Revision < 1 {
		return fmt.Errorf("pointer revision must be positive")
	}
	if strings.TrimSpace(p.WeekID) == "" || p.GeneratedAt.IsZero() || p.SourceCrawledAt.IsZero() {
		return fmt.Errorf("pointer weekId and timestamps are required")
	}
	if strings.TrimSpace(p.ETagOfData) == "" {
		return fmt.Errorf("pointer etagOfData is required")
	}
	if !strings.HasPrefix(p.DataPath, "snapshots/weeks/") || strings.Contains(p.DataPath, "..") {
		return fmt.Errorf("pointer dataPath is invalid")
	}
	if p.RecordCount < 1 {
		return fmt.Errorf("pointer recordCount must be positive")
	}
	return nil
}
