package builder

import (
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

const sampleD2 = "x -> y: hello\n"

func clearD2Env(t *testing.T) {
	t.Helper()
	for _, key := range []string{
		"GITBOOK_D2_ENABLED",
		"GITBOOK_D2_LAYOUT",
		"GITBOOK_D2_THEME",
		"GITBOOK_D2_PAD",
		"GITBOOK_D2_TIMEOUT",
	} {
		t.Setenv(key, "")
	}
}

func TestD2DisabledByDefault(t *testing.T) {
	clearD2Env(t)
	root := t.TempDir()
	mustWrite(t, filepath.Join(root, "book.json"), `{"title":"plain"}`)
	mustWrite(t, filepath.Join(root, "README.md"), "# Intro\n\n```d2\n"+sampleD2+"```\n")
	mustWrite(t, filepath.Join(root, "SUMMARY.md"), "# Summary\n\n* [Intro](README.md)\n")

	output := filepath.Join(root, "_book")
	b, err := NewBuilder(root, output)
	if err != nil {
		t.Fatal(err)
	}
	if err := b.Build(); err != nil {
		t.Fatal(err)
	}

	data, err := os.ReadFile(filepath.Join(output, "index.html"))
	if err != nil {
		t.Fatal(err)
	}
	html := string(data)
	if !strings.Contains(html, `<pre><code class="language-d2">`) {
		t.Fatalf("disabled d2 should keep plain code block:\n%s", html)
	}
	if strings.Contains(html, "d2-block") {
		t.Fatalf("disabled d2 should not render a diagram:\n%s", html)
	}
}

func TestD2RenderInProcess(t *testing.T) {
	clearD2Env(t)
	root := t.TempDir()
	mustWrite(t, filepath.Join(root, "book.json"), `{
  "title": "d2",
  "pluginsConfig": {"d2": {"enabled": true}}
}`)
	mustWrite(t, filepath.Join(root, "README.md"), "# Intro\n")
	mustWrite(t, filepath.Join(root, "SUMMARY.md"), "# Summary\n\n* [Intro](README.md)\n  * [Diagram](guide/diagram.md)\n")
	mustWrite(t, filepath.Join(root, "guide", "diagram.md"), "# Diagram\n\n```d2\n"+sampleD2+"```\n")

	output := filepath.Join(root, "_book")
	b, err := NewBuilder(root, output)
	if err != nil {
		t.Fatal(err)
	}
	if err := b.Build(); err != nil {
		t.Fatal(err)
	}

	data, err := os.ReadFile(filepath.Join(output, "guide", "diagram.html"))
	if err != nil {
		t.Fatal(err)
	}
	html := string(data)
	if !strings.Contains(html, `<figure class="d2-block">`) {
		t.Fatalf("missing rendered figure:\n%s", html)
	}
	if !strings.Contains(html, `<pre><code class="language-d2">`) {
		t.Fatalf("rendered figure should keep copyable source:\n%s", html)
	}
	if strings.Contains(html, "d2-fallback") {
		t.Fatalf("unexpected fallback:\n%s", html)
	}
	if !strings.Contains(html, `class="d2-source-toggle"`) || !strings.Contains(html, `class="d2-copy"`) {
		t.Fatalf("missing source toggle/copy controls:\n%s", html)
	}

	matches := d2ImageSrc.FindStringSubmatch(html)
	if len(matches) != 2 {
		t.Fatalf("image tag not found:\n%s", html)
	}
	src := matches[1]
	if !strings.HasPrefix(src, "../static/d2/") || !strings.HasSuffix(src, ".svg") {
		t.Fatalf("svg src = %q, want ../static/d2/*.svg", src)
	}
	svgPath := filepath.Join(output, "static", "d2", filepath.Base(src))
	svgData, err := os.ReadFile(svgPath)
	if err != nil {
		t.Fatalf("svg not written: %v", err)
	}
	svg := string(svgData)
	if !strings.HasPrefix(svg, "<svg") || !strings.HasSuffix(svg, "</svg>") {
		t.Fatalf("unexpected svg wrapper: %.80s", svg)
	}
	rootTag := svg
	if i := strings.IndexByte(svg, '>'); i >= 0 {
		rootTag = svg[:i]
	}
	if !strings.Contains(rootTag, `width="`) || !strings.Contains(rootTag, `height="`) {
		t.Fatalf("root svg should carry explicit width/height: %s", rootTag)
	}
	if strings.Contains(svg, "<?xml") {
		t.Fatalf("svg should be normalized without XML declaration")
	}
	if !strings.Contains(svg, "hello") || !strings.Contains(svg, "x") || !strings.Contains(svg, "y") {
		t.Fatalf("svg missing diagram content: %.500s", svg)
	}
}

var d2ImageSrc = regexp.MustCompile(`<img src="([^"]+)" alt="D2 diagram"`)

func TestD2EnabledViaPluginsList(t *testing.T) {
	clearD2Env(t)
	root := t.TempDir()
	mustWrite(t, filepath.Join(root, "book.json"), `{
  "plugins": ["d2"],
  "pluginsConfig": {"d2": {"theme": "Grape Soda"}}
}`)
	mustWrite(t, filepath.Join(root, "README.md"), "# Intro\n\n```d2\n"+sampleD2+"```\n")
	mustWrite(t, filepath.Join(root, "SUMMARY.md"), "# Summary\n\n* [Intro](README.md)\n")

	output := filepath.Join(root, "_book")
	b, err := NewBuilder(root, output)
	if err != nil {
		t.Fatal(err)
	}
	if err := b.Build(); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(output, "index.html"))
	if err != nil {
		t.Fatal(err)
	}
	html := string(data)
	if !strings.Contains(html, `<figure class="d2-block">`) {
		t.Fatalf("expected rendered diagram:\n%s", html)
	}
}

func TestD2EnvOverridesConfig(t *testing.T) {
	clearD2Env(t)
	root := t.TempDir()
	mustWrite(t, filepath.Join(root, "book.json"), `{
  "pluginsConfig": {"d2": {"enabled": false, "layout": "dagre"}}
}`)
	mustWrite(t, filepath.Join(root, "README.md"), "# Intro\n\n```d2\n"+sampleD2+"```\n")
	mustWrite(t, filepath.Join(root, "SUMMARY.md"), "# Summary\n\n* [Intro](README.md)\n")

	t.Setenv("GITBOOK_D2_ENABLED", "true")
	t.Setenv("GITBOOK_D2_LAYOUT", "elk")
	t.Setenv("GITBOOK_D2_THEME", "0")
	t.Setenv("GITBOOK_D2_PAD", "0")
	t.Setenv("GITBOOK_D2_TIMEOUT", "30s")

	opts := d2OptionsFromConfig(nil)
	if !opts.enabled {
		t.Fatal("env GITBOOK_D2_ENABLED should enable d2")
	}
	if opts.layout != "elk" {
		t.Fatalf("layout = %q, want elk", opts.layout)
	}
	if opts.theme != "0" {
		t.Fatalf("theme = %q, want 0", opts.theme)
	}
	if opts.pad != 0 {
		t.Fatalf("pad = %d, want 0", opts.pad)
	}

	output := filepath.Join(root, "_book")
	b, err := NewBuilder(root, output)
	if err != nil {
		t.Fatal(err)
	}
	if err := b.Build(); err != nil {
		t.Fatalf("build failed: %v", err)
	}
	data, err := os.ReadFile(filepath.Join(output, "index.html"))
	if err != nil {
		t.Fatal(err)
	}
	html := string(data)
	if !strings.Contains(html, `<figure class="d2-block">`) {
		t.Fatalf("expected env-enabled rendered diagram:\n%s", html)
	}
}

func TestD2InvalidSourceFallsBackToSource(t *testing.T) {
	clearD2Env(t)
	root := t.TempDir()
	mustWrite(t, filepath.Join(root, "book.json"), `{
  "pluginsConfig": {"d2": {"enabled": true}}
}`)
	mustWrite(t, filepath.Join(root, "README.md"), "# Intro\n\n```d2\nx ->\n```\n")
	mustWrite(t, filepath.Join(root, "SUMMARY.md"), "# Summary\n\n* [Intro](README.md)\n")

	output := filepath.Join(root, "_book")
	b, err := NewBuilder(root, output)
	if err != nil {
		t.Fatal(err)
	}
	if err := b.Build(); err != nil {
		t.Fatalf("build must not fail when d2 rendering fails: %v", err)
	}
	data, err := os.ReadFile(filepath.Join(output, "index.html"))
	if err != nil {
		t.Fatal(err)
	}
	html := string(data)
	if !strings.Contains(html, "d2-fallback") {
		t.Fatalf("expected fallback block:\n%s", html)
	}
	if !strings.Contains(html, `<pre><code class="language-d2">x -&gt;`) {
		t.Fatalf("expected original source to remain copyable:\n%s", html)
	}
	if !strings.Contains(html, `class="d2-copy"`) {
		t.Fatalf("expected copy button in fallback:\n%s", html)
	}
	if strings.Contains(html, `<figure class="d2-block">`) {
		t.Fatalf("unexpected rendered figure on failure:\n%s", html)
	}
}

func TestD2UnknownLayoutFallsBackToSource(t *testing.T) {
	clearD2Env(t)
	root := t.TempDir()
	mustWrite(t, filepath.Join(root, "book.json"), `{
  "pluginsConfig": {"d2": {"enabled": true, "layout": "bogus"}}
}`)
	mustWrite(t, filepath.Join(root, "README.md"), "# Intro\n\n```d2\n"+sampleD2+"```\n")
	mustWrite(t, filepath.Join(root, "SUMMARY.md"), "# Summary\n\n* [Intro](README.md)\n")

	output := filepath.Join(root, "_book")
	b, err := NewBuilder(root, output)
	if err != nil {
		t.Fatal(err)
	}
	if err := b.Build(); err != nil {
		t.Fatalf("build failed: %v", err)
	}
	data, err := os.ReadFile(filepath.Join(output, "index.html"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "d2-fallback") {
		t.Fatalf("expected fallback for unknown layout:\n%s", data)
	}
}

func TestD2UnknownThemeFallsBackToSource(t *testing.T) {
	clearD2Env(t)
	root := t.TempDir()
	mustWrite(t, filepath.Join(root, "book.json"), `{
  "pluginsConfig": {"d2": {"enabled": true, "theme": "not-a-theme"}}
}`)
	mustWrite(t, filepath.Join(root, "README.md"), "# Intro\n\n```d2\n"+sampleD2+"```\n")
	mustWrite(t, filepath.Join(root, "SUMMARY.md"), "# Summary\n\n* [Intro](README.md)\n")

	output := filepath.Join(root, "_book")
	b, err := NewBuilder(root, output)
	if err != nil {
		t.Fatal(err)
	}
	if err := b.Build(); err != nil {
		t.Fatalf("build failed: %v", err)
	}
	data, err := os.ReadFile(filepath.Join(output, "index.html"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "d2-fallback") {
		t.Fatalf("expected fallback for unknown theme:\n%s", data)
	}
}

func TestD2LayoutELK(t *testing.T) {
	clearD2Env(t)
	root := t.TempDir()
	mustWrite(t, filepath.Join(root, "book.json"), `{
  "pluginsConfig": {"d2": {"enabled": true, "layout": "elk"}}
}`)
	mustWrite(t, filepath.Join(root, "README.md"), "# Intro\n\n```d2\n"+sampleD2+"```\n")
	mustWrite(t, filepath.Join(root, "SUMMARY.md"), "# Summary\n\n* [Intro](README.md)\n")

	output := filepath.Join(root, "_book")
	b, err := NewBuilder(root, output)
	if err != nil {
		t.Fatal(err)
	}
	if err := b.Build(); err != nil {
		t.Fatalf("build failed: %v", err)
	}
	data, err := os.ReadFile(filepath.Join(output, "index.html"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), `<figure class="d2-block">`) {
		t.Fatalf("expected ELK layout render success:\n%s", data)
	}
}

func TestD2LayoutTALA(t *testing.T) {
	clearD2Env(t)
	root := t.TempDir()
	mustWrite(t, filepath.Join(root, "book.json"), `{
  "pluginsConfig": {"d2": {"enabled": true, "layout": "tala"}}
}`)
	mustWrite(t, filepath.Join(root, "README.md"), "# Intro\n\n```d2\n"+sampleD2+"```\n")
	mustWrite(t, filepath.Join(root, "SUMMARY.md"), "# Summary\n\n* [Intro](README.md)\n")

	output := filepath.Join(root, "_book")
	b, err := NewBuilder(root, output)
	if err != nil {
		t.Fatal(err)
	}
	if err := b.Build(); err != nil {
		t.Fatalf("build failed: %v", err)
	}
	data, err := os.ReadFile(filepath.Join(output, "index.html"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), `<figure class="d2-block">`) {
		t.Fatalf("expected TALA layout render success:\n%s", data)
	}
}

func TestD2PadControlsSVGSize(t *testing.T) {
	clearD2Env(t)
	r0 := newD2Renderer(d2Options{enabled: true, pad: 0, timeout: defaultD2Timeout}, t.TempDir())
	r100 := newD2Renderer(d2Options{enabled: true, pad: 100, timeout: defaultD2Timeout}, t.TempDir())

	svg0, err := r0.render(sampleD2)
	if err != nil {
		t.Fatal(err)
	}
	svg100, err := r100.render(sampleD2)
	if err != nil {
		t.Fatal(err)
	}
	w0 := d2SVGWidth(t, svg0)
	w100 := d2SVGWidth(t, svg100)
	if w100 <= w0+150 {
		t.Fatalf("svg width with pad 100 = %v, pad 0 = %v; expected padding to add ~200px", w100, w0)
	}
}

func d2SVGWidth(t *testing.T, svg []byte) float64 {
	t.Helper()
	m := regexp.MustCompile(`width="([0-9.]+)"`).FindSubmatch(svg)
	if len(m) != 2 {
		t.Fatalf("svg width attribute not found: %.200s", svg)
	}
	w, err := strconv.ParseFloat(string(m[1]), 64)
	if err != nil {
		t.Fatal(err)
	}
	return w
}

func TestD2ResolveThemeID(t *testing.T) {
	id, err := resolveD2ThemeID("")
	if err != nil || id != nil {
		t.Fatalf("empty theme = (%v, %v), want (nil, nil)", id, err)
	}
	id, err = resolveD2ThemeID("0")
	if err != nil || id == nil || *id != 0 {
		t.Fatalf("theme 0 = (%v, %v), want 0", id, err)
	}
	id, err = resolveD2ThemeID("default")
	if err != nil || id == nil || *id != 0 {
		t.Fatalf("theme default = (%v, %v), want 0", id, err)
	}
	id, err = resolveD2ThemeID("grape-soda")
	if err != nil || id == nil {
		t.Fatalf("theme grape-soda = (%v, %v), want id", id, err)
	}
	if _, err := resolveD2ThemeID("nope"); err == nil {
		t.Fatal("expected error for unknown theme")
	}
}
