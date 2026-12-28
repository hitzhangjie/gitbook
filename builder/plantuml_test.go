package builder

import (
	"compress/flate"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
)

const samplePlantUML = "@startuml\nAlice -> Bob: hello\n@enduml\n"

func clearPlantUMLEnv(t *testing.T) {
	t.Helper()
	for _, key := range []string{
		"GITBOOK_PLANTUML_ENABLED",
		"GITBOOK_PLANTUML_RENDERER",
		"GITBOOK_PLANTUML_SERVER",
		"GITBOOK_PLANTUML_JAR",
	} {
		t.Setenv(key, "")
	}
}

func inflatePlantUMLToken(t *testing.T, token string) string {
	t.Helper()
	compressed, err := decodePlantUML(token)
	if err != nil {
		t.Fatal(err)
	}
	reader := flate.NewReader(strings.NewReader(string(compressed)))
	defer reader.Close()
	data, err := io.ReadAll(reader)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestPlantUMLEncodingRoundTrip(t *testing.T) {
	token, err := encodePlantUML(samplePlantUML)
	if err != nil {
		t.Fatal(err)
	}
	got := inflatePlantUMLToken(t, token)
	if got != samplePlantUML {
		t.Fatalf("decoded source = %q, want %q", got, samplePlantUML)
	}
}

func TestDecodeKnownPlantUMLToken(t *testing.T) {
	// Encoded by the reference PlantUML encoder for "@startuml\nAlice -> Bob: hello\n@enduml".
	const token = "SoWkIImgAStDuNBCoKnELT2rKt3AJx9Io4ZDoSddSaZDIm7A0G0"
	const want = "@startuml\nAlice -> Bob: hello\n@enduml"
	if got := inflatePlantUMLToken(t, token); got != want {
		t.Fatalf("decoded source = %q, want %q", got, want)
	}
}

func TestPlantUMLDisabledByDefault(t *testing.T) {
	clearPlantUMLEnv(t)
	root := t.TempDir()
	mustWrite(t, filepath.Join(root, "book.json"), `{"title":"plain"}`)
	mustWrite(t, filepath.Join(root, "README.md"), "# Intro\n\n```plantuml\n"+samplePlantUML+"```\n")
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
	if !strings.Contains(html, `<pre><code class="language-plantuml">`) {
		t.Fatalf("disabled plantuml should keep plain code block:\n%s", html)
	}
	if strings.Contains(html, "plantuml-block") {
		t.Fatalf("disabled plantuml should not render a diagram:\n%s", html)
	}
}

func TestPlantUMLServerRender(t *testing.T) {
	clearPlantUMLEnv(t)

	var mu sync.Mutex
	var sources []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.URL.Path, "/plantuml/svg/") {
			http.NotFound(w, r)
			return
		}
		source := inflatePlantUMLToken(t, strings.TrimPrefix(r.URL.Path, "/plantuml/svg/"))
		mu.Lock()
		sources = append(sources, source)
		mu.Unlock()
		w.Header().Set("Content-Type", "image/svg+xml")
		io.WriteString(w, `<?xml version="1.0" encoding="UTF-8"?><svg xmlns="http://www.w3.org/2000/svg"><text>Alice</text></svg>`)
	}))
	defer srv.Close()

	root := t.TempDir()
	mustWrite(t, filepath.Join(root, "book.json"), `{
  "title": "puml",
  "pluginsConfig": {"plantuml": {"enabled": true, "renderer": "server", "server": "`+srv.URL+`/plantuml"}}
}`)
	mustWrite(t, filepath.Join(root, "README.md"), "# Intro\n")
	mustWrite(t, filepath.Join(root, "SUMMARY.md"), "# Summary\n\n* [Intro](README.md)\n  * [Diagram](guide/diagram.md)\n")
	mustWrite(t, filepath.Join(root, "guide", "diagram.md"), "# Diagram\n\n```plantuml\n"+samplePlantUML+"```\n\n@startuml\nBob -> Alice: ping\n@enduml\n")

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

	mu.Lock()
	gotSources := append([]string(nil), sources...)
	mu.Unlock()
	if len(gotSources) != 2 {
		t.Fatalf("server requests = %d, want 2 (fenced + @startuml block)", len(gotSources))
	}
	if gotSources[0] != samplePlantUML {
		t.Fatalf("server decoded source = %q, want %q", gotSources[0], samplePlantUML)
	}
	if !strings.Contains(gotSources[1], "Bob -> Alice: ping") {
		t.Fatalf("server decoded @startuml source = %q", gotSources[1])
	}
	if !strings.Contains(html, `<figure class="plantuml-block">`) {
		t.Fatalf("missing rendered figure:\n%s", html)
	}
	if strings.Contains(html, "<pre><code class=\"language-plantuml\">") == false {
		t.Fatalf("rendered figure should keep copyable source:\n%s", html)
	}
	if strings.Contains(html, "plantuml-fallback") {
		t.Fatalf("unexpected fallback:\n%s", html)
	}

	matches := plantUMLImageSrc.FindStringSubmatch(html)
	if len(matches) != 2 {
		t.Fatalf("image tag not found:\n%s", html)
	}
	src := matches[1]
	if !strings.HasPrefix(src, "../static/plantuml/") || !strings.HasSuffix(src, ".svg") {
		t.Fatalf("svg src = %q, want ../static/plantuml/*.svg", src)
	}
	svgPath := filepath.Join(output, "static", "plantuml", filepath.Base(src))
	svgData, err := os.ReadFile(svgPath)
	if err != nil {
		t.Fatalf("svg not written: %v", err)
	}
	if !strings.Contains(string(svgData), "<svg") || strings.Contains(string(svgData), "<?xml") {
		t.Fatalf("unexpected svg content: %s", svgData)
	}
}

var plantUMLImageSrc = regexp.MustCompile(`<img src="([^"]+)" alt="PlantUML diagram"`)

func TestPlantUMLServerFailureFallsBackToSource(t *testing.T) {
	clearPlantUMLEnv(t)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "boom", http.StatusInternalServerError)
	}))
	defer srv.Close()

	root := t.TempDir()
	mustWrite(t, filepath.Join(root, "book.json"), `{
  "plugins": ["plantuml"],
  "pluginsConfig": {"plantuml": {"renderer": "server", "server": "`+srv.URL+`"}}
}`)
	mustWrite(t, filepath.Join(root, "README.md"), "# Intro\n\n```plantuml\n"+samplePlantUML+"```\n")
	mustWrite(t, filepath.Join(root, "SUMMARY.md"), "# Summary\n\n* [Intro](README.md)\n")

	output := filepath.Join(root, "_book")
	b, err := NewBuilder(root, output)
	if err != nil {
		t.Fatal(err)
	}
	if err := b.Build(); err != nil {
		t.Fatalf("build must not fail when plantuml rendering fails: %v", err)
	}

	data, err := os.ReadFile(filepath.Join(output, "index.html"))
	if err != nil {
		t.Fatal(err)
	}
	html := string(data)
	if !strings.Contains(html, "plantuml-fallback") {
		t.Fatalf("expected fallback block:\n%s", html)
	}
	if !strings.Contains(html, `<pre><code class="language-plantuml">@startuml`) {
		t.Fatalf("expected original source to remain copyable:\n%s", html)
	}
	if !strings.Contains(html, `class="plantuml-copy"`) {
		t.Fatalf("expected copy button in fallback:\n%s", html)
	}
	if strings.Contains(html, `<figure class="plantuml-block">`) {
		t.Fatalf("unexpected rendered figure on failure:\n%s", html)
	}
}

func TestPlantUMLServerErrorSVGFallsBackToSource(t *testing.T) {
	clearPlantUMLEnv(t)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/svg+xml")
		io.WriteString(w, `<svg xmlns="http://www.w3.org/2000/svg"><text>Syntax Error?</text></svg>`)
	}))
	defer srv.Close()

	root := t.TempDir()
	mustWrite(t, filepath.Join(root, "book.json"), `{
  "pluginsConfig": {"plantuml": {"enabled": true, "renderer": "server", "server": "`+srv.URL+`"}}
}`)
	mustWrite(t, filepath.Join(root, "README.md"), "# Intro\n\n```puml\n@startuml\n!badcommand\n@enduml\n```\n")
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
	html := string(data)
	if !strings.Contains(html, "plantuml-fallback") || !strings.Contains(html, "!badcommand") {
		t.Fatalf("expected fallback with source:\n%s", html)
	}
}

func TestPlantUMLLocalFailureFallsBackToSource(t *testing.T) {
	clearPlantUMLEnv(t)

	root := t.TempDir()
	mustWrite(t, filepath.Join(root, "book.json"), `{
  "pluginsConfig": {"plantuml": {"enabled": true, "renderer": "local", "jar": "missing-plantuml.jar"}}
}`)
	mustWrite(t, filepath.Join(root, "README.md"), "# Intro\n\n```plantuml\n"+samplePlantUML+"```\n")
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
	if !strings.Contains(string(data), "plantuml-fallback") {
		t.Fatalf("expected fallback with missing jar:\n%s", data)
	}
}

func TestPlantUMLLocalRender(t *testing.T) {
	clearPlantUMLEnv(t)

	jar := findTestPlantUMLJar()
	if jar == "" {
		t.Skip("plantuml.jar or java not available")
	}

	root := t.TempDir()
	mustWrite(t, filepath.Join(root, "book.json"), `{
  "pluginsConfig": {"plantuml": {"enabled": true, "renderer": "local", "jar": "`+jar+`"}}
}`)
	mustWrite(t, filepath.Join(root, "README.md"), "# Intro\n\n```plantuml\n"+samplePlantUML+"```\n")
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
	html := string(data)
	if !strings.Contains(html, `<figure class="plantuml-block">`) {
		t.Fatalf("expected local render success:\n%s", html)
	}
	svgFiles, err := filepath.Glob(filepath.Join(output, "static", "plantuml", "*.svg"))
	if err != nil || len(svgFiles) != 1 {
		t.Fatalf("generated svg files = %v (err %v)", svgFiles, err)
	}
	svg, err := os.ReadFile(svgFiles[0])
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(svg), "Alice") {
		t.Fatalf("svg missing rendered diagram text: %s", svg)
	}
}

func TestPlantUMLLocalSyntaxErrorFallsBackToSource(t *testing.T) {
	clearPlantUMLEnv(t)

	jar := findTestPlantUMLJar()
	if jar == "" {
		t.Skip("plantuml.jar or java not available")
	}

	root := t.TempDir()
	mustWrite(t, filepath.Join(root, "book.json"), `{
  "pluginsConfig": {"plantuml": {"enabled": true, "renderer": "local", "jar": "`+jar+`"}}
}`)
	mustWrite(t, filepath.Join(root, "README.md"), "# Intro\n\n```plantuml\n@startuml\n!badcommand\n@enduml\n```\n")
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
	if !strings.Contains(string(data), "plantuml-fallback") || !strings.Contains(string(data), "!badcommand") {
		t.Fatalf("expected fallback on syntax error:\n%s", data)
	}
}

func findTestPlantUMLJar() string {
	for _, candidate := range []string{
		os.Getenv("GITBOOK_PLANTUML_JAR"),
		"/usr/share/java/plantuml.jar",
	} {
		if candidate == "" {
			continue
		}
		if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
			if _, err := exec.LookPath("java"); err == nil {
				return candidate
			}
		}
	}
	return ""
}

func TestFencePlantUMLBlocks(t *testing.T) {
	source := strings.Join([]string{
		"# Title",
		"",
		"```go",
		"@startuml",
		"not a diagram",
		"@enduml",
		"```",
		"",
		"@startuml",
		"Alice -> Bob",
		"@enduml",
		"",
		"@startuml",
		"unterminated",
	}, "\n")

	got := fencePlantUMLBlocks(source)
	want := strings.Join([]string{
		"# Title",
		"",
		"```go",
		"@startuml",
		"not a diagram",
		"@enduml",
		"```",
		"",
		"```plantuml",
		"@startuml",
		"Alice -> Bob",
		"@enduml",
		"```",
		"",
		"@startuml",
		"unterminated",
	}, "\n")
	if got != want {
		t.Fatalf("fencePlantUMLBlocks mismatch:\n--- got ---\n%s\n--- want ---\n%s", got, want)
	}
}
