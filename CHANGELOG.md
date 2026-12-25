# What's New

## [Unreleased]

- Vals SWE-bench and GPQA Diamond scores update again: vals.ai moved the leaderboard numbers out of the page into a JSON file that the page names, and they are read from there.
- Arena scores update again. arena.ai refuses automated clients, so they now come from the dataset Arena publishes, [lmarena-ai/leaderboard-dataset](https://huggingface.co/datasets/lmarena-ai/leaderboard-dataset) (CC BY 4.0, `text_style_control`, overall). `arena=` in `model-map.tsv` now takes the dataset's model name (for example `Claude Opus 5 (High)`): update the lines of a custom map.
- Models with no price per token now show `n/a` instead of a nonsense amount: speech and transcription models priced per second or character (previously up to 360000.00 $/M) and routers such as `openrouter/auto` (previously negative). They sort after priced models in `input`, `output` and `price` order and do not match `input<=N` / `output<=N`. Price history recorded before this version keeps the old per-unit figures. Run `omt refresh` once.
- `make homebrew-reinstall` works with Homebrew 7, which refuses a formula file path: the dev-tap formula is reinstalled by its `local/tap/openrouter-devtap` name.

## [1.25.0]

- Show every model OpenRouter offers: the catalogue is now requested with `output_modalities=all` (image, audio, video, embeddings, rerank and other non-text models were missing), and the default filter is empty instead of `availability:paid`, so free models are listed too. A `default_filter: availability:paid` left in `config.yaml` by `init` is treated as empty; use `paid` to keep the paid-only view. Run `omt refresh` once to pick up the new models.
- Models with zero token prices that are billed per image or request, or that produce no text, are no longer reported as free.
- New models and price changes are no longer held back by caching: every refresh fetches the OpenRouter catalogue from the network, and `table`, `tui` and `report` refresh a snapshot older than `cache.ttl` before showing it.

## [1.24.0]

- Add 37 `model-map.tsv` tier mappings: 5 opus (`anthropic/claude-opus-5.5`, `anthropic/claude-opus-4.5`, `anthropic/claude-opus-4.1`, `openai/gpt-6-astra-pro`, `google/gemini-4-argon`), 20 sonnet (`anthropic/claude-sonnet-5.5`, `openai/gpt-6-sol`, `openai/gpt-6-sol-pro`, `openai/gpt-6.1-sol`, `openai/gpt-6.1-sol-pro`, `openai/gpt-6.1-terra`, `openai/gpt-6.1-terra-pro`, `moonshotai/kimi-k3.1-pro`, `x-ai/grok-4.7`, `qwen/qwen3.8-max-prime`, `qwen/qwen3.8-2.4t-a95b`, `deepseek/deepseek-v4-pro-0813`, `z-ai/glm-5.3-prime`, `mistralai/mistral-large-4-0`, `meta/muse-wonder`, `meta/muse-spark-1.2`, `meta/muse-spark-1.3`, `meta/muse-spark-open`, `xiaomi/mimo-v2.6-pro`, `xiaomi/mimo-v2.6-pro-ultraspeed`), and 12 haiku (`openai/gpt-6-luna`, `openai/gpt-6-luna-pro`, `qwen/qwen3.8-27b`, `qwen/qwen3.8-flash`, `qwen/qwen3.8-omni-flash`, `deepseek/deepseek-v4.1-flash`, `deepseek/deepseek-v4.1-flash-1017`, `z-ai/glm-5.3-flashx`, `minimax/minimax-m3.1-flash`, `mistralai/devstral-2512`, `meta/muse-glimmer-30b`, `nvidia/nemotron-3.5-lightning`).
- Add confirmed Arena identity mappings for `anthropic/claude-sonnet-5.5`, `x-ai/grok-4.7`, `mistralai/mistral-large-4-0`, and `qwen/qwen3.8-27b`, plus a confirmed `swebench=` identity mapping for `mistralai/devstral-2512`.

## [1.23.0]

- Add an optional, self-hosted feedback/rating service (disabled by default): a loopback-only `feedback-server` process backed by SQLite, a personal `Bearer token + X-Identity-Id` identity model, and a separate trusted-consumer credential for a future assistant/inference runtime to read community rating signal — never personal ratings.
- Add a "Feedback" tab to the TUI's model detail screen for rating a model (overall + per-skill, 1-5, optional review text) and viewing your own rating, the community aggregate, and separate personal/community/base positions, plus a dedicated `Мои оценки`/`My ratings` view (hotkey `M`) listing every model you've personally rated, ordered by your own rating.
- Add `openrouter feedback init` and `openrouter feedback delete` CLI subcommands for provisioning a local identity and for self-service deletion of all of your feedback data.
- Sanitize review text before display and before send (control-sequence stripping, invalid-UTF-8 replacement, length/line caps) to keep the TUI safe against adversarial input.
- Document local rollout, the trusted-consumer shadow/allowlist staged rollout, and self-service data deletion in the reference docs.

## [1.22.1]

- Improve the Task fit filter in the TUI with multi-select keyword chips, deterministic alphabetical serialization, explicit empty-filter handling, and safer cursor/keyboard transitions; preserve the documented task-fit filtering semantics and add regression coverage.
- Change `tier:` filtering to exact OR membership for one or more comma-separated tiers (`tier:opus,haiku`), with a multi-select TUI picker, deterministic ordering, safe cursor clamping, and compatibility for the legacy `tier:free` syntax.
- Reorder the TUI filter form around Availability and expose its `(any)`, `free`, and `paid` states consistently, including keyboard cycling, rendering, and application behavior.
- Update CLI/TUI reference documentation and filter help, and extend validation and TUI tests for the new filter syntax, ordering, compatibility, and keyboard safety.

## [1.22.0]

- Change `task_fit:` semantics: CSV keywords (`task_fit:K1,K2,...`) now match when a model has at least one listed keyword (OR); repeated `task_fit:` predicates now combine with other filters via AND. The special handling for repeated predicates in the TUI round-trip is removed. This is a breaking change for filters that relied on CSV-AND or on the TUI preserving repeated predicates verbatim.

## [1.21.5]

- Add Left/Right navigation for Task fit in the TUI, use one canonical keyword/code taxonomy across filtering, notes, display, and help, and add regression coverage for the navigation and taxonomy behavior.

## [1.21.4]

- Add the `task_fit:K1,K2,...` table and TUI filter. Keywords inside one predicate use AND semantics, repeated `task_fit:` predicates use OR semantics, and an empty `task_fit:` selects models without task-fit metadata. Other filters still combine through AND; the TUI filter editor round-trips the task-fit predicate, including the explicit empty form.

## [1.21.3]

- Fix the real cause of the ranked comparison table overflowing horizontally: `table-layout:auto` sizes a column to fit its single widest cell across all rows, and one outlier value (`67.6% [observation_only]`) was inflating the score column to ~160px on every one of the 445 rows, pushing the table past the viewport. Switched the ranked table to `table-layout:fixed` with explicit per-column width percentages and `overflow-wrap:anywhere`, so long values wrap within their own column instead of stretching it — the table now fits without scrolling at normal desktop widths. The v1.21.2 scroll-affordance fix (visible scrollbar, edge fade) stays as the fallback for genuinely narrow viewports.

## [1.21.2]

- Fix the HTML report's comparison table looking cut off on the right: the table always scrolled horizontally, but nothing showed the scrollbar or hinted more columns were off-screen. Added an always-visible thin scrollbar, an edge fade shown only while there's hidden content in that direction, and a sticky first column on the ranked table so the row stays identifiable while scrolling.

## [1.21.1]

- Add `openrouter report [-s|--sort] [--ranking] [--score-source] [--output] [--open] [--format=markdown|html|both]`: regenerate `docs/openrouter-model-comparison.md` offline, from the local `model-snapshot.json`, with no network access — the same local-load/sort pipeline `table` already uses, plus `refresh`'s own render/publish machinery. `--open` opens the written document with the system's default handler (new `internal/open` package, cross-platform, `OPENROUTER_OPEN` override/disable) and never fails the command — a document that was already written successfully is still a success even if nothing could open it.
- Fix a real GFM-breaking bug in the generated document's template: it printed `  Provenance: raw=...; ...` as a bare, non-`|`-prefixed line right after every table row, which breaks that row's own table (84 breaks on 728 lines in the live document — GFM reads a non-`|` line as the end of the table). Redesigned the whole document into a three-level information hierarchy mirroring the TUI (overview: a new ranked-list table with a bare score + source marker; check: tier/free tables with a short `93.0% · [vals.ai](url), date` provenance reference; audit: one appendix at the end with the full provenance dump per model) instead of dumping raw provenance inline. `refresh` renders through the same redesigned template, so its own output gets the fix and the new appendix automatically, with no other behavior change.
- Add `--format markdown|html|both` to `report` (default `markdown`, unchanged behavior): `html`/`both` also write a second, self-contained HTML file — inline CSS/JS, zero external assets, zero new Go dependencies — with the exact same sections and columns as the Markdown document, plus click-to-sort on the ranked-list and free-models tables and internal overview→check→audit cross-links. `--format both` publishes both files in one atomic transaction, so they can never disagree on disk.
- Add `--refresh` to `report`: fetches fresh data first (the exact same path `openrouter refresh` runs) and only then renders the report from the just-updated snapshot — `openrouter report --refresh` in place of `openrouter refresh && openrouter report`. Strictly opt-in: without the flag, `report` still never touches the network, byte-for-byte as before.

## [1.20.1]

- Rename the local disposable Homebrew dev-tap formula to `openrouter-devtap` (keg-only, no `omt` alias, whole file rendered from an in-repo template in `scripts/sync-homebrew-formula.sh`), so it can no longer collide with the published `openrouter-model-tracker`/`omt` names even when both are installed at once. Byte-identity of the live formula against that template is checked with `./scripts/sync-homebrew-formula.sh --check` (also run internally by `make homebrew-reinstall`); the new `homebrew-formula-check` Makefile target instead runs an offline unit test against a temp fixture, not a check of the live formula. A one-time legacy-collision latch refuses to run while the old `Formula/openrouter.rb` still exists. Also close a Makefile dependency gap that let `.release/manifest.json` go stale across separate release runs: `verify-local-artifact` and `release-github-check` now regenerate it as a real prerequisite, and a genuinely stale *signed* `release-manifest.json` now fails with actionable `DETAIL:` lines instead of a bare identity-mismatch message.

## [1.20.0]

- Add a bilingual `note` field to `notes.yaml` (`note: {ru, en}`, alongside the existing bare-string shape for backward compatibility): the TUI Detail screen's Fit & Notes tab now follows the `l` language toggle for the model note, showing the curated English translation when one is written and silently falling back to the Russian text otherwise, with no "untranslated" marker. `openrouter check` gains a new `🌐 нет английского перевода note в notes.yaml` bullet listing every model whose note has no English translation yet. `table`/`tui`'s `--notes` output and the generated `docs/openrouter-model-comparison.md` are unaffected — both stay Russian, byte-identical to before.
- Add a Scoop bucket install channel: `scoop install mikclegrok/openrouter-model-tracker` from our own bucket repository (`MikcleGrok/scoop-bucket`), alongside the existing winget channel. Unlike winget's PR-moderated `microsoft/winget-pkgs`, the bucket repository is ours, so submission needs no external review.
- Add `make scoop-manifest`, `make scoop-submit-check`, and `make scoop-submit` targets to generate, verify, and submit the Scoop bucket manifest from local-release evidence, mirroring the existing winget/Homebrew local, CI-free release flow.
- README Windows section: drop the now-dead `Move-Item` step from the zip-install instructions — the release zip has packaged a stable `openrouter.exe` name since v1.19.0 — and add the Scoop install instructions above it.
- Make `openrouter history`'s default output a real browsable table: `--format` now defaults to `report`, so a bare `omt history` prints the deduplicated, column-aligned price table — consecutive unchanged-price days collapsed into one date-range row — instead of the unaligned, tens-of-thousands-of-lines Markdown dump. Without `--model` it now aggregates every tracked model into one table with a `Slug` column (previously `--format report` refused to run without `--model`); with `--model` it still adds the two labeled bar charts. In an interactive TTY the output is piped through `less -S` for horizontal scrolling, disabled with the new `--no-pager` flag, matching `omt table`; `--format markdown`/`--format tsv` remain unchanged, byte-for-byte, for scripting and doc copy-paste. The empty-history message is now English in every format, matching the rest of the command's output.

## [1.19.0]

- Add winget install support: `winget install MikcleGrok.openrouter-model-tracker`. The Windows release zip now packages the executable under a stable name, `openrouter.exe`, instead of the previous versioned filename (`openrouter-<version>-windows-amd64.exe`) — the archive's own download filename is unchanged, only its internal layout. This is load-bearing for winget: it validates the nested installer's `RelativeFilePath` literally against the archive contents, so a versioned inner name would break the manifest on every release.
- Add `make winget-manifest`, `make winget-submit-check`, and `make winget-submit` targets to generate, verify, and submit the winget-pkgs manifest from local-release evidence, mirroring the existing `sync-homebrew-formula`/`check-homebrew-formula` local, CI-free release flow.
- Add `LICENSE` (MIT), required for winget-pkgs acceptance.

## [1.18.7]

- Publish a prebuilt Windows (amd64) binary: `make release-local` now also builds `windows/amd64` and ships it as `openrouter-<version>-windows-amd64.zip` alongside the existing macOS/Linux `tar.gz` archives. Works natively on Windows 10/11 x86-64 and under the built-in x64 emulation on Windows-on-ARM. README documents a PowerShell download-and-run install instead of build-from-source, including a note that the unsigned binary triggers a SmartScreen prompt on first run.
- Rework `docs/assets/tui-demo.gif`: the previous version's search demo silently pressed `Escape` instead of `Enter`, so the model list was never actually filtered on screen. The new recording clearly shows the availability filter, a real Claude-model search, `Space`-cycling the score source, and the hotkey help screen.
- Tidy the README usage examples: use the `omt` alias, drop the `--model/--format` flags from the `history` example, and align the comment column.

## [1.18.6]

- Rewrite README.md to fit one screen (172 → 68 lines): a short pitch, the demo GIF, install for macOS/Linux/Windows, the essential commands, and links to `docs/methodology.md`/`docs/reference.md` for everything else. Correct the documented macOS install to match what the public Homebrew formula actually installs the binary as.
- Regenerate `docs/assets/tui-demo.gif` to show current behavior: the fixed (non-truncating) columns, `Space`-cycling SWE-bench/Arena/GPQA, and the consolidated 4-tab Detail screen.
- Fix the public Homebrew tap (`mikclegrok/tools`) formula, stale since v1.16.6: it had been accidentally repointed at a one-off re-hosted release that was never kept in sync, rather than the source repo's own releases. Repointed directly at `MikcleGrok/openrouter-model-tracker`'s real v1.18.5 assets with verified checksums.

## [1.18.5]

- Fix `Claude` and `SWE %`/score columns getting truncated to `>≈ ...`/`93...` at realistic terminal widths (100 columns, a typical laptop terminal) in both `table` and the TUI: the width algorithm gave the `Name` column first claim on the budget and let every other column shrink to its bare header length. Every column but `Name` now claims its real content-aware minimum first; `Name` absorbs what's left and is the one that degrades under width pressure.
- Shorten the `Q/P score/$M` and `Context tok` column headers to `QP/$M` and `Ctx tok` to free up budget for the fix above; both are explained in the TUI's F1 help (Filters section).

## [1.18.4]

- Add a one-line gloss to each Task fit tag in the Detail screen's Fit & Notes tab (e.g. `implement: write or change production code.`), reusing the exact wording already established in the Hotkeys help's "Task-fit codes" table, in both English and Russian.

## [1.18.3]

- Fix a test assertion left over from merging the tab-consolidation branch (expected detail-view line count) — no user-facing change; v1.18.0, v1.18.1 and v1.18.2 were tagged before this correction and are superseded by this release.

## [1.18.0]

- Add GPQA Diamond (vals.ai) as a third, fully independent quality axis, selectable with `--score-source=general` and reachable in the TUI by cycling `Space` through SWE-bench/Arena/GPQA. It never blends with the other two: separate column, separate Q/P, separate snapshot slot and separate staleness fallback.
- Populate 40 verified `gpqa=` mappings in `model-map.tsv`, five of them flagged `!variant` because vals.ai only publishes an extended-thinking run or a dated checkpoint for those models. `anthropic/claude-fable-5.1`, previously carrying only a crowd-preference Elo, now has a real independent benchmark number.
- Guard the new source at the page level as well as per row: the fetcher reads the leaderboard's own `metadata.slug` and refuses to read any page that is not GPQA, since every vals.ai benchmark renders through the same component at a near-identical URL and both metrics are percentages.
- Name the score column after the active experiment (`SWE %` / `Arena Elo` / `GPQA %`), and stop deriving a SWE-bench-calibrated Claude equivalence for haiku/free rows under any non-SWE-bench source.
- Derive the refresh progress total from the registered sources instead of a hard-coded 4, so adding a source can no longer make the bar count past its own total.
- Consolidate the TUI model-detail screen from five tabs to four: Provenance and metadata now shares the Identity tab, and the digit keys stay sequential at `1`-`4`.
- Render Fit & Notes as a list instead of a paragraph — one item per task-fit tag, one item per note claim, with wrapped items aligned under their own text.
- Move Task fit out of Identity and into the Fit & Notes tab it names, so the same list is not shown twice.
- Add a height budget to the detail screen's tests: with no history graphs, every tab fits a 40-row terminal at both 100 and 80 columns, in English and Russian.
- Highlight the active Detail tab so it survives the ANSI-sanitizing render pipeline, and add a blank line between the model title and the tab bar.
- Coalesce same-day price/score observations so a frequent `--interval`/`refresh` no longer floods the Detail history with duplicate gap entries or an unlabeled wall of `?` sparkline characters.
- Add `openrouter history --format report`: a deduplicated price-change table (consecutive unchanged-price days collapsed into one date-range row) plus a labeled terminal bar chart with real axis values, replacing the unreadable repeated-line dump as the readable option for the CLI.

## [1.17.0]

- Add 17 `model-map.tsv` entries for previously untracked models (Claude Fable 5.1, Opus 4.7/4.8, Sonnet 4.6, GPT-6 Astra, Grok 4.6, Gemini 3.5/3.7/3.8 Flash, GLM 5.3/4.7/5.3-flash/4.7-flash, MiniMax M2/M2.5, Qwen3-Next-80B, Qwen3-235B-2507), fix the dead `qwen3.8-max` mapping to point at `qwen3.8-max-0902`, and add the missing Arena keys to the three Claude 5 lines.
- Correct five Arena keys that had drifted from the live leaderboard: restore `qwen/qwen3.8-max-0902`'s prior key `kinsley-mrp8`, repoint `google/gemini-3.5-flash` at its `-medium` variant and `z-ai/glm-4.7-flash` at its `-fireworks` variant, and drop the unmatched keys from `openai/gpt-6-astra` (no live Arena entry yet for any Astra variant) and `google/gemini-3.7-flash`/`google/gemini-3.8-flash` (not on the leaderboard yet).
- Add swebench.com fallback scores for `claude-opus-4.6`, `claude-sonnet-4.5`, and `claude-haiku-4.5`, remove 7 stale dead mappings, correct 12 stale `notes.yaml` claims against live data, and suppress `:batch` variant noise via `ignore-candidates.txt`.
- Mark each row's SWE-bench score with a v/s suffix to disclose whether it came from vals.ai or swebench.com.
- Add configurable `pricing.mix_input_weight`/`pricing.mix_output_weight` settings for the displayed Quality/Price ratio's price blend (default 3:1, matching prior hard-coded behavior).

## [1.16.18]

- Rename the `Tier` filter to `Tier min` to make its minimum-tier semantics explicit: selecting a tier includes that tier and all higher paid tiers.
- Remove `free` from the TUI tier options while preserving the legacy exact `tier:free` filter behavior.
- Add boundary tests and documentation covering minimum-tier filtering and the legacy `tier:free` behavior.

## [1.16.17]

- Speed up TUI selection by calculating display widths once per frame instead of repeatedly during rendering.
- Add regression coverage for cursor rendering.
- Normalize catalog display names, including `OpenAI GPT-5.6 Terra` instead of `OpenAI openai/gpt-5.6-terra`, while preserving explicit aliases.

## [1.16.16]

- Add exact vals.ai mappings for Claude Opus 5 (`anthropic/claude-opus-5` -> `anthropic/claude-opus-5`, 97.0% SWE-bench Verified) and Claude Sonnet 5 (`anthropic/claude-sonnet-5` -> `anthropic/claude-sonnet-5`, 79.6% SWE-bench Verified), so both are included by `quality>=75`.
- Add the exact vals.ai mapping for Claude Fable 5 (`anthropic/claude-fable-5` -> `anthropic/claude-fable-5`, 95.0% SWE-bench Verified), increase the vals.ai provenance count to 23, and extend production model-map regression coverage.

## [1.16.14]

- Refresh shell completions with `refresh`/`update`/`up` aliases and their flags, real Bash candidate checks, and cross-shell alias registrations.
- Integrate completion checks into the `test-all` and release gates while preserving compatibility with shells that do not support completion descriptions.

## [1.16.13]

- Add source-aware freshness details to the TUI: distinguish the network fetch time for OpenRouter data, the checked date for the active benchmark source, and the latest local price observation, including `unknown` and stale/fallback markers.
- Add `omt refresh --force` to bypass the HTTP cache, report progress across the four logical source jobs, and fail closed when a required source refresh fails without publishing durable outputs.
- Validate cached response digests and preserve source freshness metadata across fallback runs; make cache and refresh publication rollback-safe when body or metadata writes fail.
- Add regression coverage for forced refreshes, four-source progress, freshness and fallback behavior, digest mismatches, failed fetches, cancellation, and rollback paths.

## [1.16.12]

- Fix the default TUI filter to keep paid catalog models visible even when they have no quality or price/performance score yet; quality and Q/P filters now apply only when explicitly requested.
- Migrate the legacy default filter in memory when loading configuration without rewriting the user's config file, while preserving custom default filters and TUI filter overrides.

## [1.16.4]

- Document installed Bash completion for the local Homebrew formula.
- Align the TUI Task fit column and preserve Qwen aliases/icons in model configuration.

## [1.16.8]

- Add full catalog radar coverage with an unmapped-model fallback so new catalog entries remain visible without curated metadata.
- Track Claude main models as first-class reference entries alongside catalog model data.
- Preserve price and efficiency history across refreshes for trend comparisons.
- Add tabbed Detail TUI navigation for model information and benchmark sections.

## [1.16.9]

- Fix release signing with multiline Keychain-backed cosign private keys by validating and passing key material through the shell environment instead of make-expanded recipe text.

## [Unreleased]

- Vals SWE-bench and GPQA Diamond scores update again: vals.ai moved the leaderboard numbers out of the page into a JSON file that the page names, and they are read from there.
- Arena scores update again. arena.ai refuses automated clients, so they now come from the dataset Arena publishes, [lmarena-ai/leaderboard-dataset](https://huggingface.co/datasets/lmarena-ai/leaderboard-dataset) (CC BY 4.0, `text_style_control`, overall). `arena=` in `model-map.tsv` now takes the dataset's model name (for example `Claude Opus 5 (High)`): update the lines of a custom map.
- Models with no price per token now show `n/a` instead of a nonsense amount: speech and transcription models priced per second or character (previously up to 360000.00 $/M) and routers such as `openrouter/auto` (previously negative). They sort after priced models in `input`, `output` and `price` order and do not match `input<=N` / `output<=N`. Price history recorded before this version keeps the old per-unit figures. Run `omt refresh` once.

## [1.16.11]

- Fix GitHub release provenance verification by passing evidence paths relative to the checkout root.

## [1.16.10]

- Fix release archive manifest validation so artifact path and digest array checks retain the manifest root object while comparing their lengths and formats.

## [1.16.6]

- Auto-refresh model data on first run instead of failing with "run refresh
  first" when no local snapshot exists yet (`table` and `tui`).
- Migrate only an executable Homebrew-owned stale `omt` symlink from
  `../Cellar/openrouter/<numeric-version>/bin/omt` to the managed `omt ->
  openrouter` alias. Regular files, directories, foreign symlinks, and dangling
  symlinks remain protected; install smoke coverage exercises migration and
  foreign-symlink preservation.
- Add a local-only Makefile installer with symlink-safe atomic binary install,
  upgrade/reinstall aliases, temporary build artifacts, safe uninstall, version
  verification, and deterministic disposable-prefix smoke coverage; Homebrew
  remains a separate channel.
- Validate non-empty absolute PREFIX/BINDIR values before writes, serialize each
  destination BINDIR with a bounded lock, and preflight all executable checks
  before atomic replacement without rollback complexity.
- Continue improving terminal rendering and selection behavior.

## [1.16.3]

- Migrate only an executable Homebrew-owned stale `omt` symlink from
  `../Cellar/openrouter/<numeric-version>/bin/omt` to the managed `omt ->
  openrouter` alias. Regular files, directories, foreign symlinks, and dangling
  symlinks remain protected; install smoke coverage exercises migration and
  foreign-symlink preservation.
- Add a local-only Makefile installer with symlink-safe atomic binary install,
  upgrade/reinstall aliases, temporary build artifacts, safe uninstall, version
  verification, and deterministic disposable-prefix smoke coverage; Homebrew
  remains a separate channel.
- Validate non-empty absolute PREFIX/BINDIR values before writes, serialize each
  destination BINDIR with a bounded lock, and preflight all executable checks
  before atomic replacement without rollback complexity.
- Continue improving terminal rendering and selection behavior.

## [1.16.2]

- Fix the default Meta, MiniMax, and Mistral manufacturer icons so their table column aligns like every other row — these three had the opposite problem from v1.16.1's fix: width libraries claimed 2 cells, but real terminals render them only 1 cell wide. If your `config.yaml` pins a custom icon for `meta`, `minimax`, or `mistral`, remove that override to pick up the new default.

## [1.16.1]

- Fix the default z.ai, NVIDIA, and Xiaomi manufacturer icons so their table column aligns like every other row, instead of only on terminals that happen to render those glyphs narrow. If your `config.yaml` pins a custom icon for `z.ai`, `nvidia`, or `xiaomi`, remove that override to pick up the new default.

## [1.16.0]

- Fix the TUI's manufacturer-icon column padding so table rows stay aligned across terminal widths instead of looking blurred or misaligned.
- Make terminal resizes apply atomically to the frame being drawn, so resizing mid-session no longer leaves stale characters from the previous width on screen.
- Fix the TUI not detecting the real terminal size in some environments, which froze rendering at zero width/height and left stale trailing text behind whenever lines shrank.

## [1.15.0]

- Return complete TUI frames across view transitions so detail and list screens cannot retain stale terminal content.
- Keep model detail label/value rows independent from list-table geometry while preserving selection behavior across rendered frames.

## [1.14.50]

- Bound the TUI's startup background-color terminal query to 2 seconds so a terminal that never answers (or answers unexpectedly) cannot hang `tui` before it renders its first frame, via a locally patched `bubbletea` (`internal/thirdparty/bubbletea-patched`).
- Register bash completion for the `omt` binary alias, not just the `openrouter` name.

## [1.14.49]

- Clear the terminal line tail on every TUI renderer write so shorter detail rows cannot retain stale list content across view transitions.
- Keep selection overlays anchored to the current ANSI-rendered frame while preserving exact detail and benchmark line boundaries.

## [1.14.48]

- Invalidate mouse selection snapshots when switching TUI views so detail screens cannot inherit list-row styling or stale coordinates.
- Preserve intentional in-app drag selection and exact line-separated clipboard text while keeping complete frames across view transitions.

## [1.14.47]

- Invalidate mouse selection snapshots when switching TUI views so detail screens cannot inherit list-row styling or stale coordinates.
- Preserve intentional in-app drag selection and exact line-separated clipboard text while keeping complete frames across view transitions.

## [1.14.45]

- Initialize the TUI from the actual terminal dimensions so wide viewports render full model names and Claude labels without unused space.
- Copy the exact visible TUI selection, including Unicode-width cells and visible truncation markers; clamp releases outside a rendered line without showing an internal selection error.

## [1.14.44]

- Let wide TUI viewports expand model names and Claude labels to their full rendered values instead of leaving unused space while truncating identity columns.

## [1.14.43]

- Restore quiet, readable TUI selection behavior: selection copies the frozen rendered frame, safely clamps release coordinates outside visible text, and preserves OSC52/tmux and clipboard fallbacks.

- Preserve the manual `copyright` classification as a tri-state field for observed model behavior around bypassing protected-content restrictions. Missing values remain `unknown` and are never inferred from the model license.

## [1.14.42]

- Fix Russian F1 help action labels being truncated by the fixed-width action column; retain full labels such as `навигация в settings` and preserve regression coverage for every localized help section.

## [1.14.41]

- Preserve the manual `copyright` classification for observed model behavior around bypassing protected-content restrictions while keeping compatibility with the existing TUI guardrail filter.

## [1.14.40]

- Add the `copyright_guardrail` TUI column and structured filter, including CSV combinations of `enforces`, `bypasses`, and `unknown`.

## [1.14.39]

- Add `copyright_guardrail` metadata to describe observed model behavior around bypassing protected-content restrictions, with explicit `enforces`, `bypasses`, and `unknown` states instead of inferring the result from the model license.

## [1.14.38]

- Добавить классификацию моделей по copyright-метаданным.

## [1.14.37]

- Добавить настраиваемую ширину колонки имени модели в CLI и TUI, сохранив корректное выравнивание таблиц на разных ширинах терминала.

## [1.14.36]

- Fix `secrets-check` missing the PKCS8 private-key header format (plain and encrypted variants) that cosign's own release-signing key actually uses — the pre-existing regex only covered RSA/EC/OPENSSH/PGP headers plus AWS/GitHub token patterns, so a leaked cosign private key wouldn't have tripped it. Add a tracked `.githooks/pre-commit` hook, opt-in via `make install-hooks`, that runs the check automatically before every commit instead of only when invoked by hand.

## [1.14.35]

- Fix the long-context price label's Russian preposition ("от") leaking into English-mode pricing text: the Model Detail overlay's price lines and `internal/pricehistory`'s change-history formatting always built the "от 272K+"/"from 272K+" clause with the hardcoded Russian word, regardless of UI language. `model.Model` now carries the raw long-context override fields alongside the existing frozen (still Russian, still used by the always-Russian comparison-document renderer) label, so the TUI composes its own "from"/"от" label at render time via a new `tuiLongContextLabelsForLang`, and `pricehistory.Format` takes an explicit `lang` parameter. The Russian-only refresh report and the English-only `openrouter history` CLI output were already correct and are unaffected.
- Fix the Model Detail overlay's "Open weights" and "Claude reference" values (and, via License's fallback to Open weights, "License") staying hardcoded Russian in English mode: a bare "да"/"нет" Open weights boolean now renders "yes"/"no", and the `_нужен обзор_` "needs review" sentinel shown whenever a model has no `notes.yaml` entry at all now renders as `_needs review_` in both fields. Annotated Open weights values (license names, partial-support caveats) are genuinely curated free text and are deliberately left untranslated, same as License and Note.

## [1.14.34]

- Fix the Model Detail overlay (`Enter` on a model) showing Russian field labels in every section — Identity, Pricing, Benchmarks, Provenance, Fit/notes — even when English UI language was selected. Only the section headers ("-- Identity --" etc.) were previously made bilingual when the `l` language toggle shipped; every field label inside them (Manufacturer/Provider/License/Tier/Claude reference, Context/Input/Output/Price history/Open weights, Value/Stale/Variant measured/Metric/Unit/Identity status/Source/Checked, Release date/OpenRouter page/Metadata source/HuggingFace repository/Description/Note) was still a hardcoded Russian string with no language branching at all. All of them are now translated and switch correctly with the language toggle, matching the section headers. `Task fit:` and the internal `Provenance:` debug-dump key intentionally remain untranslated (term of art / fixed internal key names).

## [1.14.33]

- Fix the F1 help overlay's Hotkeys/Filters/Detail tables truncating longer action/context labels mid-word: `tuiFormatHelpLine`'s action-column width cap was hardcoded to 16 columns, sized only for English text, so Russian translations like "навигация в settings" (20 columns) silently overflowed and got cut off. Widened to a named `tuiHelpActionColumnCap = 24` constant with margin for the longest label in either language, fixing all 12 affected rows across both languages, not just the two originally reported.

## [1.14.32]

- Fully justify the F1 help overlay's prose paragraphs: every wrapped line of a paragraph, except its last, now gets extra inter-word spacing distributed as evenly as possible so both edges sit flush against the help box's width — the standard newspaper-column convention — instead of the previous ragged-right layout. Wrapping is now genuinely dynamic to the current terminal width, replacing text that used to be pre-wrapped to a fixed width baked into the source and truncated (not reflowed) whenever it didn't fit. Key-binding/table rows, the Filters section's literal CLI/TUI examples, bullet markers and their indent, and the title/tab-bar chrome are all excluded and render exactly as before; every other overlay (main table, Model Detail, Settings, Filter) is unaffected.

## [1.14.31]

- Add a runtime Russian translation of the entire interactive TUI, toggled with `l` (mnemonic "language") and persisted to `config.yaml` via a new `tui_language` field. English stays the default — nothing changes for an existing config or a fresh session unless `l` is pressed. `l` is repurposed from a third `open_details` alias (alongside `Enter`/`Right`) to the new `language_toggle` keymap action, checked globally like `x` so it switches the language from the main list or from inside any overlay; its Cyrillic ЙЦУКЕН alias `д` follows automatically.
- Translate the main list view, the Settings/Filter/Columns overlays, the Model Detail overlay's remaining English text (section headers, the `n/a` placeholder → `н/д`, footer), table column headers, and all six F1 help sections (Overview, Score Sources, Hotkeys, Filters, Model Detail, Methodology) including the tab bar and search-mode status line. Literal key names, proper nouns and every literal CLI/filter/formula token are never translated; terminology follows `docs/methodology.md` and `model-map.tsv`'s own header comment throughout.

## [1.14.30]

- Add regression-test coverage auditing every single-key TUI hotkey — every main-context command letter, F1, digits, navigation keys, and the full Cyrillic ЙЦУКЕН alias table from `tuiLayoutAliases` — against every active text-input context (the search box, the F1 help search, and the Filter overlay's numeric fields), following up on the `x`-interception fix in 1.14.27. No dispatch bug was found: `m.inputMode` already gates the whole command surface, not just `x`.
- Pin one genuine finding from that audit: the Filter overlay's four numeric fields (Quality/Context/Input/Output) also accept free-text rune entry, but aren't gated behind `m.inputMode`, so `x` closes the whole overlay and discards an in-progress numeric edit — exactly the way `c` already does. Judged intentional, since no letter is ever valid content in a float-parsed field, and now covered by a dedicated test so a future `key()` change can't silently drift from that precedent.

## [1.14.29]

- Fix status/footer lines rendering flush against the content above them, with no blank line in between — the F1 help overlay's position footer (`Help N-M/T · ...`), its search input line, the Model Detail overlay's position footer (`Detail N-M/T · ...`), the Settings overlay's Status/Error line, and the main table's status/hints/search-input footer all now have a blank separator line before them, matching the Filter overlay's existing spacing.
- Fix the F1 help overlay's footer silently disappearing on a tall terminal or a long section instead of just missing its separator: the viewport now always reserves room for it (and, while searching, for the input line too), instead of relying on the surrounding text to happen to be short enough to leave it room.

## [1.14.28]

- Add a sixth F1 help section, Methodology: a brief but complete synthesis of how every row's data and the ranking itself are built — the three independent kinds of data behind a row, the `model-map.tsv` identity gate and its `!variant` escape hatch, the vals.ai/swebench.com/LMArena three-way split and vals.ai's priority, the exact mixed-utility formula, and why a row with a real number can still be excluded from ranking. Digit `6` and `Right` from Model Detail both reach it, matching the existing five-section navigation.
- Add `docs/methodology.md`: the same story with the extra room a web page allows, grounded in `model-map.tsv`'s header comment, `internal/model/model.go`'s identity-classification code and `internal/sources` package docs. The F1 Methodology section is its terminal-friendly cut, not a different text.
- Add a short "Методология" section to README.md summarising the same principles, linking to `docs/methodology.md` for the full write-up.

## [1.14.27]

- Fix `x` intercepting active text input: typing `x` (or its Cyrillic `ч` alias) while in the search box or the F1 help search no longer quits/closes the surrounding overlay — it inserts the literal character, matching every other letter. Searching for a real `model-map.tsv` slug like `x-ai/grok-4.5` used to quit the whole TUI the moment `x` was typed; it now works. Esc remains the only way to cancel out of active text input.
- Fix the Cyrillic `ч` alias not closing any TUI overlay (Settings, Filter, Columns, Detail, Help) — it only ever quit the bare main view, because the universal `x`-exit check compared the raw keypress instead of the same alias-translated key every other hotkey uses. `ч` now closes overlays exactly like `x` does, for Russian-layout (ЙЦУКЕН) users.
- Fix `x` leaving the Detail overlay's scroll offset stale when it closed it — it now resets the same way Detail's own dedicated close key already did. All overlay close paths now share one `closeOverlay` method, so `x` can no longer drift from an overlay's own close semantics.

## [1.14.26]

- Break the F1 help overlay's dense Overview and Score Sources prose paragraphs into `- ` bulleted, labelled points for scannability — every original sentence kept verbatim (the `model-map.tsv` identity-gate mechanics, the `exact_product`/`variant_mismatch`/`!variant` vocabulary, swebench.com's median-of-scaffolds/one-vote-per-scaffold rule, and LMArena Elo's Bradley-Terry caveat are all unchanged). The Model Detail section was checked and left alone — it was already scannable.
- Rename the program's self-reference in the F1 help content from `openrouter` to `omt` (the page title, the Overview opening line, and the Filters section's CLI example), matching the short `omt` alias the Homebrew formula already installs.

## [1.14.25]

- Retire the separate `?` shortcuts help document: `?` now opens the same sectioned F1 help overlay, landing directly on the Hotkeys section instead of a single-page document that had drifted out of sync with it. Once open, it is fully navigable exactly like F1-opened help (digit keys, Left/Right, section-scoped search); `?` and Esc both continue to close it from any section.

## [1.14.24]

- Rename the F1 full-help overlay's 5 tab-bar section titles from Russian to English (Обзор → Overview, Источники оценки → Score Sources, Горячие клавиши → Hotkeys, Фильтры → Filters, Карточка модели → Model Detail), matching the English body prose every section already had.

## [1.14.23]

- Restructure the F1 full-help overlay from one long scrollable page into 5 navigable sections — Обзор, Источники оценки, Горячие клавиши, Фильтры, Карточка модели — jumped to with digit keys `1`-`5` or stepped with Left/Right (clamped, no wraparound), shown via a tab bar highlighting the active section with the same style the main table uses for its selected row.
- Expand the Обзор and Источники оценки sections with real explanatory content: the identity-gate/`model-map.tsv` matching philosophy, and the distinction between vals.ai (independent single-harness SWE-bench Verified), swebench.com (self-submitted, median-of-scaffolds SWE-bench Verified), and LMArena Elo (a separate, non-comparable scale) — grounded in `model-map.tsv`'s own header comment and the `internal/sources` package docs.
- Scope help search (`/`) to the active section instead of the whole document; scroll offset resets to 0 on section switch. The `?` shortcut-help overlay is unchanged — still a single page.

## [1.14.22]

- Fix the Score-source "switch" rows in both help screens rendering as raw, unformatted text (a stray extra leading tab was defeating the help table's column parser).
- Fix several help rows silently duplicating the bound key across both the Key and Action columns instead of showing the real key next to its action label (`open settings.`, `open shortcut help.`, `open full help.`, and — nondeterministically — `open model details.`).
- Fix a doubled tab in the full-help "edit a structured filter" row and a capitalization mismatch in the full-help "open settings." row that silently broke its keymap substitution.

## [1.14.21]

- The F1 full-help overlay now opens with a short plain-language description of what the tool does, before the hotkey listing.
- The `?` shortcut-help overlay now points to F1 at the top ("Press F1 for the full help, including what this tool does."), not only at the very end.

## [1.14.20]

- Add `model-map.tsv` mappings for `z-ai/glm-5.2:free` (vals.ai, arena.ai) and `nvidia/nemotron-3.5-lightning:free` (arena.ai).
- Correct the free GLM-5.2 display name to disclose its smaller context window versus the paid tier: `GLM-5.2 (free, 128K context)` (paid tier is 1M).
- Add bare tracking rows for two free models with no available benchmark coverage: `dots-studio/dots-3-note-preview:free`, `liquid/lfm-2.5-2.6b:free`.
- Re-verify and update a stale `notes.yaml` caveat on `nvidia/nemotron-nano-12b-v2-vl:free`.

## [1.14.19]

- Let Left/Right cycle the Filter overlay's Availability field too (previously only Space worked there), adding `tuiPreviousAvailability` alongside the existing `tuiNextAvailability` — closing the same gap the Settings overlay's Availability row already had fixed in v1.14.18, in the separate Filter-overlay code path.

## [1.14.18]

- Let Left/Right cycle the Settings overlay's Availability row (Right = forward any -> free -> paid, Left = backward), matching the same directional idiom the Layout row already uses one case below it.

## [1.14.17]

- Add Z.ai, MiniMax, Moonshot, and Tencent manufacturer icons for clearer provider identity.
- Add Xiaomi and NVIDIA manufacturer icons for clearer provider identity.
- Add contract coverage for manufacturer icon rendering and alignment.
- Make `x` close child TUI windows and exit the application from the main window.
- Add regression coverage for `x` handling across child TUI windows and the main window.
- Fix Settings overlay Availability row opening the Columns editor instead of cycling availability.

## [1.14.16]

- Stop Left arrow from quitting the TUI's bare main view; it shared the close-overlay-or-quit keymap entry with Esc/h.

## [1.14.15]

- Trust `model-map.tsv`'s vals.ai/swebench.com mapping for identity classification instead of requiring an exact slug match, so cross-namespace mappings (Kimi, GLM, Grok, and similar) are no longer silently excluded from ranking.
- Prefer the independent vals.ai measurement over the self-submitted swebench.com leaderboard, which now takes the median across scaffold submissions instead of the max.
- Fall through to the next-priority source when the top-priority source's row fails identity classification.

## [1.14.14]

- Make `x` exit the main TUI and close child or modal windows.
- Add regression coverage for `x` handling, including the Cyrillic `ч` key.

## [1.14.11]

- Use terminal-compatible display widths for variation-selector manufacturer icons while preserving a two-column icon slot.
- Add CLI and TUI alignment contract coverage across terminal widths and configured icon variants.

## [1.14.10]

- Align manufacturer icons and model table columns consistently in the CLI and TUI.
- Add contract coverage for display-width alignment across table and configuration paths.

## [1.14.4]

- Normalize manufacturer icon spacing and display width for consistent table alignment.

## [1.14.3]

- Add a Meta manufacturer icon for clearer provider identity.
- Add configurable `table.name_width` support for CLI and TUI model tables.

## [1.14.0]

- Сделать заголовки и значения таблицы моделей однозначнее для score, Q/P, контекста и цен.
- Сохранить поисковый запрос TUI между обновлениями, показывать число совпадений и корректно очищать поиск.
- Исправить limit и разделитель платных и бесплатных моделей в режиме `top-paid-free`.
- Перестроить экран деталей модели: сначала task fit, цены и оценки, затем provenance, описание и заметки.

## [1.13.41]

- Add selected emoji manufacturer icons for clearer provider identity in the CLI, TUI, and model detail views.
- Use width-safe rendering so manufacturer icons remain correctly aligned across terminal widths.

## [1.13.40]

- Add individual ASCII manufacturer icons for clearer provider identity.
- Verify the Arena identity fallback when manufacturer metadata is incomplete.
- Display manufacturer icons safely in the CLI, TUI, and model detail views.

## [1.13.39]

- Correct the Arena manufacturer/provider fallback so provider identity remains accurate when manufacturer metadata is incomplete.
- Add ASCII producer badges to the CLI, TUI, and model detail views.
- Show pricing history in the model detail view.
- Move Task fit to the beginning of the model detail view.

## [1.13.38]

- Redesign the model detail view with grouped sections, aligned metadata cells, and a calmer color palette for clearer scanning.
- Preserve the existing narrow-terminal behavior so the detail view remains usable in constrained terminal widths.

## [1.13.37]

- Add less-style help search with `n` for next and `N` for previous, match counts and zero-state feedback, current-match highlighting, and a discoverable `v` shortcut.

## [1.13.36]

- Synchronize with the remote local-only release transition.
- Preserve release packaging without the macOS-only LaunchAgent prerequisite for Linux archives.

## [1.13.35]

- Keep the macOS-only LaunchAgent check from blocking the Linux release archive build.
- Preserve the separate LaunchAgent check.

## [1.13.34]

- Fully remove the GitHub Actions workflows.
- Keep release packaging and publication local-only.

## [1.13.33]

- Remove GitHub Actions workflows from the release process.
- Switch releases to a local-only workflow.

## [1.13.29]

- Preserve benchmark provenance and source-family-aware product identity, keeping mismatched, missing, legacy, and observation-only scores out of quality, Q/P, filters, and ranking.
- Treat Arena model keys as a separate namespace and reject ambiguous or cross-namespace identity matches while retaining raw Elo metadata.

## [1.13.31]

- Migrate empty and legacy persisted TUI filters to the configured default while preserving custom filters and explicit CLI overrides.
- Show the effective default filter in the TUI editor and remove persisted overrides when the filter is cleared.

## [1.13.30]

- Complete Q/P and availability metadata for valid Arena rows, including English `n/a` labels and paid/free defaults.
- Add tri-state paid/free filtering with the `p` hotkey, top paid/free layout with the `v` hotkey, and configurable `top_n` defaults.
- Unify filter, sort, search, and limit processing and persist configuration changes with runtime reload support.

## [1.13.28]

- Preserve model detail metadata and provenance in refreshed snapshots and expose it in the model detail view.
- Canonicalize ranking utility and displayed Q/P as `full_utility / mixed_price`, with price-independent base quality and provenance-aware metadata.

## [1.13.27]

- Treat persisted zero context and input/output predicates as `(any)` in the TUI filter editor and omit them when saving the filter.
- Add regression coverage for zero context and input/output predicates in TUI filter parsing and serialization.

## [1.13.26]

- Make `Space` the default main-screen TUI score-source switch and share the source-switch path with Settings.
- Include the runtime/build version in compact and full interactive help.

## [1.13.25]

- Add configurable TUI key bindings through `tui_keymap`, including validation and help rendering.
- Show pending and error states while switching the TUI score source from the local snapshot.

## [1.13.24]

- Treat persisted zero context and input/output predicates as `(any)` in the TUI filter editor and omit them when saving the filter.
- Add regression coverage for zero context and input/output predicates in TUI filter parsing and serialization.

## [1.13.22]

- Correct TUI help so `Enter / Right / l` opens model details and `Space` switches the score source in Settings.

## [1.13.21]

- Group TUI help hotkeys by navigation, data/view, filters/settings, task-fit codes, and general help.
- Keep one action per help row and make help columns responsive on narrow terminals.
- Document and test switching the score source between SWE-bench and Arena.
- Add regression coverage for grouped hotkeys, single-action rows, and responsive help columns.

## [1.13.20]

- Add a macOS LaunchAgent refresh workflow and deterministic local release packaging for the LaunchAgent and cron runtime scripts.

## [1.13.19]

- Add a macOS LaunchAgent refresh workflow with a 15-minute `StartInterval=900` schedule and idempotent Make targets.
- Package the LaunchAgent and cron runtime scripts in deterministic local release archives while keeping the LaunchAgent test script out of runtime packages.
- Document LaunchAgent installation, status, manual start, uninstall, and local release packaging.

## [1.13.18]

- Treat persisted zero context and input/output predicates as `(any)` in the TUI filter editor and omit them when saving the filter.
- Add regression coverage for zero context and input/output predicates in TUI filter parsing and serialization.

## [1.13.17]

- Treat persisted zero context and input/output predicates as `(any)` in the TUI filter editor and omit them when saving the filter.

## [1.13.16]

- Open the TUI filter form with `(any)` for unset numeric fields, while preserving explicit YAML, saved, and CLI filters.
- Canonicalize TUI numeric filter values: integer quality/context fields and
  two-decimal input/output prices, including configured absolute step sizes.
- Change default TUI Input/Output price steps to $0.05 while keeping YAML overrides.
- Preserve legacy percentage-based `tui_steps` configs while rejecting mixed
  legacy and new schemas, and document the new numeric configuration contract.

## [1.13.15]

- Open the TUI filter form with `(any)` for unset numeric fields, while preserving explicit YAML, saved, and CLI filters.
- Canonicalize TUI numeric filter values: integer quality/context fields and
  two-decimal input/output prices, including configured absolute step sizes.
- Change default TUI Input/Output price steps to $0.05 while keeping YAML overrides.
- Preserve legacy percentage-based `tui_steps` configs while rejecting mixed
  legacy and new schemas, and document the new numeric configuration contract.

## [1.13.14]

- Open the TUI filter form with `(any)` for unset numeric fields, while preserving explicit YAML, saved, and CLI filters.
- Canonicalize TUI numeric filter values: integer quality/context fields and
  two-decimal input/output prices, including configured absolute step sizes.
- Change default TUI Input/Output price steps to $0.05 while keeping YAML overrides.
- Preserve legacy percentage-based `tui_steps` configs while rejecting mixed
  legacy and new schemas, and document the new numeric configuration contract.

## [1.13.13]

- Canonicalize TUI numeric filter values: integer quality/context fields and
  two-decimal input/output prices, including configured absolute step sizes.
- Change default TUI Input/Output price steps to $0.05 while keeping YAML overrides.
- Preserve legacy percentage-based `tui_steps` configs while rejecting mixed
  legacy and new schemas, and document the new numeric configuration contract.

## [1.13.12]

- Canonicalize TUI numeric filter values: integer quality/context fields and
  two-decimal input/output prices, including configured absolute step sizes.
- Change default TUI Input/Output price steps to $0.05 while keeping YAML overrides.
- Preserve legacy percentage-based `tui_steps` configs while rejecting mixed
  legacy and new schemas, and document the new numeric configuration contract.

## [1.13.11]

- Canonicalize TUI numeric filter values: integer quality/context fields and
  two-decimal input/output prices, including configured absolute step sizes.
- Preserve legacy percentage-based `tui_steps` configs while rejecting mixed
  legacy and new schemas, and document the new numeric configuration contract.

## [1.13.10]

- Add configurable `tui_steps` integer display and numeric step values for the TUI filter form.
- Preserve up/down field navigation, left/right tier navigation and left/right numeric steppers in the TUI filter form.
- Add config support for `cache.dir`, `cache.ttl`, `cache.request_timeout`, table/TUI preferences and limits, and mixed-utility ranking settings.
- Resolve relative cache paths against `data_dir`, preserve CLI-over-config precedence, and handle zero durations as disabled settings.
- Improve `init` and cache path handling, and document the new configuration options and limits.
- Add regression and integration coverage for configuration, cache, refresh, table and TUI behavior.

## [1.13.9]

- Add up/down cursor navigation, left/right tier selection, and left/right numeric steppers to the TUI filter form.

## [1.13.8]

- Maintenance release with no functional changes since 1.13.7.

## [1.13.5]

- Add left and right arrow navigation to the TUI tier picker.

## [1.13.7]

- Add left and right arrow navigation to the TUI tier picker.

## [1.13.2]

- Harden local release archive checksums and manifests across supported platforms.
## [1.13.1]

- Add a tier picker to the TUI filter form using the canonical tier whitelist.

## [1.12.1]

- Maintenance release with no functional changes since 1.12.0.

## [1.12.0]

- Accept quality filter values in both `0..1` and `0..100` ranges.
- Support comma-separated values in CLI filters.
- Expand filter help and status information.
- Add a structured TUI filter form with persistence.

## [1.11.1]

- Maintenance release with no functional changes since 1.11.0.

## [1.11.0]

- Add a dedicated Filter form to the TUI for editing structured filters with checkbox and numeric fields, including apply, cancel and clear actions.
- Persist the active TUI filter in the configuration and restore it when reopening the filter form.
- Rework the TUI help layout into aligned shortcut columns and document filter-form navigation, help search and keyboard shortcuts.

## [1.10.1]

- Maintenance release with no functional changes since 1.10.0.

## [1.10.0]

- Add a Settings overlay to the TUI for switching ranking and score source, editing the structured filter and reviewing selected columns; score-source changes use the local snapshot without a network request.
- Add the `o` Settings shortcut, including its Russian keyboard-layout alias, and keep the active filter, ranking and score-source state visible in the overlay.
- Update the generated model comparison with current catalogue prices, contexts, model coverage and quality/price calculations.

## [1.9.0]

- Highlight all visible help-search matches in the TUI while preserving display case, layout, header styling and the unstyled input/footer lines.

## [1.7.0]

- Show the help search query while it is being typed: `/` inside the TUI help now draws a live `/ <query>_` input line above the help footer, exactly like the model list's own search line, and the scrollable help text gives up exactly one row while it is shown.

## [1.6.0]

- Make every single-character TUI hotkey work under the Russian keyboard layout: the pressed key is resolved through an explicit, code-defined character alias table (no `locale`/`LANG` lookup, no OS keyboard query, no extended keyboard protocol), while the built-in help stays English-only.
- Show the model's OpenRouter page link on the TUI detail screen, built from the catalogue's `canonical_slug`, plus a HuggingFace repository link for the models that have one.
- Colour-code the TUI detail screen: screen title, block headings, field labels, links and the `н/д` placeholder. Styling is applied strictly after layout, so scrolling, wrapping and truncation are unchanged.
- Carry the OpenRouter catalogue's `canonical_slug` and `hugging_face_id` through the pipeline and the run snapshot, including the degraded path where the catalogue fetch fails, with no additional HTTP request and no new cache entry.

## [1.5.0]

- Add cosign-based release signing and provenance verification (static key pair, no Fulcio/Rekor/transparency log): `make sign`, `make attest`, `make verify-provenance`.
- Add a `permissions:` block and pin GitHub Actions to immutable commit SHAs in CI.
- Fix README documenting the wrong TUI refresh hotkey (`r` instead of the actual `R`).
- Install `govulncheck`/`osv-scanner` in the release CI job and surface `dependency-check` blockers instead of a bare exit code.

## [1.4.0]

- Add a full-screen model detail view to `openrouter tui` (`Enter`/`→`/`l` to open, `Esc`/`←`/`h` to close): release date, owner, tier, context, full pricing including the long-context tier, both score sources in separate labelled blocks, task fit, note and the vendor description, word-wrapped instead of truncated.
- Carry the OpenRouter catalogue's `created` and `description` fields through the pipeline and the run snapshot, with no additional HTTP request and no new cache entry.

## [1.3.0]

- Extend `model-map.tsv` with 23 more manual model declarations (SWE-bench Verified sources), cutting the local table's `н/д` Status count from 34/56 to 24/56.
- Add an LMSYS Arena score source with the `--score-source=swebench|arena` flag on `table` and `tui`, an independent Elo-based view (`arena.ai/leaderboard/text`) that never blends with SWE-bench Verified numbers; the generated `docs/openrouter-model-comparison.md` stays SWE-bench-only.
- Fix stale "no score exists" notes in `notes.yaml` for models now covered by live SWE-bench sources, and drop the resulting dead `no_score_reason` field.

## [1.2.3]

- Add a configurable ranking formula for tuning the balance between model quality and price.
- Add local read-only release verification for the stable formula, installed package, release tag, and CLI checks without reinstalling or publishing.

## [1.2.1]

- Make `verify-release` a read-only check of the local stable Homebrew formula and installed package.
- Verify the exact release tag, immutable commit, formula metadata, installed version, CLI versions, and `brew test` without reinstalling or publishing.
- Keep external GitHub publication, signing, and provenance verification explicitly outside the repository.

## [1.2.0]

- Make mixed-utility ranking the default for table and TUI output, with tier-aware ordering.
- Add configurable `ranking.mixed_utility.price_weight` for balancing quality and price.
- Preserve legacy Q/P and tier-priority ranking modes through explicit `--ranking` values.
