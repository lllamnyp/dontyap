package dontyap

import (
	"strings"
	"testing"
)

func TestParseConfig(t *testing.T) {
	tests := []struct {
		name    string
		json    string
		wantErr string
		check   func(t *testing.T, c Config)
	}{
		{
			name: "overlay keeps unset defaults",
			json: `{"ratio": {"max": 0.3}}`,
			check: func(t *testing.T, c Config) {
				if got := c.maxBlockLines(ClassDefault); got != 10 {
					t.Errorf("maxBlockLines = %d, want default 10", got)
				}
				if got := c.ratioMax(); got != 0.3 {
					t.Errorf("ratioMax = %v, want 0.3", got)
				}
			},
		},
		{
			name: "class budget override",
			json: `{"classes": {"default": {"maxBlockLines": 3}}}`,
			check: func(t *testing.T, c Config) {
				if got := c.maxBlockLines(ClassDefault); got != 3 {
					t.Errorf("maxBlockLines = %d, want 3", got)
				}
				if got := c.ratioMax(); got != 0.5 {
					t.Errorf("ratioMax = %v, want default 0.5", got)
				}
			},
		},
		{
			name: "explicit zero disables",
			json: `{"classes": {"default": {"maxBlockLines": 0}}, "ratio": {"max": 0}}`,
			check: func(t *testing.T, c Config) {
				if got := c.maxBlockLines(ClassDefault); got != 0 {
					t.Errorf("maxBlockLines = %d, want 0", got)
				}
				if got := c.ratioMax(); got != 0 {
					t.Errorf("ratioMax = %v, want 0", got)
				}
			},
		},
		{
			name:    "unknown key",
			json:    `{"maxYap": 1}`,
			wantErr: "unknown field",
		},
		{
			name: "header and docfile classes accepted",
			json: `{"classes": {"header": {"excludeFromRatio": false}, "docfile": {"maxBlockLines": 20}}}`,
			check: func(t *testing.T, c Config) {
				if c.excludeFromRatio(ClassHeader) {
					t.Error("header still excluded from ratio")
				}
				if got := c.maxBlockLines(ClassDocfile); got != 20 {
					t.Errorf("maxBlockLines(docfile) = %d, want 20", got)
				}
				if !c.excludeFromRatio(ClassDocfile) {
					t.Error("docfile lost its default ratio exclusion")
				}
			},
		},
		{
			name:    "unknown class",
			json:    `{"classes": {"yapfile": {"maxBlockLines": 0}}}`,
			wantErr: `unknown class "yapfile"`,
		},
		{
			name:    "negative budget",
			json:    `{"classes": {"default": {"maxBlockLines": -1}}}`,
			wantErr: "must be >= 0",
		},
		{
			name:    "negative ratio",
			json:    `{"ratio": {"max": -0.1}}`,
			wantErr: "must be >= 0",
		},
		{
			name:    "unsupported window",
			json:    `{"ratio": {"window": "func"}}`,
			wantErr: "not supported",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg, err := ParseConfig([]byte(tt.json))
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("err = %v, want containing %q", err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("err = %v", err)
			}
			tt.check(t, cfg)
		})
	}
}

func TestMissingClassFallsBackToDefault(t *testing.T) {
	cfg := DefaultConfig()
	if got := cfg.maxBlockLines(Class("future")); got != 10 {
		t.Errorf("maxBlockLines(future) = %d, want default 10", got)
	}
}
