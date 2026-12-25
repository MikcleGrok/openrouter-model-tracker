package sources

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"sort"
	"strconv"

	"github.com/sboborikin/openrouter-model-tracker/internal/httpcache"
)

// ArenaURL is the first page of the text arena's overall leaderboard in
// lmarena-ai/leaderboard-dataset, the dataset Arena publishes itself (CC BY
// 4.0), read through the Hugging Face dataset server. The arena.ai pages answer
// automated clients with an anti-bot challenge and are deliberately not read.
// text_style_control is the board arena.ai shows by default.
var ArenaURL = "https://datasets-server.huggingface.co/filter?dataset=lmarena-ai%2Fleaderboard-dataset&config=text_style_control&split=latest&where=%22category%22%3D%27overall%27&length=100"

// ArenaDatasetURL is the page a reader is sent to for an Arena number.
const ArenaDatasetURL = "https://huggingface.co/datasets/lmarena-ai/leaderboard-dataset"

// MetricArenaElo is the Bradley-Terry rating the text arena publishes
// (roughly 950–1550). It is a crowd preference score, not a test on real
// pull requests: it is never comparable with MetricSWEBenchVerified and never
// shares a column with it.
const MetricArenaElo = "LMArena Elo"

// arenaMaxRows bounds the pagination; the overall board has a few hundred rows.
const arenaMaxRows = 5000

type arenaEntry struct {
	ModelName    string  `json:"model_name"`
	Organization string  `json:"organization"`
	License      string  `json:"license"`
	Rating       float64 `json:"rating"`
	PublishDate  string  `json:"leaderboard_publish_date"`
}

type arenaPage struct {
	Rows []struct {
		Row arenaEntry `json:"row"`
	} `json:"rows"`
	Total   int  `json:"num_rows_total"`
	Partial bool `json:"partial"`
}

// arenaEntries reads every page of the leaderboard. A partial result is an
// error: the orchestrator then keeps the snapshot, which is strictly better
// than a silently truncated table.
func arenaEntries(ctx context.Context, c *httpcache.Client) ([]arenaEntry, error) {
	var entries []arenaEntry
	for {
		pageURL, err := arenaPageURL(len(entries))
		if err != nil {
			return nil, err
		}
		body, err := c.Get(ctx, pageURL)
		if err != nil {
			return nil, fmt.Errorf("fetch: %w", err)
		}
		var page arenaPage
		if err := json.Unmarshal(body, &page); err != nil {
			return nil, fmt.Errorf("%s: decode rows: %w", pageURL, err)
		}
		if page.Partial || len(page.Rows) == 0 || page.Total > arenaMaxRows {
			return nil, fmt.Errorf("%s: unusable page: partial=%t rows=%d total=%d", pageURL, page.Partial, len(page.Rows), page.Total)
		}
		for _, r := range page.Rows {
			entries = append(entries, r.Row)
		}
		if len(entries) >= page.Total {
			return entries, nil
		}
	}
}

// arenaPageURL leaves the first page as ArenaURL itself: the freshness stamp is
// looked up under that exact URL.
func arenaPageURL(offset int) (string, error) {
	if offset == 0 {
		return ArenaURL, nil
	}
	u, err := url.Parse(ArenaURL)
	if err != nil {
		return "", fmt.Errorf("parse %s: %w", ArenaURL, err)
	}
	q := u.Query()
	q.Set("offset", strconv.Itoa(offset))
	u.RawQuery = q.Encode()
	return u.String(), nil
}

// FetchArenaElo returns one row per tracked slug present on the text arena
// leaderboard. names maps a slug to the exact model_name the dataset uses, e.g.
// "Claude Opus 5 (High)"; matching is an exact map lookup and never a guess,
// exactly as for the two SWE-bench sources. A name the board lists twice is
// ambiguous and does not rank.
//
// Value is the raw Elo rating. Rescaling it onto the 0–100 range the ranking
// formula is tuned for happens in internal/model, once the whole set is
// known — min-max needs every value at once, and the snapshot must keep the
// raw number so the provenance stays readable.
func FetchArenaElo(ctx context.Context, c *httpcache.Client, names map[string]string) ([]ScoreRow, error) {
	entries, err := arenaEntries(ctx, c)
	if err != nil {
		return nil, fmt.Errorf("arena: %w", err)
	}

	byName := make(map[string]arenaEntry, len(entries))
	listed := make(map[string]int, len(entries))
	for _, e := range entries {
		byName[e.ModelName] = e
		listed[e.ModelName]++
	}
	keyOwners := make(map[string]int, len(names))
	for _, key := range names {
		if key != "" {
			keyOwners[key]++
		}
	}

	out := make([]ScoreRow, 0, len(names))
	for slug, key := range names {
		e, ok := byName[key]
		if !ok {
			continue // tracked, but not on this leaderboard: report.go tells the human
		}
		out = append(out, ScoreRow{
			Slug:               slug,
			SourceFamily:       "arena",
			ConfiguredIdentity: key,
			IdentityAmbiguous:  keyOwners[key] > 1 || listed[key] > 1,
			Metric:             MetricArenaElo,
			Value:              e.Rating,
			Unit:               "Elo",
			VariantMeasured:    e.ModelName,
			SourceURL:          ArenaDatasetURL,
			Checked:            e.PublishDate,
			Provider:           e.Organization,
			License:            e.License,
			MetadataSourceURL:  ArenaDatasetURL,
			CanonicalID:        e.ModelName,
			SampleSize:         "n/a",
			Uncertainty:        "n/a",
			Harness:            "LMArena text arena",
			Scaffold:           "n/a",
		})
	}
	// A specific request that matched nothing is a failure, not "these models
	// are legitimately absent": a renamed column or old-style names in
	// model-map.tsv would otherwise wipe every Arena score from the snapshot,
	// because internal/refresh only falls back to it on an error.
	if len(names) > 0 && len(out) == 0 {
		return nil, fmt.Errorf("arena: fetched %d entries but none matched the %d requested names", len(entries), len(names))
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Slug < out[j].Slug })
	return out, nil
}
