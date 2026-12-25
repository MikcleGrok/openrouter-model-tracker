package sources

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/sboborikin/openrouter-model-tracker/internal/httpcache"
)

func TestUnwrapAstro(t *testing.T) {
	const in = `{"a":[0,{"b":[0,"x"],"c":[0,null],"d":[0,1.5]}],"e":[1,[[0,"p"],[0,"q"]]]}`
	var raw any
	if err := json.Unmarshal([]byte(in), &raw); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	got, err := json.Marshal(unwrapAstro(raw))
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	const want = `{"a":{"b":"x","c":null,"d":1.5},"e":["p","q"]}`
	if string(got) != want {
		t.Fatalf("unwrapAstro produced\n  %s\nwant\n  %s", got, want)
	}
}

// serveVals serves a vals.ai benchmark page and, under /_astro/, the JSON asset
// that page names.
func serveVals(t *testing.T, page, asset string) (*httptest.Server, *httpcache.Client) {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("/{$}", func(w http.ResponseWriter, r *http.Request) { http.ServeFile(w, r, page) })
	if asset != "" {
		mux.HandleFunc("/_astro/"+filepath.Base(asset), func(w http.ResponseWriter, r *http.Request) { http.ServeFile(w, r, asset) })
	}
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv, httpcache.New(t.TempDir(), time.Hour)
}

func TestFetchValsSWEBench(t *testing.T) {
	srv, c := serveVals(t, "testdata/valsai.html", "testdata/benchmark_view_swebench.json")
	old := ValsSWEBenchURL
	ValsSWEBenchURL = srv.URL + "/"
	t.Cleanup(func() { ValsSWEBenchURL = old })

	rows, err := FetchValsSWEBench(context.Background(), c, map[string]string{
		"openai/gpt-5.6-luna": "openai/gpt-5.6-luna",
		"moonshotai/kimi-k3":  "moonshotai/kimi-k3",
		"minimax/minimax-m3":  "minimax/minimax-m3", // на vals.ai такой модели нет
	})
	if err != nil {
		t.Fatalf("FetchValsSWEBench: %v", err)
	}
	if len(rows) != 2 {
		t.Fatalf("got %d rows, want 2 — gpt-5.6-sol is on the page but untracked, minimax is tracked but absent: %+v", len(rows), rows)
	}

	byslug := map[string]ScoreRow{}
	for _, r := range rows {
		byslug[r.Slug] = r
	}

	luna := byslug["openai/gpt-5.6-luna"]
	if luna.Value != 93 {
		t.Errorf("luna.Value = %v, want 93 (an integer accuracy must survive)", luna.Value)
	}
	kimi := byslug["moonshotai/kimi-k3"]
	if kimi.Value != 93.4 {
		t.Errorf("kimi.Value = %v, want 93.4", kimi.Value)
	}
	if kimi.Metric != "SWE-bench Verified" {
		t.Errorf("kimi.Metric = %q, want %q", kimi.Metric, "SWE-bench Verified")
	}
	if kimi.VariantMeasured != "moonshotai/kimi-k3" {
		t.Errorf("kimi.VariantMeasured = %q, want the vals.ai model key", kimi.VariantMeasured)
	}
	if kimi.Checked != "2026-08-03" {
		t.Errorf("kimi.Checked = %q, want metadata.updated", kimi.Checked)
	}
	if kimi.SourceURL != srv.URL+"/" {
		t.Errorf("kimi.SourceURL = %q, want the benchmark page %q, not the asset", kimi.SourceURL, srv.URL+"/")
	}

	if _, ok := byslug["openai/gpt-5.6-sol"]; ok {
		t.Error("gpt-5.6-sol is on the leaderboard but not in the map — it must be ignored, never guessed into a slug")
	}
}

func TestFetchValsSWEBenchErrorsWhenIslandIsGone(t *testing.T) {
	srv, c := serveFixture(t, "testdata/swebench.html") // страница без BenchmarkView
	old := ValsSWEBenchURL
	ValsSWEBenchURL = srv.URL
	t.Cleanup(func() { ValsSWEBenchURL = old })

	if _, err := FetchValsSWEBench(context.Background(), c, map[string]string{"a/b": "a/b"}); err == nil {
		t.Fatal("want an error when no island names the benchmark data, so the orchestrator falls back to the snapshot")
	}
}

func TestFetchValsSWEBenchRejectsUnusableData(t *testing.T) {
	island := func(ref string) string {
		return `<astro-island props="{&quot;benchmarkViewUrl&quot;:[0,&quot;` + ref + `&quot;]}"></astro-island>`
	}
	cases := map[string]struct{ ref, asset, want string }{
		"asset missing":         {ref: "/_astro/gone.json", want: "status 404"},
		"asset not JSON":        {ref: "/_astro/view.json", asset: "<html>", want: "decode benchmark data"},
		"no overall task":       {ref: "/_astro/view.json", asset: `{"tasks":{}}`, want: "tasks.overall is missing"},
		"asset on another host": {ref: "https://elsewhere.example/view.json", want: "another host"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			mux := http.NewServeMux()
			mux.HandleFunc("/{$}", func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, island(tc.ref)) })
			if tc.asset != "" {
				mux.HandleFunc("/_astro/view.json", func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, tc.asset) })
			}
			srv := httptest.NewServer(mux)
			t.Cleanup(srv.Close)
			old := ValsSWEBenchURL
			ValsSWEBenchURL = srv.URL + "/"
			t.Cleanup(func() { ValsSWEBenchURL = old })

			rows, err := FetchValsSWEBench(context.Background(), httpcache.New(t.TempDir(), time.Hour), map[string]string{"a/b": "a/b"})

			if err == nil || !strings.Contains(err.Error(), tc.want) || rows != nil {
				t.Errorf("rows = %+v, err = %v; want no rows and an error containing %q", rows, err, tc.want)
			}
		})
	}
}
