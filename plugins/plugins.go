// Package plugins describes the built-in plugins supported by this gitbook
// implementation and their configuration options in book.json.
package plugins

import (
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/d2lang/d2/d2themes/d2themescatalog"
)

// Kind is the value type of a plugin option.
type Kind int

const (
	KindBool Kind = iota
	KindString
	KindInt
	KindDuration
	KindEnum
)

// Option describes one key under pluginsConfig.<plugin>.
type Option struct {
	Name        string
	Kind        Kind
	Default     interface{}
	Choices     []string
	Min         int
	Max         int
	Step        int
	Description string
	validate    func(string) error
}

// Plugin describes a built-in plugin.
type Plugin struct {
	Name        string
	Description string
	Options     []Option
}

var registry = []Plugin{
	{
		Name:        "plantuml",
		Description: "渲染 PlantUML 图表为 SVG",
		Options: []Option{
			{
				Name:        "enabled",
				Kind:        KindBool,
				Default:     false,
				Description: "启用 PlantUML 渲染",
			},
			{
				Name:        "renderer",
				Kind:        KindEnum,
				Default:     "auto",
				Choices:     []string{"auto", "local", "server"},
				Description: "渲染后端：auto（自动）、local（本地 jar）、server（HTTP 服务）",
			},
			{
				Name:        "server",
				Kind:        KindString,
				Default:     "https://www.plantuml.com/plantuml",
				Description: "PlantUML HTTP 服务地址（server 后端使用）",
			},
			{
				Name:        "jar",
				Kind:        KindString,
				Default:     "",
				Description: "本地 plantuml.jar 路径（local 后端使用）",
			},
			{
				Name:        "timeout",
				Kind:        KindDuration,
				Default:     "15s",
				Min:         1,
				Max:         60,
				Step:        5,
				Description: "单张图渲染超时时间（秒）",
			},
		},
	},
	{
		Name:        "d2",
		Description: "渲染 D2 图表为 SVG",
		Options: []Option{
			{
				Name:        "enabled",
				Kind:        KindBool,
				Default:     false,
				Description: "启用 D2 渲染",
			},
			{
				Name:        "layout",
				Kind:        KindEnum,
				Default:     "dagre",
				Choices:     []string{"dagre", "elk", "tala"},
				Description: "布局引擎",
			},
			{
				Name:        "theme",
				Kind:        KindString,
				Default:     "default",
				Choices:     d2ThemeChoices(),
				Description: "D2 主题（可选 default 或主题名称/ID）",
				validate:    validateD2Theme,
			},
			{
				Name:        "pad",
				Kind:        KindInt,
				Default:     16,
				Min:         0,
				Max:         100,
				Step:        4,
				Description: "图表四周留白（像素，0–100）",
			},
			{
				Name:        "timeout",
				Kind:        KindDuration,
				Default:     "15s",
				Min:         1,
				Max:         60,
				Step:        5,
				Description: "单张图渲染超时时间（秒）",
			},
		},
	},
}

func d2ThemeChoices() []string {
	choices := []string{"default"}
	for _, t := range d2themescatalog.LightCatalog {
		choices = append(choices, t.Name)
	}
	for _, t := range d2themescatalog.DarkCatalog {
		choices = append(choices, t.Name)
	}
	return choices
}

// All returns the built-in plugin registry.
func All() []Plugin {
	return registry
}

// Names returns the names of all built-in plugins.
func Names() []string {
	names := make([]string, 0, len(registry))
	for _, p := range registry {
		names = append(names, p.Name)
	}
	return names
}

// Find looks up a built-in plugin by name (case-insensitive).
func Find(name string) (Plugin, bool) {
	name = strings.TrimSpace(name)
	for _, p := range registry {
		if strings.EqualFold(p.Name, name) {
			return p, true
		}
	}
	return Plugin{}, false
}

// Option looks up an option by name (case-insensitive).
func (p Plugin) Option(name string) (Option, bool) {
	name = strings.TrimSpace(name)
	for _, opt := range p.Options {
		if strings.EqualFold(opt.Name, name) {
			return opt, true
		}
	}
	return Option{}, false
}

// Defaults returns the default values of all options, including enabled.
func (p Plugin) Defaults() map[string]interface{} {
	defaults := make(map[string]interface{}, len(p.Options))
	for _, opt := range p.Options {
		defaults[opt.Name] = opt.Default
	}
	return defaults
}

// Parse converts a command-line value into the JSON value stored in book.json.
func (o Option) Parse(raw string) (interface{}, error) {
	raw = strings.TrimSpace(raw)
	var value interface{}

	switch o.Kind {
	case KindBool:
		v, err := parseBool(raw)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", o.Name, err)
		}
		value = v
	case KindString:
		value = raw
	case KindInt:
		n, err := strconv.Atoi(raw)
		if err != nil {
			return nil, fmt.Errorf("%s: expected an integer, got %q", o.Name, raw)
		}
		value = n
	case KindDuration:
		d, err := time.ParseDuration(raw)
		if err != nil {
			return nil, fmt.Errorf("%s: expected a duration such as 15s, got %q", o.Name, raw)
		}
		value = d.String()
	case KindEnum:
		value = strings.ToLower(raw)
	}

	if err := o.Validate(value); err != nil {
		return nil, fmt.Errorf("%s: %w", o.Name, err)
	}
	return value, nil
}

// Validate checks whether value is acceptable for this option.
func (o Option) Validate(value interface{}) error {
	switch o.Kind {
	case KindBool:
		if _, ok := value.(bool); !ok {
			return fmt.Errorf("expected true or false")
		}
	case KindString:
		s, ok := value.(string)
		if !ok {
			return fmt.Errorf("expected a string")
		}
		if o.validate != nil {
			return o.validate(strings.TrimSpace(s))
		}
	case KindInt:
		n, ok := intValue(value)
		if !ok {
			return fmt.Errorf("expected an integer")
		}
		if n < o.Min {
			return fmt.Errorf("must be >= %d", o.Min)
		}
	case KindDuration:
		if !validDuration(value) {
			return fmt.Errorf("expected a positive duration such as 15s")
		}
	case KindEnum:
		s, ok := value.(string)
		if !ok {
			return fmt.Errorf("expected one of: %s", strings.Join(o.Choices, ", "))
		}
		s = strings.ToLower(strings.TrimSpace(s))
		for _, choice := range o.Choices {
			if s == choice {
				return nil
			}
		}
		return fmt.Errorf("expected one of: %s", strings.Join(o.Choices, ", "))
	}
	return nil
}

func parseBool(raw string) (bool, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "true", "1", "yes", "on", "y":
		return true, nil
	case "false", "0", "no", "off", "n":
		return false, nil
	default:
		return false, fmt.Errorf("expected true or false, got %q", raw)
	}
}

func intValue(value interface{}) (int, bool) {
	switch v := value.(type) {
	case int:
		return v, true
	case int64:
		return int(v), true
	case float64:
		if v == math.Trunc(v) && v >= math.MinInt32 && v <= math.MaxInt32 {
			return int(v), true
		}
	case json.Number:
		if n, err := v.Int64(); err == nil {
			return int(n), true
		}
	}
	return 0, false
}

func validDuration(value interface{}) bool {
	switch v := value.(type) {
	case string:
		d, err := time.ParseDuration(strings.TrimSpace(v))
		return err == nil && d > 0
	case json.Number:
		f, err := v.Float64()
		return err == nil && f > 0
	case float64:
		return v > 0
	case int:
		return v > 0
	case int64:
		return v > 0
	default:
		return false
	}
}

func validateD2Theme(value string) error {
	if value == "" {
		return fmt.Errorf("must not be empty")
	}
	if normalizeD2Name(value) == "default" {
		return nil
	}
	if _, err := d2themescatalog.Resolve(value); err != nil {
		return err
	}
	return nil
}

func normalizeD2Name(s string) string {
	var sb strings.Builder
	for _, r := range strings.ToLower(strings.TrimSpace(s)) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			sb.WriteRune(r)
		}
	}
	return sb.String()
}
