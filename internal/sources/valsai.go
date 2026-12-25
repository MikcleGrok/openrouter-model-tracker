package sources

import (
	"context"
	"encoding/json"
	"fmt"
	"html"
	"net/url"
	"regexp"
	"sort"

	"github.com/sboborikin/openrouter-model-tracker/internal/httpcache"
)

// ValsSWEBenchURL is the vals.ai SWE-bench leaderboard. The page is built with
// Astro and carries no numbers itself: the props of one <astro-island> name, in
// benchmarkViewUrl, the static JSON asset the leaderboard is rendered from.
var ValsSWEBenchURL = "https://www.vals.ai/benchmarks/swebench"

var (
	astroIslandRe = regexp.MustCompile(`(?s)<astro-island\b[^>]*>`)
	astroPropsRe  = regexp.MustCompile(`props="([^"]*)"`)
)

// unwrapAstro removes Astro's serialisation wrapper, in which every value is a
// two-element array [typeCode, value]. Only two codes occur in this payload:
// 0 passes a scalar, object or null through, 1 marks an array whose elements
// are themselves wrapped. It also recurses into a bare, not-yet-wrapped map —
// the shape of the top-level JSON object this is always first called on.
func unwrapAstro(v any) any {
	if arr, ok := v.([]any); ok && len(arr) == 2 {
		if code, ok := arr[0].(float64); ok {
			switch code {
			case 0:
				return unwrapAstro(arr[1])
			case 1:
				if lst, ok := arr[1].([]any); ok {
					out := make([]any, len(lst))
					for i, e := range lst {
						out[i] = unwrapAstro(e)
					}
					return out
				}
			}
		}
	}
	if m, ok := v.(map[string]any); ok {
		out := make(map[string]any, len(m))
		for k, vv := range m {
			out[k] = unwrapAstro(vv)
		}
		return out
	}
	return v
}

// benchmarkViewURL finds the leaderboard's JSON asset in the island props and
// resolves it against the page. An asset on another host is refused.
func benchmarkViewURL(pageURL string, page []byte) (string, error) {
	for _, tag := range astroIslandRe.FindAllString(string(page), -1) {
		m := astroPropsRe.FindStringSubmatch(tag)
		if m == nil {
			continue
		}
		var raw any
		if err := json.Unmarshal([]byte(html.UnescapeString(m[1])), &raw); err != nil {
			continue
		}
		props, _ := unwrapAstro(raw).(map[string]any)
		ref, _ := props["benchmarkViewUrl"].(string)
		if ref == "" {
			continue
		}
		base, err := url.Parse(pageURL)
		if err != nil {
			return "", fmt.Errorf("parse page URL: %w", err)
		}
		asset, err := base.Parse(ref)
		if err != nil {
			return "", fmt.Errorf("parse benchmarkViewUrl %q: %w", ref, err)
		}
		if asset.Host != base.Host {
			return "", fmt.Errorf("benchmarkViewUrl %q points at another host", ref)
		}
		return asset.String(), nil
	}
	return "", fmt.Errorf("no <astro-island> with a benchmarkViewUrl prop")
}

// valsBenchmark is the JSON asset every vals.ai benchmark page is rendered from.
type valsBenchmark struct {
	Metadata struct {
		// Benchmark and Slug name the leaderboard the data belongs to.
		// FetchValsGPQA checks Slug before it reads a single number: two
		// vals.ai benchmarks differ only by one path segment, so a redirect
		// or a renamed slug would otherwise feed another experiment's
		// percentages into the general-reasoning column.
		Benchmark string `json:"benchmark"`
		Slug      string `json:"slug"`
		Updated   string `json:"updated"`
	} `json:"metadata"`
	Tasks map[string]map[string]struct {
		Accuracy float64 `json:"accuracy"`
		Provider string  `json:"provider"`
	} `json:"tasks"`
}

// fetchValsBenchmark reads a benchmark page and then the JSON asset it names.
func fetchValsBenchmark(ctx context.Context, c *httpcache.Client, pageURL string) (valsBenchmark, error) {
	var data valsBenchmark
	page, err := c.Get(ctx, pageURL)
	if err != nil {
		return data, fmt.Errorf("fetch: %w", err)
	}
	assetURL, err := benchmarkViewURL(pageURL, page)
	if err != nil {
		return data, fmt.Errorf("%s: %w", pageURL, err)
	}
	body, err := c.Get(ctx, assetURL)
	if err != nil {
		return data, fmt.Errorf("fetch: %w", err)
	}
	if err := json.Unmarshal(body, &data); err != nil {
		return data, fmt.Errorf("%s: decode benchmark data: %w", assetURL, err)
	}
	return data, nil
}

// FetchValsSWEBench returns one row per tracked slug present in
// tasks.overall. names maps a slug to the exact model key
// vals.ai uses, e.g. "anthropic/claude-opus-5".
func FetchValsSWEBench(ctx context.Context, c *httpcache.Client, names map[string]string) ([]ScoreRow, error) {
	data, err := fetchValsBenchmark(ctx, c, ValsSWEBenchURL)
	if err != nil {
		return nil, fmt.Errorf("valsai: %w", err)
	}
	overall, ok := data.Tasks["overall"]
	if !ok {
		return nil, fmt.Errorf("valsai: %s: tasks.overall is missing", ValsSWEBenchURL)
	}

	out := make([]ScoreRow, 0, len(names))
	for slug, key := range names {
		entry, ok := overall[key]
		if !ok {
			continue
		}
		out = append(out, ScoreRow{
			Slug:               slug,
			SourceFamily:       "vals",
			ConfiguredIdentity: key,
			Metric:             MetricSWEBenchVerified,
			Value:              entry.Accuracy,
			Unit:               "%",
			VariantMeasured:    key,
			SourceURL:          ValsSWEBenchURL,
			Checked:            data.Metadata.Updated,
			Provider:           entry.Provider,
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Slug < out[j].Slug })
	return out, nil
}
