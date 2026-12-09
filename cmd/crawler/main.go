package crawler

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/PuerkitoBio/goquery"
	"github.com/gin-gonic/gin"
	"golang.org/x/net/html/charset"
)

const plattentestsUrl = "https://www.plattentests.de/index.php"
const baseurl = "https://www.plattentests.de/"
const searchUrl = "https://www.plattentests.de/suche.php"

// maxSearchResults limits how many record pages we fetch for a single search
// query to avoid hammering Plattentests.de when a query matches a lot of
// reviews. The native search may return hundreds of matches.
const maxSearchResults = 25
const crawlRequestTimeout = 30 * time.Second

var releaseDatePattern = regexp.MustCompile(`\b([0-9]{2}\.[0-9]{2}\.[0-9]{4})\b`)
var releaseDateVoePattern = regexp.MustCompile(`VÖ:\s*([0-9]{2}\.[0-9]{2}\.[0-9]{4})`)
var plattentestsHTTPClient = &http.Client{Timeout: crawlRequestTimeout}

func newDocumentFromPlattentestsResponse(res *http.Response) (*goquery.Document, error) {
	decodedReader, err := charset.NewReader(res.Body, res.Header.Get("Content-Type"))
	if err != nil {
		return nil, err
	}
	return goquery.NewDocumentFromReader(decodedReader)
}

func extractReleaseDate(text string) string {
	if match := releaseDateVoePattern.FindStringSubmatch(text); len(match) == 2 {
		return match[1]
	}
	if match := releaseDatePattern.FindStringSubmatch(text); len(match) == 2 {
		return match[1]
	}
	return ""
}

// Record holds all information for a record
type Record struct {
	Image             string
	Band              string
	Recordname        string
	Link              string
	Score             int
	ReleaseDate       string
	ReleaseYear       string
	Tracks            []Track
	Headline          string
	Description       string
	IsRecordOfTheWeek bool
}

// HasFutureReleaseDate reports whether ReleaseDate is after today.
func (r Record) HasFutureReleaseDate() bool {
	releaseDate := strings.TrimSpace(r.ReleaseDate)
	if releaseDate == "" {
		return false
	}
	parsedReleaseDate, err := time.ParseInLocation("02.01.2006", releaseDate, time.Local)
	if err != nil {
		return false
	}

	now := time.Now().In(time.Local)
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.Local)
	releaseDay := time.Date(parsedReleaseDate.Year(), parsedReleaseDate.Month(), parsedReleaseDate.Day(), 0, 0, 0, 0, time.Local)
	return releaseDay.After(today)
}

// Track holds one highlight track for a record.
type Track struct {
	Band        string
	Trackname   string
	Tracklink   string
	Found       bool
	IsHighlight bool
}

// GetRecordsOfTheWeek return array of names for highlights of the week
func GetRecordsOfTheWeek() []Record {
	highlights, err := GetRecordsOfTheWeekSafe()
	if err != nil {
		slog.Error("failed to fetch records of the week", "error", err)
		return nil
	}
	return highlights
}

// GetRecordsOfTheWeekSafe returns records and propagates HTTP/parse errors to caller.
func GetRecordsOfTheWeekSafe() ([]Record, error) {
	return GetRecordsOfTheWeekSafeContext(context.Background())
}

// GetRecordsOfTheWeekSafeContext fetches the weekly highlights and honors ctx
// while requesting the index and individual record pages.
func GetRecordsOfTheWeekSafeContext(ctx context.Context) ([]Record, error) {
	return getRecordsOfTheWeekSafe(ctx, plattentestsUrl, baseurl)
}

func getRecordsOfTheWeekSafe(ctx context.Context, indexURL, recordBaseURL string) ([]Record, error) {
	// Request the HTML page.
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, indexURL, nil)
	if err != nil {
		return nil, fmt.Errorf("build highlights request: %w", err)
	}
	res, err := plattentestsHTTPClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("request highlights page: %w", err)
	}
	defer func() {
		if closeErr := res.Body.Close(); closeErr != nil {
			slog.Warn("failed closing highlights response body", "error", closeErr)
		}
	}()
	if res.StatusCode != 200 {
		return nil, fmt.Errorf("highlights page status: %d %s", res.StatusCode, res.Status)
	}

	// Plattentests uses ISO-8859-1; decode before parsing to preserve umlauts/special chars.
	doc, err := newDocumentFromPlattentestsResponse(res)
	if err != nil {
		return nil, fmt.Errorf("parse highlights page: %w", err)
	}
	// Find the review items
	newReviews := doc.Find(".neuerezis li")
	if newReviews.Length() == 0 {
		return nil, fmt.Errorf("parse highlights page: no weekly record entries found")
	}
	baseURL, err := url.Parse(recordBaseURL)
	if err != nil {
		return nil, fmt.Errorf("parse record base URL %q: %w", recordBaseURL, err)
	}
	recordOfTheWeekURL := ""
	if href, ok := doc.Find("div.adw h3 a").First().Attr("href"); ok {
		reviewURL, parseErr := url.Parse(strings.TrimSpace(href))
		if parseErr != nil {
			return nil, fmt.Errorf("parse record of the week link: %w", parseErr)
		}
		recordOfTheWeekURL = baseURL.ResolveReference(reviewURL).String()
	}

	var wg sync.WaitGroup
	wg.Add(newReviews.Length())
	records := make([]Record, newReviews.Length())

	var firstErr error
	var mu sync.Mutex

	newReviews.Each(func(i int, s *goquery.Selection) {
		go func(i int, s *goquery.Selection) {
			defer wg.Done()
			// For each item found, get the link
			link, ok := s.Find("a").Attr("href")
			if !ok || strings.TrimSpace(link) == "" {
				mu.Lock()
				if firstErr == nil {
					firstErr = fmt.Errorf("parse highlights page: entry %d has no record link", i)
				}
				mu.Unlock()
				return
			}
			recordURL, err := url.Parse(link)
			if err != nil {
				mu.Lock()
				if firstErr == nil {
					firstErr = fmt.Errorf("parse record link %q: %w", link, err)
				}
				mu.Unlock()
				return
			}
			resolvedURL := baseURL.ResolveReference(recordURL).String()
			record, err := getHighlightsByRecordLinkSafeContext(ctx, resolvedURL)
			if err != nil {
				mu.Lock()
				defer mu.Unlock()
				if firstErr == nil {
					firstErr = fmt.Errorf("fetch weekly entry %d: %w", i, err)
				}
				return
			}
			record.IsRecordOfTheWeek = resolvedURL == recordOfTheWeekURL
			records[i] = record
		}(i, s)
	})

	wg.Wait()
	if firstErr != nil {
		return nil, firstErr
	}

	sort.SliceStable(records, func(i, j int) bool {
		if records[i].Band != records[j].Band {
			return records[i].Band < records[j].Band
		}
		return records[i].Recordname < records[j].Recordname
	})

	return records, nil
}

// PrintRecordsOfTheWeek writes all records of the week as JSON.
func PrintRecordsOfTheWeek(c *gin.Context) {
	c.IndentedJSON(http.StatusOK, GetRecordsOfTheWeek())
}

// GetRecord writes one record selected by review id as JSON.
func GetRecord(c *gin.Context) {
	idParam := c.Param("id")
	id, err := strconv.Atoi(idParam)
	if err != nil {
		c.String(http.StatusBadRequest, "invalid record identifier")
		return
	}
	recordUrl := "rezi.php?show="
	recordLink := baseurl + recordUrl + strconv.Itoa(id)
	c.IndentedJSON(http.StatusOK, getHighlightsByRecordLink(recordLink))
}

// getting highlights of a particular record by recordLink
func getHighlightsByRecordLink(recordLink string) Record {
	record, err := getHighlightsByRecordLinkSafe(recordLink)
	if err != nil {
		slog.Error("failed to fetch record", "url", recordLink, "error", err)
		return Record{}
	}
	return record
}

func getHighlightsByRecordLinkSafe(recordLink string) (Record, error) {
	return getHighlightsByRecordLinkSafeContext(context.Background(), recordLink)
}

func getHighlightsByRecordLinkSafeContext(ctx context.Context, recordLink string) (Record, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, recordLink, nil)
	if err != nil {
		return Record{}, fmt.Errorf("build record request %s: %w", recordLink, err)
	}
	res, err := plattentestsHTTPClient.Do(req)
	if err != nil {
		return Record{}, fmt.Errorf("request record page %s: %w", recordLink, err)
	}
	defer func() {
		if closeErr := res.Body.Close(); closeErr != nil {
			slog.Warn("failed closing record response body", "error", closeErr)
		}
	}()
	if res.StatusCode != 200 {
		return Record{}, fmt.Errorf("record page status %s: %d %s", recordLink, res.StatusCode, res.Status)
	}

	// Plattentests uses ISO-8859-1; decode before parsing to preserve umlauts/special chars.
	doc, err := newDocumentFromPlattentestsResponse(res)
	if err != nil {
		return Record{}, fmt.Errorf("parse record page %s: %w", recordLink, err)
	}

	image := doc.Find(".headerbox img").First().AttrOr("src", "no image found")
	if image != "no image found" {
		image = baseurl + image
	}
	title := strings.TrimSpace(doc.Find("h1").Text())
	bandname, recordname, ok := strings.Cut(title, " - ")
	bandname = strings.TrimSpace(bandname)
	recordname = strings.TrimSpace(recordname)
	if !ok || bandname == "" || recordname == "" {
		return Record{}, fmt.Errorf("parse record page %s: malformed review title %q", recordLink, title)
	}
	releaseDate := extractReleaseDate(doc.Find("p").Text())
	releaseYear := ""
	if releaseDate != "" {
		releaseYear = strings.Split(releaseDate, ".")[2]
	}

	score, _ := strconv.Atoi(strings.Split(doc.Find("p.bewertung strong").First().Text(), "/")[0])

	// Extract headline and description - the content follows h2 headings
	// The layout changed from .rezitext class to regular paragraphs after h2
	var headline string
	var paragraphs []string
	doc.Find("h2").Each(func(i int, h2 *goquery.Selection) {
		if i == 0 {
			headline = strings.TrimSpace(h2.Text())
			// Get siblings after h2 that are paragraphs, until next h2/h3/h4
			h2.NextUntil("h2, h3, h4, hr").Each(func(j int, elem *goquery.Selection) {
				if goquery.NodeName(elem) == "p" {
					pText := strings.TrimSpace(elem.Text())
					// Skip very short paragraphs (metadata) and footer/nav text
					if len(pText) > 100 && !strings.Contains(pText, "Startseite") && !strings.Contains(pText, "Referenzen") {
						paragraphs = append(paragraphs, pText)
					}
				}
			})
		}
	})

	description := strings.Join(paragraphs, " ")

	var tracks []Track
	record := Record{
		Image:       image,
		Band:        bandname,
		Recordname:  recordname,
		Link:        recordLink,
		Score:       score,
		ReleaseDate: releaseDate,
		ReleaseYear: releaseYear,
		Tracks:      tracks,
		Headline:    headline,
		Description: description,
	}
	slog.Info("parsed album review", "artist", bandname, "album", recordname)
	highlightNames := make(map[string]bool)
	doc.Find("#rezihighlights li").Each(func(_ int, s *goquery.Selection) {
		trackname := strings.TrimSpace(s.Text())
		if trackname == "" || trackname == "-" {
			return
		}
		highlightNames[normalizeTrackName(trackname)] = true
	})

	doc.Find("#rezitracklist li").Each(func(i int, s *goquery.Selection) {
		trackname := strings.TrimSpace(s.Text())
		if trackname == "" || trackname == "-" {
			return
		}
		slog.Debug("parsed track", "track_number", i+1, "track", trackname)
		tracks = append(tracks, Track{
			Band:        bandname,
			Trackname:   trackname,
			IsHighlight: highlightNames[normalizeTrackName(trackname)],
		})
	})

	if len(tracks) == 0 {
		// Fall back to highlights when no full tracklist is available.
		doc.Find("#rezihighlights li").Each(func(i int, s *goquery.Selection) {
			trackname := strings.TrimSpace(s.Text())
			if trackname == "" || trackname == "-" {
				return
			}
			slog.Debug("parsed track", "track_number", i+1, "track", trackname)
			tracks = append(tracks, Track{
				Band:        bandname,
				Trackname:   trackname,
				IsHighlight: true,
			})
		})
	}
	record.Tracks = tracks
	return record, nil
}

func normalizeTrackName(track string) string {
	return strings.ToLower(strings.Join(strings.Fields(track), " "))
}

// GetRecordOfTheWeekBandName returns the band name of the current record of the week.
func GetRecordOfTheWeekBandName() string {
	band, err := GetRecordOfTheWeekBandNameSafe()
	if err != nil {
		slog.Error("failed to fetch record of the week", "error", err)
		return ""
	}
	return band
}

// GetRecordOfTheWeekBandNameSafe returns the band name of the current record of the week.
func GetRecordOfTheWeekBandNameSafe() (string, error) {
	// Request the HTML page.
	res, err := http.Get(plattentestsUrl)
	if err != nil {
		return "", fmt.Errorf("request highlights page: %w", err)
	}
	defer func() {
		if closeErr := res.Body.Close(); closeErr != nil {
			slog.Warn("failed closing record-of-the-week response body", "error", closeErr)
		}
	}()
	if res.StatusCode != 200 {
		return "", fmt.Errorf("highlights page status: %d %s", res.StatusCode, res.Status)
	}

	// Plattentests uses ISO-8859-1; decode before parsing to preserve umlauts/special chars.
	doc, err := newDocumentFromPlattentestsResponse(res)
	if err != nil {
		return "", fmt.Errorf("parse highlights page: %w", err)
	}

	return strings.Split(doc.Find("div.adw h3 a").Text(), " - ")[0], nil
}

// SearchResult represents a single hit from the Plattentests.de search page,
// pointing at an album review. It is the lightweight intermediate type we
// produce while parsing the search HTML, before fetching the full record.
type SearchResult struct {
	Title string // Display title from the link, e.g. "Radiohead - Kid A"
	Link  string // Absolute URL to the rezi.php page
}

// Search queries Plattentests.de for the given term and returns the matching
// album reviews as fully populated Records (band, title, score, tracks, …).
//
// The native search at https://www.plattentests.de/suche.php is a POST form
// that returns multiple result sections (Interpreten, Titel, Tracks,
// Referenzen, Autor, Specials, Forum). We only consider the album-review
// sections ("Interpreten" and "Titel") because the other sections either
// link to non-review pages or duplicate the review hits.
//
// Results are capped at maxSearchResults to limit load on Plattentests.de.
func Search(query string) []Record {
	return searchAt(searchUrl, query)
}

// searchAt is the testable variant of Search that allows pointing at a
// different (e.g. mocked) base URL.
func searchAt(endpoint, query string) []Record {
	query = strings.TrimSpace(query)
	if query == "" {
		return nil
	}

	// Resolve relative rezi.php links against the search endpoint so tests
	// (and any future deployment behind a different host) work correctly.
	base, err := url.Parse(endpoint)
	if err != nil {
		slog.Error("invalid search endpoint", "endpoint", endpoint, "error", err)
		return nil
	}

	form := url.Values{}
	form.Set("suche", query)
	form.Set("parameter", "all")

	res, err := http.PostForm(endpoint, form)
	if err != nil {
		slog.Error("search request failed", "error", err)
		return nil
	}
	defer func() {
		if closeErr := res.Body.Close(); closeErr != nil {
			slog.Warn("failed closing search response body", "error", closeErr)
		}
	}()
	if res.StatusCode != 200 {
		slog.Error("search returned unsuccessful status", "status_code", res.StatusCode, "status", res.Status)
		return nil
	}

	doc, err := newDocumentFromPlattentestsResponse(res)
	if err != nil {
		slog.Error("failed to parse search response", "error", err)
		return nil
	}

	hits := parseSearchResults(doc, base)
	if len(hits) > maxSearchResults {
		hits = hits[:maxSearchResults]
	}

	records := make([]Record, len(hits))
	var wg sync.WaitGroup
	wg.Add(len(hits))
	for i, hit := range hits {
		go func(i int, link string) {
			defer wg.Done()
			records[i] = getHighlightsByRecordLink(link)
		}(i, hit.Link)
	}
	wg.Wait()

	return records
}

// parseSearchResults extracts album-review hits from a parsed Plattentests.de
// search results page. It walks the h3 section headings inside the #suche
// container and only collects rezi.php links from the "Interpreten" and
// "Titel" sections; duplicates are removed (the same album can match both).
// Relative hrefs are resolved against base.
func parseSearchResults(doc *goquery.Document, base *url.URL) []SearchResult {
	var results []SearchResult
	seen := make(map[string]bool)

	doc.Find("#suche h3").Each(func(_ int, h *goquery.Selection) {
		text := h.Text()
		if !strings.Contains(text, "Interpreten") && !strings.Contains(text, "Titel") {
			return
		}
		// The matching <ul> is the next sibling element after the h3.
		h.NextFiltered("ul").Find("a").Each(func(_ int, a *goquery.Selection) {
			href, ok := a.Attr("href")
			if !ok {
				return
			}
			if !strings.HasPrefix(href, "rezi.php?show=") {
				return
			}
			if seen[href] {
				return
			}
			seen[href] = true

			absolute := href
			if base != nil {
				if u, err := base.Parse(href); err == nil {
					absolute = u.String()
				}
			}
			results = append(results, SearchResult{
				Title: strings.TrimSpace(a.Text()),
				Link:  absolute,
			})
		})
	})

	return results
}

// SearchRecords is a Gin handler that exposes Search as a JSON endpoint.
// It expects the search term in the "q" query parameter.
func SearchRecords(c *gin.Context) {
	query := c.Query("q")
	c.IndentedJSON(http.StatusOK, Search(query))
}
