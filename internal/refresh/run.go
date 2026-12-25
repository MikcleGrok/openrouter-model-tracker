package refresh

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/sboborikin/openrouter-model-tracker/internal/httpcache"
	"github.com/sboborikin/openrouter-model-tracker/internal/model"
	"github.com/sboborikin/openrouter-model-tracker/internal/modelmap"
	"github.com/sboborikin/openrouter-model-tracker/internal/notes"
	"github.com/sboborikin/openrouter-model-tracker/internal/pricehistory"
	"github.com/sboborikin/openrouter-model-tracker/internal/sources"
)

// Options configures one run.
type Options struct {
	DataDir           string
	OutputPath        string
	CacheDir          string
	CacheTTL          time.Duration
	CacheTTLSet       bool
	RequestTimeout    time.Duration
	RequestTimeoutSet bool
	DryRun            bool
	ForceRefresh      bool
	Progress          func(ProgressEvent)
}

type ProgressEvent struct {
	Job       string
	Completed int
	Total     int
	Remaining int
	Err       error
}

// progressJobs is how many logical jobs one run reports progress for: the
// single catalogue+prices goroutine, plus one per registered score source. It
// is derived rather than a constant so registering a source cannot leave the
// bar counting to a total it has already passed ("5/4 completed, -1
// remaining").
func progressJobs(d deps) int { return len(d.sources) + 1 }

// scoreSource is one benchmark source, identified by the column name it uses in
// model-map.tsv.
type scoreSource struct {
	id string
	fn func(ctx context.Context, names map[string]string) ([]sources.ScoreRow, error)
}

// deps is the seam that lets run be tested without touching the network.
type deps struct {
	prices           func(ctx context.Context, slugs []string) (map[string]sources.PriceInfo, error)
	catalog          func(ctx context.Context) ([]string, error)
	sources          []scoreSource
	now              func() time.Time
	saveHistory      func(*pricehistory.History, string) error
	rename           func(string, string) error
	remove           func(string) error
	networkFetchedAt func(string) *time.Time
}

func liveDeps(opts Options) deps {
	cacheDir := opts.CacheDir
	if cacheDir == "" {
		cacheDir = "cache"
	}
	if !filepath.IsAbs(cacheDir) {
		cacheDir = filepath.Join(opts.DataDir, cacheDir)
	}
	ttl := opts.CacheTTL
	if !opts.CacheTTLSet && ttl <= 0 {
		ttl = 12 * time.Hour
	}
	timeout := opts.RequestTimeout
	if !opts.RequestTimeoutSet && timeout <= 0 {
		timeout = 30 * time.Second
	}
	c := httpcache.NewWithTimeout(filepath.Join(cacheDir, "http"), ttl, timeout).WithOptions(httpcache.Options{Force: opts.ForceRefresh})
	// The catalogue is what says which models exist, so a refresh never takes it
	// from the TTL cache; prices then reads the entry this fetch just wrote.
	catalogClient := c.WithOptions(httpcache.Options{Force: true})
	return deps{
		prices: func(ctx context.Context, slugs []string) (map[string]sources.PriceInfo, error) {
			return sources.LookupPrices(ctx, c, slugs)
		},
		catalog: func(ctx context.Context) ([]string, error) {
			return sources.CatalogSlugs(ctx, catalogClient)
		},
		// Order is priority *within one family*: the first source of a
		// family with a row for a slug wins, and two numbers are never
		// averaged. Sources of different families feed different views and
		// never compete at all — see model.SourceFamily.
		//
		// Within the SWE-bench family, vals.ai goes first and swebench.com
		// second — not alphabetically, deliberately: vals.ai runs every
		// model through one fixed, independent harness, while swebench.com
		// is a self-submitted scaffold leaderboard (anyone can post a run,
		// and FetchSWEBenchVerified aggregates every submission for a model
		// by median). Preferring the independently-measured number over the
		// self-reported one is this project's own stated philosophy; putting
		// vals.ai first is how that philosophy actually takes effect, since
		// MergeWithArena's selectRow picks the first row in this
		// concatenation whose identity classifies as exact_product, falling
		// through to a later source only when an earlier one fails that
		// check (e.g. a vals.ai row flagged "!variant" in model-map.tsv).
		sources: []scoreSource{
			{id: "vals", fn: func(ctx context.Context, names map[string]string) ([]sources.ScoreRow, error) {
				return sources.FetchValsSWEBench(ctx, c, names)
			}},
			{id: "swebench", fn: func(ctx context.Context, names map[string]string) ([]sources.ScoreRow, error) {
				return sources.FetchSWEBenchVerified(ctx, c, names)
			}},
			{id: "arena", fn: func(ctx context.Context, names map[string]string) ([]sources.ScoreRow, error) {
				return sources.FetchArenaElo(ctx, c, names)
			}},
			// The general-reasoning family currently has exactly one source,
			// so there is no priority to express inside it. It shares a site
			// with vals.ai's SWE-bench leaderboard but not a family: same
			// publisher, same fixed harness, a different experiment — so the
			// two never fall back to one another.
			{id: "gpqa", fn: func(ctx context.Context, names map[string]string) ([]sources.ScoreRow, error) {
				return sources.FetchValsGPQA(ctx, c, names)
			}},
		},
		now:              time.Now,
		saveHistory:      func(history *pricehistory.History, path string) error { return history.Save(path) },
		rename:           os.Rename,
		remove:           os.Remove,
		networkFetchedAt: c.NetworkFetchedAt,
	}
}

// Run performs one refresh against the live sources.
func Run(ctx context.Context, opts Options) (Report, error) {
	return run(ctx, opts, liveDeps(opts))
}

func run(ctx context.Context, opts Options, d deps) (Report, error) {
	if d.saveHistory == nil {
		d.saveHistory = func(history *pricehistory.History, path string) error { return history.Save(path) }
	}
	if d.rename == nil {
		d.rename = os.Rename
	}
	if d.remove == nil {
		d.remove = os.Remove
	}
	if d.networkFetchedAt == nil {
		d.networkFetchedAt = func(string) *time.Time { return nil }
	}
	entries, err := modelmap.Load(filepath.Join(opts.DataDir, "model-map.tsv"))
	if err != nil {
		return Report{}, err
	}
	nt, err := notes.Load(filepath.Join(opts.DataDir, "notes.yaml"))
	if err != nil {
		return Report{}, err
	}
	// The snapshot is durable, versioned data — it lives at the data
	// directory root (SnapshotPath), independent of CacheDir, which only
	// ever holds ephemeral raw fetches (HTTP cache, price history).
	snapshotPath := SnapshotPath(opts.DataDir)
	snap, err := LoadSnapshot(snapshotPath)
	if err != nil {
		return Report{}, err
	}
	historyPath := pricehistory.Path(opts.DataDir)
	history, err := pricehistory.Load(historyPath)
	if err != nil {
		return Report{}, err
	}

	var (
		mu        sync.Mutex
		prices    map[string]sources.PriceInfo
		pricesOK  bool
		catalog   []string
		catalogOK bool
		rows      = make(map[string][]sources.ScoreRow, len(d.sources))
		warnings  []string
		jobErrors []error
	)
	var progressMu sync.Mutex
	completed := 0
	progressTotal := progressJobs(d)
	emit := func(job string, err error) {
		if opts.Progress == nil {
			return
		}
		progressMu.Lock()
		defer progressMu.Unlock()
		completed++
		opts.Progress(ProgressEvent{Job: job, Completed: completed, Total: progressTotal, Remaining: progressTotal - completed, Err: err})
	}
	warn := func(format string, args ...any) {
		mu.Lock()
		defer mu.Unlock()
		warnings = append(warnings, fmt.Sprintf(format, args...))
	}

	// One goroutine per source. A source that fails warns and returns; it never
	// aborts the run and never wipes the other sources' results.
	var wg sync.WaitGroup

	// Catalogue and prices share the same underlying OpenRouter URL and the same
	// on-disk HTTP cache entry, so they run sequentially in one goroutine —
	// catalog first to warm the cache, then prices reads the now-fresh entry —
	// instead of as two goroutines that could both miss a cold/expired cache at
	// once and race writing the same cache file.
	wg.Add(1)
	go func() {
		defer wg.Done()
		c, catalogErr := d.catalog(ctx)
		if catalogErr != nil {
			mu.Lock()
			jobErrors = append(jobErrors, fmt.Errorf("openrouter catalog: %w", catalogErr))
			mu.Unlock()
			warn("openrouter: каталог не получен (%v) — новые и снятые модели в этом прогоне не искались", catalogErr)
		} else {
			mu.Lock()
			catalog = c
			catalogOK = true
			mu.Unlock()
		}

		requested := modelmap.Slugs(entries)
		if catalogErr == nil {
			requested = appendUnique(requested, c...)
		} else {
			requested = appendUnique(requested, snapshotCatalogSlugs(snap)...)
		}
		p, priceErr := d.prices(ctx, requested)
		if priceErr != nil {
			mu.Lock()
			jobErrors = append(jobErrors, fmt.Errorf("openrouter prices: %w", priceErr))
			mu.Unlock()
			warn("openrouter: цены не получены (%v) — берутся из снимка прошлого прогона", priceErr)
			emitError := priceErr
			if catalogErr != nil {
				emitError = fmt.Errorf("catalog: %v; prices: %w", catalogErr, priceErr)
			}
			emit("OpenRouter catalog + prices", emitError)
			return
		}
		mu.Lock()
		defer mu.Unlock()
		prices, pricesOK = p, true
		if catalogErr != nil {
			emit("OpenRouter catalog + prices", catalogErr)
		} else {
			emit("OpenRouter catalog + prices", nil)
		}
	}()

	for _, s := range d.sources {
		wg.Add(1)
		go func(s scoreSource) {
			defer wg.Done()
			r, err := s.fn(ctx, modelmap.NamesFor(entries, s.id))
			if err != nil {
				mu.Lock()
				jobErrors = append(jobErrors, fmt.Errorf("%s: %w", s.id, err))
				mu.Unlock()
				warn("%s: источник недоступен или изменил структуру (%v) — оценки берутся из снимка", s.id, err)
				emit(progressJob(s.id), err)
				return
			}
			mu.Lock()
			defer mu.Unlock()
			rows[s.id] = r
			emit(progressJob(s.id), nil)
		}(s)
	}
	wg.Wait()
	ctxErr := ctx.Err()

	// Rows are split by family, never concatenated into one slice: Merge's
	// selectRow picks among a slug's rows within one family (identity-gated,
	// falling through a failed row to the next), so a single shared slice would
	// let an Arena Elo silently win the SWE-bench column of a model that has no
	// SWE-bench row.
	// The switch is exhaustive and explicit on purpose: an id with no
	// model.SourceFamily entry — a typo, or a new source registered in
	// liveDeps before its family is wired up — must never fall through to
	// the SWE-bench branch by default. It is dropped instead, with a warning,
	// which is the same "safe default" model.SourceFamily itself documents
	// for an unknown id.
	var scores, arenaScores, generalScores []sources.ScoreRow
	for _, s := range d.sources {
		switch model.SourceFamily[s.id] {
		case model.ScoreSourceSWEBench:
			scores = append(scores, rows[s.id]...)
		case model.ScoreSourceArena:
			arenaScores = append(arenaScores, rows[s.id]...)
		case model.ScoreSourceGeneral:
			generalScores = append(generalScores, rows[s.id]...)
		default:
			if n := len(rows[s.id]); n > 0 {
				warn("%s: у источника нет записи в model.SourceFamily — %d строк(и) отброшены, а не объединены ни с одним представлением", s.id, n)
			}
		}
	}
	liveScores := append([]sources.ScoreRow(nil), scores...)
	liveArenaScores := append([]sources.ScoreRow(nil), arenaScores...)

	// A source "succeeded" if its rows entry was ever set — even to an empty
	// slice — since the goroutine only reaches that assignment on a nil error.
	sourceOK := make(map[string]bool, len(d.sources))
	for _, s := range d.sources {
		_, ok := rows[s.id]
		sourceOK[s.id] = ok
	}

	workingCatalog := catalog
	if !catalogOK {
		workingCatalog = snapshotCatalogSlugs(snap)
	}
	reportEntries := append([]modelmap.Entry(nil), entries...)
	entries = modelmap.WithCatalog(entries, workingCatalog)
	today := d.now().Format("2006-01-02")
	priceFallbackEntries := entries
	if catalogOK {
		priceFallbackEntries = entriesForCatalog(entries, catalog)
	}
	prices, scores, stalePrices, staleScores := applyFallback(priceFallbackEntries, prices, pricesOK, scores, sourceOK, nt, snap)
	if catalogOK && !pricesOK {
		for _, slug := range catalog {
			if _, ok := prices[slug]; !ok {
				prices[slug] = sources.PriceInfo{Slug: slug, Name: slug, Found: true}
			}
		}
	}
	arenaScores, staleArena := applyArenaFallback(entries, arenaScores, sourceOK, snap)
	generalScores, staleGeneral := applyGeneralFallback(entries, generalScores, sourceOK, snap)

	models := model.MergeAll(entries, prices, scores, arenaScores, generalScores, nt)
	// The price history deliberately observes only the two families it has
	// always observed. It is a time series of price against the ranking
	// score, and adding a third score series to the same rows is a separate,
	// schema-changing decision — not something this source should make on
	// its way in.
	liveScores, liveArenaScores = model.SelectedScoreRows(entries, prices, liveScores, liveArenaScores)
	report := BuildReport(reportEntries, catalog, prices, pricesOK, models)
	report.PriceChanges = priceChanges(history, prices, pricesOK)
	report.CatalogUnavailable = !catalogOK
	if catalogOK && len(snap.CatalogSlugs) > 0 {
		report.CatalogAdded, report.CatalogRemoved = catalogDelta(snap.CatalogSlugs, catalog)
	}
	sort.Strings(warnings)
	report.Warnings = append(report.Warnings, warnings...)

	// Most of the raw NewCandidates list is preview/dated/distilled variants
	// of already-tracked families nobody will realistically add — filter
	// those out so the section stays reviewable. Runs after report.Warnings
	// is set above so a load failure here is never lost.
	patterns, err := loadIgnorePatterns(filepath.Join(opts.DataDir, "ignore-candidates.txt"))
	if err != nil {
		report.Warnings = append(report.Warnings, fmt.Sprintf("ignore-candidates.txt: %v", err))
		sort.Strings(report.Warnings)
	} else {
		report.NewCandidates = filterIgnored(report.NewCandidates, patterns)
	}

	// markStale runs after BuildReport: it appends to Note/ScoreLabel, and
	// BuildReport's NeedsReview check needs to see the original, unmutated Note.
	markStale(models, stalePrices, staleScores, staleArena, staleGeneral, today)

	// Report generation above is a cheap, useful diagnostic even on a dry run
	// (`openrouter check`) — a pure read-only report must never hard-fail, so
	// every guard below that blocks an actual WRITE runs only past this point.
	if opts.DryRun {
		if opts.ForceRefresh && len(jobErrors) > 0 {
			return report, forcedRefreshError(jobErrors)
		}
		if ctxErr != nil {
			return report, ctxErr
		}
		return report, nil
	}
	if opts.ForceRefresh && len(jobErrors) > 0 {
		return report, forcedRefreshError(jobErrors)
	}

	// A whole-catalogue failure with no snapshot fallback for some tracked slug
	// would make model.MergeWithArena silently drop it — never overwrite the
	// document with fewer rows than are actually tracked.
	if !pricesOK {
		var missing []string
		for _, e := range entries {
			if catalogOK && !containsString(catalog, e.Slug) {
				continue
			}
			if _, ok := prices[e.Slug]; !ok {
				missing = append(missing, e.Slug)
			}
		}
		if len(missing) > 0 {
			return report, fmt.Errorf(
				"refresh: OpenRouter catalogue unreachable and %d model(s) have no snapshot fallback: %v — refusing to overwrite the document",
				len(missing), missing)
		}
	}

	// A live price lookup that succeeds but reports every tracked slug as gone
	// (e.g. OpenRouter renamed its slug scheme) would make MergeWithArena drop
	// every entry — never overwrite the document with an empty document.
	if len(models) == 0 {
		return report, fmt.Errorf("refresh: no tracked model has usable price data this run — refusing to overwrite the document")
	}

	var buf bytes.Buffer
	if err := Render(&buf, BuildRenderData(models, nt, today)); err != nil {
		return report, err
	}
	newSnapshot := NewSnapshotWithPrices(models, prices, today)
	// Without the catalogue the model list did not get any newer: keeping the old
	// stamp makes the next reader try again instead of trusting it for a TTL.
	newSnapshot.UpdatedAt = snap.UpdatedAt
	if catalogOK {
		newSnapshot.UpdatedAt = d.now().UTC().Format(time.RFC3339)
	}
	newSnapshot.Freshness = snap.Freshness
	setFreshness := func(url string, succeeded bool) string {
		if !succeeded {
			return ""
		}
		fetchedAt := formatFetchedAt(d.networkFetchedAt(url))
		return fetchedAt
	}
	openRouterFetchedAt := setFreshness(sources.CatalogRequestURL(), catalogOK || pricesOK)
	valsFetchedAt := setFreshness(sources.ValsSWEBenchURL, sourceOK["vals"])
	swebenchFetchedAt := setFreshness(sources.SWEBenchURL, sourceOK["swebench"])
	arenaFetchedAt := setFreshness(sources.ArenaURL, sourceOK["arena"])
	gpqaFetchedAt := setFreshness(sources.ValsGPQAURL, sourceOK["gpqa"])
	if openRouterFetchedAt != "" || valsFetchedAt != "" || swebenchFetchedAt != "" || arenaFetchedAt != "" || gpqaFetchedAt != "" {
		if newSnapshot.Freshness == nil {
			newSnapshot.Freshness = &Freshness{}
		}
		newSnapshot.Freshness.OpenRouterNetworkFetchedAt = nonEmptyOr(openRouterFetchedAt, newSnapshot.Freshness.OpenRouterNetworkFetchedAt)
		newSnapshot.Freshness.ValsNetworkFetchedAt = nonEmptyOr(valsFetchedAt, newSnapshot.Freshness.ValsNetworkFetchedAt)
		newSnapshot.Freshness.SWEBenchNetworkFetchedAt = nonEmptyOr(swebenchFetchedAt, newSnapshot.Freshness.SWEBenchNetworkFetchedAt)
		newSnapshot.Freshness.ArenaNetworkFetchedAt = nonEmptyOr(arenaFetchedAt, newSnapshot.Freshness.ArenaNetworkFetchedAt)
		newSnapshot.Freshness.GPQANetworkFetchedAt = nonEmptyOr(gpqaFetchedAt, newSnapshot.Freshness.GPQANetworkFetchedAt)
	}
	if catalogOK {
		newSnapshot.CatalogSlugs = append([]string(nil), catalog...)
	} else {
		// Keep a known-good baseline when this refresh could not fetch the catalogue.
		newSnapshot.CatalogSlugs = append([]string(nil), snap.CatalogSlugs...)
	}
	files := []publishFile{{path: opts.OutputPath, data: buf.Bytes()}, {path: snapshotPath, save: func(path string) error { return newSnapshot.Save(path) }}}
	if pricesOK {
		history.AddObservation(d.now(), prices, liveScores, liveArenaScores)
		files = append(files, publishFile{path: historyPath, save: func(path string) error { return d.saveHistory(history, path) }, errPrefix: "save price history"})
	}
	if err := ctx.Err(); err != nil {
		return report, fmt.Errorf("refresh: cancelled before publish: %w", err)
	}
	if err := publishContext(ctx, files, d.rename, d.remove); err != nil {
		return report, err
	}
	return report, nil
}

func forcedRefreshError(jobErrors []error) error {
	return fmt.Errorf("refresh: forced refresh failed for required source job(s): %v; no durable outputs were published", jobErrors)
}

func progressJob(id string) string {
	switch id {
	case "vals":
		return "Vals SWE-bench"
	case "swebench":
		return "SWE-bench"
	case "arena":
		return "Arena"
	case "gpqa":
		return "Vals GPQA"
	default:
		return id
	}
}

func formatFetchedAt(t *time.Time) string {
	if t == nil {
		return ""
	}
	return t.UTC().Format(time.RFC3339Nano)
}

func nonEmptyOr(value, fallback string) string {
	if value != "" {
		return value
	}
	return fallback
}

func containsString(values []string, wanted string) bool {
	for _, value := range values {
		if value == wanted {
			return true
		}
	}
	return false
}

func snapshotCatalogSlugs(snap *Snapshot) []string {
	if snap == nil {
		return nil
	}
	ids := append([]string(nil), snap.CatalogSlugs...)
	modelIDs := make([]string, 0, len(snap.Models))
	for slug := range snap.Models {
		modelIDs = append(modelIDs, slug)
	}
	sort.Strings(modelIDs)
	for _, slug := range modelIDs {
		ids = appendUnique(ids, slug)
	}
	return ids
}

func entriesForCatalog(entries []modelmap.Entry, catalog []string) []modelmap.Entry {
	allowed := make(map[string]bool, len(catalog))
	for _, slug := range catalog {
		allowed[slug] = true
	}
	result := make([]modelmap.Entry, 0, len(entries))
	for _, entry := range entries {
		if allowed[entry.Slug] {
			result = append(result, entry)
		}
	}
	return result
}

type publishFile struct {
	path      string
	data      []byte
	save      func(string) error
	errPrefix string
}

// Artifact is one generated file to publish.
type Artifact struct {
	Path string
	Data []byte
}

// PublishDocuments writes every generated file through the same prepare/
// backup/rename/rollback protocol refresh uses for the document, snapshot and
// price history, so every writer of a document path gives identical
// guarantees. All files commit as one transaction: under --format both,
// Markdown and HTML can never end up disagreeing on disk.
func PublishDocuments(ctx context.Context, files ...Artifact) error {
	out := make([]publishFile, len(files))
	for i, f := range files {
		out[i] = publishFile{path: f.Path, data: f.Data}
	}
	return publishContext(ctx, out, os.Rename, os.Remove)
}

type publishedFile struct {
	publishFile
	temp        string
	backup      string
	hadOriginal bool
	published   bool
}

// PostCommitCleanupError means all targets were published, but old backups
// could not be removed. The published generation must not be rolled back.
type PostCommitCleanupError struct {
	Err error
}

func (e *PostCommitCleanupError) Error() string {
	return fmt.Sprintf("refresh: publication completed, but cleanup did not complete: %v", e.Err)
}

func (e *PostCommitCleanupError) Unwrap() error { return e.Err }

func IsPostCommitCleanupError(err error) bool {
	var cleanupErr *PostCommitCleanupError
	return errors.As(err, &cleanupErr)
}

// publish prepares every file before replacing any target, then rolls back
// earlier replacements if a later rename fails. A process crash between two
// renames can still leave a mixed generation; ordinary write errors recover.
func publish(files []publishFile, rename func(string, string) error, remove func(string) error) error {
	return publishContext(context.Background(), files, rename, remove)
}

// publishContext has an explicit non-cancellable commit boundary: cancellation
// is checked after every file is prepared, but never between durable renames.
// Once commit starts, rename errors use the existing rollback protocol.
func publishContext(ctx context.Context, files []publishFile, rename func(string, string) error, remove func(string) error) error {
	prepared := make([]publishedFile, len(files))
	for i, file := range files {
		if err := os.MkdirAll(filepath.Dir(file.path), 0o755); err != nil {
			return preparationError(fmt.Errorf("refresh: create directory: %w", err), prepared, remove)
		}
		tmp, err := os.CreateTemp(filepath.Dir(file.path), ".refresh-*.tmp")
		if err != nil {
			return preparationError(fmt.Errorf("refresh: create temporary file: %w", err), prepared, remove)
		}
		tmpName := tmp.Name()
		prepared[i] = publishedFile{publishFile: file, temp: tmpName}
		if err := tmp.Chmod(0o644); err != nil {
			tmp.Close()
			return preparationError(fmt.Errorf("refresh: chmod temporary file: %w", err), prepared, remove)
		}
		if file.data != nil {
			_, err = tmp.Write(file.data)
		}
		if err == nil {
			err = tmp.Close()
		} else {
			tmp.Close()
		}
		if err != nil {
			return preparationError(fmt.Errorf("refresh: prepare %s: %w", file.path, err), prepared, remove)
		}
		if file.save != nil {
			if err := file.save(tmpName); err != nil {
				if file.errPrefix != "" {
					return preparationError(fmt.Errorf("refresh: %s: %w", file.errPrefix, err), prepared, remove)
				}
				return preparationError(fmt.Errorf("refresh: prepare %s: %w", file.path, err), prepared, remove)
			}
		}
	}
	if err := ctx.Err(); err != nil {
		return preparationError(fmt.Errorf("refresh: cancelled before publish commit: %w", err), prepared, remove)
	}

	// Commit phase: do not inspect ctx here. A cancellation after the first
	// rename must not stop the sequence between files and create a mixed run.
	var cleanupErrs []error
	for i := range prepared {
		backup, err := os.CreateTemp(filepath.Dir(prepared[i].path), ".refresh-backup-*")
		if err != nil {
			return rollback(prepared, rename, remove, fmt.Errorf("refresh: create backup: %w", err))
		}
		backupName := backup.Name()
		prepared[i].backup = backupName
		if err := backup.Close(); err != nil {
			return rollback(prepared, rename, remove, fmt.Errorf("refresh: close backup: %w", err))
		}
		if err := remove(backupName); err != nil && !errors.Is(err, os.ErrNotExist) {
			cleanupErrs = append(cleanupErrs, fmt.Errorf("refresh: cleanup backup placeholder %s: %w", prepared[i].path, err))
		}
		if err := rename(prepared[i].path, backupName); err == nil {
			prepared[i].hadOriginal = true
		} else if !errors.Is(err, os.ErrNotExist) {
			return rollback(prepared, rename, remove, fmt.Errorf("refresh: backup %s: %w", prepared[i].path, err))
		}
		if err := rename(prepared[i].temp, prepared[i].path); err != nil {
			return rollback(prepared, rename, remove, fmt.Errorf("refresh: publish %s: %w", prepared[i].path, err))
		}
		prepared[i].published = true
	}
	for _, file := range prepared {
		if file.backup != "" {
			if err := remove(file.backup); err != nil && !errors.Is(err, os.ErrNotExist) {
				cleanupErrs = append(cleanupErrs, fmt.Errorf("refresh: cleanup backup %s: %w", file.path, err))
			}
		}
	}
	if len(cleanupErrs) > 0 {
		return &PostCommitCleanupError{Err: errors.Join(cleanupErrs...)}
	}
	return nil
}

func preparationError(cause error, files []publishedFile, remove func(string) error) error {
	return errors.Join(cause, cleanupPrepared(files, remove))
}

func cleanupPrepared(files []publishedFile, remove func(string) error) error {
	var errs []error
	for _, file := range files {
		if file.temp != "" {
			if err := remove(file.temp); err != nil && !errors.Is(err, os.ErrNotExist) {
				errs = append(errs, fmt.Errorf("refresh: cleanup temporary file %s: %w", file.path, err))
			}
		}
		if file.backup != "" {
			if err := remove(file.backup); err != nil && !errors.Is(err, os.ErrNotExist) {
				errs = append(errs, fmt.Errorf("refresh: cleanup backup %s: %w", file.path, err))
			}
		}
	}
	return errors.Join(errs...)
}

func rollback(files []publishedFile, rename func(string, string) error, remove func(string) error, cause error) error {
	errs := []error{cause}
	for i := len(files) - 1; i >= 0; i-- {
		file := files[i]
		if file.published {
			if err := remove(file.path); err != nil && !errors.Is(err, os.ErrNotExist) {
				errs = append(errs, fmt.Errorf("refresh: rollback remove %s: %w", file.path, err))
			}
		}
		if file.hadOriginal {
			if err := rename(file.backup, file.path); err != nil {
				errs = append(errs, fmt.Errorf("refresh: rollback restore %s: %w", file.path, err))
			}
		}
		if file.temp != "" {
			if err := remove(file.temp); err != nil && !errors.Is(err, os.ErrNotExist) {
				errs = append(errs, fmt.Errorf("refresh: rollback cleanup temporary file %s: %w", file.path, err))
			}
		}
		if file.backup != "" {
			if err := remove(file.backup); err != nil && !errors.Is(err, os.ErrNotExist) {
				errs = append(errs, fmt.Errorf("refresh: rollback cleanup backup %s: %w", file.path, err))
			}
		}
	}
	return errors.Join(errs...)
}

// applyFallback fills the gaps a failed source left, from the previous run's
// snapshot, and reports which slugs were filled so markStale can label them.
func applyFallback(entries []modelmap.Entry, prices map[string]sources.PriceInfo, pricesOK bool, scores []sources.ScoreRow, sourceOK map[string]bool, nt *notes.Notes, snap *Snapshot) (map[string]sources.PriceInfo, []sources.ScoreRow, map[string]bool, map[string]bool) {
	stalePrices := map[string]bool{}
	staleScores := map[string]bool{}
	if prices == nil {
		prices = map[string]sources.PriceInfo{}
	}

	// Prices fall back only when the catalogue lookup failed as a whole. On a
	// successful lookup, Found == false means the model really is gone, and
	// resurrecting it from the snapshot would hide a retirement.
	if !pricesOK {
		for _, e := range entries {
			se, ok := snap.Models[e.Slug]
			if !ok {
				continue
			}
			prices[e.Slug] = sources.PriceInfo{Slug: e.Slug, InPerM: se.InPerM, OutPerM: se.OutPerM, Context: se.Context, Free: se.Free, HasPrice: se.HasPrice || se.Free || se.InPerM > 0 || se.OutPerM > 0, Found: true, Created: se.Created, Description: se.Description, Name: se.CatalogName, CanonicalSlug: se.CanonicalSlug, HuggingFaceID: se.HuggingFaceID, Provider: se.Provider, ReleaseVariant: se.ReleaseVariant, ModelVariant: se.ModelVariant, Reasoning: se.Reasoning, Configuration: se.Configuration, HasOverride: se.HasOverride, OverrideMinTokens: se.OverrideMinTokens, OverrideInPerM: se.OverrideInPerM, OverrideOutPerM: se.OverrideOutPerM}
			stalePrices[e.Slug] = true
		}
	}

	scored := make(map[string]bool, len(scores))
	for _, r := range scores {
		scored[r.Slug] = true
	}
	for _, e := range entries {
		if scored[e.Slug] {
			continue
		}
		// Only consider a slug for score-fallback if at least one of its
		// declared SWE-bench-family sources actually failed this run. If every
		// such source succeeded but simply had no row for this slug, that is a
		// genuine absence (model dropped off the leaderboard, or the
		// model-map name is wrong) — not a failure, and injecting a stale
		// snapshot value here would hide both. A model that declares no
		// SWE-bench-family source at all — including one that declares only
		// arena= — has nothing that could have failed for this column: its
		// number, if any, comes from notes.yaml and is never stale.
		anySourceFailed := false
		for sourceID := range e.Names {
			if model.SourceFamily[sourceID] != model.ScoreSourceSWEBench {
				continue
			}
			if !sourceOK[sourceID] {
				anySourceFailed = true
				break
			}
		}
		if !anySourceFailed {
			continue
		}
		// A manual notes.yaml override outranks a stale fallback: Merge
		// already falls back to nt.ScoreOverride when no live row is
		// present, so simply not injecting a stale row here lets that
		// existing path take over with the correct provenance label.
		if _, has := nt.ScoreOverride(e.Slug); has {
			continue
		}
		se, ok := snap.Models[e.Slug]
		if !ok || se.Score == nil {
			continue
		}
		identity := se.Score.IdentityStatus
		if snapshotIdentityUnavailable(se) {
			identity = model.IdentityLegacyUnknown
		}
		scores = append(scores, sources.ScoreRow{
			Slug:               e.Slug,
			SourceFamily:       se.Score.SourceFamily,
			ConfiguredIdentity: se.Score.ConfiguredIdentity,
			IdentityAmbiguous:  se.Score.IdentityAmbiguous,
			Metric:             se.Score.Metric,
			Value:              se.Score.Value,
			Unit:               se.Score.Unit,
			VariantMeasured:    se.Score.VariantMeasured,
			SourceURL:          se.Score.SourceURL,
			Checked:            se.Score.Checked,
			IdentityStatus:     identity,
			CanonicalID:        se.Score.CanonicalID,
			ReleaseVariant:     se.Score.ReleaseVariant,
			ModelVariant:       se.Score.ModelVariant,
			Reasoning:          se.Score.Reasoning,
			Configuration:      se.Score.Configuration,
			Provider:           se.Score.Provider,
			Uncertainty:        se.Score.Uncertainty,
			SampleSize:         se.Score.SampleSize,
			Harness:            se.Score.Harness,
			Scaffold:           se.Score.Scaffold,
		})
		staleScores[e.Slug] = true
	}
	return prices, scores, stalePrices, staleScores
}

// applyArenaFallback does for the Arena column what applyFallback does for
// the SWE-bench one, and stays a separate function for the same reason the
// two columns are separate: one source's outage must never put a number into
// the other's view. There is no notes.yaml equivalent to consult here —
// manual overrides describe SWE-bench Verified only.
func applyArenaFallback(entries []modelmap.Entry, arena []sources.ScoreRow, sourceOK map[string]bool, snap *Snapshot) ([]sources.ScoreRow, map[string]bool) {
	staleArena := map[string]bool{}
	scored := make(map[string]bool, len(arena))
	for _, r := range arena {
		scored[r.Slug] = true
	}
	for _, e := range entries {
		if scored[e.Slug] {
			continue
		}
		failed := false
		for sourceID := range e.Names {
			if model.SourceFamily[sourceID] == model.ScoreSourceArena && !sourceOK[sourceID] {
				failed = true
				break
			}
		}
		if !failed {
			continue
		}
		se, ok := snap.Models[e.Slug]
		if !ok || se.ArenaScore == nil {
			continue
		}
		identity := se.ArenaScore.IdentityStatus
		if snapshotIdentityUnavailable(se) {
			identity = model.IdentityLegacyUnknown
		}
		arena = append(arena, sources.ScoreRow{
			Slug:               e.Slug,
			SourceFamily:       se.ArenaScore.SourceFamily,
			ConfiguredIdentity: se.ArenaScore.ConfiguredIdentity,
			IdentityAmbiguous:  se.ArenaScore.IdentityAmbiguous,
			Metric:             se.ArenaScore.Metric,
			Value:              se.ArenaScore.Value,
			Unit:               se.ArenaScore.Unit,
			VariantMeasured:    se.ArenaScore.VariantMeasured,
			SourceURL:          se.ArenaScore.SourceURL,
			Checked:            se.ArenaScore.Checked,
			IdentityStatus:     identity,
			CanonicalID:        se.ArenaScore.CanonicalID,
			ReleaseVariant:     se.ArenaScore.ReleaseVariant,
			ModelVariant:       se.ArenaScore.ModelVariant,
			Reasoning:          se.ArenaScore.Reasoning,
			Configuration:      se.ArenaScore.Configuration,
			Provider:           se.ArenaScore.Provider,
			License:            se.License,
			ModelURL:           se.ModelURL,
			MetadataSourceURL:  se.MetadataSourceURL,
			Uncertainty:        se.ArenaScore.Uncertainty,
			SampleSize:         se.ArenaScore.SampleSize,
			Harness:            se.ArenaScore.Harness,
			Scaffold:           se.ArenaScore.Scaffold,
		})
		staleArena[e.Slug] = true
	}
	return arena, staleArena
}

// applyGeneralFallback does for the general-reasoning column what
// applyArenaFallback does for the Arena one, and stays a separate function
// for the same reason the three columns are separate: one source's outage
// must never put a number into another's view. There is no notes.yaml
// equivalent to consult here either — manual overrides describe SWE-bench
// Verified only.
func applyGeneralFallback(entries []modelmap.Entry, general []sources.ScoreRow, sourceOK map[string]bool, snap *Snapshot) ([]sources.ScoreRow, map[string]bool) {
	staleGeneral := map[string]bool{}
	scored := make(map[string]bool, len(general))
	for _, r := range general {
		scored[r.Slug] = true
	}
	for _, e := range entries {
		if scored[e.Slug] {
			continue
		}
		failed := false
		for sourceID := range e.Names {
			if model.SourceFamily[sourceID] == model.ScoreSourceGeneral && !sourceOK[sourceID] {
				failed = true
				break
			}
		}
		if !failed {
			continue
		}
		se, ok := snap.Models[e.Slug]
		if !ok || se.GeneralScore == nil {
			continue
		}
		identity := se.GeneralScore.IdentityStatus
		if snapshotIdentityUnavailable(se) {
			identity = model.IdentityLegacyUnknown
		}
		general = append(general, sources.ScoreRow{
			Slug:               e.Slug,
			SourceFamily:       se.GeneralScore.SourceFamily,
			ConfiguredIdentity: se.GeneralScore.ConfiguredIdentity,
			IdentityAmbiguous:  se.GeneralScore.IdentityAmbiguous,
			Metric:             se.GeneralScore.Metric,
			Value:              se.GeneralScore.Value,
			Unit:               se.GeneralScore.Unit,
			VariantMeasured:    se.GeneralScore.VariantMeasured,
			SourceURL:          se.GeneralScore.SourceURL,
			Checked:            se.GeneralScore.Checked,
			IdentityStatus:     identity,
			CanonicalID:        se.GeneralScore.CanonicalID,
			ReleaseVariant:     se.GeneralScore.ReleaseVariant,
			ModelVariant:       se.GeneralScore.ModelVariant,
			Reasoning:          se.GeneralScore.Reasoning,
			Configuration:      se.GeneralScore.Configuration,
			Provider:           se.GeneralScore.Provider,
			Uncertainty:        se.GeneralScore.Uncertainty,
			SampleSize:         se.GeneralScore.SampleSize,
			Harness:            se.GeneralScore.Harness,
			Scaffold:           se.GeneralScore.Scaffold,
		})
		staleGeneral[e.Slug] = true
	}
	return general, staleGeneral
}

func snapshotIdentityUnavailable(se SnapshotEntry) bool {
	return se.CanonicalSlug == "" && se.Provider == "" && se.ReleaseVariant == "" && se.ModelVariant == "" && se.Reasoning == "" && se.Configuration == ""
}

// markStale labels the rows whose values came from the snapshot rather than
// from this run, in the document itself. The three score columns are labelled
// independently, because they can go stale independently.
func markStale(models []model.Model, stalePrices, staleScores, staleArena, staleGeneral map[string]bool, date string) {
	for i := range models {
		m := &models[i]
		if stalePrices[m.Slug] {
			m.PriceStale = true
			m.Note = strings.TrimSpace(m.Note + " Цену не удалось проверить на " + date + " — значение из прошлого прогона.")
			// Guarded on NoteEN already being non-empty: this sentence is
			// code-generated, so it can simply be written well in English
			// rather than translated, but appending it to an untranslated
			// (empty) NoteEN would leave NoteEN holding only this one
			// sentence — the render-time "EN non-empty -> use EN" rule
			// would then show a one-sentence English note in place of the
			// full Russian one, strictly worse than the Russian fallback it
			// bypassed.
			if strings.TrimSpace(m.NoteEN) != "" {
				m.NoteEN = strings.TrimSpace(m.NoteEN + " Price could not be verified on " + date + " — value carried over from the previous run.")
			}
		}
		if staleScores[m.Slug] && m.Score != nil {
			m.Score.Stale = true
			m.Score.Provenance = strings.TrimSpace(m.Score.Provenance + " [snapshot fallback]")
			m.ScoreLabel += " (не удалось проверить на " + date + ")"
		}
		if staleArena[m.Slug] && m.ArenaScore != nil {
			m.ArenaScore.Stale = true
			m.ArenaScore.Provenance = strings.TrimSpace(m.ArenaScore.Provenance + " [snapshot fallback]")
			m.ArenaLabel += " (не удалось проверить на " + date + ")"
		}
		if staleGeneral[m.Slug] && m.GeneralScore != nil {
			m.GeneralScore.Stale = true
			m.GeneralScore.Provenance = strings.TrimSpace(m.GeneralScore.Provenance + " [snapshot fallback]")
			m.GeneralLabel += " (не удалось проверить на " + date + ")"
		}
	}
}

func appendUnique(values []string, extra ...string) []string {
	seen := make(map[string]bool, len(values)+len(extra))
	for _, value := range values {
		seen[value] = true
	}
	for _, value := range extra {
		if value != "" && !seen[value] {
			values = append(values, value)
			seen[value] = true
		}
	}
	return values
}
