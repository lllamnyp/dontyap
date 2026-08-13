package dontyap

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strings"
)

// ClassConfig holds per-class budgets. Pointer fields distinguish "not set"
// (inherit the default) from an explicit 0 (rule disabled).
type ClassConfig struct {
	MaxBlockLines    *int  `json:"maxBlockLines,omitempty"`
	ExcludeFromRatio *bool `json:"excludeFromRatio,omitempty"`
}

type RatioConfig struct {
	Max    *float64 `json:"max,omitempty"`
	Window string   `json:"window,omitempty"`
}

type Config struct {
	Classes map[Class]ClassConfig `json:"classes,omitempty"`
	Ratio   RatioConfig           `json:"ratio,omitzero"`
}

// DefaultConfig allows 10-line blocks and a 0.5 ratio over the whole file;
// license headers and doc-only files are unlimited and stay out of the ratio.
func DefaultConfig() Config {
	return Config{
		Classes: map[Class]ClassConfig{
			ClassDefault: {MaxBlockLines: new(10)},
			ClassHeader:  {MaxBlockLines: new(0), ExcludeFromRatio: new(true)},
			ClassDocfile: {MaxBlockLines: new(0), ExcludeFromRatio: new(true)},
		},
		Ratio: RatioConfig{Max: new(0.5), Window: "file"},
	}
}

// LoadConfig reads a JSON config file and overlays it on the defaults.
func LoadConfig(path string) (Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Config{}, err
	}
	cfg, err := ParseConfig(data)
	if err != nil {
		return Config{}, fmt.Errorf("%s: %w", path, err)
	}
	return cfg, nil
}

// ParseConfig parses a JSON config and overlays it on the defaults. Unknown
// keys and unknown classes are errors.
func ParseConfig(data []byte) (Config, error) {
	var over Config
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&over); err != nil {
		return Config{}, err
	}
	cfg := DefaultConfig()
	if err := cfg.merge(over); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

func (c *Config) merge(o Config) error {
	for class, cc := range o.Classes {
		if !knownClasses[class] {
			return fmt.Errorf("unknown class %q (known: %s)", class, knownClassNames())
		}
		base := c.Classes[class]
		if cc.MaxBlockLines != nil {
			if *cc.MaxBlockLines < 0 {
				return fmt.Errorf("class %q: maxBlockLines must be >= 0", class)
			}
			base.MaxBlockLines = cc.MaxBlockLines
		}
		if cc.ExcludeFromRatio != nil {
			base.ExcludeFromRatio = cc.ExcludeFromRatio
		}
		c.Classes[class] = base
	}
	if o.Ratio.Max != nil {
		if *o.Ratio.Max < 0 {
			return fmt.Errorf("ratio.max must be >= 0")
		}
		c.Ratio.Max = o.Ratio.Max
	}
	if o.Ratio.Window != "" {
		if o.Ratio.Window != "file" {
			return fmt.Errorf("ratio.window %q not supported (only %q)", o.Ratio.Window, "file")
		}
		c.Ratio.Window = o.Ratio.Window
	}
	return nil
}

func knownClassNames() string {
	names := make([]string, 0, len(knownClasses))
	for c := range knownClasses {
		names = append(names, string(c))
	}
	sort.Strings(names)
	return strings.Join(names, ", ")
}

// maxBlockLines resolves the effective budget for a class, falling back to
// the default class. 0 means the rule is disabled.
func (c Config) maxBlockLines(cl Class) int {
	if cc, ok := c.Classes[cl]; ok && cc.MaxBlockLines != nil {
		return *cc.MaxBlockLines
	}
	if cc, ok := c.Classes[ClassDefault]; ok && cc.MaxBlockLines != nil {
		return *cc.MaxBlockLines
	}
	return 0
}

// excludeFromRatio resolves whether a class's comment lines stay out of the
// ratio numerator, falling back to the default class.
func (c Config) excludeFromRatio(cl Class) bool {
	if cc, ok := c.Classes[cl]; ok && cc.ExcludeFromRatio != nil {
		return *cc.ExcludeFromRatio
	}
	if cc, ok := c.Classes[ClassDefault]; ok && cc.ExcludeFromRatio != nil {
		return *cc.ExcludeFromRatio
	}
	return false
}

func (c Config) ratioMax() float64 {
	if c.Ratio.Max != nil {
		return *c.Ratio.Max
	}
	return 0
}
