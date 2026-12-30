package commands

import (
	"encoding/json"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/hitzhangjie/gitbook/book"
)

var ansiPattern = regexp.MustCompile(`\x1b\[[0-9;]*[A-Za-z]`)

func stripANSI(s string) string {
	return ansiPattern.ReplaceAllString(s, "")
}

func TestPluginUIViewLinesFitTerminal(t *testing.T) {
	dir := t.TempDir()
	if err := doInit(dir); err != nil {
		t.Fatal(err)
	}
	configPath := filepath.Join(dir, "book.json")
	doc, err := book.LoadRawConfig(configPath)
	if err != nil {
		t.Fatal(err)
	}
	ui := newPluginUI(configPath, doc)

	for _, size := range [][2]int{{80, 24}, {70, 12}, {120, 40}} {
		lines := ui.viewLines(size[0], size[1])
		if len(lines) != size[1] {
			t.Fatalf("viewLines(%d,%d) returned %d lines", size[0], size[1], len(lines))
		}
		for i, line := range lines {
			plain := stripANSI(line)
			if w := displayWidth(plain); w > size[0] {
				t.Fatalf("size %v line %d width %d exceeds %d: %q", size, i, w, size[0], plain)
			}
		}
	}

	small := ui.viewLines(40, 8)
	if len(small) != 8 || !strings.Contains(strings.Join(small, "\n"), "太小") {
		t.Fatalf("expected small terminal message, got %#v", small)
	}
}

func TestPluginUIDropdownScrollsToSelection(t *testing.T) {
	dir := t.TempDir()
	if err := doInit(dir); err != nil {
		t.Fatal(err)
	}
	configPath := filepath.Join(dir, "book.json")
	doc, err := book.LoadRawConfig(configPath)
	if err != nil {
		t.Fatal(err)
	}
	ui := newPluginUI(configPath, doc)
	ui.pluginIdx = 1 // d2
	ui.focus = focusOptions
	ui.optionIdx = 2 // theme
	ui.handleKey(uiKey{kind: keyEnter})
	if ui.mode != modeSelect {
		t.Fatalf("expected select mode, got %v", ui.mode)
	}
	ui.selectIdx = findChoiceIndex(ui.selectKeys, "Grape Soda")
	if ui.selectIdx < 0 {
		t.Fatal("Grape Soda not found in theme choices")
	}

	lines := ui.viewLines(80, 16)
	joined := strings.Join(lines, "\n")
	if !strings.Contains(stripANSI(joined), "Grape Soda") {
		t.Fatalf("expected selected theme to be visible in dropdown:\n%s", stripANSI(joined))
	}
}

func TestPluginUIKeyboardFlow(t *testing.T) {
	dir := t.TempDir()
	if err := doInit(dir); err != nil {
		t.Fatal(err)
	}
	configPath := filepath.Join(dir, "book.json")
	reload := func() map[string]interface{} {
		doc, err := book.LoadRawConfig(configPath)
		if err != nil {
			t.Fatal(err)
		}
		return doc
	}
	ui := newPluginUI(configPath, reload())

	// Select d2 in the plugin list and enable it with Space.
	ui.handleKey(uiKey{kind: keyDown})
	if ui.currentPlugin().Name != "d2" {
		t.Fatalf("expected d2 selected, got %s", ui.currentPlugin().Name)
	}
	ui.handleKey(uiKey{kind: keyRune, r: ' '})
	p, _ := requirePlugin("d2")
	if enabled, err := pluginEnabled(reload(), p); err != nil || !enabled {
		t.Fatalf("expected d2 enabled after Space, got %v, %v", enabled, err)
	}

	// Enter options, move to layout, cycle with right arrow.
	ui.handleKey(uiKey{kind: keyEnter})
	if ui.focus != focusOptions {
		t.Fatal("expected options focus")
	}
	ui.handleKey(uiKey{kind: keyDown})
	if ui.currentOption().Name != "layout" {
		t.Fatalf("expected layout option, got %s", ui.currentOption().Name)
	}
	ui.handleKey(uiKey{kind: keyRight})
	d2Config, _ := pluginConfigMap(reload(), "d2")
	if d2Config["layout"] != "elk" {
		t.Fatalf("layout after right = %#v", d2Config["layout"])
	}

	// Enter opens the dropdown for layout; Down + Enter selects tala.
	ui.handleKey(uiKey{kind: keyEnter})
	if ui.mode != modeSelect {
		t.Fatal("expected select mode")
	}
	ui.handleKey(uiKey{kind: keyDown})
	ui.handleKey(uiKey{kind: keyEnter})
	d2Config, _ = pluginConfigMap(reload(), "d2")
	if d2Config["layout"] != "tala" {
		t.Fatalf("layout after dropdown = %#v", d2Config["layout"])
	}

	// Theme dropdown: move to Grape Soda and confirm.
	ui.handleKey(uiKey{kind: keyDown})
	if ui.currentOption().Name != "theme" {
		t.Fatalf("expected theme option, got %s", ui.currentOption().Name)
	}
	ui.handleKey(uiKey{kind: keyEnter})
	target := findChoiceIndex(ui.selectKeys, "Grape Soda")
	if target < 0 {
		t.Fatal("Grape Soda not found in theme choices")
	}
	for i := 0; i < target; i++ {
		ui.handleKey(uiKey{kind: keyDown})
	}
	ui.handleKey(uiKey{kind: keyEnter})
	d2Config, _ = pluginConfigMap(reload(), "d2")
	if d2Config["theme"] != "Grape Soda" {
		t.Fatalf("theme after dropdown = %#v", d2Config["theme"])
	}

	// Pad slider: right increases by step 4; Enter opens manual input.
	ui.handleKey(uiKey{kind: keyDown})
	if ui.currentOption().Name != "pad" {
		t.Fatalf("expected pad option, got %s", ui.currentOption().Name)
	}
	ui.handleKey(uiKey{kind: keyRight})
	d2Config, _ = pluginConfigMap(reload(), "d2")
	if n, ok := d2Config["pad"].(json.Number); !ok || n.String() != "20" {
		t.Fatalf("pad after slider = %#v", d2Config["pad"])
	}
	ui.handleKey(uiKey{kind: keyEnter})
	if ui.mode != modeEdit {
		t.Fatal("expected edit mode")
	}
	ui.handleKey(uiKey{kind: keyBackspace})
	ui.handleKey(uiKey{kind: keyBackspace})
	ui.handleKey(uiKey{kind: keyRune, r: '2'})
	ui.handleKey(uiKey{kind: keyRune, r: '4'})
	ui.handleKey(uiKey{kind: keyEnter})
	d2Config, _ = pluginConfigMap(reload(), "d2")
	if n, ok := d2Config["pad"].(json.Number); !ok || n.String() != "24" {
		t.Fatalf("pad after edit = %#v", d2Config["pad"])
	}

	// Timeout slider: 15s + 5s step = 20s.
	ui.handleKey(uiKey{kind: keyDown})
	if ui.currentOption().Name != "timeout" {
		t.Fatalf("expected timeout option, got %s", ui.currentOption().Name)
	}
	ui.handleKey(uiKey{kind: keyRight})
	d2Config, _ = pluginConfigMap(reload(), "d2")
	if d2Config["timeout"] != "20s" {
		t.Fatalf("timeout after slider = %#v", d2Config["timeout"])
	}

	// Esc returns to the plugin list, q quits.
	ui.handleKey(uiKey{kind: keyEsc})
	if ui.focus != focusPlugins {
		t.Fatal("expected focus to return to plugin list")
	}
	if !ui.handleKey(uiKey{kind: keyRune, r: 'q'}) {
		t.Fatal("expected q to quit")
	}
}

func TestFindChoiceIndexAndWidthHelpers(t *testing.T) {
	if idx := findChoiceIndex([]string{"default", "Grape Soda"}, "grape-soda"); idx != 1 {
		t.Fatalf("expected normalized theme match at 1, got %d", idx)
	}
	if w := displayWidth("中文ab"); w != 6 {
		t.Fatalf("displayWidth(中文ab) = %d, want 6", w)
	}
	if got := truncateLeftDisplay("abcdefghij", 5); displayWidth(got) > 5 {
		t.Fatalf("truncateLeftDisplay too wide: %q (%d)", got, displayWidth(got))
	}
	if bar := sliderBar(50, 0, 100, 10); bar != "█████░░░░░" {
		t.Fatalf("sliderBar = %q", bar)
	}
}
