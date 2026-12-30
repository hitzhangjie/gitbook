package builder

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	htmlstd "html"
	"io"
	"log"
	"log/slog"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/d2lang/d2/d2graph"
	"github.com/d2lang/d2/d2layouts/d2dagrelayout"
	"github.com/d2lang/d2/d2layouts/d2elklayout"
	"github.com/d2lang/d2/d2layouts/d2talalayout"
	"github.com/d2lang/d2/d2lib"
	"github.com/d2lang/d2/d2renderers/d2svg"
	"github.com/d2lang/d2/d2themes/d2themescatalog"
	"github.com/hitzhangjie/gitbook/book"
)

// D2 support is an experimental, opt-in feature.
//
// It is enabled through book.json:
//
//	{
//	  "pluginsConfig": {
//	    "d2": {
//	      "enabled": true,
//	      "layout": "dagre",        // optional: dagre | elk | tala
//	      "theme": "default",       // optional: theme name or numeric id
//	      "pad": 16,                // optional: pixels around the diagram (D2 default is 100)
//	      "timeout": "15s"
//	    }
//	  }
//	}
//
// or by adding "d2" to the "plugins" list. Environment variables
// GITBOOK_D2_ENABLED, GITBOOK_D2_LAYOUT, GITBOOK_D2_THEME, GITBOOK_D2_PAD and
// GITBOOK_D2_TIMEOUT override the configuration file.
//
// Rendering happens in-process through the D2 Go library (d2lib); no d2
// binary or external service is required. When rendering fails for any
// reason, the original code block is shown so the build never fails and
// readers can still copy the diagram source.

const (
	defaultD2Timeout = 15 * time.Second
	// D2's own default padding is 100px on every side, which dominates small
	// diagrams when embedded in a book page. Use a tighter default; users can
	// still set "pad": 100 (or 0) explicitly.
	defaultD2Pad = 16
)

type d2Options struct {
	enabled bool
	layout  string
	theme   string
	pad     int
	timeout time.Duration
}

func d2OptionsFromConfig(cfg *book.Config) d2Options {
	opts := d2Options{
		pad:     defaultD2Pad,
		timeout: defaultD2Timeout,
	}

	if cfg != nil {
		for _, plugin := range cfg.Plugins {
			if strings.EqualFold(strings.TrimSpace(plugin), "d2") {
				opts.enabled = true
			}
		}
		if raw, ok := cfg.PluginsConfig["d2"]; ok {
			if m, ok := raw.(map[string]interface{}); ok {
				if v, ok := m["enabled"].(bool); ok {
					opts.enabled = v
				}
				if v, ok := m["layout"].(string); ok && strings.TrimSpace(v) != "" {
					opts.layout = strings.ToLower(strings.TrimSpace(v))
				}
				if v, ok := m["theme"]; ok {
					if s := d2ThemeValueToString(v); s != "" {
						opts.theme = s
					}
				}
				if v, ok := m["pad"]; ok {
					if n, ok := parseD2Pad(v); ok {
						opts.pad = n
					}
				}
				if v, ok := m["timeout"]; ok {
					if d, ok := parsePositiveDuration(v); ok {
						opts.timeout = d
					}
				}
			}
		}
	}

	if v := strings.TrimSpace(os.Getenv("GITBOOK_D2_ENABLED")); v != "" {
		opts.enabled = v == "1" || strings.EqualFold(v, "true") || strings.EqualFold(v, "yes") || strings.EqualFold(v, "on")
	}
	if v := strings.TrimSpace(os.Getenv("GITBOOK_D2_LAYOUT")); v != "" {
		opts.layout = strings.ToLower(v)
	}
	if v := strings.TrimSpace(os.Getenv("GITBOOK_D2_THEME")); v != "" {
		opts.theme = v
	}
	if v := strings.TrimSpace(os.Getenv("GITBOOK_D2_PAD")); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n >= 0 {
			opts.pad = n
		}
	}
	if v := strings.TrimSpace(os.Getenv("GITBOOK_D2_TIMEOUT")); v != "" {
		if d, err := time.ParseDuration(v); err == nil && d > 0 {
			opts.timeout = d
		}
	}

	if opts.pad < 0 {
		opts.pad = defaultD2Pad
	}
	if opts.timeout <= 0 {
		opts.timeout = defaultD2Timeout
	}
	return opts
}

func parseD2Pad(v interface{}) (int, bool) {
	switch t := v.(type) {
	case float64:
		if t >= 0 && t == float64(int64(t)) {
			return int(t), true
		}
	case int:
		if t >= 0 {
			return t, true
		}
	case int64:
		if t >= 0 {
			return int(t), true
		}
	case string:
		if n, err := strconv.Atoi(strings.TrimSpace(t)); err == nil && n >= 0 {
			return n, true
		}
	}
	return 0, false
}

func d2ThemeValueToString(v interface{}) string {
	switch t := v.(type) {
	case string:
		return strings.TrimSpace(t)
	case float64:
		return strconv.FormatInt(int64(t), 10)
	case int:
		return strconv.Itoa(t)
	case int64:
		return strconv.FormatInt(t, 10)
	}
	return ""
}

type d2Renderer struct {
	opts      d2Options
	outputDir string

	mu    sync.Mutex
	cache map[string][]byte
}

func newD2Renderer(opts d2Options, outputDir string) *d2Renderer {
	return &d2Renderer{
		opts:      opts,
		outputDir: outputDir,
		cache:     make(map[string][]byte),
	}
}

var d2FenceHTML = regexp.MustCompile(`(?s)<pre><code class="language-(d2|d2lang)">(.*?)</code></pre>\n?`)

// renderDiagramHTML replaces D2 code blocks in rendered HTML with their
// rendered SVG, or with the original source when rendering fails.
func (r *d2Renderer) renderDiagramHTML(rendered, pagePath string) string {
	if r == nil || !r.opts.enabled {
		return rendered
	}
	return d2FenceHTML.ReplaceAllStringFunc(rendered, func(block string) string {
		m := d2FenceHTML.FindStringSubmatch(block)
		if len(m) < 3 {
			return block
		}
		lang := m[1]
		source := htmlstd.UnescapeString(m[2])

		svg, err := r.render(source)
		if err != nil {
			log.Printf("d2: 渲染失败，已回退为源码显示: %v", err)
			return d2FallbackHTML(lang, source)
		}

		url, err := r.writeSVG(svg, source, pagePath)
		if err != nil {
			log.Printf("d2: 写入 SVG 失败，已回退为源码显示: %v", err)
			return d2FallbackHTML(lang, source)
		}
		return d2SuccessHTML(lang, source, url)
	})
}

func d2SuccessHTML(lang, source, url string) string {
	escapedSource := htmlstd.EscapeString(source)
	escapedURL := htmlstd.EscapeString(url)
	return fmt.Sprintf(`<figure class="d2-block">
<div class="d2-diagram">
<button type="button" class="d2-source-toggle" aria-expanded="false" title="查看 D2 源码">查看源码</button>
<img src="%s" alt="D2 diagram" loading="lazy">
</div>
<div class="d2-source-panel" hidden>
<div class="d2-source-header"><span>D2 源码</span><button type="button" class="d2-copy">复制</button></div>
<pre><code class="language-%s">%s</code></pre>
</div>
</figure>
`, escapedURL, lang, escapedSource)
}

func d2FallbackHTML(lang, source string) string {
	escapedSource := htmlstd.EscapeString(source)
	return fmt.Sprintf(`<div class="d2-block d2-fallback">
<div class="d2-toolbar"><span class="d2-fallback-note">D2 渲染失败，已显示源码</span><button type="button" class="d2-copy">复制源码</button></div>
<pre><code class="language-%s">%s</code></pre>
</div>
`, lang, escapedSource)
}

func (r *d2Renderer) render(source string) ([]byte, error) {
	key := r.renderKey(source)

	r.mu.Lock()
	if data, ok := r.cache[key]; ok {
		r.mu.Unlock()
		return data, nil
	}
	r.mu.Unlock()

	themeID, err := resolveD2ThemeID(r.opts.theme)
	if err != nil {
		return nil, err
	}

	ctx, cancel := context.WithTimeout(context.Background(), r.opts.timeout)
	defer cancel()

	pad := int64(r.opts.pad)
	compileOpts := &d2lib.CompileOptions{
		Logger:         slog.New(slog.NewTextHandler(io.Discard, nil)),
		Layout:         d2LayoutOption(r.opts.layout),
		LayoutResolver: d2LayoutResolver,
		RouterResolver: d2RouterResolver,
		ThemeID:        themeID,
		Pad:            &pad,
	}

	diagram, _, err := d2lib.Compile(ctx, source, compileOpts)
	if err != nil {
		return nil, err
	}
	if diagram == nil {
		return nil, errors.New("d2 produced no diagram")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	// D2 leaves width/height unset on the root <svg> by default ("fit to
	// screen"). Inside an <img> that makes browsers stretch the diagram to the
	// container width, which blows up small, tall diagrams. Scale 1 exports the
	// natural pixel dimensions so the image keeps its intended size and the CSS
	// max-width rule can still shrink it responsively.
	scale := 1.0
	data, err := d2svg.RenderContext(ctx, diagram, &d2svg.RenderOpts{Scale: &scale})
	if err != nil {
		return nil, err
	}
	out, err := validateD2Output(data)
	if err != nil {
		return nil, err
	}

	r.mu.Lock()
	r.cache[key] = out
	r.mu.Unlock()
	return out, nil
}

func (r *d2Renderer) renderKey(source string) string {
	h := sha256.New()
	h.Write([]byte(source))
	h.Write([]byte("\x00layout=" + r.opts.layout))
	h.Write([]byte("\x00theme=" + r.opts.theme))
	h.Write([]byte(fmt.Sprintf("\x00pad=%d", r.opts.pad)))
	return hex.EncodeToString(h.Sum(nil))
}

func (r *d2Renderer) writeSVG(svg []byte, source, pagePath string) (string, error) {
	name := r.renderKey(source)[:24] + ".svg"
	relSVG := filepath.Join("static", "d2", name)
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

func d2LayoutOption(configured string) *string {
	v := strings.ToLower(strings.TrimSpace(configured))
	if v == "" {
		return nil
	}
	return &v
}

func d2LayoutResolver(engine string) (d2graph.LayoutGraph, error) {
	switch strings.ToLower(strings.TrimSpace(engine)) {
	case "dagre":
		return d2dagrelayout.DefaultLayout, nil
	case "elk":
		return d2elklayout.DefaultLayout, nil
	case "tala":
		return d2talalayout.DefaultLayout, nil
	default:
		return nil, fmt.Errorf("unsupported d2 layout %q (expected dagre, elk or tala)", engine)
	}
}

func d2RouterResolver(engine string) (d2graph.RouteEdges, error) {
	if strings.EqualFold(strings.TrimSpace(engine), "tala") {
		return d2talalayout.RouteEdges, nil
	}
	return nil, nil
}

func resolveD2ThemeID(value string) (*int64, error) {
	v := strings.TrimSpace(value)
	if v == "" {
		return nil, nil
	}
	if normalizeD2Name(v) == "default" {
		id := d2themescatalog.NeutralDefault.ID
		return &id, nil
	}
	theme, err := d2themescatalog.Resolve(v)
	if err != nil {
		return nil, err
	}
	id := theme.ID
	return &id, nil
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

func validateD2Output(data []byte) ([]byte, error) {
	if len(data) == 0 {
		return nil, errors.New("empty d2 output")
	}
	out := normalizeSVG(data)
	if out == nil {
		return nil, errors.New("d2 output is not an SVG")
	}
	return out, nil
}
