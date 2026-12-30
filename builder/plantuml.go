package builder

import (
	"bytes"
	"compress/flate"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	htmlstd "html"
	"io"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/hitzhangjie/gitbook/book"
)

// PlantUML support is an experimental, opt-in feature.
//
// It is enabled through book.json:
//
//	{
//	  "pluginsConfig": {
//	    "plantuml": {
//	      "enabled": true,
//	      "renderer": "auto",       // auto | server | local
//	      "server": "https://www.plantuml.com/plantuml",
//	      "jar": "/path/to/plantuml.jar",
//	      "timeout": "15s"
//	    }
//	  }
//	}
//
// or by adding "plantuml" to the "plugins" list. Environment variables
// GITBOOK_PLANTUML_ENABLED, GITBOOK_PLANTUML_RENDERER, GITBOOK_PLANTUML_SERVER
// and GITBOOK_PLANTUML_JAR override the configuration file.
//
// When rendering fails for any reason, the original code block is shown so the
// build never fails and readers can still copy the diagram source.

const (
	defaultPlantUMLServer  = "https://www.plantuml.com/plantuml"
	defaultPlantUMLTimeout = 15 * time.Second
	maxPlantUMLSVGBytes    = 8 << 20 // 8 MiB
	plantUMLAlphabet       = "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz-_"
)

type plantUMLOptions struct {
	enabled  bool
	renderer string
	server   string
	jar      string
	timeout  time.Duration
}

func plantUMLOptionsFromConfig(cfg *book.Config) plantUMLOptions {
	opts := plantUMLOptions{
		renderer: "auto",
		server:   defaultPlantUMLServer,
		timeout:  defaultPlantUMLTimeout,
	}

	if cfg != nil {
		for _, plugin := range cfg.Plugins {
			if strings.EqualFold(strings.TrimSpace(plugin), "plantuml") {
				opts.enabled = true
			}
		}
		if raw, ok := cfg.PluginsConfig["plantuml"]; ok {
			if m, ok := raw.(map[string]interface{}); ok {
				if v, ok := m["enabled"].(bool); ok {
					opts.enabled = v
				}
				if v, ok := m["renderer"].(string); ok && strings.TrimSpace(v) != "" {
					opts.renderer = strings.ToLower(strings.TrimSpace(v))
				}
				if v, ok := m["server"].(string); ok && strings.TrimSpace(v) != "" {
					opts.server = strings.TrimSpace(v)
				}
				if v, ok := m["jar"].(string); ok && strings.TrimSpace(v) != "" {
					opts.jar = strings.TrimSpace(v)
				}
				if v, ok := m["timeout"]; ok {
					if d, ok := parsePositiveDuration(v); ok {
						opts.timeout = d
					}
				}
			}
		}
	}

	if v := strings.TrimSpace(os.Getenv("GITBOOK_PLANTUML_ENABLED")); v != "" {
		opts.enabled = v == "1" || strings.EqualFold(v, "true") || strings.EqualFold(v, "yes") || strings.EqualFold(v, "on")
	}
	if v := strings.TrimSpace(os.Getenv("GITBOOK_PLANTUML_RENDERER")); v != "" {
		opts.renderer = strings.ToLower(v)
	}
	if v := strings.TrimSpace(os.Getenv("GITBOOK_PLANTUML_SERVER")); v != "" {
		opts.server = v
	}
	if v := strings.TrimSpace(os.Getenv("GITBOOK_PLANTUML_JAR")); v != "" {
		opts.jar = v
	}

	opts.server = strings.TrimRight(opts.server, "/")
	if opts.server == "" {
		opts.server = defaultPlantUMLServer
	}
	if opts.renderer == "" {
		opts.renderer = "auto"
	}
	if opts.timeout <= 0 {
		opts.timeout = defaultPlantUMLTimeout
	}
	return opts
}

func parsePositiveDuration(v interface{}) (time.Duration, bool) {
	switch t := v.(type) {
	case float64:
		if t > 0 {
			return time.Duration(t * float64(time.Second)), true
		}
	case int:
		if t > 0 {
			return time.Duration(t) * time.Second, true
		}
	case string:
		if d, err := time.ParseDuration(strings.TrimSpace(t)); err == nil && d > 0 {
			return d, true
		}
	}
	return 0, false
}

type plantumlRenderer struct {
	opts      plantUMLOptions
	outputDir string
	jar       string
	java      string
	client    *http.Client

	mu    sync.Mutex
	cache map[string][]byte
}

func newPlantUMLRenderer(opts plantUMLOptions, bookRoot, outputDir string) *plantumlRenderer {
	r := &plantumlRenderer{
		opts:      opts,
		outputDir: outputDir,
		client:    &http.Client{Timeout: opts.timeout},
		cache:     make(map[string][]byte),
	}
	if opts.enabled {
		r.jar = resolvePlantUMLJar(opts.jar, bookRoot)
		if java, err := exec.LookPath("java"); err == nil {
			r.java = java
		}
	}
	return r
}

func resolvePlantUMLJar(configured, bookRoot string) string {
	if configured != "" {
		if !filepath.IsAbs(configured) {
			configured = filepath.Join(bookRoot, configured)
		}
		return configured
	}
	for _, candidate := range []string{
		filepath.Join(bookRoot, "plantuml.jar"),
		"/usr/share/java/plantuml.jar",
	} {
		if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
			return candidate
		}
	}
	return ""
}

var plantUMLFenceHTML = regexp.MustCompile(`(?s)<pre><code class="language-(plantuml|puml)">(.*?)</code></pre>\n?`)

// renderDiagramHTML replaces PlantUML code blocks in rendered HTML with their
// rendered SVG, or with the original source when rendering fails.
func (r *plantumlRenderer) renderDiagramHTML(rendered, pagePath string) string {
	if r == nil || !r.opts.enabled {
		return rendered
	}
	return plantUMLFenceHTML.ReplaceAllStringFunc(rendered, func(block string) string {
		m := plantUMLFenceHTML.FindStringSubmatch(block)
		if len(m) < 3 {
			return block
		}
		lang := m[1]
		source := htmlstd.UnescapeString(m[2])

		svg, err := r.render(source)
		if err != nil {
			log.Printf("plantuml: 渲染失败，已回退为源码显示: %v", err)
			return plantUMLFallbackHTML(lang, source)
		}

		url, err := r.writeSVG(svg, source, pagePath)
		if err != nil {
			log.Printf("plantuml: 写入 SVG 失败，已回退为源码显示: %v", err)
			return plantUMLFallbackHTML(lang, source)
		}
		return plantUMLSuccessHTML(lang, source, url)
	})
}

func plantUMLSuccessHTML(lang, source, url string) string {
	escapedSource := htmlstd.EscapeString(source)
	escapedURL := htmlstd.EscapeString(url)
	return fmt.Sprintf(`<figure class="plantuml-block">
<div class="plantuml-diagram">
<button type="button" class="plantuml-source-toggle" aria-expanded="false" title="查看 PlantUML 源码">查看源码</button>
<img src="%s" alt="PlantUML diagram" loading="lazy">
</div>
<div class="plantuml-source-panel" hidden>
<div class="plantuml-source-header"><span>PlantUML 源码</span><button type="button" class="plantuml-copy">复制</button></div>
<pre><code class="language-%s">%s</code></pre>
</div>
</figure>
`, escapedURL, lang, escapedSource)
}

func plantUMLFallbackHTML(lang, source string) string {
	escapedSource := htmlstd.EscapeString(source)
	return fmt.Sprintf(`<div class="plantuml-block plantuml-fallback">
<div class="plantuml-toolbar"><span class="plantuml-fallback-note">PlantUML 渲染失败，已显示源码</span><button type="button" class="plantuml-copy">复制源码</button></div>
<pre><code class="language-%s">%s</code></pre>
</div>
`, lang, escapedSource)
}

func (r *plantumlRenderer) render(source string) ([]byte, error) {
	sum := sha256.Sum256([]byte(source))
	key := hex.EncodeToString(sum[:])

	r.mu.Lock()
	if data, ok := r.cache[key]; ok {
		r.mu.Unlock()
		return data, nil
	}
	r.mu.Unlock()

	ctx, cancel := context.WithTimeout(context.Background(), r.opts.timeout)
	defer cancel()

	var (
		data []byte
		err  error
	)
	switch r.opts.renderer {
	case "local":
		data, err = r.renderLocal(ctx, source)
	case "server":
		data, err = r.renderServer(ctx, source)
	case "auto":
		if r.jar != "" && r.java != "" {
			data, err = r.renderLocal(ctx, source)
		} else {
			data, err = r.renderServer(ctx, source)
		}
	default:
		err = fmt.Errorf("unknown renderer %q (expected auto, server or local)", r.opts.renderer)
	}
	if err != nil {
		return nil, err
	}

	r.mu.Lock()
	r.cache[key] = data
	r.mu.Unlock()
	return data, nil
}

func (r *plantumlRenderer) writeSVG(svg []byte, source, pagePath string) (string, error) {
	sum := sha256.Sum256([]byte(source))
	name := hex.EncodeToString(sum[:12]) + ".svg"
	relSVG := filepath.Join("static", "plantuml", name)
	dst := filepath.Join(r.outputDir, relSVG)

	if err := os.MkdirAll(filepath.Dir(dst), 0755); err != nil {
		return "", err
	}
	if err := os.WriteFile(dst, svg, 0644); err != nil {
		return "", err
	}

	if pagePath == "" {
		pagePath = "index.html"
	}
	pageDir := filepath.Dir(filepath.FromSlash(pagePath))
	rel, err := filepath.Rel(pageDir, relSVG)
	if err != nil {
		return "/" + filepath.ToSlash(relSVG), nil
	}
	return filepath.ToSlash(rel), nil
}

func (r *plantumlRenderer) renderServer(ctx context.Context, source string) ([]byte, error) {
	encoded, err := encodePlantUML(source)
	if err != nil {
		return nil, err
	}

	reqURL := r.opts.server + "/svg/" + encoded
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, reqURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "gitbook-cli")

	resp, err := r.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("plantuml server returned HTTP %d", resp.StatusCode)
	}

	data, err := io.ReadAll(io.LimitReader(resp.Body, maxPlantUMLSVGBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxPlantUMLSVGBytes {
		return nil, errors.New("plantuml server response too large")
	}
	return validatePlantUMLOutput(data)
}

func (r *plantumlRenderer) renderLocal(ctx context.Context, source string) ([]byte, error) {
	if r.jar == "" {
		return nil, errors.New("plantuml jar not configured")
	}
	if info, err := os.Stat(r.jar); err != nil || info.IsDir() {
		if err == nil {
			err = errors.New("is a directory")
		}
		return nil, fmt.Errorf("plantuml jar not available at %s: %w", r.jar, err)
	}
	if r.java == "" {
		return nil, errors.New("java executable not found in PATH")
	}

	cmd := exec.CommandContext(ctx, r.java,
		"-Djava.awt.headless=true",
		"-jar", r.jar,
		"-tsvg", "-charset", "UTF-8", "-failfast", "-pipe",
	)
	cmd.Stdin = strings.NewReader(wrapPlantUMLSource(source))
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg != "" {
			if len(msg) > 300 {
				msg = msg[:300]
			}
			return nil, fmt.Errorf("plantuml local renderer failed: %w: %s", err, msg)
		}
		return nil, fmt.Errorf("plantuml local renderer failed: %w", err)
	}
	if strings.Contains(stderr.String(), "ERROR") {
		return nil, errors.New("plantuml local renderer reported an error")
	}
	return validatePlantUMLOutput(stdout.Bytes())
}

func wrapPlantUMLSource(source string) string {
	trimmed := strings.TrimSpace(source)
	if strings.HasPrefix(trimmed, "@startuml") {
		return trimmed + "\n"
	}
	return "@startuml\n" + source + "\n@enduml\n"
}

func validatePlantUMLOutput(data []byte) ([]byte, error) {
	if len(data) == 0 {
		return nil, errors.New("empty plantuml output")
	}
	out := normalizeSVG(data)
	if out == nil {
		return nil, errors.New("plantuml output is not an SVG")
	}
	lowered := strings.ToLower(string(out))
	if strings.Contains(lowered, "syntax error?") ||
		strings.Contains(lowered, "welcome to plantuml!") ||
		strings.Contains(lowered, "an error has occurred") ||
		strings.Contains(lowered, "an error has occured") {
		return nil, errors.New("plantuml reported a diagram error")
	}
	return out, nil
}

func normalizeSVG(data []byte) []byte {
	s := string(data)
	start := strings.Index(s, "<svg")
	end := strings.LastIndex(s, "</svg>")
	if start < 0 || end < start {
		return nil
	}
	return []byte(s[start : end+len("</svg>")])
}

// encodePlantUML compresses the diagram with raw DEFLATE and encodes it with
// PlantUML's URL-safe base64 variant, producing the token used by /svg/<token>.
func encodePlantUML(source string) (string, error) {
	var compressed bytes.Buffer
	w, err := flate.NewWriter(&compressed, flate.BestCompression)
	if err != nil {
		return "", err
	}
	if _, err := io.WriteString(w, wrapPlantUMLSource(source)); err != nil {
		return "", err
	}
	if err := w.Close(); err != nil {
		return "", err
	}
	return encodePlantUMLBytes(compressed.Bytes()), nil
}

func encodePlantUMLBytes(data []byte) string {
	var sb strings.Builder
	sb.Grow((len(data) + 2) / 3 * 4)
	for i := 0; i < len(data); i += 3 {
		b1 := data[i]
		var b2, b3 byte
		if i+1 < len(data) {
			b2 = data[i+1]
		}
		if i+2 < len(data) {
			b3 = data[i+2]
		}
		sb.WriteByte(plantUMLAlphabet[b1>>2])
		sb.WriteByte(plantUMLAlphabet[((b1&0x3)<<4)|(b2>>4)])
		if i+1 < len(data) {
			sb.WriteByte(plantUMLAlphabet[((b2&0xf)<<2)|(b3>>6)])
		}
		if i+2 < len(data) {
			sb.WriteByte(plantUMLAlphabet[b3&0x3f])
		}
	}
	return sb.String()
}

func decodePlantUML(token string) ([]byte, error) {
	rev := make(map[byte]byte, len(plantUMLAlphabet))
	for i := 0; i < len(plantUMLAlphabet); i++ {
		rev[plantUMLAlphabet[i]] = byte(i)
	}
	var out []byte
	for i := 0; i < len(token); i += 4 {
		c1, ok := rev[token[i]]
		if !ok {
			return nil, fmt.Errorf("invalid plantuml character %q", token[i])
		}
		var c2, c3, c4 byte
		if i+1 < len(token) {
			if c2, ok = rev[token[i+1]]; !ok {
				return nil, fmt.Errorf("invalid plantuml character %q", token[i+1])
			}
		}
		if i+2 < len(token) {
			if c3, ok = rev[token[i+2]]; !ok {
				return nil, fmt.Errorf("invalid plantuml character %q", token[i+2])
			}
		}
		if i+3 < len(token) {
			if c4, ok = rev[token[i+3]]; !ok {
				return nil, fmt.Errorf("invalid plantuml character %q", token[i+3])
			}
		}
		out = append(out, (c1<<2)|(c2>>4))
		if i+2 < len(token) {
			out = append(out, ((c2&0xf)<<4)|(c3>>2))
		}
		if i+3 < len(token) {
			out = append(out, ((c3&0x3)<<6)|c4)
		}
	}
	return out, nil
}

// fencePlantUMLBlocks converts standalone @startuml...@enduml blocks (the form
// also understood by VSCode PlantUML plugins) into ```plantuml fences so they
// go through the same rendering path. Fenced code blocks are left untouched.
func fencePlantUMLBlocks(source string) string {
	lines := strings.Split(source, "\n")
	out := make([]string, 0, len(lines))

	inFence := false
	var fenceChar byte
	fenceLen := 0

	for i := 0; i < len(lines); i++ {
		line := lines[i]
		trimmed := strings.TrimSpace(line)

		if inFence {
			out = append(out, line)
			if isFenceClose(trimmed, fenceChar, fenceLen) {
				inFence = false
			}
			continue
		}

		if ch, n, ok := fenceOpen(trimmed); ok {
			inFence, fenceChar, fenceLen = true, ch, n
			out = append(out, line)
			continue
		}

		if isStartUML(trimmed) {
			end := -1
			for j := i + 1; j < len(lines); j++ {
				if isEndUML(strings.TrimSpace(lines[j])) {
					end = j
					break
				}
			}
			if end >= 0 {
				out = append(out, "```plantuml")
				out = append(out, lines[i:end+1]...)
				out = append(out, "```")
				i = end
				continue
			}
		}

		out = append(out, line)
	}
	return strings.Join(out, "\n")
}

func fenceOpen(trimmed string) (byte, int, bool) {
	if len(trimmed) < 3 {
		return 0, 0, false
	}
	ch := trimmed[0]
	if ch != '`' && ch != '~' {
		return 0, 0, false
	}
	n := 0
	for n < len(trimmed) && trimmed[n] == ch {
		n++
	}
	if n < 3 {
		return 0, 0, false
	}
	return ch, n, true
}

func isFenceClose(trimmed string, ch byte, n int) bool {
	count := 0
	for count < len(trimmed) && trimmed[count] == ch {
		count++
	}
	return count >= n && strings.TrimSpace(trimmed[count:]) == ""
}

func isStartUML(trimmed string) bool {
	return trimmed == "@startuml" || strings.HasPrefix(trimmed, "@startuml ")
}

func isEndUML(trimmed string) bool {
	return trimmed == "@enduml" || strings.HasPrefix(trimmed, "@enduml ")
}
