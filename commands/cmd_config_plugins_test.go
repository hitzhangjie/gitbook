package commands

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/hitzhangjie/gitbook/book"
)

func TestDoInitWithPlugins(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "book")
	if err := doInitWithPlugins(dir, []string{"plantuml", "d2,plantuml"}); err != nil {
		t.Fatalf("doInitWithPlugins failed: %v", err)
	}

	cfg, err := book.LoadConfig(filepath.Join(dir, "book.json"))
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(cfg.Plugins, []string{"plantuml", "d2"}) {
		t.Fatalf("unexpected plugins list: %#v", cfg.Plugins)
	}
	for _, name := range []string{"plantuml", "d2"} {
		m, ok := cfg.PluginsConfig[name].(map[string]interface{})
		if !ok || m["enabled"] != true {
			t.Fatalf("plugin %s not enabled in config: %#v", name, cfg.PluginsConfig[name])
		}
	}
}

func TestDoInitWithUnknownPluginCreatesNothing(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "book")
	if err := doInitWithPlugins(dir, []string{"nope"}); err == nil {
		t.Fatal("expected unknown plugin error")
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatalf("expected directory not to be created, stat err = %v", err)
	}
}

func TestPluginCommands(t *testing.T) {
	dir := t.TempDir()
	if err := doInit(dir); err != nil {
		t.Fatal(err)
	}
	configPath := filepath.Join(dir, "book.json")

	if err := runPluginsEnable(dir, "d2"); err != nil {
		t.Fatalf("enable failed: %v", err)
	}
	if err := runPluginsSet(dir, "d2", "layout", "ELK"); err != nil {
		t.Fatalf("set layout failed: %v", err)
	}
	if err := runPluginsSet(dir, "d2", "pad", "24"); err != nil {
		t.Fatalf("set pad failed: %v", err)
	}
	if err := runPluginsSet(dir, "d2", "timeout", "5s"); err != nil {
		t.Fatalf("set timeout failed: %v", err)
	}
	if err := runPluginsSet(dir, "d2", "theme", "Grape Soda"); err != nil {
		t.Fatalf("set theme failed: %v", err)
	}

	doc, err := book.LoadRawConfig(configPath)
	if err != nil {
		t.Fatal(err)
	}
	if listed, _ := pluginListed(doc, "d2"); !listed {
		t.Fatal("expected d2 in plugins list")
	}
	p, _ := requirePlugin("d2")
	if enabled, err := pluginEnabled(doc, p); err != nil || !enabled {
		t.Fatalf("expected d2 enabled, got %v, %v", enabled, err)
	}
	d2Config, err := pluginConfigMap(doc, "d2")
	if err != nil {
		t.Fatal(err)
	}
	if d2Config["layout"] != "elk" || d2Config["theme"] != "Grape Soda" || d2Config["timeout"] != "5s" {
		t.Fatalf("unexpected d2 config: %#v", d2Config)
	}
	if n, ok := d2Config["pad"].(json.Number); !ok || n.String() != "24" {
		t.Fatalf("unexpected pad: %#v", d2Config["pad"])
	}

	if err := runPluginsSet(dir, "d2", "layout", "bogus"); err == nil {
		t.Fatal("expected invalid layout error")
	}
	if err := runPluginsSet(dir, "d2", "missing", "x"); err == nil {
		t.Fatal("expected unknown option error")
	}
	if err := runPluginsEnable(dir, "missing"); err == nil {
		t.Fatal("expected unknown plugin error")
	}

	if err := runPluginsUnset(dir, "d2", "layout"); err != nil {
		t.Fatalf("unset failed: %v", err)
	}
	if err := runPluginsDisable(dir, "d2"); err != nil {
		t.Fatalf("disable failed: %v", err)
	}

	doc, err = book.LoadRawConfig(configPath)
	if err != nil {
		t.Fatal(err)
	}
	if listed, _ := pluginListed(doc, "d2"); listed {
		t.Fatal("expected d2 to be removed from plugins list")
	}
	if enabled, _ := pluginEnabled(doc, p); enabled {
		t.Fatal("expected d2 to be disabled")
	}
	d2Config, _ = pluginConfigMap(doc, "d2")
	if _, exists := d2Config["layout"]; exists {
		t.Fatalf("expected layout to be removed: %#v", d2Config)
	}
	if d2Config["enabled"] != false {
		t.Fatalf("expected enabled=false: %#v", d2Config)
	}

	if err := runPluginsSet(dir, "d2", "enabled", "true"); err != nil {
		t.Fatalf("set enabled failed: %v", err)
	}
	doc, _ = book.LoadRawConfig(configPath)
	if listed, _ := pluginListed(doc, "d2"); !listed {
		t.Fatal("expected enabling via set to update plugins list")
	}
}

func TestConfigCommandsPreserveUnknownFields(t *testing.T) {
	dir := t.TempDir()
	configPath := filepath.Join(dir, "book.json")
	original := `{"title":"Old","custom":{"keep":1},"plugins":["d2"]}`
	if err := os.WriteFile(configPath, []byte(original), 0644); err != nil {
		t.Fatal(err)
	}

	if err := runConfigSet(dir, "title", "New Title", false); err != nil {
		t.Fatalf("set title failed: %v", err)
	}
	if err := runConfigSet(dir, "pluginsConfig.d2.pad", "24", false); err != nil {
		t.Fatalf("set pad failed: %v", err)
	}
	if err := runConfigSet(dir, "structure.readme", "README.md", false); err != nil {
		t.Fatalf("set structure.readme failed: %v", err)
	}

	doc, err := book.LoadRawConfig(configPath)
	if err != nil {
		t.Fatal(err)
	}
	if doc["title"] != "New Title" {
		t.Fatalf("title = %#v", doc["title"])
	}
	if _, ok := doc["custom"].(map[string]interface{}); !ok {
		t.Fatalf("unknown field lost: %#v", doc)
	}
	pad, ok, _ := book.GetPath(doc, "pluginsConfig.d2.pad")
	if !ok {
		t.Fatal("pad not set")
	}
	if n, ok := pad.(json.Number); !ok || n.String() != "24" {
		t.Fatalf("pad = %#v", pad)
	}

	if err := runConfigSet(dir, "pluginsConfig.d2.layout", "bogus", false); err == nil {
		t.Fatal("expected plugin option validation error")
	}
	if err := runConfigSet(dir, "title", "123", false); err == nil {
		t.Fatal("expected string type validation error for numeric title")
	}
	if err := runConfigSet(dir, "title", "123", true); err != nil {
		t.Fatalf("set title with --string failed: %v", err)
	}
	doc, _ = book.LoadRawConfig(configPath)
	if doc["title"] != "123" {
		t.Fatalf("title = %#v", doc["title"])
	}

	if err := runConfigUnset(dir, "custom.keep"); err != nil {
		t.Fatalf("unset failed: %v", err)
	}
	doc, _ = book.LoadRawConfig(configPath)
	if _, ok, _ := book.GetPath(doc, "custom.keep"); ok {
		t.Fatal("expected custom.keep to be removed")
	}
}

func TestParseCLIConfigValue(t *testing.T) {
	tests := []struct {
		raw  string
		want interface{}
	}{
		{"true", true},
		{"text", "text"},
		{`"quoted"`, "quoted"},
		{"true trailing", "true trailing"},
		{"[1,2]", []interface{}{json.Number("1"), json.Number("2")}},
	}
	for _, tt := range tests {
		got, err := parseCLIConfigValue(tt.raw, false)
		if err != nil {
			t.Fatalf("parseCLIConfigValue(%q) error: %v", tt.raw, err)
		}
		if !reflect.DeepEqual(got, tt.want) {
			t.Errorf("parseCLIConfigValue(%q) = %#v, want %#v", tt.raw, got, tt.want)
		}
	}

	got, _ := parseCLIConfigValue("42", true)
	if got != "42" {
		t.Fatalf("force string = %#v, want %q", got, "42")
	}
}
