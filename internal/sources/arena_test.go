package sources

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/sboborikin/openrouter-model-tracker/internal/httpcache"
)

// serveArena answers each offset with its page; a missing offset is a 500.
func serveArena(t *testing.T, pages map[string]string) *httpcache.Client {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		page, ok := pages[r.URL.Query().Get("offset")]
		if !ok {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		io.WriteString(w, page)
	}))
	t.Cleanup(srv.Close)
	old := ArenaURL
	ArenaURL = srv.URL + "/filter?length=100"
	t.Cleanup(func() { ArenaURL = old })
	return httpcache.New(t.TempDir(), time.Hour)
}

func arenaJSON(total int, rows ...string) string {
	wrapped := make([]string, len(rows))
	for i, row := range rows {
		wrapped[i] = `{"row":` + row + `}`
	}
	return fmt.Sprintf(`{"rows":[%s],"num_rows_total":%d,"partial":false}`, strings.Join(wrapped, ","), total)
}

func arenaRow(name string, rating float64) string {
	return fmt.Sprintf(`{"model_name":%q,"organization":"tencent","license":"Apache 2.0","rating":%v,"category":"overall","leaderboard_publish_date":"2026-12-24"}`, name, rating)
}

func TestFetchArenaElo(t *testing.T) {
	c := serveArena(t, map[string]string{
		"":  arenaJSON(3, arenaRow("GPT-5.6 Sol (xHigh)", 1500), arenaRow("Untracked", 1400)),
		"2": arenaJSON(3, arenaRow("Hy3", 1453.5)),
	})

	rows, err := FetchArenaElo(context.Background(), c, map[string]string{
		"tencent/hy3":        "Hy3",
		"openai/gpt-5.6-sol": "GPT-5.6 Sol (xHigh)",
		"minimax/minimax-m3": "MiniMax-M3",
	})

	if err != nil {
		t.Fatalf("FetchArenaElo: %v", err)
	}
	if len(rows) != 2 || rows[0].Slug != "openai/gpt-5.6-sol" || rows[0].Value != 1500 {
		t.Fatalf("rows = %+v, want the two tracked models sorted by slug", rows)
	}
	want := ScoreRow{
		Slug: "tencent/hy3", SourceFamily: "arena", ConfiguredIdentity: "Hy3", Metric: MetricArenaElo, Value: 1453.5, Unit: "Elo",
		VariantMeasured: "Hy3", SourceURL: ArenaDatasetURL, Checked: "2026-12-24", Provider: "tencent", License: "Apache 2.0",
		MetadataSourceURL: ArenaDatasetURL, CanonicalID: "Hy3", SampleSize: "n/a", Uncertainty: "n/a", Harness: "LMArena text arena", Scaffold: "n/a",
	}
	if rows[1] != want {
		t.Errorf("rows[1] = %+v\nwant %+v", rows[1], want)
	}
}

func TestFetchArenaEloMarksAmbiguousNames(t *testing.T) {
	cases := map[string]struct {
		rows  []string
		names map[string]string
	}{
		"listed twice on the board": {rows: []string{arenaRow("Hy3", 1453), arenaRow("Hy3", 1440)}, names: map[string]string{"a/b": "Hy3"}},
		"claimed by two slugs":      {rows: []string{arenaRow("Hy3", 1453)}, names: map[string]string{"a/b": "Hy3", "a/c": "Hy3"}},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			c := serveArena(t, map[string]string{"": arenaJSON(len(tc.rows), tc.rows...)})

			rows, err := FetchArenaElo(context.Background(), c, tc.names)

			if err != nil {
				t.Fatalf("FetchArenaElo: %v", err)
			}
			for _, row := range rows {
				if !row.IdentityAmbiguous {
					t.Errorf("row = %+v, want IdentityAmbiguous", row)
				}
			}
		})
	}
}

func TestFetchArenaEloFailsClosed(t *testing.T) {
	cases := map[string]struct {
		pages map[string]string
		want  string
	}{
		"not JSON":            {pages: map[string]string{"": "<html>"}, want: "decode rows"},
		"no rows":             {pages: map[string]string{"": arenaJSON(0)}, want: "unusable page"},
		"partial index":       {pages: map[string]string{"": `{"rows":[{"row":{}}],"num_rows_total":1,"partial":true}`}, want: "partial=true"},
		"absurd total":        {pages: map[string]string{"": arenaJSON(arenaMaxRows+1, arenaRow("Hy3", 1))}, want: "unusable page"},
		"later page fails":    {pages: map[string]string{"": arenaJSON(2, arenaRow("Hy3", 1453))}, want: "status 500"},
		"no requested name":   {pages: map[string]string{"": arenaJSON(1, arenaRow("Other", 1453))}, want: "none matched"},
		"first page is error": {pages: map[string]string{}, want: "status 500"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			c := serveArena(t, tc.pages)

			rows, err := FetchArenaElo(context.Background(), c, map[string]string{"tencent/hy3": "Hy3"})

			if err == nil || !strings.Contains(err.Error(), tc.want) || rows != nil {
				t.Errorf("rows = %+v, err = %v; want no rows and an error containing %q", rows, err, tc.want)
			}
		})
	}
}

func TestFetchArenaEloDoesNotErrorWhenNoNamesRequested(t *testing.T) {
	c := serveArena(t, map[string]string{"": arenaJSON(1, arenaRow("Hy3", 1453))})

	rows, err := FetchArenaElo(context.Background(), c, map[string]string{})

	if err != nil || len(rows) != 0 {
		t.Fatalf("rows = %+v, err = %v; want neither", rows, err)
	}
}
