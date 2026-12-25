package sources

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/sboborikin/openrouter-model-tracker/internal/httpcache"
)

// serveFixture starts a test server returning the given testdata file and
// returns a cache client pointed at a fresh temp dir.
func serveFixture(t *testing.T, fixture string) (*httptest.Server, *httpcache.Client) {
	t.Helper()
	body, err := os.ReadFile(fixture)
	if err != nil {
		t.Fatalf("read fixture %s: %v", fixture, err)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write(body)
	}))
	t.Cleanup(srv.Close)
	return srv, httpcache.New(t.TempDir(), time.Hour)
}

func TestLookupPrices(t *testing.T) {
	srv, c := serveFixture(t, "testdata/openrouter-models.json")
	old := CatalogURL
	CatalogURL = srv.URL
	t.Cleanup(func() { CatalogURL = old })

	got, err := LookupPrices(context.Background(), c, []string{
		"openai/gpt-5.6-luna",
		"qwen/qwen3.8-max",
		"nvidia/nemotron-3-ultra-550b-a55b:free",
		"x-ai/grok-4.1-fast",
	})
	if err != nil {
		t.Fatalf("LookupPrices: %v", err)
	}
	if len(got) != 4 {
		t.Fatalf("got %d entries, want 4 (one per requested slug)", len(got))
	}

	luna := got["openai/gpt-5.6-luna"]
	if !luna.Found || luna.InPerM != 0.5 || luna.OutPerM != 3 || luna.Context != 1000000 || luna.Free {
		t.Errorf("luna = %+v, want in=0.5 out=3 ctx=1000000 free=false found=true", luna)
	}
	if !luna.HasOverride || luna.OverrideMinTokens != 272000 || luna.OverrideInPerM != 1 || luna.OverrideOutPerM != 4 {
		t.Errorf("luna override = %+v, want hasOverride=true minTokens=272000 in=1 out=4 (cache-price override fields must be ignored)", luna)
	}

	qwen := got["qwen/qwen3.8-max"]
	if !qwen.Found || qwen.InPerM != 2 || qwen.OutPerM != 6 || qwen.Context != 262144 {
		t.Errorf("qwen = %+v, want in=2 out=6 ctx=262144 (cache-price fields must be ignored)", qwen)
	}
	// The fixture lists three overrides out of order — 128000, then 64000
	// (the smallest, in the middle), then 300000 (the largest, last) — so
	// neither "first wins" nor "last wins" would happen to match "smallest
	// wins" by coincidence of array order. This also exercises both branches
	// of the tie-break: 64000 replaces 128000 (smaller supersedes), and
	// 300000 is skipped in favour of the already-held 64000 (larger is
	// rejected).
	if !qwen.HasOverride || qwen.OverrideMinTokens != 64000 || qwen.OverrideInPerM != 2.5 || qwen.OverrideOutPerM != 7 {
		t.Errorf("qwen override = %+v, want the override with the SMALLEST min_prompt_tokens (64000) to win, regardless of array order", qwen)
	}

	free := got["nvidia/nemotron-3-ultra-550b-a55b:free"]
	if !free.Found || !free.Free || free.InPerM != 0 || free.OutPerM != 0 {
		t.Errorf("free = %+v, want free=true with zero prices", free)
	}
	if free.HasOverride {
		t.Errorf("free = %+v, want HasOverride=false — the fixture has no overrides field for this model", free)
	}

	gone := got["x-ai/grok-4.1-fast"]
	if gone.Found {
		t.Errorf("gone = %+v, want Found=false for a slug absent from the catalogue", gone)
	}
	if gone.Slug != "x-ai/grok-4.1-fast" {
		t.Errorf("gone.Slug = %q, want the requested slug echoed back", gone.Slug)
	}
}

// TestLookupPricesCarriesCreatedAndDescription pins down the two catalogue
// fields the model-detail screen needs. They ride the very same catalogue
// response that is already fetched for pricing — same fixture, same call,
// no second request — which is the constraint the whole feature rests on.
func TestLookupPricesCarriesCreatedAndDescription(t *testing.T) {
	srv, c := serveFixture(t, "testdata/openrouter-models.json")
	old := CatalogURL
	CatalogURL = srv.URL
	t.Cleanup(func() { CatalogURL = old })

	got, err := LookupPrices(context.Background(), c, []string{
		"openai/gpt-5.6-luna",
		"nvidia/nemotron-3-ultra-550b-a55b:free",
		"x-ai/grok-4.1-fast",
	})
	if err != nil {
		t.Fatalf("LookupPrices: %v", err)
	}

	luna := got["openai/gpt-5.6-luna"]
	if luna.Created != 1786034890 {
		t.Errorf("luna.Created = %d, want 1786034890 from the catalogue's created field", luna.Created)
	}
	if luna.Description != "GPT-5.6 Luna is OpenAI's long-context flagship." {
		t.Errorf("luna.Description = %q, want the catalogue's description field", luna.Description)
	}
	if luna.Name != "OpenAI: GPT-5.6 Luna" {
		t.Errorf("luna.Name = %q, want the documented OpenRouter name", luna.Name)
	}

	free := got["nvidia/nemotron-3-ultra-550b-a55b:free"]
	if free.Created != 0 || free.Description != "" || free.Name != "NVIDIA: Nemotron 3 Ultra (free)" {
		t.Errorf("free = %+v, want zero Created/Description: the fixture entry declares neither field, and a missing field must decode as a zero value rather than fail the whole catalogue", free)
	}

	gone := got["x-ai/grok-4.1-fast"]
	if gone.Found || gone.Created != 0 || gone.Description != "" {
		t.Errorf("gone = %+v, want Found=false with zero Created/Description for a slug absent from the catalogue", gone)
	}
}

// TestLookupPricesCarriesTheModelLinkIdentifiers pins down the two
// catalogue identifiers the detail screen turns into links. Both ride
// the very same catalogue response that is already fetched for pricing —
// same fixture, same call, no second request. The two entries are chosen
// to catch substitution rather than absence: luna's canonical_slug
// differs from its id (as it does for 62% of the live catalogue), the
// free entry's canonical_slug drops the :free variant suffix, and its
// hugging_face_id sits under a different organisation than the slug, so
// no string surgery on the slug could ever produce it.
func TestLookupPricesCarriesTheModelLinkIdentifiers(t *testing.T) {
	srv, c := serveFixture(t, "testdata/openrouter-models.json")
	old := CatalogURL
	CatalogURL = srv.URL
	t.Cleanup(func() { CatalogURL = old })

	got, err := LookupPrices(context.Background(), c, []string{
		"openai/gpt-5.6-luna",
		"nvidia/nemotron-3-ultra-550b-a55b:free",
		"qwen/qwen3.8-max",
		"x-ai/grok-4.1-fast",
	})
	if err != nil {
		t.Fatalf("LookupPrices: %v", err)
	}

	luna := got["openai/gpt-5.6-luna"]
	if luna.CanonicalSlug != "openai/gpt-5.6-luna-20260804" {
		t.Errorf("luna.CanonicalSlug = %q, want the catalogue's canonical_slug verbatim, which is not the id", luna.CanonicalSlug)
	}
	if luna.HuggingFaceID != "" {
		t.Errorf("luna.HuggingFaceID = %q, want empty: the fixture entry declares no hugging_face_id, and a missing field must decode as a zero value rather than fail the whole catalogue", luna.HuggingFaceID)
	}

	free := got["nvidia/nemotron-3-ultra-550b-a55b:free"]
	if free.CanonicalSlug != "nvidia/nemotron-3-ultra-550b-a55b" {
		t.Errorf("free.CanonicalSlug = %q, want the catalogue's canonical_slug without the :free variant suffix", free.CanonicalSlug)
	}
	if free.HuggingFaceID != "nvidia-labs/Nemotron-3-Ultra-550B" {
		t.Errorf("free.HuggingFaceID = %q, want the catalogue's hugging_face_id verbatim — its organisation is not the one in the slug, so it can only come from the field itself", free.HuggingFaceID)
	}

	qwen := got["qwen/qwen3.8-max"]
	if qwen.CanonicalSlug != "" || qwen.HuggingFaceID != "" {
		t.Errorf("qwen = %+v, want empty identifiers for an entry that declares neither field", qwen)
	}

	gone := got["x-ai/grok-4.1-fast"]
	if gone.Found || gone.CanonicalSlug != "" || gone.HuggingFaceID != "" {
		t.Errorf("gone = %+v, want Found=false with empty identifiers for a slug absent from the catalogue", gone)
	}
}

func TestCatalogSlugs(t *testing.T) {
	srv, c := serveFixture(t, "testdata/openrouter-models.json")
	old := CatalogURL
	CatalogURL = srv.URL
	t.Cleanup(func() { CatalogURL = old })

	got, err := CatalogSlugs(context.Background(), c)
	if err != nil {
		t.Fatalf("CatalogSlugs: %v", err)
	}
	want := []string{
		"nvidia/nemotron-3-ultra-550b-a55b:free",
		"openai/gpt-5.6-luna",
		"qwen/qwen3.8-max",
		"some/other-model",
	}
	if len(got) != len(want) {
		t.Fatalf("got %d slugs, want %d: %v", len(got), len(want), got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("slug[%d] = %q, want %q (result must be sorted)", i, got[i], want[i])
		}
	}
}

func TestFetchCatalogFailsLoudlyOnGarbage(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"data": []}`))
	}))
	defer srv.Close()

	old := CatalogURL
	CatalogURL = srv.URL
	t.Cleanup(func() { CatalogURL = old })

	if _, err := CatalogSlugs(context.Background(), httpcache.New(t.TempDir(), time.Hour)); err == nil {
		t.Fatal("CatalogSlugs returned nil error on an empty catalogue, want an error so the orchestrator falls back to the snapshot")
	}
}

func TestCatalogSlugsAsksForEveryOutputModality(t *testing.T) {
	var asked string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked = r.URL.Query().Get("output_modalities")
		w.Write([]byte(`{"data": [{"id": "demo/model"}]}`))
	}))
	defer srv.Close()
	old := CatalogURL
	CatalogURL = srv.URL
	t.Cleanup(func() { CatalogURL = old })

	if _, err := CatalogSlugs(context.Background(), httpcache.New(t.TempDir(), time.Hour)); err != nil {
		t.Fatalf("CatalogSlugs: %v", err)
	}

	if asked != "all" {
		t.Errorf("output_modalities = %q, want all", asked)
	}
}

func TestLookupPricesTellsFreeFromBilledOutsideTokens(t *testing.T) {
	cases := map[string]struct {
		id, modality, extraPricing string
		free                       bool
	}{
		"text with zero token prices":        {id: "demo/text", modality: "text", free: true},
		"image and text with zero prices":    {id: "demo/multi", modality: `image", "text`, free: true},
		"zero surcharge":                     {id: "demo/zero", modality: "text", extraPricing: `, "request": "0"`, free: true},
		"free variant of a non-text model":   {id: "demo/embed:free", modality: "embeddings", free: true},
		"video priced outside the catalogue": {id: "demo/video", modality: "video"},
		"charged per request":                {id: "demo/rerank", modality: "text", extraPricing: `, "request": "0.001"`},
		"charged per input image":            {id: "demo/vision", modality: "text", extraPricing: `, "image": "0.002"`},
		"charged per output image":           {id: "demo/draw", modality: "text", extraPricing: `, "image_output": "0.00003"`},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				fmt.Fprintf(w, `{"data": [{"id": %q, "architecture": {"output_modalities": ["%s"]}, "pricing": {"prompt": "0", "completion": "0"%s}}]}`, tc.id, tc.modality, tc.extraPricing)
			}))
			defer srv.Close()
			old := CatalogURL
			CatalogURL = srv.URL
			t.Cleanup(func() { CatalogURL = old })

			got, err := LookupPrices(context.Background(), httpcache.New(t.TempDir(), time.Hour), []string{tc.id})

			if err != nil {
				t.Fatalf("LookupPrices: %v", err)
			}
			if price := got[tc.id]; !price.Found || price.Free != tc.free || price.HasPrice != tc.free {
				t.Errorf("price = %+v, want found with free and has_price = %v", price, tc.free)
			}
		})
	}
}

func TestLookupPricesGivesNoTokenPriceWhereThereIsNone(t *testing.T) {
	cases := map[string]struct {
		output, prompt, completion string
		priced                     bool
		in, out                    float64
	}{
		"router with variable price":  {output: "text", prompt: "-1", completion: "-1"},
		"transcription per hour":      {output: "transcription", prompt: "0.36", completion: "0"},
		"speech per second of output": {output: "speech", prompt: "0", completion: "0.0025"},
		"transcription per token":     {output: "transcription", prompt: "0.0000025", completion: "0.00001", priced: true, in: 2.5, out: 10},
		"speech per token":            {output: "speech", prompt: "0.000001", completion: "0.00002", priced: true, in: 1, out: 20},
		"embeddings input only":       {output: "embeddings", prompt: "0.0000001", completion: "0", priced: true, in: 0.1},
		"text input only":             {output: "text", prompt: "0.000001", completion: "0", priced: true, in: 1},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				fmt.Fprintf(w, `{"data": [{"id": "demo/model", "architecture": {"output_modalities": [%q]}, "pricing": {"prompt": %q, "completion": %q, "overrides": [{"min_prompt_tokens": 1000, "prompt": "-1", "completion": "-1"}]}}]}`, tc.output, tc.prompt, tc.completion)
			}))
			defer srv.Close()
			old := CatalogURL
			CatalogURL = srv.URL
			t.Cleanup(func() { CatalogURL = old })

			got, err := LookupPrices(context.Background(), httpcache.New(t.TempDir(), time.Hour), []string{"demo/model"})

			if err != nil {
				t.Fatalf("LookupPrices: %v", err)
			}
			price := got["demo/model"]
			if price.HasPrice != tc.priced || price.Free || price.InPerM != tc.in || price.OutPerM != tc.out || price.HasOverride != tc.priced {
				t.Errorf("price = %+v, want has_price=%v in=%v out=%v and an override only for a token price", price, tc.priced, tc.in, tc.out)
			}
		})
	}
}
