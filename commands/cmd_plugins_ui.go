package commands

import (
	"encoding/json"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/hitzhangjie/gitbook/book"
	"github.com/hitzhangjie/gitbook/plugins"
)

const (
	uiMinWidth  = 70
	uiMinHeight = 12
)

type uiFocus int

const (
	focusPlugins uiFocus = iota
	focusOptions
)

type uiMode int

const (
	modeNormal uiMode = iota
	modeSelect
	modeEdit
)

type pluginUI struct {
	configPath string
	doc        map[string]interface{}

	pluginIdx int
	focus     uiFocus
	optionIdx int

	mode          uiMode
	selectOption  plugins.Option
	selectKeys    []string
	selectIdx     int
	editOption    plugins.Option
	editBuf       []rune
	status        string
	statusIsError bool
}

func newPluginUI(configPath string, doc map[string]interface{}) *pluginUI {
	return &pluginUI{
		configPath: configPath,
		doc:        doc,
	}
}

func runPluginsUI(bookDir string) error {
	configPath, err := resolveBookConfigPath(bookDir)
	if err != nil {
		return err
	}
	doc, err := book.LoadRawConfig(configPath)
	if err != nil {
		return err
	}

	sess, err := startTerminal()
	if err != nil {
		return err
	}
	defer sess.close()

	ui := newPluginUI(configPath, doc)
	bytesCh := startByteReader()

	width, height := terminalSize()
	if err := ui.renderTo(os.Stdout, width, height); err != nil {
		return err
	}

	for {
		key := readUIKey(bytesCh)
		if ui.handleKey(key) {
			return nil
		}
		width, height = terminalSize()
		if err := ui.renderTo(os.Stdout, width, height); err != nil {
			return err
		}
	}
}

func (ui *pluginUI) currentPlugin() plugins.Plugin {
	all := plugins.All()
	if len(all) == 0 {
		return plugins.Plugin{}
	}
	idx := ui.pluginIdx
	if idx < 0 {
		idx = 0
	}
	if idx >= len(all) {
		idx = len(all) - 1
	}
	return all[idx]
}

func (ui *pluginUI) currentOption() plugins.Option {
	opts := ui.currentPlugin().Options
	if len(opts) == 0 {
		return plugins.Option{}
	}
	idx := ui.optionIdx
	if idx < 0 {
		idx = 0
	}
	if idx >= len(opts) {
		idx = len(opts) - 1
	}
	return opts[idx]
}

func (ui *pluginUI) optionValue(p plugins.Plugin, opt plugins.Option) interface{} {
	if opt.Name == "enabled" {
		enabled, err := pluginEnabled(ui.doc, p)
		if err == nil {
			return enabled
		}
		return false
	}
	if m, err := pluginConfigMap(ui.doc, p.Name); err == nil && m != nil {
		if v, ok := m[opt.Name]; ok {
			return v
		}
	}
	return opt.Default
}

func (ui *pluginUI) setStatus(msg string, isError bool) {
	ui.status = msg
	ui.statusIsError = isError
}

func (ui *pluginUI) save() {
	if err := book.SaveRawConfig(ui.configPath, ui.doc); err != nil {
		ui.setStatus("保存失败: "+err.Error(), true)
		return
	}
	ui.setStatus("已保存 book.json", false)
}

func (ui *pluginUI) applyOptionValue(p plugins.Plugin, opt plugins.Option, value interface{}) {
	if opt.Name == "enabled" {
		enabled, ok := value.(bool)
		if !ok {
			ui.setStatus("enabled 必须是布尔值", true)
			return
		}
		var err error
		if enabled {
			err = enablePlugin(ui.doc, p)
		} else {
			err = disablePlugin(ui.doc, p)
		}
		if err != nil {
			ui.setStatus(err.Error(), true)
			return
		}
		ui.save()
		return
	}

	if err := opt.Validate(value); err != nil {
		ui.setStatus(err.Error(), true)
		return
	}
	configured, err := ensurePluginConfigMap(ui.doc, p.Name)
	if err != nil {
		ui.setStatus(err.Error(), true)
		return
	}
	configured[opt.Name] = value
	ui.save()
}

func (ui *pluginUI) togglePlugin(p plugins.Plugin) {
	enabled, err := pluginEnabled(ui.doc, p)
	if err != nil {
		ui.setStatus(err.Error(), true)
		return
	}
	if enabled {
		err = disablePlugin(ui.doc, p)
	} else {
		err = enablePlugin(ui.doc, p)
	}
	if err != nil {
		ui.setStatus(err.Error(), true)
		return
	}
	ui.save()
}

func (ui *pluginUI) movePlugin(delta int) {
	all := plugins.All()
	if len(all) == 0 {
		return
	}
	next := ui.pluginIdx + delta
	if next < 0 {
		next = 0
	}
	if next >= len(all) {
		next = len(all) - 1
	}
	if next != ui.pluginIdx {
		ui.pluginIdx = next
		ui.optionIdx = 0
	}
}

func (ui *pluginUI) moveOption(delta int) {
	opts := ui.currentPlugin().Options
	if len(opts) == 0 {
		return
	}
	next := ui.optionIdx + delta
	if next < 0 {
		next = 0
	}
	if next >= len(opts) {
		next = len(opts) - 1
	}
	ui.optionIdx = next
}

func (ui *pluginUI) activateOption(p plugins.Plugin, opt plugins.Option) {
	switch opt.Kind {
	case plugins.KindBool:
		current, _ := ui.optionValue(p, opt).(bool)
		ui.applyOptionValue(p, opt, !current)
	case plugins.KindEnum:
		ui.openSelect(p, opt)
	case plugins.KindString:
		if len(opt.Choices) > 0 {
			ui.openSelect(p, opt)
			return
		}
		ui.startEdit(p, opt)
	default:
		ui.startEdit(p, opt)
	}
}

func (ui *pluginUI) openSelect(p plugins.Plugin, opt plugins.Option) {
	current := valueString(ui.optionValue(p, opt))
	choices := choicesForOption(opt, current)
	if len(choices) == 0 {
		return
	}
	idx := findChoiceIndex(choices, current)
	if idx < 0 {
		idx = 0
	}
	ui.mode = modeSelect
	ui.selectOption = opt
	ui.selectKeys = choices
	ui.selectIdx = idx
}

func (ui *pluginUI) startEdit(p plugins.Plugin, opt plugins.Option) {
	raw := valueString(ui.optionValue(p, opt))
	if opt.Kind == plugins.KindDuration {
		raw = durationDisplay(ui.optionValue(p, opt), opt)
	}
	ui.mode = modeEdit
	ui.editOption = opt
	ui.editBuf = []rune(raw)
}

func (ui *pluginUI) adjustOption(p plugins.Plugin, opt plugins.Option, delta int) {
	switch opt.Kind {
	case plugins.KindBool:
		current, _ := ui.optionValue(p, opt).(bool)
		target := delta > 0
		if target != current {
			ui.applyOptionValue(p, opt, target)
		}
	case plugins.KindEnum:
		ui.cycleChoice(p, opt, delta)
	case plugins.KindString:
		if len(opt.Choices) > 0 {
			ui.cycleChoice(p, opt, delta)
		}
	case plugins.KindInt:
		cur, ok := configIntValue(ui.optionValue(p, opt))
		if !ok {
			cur, _ = configIntValue(opt.Default)
		}
		min, max, step := sliderRange(opt, cur)
		next := cur + delta*step
		if next < min {
			next = min
		}
		if next > max {
			next = max
		}
		if next != cur {
			ui.applyOptionValue(p, opt, next)
		}
	case plugins.KindDuration:
		cur, ok := durationSeconds(ui.optionValue(p, opt))
		if !ok {
			cur, _ = durationSeconds(opt.Default)
		}
		min, max, step := sliderRange(opt, cur)
		if min < 1 {
			min = 1
		}
		next := cur + delta*step
		if next < min {
			next = min
		}
		if next > max {
			next = max
		}
		if next != cur {
			ui.applyOptionValue(p, opt, fmt.Sprintf("%ds", next))
		}
	}
}

func (ui *pluginUI) cycleChoice(p plugins.Plugin, opt plugins.Option, delta int) {
	current := valueString(ui.optionValue(p, opt))
	choices := choicesForOption(opt, current)
	if len(choices) == 0 {
		return
	}
	idx := findChoiceIndex(choices, current)
	if idx < 0 {
		idx = 0
	}
	idx = (idx + delta) % len(choices)
	if idx < 0 {
		idx += len(choices)
	}
	chosen := choices[idx]
	if chosen == current {
		return
	}
	value, err := opt.Parse(chosen)
	if err != nil {
		ui.setStatus(err.Error(), true)
		return
	}
	ui.applyOptionValue(p, opt, value)
}

func (ui *pluginUI) handleKey(key uiKey) bool {
	if key.kind == keyCtrlC {
		return true
	}
	switch ui.mode {
	case modeSelect:
		ui.handleSelectKey(key)
		return false
	case modeEdit:
		ui.handleEditKey(key)
		return false
	}
	return ui.handleNormalKey(key)
}

func (ui *pluginUI) handleNormalKey(key uiKey) bool {
	if key.kind == keyRune && key.r == 'q' {
		return true
	}

	if ui.focus == focusPlugins {
		switch key.kind {
		case keyUp:
			ui.movePlugin(-1)
		case keyDown:
			ui.movePlugin(1)
		case keyEnter, keyTab, keyRight:
			ui.focus = focusOptions
			ui.optionIdx = 0
		case keyRune:
			if key.r == ' ' {
				ui.togglePlugin(ui.currentPlugin())
			}
		}
		return false
	}

	p := ui.currentPlugin()
	if len(p.Options) == 0 {
		ui.focus = focusPlugins
		return false
	}
	opt := ui.currentOption()

	if key.kind == keyRune {
		if key.r == ' ' {
			ui.activateOption(p, opt)
		}
		return false
	}

	switch key.kind {
	case keyUp:
		ui.moveOption(-1)
	case keyDown:
		ui.moveOption(1)
	case keyLeft:
		ui.adjustOption(p, opt, -1)
	case keyRight:
		ui.adjustOption(p, opt, 1)
	case keyEnter:
		ui.activateOption(p, opt)
	case keyEsc, keyTab:
		ui.focus = focusPlugins
	}
	return false
}

func (ui *pluginUI) handleSelectKey(key uiKey) {
	switch key.kind {
	case keyUp:
		ui.moveSelect(-1)
	case keyDown:
		ui.moveSelect(1)
	case keyPgUp:
		ui.moveSelect(-5)
	case keyPgDn:
		ui.moveSelect(5)
	case keyEnter:
		p := ui.currentPlugin()
		chosen := ui.selectKeys[ui.selectIdx]
		value, err := ui.selectOption.Parse(chosen)
		if err != nil {
			ui.setStatus(err.Error(), true)
			ui.mode = modeNormal
			return
		}
		ui.applyOptionValue(p, ui.selectOption, value)
		ui.mode = modeNormal
	case keyEsc, keyTab:
		ui.mode = modeNormal
	}
}

func (ui *pluginUI) moveSelect(delta int) {
	if len(ui.selectKeys) == 0 {
		return
	}
	next := (ui.selectIdx + delta) % len(ui.selectKeys)
	if next < 0 {
		next += len(ui.selectKeys)
	}
	ui.selectIdx = next
}

func (ui *pluginUI) handleEditKey(key uiKey) {
	switch key.kind {
	case keyRune:
		if key.r >= 0x20 && key.r != 0x7f {
			ui.editBuf = append(ui.editBuf, key.r)
		}
	case keyBackspace:
		if len(ui.editBuf) > 0 {
			ui.editBuf = ui.editBuf[:len(ui.editBuf)-1]
		}
	case keyCtrlU:
		ui.editBuf = nil
	case keyEnter:
		p := ui.currentPlugin()
		value, err := ui.editOption.Parse(string(ui.editBuf))
		if err != nil {
			ui.setStatus(err.Error(), true)
			return
		}
		ui.applyOptionValue(p, ui.editOption, value)
		ui.mode = modeNormal
	case keyEsc, keyTab:
		ui.mode = modeNormal
	}
}

func (ui *pluginUI) renderTo(w io.Writer, width, height int) error {
	lines := ui.viewLines(width, height)
	var sb strings.Builder
	sb.WriteString("\x1b[H")
	for i, line := range lines {
		if i > 0 {
			sb.WriteString("\r\n")
		}
		sb.WriteString("\x1b[2K")
		sb.WriteString(line)
	}
	sb.WriteString("\x1b[J")
	_, err := io.WriteString(w, sb.String())
	return err
}

func (ui *pluginUI) viewLines(width, height int) []string {
	if width < uiMinWidth || height < uiMinHeight {
		lines := make([]string, maxInt(height, 1))
		msg := fmt.Sprintf("终端窗口太小（当前 %dx%d，至少需要 %dx%d），请放大窗口", width, height, uiMinWidth, uiMinHeight)
		lineIdx := height / 2
		if lineIdx >= len(lines) {
			lineIdx = len(lines) - 1
		}
		if lineIdx >= 0 && width > 0 {
			lines[lineIdx] = padDisplay(msg, width)
		}
		return lines
	}

	bodyHeight := height - 5
	if bodyHeight < 1 {
		bodyHeight = 1
	}
	leftW := width / 3
	if leftW < 22 {
		leftW = 22
	}
	if leftW > 32 {
		leftW = 32
	}
	rightW := width - leftW - 1
	if rightW < 20 {
		rightW = 20
		if leftW = width - rightW - 1; leftW < 10 {
			leftW = 10
			rightW = width - leftW - 1
		}
	}

	lines := make([]string, 0, height)
	lines = append(lines, ui.headerLine(width))
	lines = append(lines, ansiStyle(ansiGray, strings.Repeat("─", width)))
	for row := 0; row < bodyHeight; row++ {
		left := ui.leftCell(row, leftW)
		right := ui.rightCell(row, rightW, bodyHeight)
		lines = append(lines, left+ansiStyle(ansiGray, "│")+right)
	}
	lines = append(lines, ansiStyle(ansiGray, strings.Repeat("─", width)))
	lines = append(lines, ui.descriptionLine(width))
	lines = append(lines, ui.hintsLine(width))

	if len(lines) > height {
		lines = lines[:height]
	}
	for len(lines) < height {
		lines = append(lines, "")
	}
	return lines
}

func (ui *pluginUI) headerLine(width int) string {
	title := " GitBook 插件配置  " + singleLine(filepath.Dir(ui.configPath))
	status := ""
	if ui.status != "" {
		status = " " + singleLine(ui.status) + " "
	}
	status = truncateDisplay(status, width)
	if displayWidth(status) > width {
		status = ""
	}
	leftW := width - displayWidth(status)
	if leftW < 0 {
		leftW = 0
	}
	left := padDisplay(title, leftW)
	styledLeft := ansiStyle(ansiBold+ansiReverse, left)
	if status == "" {
		return styledLeft
	}
	style := ansiGreen + ansiBold
	if ui.statusIsError {
		style = ansiRed + ansiBold
	}
	return styledLeft + ansiStyle(style, status)
}

func (ui *pluginUI) leftCell(row, width int) string {
	if row == 0 {
		return ansiStyle(ansiBold+ansiDim, padDisplay(" 插件", width))
	}
	if row == 1 {
		return strings.Repeat(" ", width)
	}
	idx := row - 2
	all := plugins.All()
	if idx < 0 || idx >= len(all) {
		return strings.Repeat(" ", width)
	}
	p := all[idx]
	enabled, _ := pluginEnabled(ui.doc, p)
	selected := idx == ui.pluginIdx
	marker := "  "
	if selected {
		marker = "▸ "
	}
	box := "[ ]"
	if enabled {
		box = "[●]"
	}
	text := padDisplay(singleLine(fmt.Sprintf("%s%s %s", marker, box, p.Name)), width)
	switch {
	case selected && ui.focus == focusPlugins:
		return ansiStyle(ansiReverse+ansiBold, text)
	case selected:
		return ansiStyle(ansiBold+ansiCyan, text)
	case enabled:
		return ansiStyle(ansiGreen, text)
	default:
		return ansiStyle(ansiDim, text)
	}
}

func (ui *pluginUI) rightCell(row, width, bodyHeight int) string {
	if ui.mode == modeSelect {
		return ui.rightSelectCell(row, width, bodyHeight)
	}

	p := ui.currentPlugin()
	if row == 0 {
		title := fmt.Sprintf(" %s — %s", p.Name, p.Description)
		return ansiStyle(ansiBold, padDisplay(singleLine(title), width))
	}
	if row == 1 {
		return strings.Repeat(" ", width)
	}
	idx := row - 2
	if idx < 0 || idx >= len(p.Options) {
		return strings.Repeat(" ", width)
	}

	opt := p.Options[idx]
	selected := idx == ui.optionIdx && ui.focus == focusOptions
	editing := ui.mode == modeEdit && opt.Name == ui.editOption.Name
	value := ui.optionValue(p, opt)

	prefix := "  "
	if selected {
		prefix = "▸ "
	}
	label := padDisplay(fmt.Sprintf("%s%-10s", prefix, opt.Name), 12)
	widgetW := width - 12
	if widgetW < 4 {
		widgetW = 4
	}
	line := padDisplay(label+singleLine(ui.renderWidget(opt, value, editing, widgetW)), width)

	switch {
	case selected:
		return ansiStyle(ansiReverse+ansiBold, line)
	case editing:
		return ansiStyle(ansiBold+ansiCyan, line)
	default:
		return line
	}
}

func (ui *pluginUI) renderWidget(opt plugins.Option, value interface{}, editing bool, width int) string {
	if editing {
		raw := "[" + string(ui.editBuf) + "█]"
		return padDisplay(truncateLeftDisplay(raw, width), width)
	}
	switch {
	case opt.Kind == plugins.KindEnum || (opt.Kind == plugins.KindString && len(opt.Choices) > 0):
		current := valueString(value)
		choices := choicesForOption(opt, current)
		idx := findChoiceIndex(choices, current)
		if idx < 0 {
			idx = 0
		}
		text := fmt.Sprintf("◀ %s ▶  (%d/%d)", current, idx+1, len(choices))
		return padDisplay(text, width)
	case opt.Kind == plugins.KindBool:
		enabled, _ := value.(bool)
		text := "[ 关闭 ]"
		if enabled {
			text = "[ 开启 ]"
		}
		return padDisplay(text, width)
	case opt.Kind == plugins.KindInt:
		cur, ok := configIntValue(value)
		if !ok {
			cur, _ = configIntValue(opt.Default)
		}
		min, max, _ := sliderRange(opt, cur)
		barWidth := minInt(16, width-8)
		if barWidth < 4 {
			barWidth = 4
		}
		text := fmt.Sprintf("[%s] %d", sliderBar(cur, min, max, barWidth), cur)
		return padDisplay(text, width)
	case opt.Kind == plugins.KindDuration:
		cur, ok := durationSeconds(value)
		if !ok {
			cur, _ = durationSeconds(opt.Default)
		}
		min, max, _ := sliderRange(opt, cur)
		if min < 1 {
			min = 1
		}
		barWidth := minInt(16, width-8)
		if barWidth < 4 {
			barWidth = 4
		}
		text := fmt.Sprintf("[%s] %s", sliderBar(cur, min, max, barWidth), durationDisplay(value, opt))
		return padDisplay(text, width)
	case opt.Kind == plugins.KindString:
		cur := valueString(value)
		if cur == "" {
			cur = "(未设置)"
		}
		return padDisplay("✎ "+cur, width)
	default:
		return padDisplay(valueString(value), width)
	}
}

func (ui *pluginUI) rightSelectCell(row, width, bodyHeight int) string {
	if row == 0 {
		title := fmt.Sprintf(" ▼ 选择 %s  (%d/%d)", ui.selectOption.Name, ui.selectIdx+1, len(ui.selectKeys))
		return ansiStyle(ansiBold+ansiCyan, padDisplay(singleLine(title), width))
	}
	if row == 1 {
		return strings.Repeat(" ", width)
	}

	available := bodyHeight - 2
	if available < 1 {
		available = 1
	}
	windowStart := 0
	if len(ui.selectKeys) > available {
		if ui.selectIdx >= available {
			windowStart = ui.selectIdx - available + 1
		}
		if windowStart > len(ui.selectKeys)-available {
			windowStart = len(ui.selectKeys) - available
		}
	}

	idxInWindow := row - 2
	choiceIdx := windowStart + idxInWindow
	if idxInWindow < 0 || idxInWindow >= available || choiceIdx < 0 || choiceIdx >= len(ui.selectKeys) {
		return strings.Repeat(" ", width)
	}

	marker := "  "
	if choiceIdx == ui.selectIdx {
		marker = "▸ "
	}
	text := padDisplay(singleLine(fmt.Sprintf(" %s%s", marker, ui.selectKeys[choiceIdx])), width)
	if choiceIdx == ui.selectIdx {
		return ansiStyle(ansiReverse+ansiBold, text)
	}
	return text
}

func (ui *pluginUI) descriptionLine(width int) string {
	text := ""
	switch {
	case ui.mode == modeEdit && ui.editOption.Name != "":
		text = fmt.Sprintf("编辑 %s：输入新值后按 Enter 保存，Esc 取消", ui.editOption.Name)
	case ui.mode == modeSelect && ui.selectOption.Name != "":
		text = fmt.Sprintf("%s — %s", ui.selectOption.Name, ui.selectOption.Description)
	case ui.focus == focusOptions:
		opt := ui.currentOption()
		if opt.Name != "" {
			text = fmt.Sprintf("%s — %s", opt.Name, opt.Description)
		}
	default:
		p := ui.currentPlugin()
		if p.Name != "" {
			text = fmt.Sprintf("%s — %s", p.Name, p.Description)
		}
	}
	return ansiStyle(ansiCyan, padDisplay(singleLine(" "+text), width))
}

func (ui *pluginUI) hintsLine(width int) string {
	var hints string
	switch ui.mode {
	case modeSelect:
		hints = " ↑/↓ 选择  Enter 确认  Esc 取消"
	case modeEdit:
		hints = " 输入文字  Backspace 删除  Ctrl+U 清空  Enter 确认  Esc 取消"
	default:
		if ui.focus == focusPlugins {
			hints = " ↑/↓ 选择插件  Space 启用/禁用  Enter 进入配置  q 退出"
		} else {
			hints = " ↑/↓ 选择配置项  ←/→ 调整  Enter 选择/输入  Space 切换  Esc 返回  q 退出"
		}
	}
	return ansiStyle(ansiDim, padDisplay(hints, width))
}

func choicesForOption(opt plugins.Option, current string) []string {
	if len(opt.Choices) == 0 {
		return nil
	}
	choices := append([]string(nil), opt.Choices...)
	if strings.TrimSpace(current) == "" {
		return choices
	}
	if findChoiceIndex(choices, current) >= 0 {
		return choices
	}
	return append([]string{current}, choices...)
}

func findChoiceIndex(choices []string, current string) int {
	cur := strings.TrimSpace(current)
	for i, choice := range choices {
		if choice == cur {
			return i
		}
	}
	for i, choice := range choices {
		if strings.EqualFold(choice, cur) {
			return i
		}
	}
	normCur := normalizeChoiceName(cur)
	for i, choice := range choices {
		if normalizeChoiceName(choice) == normCur {
			return i
		}
	}
	return -1
}

func normalizeChoiceName(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	s = strings.ReplaceAll(s, "-", " ")
	return strings.Join(strings.Fields(s), " ")
}

func valueString(value interface{}) string {
	switch v := value.(type) {
	case string:
		return v
	case json.Number:
		return v.String()
	case bool:
		if v {
			return "true"
		}
		return "false"
	case int:
		return strconv.Itoa(v)
	case int64:
		return strconv.FormatInt(v, 10)
	case float64:
		if v == math.Trunc(v) {
			return strconv.FormatInt(int64(v), 10)
		}
		return strconv.FormatFloat(v, 'f', -1, 64)
	case nil:
		return ""
	default:
		return fmt.Sprint(v)
	}
}

func configIntValue(value interface{}) (int, bool) {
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
	case string:
		if n, err := strconv.Atoi(strings.TrimSpace(v)); err == nil {
			return n, true
		}
	}
	return 0, false
}

func durationSeconds(value interface{}) (int, bool) {
	switch v := value.(type) {
	case string:
		d, err := time.ParseDuration(strings.TrimSpace(v))
		if err != nil {
			return 0, false
		}
		secs := int(math.Round(d.Seconds()))
		if secs < 1 {
			secs = 1
		}
		return secs, true
	case json.Number:
		f, err := v.Float64()
		if err != nil {
			return 0, false
		}
		secs := int(math.Round(f))
		if secs < 1 {
			secs = 1
		}
		return secs, true
	case float64:
		secs := int(math.Round(v))
		if secs < 1 {
			secs = 1
		}
		return secs, true
	case int:
		if v < 1 {
			v = 1
		}
		return v, true
	case int64:
		secs := int(v)
		if secs < 1 {
			secs = 1
		}
		return secs, true
	}
	return 0, false
}

func durationDisplay(value interface{}, opt plugins.Option) string {
	if s, ok := value.(string); ok {
		return s
	}
	if secs, ok := durationSeconds(value); ok {
		return fmt.Sprintf("%ds", secs)
	}
	return valueString(value)
}

func sliderRange(opt plugins.Option, current int) (min, max, step int) {
	min = opt.Min
	if min < 0 {
		min = 0
	}
	max = opt.Max
	if max <= min {
		max = min + 100
	}
	if current > max {
		max = current
	}
	step = opt.Step
	if step <= 0 {
		step = 1
	}
	return min, max, step
}

func sliderBar(value, min, max, width int) string {
	if width < 4 {
		width = 4
	}
	if max <= min {
		max = min + 1
	}
	if value < min {
		value = min
	}
	if value > max {
		value = max
	}
	filled := int(math.Round(float64(value-min) / float64(max-min) * float64(width)))
	if filled < 0 {
		filled = 0
	}
	if filled > width {
		filled = width
	}
	return strings.Repeat("█", filled) + strings.Repeat("░", width-filled)
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
