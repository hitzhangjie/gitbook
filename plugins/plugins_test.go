package plugins

import (
	"strings"
	"testing"
)

func TestFindAndOptionLookup(t *testing.T) {
	p, ok := Find("D2")
	if !ok {
		t.Fatal("expected d2 plugin to be found case-insensitively")
	}
	if p.Name != "d2" {
		t.Fatalf("unexpected plugin name %q", p.Name)
	}

	opt, ok := p.Option("Layout")
	if !ok {
		t.Fatal("expected layout option to be found case-insensitively")
	}
	if opt.Name != "layout" {
		t.Fatalf("unexpected option name %q", opt.Name)
	}

	if _, ok := Find("unknown"); ok {
		t.Fatal("unexpected match for unknown plugin")
	}
}

func TestOptionParseAndValidate(t *testing.T) {
	d2, _ := Find("d2")
	tests := []struct {
		option string
		raw    string
		want   interface{}
	}{
		{"enabled", "yes", true},
		{"enabled", "off", false},
		{"layout", "ELK", "elk"},
		{"pad", "32", 32},
		{"timeout", "20s", "20s"},
		{"theme", "grape-soda", "grape-soda"},
		{"theme", "Grape Soda", "Grape Soda"},
		{"theme", "8", "8"},
		{"theme", "default", "default"},
	}
	for _, tt := range tests {
		opt, ok := d2.Option(tt.option)
		if !ok {
			t.Fatalf("missing option %q", tt.option)
		}
		got, err := opt.Parse(tt.raw)
		if err != nil {
			t.Fatalf("%s.Parse(%q) returned error: %v", tt.option, tt.raw, err)
		}
		if got != tt.want {
			t.Fatalf("%s.Parse(%q) = %#v, want %#v", tt.option, tt.raw, got, tt.want)
		}
	}

	badCases := []struct {
		option string
		raw    string
	}{
		{"layout", "bogus"},
		{"pad", "-1"},
		{"pad", "1.5"},
		{"timeout", "0s"},
		{"timeout", "soon"},
		{"theme", "not-a-theme"},
		{"enabled", "maybe"},
	}
	for _, tt := range badCases {
		opt, _ := d2.Option(tt.option)
		if _, err := opt.Parse(tt.raw); err == nil {
			t.Errorf("%s.Parse(%q) succeeded, want error", tt.option, tt.raw)
		}
	}
}

func TestOptionValidateJSONValues(t *testing.T) {
	d2, _ := Find("d2")
	layout, _ := d2.Option("layout")
	if err := layout.Validate("dagre"); err != nil {
		t.Fatalf("expected dagre to be valid: %v", err)
	}
	if err := layout.Validate("nope"); err == nil || !strings.Contains(err.Error(), "one of") {
		t.Fatalf("expected enum error, got %v", err)
	}

	pad, _ := d2.Option("pad")
	if err := pad.Validate(float64(16)); err != nil {
		t.Fatalf("expected integer float to be valid: %v", err)
	}
	if err := pad.Validate(float64(1.5)); err == nil {
		t.Fatal("expected non-integer float to be rejected")
	}
}

func TestDefaults(t *testing.T) {
	p, _ := Find("d2")
	defaults := p.Defaults()
	if defaults["pad"] != 16 || defaults["timeout"] != "15s" {
		t.Fatalf("unexpected d2 defaults: %#v", defaults)
	}
}
