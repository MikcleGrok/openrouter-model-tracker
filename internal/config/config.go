// Package config reads ~/.config/openrouter/config.yaml, so that a bare
// `openrouter refresh` already knows where the project data lives and where the
// generated document goes. Relative runtime paths are anchored to the config
// file by the command layer.
package config

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/sboborikin/openrouter-model-tracker/internal/filter"
	"github.com/sboborikin/openrouter-model-tracker/internal/keymap"
	"github.com/sboborikin/openrouter-model-tracker/internal/pricing"
	"github.com/sboborikin/openrouter-model-tracker/internal/ranking"
	"gopkg.in/yaml.v3"
)

// Config is the whole configuration file.
type Config struct {
	DataDir          string         `yaml:"data_dir"`
	DefaultOutput    string         `yaml:"default_output"`
	DefaultFilter    string         `yaml:"default_filter"`
	DefaultFilterSet bool           `yaml:"-"`
	Cache            CacheConfig    `yaml:"cache"`
	Table            TableConfig    `yaml:"table"`
	TUI              TUIConfig      `yaml:"tui"`
	TUIFilter        string         `yaml:"tui_filter"`
	TUIFilterSet     bool           `yaml:"-"`
	TUILanguage      string         `yaml:"tui_language"`
	TUISteps         TUISteps       `yaml:"tui_steps"`
	TUIKeymap        TUIKeymap      `yaml:"tui_keymap"`
	Ranking          RankingConfig  `yaml:"ranking"`
	Pricing          PricingConfig  `yaml:"pricing"`
	Icons            IconConfig     `yaml:"icons"`
	Feedback         FeedbackConfig `yaml:"feedback"`
}

// PricingConfig lets the displayed Quality/Price column's input:output price
// mix be set independently of internal/ranking's own
// ranking.mixed_utility.price.{input_weight,output_weight}, which only feeds
// the mixed-utility ranking formula's own price_mix/quality_price terms.
// pricing.MixedPrice's built-in 3:1 blend stays the default when neither key
// is set.
type PricingConfig struct {
	MixInputWeight  *float64 `yaml:"mix_input_weight"`
	MixOutputWeight *float64 `yaml:"mix_output_weight"`
}

// EffectiveMixWeights returns the input:output weights the displayed
// Quality/Price column blends prices with, defaulting to
// pricing.MixedPrice's built-in 3:1 ratio when a key is not set. An explicit
// weight must be finite and non-negative, and the two together must have a
// positive sum — the same shape ranking.PriceConfig's own
// input_weight/output_weight already enforces in internal/ranking.Compile.
func (c PricingConfig) EffectiveMixWeights() (input, output float64, err error) {
	input, output = pricing.DefaultMixInputWeight, pricing.DefaultMixOutputWeight
	if c.MixInputWeight != nil {
		input = *c.MixInputWeight
	}
	if c.MixOutputWeight != nil {
		output = *c.MixOutputWeight
	}
	if !finiteNonNegative(input) || !finiteNonNegative(output) || input+output <= 0 {
		return 0, 0, errors.New("pricing.mix_input_weight and pricing.mix_output_weight must be finite, non-negative, and have a positive sum")
	}
	return input, output, nil
}

func finiteNonNegative(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) && v >= 0 }

// IconConfig controls manufacturer badges shown by the CLI and TUI.
type IconConfig struct {
	Manufacturers map[string]string `yaml:"manufacturers"`
	Unknown       string            `yaml:"unknown"`
}

// defaultManufacturerIcons maps a manufacturer to its badge.
//
// Every entry must be a single rune at or above U+1F300 with no variation
// selector. Below that range emoji presentation is not a property of the
// codepoint, so a terminal with no glyph for it in the monospace face falls
// back to an emoji font and paints two cells where every width table reports
// one — which misaligns the whole column. The earlier "Ⓩ"/"Ⓝ"/"ⓧ" did this.
// For "Ⓜ️" (meta), "♟️" (minimax) and "🌪️" (mistral), the mismatch direction
// was opposite: width libraries claimed 2 cells, but the real terminal renders
// them only 1 cell wide, still misaligning the column.
// TestDefaultManufacturerIconsAreSingleModernPictographs enforces it.
var defaultManufacturerIcons = map[string]string{
	"openai": "🌀", "anthropic": "🔶", "google": "🌐", "meta": "🔵",
	"deepseek": "🐋", "qwen": "🌸", "mistral": "💨", "xai": "🚀", "xiaomi": "🟠", "nvidia": "🟢",
	"z.ai": "🔷", "minimax": "🎲", "moonshot": "🌙", "tencent": "🐧",
}

var manufacturerIconAliases = map[string]string{"alibaba": "qwen", "alibaba cloud": "qwen"}

const defaultUnknownIcon = "❔"

func DefaultIconConfig() IconConfig {
	return IconConfig{Manufacturers: cloneStringMap(defaultManufacturerIcons), Unknown: defaultUnknownIcon}
}

func (c IconConfig) WithDefaults() IconConfig {
	defaults := DefaultIconConfig()
	for name, icon := range c.Manufacturers {
		name = normalizeIconName(name)
		if name == "" {
			continue
		}
		if validIcon(icon) {
			defaults.Manufacturers[name] = strings.TrimSpace(icon)
		}
	}
	if validIcon(c.Unknown) {
		defaults.Unknown = strings.TrimSpace(c.Unknown)
	}
	return defaults
}

func (c IconConfig) Icon(name string) string {
	c = c.WithDefaults()
	normalized := normalizeIconName(name)
	match := ""
	icon := c.Unknown
	searchNames := []string{normalized}
	for alias, canonical := range manufacturerIconAliases {
		if strings.Contains(normalized, alias) {
			searchNames = append(searchNames, canonical)
		}
	}
	for _, searchName := range searchNames {
		for candidate, candidateIcon := range c.Manufacturers {
			if !strings.Contains(searchName, candidate) {
				continue
			}
			if len(candidate) > len(match) || (len(candidate) == len(match) && candidate < match) {
				match, icon = candidate, candidateIcon
			}
		}
	}
	return icon
}

func normalizeIconName(value string) string {
	return strings.ToLower(strings.Join(strings.Fields(value), " "))
}

func validIcon(value string) bool {
	value = strings.TrimSpace(value)
	return value != "" && !strings.ContainsFunc(value, func(r rune) bool { return unicode.IsSpace(r) || r == '\x1b' || r < 0x20 })
}

func cloneStringMap(source map[string]string) map[string]string {
	result := make(map[string]string, len(source))
	for key, value := range source {
		result[key] = value
	}
	return result
}

// TUIKeymap groups configurable bindings by screen context and action.
type TUIBindings []string

func (b *TUIBindings) UnmarshalYAML(value *yaml.Node) error {
	if value.Kind == yaml.ScalarNode {
		*b = TUIBindings{value.Value}
		return nil
	}
	if value.Kind != yaml.SequenceNode {
		return fmt.Errorf("bindings must be a string or list of strings")
	}
	var bindings []string
	if err := value.Decode(&bindings); err != nil {
		return err
	}
	*b = bindings
	return nil
}

type TUIKeymap map[string]map[string]TUIBindings

var defaultTUIKeymap = TUIKeymap{
	"main":     {"open_settings": {"o"}, "open_details": {"enter", "right"}, "language_toggle": {"l"}, "close": {"esc", "h"}, "help": {"?"}, "full_help": {"f1"}, "navigate_up": {"up", "k"}, "navigate_down": {"down", "j"}, "switch_source": {"space"}, "cycle_availability": {"p"}, "toggle_layout": {"v"}},
	"settings": {"close": {"esc", "o"}, "navigate_up": {"up", "k"}, "navigate_down": {"down", "j"}, "switch_source": {"space", "enter"}},
	"detail":   {"close": {"esc", "h"}, "navigate_up": {"up", "k"}, "navigate_down": {"down", "j"}},
	"help":     {"close": {"esc", "?"}, "full_help": {"f1"}, "navigate_up": {"up", "k"}, "navigate_down": {"down", "j"}},
	"columns":  {"close": {"esc"}, "navigate_up": {"up", "k"}, "navigate_down": {"down", "j"}, "toggle": {"space"}, "apply": {"enter"}},
	"filter":   {"close": {"esc"}, "navigate_up": {"up", "k"}, "navigate_down": {"down", "j"}, "toggle": {"space"}, "apply": {"enter"}},
	// feedback governs the Feedback detail tab's own sub-mode actions only
	// (entering/leaving the rating form, retrying a failed load, and asking
	// to see the community aggregate excluding the user's own vote); it
	// never touches Esc-closes-detail, tab navigation, or scrolling, all of
	// which stay owned by "detail" above.
	"feedback": {"edit": {"e"}, "save": {"ctrl+s"}, "cancel": {"esc"}, "retry": {"r"}, "others": {"o"}},
}

var tuiKeymapActions = map[string]map[string]bool{
	"main":     {"open_settings": true, "open_details": true, "language_toggle": true, "close": true, "help": true, "full_help": true, "navigate_up": true, "navigate_down": true, "switch_source": true, "cycle_availability": true, "toggle_layout": true},
	"settings": {"close": true, "navigate_up": true, "navigate_down": true, "switch_source": true},
	"detail":   {"close": true, "navigate_up": true, "navigate_down": true},
	"help":     {"close": true, "full_help": true, "navigate_up": true, "navigate_down": true},
	"columns":  {"close": true, "navigate_up": true, "navigate_down": true, "toggle": true, "apply": true},
	"filter":   {"close": true, "navigate_up": true, "navigate_down": true, "toggle": true, "apply": true},
	"feedback": {"edit": true, "save": true, "cancel": true, "retry": true, "others": true},
}

func DefaultTUIKeymap() TUIKeymap {
	return cloneTUIKeymap(defaultTUIKeymap)
}

func (k TUIKeymap) WithDefaults() TUIKeymap {
	result := DefaultTUIKeymap()
	for context, actions := range k {
		if _, ok := tuiKeymapActions[context]; !ok {
			continue
		}
		for action, bindings := range actions {
			result[context][action] = canonicalTUIBindings(bindings)
		}
	}
	return result
}

func canonicalTUIBindings(bindings TUIBindings) TUIBindings {
	result := make(TUIBindings, 0, len(bindings))
	for _, binding := range bindings {
		result = append(result, keymap.CanonicalBinding(binding))
	}
	return result
}

func cloneTUIKeymap(source TUIKeymap) TUIKeymap {
	result := make(TUIKeymap, len(source))
	for context, actions := range source {
		result[context] = make(map[string]TUIBindings, len(actions))
		for action, bindings := range actions {
			result[context][action] = append([]string(nil), bindings...)
		}
	}
	return result
}

// FeedbackConfig configures the optional TUI-side connection to a running
// feedback-server process (internal/feedback/httpapi, a separate binary —
// cmd/feedback-server). It is a strictly typed, validated section, but every
// field is optional and Enabled defaults to false, so a config file written
// before this section existed — or one that simply never mentions
// "feedback:" — still loads exactly as before, with the feedback-dependent
// parts of the TUI staying off (plan 7.1: "чтобы существующий TUI и старые
// конфиги продолжили работать без сервера").
//
// TokenFile and IdentityFile are relative-path-resolved by the same
// convention the rest of this package already uses for DataDir/DefaultOutput
// (cmd/openrouter/main.go's resolveConfigPath, applied by that command layer
// against this config's own file path) — this package only validates the
// raw configured string, it never joins it against a directory itself.
type FeedbackConfig struct {
	Enabled        bool                   `yaml:"enabled"`
	Endpoint       string                 `yaml:"endpoint"`
	TokenFile      string                 `yaml:"token_file"`
	IdentityFile   string                 `yaml:"identity_file"`
	RequestTimeout string                 `yaml:"request_timeout"`
	Consumer       FeedbackConsumerConfig `yaml:"consumer"`
}

// FeedbackConsumerConfig documents the separate trusted-consumer contract's
// own client shape (plan 4.5/6.1/7.1): its own endpoint, its own
// consumer_token_file — never interchangeable with FeedbackConfig.TokenFile,
// a completely different credential — and its own timeout. Nothing in this
// repo (cmd/openrouter, internal/feedback/client) actually reads this
// section today: it exists so an external inference runtime/adapter that
// wants to call the consumer signal endpoint has one documented config shape
// to mirror, per plan 7.1's "реальный inference runtime может владеть
// собственным эквивалентным config, но обязан использовать отдельный
// consumer token file."
type FeedbackConsumerConfig struct {
	Endpoint          string `yaml:"endpoint"`
	ConsumerTokenFile string `yaml:"consumer_token_file"`
	RequestTimeout    string `yaml:"request_timeout"`
}

// DefaultFeedbackEndpoint matches cmd/feedback-server's own default --listen
// address (127.0.0.1:8787), so a local MVP setup following the plan's own
// worked example (feedback-server token init -> feedback-server ->
// feedback init -> feedback.enabled: true) needs no endpoint override at all.
const DefaultFeedbackEndpoint = "http://127.0.0.1:8787"

// DefaultFeedbackRequestTimeout matches plan 7.1's own worked example
// (request_timeout: 3s).
const DefaultFeedbackRequestTimeout = 3 * time.Second

// feedbackMaxURLLength/feedbackMaxPathLength bound FeedbackConfig's string
// fields (plan 7.1: "ограниченный размер token" — this package holds only
// paths and a URL, never the token itself, so the bound is applied here to
// the configured strings; internal/feedback/client separately bounds the
// actual token/identity *file content* it reads at request time). Both
// limits are generous for any real value and exist only to reject
// obviously-wrong input (e.g. an entire file pasted into the wrong key).
const (
	feedbackMaxURLLength  = 2048
	feedbackMaxPathLength = 4096
)

// defaultFeedbackConfigPath mirrors DefaultPath's own "user home, else a
// relative fallback" pattern.
func defaultFeedbackConfigPath(name string) string {
	home, err := os.UserHomeDir()
	if err != nil {
		return filepath.Join(".config", "openrouter", name)
	}
	return filepath.Join(home, ".config", "openrouter", name)
}

// DefaultFeedbackTokenFile, DefaultFeedbackIdentityFile and
// DefaultFeedbackConsumerTokenFile are what a bare `feedback: {}` (or no
// "feedback:" key at all) falls back to — distinct default paths so the
// user token and the consumer token never collide by default.
func DefaultFeedbackTokenFile() string { return defaultFeedbackConfigPath("feedback-token") }
func DefaultFeedbackIdentityFile() string {
	return defaultFeedbackConfigPath("feedback-identity")
}
func DefaultFeedbackConsumerTokenFile() string {
	return defaultFeedbackConfigPath("feedback-consumer-token")
}

func (c FeedbackConfig) EffectiveEndpoint() string {
	if strings.TrimSpace(c.Endpoint) == "" {
		return DefaultFeedbackEndpoint
	}
	return c.Endpoint
}

func (c FeedbackConfig) EffectiveTokenFile() string {
	if strings.TrimSpace(c.TokenFile) == "" {
		return DefaultFeedbackTokenFile()
	}
	return c.TokenFile
}

func (c FeedbackConfig) EffectiveIdentityFile() string {
	if strings.TrimSpace(c.IdentityFile) == "" {
		return DefaultFeedbackIdentityFile()
	}
	return c.IdentityFile
}

// EffectiveRequestTimeout parses RequestTimeout, defaulting to
// DefaultFeedbackRequestTimeout when unset. Unlike Cache's
// EffectiveTTL/EffectiveRequestTimeout, an explicit value must be strictly
// positive (plan 7.1: "положительный timeout") — there is no "explicit
// zero means disabled" state for a network request timeout here.
func (c FeedbackConfig) EffectiveRequestTimeout() (time.Duration, error) {
	return parsePositiveDuration(c.RequestTimeout, DefaultFeedbackRequestTimeout, "feedback.request_timeout")
}

// Validate checks every field of a FeedbackConfig (plan 7.1: "Проверять URL
// scheme/host, положительный timeout и ограниченный размер token"),
// including its nested Consumer section, and that the two credentials'
// paths are not accidentally configured to the same file (plan 7.1:
// "feedback.token_file и feedback.consumer.consumer_token_file — разные
// credentials и не могут быть заменены друг другом"). It always validates
// the *effective* (defaulted) values, so a config with no "feedback:" key at
// all — every field its zero value — validates trivially against this
// section's own defaults, which is what keeps loading an old config
// backward compatible.
func (c FeedbackConfig) Validate() error {
	if _, err := c.EffectiveRequestTimeout(); err != nil {
		return err
	}
	if err := validateFeedbackEndpoint("feedback.endpoint", c.EffectiveEndpoint()); err != nil {
		return err
	}
	if err := validateFeedbackPathLength("feedback.token_file", c.EffectiveTokenFile()); err != nil {
		return err
	}
	if err := validateFeedbackPathLength("feedback.identity_file", c.EffectiveIdentityFile()); err != nil {
		return err
	}
	if err := c.Consumer.Validate(); err != nil {
		return err
	}
	if c.EffectiveTokenFile() == c.Consumer.EffectiveConsumerTokenFile() {
		return fmt.Errorf("feedback.token_file and feedback.consumer.consumer_token_file must be different files")
	}
	return nil
}

func (c FeedbackConsumerConfig) EffectiveEndpoint() string {
	if strings.TrimSpace(c.Endpoint) == "" {
		return DefaultFeedbackEndpoint
	}
	return c.Endpoint
}

func (c FeedbackConsumerConfig) EffectiveConsumerTokenFile() string {
	if strings.TrimSpace(c.ConsumerTokenFile) == "" {
		return DefaultFeedbackConsumerTokenFile()
	}
	return c.ConsumerTokenFile
}

func (c FeedbackConsumerConfig) EffectiveRequestTimeout() (time.Duration, error) {
	return parsePositiveDuration(c.RequestTimeout, DefaultFeedbackRequestTimeout, "feedback.consumer.request_timeout")
}

func (c FeedbackConsumerConfig) Validate() error {
	if _, err := c.EffectiveRequestTimeout(); err != nil {
		return err
	}
	if err := validateFeedbackEndpoint("feedback.consumer.endpoint", c.EffectiveEndpoint()); err != nil {
		return err
	}
	if err := validateFeedbackPathLength("feedback.consumer.consumer_token_file", c.EffectiveConsumerTokenFile()); err != nil {
		return err
	}
	return nil
}

func parsePositiveDuration(value string, fallback time.Duration, name string) (time.Duration, error) {
	if value == "" {
		return fallback, nil
	}
	d, err := time.ParseDuration(value)
	if err != nil || d <= 0 {
		return 0, fmt.Errorf("%s must be a positive duration such as 3s", name)
	}
	return d, nil
}

func validateFeedbackEndpoint(field, raw string) error {
	if len(raw) > feedbackMaxURLLength {
		return fmt.Errorf("%s must be at most %d characters", field, feedbackMaxURLLength)
	}
	u, err := url.Parse(raw)
	if err != nil {
		return fmt.Errorf("%s must be a valid URL: %w", field, err)
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return fmt.Errorf("%s must use the http or https scheme", field)
	}
	if u.Host == "" {
		return fmt.Errorf("%s must include a host", field)
	}
	return nil
}

func validateFeedbackPathLength(field, raw string) error {
	if strings.TrimSpace(raw) == "" {
		return fmt.Errorf("%s must not be empty", field)
	}
	if len(raw) > feedbackMaxPathLength {
		return fmt.Errorf("%s must be at most %d characters", field, feedbackMaxPathLength)
	}
	return nil
}

type CacheConfig struct {
	Dir               string `yaml:"dir"`
	TTL               string `yaml:"ttl"`
	RequestTimeout    string `yaml:"request_timeout"`
	TTLSet            bool   `yaml:"-"`
	RequestTimeoutSet bool   `yaml:"-"`
}

type TableConfig struct {
	Sort        string    `yaml:"sort"`
	Ranking     string    `yaml:"ranking"`
	ScoreSource string    `yaml:"score_source"`
	Limit       int       `yaml:"limit"`
	TaskFit     string    `yaml:"task_fit"`
	NameWidth   NameWidth `yaml:"name_width"`
	IconGap     IconGap   `yaml:"icon_gap"`
	IconGaps    IconGaps  `yaml:"icon_gaps"`
}

// IconGap is the number of spaces after the fixed manufacturer icon slot.
type IconGap int

const (
	DefaultIconGap IconGap = 1
	MaxIconGap     IconGap = 8
)

// IconGaps overrides the gap after the fixed icon slot for matching manufacturers.
type IconGaps map[string]IconGap

var defaultIconGaps = map[string]IconGap{}

func DefaultIconGaps() IconGaps {
	result := make(IconGaps, len(defaultIconGaps))
	for name, gap := range defaultIconGaps {
		result[name] = gap
	}
	return result
}

func (g *IconGaps) UnmarshalYAML(value *yaml.Node) error {
	if value.Kind != yaml.MappingNode {
		*g = IconGaps{}
		return nil
	}
	result := make(IconGaps, len(value.Content)/2)
	for i := 0; i < len(value.Content); i += 2 {
		name := normalizeIconName(value.Content[i].Value)
		if name == "" {
			continue
		}
		parsed, err := strconv.Atoi(strings.TrimSpace(value.Content[i+1].Value))
		if err != nil {
			result[name] = -1
			continue
		}
		result[name] = IconGap(parsed)
	}
	*g = result
	return nil
}

func (g IconGaps) WithDefaults() IconGaps {
	result := DefaultIconGaps()
	for rawName, gap := range g {
		name := normalizeIconName(rawName)
		if name == "" {
			continue
		}
		if gap < 0 || gap > MaxIconGap {
			delete(result, name)
			continue
		}
		result[name] = gap
	}
	return result
}

func (g IconGaps) EffectiveGap(name string, global int) int {
	normalized := normalizeIconName(name)
	match := ""
	gap := global
	for candidate, candidateGap := range g {
		if !strings.Contains(normalized, candidate) || candidateGap < 0 || candidateGap > MaxIconGap || len(candidate) < len(match) || (len(candidate) == len(match) && candidate >= match) {
			continue
		}
		match, gap = candidate, int(candidateGap)
	}
	return gap
}

func (g *IconGap) UnmarshalYAML(value *yaml.Node) error {
	parsed, err := strconv.Atoi(strings.TrimSpace(value.Value))
	if err != nil || parsed < 0 || parsed > int(MaxIconGap) {
		*g = DefaultIconGap
		return nil
	}
	*g = IconGap(parsed)
	return nil
}

// NameWidth is the preferred display width of the first table/TUI column.
type NameWidth int

const (
	DefaultNameWidth = 40
	MaxNameWidth     = 120
)

func (w *NameWidth) UnmarshalYAML(value *yaml.Node) error {
	parsed, err := strconv.Atoi(strings.TrimSpace(value.Value))
	if err != nil || parsed <= 0 || parsed > MaxNameWidth {
		*w = DefaultNameWidth
		return nil
	}
	*w = NameWidth(parsed)
	return nil
}

func (c TableConfig) EffectiveNameWidth() int {
	if c.NameWidth <= 0 || c.NameWidth > MaxNameWidth {
		return DefaultNameWidth
	}
	return int(c.NameWidth)
}

func (c TableConfig) EffectiveIconGap() int {
	if c.IconGap < 0 || c.IconGap > MaxIconGap {
		return int(DefaultIconGap)
	}
	return int(c.IconGap)
}

func (c TableConfig) EffectiveIconGapFor(name string) int {
	return c.IconGaps.EffectiveGap(name, c.EffectiveIconGap())
}

type TUIConfig struct {
	RefreshInterval string `yaml:"refresh_interval"`
	Sort            string `yaml:"sort"`
	Ranking         string `yaml:"ranking"`
	ScoreSource     string `yaml:"score_source"`
	Limit           int    `yaml:"limit"`
	Layout          string `yaml:"layout"`
	TopN            int    `yaml:"top_n"`
}

// TUISteps contains unit-specific steps used by the structured TUI filter editor.
type TUISteps struct {
	QualityPoints int `yaml:"quality_points"`
	ContextTokens int `yaml:"context_tokens"`
	InputCents    int `yaml:"input_cents"`
	OutputCents   int `yaml:"output_cents"`
	// These fields are accepted for configs written before v1.13.10. They keep
	// their old percentage semantics and are not emitted by init.
	Quality int  `yaml:"quality"`
	Context int  `yaml:"context"`
	Input   int  `yaml:"input"`
	Output  int  `yaml:"output"`
	Legacy  bool `yaml:"-"`
}

type RankingConfig struct {
	MixedUtility ranking.Config `yaml:"mixed_utility"`
}

const DefaultMixedUtilityPriceWeight = ranking.DefaultPriceWeight

// DefaultFilter is empty: nothing is hidden unless the user asks for it.
const DefaultFilter = ""

// legacyTemplateFilter is what older `init` runs wrote into config.yaml, so it
// does not record a user's choice; "paid" is the way to ask for paid only.
const legacyTemplateFilter = "availability:paid"
const LegacyDefaultFilter = "quality>=75,has-q/p,availability:paid"
const DefaultTUILayout = "all"
const DefaultTUITopN = 3
const DefaultCacheDir = "cache"
const DefaultCacheTTL = 12 * time.Hour
const DefaultRequestTimeout = 30 * time.Second
const DefaultTUIRefreshInterval = 5 * time.Minute

const (
	DefaultTUIQualityPoints = 5
	DefaultTUIContextTokens = 8192
	DefaultTUIInputCents    = 5
	DefaultTUIOutputCents   = 5
)

func DefaultTUISteps() TUISteps {
	return TUISteps{QualityPoints: DefaultTUIQualityPoints, ContextTokens: DefaultTUIContextTokens, InputCents: DefaultTUIInputCents, OutputCents: DefaultTUIOutputCents}
}

func (s TUISteps) WithDefaults() TUISteps {
	if s.Legacy || (s.QualityPoints == 0 && s.ContextTokens == 0 && s.InputCents == 0 && s.OutputCents == 0 && (s.Quality != 0 || s.Context != 0 || s.Input != 0 || s.Output != 0)) {
		s.Legacy = true
		if s.Quality == 0 {
			s.Quality = DefaultTUIQualityPoints
		}
		if s.Context == 0 {
			s.Context = 5
		}
		if s.Input == 0 {
			s.Input = 5
		}
		if s.Output == 0 {
			s.Output = 5
		}
		return s
	}
	defaults := DefaultTUISteps()
	if s.QualityPoints == 0 {
		s.QualityPoints = defaults.QualityPoints
	}
	if s.ContextTokens == 0 {
		s.ContextTokens = defaults.ContextTokens
	}
	if s.InputCents == 0 {
		s.InputCents = defaults.InputCents
	}
	if s.OutputCents == 0 {
		s.OutputCents = defaults.OutputCents
	}
	return s
}

func (c CacheConfig) EffectiveDir() string {
	if c.Dir == "" {
		return DefaultCacheDir
	}
	return c.Dir
}

func (c CacheConfig) EffectiveTTL() (time.Duration, error) {
	return configuredDuration(c.TTL, DefaultCacheTTL, "cache.ttl", c.TTLSet)
}

func (c CacheConfig) EffectiveRequestTimeout() (time.Duration, error) {
	return configuredDuration(c.RequestTimeout, DefaultRequestTimeout, "cache.request_timeout", c.RequestTimeoutSet)
}

func (c TUIConfig) EffectiveRefreshInterval() (time.Duration, error) {
	return configuredDuration(c.RefreshInterval, DefaultTUIRefreshInterval, "tui.refresh_interval", false)
}

func configuredDuration(value string, fallback time.Duration, name string, set bool) (time.Duration, error) {
	if !set && value == "" {
		return fallback, nil
	}
	duration, err := time.ParseDuration(value)
	if err != nil || duration < 0 {
		return 0, fmt.Errorf("%s must be a non-negative duration such as 5m", name)
	}
	return duration, nil
}

const template = "# User configuration for openrouter. Relative paths are resolved from this config file.\n" +
	"data_dir: .\n" +
	"default_output: docs/openrouter-model-comparison.md\n" +
	"default_filter: ''\n" +
	"icons:\n" +
	"  manufacturers: {openai: '🌀', anthropic: '🔶', google: '🌐', meta: '🔵', deepseek: '🐋', qwen: '🌸', mistral: '💨', xai: '🚀', xiaomi: '🟠', nvidia: '🟢', z.ai: '🔷', minimax: '🎲', moonshot: '🌙', tencent: '🐧'}\n" +
	"  unknown: '❔'\n" +
	"tui_steps: {quality_points: 5, context_tokens: 8192, input_cents: 5, output_cents: 5}\n" +
	"tui_keymap:\n" +
	"  main: {open_settings: [o], open_details: [enter, right], language_toggle: [l], help: ['?'], full_help: [f1], navigate_up: [up, k], navigate_down: [down, j], switch_source: [space], cycle_availability: [p], toggle_layout: [v]}\n" +
	"  settings: {close: [esc, o], navigate_up: [up, k], navigate_down: [down, j], switch_source: [space, enter]}\n" +
	"  detail: {close: [esc, h], navigate_up: [up, k], navigate_down: [down, j]}\n" +
	"  help: {close: [esc, '?'], full_help: [f1], navigate_up: [up, k], navigate_down: [down, j]}\n" +
	"  columns: {close: [esc], navigate_up: [up, k], navigate_down: [down, j], toggle: [space], apply: [enter]}\n" +
	"  filter: {close: [esc], navigate_up: [up, k], navigate_down: [down, j], toggle: [space], apply: [enter]}\n" +
	"cache:\n" +
	"  dir: cache\n" +
	"  ttl: 12h\n" +
	"  request_timeout: 30s\n" +
	"table:\n" +
	"  sort: q/p\n" +
	"  ranking: mixed\n" +
	"  score_source: swebench\n" +
	"  limit: 0\n" +
	"  task_fit: short\n" +
	"  name_width: 40\n" +
	"  icon_gap: 1\n" +
	"tui:\n" +
	"  refresh_interval: 5m\n" +
	"  sort: q/p\n" +
	"  ranking: mixed\n" +
	"  score_source: swebench\n" +
	"  limit: 0\n" +
	"  layout: all\n" +
	"  top_n: 3\n" +
	"\n" +
	"ranking:\n" +
	"  mixed_utility:\n" +
	"    price_weight: 10\n" +
	"    price:\n" +
	"      input_weight: 3\n" +
	"      output_weight: 1\n" +
	"    tier_factors: {opus: 1, sonnet: 1, haiku: 0.5, free: 0, default: 0}\n" +
	"    # formula and price_weight cannot be used together; see README for the whitelist.\n" +
	"pricing:\n" +
	"  # mix_input_weight/mix_output_weight blend the displayed Quality/Price\n" +
	"  # column independently of ranking.mixed_utility.price above; 3:1 matches\n" +
	"  # the built-in default and changes nothing until edited.\n" +
	"  mix_input_weight: 3\n" +
	"  mix_output_weight: 1\n"

// Init creates the user config and the cache directory without replacing existing paths.
func Init(path, dataDir string) ([]string, error) {
	configExists := false
	if info, err := os.Stat(path); err == nil && info.IsDir() {
		return nil, fmt.Errorf("config: config path is a directory: %s", path)
	} else if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("config: inspect %s: %w", path, err)
	} else if err == nil {
		configExists = true
	}
	if dataDir == "" {
		dataDir = "."
		if configExists {
			configured, err := existingInitPaths(path)
			if err != nil {
				return nil, err
			}
			if configured.dataDir != "" {
				dataDir = configured.dataDir
			}
		}
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, fmt.Errorf("config: create parent directory: %w", err)
	}
	created := make([]string, 0, 2)
	configCreated := false
	rollbackConfig := func() {
		if configCreated {
			_ = os.Remove(path)
		}
	}
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if errors.Is(err, fs.ErrExist) {
		created = append(created, "Already exists: "+path)
	} else if err != nil {
		return nil, fmt.Errorf("config: create %s: %w", path, err)
	} else {
		configCreated = true
		body, err := configTemplate(dataDir)
		if err != nil {
			file.Close()
			rollbackConfig()
			return nil, err
		}
		if _, err := file.WriteString(body); err != nil {
			file.Close()
			rollbackConfig()
			return nil, fmt.Errorf("config: write %s: %w", path, err)
		}
		if err := file.Close(); err != nil {
			rollbackConfig()
			return nil, fmt.Errorf("config: close %s: %w", path, err)
		}
		created = append(created, "Created: "+path)
	}

	cacheRoot := dataDir
	if !filepath.IsAbs(cacheRoot) {
		cacheRoot = filepath.Join(filepath.Dir(path), cacheRoot)
	}
	cacheDir := DefaultCacheDir
	if configExists {
		configured, err := existingInitPaths(path)
		if err != nil {
			return nil, err
		}
		if configured.cacheDir != "" {
			cacheDir = configured.cacheDir
		}
	}
	cachePath := cacheDir
	if !filepath.IsAbs(cachePath) {
		cachePath = filepath.Join(cacheRoot, cachePath)
	}
	cacheInfo, cacheErr := os.Stat(cachePath)
	if cacheErr != nil && !errors.Is(cacheErr, fs.ErrNotExist) {
		rollbackConfig()
		return nil, fmt.Errorf("config: inspect cache directory: %w", cacheErr)
	}
	if cacheErr == nil {
		if !cacheInfo.IsDir() {
			rollbackConfig()
			return nil, fmt.Errorf("config: cache path is not a directory: %s", cachePath)
		}
	}
	if err := os.MkdirAll(cachePath, 0o755); err != nil {
		rollbackConfig()
		return nil, fmt.Errorf("config: create cache directory: %w", err)
	}
	if cacheErr == nil {
		created = append(created, "Already exists: "+cachePath)
	} else {
		created = append(created, "Created: "+cachePath)
	}
	return created, nil
}

type initPaths struct {
	dataDir  string
	cacheDir string
}

func existingInitPaths(path string) (initPaths, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return initPaths{}, fmt.Errorf("config: read %s: %w", path, err)
	}
	var document yaml.Node
	if err := yaml.Unmarshal(b, &document); err != nil {
		return initPaths{}, fmt.Errorf("config: parse %s: %w", path, err)
	}
	return initPaths{dataDir: yamlMappingValue(document, "data_dir"), cacheDir: yamlNestedMappingValue(document, "cache", "dir")}, nil
}

func configTemplate(dataDir string) (string, error) {
	if dataDir == "." {
		return template, nil
	}
	return strings.Replace(template, "data_dir: .", "data_dir: "+dataDir, 1), nil
}

// Load reads the config. A missing file is not an error: every value it holds
// also has a command-line flag.
func Load(path string) (Config, error) {
	b, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return Config{DefaultFilter: DefaultFilter, Table: TableConfig{IconGap: DefaultIconGap, IconGaps: DefaultIconGaps()}, TUISteps: DefaultTUISteps(), TUIKeymap: DefaultTUIKeymap(), Icons: DefaultIconConfig()}, nil
	}
	if err != nil {
		return Config{}, fmt.Errorf("config: %w", err)
	}
	var c Config
	decoder := yaml.NewDecoder(strings.NewReader(string(b)))
	decoder.KnownFields(true)
	if err := decoder.Decode(&c); err != nil && err != io.EOF {
		return Config{}, fmt.Errorf("config: %s: %w", path, err)
	}
	var document yaml.Node
	if err := yaml.Unmarshal(b, &document); err != nil {
		return Config{}, fmt.Errorf("config: %s: %w", path, err)
	}
	c.TUIFilterSet = yamlMappingHasKey(document, "tui_filter")
	c.DefaultFilterSet = yamlMappingHasKey(document, "default_filter")
	c.Cache.TTLSet = yamlNestedMappingHasKey(document, "cache", "ttl")
	c.Cache.RequestTimeoutSet = yamlNestedMappingHasKey(document, "cache", "request_timeout")
	if !yamlMappingHasKey(document, "default_filter") {
		c.DefaultFilter = DefaultFilter
	} else if c.DefaultFilter == LegacyDefaultFilter || c.DefaultFilter == legacyTemplateFilter {
		c.DefaultFilter = DefaultFilter
	}
	for name, value := range map[string]int{"quality_points": c.TUISteps.QualityPoints, "context_tokens": c.TUISteps.ContextTokens, "input_cents": c.TUISteps.InputCents, "output_cents": c.TUISteps.OutputCents, "quality": c.TUISteps.Quality, "context": c.TUISteps.Context, "input": c.TUISteps.Input, "output": c.TUISteps.Output} {
		if value < 0 {
			return Config{}, fmt.Errorf("config: %s: tui_steps.%s must be non-negative", path, name)
		}
	}
	if !yamlNestedMappingHasKey(document, "tui_steps", "quality_points") && !yamlNestedMappingHasKey(document, "tui_steps", "context_tokens") && !yamlNestedMappingHasKey(document, "tui_steps", "input_cents") && !yamlNestedMappingHasKey(document, "tui_steps", "output_cents") && (yamlNestedMappingHasKey(document, "tui_steps", "quality") || yamlNestedMappingHasKey(document, "tui_steps", "context") || yamlNestedMappingHasKey(document, "tui_steps", "input") || yamlNestedMappingHasKey(document, "tui_steps", "output")) {
		c.TUISteps.Legacy = true
	}
	legacySteps := yamlNestedMappingHasKey(document, "tui_steps", "quality") || yamlNestedMappingHasKey(document, "tui_steps", "context") || yamlNestedMappingHasKey(document, "tui_steps", "input") || yamlNestedMappingHasKey(document, "tui_steps", "output")
	newSteps := yamlNestedMappingHasKey(document, "tui_steps", "quality_points") || yamlNestedMappingHasKey(document, "tui_steps", "context_tokens") || yamlNestedMappingHasKey(document, "tui_steps", "input_cents") || yamlNestedMappingHasKey(document, "tui_steps", "output_cents")
	if legacySteps && newSteps {
		return Config{}, fmt.Errorf("config: tui_steps mixes legacy keys (quality/context/input/output) with new keys (quality_points/context_tokens/input_cents/output_cents); choose one schema")
	}
	c.TUISteps = c.TUISteps.WithDefaults()
	c.Icons = c.Icons.WithDefaults()
	c.Table.IconGaps = c.Table.IconGaps.WithDefaults()
	if !yamlNestedMappingHasKey(document, "table", "icon_gap") {
		c.Table.IconGap = DefaultIconGap
	}
	if err := validateTUIKeymap(path, c.TUIKeymap); err != nil {
		return Config{}, err
	}
	c.TUIKeymap = c.TUIKeymap.WithDefaults()
	if err := validateTUIKeymap(path, c.TUIKeymap); err != nil {
		return Config{}, err
	}
	if c.Table.Limit < 0 || c.TUI.Limit < 0 {
		return Config{}, fmt.Errorf("config: table.limit and tui.limit must be non-negative")
	}
	if c.TUI.Layout == "" {
		c.TUI.Layout = DefaultTUILayout
	}
	if c.TUI.TopN == 0 {
		c.TUI.TopN = DefaultTUITopN
	}
	if c.TUI.Layout != "" && c.TUI.Layout != "all" && c.TUI.Layout != "top-paid-free" {
		return Config{}, fmt.Errorf("config: %s: tui.layout must be all or top-paid-free", path)
	}
	if c.TUI.TopN < 0 {
		return Config{}, fmt.Errorf("config: %s: tui.top_n must be non-negative", path)
	}
	if _, err := c.Cache.EffectiveTTL(); err != nil {
		return Config{}, fmt.Errorf("config: %w", err)
	}
	if _, err := c.Cache.EffectiveRequestTimeout(); err != nil {
		return Config{}, fmt.Errorf("config: %w", err)
	}
	if _, err := c.TUI.EffectiveRefreshInterval(); err != nil {
		return Config{}, fmt.Errorf("config: %w", err)
	}
	for name, value := range map[string]string{"default_filter": c.DefaultFilter, "tui_filter": c.TUIFilter} {
		if err := filter.ValidateTiers(value); err != nil {
			return Config{}, fmt.Errorf("config: %s: invalid %s: %w", path, name, err)
		}
		if err := filter.ValidateAvailability(value); err != nil {
			return Config{}, fmt.Errorf("config: %s: invalid %s: %w", path, name, err)
		}
		if err := filter.ValidateTaskFit(value); err != nil {
			return Config{}, fmt.Errorf("config: %s: invalid %s: %w", path, name, err)
		}
	}
	if _, err := ranking.Compile(c.Ranking.MixedUtility); err != nil {
		return Config{}, fmt.Errorf("config: %s: %w", path, err)
	}
	if _, _, err := c.Pricing.EffectiveMixWeights(); err != nil {
		return Config{}, fmt.Errorf("config: %s: %w", path, err)
	}
	switch strings.ToLower(strings.TrimSpace(c.TUILanguage)) {
	case "", "en", "ru":
	default:
		return Config{}, fmt.Errorf("config: %s: tui_language must be \"en\" or \"ru\"", path)
	}
	if err := c.Feedback.Validate(); err != nil {
		return Config{}, fmt.Errorf("config: %s: %w", path, err)
	}
	return c, nil
}

func validateTUIKeymap(path string, mappings TUIKeymap) error {
	for context, actions := range mappings {
		allowed, ok := tuiKeymapActions[context]
		if !ok {
			return fmt.Errorf("config: %s: tui_keymap.%s is an unknown context", path, context)
		}
		seen := map[string]string{}
		for action, bindings := range actions {
			if !allowed[action] {
				return fmt.Errorf("config: %s: tui_keymap.%s.%s is an unknown action", path, context, action)
			}
			for _, binding := range bindings {
				binding = keymap.CanonicalBinding(binding)
				if binding == "" {
					return fmt.Errorf("config: %s: tui_keymap.%s.%s contains an empty binding", path, context, action)
				}
				if previous, exists := seen[binding]; exists {
					return fmt.Errorf("config: %s: tui_keymap.%s has conflicting binding %q for actions %s and %s", path, context, binding, previous, action)
				}
				seen[binding] = action
			}
		}
	}
	return nil
}

func yamlMappingHasKey(document yaml.Node, key string) bool {
	if len(document.Content) == 0 || document.Content[0].Kind != yaml.MappingNode {
		return false
	}
	root := document.Content[0]
	for i := 0; i+1 < len(root.Content); i += 2 {
		if root.Content[i].Value == key {
			return true
		}
	}
	return false
}

func yamlNestedMappingHasKey(document yaml.Node, parent, key string) bool {
	if len(document.Content) == 0 || document.Content[0].Kind != yaml.MappingNode {
		return false
	}
	root := document.Content[0]
	for i := 0; i+1 < len(root.Content); i += 2 {
		if root.Content[i].Value != parent || root.Content[i+1].Kind != yaml.MappingNode {
			continue
		}
		for j := 0; j+1 < len(root.Content[i+1].Content); j += 2 {
			if root.Content[i+1].Content[j].Value == key {
				return true
			}
		}
	}
	return false
}

func yamlMappingValue(document yaml.Node, key string) string {
	if len(document.Content) == 0 || document.Content[0].Kind != yaml.MappingNode {
		return ""
	}
	root := document.Content[0]
	for i := 0; i+1 < len(root.Content); i += 2 {
		if root.Content[i].Value == key {
			return root.Content[i+1].Value
		}
	}
	return ""
}

func yamlNestedMappingValue(document yaml.Node, parent, key string) string {
	if len(document.Content) == 0 || document.Content[0].Kind != yaml.MappingNode {
		return ""
	}
	root := document.Content[0]
	for i := 0; i+1 < len(root.Content); i += 2 {
		if root.Content[i].Value != parent || root.Content[i+1].Kind != yaml.MappingNode {
			continue
		}
		for j := 0; j+1 < len(root.Content[i+1].Content); j += 2 {
			if root.Content[i+1].Content[j].Value == key {
				return root.Content[i+1].Content[j+1].Value
			}
		}
	}
	return ""
}

func (c Config) MixedUtilityPriceWeight() float64 {
	if c.Ranking.MixedUtility.PriceWeight == nil {
		return DefaultMixedUtilityPriceWeight
	}
	return *c.Ranking.MixedUtility.PriceWeight
}

func (c Config) CompiledMixedUtility() (ranking.Compiled, error) {
	return ranking.Compile(c.Ranking.MixedUtility)
}

// SaveTUIFilter updates only the persisted TUI filter in the user config.
func SaveTUIFilter(path, filter string) error {
	body, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		body = []byte("{}\n")
	} else if err != nil {
		return fmt.Errorf("config: read %s: %w", path, err)
	}
	var document yaml.Node
	if err := yaml.Unmarshal(body, &document); err != nil {
		return fmt.Errorf("config: parse %s: %w", path, err)
	}
	if len(document.Content) == 0 {
		document.Content = []*yaml.Node{{Kind: yaml.MappingNode}}
	}
	root := document.Content[0]
	if root.Kind != yaml.MappingNode {
		return fmt.Errorf("config: %s: root must be a mapping", path)
	}
	for i := 0; i+1 < len(root.Content); i += 2 {
		if root.Content[i].Value == "tui_filter" {
			if filter == "" {
				root.Content = append(root.Content[:i], root.Content[i+2:]...)
				return writeYAML(path, &document)
			}
			root.Content[i+1].Kind = yaml.ScalarNode
			root.Content[i+1].Tag = "!!str"
			root.Content[i+1].Value = filter
			return writeYAML(path, &document)
		}
	}
	if filter == "" {
		return writeYAML(path, &document)
	}
	root.Content = append(root.Content, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: "tui_filter"}, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: filter})
	return writeYAML(path, &document)
}

// SaveTUILanguage updates only the persisted TUI language in the user
// config, the same read/write-back shape SaveTUIFilter uses: only the
// tui_language key is touched, and every other key (including unrelated
// comments) survives untouched.
func SaveTUILanguage(path, lang string) error {
	body, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		body = []byte("{}\n")
	} else if err != nil {
		return fmt.Errorf("config: read %s: %w", path, err)
	}
	var document yaml.Node
	if err := yaml.Unmarshal(body, &document); err != nil {
		return fmt.Errorf("config: parse %s: %w", path, err)
	}
	if len(document.Content) == 0 {
		document.Content = []*yaml.Node{{Kind: yaml.MappingNode}}
	}
	root := document.Content[0]
	if root.Kind != yaml.MappingNode {
		return fmt.Errorf("config: %s: root must be a mapping", path)
	}
	for i := 0; i+1 < len(root.Content); i += 2 {
		if root.Content[i].Value == "tui_language" {
			if lang == "" {
				root.Content = append(root.Content[:i], root.Content[i+2:]...)
				return writeYAML(path, &document)
			}
			root.Content[i+1].Kind = yaml.ScalarNode
			root.Content[i+1].Tag = "!!str"
			root.Content[i+1].Value = lang
			return writeYAML(path, &document)
		}
	}
	if lang == "" {
		return writeYAML(path, &document)
	}
	root.Content = append(root.Content, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: "tui_language"}, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: lang})
	return writeYAML(path, &document)
}

// SaveTUILayout persists the interactive layout settings without rewriting
// unrelated user configuration.
func SaveTUILayout(path, layout string, topN int) error {
	body, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		body = []byte("{}\n")
	} else if err != nil {
		return fmt.Errorf("config: read %s: %w", path, err)
	}
	var document yaml.Node
	if err := yaml.Unmarshal(body, &document); err != nil {
		return fmt.Errorf("config: parse %s: %w", path, err)
	}
	if len(document.Content) == 0 {
		document.Content = []*yaml.Node{{Kind: yaml.MappingNode}}
	}
	root := document.Content[0]
	if root.Kind != yaml.MappingNode {
		return fmt.Errorf("config: %s: root must be a mapping", path)
	}
	var tui *yaml.Node
	for i := 0; i+1 < len(root.Content); i += 2 {
		if root.Content[i].Value == "tui" {
			tui = root.Content[i+1]
			break
		}
	}
	if tui == nil {
		tui = &yaml.Node{Kind: yaml.MappingNode}
		root.Content = append(root.Content, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: "tui"}, tui)
	}
	for key, value := range map[string]string{"layout": layout, "top_n": strconv.Itoa(topN)} {
		found := false
		for i := 0; i+1 < len(tui.Content); i += 2 {
			if tui.Content[i].Value == key {
				tui.Content[i+1].Kind, tui.Content[i+1].Tag, tui.Content[i+1].Value = yaml.ScalarNode, "!!str", value
				if key == "top_n" {
					tui.Content[i+1].Tag = "!!int"
				}
				found = true
				break
			}
		}
		if !found {
			valueNode := &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: value}
			if key == "top_n" {
				valueNode.Tag = "!!int"
			}
			tui.Content = append(tui.Content, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: key}, valueNode)
		}
	}
	return writeYAML(path, &document)
}

func writeYAML(path string, document *yaml.Node) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("config: create parent directory: %w", err)
	}
	var out strings.Builder
	if err := yaml.NewEncoder(&out).Encode(document); err != nil {
		return fmt.Errorf("config: encode %s: %w", path, err)
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".config.yaml.*")
	if err != nil {
		return fmt.Errorf("config: create temporary file: %w", err)
	}
	tmpPath := tmp.Name()
	defer os.Remove(tmpPath)
	if err := tmp.Chmod(0o644); err != nil {
		tmp.Close()
		return fmt.Errorf("config: chmod temporary file: %w", err)
	}
	if _, err := tmp.WriteString(out.String()); err != nil {
		tmp.Close()
		return fmt.Errorf("config: write temporary file: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("config: close temporary file: %w", err)
	}
	if err := os.Rename(tmpPath, path); err != nil {
		return fmt.Errorf("config: replace %s: %w", path, err)
	}
	return nil
}

// DefaultPath is where the config lives unless --config says otherwise.
func DefaultPath() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return filepath.Join(".config", "openrouter", "config.yaml")
	}
	return filepath.Join(home, ".config", "openrouter", "config.yaml")
}
