package builder

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/sboborikin/openrouter-model-tracker/internal/model"
	"github.com/sboborikin/openrouter-model-tracker/internal/refresh"
)

type SnapshotBuilder struct {
	fetchedAt string
	models    map[string]refresh.SnapshotEntry
	catalog   []string
}

func NewSnapshot() *SnapshotBuilder {
	return &SnapshotBuilder{fetchedAt: "2026-08-07", models: map[string]refresh.SnapshotEntry{
		"demo/high": {InPerM: 100, OutPerM: 100, Context: 128000, Score: &model.ScoreInfo{Value: 90, Unit: "%", VariantMeasured: "demo/high", IdentityStatus: model.IdentityExact}},
		"demo/low":  {InPerM: 1, OutPerM: 1, Context: 128000, Score: &model.ScoreInfo{Value: 10, Unit: "%", VariantMeasured: "demo/low", IdentityStatus: model.IdentityExact}},
	}}
}

func (b *SnapshotBuilder) WithFetchedAt(value string) *SnapshotBuilder {
	b.fetchedAt = value
	return b
}

// WithFreeModel adds a catalogue model absent from model-map.tsv, at zero price.
func (b *SnapshotBuilder) WithFreeModel(slug string) *SnapshotBuilder {
	return b.withCatalogModel(slug, refresh.SnapshotEntry{Free: true, HasPrice: true})
}

// WithPaidModel adds a catalogue model absent from model-map.tsv.
func (b *SnapshotBuilder) WithPaidModel(slug string) *SnapshotBuilder {
	return b.withCatalogModel(slug, refresh.SnapshotEntry{InPerM: 1, OutPerM: 1, HasPrice: true})
}

func (b *SnapshotBuilder) withCatalogModel(slug string, entry refresh.SnapshotEntry) *SnapshotBuilder {
	b.models[slug] = entry
	b.catalog = append(b.catalog, slug)
	return b
}

func (b *SnapshotBuilder) Write(t *testing.T, path string) {
	t.Helper()
	body, err := json.Marshal(refresh.Snapshot{FetchedAt: b.fetchedAt, Models: b.models, CatalogSlugs: b.catalog})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, body, 0o644); err != nil {
		t.Fatal(err)
	}
}
