// Command openrouter regenerates docs/openrouter-model-comparison.md from live
// OpenRouter prices and benchmark leaderboards.
package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/spf13/cobra"
	"golang.org/x/term"

	"github.com/sboborikin/openrouter-model-tracker/internal/config"
	"github.com/sboborikin/openrouter-model-tracker/internal/model"
	"github.com/sboborikin/openrouter-model-tracker/internal/notes"
	"github.com/sboborikin/openrouter-model-tracker/internal/open"
	"github.com/sboborikin/openrouter-model-tracker/internal/pricehistory"
	"github.com/sboborikin/openrouter-model-tracker/internal/pricing"
	"github.com/sboborikin/openrouter-model-tracker/internal/ranking"
	"github.com/sboborikin/openrouter-model-tracker/internal/refresh"
)

// version is overridden at build time via -ldflags "-X main.version=...".
var version = "dev"

func progressWriter(out io.Writer) func(refresh.ProgressEvent) {
	file, isFile := out.(*os.File)
	return progressWriterWithTTY(out, isFile && term.IsTerminal(int(file.Fd())))
}

// chartWidth sizes the `history --format report` bar charts to the real
// terminal width when out is a TTY (leaving a small margin so the plot
// never touches the edge), and falls back to pricehistory's own default
// otherwise — piped/redirected output, or a non-*os.File writer such as a
// test's bytes.Buffer.
func chartWidth(out io.Writer) int {
	file, ok := out.(*os.File)
	if !ok || !term.IsTerminal(int(file.Fd())) {
		return pricehistory.DefaultChartWidth
	}
	width, _, err := term.GetSize(int(file.Fd()))
	if err != nil || width <= 0 {
		return pricehistory.DefaultChartWidth
	}
	return width - 2
}

func progressWriterWithTTY(out io.Writer, tty bool) func(refresh.ProgressEvent) {
	return func(event refresh.ProgressEvent) {
		if tty {
			width := event.Completed
			bar := strings.Repeat("#", width) + strings.Repeat("-", event.Total-width)
			fmt.Fprintf(out, "\rRefresh [%s] %d/%d completed, %d remaining", bar, event.Completed, event.Total, event.Remaining)
			if event.Remaining == 0 {
				fmt.Fprintln(out)
			}
			return
		}
		status := "completed"
		if event.Err != nil {
			status = "failed"
		}
		fmt.Fprintf(out, "Refresh: %s %s (%d/%d completed, %d remaining)\n", event.Job, status, event.Completed, event.Total, event.Remaining)
	}
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := newRootCmd().ExecuteContext(ctx); err != nil {
		fmt.Fprintln(os.Stderr, "openrouter:", err)
		os.Exit(1)
	}
}

// resolveOptions merges the config file with the flags. A flag always wins.
func resolveOptions(cfgPath, dataDir, output string) (refresh.Options, error) {
	cfg, err := config.Load(cfgPath)
	if err != nil {
		return refresh.Options{}, err
	}
	ttl, err := cfg.Cache.EffectiveTTL()
	if err != nil {
		return refresh.Options{}, err
	}
	timeout, err := cfg.Cache.EffectiveRequestTimeout()
	if err != nil {
		return refresh.Options{}, err
	}
	opts := refresh.Options{DataDir: resolveConfigPath(cfgPath, cfg.DataDir), OutputPath: resolveConfigPath(cfgPath, cfg.DefaultOutput), CacheTTL: ttl, CacheTTLSet: cfg.Cache.TTLSet, RequestTimeout: timeout, RequestTimeoutSet: cfg.Cache.RequestTimeoutSet}
	if dataDir != "" {
		opts.DataDir = dataDir
	}
	if output != "" {
		opts.OutputPath = output
	}
	opts.CacheDir = cfg.Cache.EffectiveDir()
	if !filepath.IsAbs(opts.CacheDir) {
		opts.CacheDir = filepath.Join(opts.DataDir, opts.CacheDir)
	}
	if opts.DataDir == "" {
		return opts, errors.New("нет каталога данных: передай --data-dir или задай data_dir в конфиге")
	}
	if opts.OutputPath == "" {
		return opts, errors.New("нет пути вывода: передай --output или задай default_output в конфиге")
	}
	return opts, nil
}

func resolveDataDir(cfgPath, dataDir string) (string, error) {
	cfg, err := config.Load(cfgPath)
	if err != nil {
		return "", err
	}
	if dataDir != "" {
		return dataDir, nil
	}
	if cfg.DataDir == "" {
		return "", errors.New("нет каталога данных: передай --data-dir или задай data_dir в конфиге")
	}
	return resolveConfigPath(cfgPath, cfg.DataDir), nil
}

func resolveTUIOptions(cfgPath, dataDir, output string) (refresh.Options, error) {
	dir, err := resolveDataDir(cfgPath, dataDir)
	if err != nil {
		return refresh.Options{}, err
	}
	cfg, err := config.Load(cfgPath)
	if err != nil {
		return refresh.Options{}, err
	}
	if output == "" {
		output = resolveConfigPath(cfgPath, cfg.DefaultOutput)
	}
	ttl, err := cfg.Cache.EffectiveTTL()
	if err != nil {
		return refresh.Options{}, err
	}
	timeout, err := cfg.Cache.EffectiveRequestTimeout()
	if err != nil {
		return refresh.Options{}, err
	}
	cacheDir := cfg.Cache.EffectiveDir()
	if !filepath.IsAbs(cacheDir) {
		cacheDir = filepath.Join(dir, cacheDir)
	}
	return refresh.Options{DataDir: dir, OutputPath: output, CacheDir: cacheDir, CacheTTL: ttl, CacheTTLSet: cfg.Cache.TTLSet, RequestTimeout: timeout, RequestTimeoutSet: cfg.Cache.RequestTimeoutSet}, nil
}

func resolveMixedUtilityConfig(cfgPath string) (ranking.Compiled, error) {
	cfg, err := config.Load(cfgPath)
	if err != nil {
		return ranking.Compiled{}, err
	}
	return cfg.CompiledMixedUtility()
}

// resolvePricingMixWeights reads pricing.mix_input_weight/mix_output_weight,
// the input:output blend the displayed Quality/Price column uses — separate
// from resolveMixedUtilityConfig's ranking.mixed_utility.price weighting,
// which only feeds the mixed-utility ranking formula's own internal terms.
func resolvePricingMixWeights(cfgPath string) (float64, float64, error) {
	cfg, err := config.Load(cfgPath)
	if err != nil {
		return 0, 0, err
	}
	return cfg.Pricing.EffectiveMixWeights()
}

func resolveTUIFilter(flagValue string, flagSet bool, savedValue string, savedSet bool, defaultValue string) string {
	if flagSet {
		return flagValue
	}
	if savedSet && !isLegacyTUIFilter(savedValue) {
		return savedValue
	}
	return defaultValue
}

// v1.13.30 and earlier could persist these values without user intent.
func isLegacyTUIFilter(value string) bool {
	return strings.TrimSpace(value) == "" || strings.TrimSpace(value) == "has-q/p"
}

// htmlPathFor returns the sibling HTML path for a document path by replacing
// its extension. It refuses to return the input unchanged: under --format
// both that would publish the HTML over the Markdown artifact and destroy it.
func htmlPathFor(p string) (string, error) {
	out := strings.TrimSuffix(p, filepath.Ext(p)) + ".html"
	if out == p {
		return "", fmt.Errorf("--format both нужен markdown-путь вывода, получен %s: передай --format html --output %s", p, p)
	}
	return out, nil
}

// Config-relative paths are anchored to the config file, not the caller's cwd.
func resolveConfigPath(cfgPath, value string) string {
	if value == "" || filepath.IsAbs(value) {
		return value
	}
	return filepath.Join(filepath.Dir(cfgPath), value)
}

func parseSince(value string) (time.Time, error) {
	if value == "" {
		return time.Time{}, nil
	}
	if parsed, err := time.Parse(time.RFC3339, value); err == nil {
		return parsed, nil
	}
	parsed, err := time.Parse("2006-01-02", value)
	if err != nil {
		return time.Time{}, fmt.Errorf("--since must be RFC3339 or YYYY-MM-DD: %w", err)
	}
	return parsed, nil
}

// renderHistory implements the `history` CLI command's three formats:
// "markdown"/"tsv" dump every observation (across all models unless
// --model narrows it) as a machine-friendly change log, and "report"
// renders a human-readable deduplicated price table — every tracked model
// aggregated into one flat table by default, or, with --model, a single
// model's table plus a labeled bar chart
// (pricehistory.RenderModelReport) — width caps the single-model report's
// chart columns and is ignored by the other two formats and by the
// aggregate report.
func renderHistory(h *pricehistory.History, modelSlug, since, format string, width int) (string, error) {
	if format != "markdown" && format != "tsv" && format != "report" {
		return "", fmt.Errorf("--format must be markdown, tsv, or report")
	}
	cutoff, err := parseSince(since)
	if err != nil {
		return "", err
	}
	if format == "report" {
		filtered := pricehistory.FilterSince(h, cutoff)
		if modelSlug == "" {
			// Unlike `table`, `history` needs no shouldPage-dependent width
			// bounding here: the pager doesn't change cmd.OutOrStdout(), a
			// single-model chart already sizes itself via
			// chartWidth(cmd.OutOrStdout()), and the aggregate table is
			// *meant* to exceed the terminal width and be scrolled with
			// less -S — that's intentional, not a bug to fix later.
			return pricehistory.RenderAllModelsReport(filtered), nil
		}
		return pricehistory.RenderModelReport(filtered, modelSlug, width), nil
	}
	previous := make(map[string]pricehistory.Price)
	var b strings.Builder
	if format == "markdown" {
		b.WriteString("| timestamp | slug | input $/M | output $/M | context | long-context threshold | override input $/M | override output $/M | change |\n|---|---|---:|---:|---:|---:|---:|---:|---|\n")
	} else {
		b.WriteString("timestamp\tslug\tinput_per_million\toutput_per_million\tcontext\tlong_context_min_tokens\tlong_context_input_per_million\tlong_context_output_per_million\tchange\n")
	}
	rows := 0
	for _, observation := range h.Observations {
		if !cutoff.IsZero() && observation.ObservedAt.Before(cutoff) {
			for slug, price := range observation.Prices {
				previous[slug] = price
			}
			continue
		}
		slugs := make([]string, 0, len(observation.Prices))
		for slug := range observation.Prices {
			if modelSlug == "" || modelSlug == slug {
				slugs = append(slugs, slug)
			}
		}
		sort.Strings(slugs)
		for _, slug := range slugs {
			price := observation.Prices[slug]
			change := ""
			if before, ok := previous[slug]; ok && !pricehistory.Equal(before, price) {
				// The `history` CLI command's output is English-only (see
				// the header rows above), so lang is always "" here — never
				// the TUI's own language toggle, which this command has no
				// concept of.
				change = fmt.Sprintf("%s -> %s", pricehistory.Format(before, ""), pricehistory.Format(price, ""))
			}
			if format == "markdown" {
				threshold, overrideIn, overrideOut := "", "", ""
				if price.HasOverride {
					threshold = pricing.FormatContext(price.OverrideMinTokens) + "+"
					overrideIn, overrideOut = pricing.FormatPrice(price.OverrideInPerM), pricing.FormatPrice(price.OverrideOutPerM)
				}
				b.WriteString(fmt.Sprintf("| %s | %s | %s | %s | %d | %s | %s | %s | %s |\n", observation.ObservedAt.UTC().Format(time.RFC3339), slug, historyPriceCell(price, pricing.FormatPrice(price.InPerM)), historyPriceCell(price, pricing.FormatPrice(price.OutPerM)), price.Context, threshold, overrideIn, overrideOut, change))
			} else {
				threshold, overrideIn, overrideOut := "", "", ""
				if price.HasOverride {
					threshold = strconv.Itoa(price.OverrideMinTokens)
					overrideIn, overrideOut = strconv.FormatFloat(price.OverrideInPerM, 'f', -1, 64), strconv.FormatFloat(price.OverrideOutPerM, 'f', -1, 64)
				}
				b.WriteString(strings.Join([]string{observation.ObservedAt.UTC().Format(time.RFC3339), slug, historyPriceCell(price, strconv.FormatFloat(price.InPerM, 'f', -1, 64)), historyPriceCell(price, strconv.FormatFloat(price.OutPerM, 'f', -1, 64)), strconv.Itoa(price.Context), threshold, overrideIn, overrideOut, change}, "\t") + "\n")
			}
			rows++
		}
		for slug, price := range observation.Prices {
			previous[slug] = price
		}
	}
	if rows == 0 {
		return "No price history, or no observations match the current filters.\n", nil
	}
	return b.String(), nil
}

func newRootCmd() *cobra.Command {
	var (
		cfgPath          string
		dataDir          string
		output           string
		dryRun           bool
		tableSort        string
		tableReverse     bool
		tableLimit       int
		tableNoPager     bool
		tableShowSlug    bool
		tableTaskFit     string
		tableNotes       bool
		tableFilters     []string
		tableRanking     string
		tableScoreSource string
		forceRefresh     bool

		reportOpen        bool
		reportRefresh     bool
		reportSort        string
		reportRanking     string
		reportScoreSource string
		reportFormat      string
	)

	root := &cobra.Command{
		Use:     "openrouter",
		Version: version,
		Short:   "Regenerate the OpenRouter model comparison from live prices and benchmark leaderboards",
		Long: fmt.Sprintf("Version: %s\n\n", version) +
			"openrouter collects prices and context from the public OpenRouter API, and scores from swebench.com,\n" +
			"vals.ai (SWE-bench Verified and GPQA Diamond) and the Arena leaderboard dataset using the manual model-map.tsv mapping,\n" +
			"then regenerates the markdown document.\n" +
			"Prose lives in notes.yaml: edits to the .md file itself will be overwritten on the next run.\n" +
			"The tui subcommand also supports optional per-model feedback ratings and a personal \"My ratings\" view (hotkey M).",
		SilenceUsage: true,
	}
	root.CompletionOptions.DisableDefaultCmd = true
	root.BashCompletionFunction = "complete -o default -F __start_openrouter omt"
	root.ValidArgsFunction = func(cmd *cobra.Command, _ []string, toComplete string) ([]string, cobra.ShellCompDirective) {
		var aliases []string
		for _, subCmd := range cmd.Commands() {
			if !subCmd.IsAvailableCommand() || len(subCmd.Aliases) == 0 {
				continue
			}
			for _, alias := range subCmd.Aliases {
				if strings.HasPrefix(alias, toComplete) {
					aliases = append(aliases, cobra.CompletionWithDesc(alias, "alias for "+subCmd.Name()))
				}
			}
		}
		return aliases, cobra.ShellCompDirectiveNoFileComp
	}
	root.PersistentFlags().StringVar(&cfgPath, "config", config.DefaultPath(), "path to config.yaml")
	root.PersistentFlags().StringVar(&dataDir, "data-dir", "", "project directory with model-map.tsv, notes.yaml, and cache/ (overrides config)")

	runRefresh := func(cmd *cobra.Command, dry bool) error {
		opts, err := resolveOptions(cfgPath, dataDir, output)
		if err != nil {
			return err
		}
		opts.DryRun = dry
		opts.ForceRefresh = forceRefresh
		opts.Progress = progressWriter(cmd.ErrOrStderr())
		report, err := refresh.Run(cmd.Context(), opts)
		// Print the report exactly once: on error, only if there is
		// something in it to show (Warnings survive even a hard failure);
		// on success, always.
		if err != nil {
			if refresh.IsPostCommitCleanupError(err) {
				fmt.Fprintln(cmd.OutOrStdout(), "⚠️ Данные опубликованы, но очистка временных и резервных файлов не завершилась.")
			}
			if len(report.Warnings) > 0 {
				fmt.Fprint(cmd.OutOrStdout(), report.String())
			}
			return err
		}
		fmt.Fprint(cmd.OutOrStdout(), report.String())
		if !dry {
			fmt.Fprintf(cmd.OutOrStdout(), "📄 Записано: %s\n", opts.OutputPath)
		}
		return nil
	}

	refreshCmd := &cobra.Command{
		Use:     "refresh",
		Aliases: []string{"update", "up"},
		Short:   "Fetch fresh data and overwrite the document",
		Args:    cobra.NoArgs,
		RunE:    func(cmd *cobra.Command, _ []string) error { return runRefresh(cmd, dryRun) },
	}
	refreshCmd.Flags().StringVar(&output, "output", "", "path to generated markdown (overrides config)")
	refreshCmd.Flags().BoolVar(&dryRun, "dry-run", false, "write nothing: neither the document nor the snapshot")
	refreshCmd.Flags().BoolVar(&forceRefresh, "force", false, "bypass HTTP TTL and validate all four sources; fallback is only used by ordinary refresh")

	checkCmd := &cobra.Command{
		Use:   "check",
		Short: "Report only: new candidates, removed slugs, and notes.yaml gaps; write nothing",
		Args:  cobra.NoArgs,
		RunE:  func(cmd *cobra.Command, _ []string) error { return runRefresh(cmd, true) },
	}
	checkCmd.Flags().StringVar(&output, "output", "", "path to generated markdown (used only to validate config)")

	var historyModel, historySince, historyFormat string
	var historyNoPager bool
	historyCmd := &cobra.Command{
		Use:   "history",
		Short: "Show price history",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			dir, err := resolveDataDir(cfgPath, dataDir)
			if err != nil {
				return err
			}
			history, err := pricehistory.Load(pricehistory.Path(dir))
			if err != nil {
				return err
			}
			output, err := renderHistory(history, historyModel, historySince, historyFormat, chartWidth(cmd.OutOrStdout()))
			if err != nil {
				return err
			}
			// Paging applies to all three formats, not just report: it's an
			// output-transport concern, and markdown (tens of thousands of
			// lines across all models) needs it most. Piped/redirected
			// output bypasses the pager automatically via shouldPage.
			page := shouldPage(cmd.OutOrStdout(), historyNoPager)
			return writePagedOutput(output, cmd.OutOrStdout(), cmd.ErrOrStderr(), page)
		},
	}
	historyCmd.Flags().StringVar(&historyModel, "model", "", "filter by slug")
	historyCmd.Flags().StringVar(&historySince, "since", "", "show observations after RFC3339 or YYYY-MM-DD")
	historyCmd.Flags().StringVar(&historyFormat, "format", "report",
		"format: report (deduplicated, column-aligned price table; all models, or one "+
			"model plus bar charts with --model), markdown (full per-observation change "+
			"log), or tsv (machine-readable change log)")
	historyCmd.Flags().BoolVar(&historyNoPager, "no-pager", false, "do not use less in a TTY")

	tableCmd := &cobra.Command{
		Use:                "table",
		Short:              "Show local model data as a plain-text table",
		DisableFlagParsing: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 1 && (args[0] == "--help" || args[0] == "-h") {
				return cmd.Help()
			}
			if err := parseTableArgs(args, cmd.Flags()); err != nil {
				return err
			}
			cfg, err := config.Load(cfgPath)
			if err != nil {
				return err
			}
			if !cmd.Flags().Changed("sort") && cfg.Table.Sort != "" {
				tableSort = cfg.Table.Sort
			}
			if !cmd.Flags().Changed("ranking") && cfg.Table.Ranking != "" {
				tableRanking = cfg.Table.Ranking
			}
			if !cmd.Flags().Changed("score-source") && cfg.Table.ScoreSource != "" {
				tableScoreSource = cfg.Table.ScoreSource
			}
			if !cmd.Flags().Changed("limit") && cfg.Table.Limit != 0 {
				tableLimit = cfg.Table.Limit
			}
			if !cmd.Flags().Changed("task-fit") && cfg.Table.TaskFit != "" {
				tableTaskFit = cfg.Table.TaskFit
			}
			if !cmd.Flags().Changed("filter") {
				tableFilters = []string{cfg.DefaultFilter}
			}
			if cmd.Flags().Changed("limit") && tableLimit < 0 {
				return fmt.Errorf("table: limit must be non-negative, got %d", tableLimit)
			}
			if tableNotes && cmd.Flags().Changed("task-fit") {
				return errors.New("table: --notes cannot be combined with --task-fit")
			}
			if tableTaskFit != "short" && tableTaskFit != "long" {
				return fmt.Errorf("table: invalid --task-fit %q; allowed values: short, long", tableTaskFit)
			}
			if err := validateScoreSource(tableScoreSource); err != nil {
				return err
			}
			dir, err := resolveDataDir(cfgPath, dataDir)
			if err != nil {
				return err
			}
			compiledRanking, err := resolveMixedUtilityConfig(cfgPath)
			if err != nil {
				return err
			}
			mixInputWeight, mixOutputWeight, err := resolvePricingMixWeights(cfgPath)
			if err != nil {
				return err
			}
			tableOpts, err := resolveTUIOptions(cfgPath, dataDir, output)
			if err != nil {
				return err
			}
			if err := ensureLocalSnapshot(cmd.Context(), cmd.OutOrStdout(), dir, tableOpts); err != nil {
				return err
			}
			models, err := loadLocalModelsForSource(dir, tableScoreSource)
			if err != nil {
				return err
			}
			models, err = filterTableModels(models, tableFilters)
			if err != nil {
				return err
			}
			tableRanking = normalizeRanking(tableRanking)
			if err := sortTableModelsWithRankingAndConfig(models, tableSort, tableReverse, tableRanking, compiledRanking, mixInputWeight, mixOutputWeight); err != nil {
				return err
			}
			models = limitTableModels(models, tableLimit)
			width, err := tableWidth()
			if err != nil {
				return err
			}
			page := shouldPage(cmd.OutOrStdout(), tableNoPager)
			mode := tableTaskFit
			if tableNotes {
				mode = "notes"
			}
			output := renderTableModeWithIconsAndNameWidthAndGaps(models, width, tableShowSlug, mode, tableScoreSource, cfg.Icons, cfg.Table.EffectiveNameWidth(), cfg.Table.EffectiveIconGap(), cfg.Table.IconGaps)
			output += "\nSort: " + tableSort
			if tableRanking != rankingLegacy {
				output += "\nRanking: " + rankingLabel(tableRanking)
			}
			if tableScoreSource != scoreSourceDefault {
				output += "\nScore source: " + scoreSourceLabel(tableScoreSource)
			}
			return writePagedOutput(output, cmd.OutOrStdout(), cmd.ErrOrStderr(), page)
		},
	}
	tableCmd.Flags().StringVarP(&tableSort, "sort", "s", "utility", "sort by: "+tableSortHelp)
	tableCmd.Flags().StringVar(&tableRanking, "ranking", rankingDefault, "ranking mode: legacy (q/p); tier or tier-priority; mixed or mixed-utility; default mixed-utility")
	tableCmd.Flags().StringVar(&tableScoreSource, "score-source", scoreSourceDefault, "score source for Status and ranking: swebench (SWE-bench Verified), arena (LMArena Elo) or general (GPQA Diamond); the three are never mixed")
	tableCmd.Flags().BoolVarP(&tableReverse, "reverse", "R", false, "reverse the primary sort order")
	tableCmd.Flags().IntVarP(&tableLimit, "limit", "n", -1, "show only the first N models after sorting; 0 means unlimited; standalone -N is shorthand for -n N")
	tableCmd.Flags().StringArrayVarP(&tableFilters, "filter", "f", nil, "filter: paid/free/scored, tier:VALUE[,VALUE...] or task_fit:K1,K2,... or task_fit:; tier CSV values use OR; task_fit CSV keywords use OR; repeated predicates combine with other filters via AND; quality is 0..100 or 0..1 fraction")
	tableCmd.Flags().BoolVar(&tableNoPager, "no-pager", false, "do not use less in a TTY")
	tableCmd.Flags().BoolVarP(&tableShowSlug, "slug", "S", false, "show Slug instead of Name as the first column")
	tableCmd.Flags().StringVar(&tableTaskFit, "task-fit", "short", "task-fit display: short (IDFT, no plus signs); long: implement + debug + refactor + test; taxonomy: implement, plan, research, debug, audit, refactor, test")
	tableCmd.Flags().BoolVar(&tableNotes, "notes", false, "show the legacy Note column instead of Task fit")

	var tuiRefreshInterval time.Duration
	var tuiSort string
	var tuiReverse bool
	var tuiFilter string
	var tuiLimit int
	var tuiShowSlug bool
	var tuiRanking string
	var tuiScoreSource string
	tuiCmd := &cobra.Command{
		Use: "tui", Short: "Browse local model data in an interactive terminal table; M toggles a personal \"My ratings\" view", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			cfg, err := config.Load(cfgPath)
			if err != nil {
				return err
			}
			if !cmd.Flags().Changed("refresh-interval") {
				tuiRefreshInterval, err = cfg.TUI.EffectiveRefreshInterval()
				if err != nil {
					return err
				}
			}
			if !cmd.Flags().Changed("sort") && cfg.TUI.Sort != "" {
				tuiSort = cfg.TUI.Sort
			}
			if !cmd.Flags().Changed("ranking") && cfg.TUI.Ranking != "" {
				tuiRanking = cfg.TUI.Ranking
			}
			if !cmd.Flags().Changed("score-source") && cfg.TUI.ScoreSource != "" {
				tuiScoreSource = cfg.TUI.ScoreSource
			}
			if !cmd.Flags().Changed("limit") {
				tuiLimit = cfg.TUI.Limit
			}
			if tuiLimit < 0 {
				return fmt.Errorf("tui: limit must be non-negative, got %d", tuiLimit)
			}
			if err := sortTableModelsWithRanking(nil, tuiSort, tuiReverse, tuiRanking); err != nil {
				return err
			}
			if err := validateScoreSource(tuiScoreSource); err != nil {
				return err
			}
			tuiRanking = normalizeRanking(tuiRanking)
			dir, err := resolveDataDir(cfgPath, dataDir)
			if err != nil {
				return err
			}
			compiledRanking, err := resolveMixedUtilityConfig(cfgPath)
			if err != nil {
				return err
			}
			opts, err := resolveTUIOptions(cfgPath, dataDir, output)
			if err != nil {
				return err
			}
			filterSet := cmd.Flags().Changed("filter")
			tuiFilter = resolveTUIFilter(tuiFilter, filterSet, cfg.TUIFilter, cfg.TUIFilterSet, cfg.DefaultFilter)
			return runTUIWithRankingConfigCompiled(cmd.Context(), cmd.OutOrStdout(), dir, opts, tuiRefreshInterval, tuiSort, tuiReverse, tuiFilter, tuiLimit, tuiShowSlug, tuiRanking, compiledRanking, tuiScoreSource, cfgPath, filterSet)
		},
	}
	tuiCmd.Flags().DurationVar(&tuiRefreshInterval, "refresh-interval", 5*time.Minute, "automatic live refresh interval; 0 disables it (r always refreshes)")
	tuiCmd.Flags().StringVar(&tuiSort, "sort", "utility", "sort by: "+tableSortHelp)
	tuiCmd.Flags().StringVar(&tuiRanking, "ranking", rankingDefault, "ranking mode: legacy (q/p); tier or tier-priority; mixed or mixed-utility; default mixed-utility")
	tuiCmd.Flags().StringVar(&tuiScoreSource, "score-source", scoreSourceDefault, "score source for Status and ranking: swebench (SWE-bench Verified), arena (LMArena Elo) or general (GPQA Diamond); the three are never mixed")
	tuiCmd.Flags().BoolVar(&tuiReverse, "reverse", false, "reverse the primary sort order")
	tuiCmd.Flags().StringVar(&tuiFilter, "filter", "", "structured comma-separated filter; quality is 0..100 or 0..1 fraction")
	tuiCmd.Flags().IntVar(&tuiLimit, "limit", 0, "show only the first N models after sorting; 0 means unlimited")
	tuiCmd.Flags().BoolVar(&tuiShowSlug, "slug", false, "show Slug instead of Name as the first column")

	versionCmd := &cobra.Command{
		Use:   "version",
		Short: "Show the binary version",
		Args:  cobra.NoArgs,
		Run: func(cmd *cobra.Command, _ []string) {
			fmt.Fprintf(cmd.OutOrStdout(), "openrouter %s\n", version)
		},
	}

	initCmd := &cobra.Command{
		Use:   "init",
		Short: "Create a user config and local cache directory",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			items, err := config.Init(cfgPath, dataDir)
			if err != nil {
				return err
			}
			for _, item := range items {
				fmt.Fprintln(cmd.OutOrStdout(), item)
			}
			return nil
		},
	}

	reportCmd := &cobra.Command{
		Use:   "report",
		Short: "Regenerate the Markdown comparison document from local data",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			opts, err := resolveOptions(cfgPath, dataDir, output)
			if err != nil {
				return err
			}
			if err := validateScoreSource(reportScoreSource); err != nil {
				return err
			}
			if err := validateReportFormat(reportFormat); err != nil {
				return err
			}
			reportRanking = normalizeRanking(reportRanking)
			compiledRanking, err := resolveMixedUtilityConfig(cfgPath)
			if err != nil {
				return err
			}
			mixInputWeight, mixOutputWeight, err := resolvePricingMixWeights(cfgPath)
			if err != nil {
				return err
			}
			if reportRefresh {
				// Reuses runRefresh verbatim — the same fetch/merge/publish
				// path `omt refresh` runs — so the local snapshot
				// ensureLocalSnapshot/loadLocalModelsForSource read below is
				// already current; report never grows a second network path.
				if err := runRefresh(cmd, false); err != nil {
					return err
				}
			}
			if err := ensureLocalSnapshot(cmd.Context(), cmd.OutOrStdout(), opts.DataDir, opts); err != nil {
				return err
			}
			models, err := loadLocalModelsForSource(opts.DataDir, reportScoreSource)
			if err != nil {
				return err
			}
			if err := sortTableModelsWithRankingAndConfig(models, reportSort, false, reportRanking, compiledRanking, mixInputWeight, mixOutputWeight); err != nil {
				return err
			}
			ranked := append([]model.Model(nil), models...)
			nt, err := notes.Load(filepath.Join(opts.DataDir, "notes.yaml"))
			if err != nil {
				return err
			}
			snap, err := refresh.LoadSnapshot(refresh.SnapshotPath(opts.DataDir))
			if err != nil {
				return err
			}
			updated := snap.FetchedAt
			if updated == "" {
				updated = time.Now().Format("2006-01-02")
			}
			data := refresh.BuildRenderDataWithOptions(models, nt, updated, refresh.RenderOptions{
				ScoreSource:  reportScoreSource,
				SortLabel:    reportSort,
				RankingLabel: rankingLabel(reportRanking),
				Ranked:       ranked,
			})

			var artifacts []refresh.Artifact
			if reportFormat == formatMarkdown || reportFormat == formatBoth {
				var md bytes.Buffer
				if err := refresh.Render(&md, data); err != nil {
					return err
				}
				artifacts = append(artifacts, refresh.Artifact{Path: opts.OutputPath, Data: md.Bytes()})
			}
			var htmlWritten string
			if reportFormat == formatHTML || reportFormat == formatBoth {
				htmlPath := opts.OutputPath
				// --format both always derives the HTML path from the
				// Markdown one (there is no --output-html — see D7.1 in
				// .task/omt-report/plan.md); --format html alone honours an
				// explicit --output literally, and only falls back to
				// extension-replacement when the caller left --output unset.
				if reportFormat == formatBoth || !cmd.Flags().Changed("output") {
					p, err := htmlPathFor(opts.OutputPath)
					if err != nil {
						return err
					}
					htmlPath = p
				}
				var html bytes.Buffer
				if err := refresh.RenderHTML(&html, data); err != nil {
					return err
				}
				artifacts = append(artifacts, refresh.Artifact{Path: htmlPath, Data: html.Bytes()})
				htmlWritten = htmlPath
			}

			if err := refresh.PublishDocuments(cmd.Context(), artifacts...); err != nil {
				if refresh.IsPostCommitCleanupError(err) {
					fmt.Fprintln(cmd.OutOrStdout(), "⚠️ Данные опубликованы, но очистка временных и резервных файлов не завершилась.")
				}
				return err
			}
			for _, artifact := range artifacts {
				fmt.Fprintf(cmd.OutOrStdout(), "📄 Записано: %s\n", artifact.Path)
			}
			if reportOpen {
				// Reading both artifacts, prefer HTML: it is the richer
				// format, and Markdown is kept around for git/GitHub, not
				// for a human to read via the system opener.
				target := opts.OutputPath
				if htmlWritten != "" {
					target = htmlWritten
				}
				if err := open.File(target); err != nil {
					fmt.Fprintf(cmd.ErrOrStderr(), "⚠️ Не удалось открыть документ (%v); файл записан: %s\n", err, target)
				}
			}
			return nil
		},
	}
	reportCmd.Flags().StringVar(&output, "output", "", "path to generated markdown (overrides config)")
	reportCmd.Flags().BoolVar(&reportOpen, "open", false, "open the generated document with the system handler after writing it")
	reportCmd.Flags().BoolVar(&reportRefresh, "refresh", false, "fetch fresh data and update the local snapshot first (equivalent to running refresh before report)")
	reportCmd.Flags().StringVarP(&reportSort, "sort", "s", "q/p", "sort the ranked list by: "+tableSortHelp)
	reportCmd.Flags().StringVar(&reportRanking, "ranking", rankingDefault, "ranking mode: legacy (q/p); tier or tier-priority; mixed or mixed-utility; default mixed-utility")
	reportCmd.Flags().StringVar(&reportScoreSource, "score-source", scoreSourceDefault, "score source for the ranked list and Benchmark score column: swebench, arena or general")
	reportCmd.Flags().StringVar(&reportFormat, "format", formatMarkdown, "output format: markdown, html or both; html and both write an .html sibling of --output")

	root.AddCommand(refreshCmd, checkCmd, historyCmd, versionCmd, initCmd, tuiCmd, reportCmd)
	root.AddCommand(tableCmd)
	root.AddCommand(newFeedbackCmd(&cfgPath))
	completionCmd := &cobra.Command{Use: "completion", Short: "Generate the autocompletion script for the specified shell", Args: cobra.NoArgs}
	noDescriptions := false
	newShellCompletion := func(use string) *cobra.Command {
		cmd := &cobra.Command{Use: use, Args: cobra.NoArgs}
		cmd.Flags().BoolVar(&noDescriptions, "no-descriptions", false, "disable completion descriptions")
		return cmd
	}
	bashCompletion := newShellCompletion("bash")
	bashCompletion.RunE = func(cmd *cobra.Command, _ []string) error {
		if noDescriptions {
			if err := cmd.Root().GenBashCompletionV2(cmd.OutOrStdout(), false); err != nil {
				return err
			}
		} else if err := cmd.Root().GenBashCompletionV2(cmd.OutOrStdout(), true); err != nil {
			return err
		}
		for _, line := range []string{"if [[ $(type -t compopt) = \"builtin\" ]]; then", "    complete -o default -F __start_openrouter omt", "else", "    complete -o default -o nospace -F __start_openrouter omt", "fi"} {
			if _, err := fmt.Fprintln(cmd.OutOrStdout(), line); err != nil {
				return err
			}
		}
		return nil
	}
	zshCompletion := newShellCompletion("zsh")
	zshCompletion.RunE = func(cmd *cobra.Command, _ []string) error {
		if noDescriptions {
			if err := cmd.Root().GenZshCompletionNoDesc(cmd.OutOrStdout()); err != nil {
				return err
			}
		} else if err := cmd.Root().GenZshCompletion(cmd.OutOrStdout()); err != nil {
			return err
		}
		_, err := fmt.Fprintln(cmd.OutOrStdout(), "compdef _openrouter omt")
		return err
	}
	fishCompletion := newShellCompletion("fish")
	fishCompletion.RunE = func(cmd *cobra.Command, _ []string) error {
		if err := cmd.Root().GenFishCompletion(cmd.OutOrStdout(), !noDescriptions); err != nil {
			return err
		}
		for _, line := range []string{
			"complete -c omt -e",
			"complete -c omt -n '__openrouter_clear_perform_completion_once_result'",
			"complete -c omt -n 'not __openrouter_requires_order_preservation && __openrouter_prepare_completions' -f -a '$__openrouter_comp_results'",
			"complete -k -c omt -n '__openrouter_requires_order_preservation && __openrouter_prepare_completions' -f -a '$__openrouter_comp_results'",
		} {
			if _, err := fmt.Fprintln(cmd.OutOrStdout(), line); err != nil {
				return err
			}
		}
		return nil
	}
	powershellCompletion := newShellCompletion("powershell")
	powershellCompletion.RunE = func(cmd *cobra.Command, _ []string) error {
		if noDescriptions {
			if err := cmd.Root().GenPowerShellCompletion(cmd.OutOrStdout()); err != nil {
				return err
			}
		} else if err := cmd.Root().GenPowerShellCompletionWithDesc(cmd.OutOrStdout()); err != nil {
			return err
		}
		_, err := fmt.Fprintln(cmd.OutOrStdout(), "Register-ArgumentCompleter -CommandName 'omt' -ScriptBlock ${__openrouterCompleterBlock}")
		return err
	}
	completionCmd.AddCommand(
		bashCompletion,
		zshCompletion,
		fishCompletion,
		powershellCompletion,
	)
	root.AddCommand(completionCmd)
	return root
}

func historyPriceCell(price pricehistory.Price, formatted string) string {
	if price.NoTokenPrice() {
		return "n/a"
	}
	return formatted
}
