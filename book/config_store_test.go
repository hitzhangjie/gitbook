package book

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoadAndSaveRawConfigPreservesUnknownFields(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "book.json")
	original := `{
  "title": "Book",
  "custom": {"keep": true},
  "pluginsConfig": {"d2": {"pad": 16}}
}
`
	if err := os.WriteFile(path, []byte(original), 0644); err != nil {
		t.Fatal(err)
	}

	doc, err := LoadRawConfig(path)
	if err != nil {
		t.Fatalf("LoadRawConfig failed: %v", err)
	}
	if _, ok := doc["custom"].(map[string]interface{}); !ok {
		t.Fatalf("unknown field was not preserved: %#v", doc)
	}
	d2 := doc["pluginsConfig"].(map[string]interface{})["d2"].(map[string]interface{})
	if n, ok := d2["pad"].(json.Number); !ok || n.String() != "16" {
		t.Fatalf("expected pad to be json.Number(16), got %#v", d2["pad"])
	}

	doc["title"] = "Changed"
	if err := SaveRawConfig(path, doc); err != nil {
		t.Fatalf("SaveRawConfig failed: %v", err)
	}
	reloaded, err := LoadRawConfig(path)
	if err != nil {
		t.Fatal(err)
	}
	if reloaded["title"] != "Changed" {
		t.Fatalf("title not updated: %#v", reloaded["title"])
	}
	if _, ok := reloaded["custom"].(map[string]interface{}); !ok {
		t.Fatalf("unknown field lost after save: %#v", reloaded)
	}
}

func TestConfigPathOperations(t *testing.T) {
	doc := map[string]interface{}{
		"title": "Book",
		"plugins": []interface{}{
			"plantuml",
			"d2",
		},
		"pluginsConfig": map[string]interface{}{
			"d2": map[string]interface{}{
				"enabled": true,
			},
		},
	}

	if err := SetPath(doc, "pluginsConfig.d2.theme", "Grape Soda"); err != nil {
		t.Fatalf("SetPath nested failed: %v", err)
	}
	if v, ok, err := GetPath(doc, "pluginsConfig.d2.theme"); err != nil || !ok || v != "Grape Soda" {
		t.Fatalf("GetPath nested = %#v, %v, %v", v, ok, err)
	}

	if err := SetPath(doc, "structure.readme", "README.md"); err != nil {
		t.Fatalf("SetPath create intermediate failed: %v", err)
	}
	if v, ok, _ := GetPath(doc, "structure.readme"); !ok || v != "README.md" {
		t.Fatalf("created intermediate value = %#v, %v", v, ok)
	}

	if v, ok, err := GetPath(doc, "plugins.1"); err != nil || !ok || v != "d2" {
		t.Fatalf("GetPath array = %#v, %v, %v", v, ok, err)
	}
	if err := SetPath(doc, "plugins.1", "d2x"); err != nil {
		t.Fatalf("SetPath array failed: %v", err)
	}
	if v, _, _ := GetPath(doc, "plugins.1"); v != "d2x" {
		t.Fatalf("array element not updated: %#v", v)
	}

	if removed, err := UnsetPath(doc, "pluginsConfig.d2.enabled"); err != nil || !removed {
		t.Fatalf("UnsetPath map = %v, %v", removed, err)
	}
	if _, ok, _ := GetPath(doc, "pluginsConfig.d2.enabled"); ok {
		t.Fatal("expected enabled to be removed")
	}
	if removed, err := UnsetPath(doc, "plugins.0"); err != nil || !removed {
		t.Fatalf("UnsetPath array = %v, %v", removed, err)
	}
	if v, _, _ := GetPath(doc, "plugins.0"); v != "d2x" {
		t.Fatalf("array element not removed: %#v", v)
	}
	if removed, err := UnsetPath(doc, "missing.path"); err != nil || removed {
		t.Fatalf("UnsetPath missing = %v, %v", removed, err)
	}

	if _, _, err := GetPath(doc, ""); err == nil || !strings.Contains(err.Error(), "must not be empty") {
		t.Fatalf("expected empty path error, got %v", err)
	}
	if err := SetPath(doc, "plugins.5", "x"); err == nil {
		t.Fatal("expected out-of-range array index error")
	}

	if err := SetPath(doc, "links.0", "value"); err != nil {
		t.Fatalf("SetPath creating array failed: %v", err)
	}
	if v, ok, _ := GetPath(doc, "links.0"); !ok || v != "value" {
		t.Fatalf("created array value = %#v, %v", v, ok)
	}
}
