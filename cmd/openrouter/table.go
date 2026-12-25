package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/charmbracelet/x/ansi"
	"github.com/spf13/pflag"

	"github.com/sboborikin/openrouter-model-tracker/internal/config"
	filterpkg "github.com/sboborikin/openrouter-model-tracker/internal/filter"
	"github.com/sboborikin/openrouter-model-tracker/internal/model"
	"github.com/sboborikin/openrouter-model-tracker/internal/modelmap"
	"github.com/sboborikin/openrouter-model-tracker/internal/notes"
	"github.com/sboborikin/openrouter-model-tracker/internal/pricing"
	"github.com/sboborikin/openrouter-model-tracker/internal/ranking"
	"github.com/sboborikin/openrouter-model-tracker/internal/refresh"
	"github.com/sboborikin/openrouter-model-tracker/internal/sources"
	tierpkg "github.com/sboborikin/openrouter-model-tracker/internal/tier"
)

const defaultTableWidth = 120
const minTableWidth = 40
const maxTableIdentityWidth = 40

const tableSortHelp = "name, slug, context, input, output, price, quality (Q), q/p (QP), utility, P"

const (
	rankingLegacy  = "legacy"
	rankingTier    = "tier"
	rankingMixed   = "mixed"
	rankingDefault = rankingMixed
)

const (
	scoreSourceSWEBench = model.ScoreSourceSWEBench
	scoreSourceArena    = model.ScoreSourceArena
	scoreSourceGeneral  = model.ScoreSourceGeneral
	scoreSourceDefault  = scoreSourceSWEBench
)

// formatMarkdown, formatHTML and formatBoth are report's --format values.
// formatMarkdown is the default: it reproduces refresh's own document
// exactly, so a plain `openrouter report` changes nothing about today's
// output shape beyond the D3 redesign every format shares.
const (
	formatMarkdown = "markdown"
	formatHTML     = "html"
	formatBoth     = "both"
)

// validateReportFormat rejects anything but the three registered formats.
func validateReportFormat(format string) error {
	switch format {
	case formatMarkdown, formatHTML, formatBoth:
		return nil
	default:
		return fmt.Errorf("report: invalid --format %q; allowed values: markdown, html, both", format)
	}
}

// scoreSourceOrder is the cycle order of the registered views, and the order
// their names are listed in help and error text. It is the one place a fourth
// view would be added.
var scoreSourceOrder = []string{scoreSourceSWEBench, scoreSourceArena, scoreSourceGeneral}

// validateScoreSource rejects anything but the registered views. There is
// deliberately no "auto": picking a source per row, or blending them, is
// exactly what separate views exist to prevent — an Elo, a SWE-bench
// percentage and a GPQA percentage are not the same kind of number and must
// never share a column, the last two least of all, since only their unit
// makes them look interchangeable.
func validateScoreSource(source string) error {
	for _, known := range scoreSourceOrder {
		if source == known {
			return nil
		}
	}
	return fmt.Errorf("table: invalid --score-source %q; allowed values: %s", source, strings.Join(scoreSourceOrder, ", "))
}

// nextScoreSource returns the view that follows source in scoreSourceOrder,
// wrapping around. An unknown current value restarts at the default rather
// than sticking.
func nextScoreSource(source string) string {
	for i, known := range scoreSourceOrder {
		if source == known {
			return scoreSourceOrder[(i+1)%len(scoreSourceOrder)]
		}
	}
	return scoreSourceDefault
}

// scoreSourceLabel is the one-line banner that says which scale the Status
// and Q/P columns are on.
func scoreSourceLabel(source string) string {
	switch source {
	case scoreSourceArena:
		return "arena (LMArena Elo; нормализован в 0-100 для ранжирования и для " +
			"показанного Q/P — диапазон зависит от текущего набора моделей)"
	case scoreSourceGeneral:
		return "general (GPQA Diamond, %, vals.ai; общее рассуждение/знание — не agentic coding, " +
			"с SWE-bench не сравнивается, несмотря на одинаковые проценты)"
	default:
		return "swebench (SWE-bench Verified, %; v=vals.ai, s=swebench.com — see the Status column)"
	}
}

func normalizeRanking(ranking string) string {
	switch ranking {
	case "tier-priority":
		return rankingTier
	case "mixed-utility":
		return rankingMixed
	default:
		return ranking
	}
}

// loadLocalModelsForSource reads the last run's snapshot and returns the rows
// already projected onto one score source, so no caller can accidentally
// hand a mixed set to the renderer.
func loadLocalModelsForSource(dataDir, source string) ([]model.Model, error) {
	entries, err := modelmap.Load(filepath.Join(dataDir, "model-map.tsv"))
	if err != nil {
		return nil, err
	}
	nt, err := notes.Load(filepath.Join(dataDir, "notes.yaml"))
	if err != nil {
		return nil, err
	}
	snapshotPath := refresh.SnapshotPath(dataDir)
	if _, err := os.Stat(snapshotPath); errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("table: local snapshot is missing: %s; run refresh first", snapshotPath)
	} else if err != nil {
		return nil, fmt.Errorf("table: inspect local snapshot: %w", err)
	}
	snapshot, err := refresh.LoadSnapshot(snapshotPath)
	if err != nil {
		return nil, err
	}
	entries = modelmap.WithCatalog(entries, snapshot.CatalogSlugs)
	prices := make(map[string]sources.PriceInfo, len(snapshot.Models))
	scores := make([]sources.ScoreRow, 0, len(snapshot.Models))
	arena := make([]sources.ScoreRow, 0, len(snapshot.Models))
	general := make([]sources.ScoreRow, 0, len(snapshot.Models))
	for slug, entry := range snapshot.Models {
		prices[slug] = sources.PriceInfo{
			Slug: slug, InPerM: entry.InPerM, OutPerM: entry.OutPerM, Context: entry.Context,
			Free: entry.Free, HasPrice: entry.HasPrice || entry.Free || entry.InPerM > 0 || entry.OutPerM > 0, Found: true,
			HasOverride: entry.HasOverride, OverrideMinTokens: entry.OverrideMinTokens,
			OverrideInPerM: entry.OverrideInPerM, OverrideOutPerM: entry.OverrideOutPerM,
			Created: entry.Created, Description: entry.Description, Name: entry.CatalogName,
			CanonicalSlug: entry.CanonicalSlug, HuggingFaceID: entry.HuggingFaceID, Provider: entry.Provider,
			ReleaseVariant: entry.ReleaseVariant, ModelVariant: entry.ModelVariant, Reasoning: entry.Reasoning, Configuration: entry.Configuration,
		}
		if entry.Score != nil {
			scores = append(scores, scoreRowFromInfo(slug, entry.Score, snapshotFallbackIdentity(entry)))
		}
		if entry.ArenaScore != nil {
			row := scoreRowFromInfo(slug, entry.ArenaScore, snapshotFallbackIdentity(entry))
			if row.Provider == "" {
				row.Provider = entry.Provider
			}
			row.License, row.ModelURL, row.MetadataSourceURL = entry.License, entry.ModelURL, entry.MetadataSourceURL
			arena = append(arena, row)
		}
		if entry.GeneralScore != nil {
			general = append(general, scoreRowFromInfo(slug, entry.GeneralScore, snapshotFallbackIdentity(entry)))
		}
	}
	models := model.MergeAll(entries, prices, scores, arena, general, nt)
	if len(models) == 0 {
		return nil, errors.New("table: local snapshot contains no usable tracked model data")
	}
	for i := range models {
		models[i].PriceStale = snapshot.Models[models[i].Slug].PriceStale
	}
	return model.ForScoreSource(models, source), nil
}

// ensureLocalSnapshot refreshes the same way the tui's own refresh hotkey does
// when there is no local snapshot yet or it is older than the cache TTL, so
// table/report/tui never keep listing yesterday's catalogue. Only a missing
// snapshot makes a failure fatal: stale data beats no data.
func ensureLocalSnapshot(ctx context.Context, out io.Writer, dataDir string, opts refresh.Options) error {
	snapshotPath := refresh.SnapshotPath(dataDir)
	_, err := os.Stat(snapshotPath)
	missing := errors.Is(err, fs.ErrNotExist)
	if err != nil && !missing {
		return fmt.Errorf("table: inspect local snapshot: %w", err)
	}
	if !missing && (opts.OutputPath == "" || !snapshotExpired(snapshotPath, opts)) {
		return nil
	}
	if opts.OutputPath == "" {
		return fmt.Errorf("table: no local snapshot yet and no --output/default_output configured to fetch one; run 'openrouter refresh' first")
	}
	if missing {
		fmt.Fprintln(out, "📡 Локальный снапшот отсутствует — выполняю первичный refresh...")
	} else {
		fmt.Fprintln(out, "Local snapshot is older than the cache TTL, refreshing...")
	}
	report, err := refresh.Run(ctx, opts)
	switch {
	case err != nil && missing:
		return fmt.Errorf("table: initial refresh failed: %w", err)
	case err != nil:
		fmt.Fprintf(out, "Refresh failed, showing the old snapshot: %v\n", err)
	case report.CatalogUnavailable && !missing:
		fmt.Fprintln(out, "Refresh could not fetch the catalogue, showing the old model list.")
	}
	return nil
}

// snapshotExpired leaves an unreadable snapshot to the loader, which reports it,
// and a snapshot without updated_at alone: its age is unknown.
func snapshotExpired(path string, opts refresh.Options) bool {
	snapshot, err := refresh.LoadSnapshot(path)
	if err != nil {
		return false
	}
	updated, err := time.Parse(time.RFC3339, snapshot.UpdatedAt)
	if err != nil {
		return false
	}
	ttl := opts.CacheTTL
	if !opts.CacheTTLSet && ttl <= 0 {
		ttl = config.DefaultCacheTTL
	}
	return time.Since(updated) >= ttl
}

func snapshotFallbackIdentity(entry refresh.SnapshotEntry) string {
	if entry.CanonicalSlug == "" && entry.Provider == "" && entry.ReleaseVariant == "" && entry.ModelVariant == "" && entry.Reasoning == "" && entry.Configuration == "" {
		return model.IdentityLegacyUnknown
	}
	return ""
}

func scoreRowFromInfo(slug string, info *model.ScoreInfo, fallbackIdentity string) sources.ScoreRow {
	identity := info.IdentityStatus
	if identity == "" {
		identity = fallbackIdentity
	}
	return sources.ScoreRow{Slug: slug, SourceFamily: info.SourceFamily, ConfiguredIdentity: info.ConfiguredIdentity, IdentityAmbiguous: info.IdentityAmbiguous, Metric: info.Metric, Value: info.Value, Unit: info.Unit, VariantMeasured: info.VariantMeasured, SourceURL: info.SourceURL, Checked: info.Checked, IdentityStatus: identity, CanonicalID: info.CanonicalID, ReleaseVariant: info.ReleaseVariant, ModelVariant: info.ModelVariant, Reasoning: info.Reasoning, Configuration: info.Configuration, Provider: info.Provider, Uncertainty: info.Uncertainty, SampleSize: info.SampleSize, Harness: info.Harness, Scaffold: info.Scaffold}
}

func sortTableModels(models []model.Model, key string, reverse bool) error {
	return sortTableModelsWithRankingAndWeight(models, key, reverse, rankingDefault, config.DefaultMixedUtilityPriceWeight)
}

func sortTableModelsWithRanking(models []model.Model, key string, reverse bool, ranking string) error {
	return sortTableModelsWithRankingAndWeight(models, key, reverse, ranking, config.DefaultMixedUtilityPriceWeight)
}

func sortTableModelsWithRankingAndWeight(models []model.Model, key string, reverse bool, rankingName string, priceWeight float64) error {
	c := ranking.DefaultConfig()
	c.PriceWeight = &priceWeight
	compiled, err := ranking.Compile(c)
	if err != nil {
		return err
	}
	return sortTableModelsWithRankingAndConfig(models, key, reverse, rankingName, compiled, pricing.DefaultMixInputWeight, pricing.DefaultMixOutputWeight)
}

// sortTableModelsWithRankingAndConfig is the single choke point both the
// table command and the TUI sort through. mixInputWeight/mixOutputWeight are
// pricing.mix_input_weight/pricing.mix_output_weight (config.PricingConfig),
// independent of compiled's own ranking.mixed_utility.price weighting: they
// control the displayed MixedPrice/Quality-Price, compiled controls only the
// mixed-utility ranking formula's internal price_mix term.
func sortTableModelsWithRankingAndConfig(models []model.Model, key string, reverse bool, rankingName string, compiled ranking.Compiled, mixInputWeight, mixOutputWeight float64) error {
	rankingName = normalizeRanking(rankingName)
	if rankingName != rankingLegacy && rankingName != rankingTier && rankingName != rankingMixed {
		return fmt.Errorf("table: invalid --ranking %q; allowed values: legacy, tier, tier-priority, mixed, mixed-utility", rankingName)
	}
	key = strings.ToLower(strings.TrimSpace(key))
	if alias, ok := map[string]string{"q": "quality", "p": "price", "qp": "q/p"}[key]; ok {
		key = alias
	}
	if key == "" {
		key = "utility"
	}
	if err := applyCanonicalQualityPrice(models, compiled, mixInputWeight, mixOutputWeight); err != nil {
		return err
	}
	valid := map[string]bool{"name": true, "slug": true, "context": true, "input": true, "output": true, "price": true, "quality": true, "q/p": true, "utility": true}
	if !valid[key] {
		return fmt.Errorf("table: unknown sort %q; allowed values: %s", key, tableSortHelp)
	}
	if key == "utility" && rankingName == rankingLegacy {
		key = "q/p"
	}
	if rankingName != rankingLegacy && key == "utility" {
		utilities, err := rankingUtilities(models, compiled)
		if err != nil {
			return err
		}
		sort.SliceStable(models, func(i, j int) bool {
			comparison := compareRanking(models[i], models[j], rankingName, utilities)
			if comparison == 0 {
				return models[i].Slug < models[j].Slug
			}
			if reverse {
				return comparison > 0
			}
			return comparison < 0
		})
		return nil
	}
	sort.SliceStable(models, func(i, j int) bool {
		left, right := models[i], models[j]
		if key == "quality" || key == "q/p" || key == "price" {
			leftValue, leftOK := tableNumericSortValue(left, key)
			rightValue, rightOK := tableNumericSortValue(right, key)
			if leftOK != rightOK {
				return leftOK
			}
			if leftOK && leftValue != rightValue {
				descending := key == "quality" || key == "q/p"
				if reverse {
					descending = !descending
				}
				if descending {
					return leftValue > rightValue
				}
				return leftValue < rightValue
			}
			return left.Slug < right.Slug
		}
		if (key == "input" || key == "output") && left.NoPrice != right.NoPrice {
			return right.NoPrice
		}
		comparison := 0
		switch key {
		case "name":
			comparison = strings.Compare(left.DisplayName, right.DisplayName)
		case "slug":
			comparison = strings.Compare(left.Slug, right.Slug)
		case "context":
			comparison = compareInts(left.Context, right.Context)
		case "input":
			comparison = compareFloats(left.InPerM, right.InPerM)
		case "output":
			comparison = compareFloats(left.OutPerM, right.OutPerM)
		case "price":
			comparison = compareFloats(left.MixedPrice, right.MixedPrice)
		}
		if comparison == 0 {
			return left.Slug < right.Slug
		}
		return (comparison < 0) != reverse
	})
	return nil
}

// applyCanonicalQualityPrice is the one table/TUI boundary where the
// displayed and q/p-sorted metric is derived. The dependency is intentionally
// one-way: base_quality -> base_qp -> full_utility -> displayed q/p.
//
// mixInputWeight/mixOutputWeight are pricing.mix_input_weight/
// pricing.mix_output_weight (default 3:1, pricing.DefaultMixInputWeight/
// DefaultMixOutputWeight): MixedPrice is unconditionally recomputed with
// them here, overriding whatever the merge step set from the hard-coded
// default, so a configured mix always reaches the displayed Q/P column and
// the "price"/"utility" sort keys that read m.MixedPrice downstream. At the
// default weights this recomputes the exact same value the merge step
// already set, so default behavior is unchanged byte-for-byte.
func applyCanonicalQualityPrice(models []model.Model, compiled ranking.Compiled, mixInputWeight, mixOutputWeight float64) error {
	for i := range models {
		m := &models[i]
		if m.InPerM == 0 && m.OutPerM == 0 {
			continue
		}
		m.MixedPrice = pricing.MixedPriceWithWeights(m.InPerM, m.OutPerM, mixInputWeight, mixOutputWeight)
		if m.Free || m.Score == nil || !m.Rankable || m.MixedPrice <= 0 {
			continue
		}
		if _, err := compiled.QualityUtility(modelScoreValue(*m), m.InPerM, m.OutPerM, m.Tier); err != nil {
			return fmt.Errorf("table: cannot rank model %q: cannot validate ranking formula: %w", m.Slug, err)
		}
		m.QualityPrice = pricing.QualityPrice(modelScoreValue(*m), m.MixedPrice)
		m.QualityPriceLabel = pricing.FormatQualityPrice(m.QualityPrice)
		m.HasQualityPrice = true
	}
	return nil
}

func rankingUtilities(models []model.Model, compiled ranking.Compiled) (map[string]float64, error) {
	utilities := make(map[string]float64, len(models))
	for _, m := range models {
		if m.Score == nil || !m.Rankable || m.Free {
			continue
		}
		utility, err := mixedUtility(m, compiled)
		if err != nil {
			return nil, fmt.Errorf("table: cannot rank model %q: %w", m.Slug, err)
		}
		utilities[m.Slug] = utility
	}
	return utilities, nil
}

func compareRanking(left, right model.Model, rankingName string, utilities map[string]float64) int {
	leftRankable, rightRankable := left.Score != nil && left.Rankable, right.Score != nil && right.Rankable
	if leftRankable != rightRankable {
		if leftRankable {
			return -1
		}
		return 1
	}
	if !leftRankable {
		if left.NoPrice != right.NoPrice {
			if right.NoPrice {
				return -1
			}
			return 1
		}
		return compareFloats(left.MixedPrice, right.MixedPrice)
	}
	if rankingName == rankingTier {
		if leftTier, rightTier := rankingTierValue(left.Tier), rankingTierValue(right.Tier); leftTier != rightTier {
			return compareInts(rightTier, leftTier)
		}
		if modelScoreValue(left) != modelScoreValue(right) {
			return compareFloats(modelScoreValue(right), modelScoreValue(left))
		}
		return compareFloats(right.QualityPrice, left.QualityPrice)
	}
	if left.Free || right.Free {
		if left.Free && right.Free {
			return compareFloats(modelScoreValue(right), modelScoreValue(left))
		}
		return compareInts(rankingTierValue(right.Tier), rankingTierValue(left.Tier))
	}
	leftUtility := utilities[left.Slug]
	rightUtility := utilities[right.Slug]
	if comparison := compareFloats(rightUtility, leftUtility); comparison != 0 {
		return comparison
	}
	return compareInts(rankingTierValue(right.Tier), rankingTierValue(left.Tier))
}

func mixedUtility(m model.Model, compiled ranking.Compiled) (float64, error) {
	if m.InPerM == 0 && m.OutPerM == 0 {
		context := compiled.Context(modelScoreValue(m), m.InPerM, m.OutPerM, m.Tier)
		context.QualityPrice = m.QualityPrice
		return compiled.Evaluate(context)
	}
	baseQuality, err := compiled.QualityUtility(modelScoreValue(m), m.InPerM, m.OutPerM, m.Tier)
	if err != nil {
		return 0, err
	}
	baseQP := baseQuality / m.MixedPrice
	return compiled.FullUtility(modelScoreValue(m), m.InPerM, m.OutPerM, baseQP, m.Tier)
}

func modelScoreValue(m model.Model) float64 {
	if m.HasRankingScore {
		return m.RankingScore
	}
	if m.Score == nil {
		return 0
	}
	return m.Score.Value
}

func rankingTierValue(tier string) int {
	return tierpkg.Rank(tier)
}

func rankingLabel(ranking string) string {
	ranking = normalizeRanking(ranking)
	switch ranking {
	case rankingTier:
		return "tier-priority"
	case rankingMixed:
		return "mixed-utility"
	default:
		return "q/p (legacy)"
	}
}

func parseTableArgs(args []string, flags *pflag.FlagSet) error {
	rewritten := make([]string, 0, len(args)+1)
	for index, arg := range args {
		if len(arg) > 1 && arg[0] == '-' && arg[1] >= '0' && arg[1] <= '9' && (index == 0 || !tableFlagExpectsValue(args[index-1], flags)) {
			value, err := strconv.Atoi(arg[1:])
			if err != nil {
				return fmt.Errorf("table: invalid limit shorthand %q: %w", arg, err)
			}
			rewritten = append(rewritten, "--limit", strconv.Itoa(value))
			continue
		}
		rewritten = append(rewritten, arg)
	}
	if err := flags.Parse(rewritten); err != nil {
		return fmt.Errorf("table: %w", err)
	}
	if len(flags.Args()) > 0 {
		return fmt.Errorf("table: unexpected argument %q", flags.Args()[0])
	}
	return nil
}

func tableFlagExpectsValue(arg string, flags *pflag.FlagSet) bool {
	if strings.Contains(arg, "=") || arg == "-" || arg == "--" {
		return false
	}
	var flag *pflag.Flag
	if strings.HasPrefix(arg, "--") {
		flag = flags.Lookup(strings.TrimPrefix(arg, "--"))
	} else if strings.HasPrefix(arg, "-") && len(arg) == 2 {
		flag = flags.ShorthandLookup(arg[1:])
	}
	return flag != nil && flag.NoOptDefVal == ""
}

func filterTableModels(models []model.Model, filters []string) ([]model.Model, error) {
	parsed := make([]func(model.Model) bool, 0, len(filters))
	for _, input := range filters {
		for _, raw := range splitFilter(input) {
			filter := strings.ToLower(strings.TrimSpace(raw))
			switch {
			case filter == "paid":
				parsed = append(parsed, func(m model.Model) bool { return m.Paid || (!m.Free && !m.NoPrice) })
			case filter == "free":
				parsed = append(parsed, func(m model.Model) bool { return m.Free })
			case filter == "scored":
				parsed = append(parsed, func(m model.Model) bool { return m.Score != nil && m.Rankable })
			case filter == "has-q/p":
				parsed = append(parsed, func(m model.Model) bool { return m.HasQualityPrice })
			case strings.HasPrefix(filter, "availability:"):
				availability := strings.TrimSpace(strings.TrimPrefix(filter, "availability:"))
				switch availability {
				case "any":
				case "free":
					parsed = append(parsed, func(m model.Model) bool { return m.Free })
				case "paid":
					parsed = append(parsed, func(m model.Model) bool { return m.Paid || (!m.Free && !m.NoPrice) })
				default:
					return nil, fmt.Errorf("table: invalid availability %q; allowed values: any, free, paid", availability)
				}
			case strings.HasPrefix(filter, "tier:"):
				values := strings.Split(strings.TrimSpace(strings.TrimPrefix(filter, "tier:")), ",")
				if len(values) == 1 && strings.TrimSpace(values[0]) == "" {
					return nil, fmt.Errorf("table: malformed filter %q; tier must not be empty", raw)
				}
				wanted := make(map[string]struct{}, len(values))
				for _, value := range values {
					value = strings.ToLower(strings.TrimSpace(value))
					if value == "" {
						return nil, fmt.Errorf("table: malformed filter %q; tier value must not be empty", raw)
					}
					if !tierpkg.IsValid(value) {
						return nil, fmt.Errorf("table: unknown tier %q in filter %q; allowed values: %s", value, raw, tierpkg.ValuesString())
					}
					wanted[value] = struct{}{}
				}
				parsed = append(parsed, func(m model.Model) bool { _, ok := wanted[strings.ToLower(m.Tier)]; return ok })
			case strings.HasPrefix(filter, "task_fit:"):
				keywords := strings.Split(strings.TrimSpace(strings.TrimPrefix(filter, "task_fit:")), ",")
				if len(keywords) == 1 && strings.TrimSpace(keywords[0]) == "" {
					parsed = append(parsed, func(m model.Model) bool { return len(m.TaskFit) == 0 })
					break
				}
				wanted := make([]string, 0, len(keywords))
				for _, keyword := range keywords {
					keyword = strings.TrimSpace(keyword)
					if keyword == "" {
						return nil, fmt.Errorf("table: malformed filter %q; task_fit keyword must not be empty", raw)
					}
					if !isTaskFitKeyword(keyword) {
						return nil, fmt.Errorf("table: unknown task fit keyword %q in filter %q; allowed values: %s", keyword, raw, strings.Join(filterpkg.TaskFitKeywords(), ", "))
					}
					wanted = append(wanted, keyword)
				}
				parsed = append(parsed, func(m model.Model) bool {
					for _, keyword := range wanted {
						if containsString(m.TaskFit, keyword) {
							return true
						}
					}
					return false
				})
			case strings.HasPrefix(filter, "copyright_guardrail:"):
				values := strings.Split(strings.TrimSpace(strings.TrimPrefix(filter, "copyright_guardrail:")), ",")
				allowed := make(map[string]bool, len(values))
				for _, value := range values {
					normalized := normalizeCopyrightGuardrail(value)
					if normalized == "" {
						return nil, fmt.Errorf("table: malformed filter %q; copyright_guardrail has an unknown value", raw)
					}
					allowed[normalized] = true
				}
				parsed = append(parsed, func(m model.Model) bool { return allowed[normalizeCopyrightGuardrail(m.CopyrightGuardrail)] })
			case strings.HasPrefix(filter, "quality>="):
				threshold, err := parseFiniteTableThreshold(raw, "quality", strings.TrimSpace(strings.TrimPrefix(filter, "quality>=")))
				if err != nil {
					return nil, err
				}
				if threshold < 0 || threshold > 100 {
					return nil, fmt.Errorf("table: malformed filter %q; quality threshold must be between 0 and 100 (or a fraction between 0 and 1)", raw)
				}
				threshold = normalizeQualityFilterThreshold(threshold)
				parsed = append(parsed, func(m model.Model) bool { return m.Score != nil && m.Rankable && modelScoreValue(m) >= threshold })
			case strings.HasPrefix(filter, "context>="):
				threshold, err := strconv.Atoi(strings.TrimSpace(strings.TrimPrefix(filter, "context>=")))
				if err != nil {
					return nil, fmt.Errorf("table: malformed filter %q; context threshold must be an integer", raw)
				}
				parsed = append(parsed, func(m model.Model) bool { return m.Context >= threshold })
			case strings.HasPrefix(filter, "input<="):
				field, value := "input", strings.TrimSpace(strings.TrimPrefix(filter, "input<="))
				threshold, err := parseFiniteTableThreshold(raw, field, value)
				if err != nil {
					return nil, err
				}
				parsed = append(parsed, func(m model.Model) bool { return !m.NoPrice && m.InPerM <= threshold })
			case strings.HasPrefix(filter, "output<="):
				field, value := "output", strings.TrimSpace(strings.TrimPrefix(filter, "output<="))
				threshold, err := parseFiniteTableThreshold(raw, field, value)
				if err != nil {
					return nil, err
				}
				parsed = append(parsed, func(m model.Model) bool { return !m.NoPrice && m.OutPerM <= threshold })
			default:
				return nil, fmt.Errorf("table: unknown filter %q; allowed values: paid, free, scored, has-q/p, availability:any|free|paid, tier:opus,sonnet,..., task_fit:K1,K2,..., copyright_guardrail:enforces|bypasses|unknown, quality>=N, context>=N, input<=N, output<=N", raw)
			}
		}
	}
	filtered := make([]model.Model, 0, len(models))
	for _, candidate := range models {
		matches := true
		for _, predicate := range parsed {
			if !predicate(candidate) {
				matches = false
				break
			}
		}
		if matches {
			filtered = append(filtered, candidate)
		}
	}
	return filtered, nil
}

func splitFilter(filter string) []string {
	return filterpkg.Split(filter)
}

func isTaskFitKeyword(value string) bool {
	return filterpkg.IsTaskFitKeyword(value)
}

func containsString(values []string, wanted string) bool {
	for _, value := range values {
		if value == wanted {
			return true
		}
	}
	return false
}

func normalizeCopyrightGuardrail(value string) string {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case notes.CopyrightGuardrailEnforces:
		return notes.CopyrightGuardrailEnforces
	case notes.CopyrightGuardrailBypasses:
		return notes.CopyrightGuardrailBypasses
	case "", notes.CopyrightGuardrailUnknown:
		return notes.CopyrightGuardrailUnknown
	default:
		return ""
	}
}

func parseFiniteTableThreshold(raw, field, value string) (float64, error) {
	threshold, err := strconv.ParseFloat(value, 64)
	if err != nil || math.IsNaN(threshold) || math.IsInf(threshold, 0) {
		return 0, fmt.Errorf("table: malformed filter %q; %s threshold must be a finite number", raw, field)
	}
	return threshold, nil
}

// Scores exposed to the table use a 0..100 percentage-like scale for both
// SWE-bench and the normalized Arena view. Accepting a 0..1 quality fraction
// keeps filters convenient without changing the stored score contract.
func normalizeQualityFilterThreshold(threshold float64) float64 {
	if threshold > 0 && threshold <= 1 {
		return threshold * 100
	}
	return threshold
}

func limitTableModels(models []model.Model, limit int) []model.Model {
	if limit <= 0 || limit >= len(models) {
		return models
	}
	return models[:limit]
}

func compareInts(left, right int) int {
	if left < right {
		return -1
	}
	if left > right {
		return 1
	}
	return 0
}

func compareFloats(left, right float64) int {
	if left < right {
		return -1
	}
	if left > right {
		return 1
	}
	return 0
}

func tableNumericSortValue(m model.Model, key string) (float64, bool) {
	if key == "price" {
		return m.MixedPrice, !m.NoPrice
	}
	if key == "quality" {
		if m.Score == nil || !m.Rankable {
			return 0, false
		}
		return modelScoreValue(m), true
	}
	if m.Free || m.Score == nil || !m.Rankable {
		return 0, false
	}
	return m.QualityPrice, true
}

func tableWidth() (int, error) {
	width, err := strconv.Atoi(os.Getenv("COLUMNS"))
	if err != nil || os.Getenv("COLUMNS") == "" {
		return defaultTableWidth, nil
	}
	if width < minTableWidth {
		return 0, fmt.Errorf("table: terminal width %d is too narrow; minimum is %d columns", width, minTableWidth)
	}
	return width, nil
}

func truncateTable(value string, width int) string {
	if width <= 0 || tableDisplayWidth(value) <= width {
		return value
	}
	if width <= tableDisplayWidth("...") {
		return tablePrefix(value, width)
	}
	return tablePrefix(value, width-tableDisplayWidth("...")) + "..."
}

func tableDisplayWidth(value string) int {
	width := 0
	for index := 0; index < len(value); {
		end, clusterWidth := tableCluster(value, index)
		width += clusterWidth
		index = end
	}
	return width
}

func tableCluster(value string, start int) (int, int) {
	index := start
	r, size := utf8.DecodeRuneInString(value[index:])
	index += size
	if tableIsRegionalIndicator(r) && index < len(value) {
		next, nextSize := utf8.DecodeRuneInString(value[index:])
		if tableIsRegionalIndicator(next) {
			index += nextSize
		}
	}
	for index < len(value) {
		r, size = utf8.DecodeRuneInString(value[index:])
		if tableIsClusterContinuation(r) {
			index += size
			continue
		}
		if r != '\u200d' {
			break
		}
		index += size
		if index >= len(value) {
			break
		}
		_, size = utf8.DecodeRuneInString(value[index:])
		index += size
		for index < len(value) {
			r, size = utf8.DecodeRuneInString(value[index:])
			if !tableIsClusterContinuation(r) {
				break
			}
			index += size
		}
	}
	cluster := value[start:index]
	return index, tableClusterDisplayWidth(cluster)
}

// tableClusterDisplayWidth measures a single grapheme cluster with
// charmbracelet/x/ansi's StringWidth (uniseg-based), the same width oracle
// internal/tui/screen/output.Frame and the renderer (standard_renderer.go)
// use to decide how much of a line was actually painted. mattn/go-runewidth
// was used here previously, but it isn't VS16 (emoji-presentation-selector)
// aware: it reports width 1 for a VS16 icon such as the user-configurable
// "🛠️" where ansi reports 2. That disagreement let table.go pad the
// manufacturer icon slot for one width while the renderer downstream
// clipped/erased the line for another, leaving stale content behind on some
// terminals. Measuring with the renderer's own oracle keeps the two in step
// whatever a user configures; it is not, however, a guarantee that a terminal
// paints the glyph at that width, which is why the shipped defaults are
// restricted to single unadorned pictographs instead (see
// internal/config.defaultManufacturerIcons). ansi.StringWidth already
// gets regional-indicator (flag) graphemes right, paired or lone, so no
// separate override is needed for those here.
func tableClusterDisplayWidth(cluster string) int {
	return ansi.StringWidth(cluster)
}

func tableIsRegionalIndicator(r rune) bool {
	return r >= 0x1f1e6 && r <= 0x1f1ff
}

func tableIsClusterContinuation(r rune) bool {
	return r == '\ufe0e' || r == '\ufe0f' || (r >= 0x1f3fb && r <= 0x1f3ff) || unicode.Is(unicode.Mn, r) || unicode.Is(unicode.Mc, r) || unicode.Is(unicode.Me, r)
}

func tablePrefix(value string, width int) string {
	if width <= 0 {
		return ""
	}
	current := 0
	for index := 0; index < len(value); {
		end, clusterWidth := tableCluster(value, index)
		if current+clusterWidth > width {
			return value[:index]
		}
		current += clusterWidth
		index = end
	}
	return value
}

func padTableCell(value string, width int) string {
	padding := width - tableDisplayWidth(value)
	if padding <= 0 {
		return value
	}
	return value + strings.Repeat(" ", padding)
}

// tableStatus renders the Status/SWE % cell, ending with a single-character
// source marker ("v" for vals.ai, "s" for swebench.com — model.ScoreSourceMarker)
// whenever the active row's score came from one of the two SWE-bench sources,
// so a reader never has to guess which measurement protocol produced a given
// number just by looking at the table or the TUI list.
func tableStatus(m model.Model) string {
	if m.Unmapped {
		return "unmapped (no benchmark identity)"
	}
	status := m.ScoreLabel
	if status == "" {
		status = "No score"
	} else {
		status += model.ScoreSourceMarker(m.Score)
	}
	return plainTableText(status)
}

func tableClaude(m model.Model) string {
	return refresh.ClaudeEquivalent(m)
}

// scoreColumnHeader names the Status column after the experiment it is
// currently showing. The name is never generic ("Score"): the whole point of
// separate views is that the reader can tell at a glance which of the three
// numbers is on screen, and "GPQA %" next to "SWE %" is the only thing that
// distinguishes two columns that otherwise print identical-looking
// percentages. It is shared by the CLI table and the TUI list header so the
// two can never drift apart.
func scoreColumnHeader(scoreSource string) string {
	switch scoreSource {
	case scoreSourceArena:
		return "Arena Elo"
	case scoreSourceGeneral:
		return "GPQA %"
	default:
		return "SWE %"
	}
}

// tableClaudeForSource neutralizes the Claude cell for haiku/free-tier rows
// when the active score source is not SWE-bench. The calibration this
// depends on lives in one place, refresh.ClaudeEquivalentForSource, which
// report's document renderer shares — see its doc comment for why.
func tableClaudeForSource(m model.Model, source string) string {
	return refresh.ClaudeEquivalentForSource(m, source)
}

func tableNote(m model.Model) string {
	if m.Note == "" || m.Note == notes.NeedsReview {
		return ""
	}
	return plainTableText(m.Note)
}

// tableNoteForLang is tableNote for a chosen display language. tableNote
// itself is left untouched — it has a direct test call site pinned to its
// exact 1-argument signature (the TUI list's own Note column, out of scope
// here — see docs/agents' notes on the Detail-screen-only bilingual note
// design) — so this is a sibling, not a change, matching the *ForLang
// convention used throughout the detail screen.
//
// Russian returns tableNote(m) verbatim, byte-identical to today. Any other
// language prefers the curated NoteEN translation, run through the same
// empty/NeedsReview guard and plainTableText treatment tableNote applies to
// Note, and silently falls back to the Russian text when no translation has
// been written yet — see notes.LocalizedText for why silent fallback, not a
// marker, is the chosen behavior.
func tableNoteForLang(m model.Model, lang string) string {
	if lang == "ru" {
		return tableNote(m)
	}
	if m.NoteEN == "" || m.NoteEN == notes.NeedsReview {
		return tableNote(m)
	}
	return plainTableText(m.NoteEN)
}

func manufacturerName(m model.Model) string {
	if provider := strings.TrimSpace(m.Provider); provider != "" && !model.IsPlaceholder(provider) {
		return provider
	}
	if m.ArenaScore != nil && m.ArenaScore.IdentityStatus == model.IdentityExact && strings.TrimSpace(m.ArenaScore.Provider) != "" {
		if provider := strings.TrimSpace(m.ArenaScore.Provider); !model.IsPlaceholder(provider) {
			return provider
		}
	}
	if owner := strings.TrimSpace(m.Owner); owner != "" && !model.IsPlaceholder(owner) {
		return owner
	}
	return model.ProviderLabel(m.Slug, m.Provider)
}

func manufacturerBadge(name string) string {
	return manufacturerBadgeWithIcons(name, config.DefaultIconConfig())
}

func manufacturerDisplay(m model.Model) string {
	return manufacturerDisplayWithIcons(m, config.DefaultIconConfig())
}

func manufacturerBadgeWithIcons(name string, icons config.IconConfig) string {
	return icons.Icon(name)
}

const manufacturerIconSlotWidth = 2

func manufacturerIconSlot(icon string) string {
	return icon + strings.Repeat(" ", max(0, manufacturerIconSlotWidth-tableDisplayWidth(icon)))
}

func manufacturerDisplayWithIcons(m model.Model, icons config.IconConfig) string {
	return manufacturerDisplayWithIconsAndGaps(m, icons, config.DefaultIconGaps(), int(config.DefaultIconGap))
}

func manufacturerDisplayWithIconsAndGap(m model.Model, icons config.IconConfig, iconGap int) string {
	return manufacturerDisplayWithIconsAndGaps(m, icons, nil, iconGap)
}

func manufacturerDisplayWithIconsAndGaps(m model.Model, icons config.IconConfig, iconGaps config.IconGaps, globalGap int) string {
	name := manufacturerName(m)
	if name == "" {
		return manufacturerBadgeWithIcons("", icons)
	}
	return manufacturerIconSlot(manufacturerBadgeWithIcons(name, icons)) + strings.Repeat(" ", iconGaps.EffectiveGap(name, globalGap)) + strings.TrimSpace(name)
}

func modelIdentityWithIcons(m model.Model, icons config.IconConfig) string {
	return modelIdentityWithIconsAndGaps(m, icons, config.DefaultIconGaps(), int(config.DefaultIconGap))
}

func modelIdentityWithIconsAndGap(m model.Model, icons config.IconConfig, iconGap int) string {
	return modelIdentityWithIconsAndGaps(m, icons, nil, iconGap)
}

func modelIdentityWithIconsAndGaps(m model.Model, icons config.IconConfig, iconGaps config.IconGaps, globalGap int) string {
	return joinTerminalWords(manufacturerDisplayWithIconsAndGaps(m, icons, iconGaps, globalGap), m.DisplayName, 1)
}

func joinTerminalWords(left, right string, gap int) string {
	return strings.TrimRightFunc(left, unicode.IsSpace) + strings.Repeat(" ", max(0, gap)) + strings.TrimLeftFunc(right, unicode.IsSpace)
}

func plainTableText(value string) string {
	for _, marker := range []string{"**", "__", "`"} {
		value = strings.ReplaceAll(value, marker, "")
	}
	value = strings.ReplaceAll(value, "|", "/")
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, value)
}

// plainDetailText sanitises a free-prose block the same way plainTableText
// does — markdown markers stripped, pipes replaced, control runes (raw ANSI
// escapes, tabs, carriage returns, and the like) neutralised — except it
// keeps a real newline alive instead of collapsing it to a space. It exists
// for the TUI detail screen, where the output wrapper's paragraph-splitting branch
// needs to actually see a "\n\n" to preserve it; plainTableText itself stays
// untouched because table cells are genuinely one line and must keep
// collapsing newlines.
func plainDetailText(value string) string {
	for _, marker := range []string{"**", "__", "`"} {
		value = strings.ReplaceAll(value, marker, "")
	}
	value = strings.ReplaceAll(value, "|", "/")
	return strings.Map(func(r rune) rune {
		if r == '\n' {
			return r
		}
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, value)
}

func renderTable(models []model.Model, width int, showSlug bool) string {
	return renderTableMode(models, width, showSlug, "notes", scoreSourceDefault)
}

func renderTableMode(models []model.Model, width int, showSlug bool, columnMode string, scoreSource string) string {
	return renderTableModeWithIcons(models, width, showSlug, columnMode, scoreSource, config.DefaultIconConfig())
}

func renderTableModeWithIcons(models []model.Model, width int, showSlug bool, columnMode string, scoreSource string, icons config.IconConfig) string {
	return renderTableModeWithIconsAndNameWidth(models, width, showSlug, columnMode, scoreSource, icons, config.DefaultNameWidth)
}

func renderTableModeWithIconsAndNameWidth(models []model.Model, width int, showSlug bool, columnMode string, scoreSource string, icons config.IconConfig, nameWidth int) string {
	return renderTableModeWithIconsAndNameWidthAndGaps(models, width, showSlug, columnMode, scoreSource, icons, nameWidth, int(config.DefaultIconGap), config.DefaultIconGaps())
}

func renderTableModeWithIconsAndNameWidthAndGap(models []model.Model, width int, showSlug bool, columnMode string, scoreSource string, icons config.IconConfig, nameWidth, iconGap int) string {
	return renderTableModeWithIconsAndNameWidthAndGaps(models, width, showSlug, columnMode, scoreSource, icons, nameWidth, iconGap, nil)
}

func renderTableModeWithIconsAndNameWidthAndGaps(models []model.Model, width int, showSlug bool, columnMode string, scoreSource string, icons config.IconConfig, nameWidth, iconGap int, iconGaps config.IconGaps) string {
	identityHeader := "Name"
	if showSlug {
		identityHeader = "Slug"
	}
	columnHeader := "Task fit"
	if columnMode == "notes" {
		columnHeader = "Note"
	}
	scoreHeader := scoreColumnHeader(scoreSource)
	headers := []string{identityHeader, "Claude", scoreHeader, "QP/$M", "Ctx tok", "In $/M", "Out $/M", columnHeader}
	rows := make([][]string, 0, len(models))
	maxClaudeWidth := 0
	maxScoreWidth := 0
	maxQualityWidth := 0
	maxNoteWidth := 0
	for _, m := range models {
		identity := m.DisplayName
		if showSlug {
			identity = m.Slug
		} else {
			identity = modelIdentityWithIconsAndGaps(m, icons, iconGaps, iconGap)
		}
		last := tableTaskFit(m, columnMode)
		values := []string{identity, tableClaudeForSource(m, scoreSource), tableStatus(m), m.QualityPriceLabel, pricing.FormatContext(m.Context), tablePrice(m, m.InPerM), tablePrice(m, m.OutPerM), last}
		for i := range values {
			values[i] = plainTableText(values[i])
		}
		rows = append(rows, values)
		maxClaudeWidth = max(maxClaudeWidth, tableDisplayWidth(values[1]))
		maxScoreWidth = max(maxScoreWidth, tableDisplayWidth(values[2]))
		maxQualityWidth = max(maxQualityWidth, tableDisplayWidth(values[3]))
		maxNoteWidth = max(maxNoteWidth, tableDisplayWidth(values[7]))
	}
	nameWidth = max(1, min(nameWidth, config.MaxNameWidth))
	// Status/score and Quality/Price are content-aware like Claude and Note
	// below, but capped at diagnosticColumnWidthCap: their normal content is
	// a short number or percentage, and the occasional much longer value
	// ("unmapped (no benchmark identity)", a manual override annotation, an
	// "n/a (variant mismatch)"-style reason) is a rare diagnostic string that
	// this project already truncates with "..." rather than letting it
	// consume the rest of the table's width budget — Quality/Price has done
	// this since before this change; Status/score is newly protected here,
	// which is the actual bug fix: its hardcoded minimum of 6 was one
	// character short of a realistic "100.0%v" value.
	scoreColumnWidth := max(tableDisplayWidth(headers[2]), min(maxScoreWidth, diagnosticColumnWidthCap))
	qualityColumnWidth := max(tableDisplayWidth(headers[3]), min(maxQualityWidth, diagnosticColumnWidthCap))
	preferred := []int{nameWidth, max(tableDisplayWidth(headers[1]), maxClaudeWidth), scoreColumnWidth, qualityColumnWidth, max(7, tableDisplayWidth(headers[4])), 9, 10, max(tableDisplayWidth(headers[7]), maxNoteWidth)}
	minimum := []int{min(30, nameWidth), max(tableDisplayWidth(headers[1]), maxClaudeWidth), scoreColumnWidth, 5, 7, 9, 10, max(tableDisplayWidth(headers[7]), maxNoteWidth)}
	// Claude keeps its full width; structural columns and the selected last column use compact fallback.
	// (Status/score falls back to the same 1-column compact minimum as the other structural columns here —
	// this extreme-narrow path is unchanged by this fix; only the >minTableWidth preferred/minimum path above is.)
	compactMinimum := []int{4, max(1, maxClaudeWidth), 1, 3, 1, 1, 1, max(1, maxNoteWidth)}
	widths := append([]int(nil), preferred...)
	target := width - (3*len(widths) + 1)
	if width <= minTableWidth {
		minimum = compactMinimum
	}
	if target < sum(widths) {
		deficit := sum(widths) - target
		for _, index := range []int{0, 1, 4, 5, 6, 7, 3, 2} {
			shrink := min(widths[index]-minimum[index], deficit)
			widths[index] -= shrink
			deficit -= shrink
			if deficit == 0 {
				break
			}
		}
	} else if target > sum(widths) {
		widths[4] += target - sum(widths)
	}
	var b strings.Builder
	separator := func() {
		b.WriteString("+")
		for _, columnWidth := range widths {
			b.WriteString(strings.Repeat("-", columnWidth+2))
			b.WriteString("+")
		}
		b.WriteByte('\n')
	}
	row := func(values []string) {
		b.WriteString("|")
		for i, value := range values {
			if i == 0 {
				value = truncateTable(value, widths[i])
			} else {
				value = truncateTable(value, widths[i])
			}
			b.WriteString(" " + padTableCell(value, widths[i]) + " |")
		}
		b.WriteByte('\n')
	}
	separator()
	row(headers)
	separator()
	for _, values := range rows {
		row(values)
	}
	separator()
	return b.String()
}

func tableTaskFit(m model.Model, mode string) string {
	if mode == "notes" {
		return tableNote(m)
	}
	if len(m.TaskFit) == 0 {
		return "n/a"
	}
	if mode == "long" {
		return strings.Join(m.TaskFit, " + ")
	}
	short := make([]string, 0, len(m.TaskFit))
	for _, keyword := range m.TaskFit {
		code, _ := filterpkg.TaskFitCode(keyword)
		short = append(short, code)
	}
	return strings.Join(short, "")
}

func min(left, right int) int {
	if left < right {
		return left
	}
	return right
}

func sum(values []int) int {
	total := 0
	for _, value := range values {
		total += value
	}
	return total
}

func max(left, right int) int {
	if left > right {
		return left
	}
	return right
}

// tablePrice keeps a model without per-token pricing from reading as $0.
func tablePrice(m model.Model, perMillion float64) string {
	if m.NoPrice {
		return "n/a"
	}
	return pricing.FormatPrice(perMillion)
}
