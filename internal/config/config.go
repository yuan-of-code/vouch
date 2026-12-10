package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"gopkg.in/yaml.v3"
)

// Config mirrors .vouch.yaml at the repository root.
type Config struct {
	Ignore      []string   `yaml:"ignore"`
	Critical    []string   `yaml:"critical"`
	Thresholds  Thresholds `yaml:"thresholds"`
	MaxFiles    int        `yaml:"max_files"`
	MaxFileSize int64      `yaml:"max_file_size"`
	LogLimit    int        `yaml:"log_limit"`

	ignore   []*regexp.Regexp
	critical []*regexp.Regexp
}

// Thresholds are optional limits for `vouch gate`. Pointers distinguish
// "not configured" from a configured zero.
type Thresholds struct {
	Total    *float64 `yaml:"total"`
	Critical *float64 `yaml:"critical"`
	Reviewed *float64 `yaml:"reviewed"`
}

// Load reads .vouch.yaml or .vouch.yml from root. A missing file yields an
// empty config, not an error.
func Load(root string) (*Config, error) {
	for _, name := range []string{".vouch.yaml", ".vouch.yml"} {
		p := filepath.Join(root, name)
		data, err := os.ReadFile(p)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, err
		}
		var c Config
		if err := yaml.Unmarshal(data, &c); err != nil {
			return nil, fmt.Errorf("%s: %w", p, err)
		}
		if err := c.compile(); err != nil {
			return nil, fmt.Errorf("%s: %w", p, err)
		}
		return &c, nil
	}
	c := &Config{}
	_ = c.compile()
	return c, nil
}

func (c *Config) compile() error {
	c.ignore = nil
	c.critical = nil
	for _, p := range c.Ignore {
		re, err := compilePattern(p)
		if err != nil {
			return err
		}
		if re != nil {
			c.ignore = append(c.ignore, re)
		}
	}
	for _, p := range c.Critical {
		re, err := compilePattern(p)
		if err != nil {
			return err
		}
		if re != nil {
			c.critical = append(c.critical, re)
		}
	}
	return nil
}

// Ignored reports whether a repository-relative path is excluded.
func (c *Config) Ignored(path string) bool {
	if c == nil {
		return false
	}
	p := normalize(path)
	for _, re := range c.ignore {
		if re.MatchString(p) {
			return true
		}
	}
	return false
}

// IsCritical reports whether a repository-relative path is on a critical path.
func (c *Config) IsCritical(path string) bool {
	if c == nil {
		return false
	}
	p := normalize(path)
	for _, re := range c.critical {
		if re.MatchString(p) {
			return true
		}
	}
	return false
}

func normalize(p string) string {
	p = strings.ReplaceAll(p, "\\", "/")
	return strings.TrimPrefix(p, "./")
}

func compilePattern(pattern string) (*regexp.Regexp, error) {
	p := strings.TrimSuffix(normalize(strings.TrimSpace(pattern)), "/")
	if p == "" {
		return nil, nil
	}

	// "dir/**" means the directory itself and everything below it.
	p = strings.TrimSuffix(p, "/**")

	// A plain path means the path itself or anything below it.
	if !strings.ContainsAny(p, "*?") {
		return regexp.Compile("^" + regexp.QuoteMeta(p) + "(?:/.*)?$")
	}

	var b strings.Builder
	b.WriteString("^")
	for i := 0; i < len(p); i++ {
		switch ch := p[i]; ch {
		case '*':
			if i+1 < len(p) && p[i+1] == '*' {
				i++
				if i+1 < len(p) && p[i+1] == '/' {
					i++
					b.WriteString("(?:.*/)?")
				} else {
					b.WriteString(".*")
				}
			} else {
				b.WriteString("[^/]*")
			}
		case '?':
			b.WriteString("[^/]")
		case '.', '+', '(', ')', '|', '^', '$', '{', '}', '[', ']', '\\':
			b.WriteByte('\\')
			b.WriteByte(ch)
		default:
			b.WriteByte(ch)
		}
	}
	// Allow a trailing path for directory-like patterns.
	b.WriteString("(?:/.*)?$")
	return regexp.Compile(b.String())
}
