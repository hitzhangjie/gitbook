package commands

import (
	"bufio"
	"fmt"
	"os"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"golang.org/x/term"
)

const (
	ansiReset   = "\x1b[0m"
	ansiBold    = "\x1b[1m"
	ansiDim     = "\x1b[2m"
	ansiReverse = "\x1b[7m"
	ansiRed     = "\x1b[31m"
	ansiGreen   = "\x1b[32m"
	ansiYellow  = "\x1b[33m"
	ansiCyan    = "\x1b[36m"
	ansiGray    = "\x1b[90m"
)

func ansiStyle(codes, s string) string {
	if s == "" || codes == "" {
		return s
	}
	return codes + s + ansiReset
}

type terminalSession struct {
	fd    int
	state *term.State
}

func startTerminal() (*terminalSession, error) {
	fd := int(os.Stdin.Fd())
	if !term.IsTerminal(fd) || !term.IsTerminal(int(os.Stdout.Fd())) {
		return nil, fmt.Errorf("interactive UI requires a terminal; use 'gitbook plugins list' or 'gitbook plugins show <name>' for non-interactive use")
	}
	state, err := term.MakeRaw(fd)
	if err != nil {
		return nil, fmt.Errorf("failed to switch terminal to raw mode: %w", err)
	}
	fmt.Print("\x1b[?1049h\x1b[?25l\x1b[2J\x1b[H")
	return &terminalSession{fd: fd, state: state}, nil
}

func (t *terminalSession) close() {
	fmt.Print(ansiReset + "\x1b[?25h\x1b[?1049l")
	_ = term.Restore(t.fd, t.state)
}

func terminalSize() (int, int) {
	w, h, err := term.GetSize(int(os.Stdout.Fd()))
	if err != nil || w <= 0 || h <= 0 {
		return 80, 24
	}
	return w, h
}

type uiKeyKind int

const (
	keyRune uiKeyKind = iota
	keyUp
	keyDown
	keyLeft
	keyRight
	keyEnter
	keyEsc
	keyTab
	keyBackspace
	keyCtrlC
	keyCtrlU
	keyHome
	keyEnd
	keyPgUp
	keyPgDn
	keyUnknown
)

type uiKey struct {
	kind uiKeyKind
	r    rune
}

func startByteReader() <-chan byte {
	ch := make(chan byte, 64)
	go func() {
		r := bufio.NewReader(os.Stdin)
		for {
			b, err := r.ReadByte()
			if err != nil {
				close(ch)
				return
			}
			ch <- b
		}
	}()
	return ch
}

func readUIKey(bytesCh <-chan byte) uiKey {
	b, ok := <-bytesCh
	if !ok {
		return uiKey{kind: keyCtrlC}
	}

	switch b {
	case 0x03:
		return uiKey{kind: keyCtrlC}
	case 0x15:
		return uiKey{kind: keyCtrlU}
	case '\r', '\n':
		return uiKey{kind: keyEnter}
	case '\t':
		return uiKey{kind: keyTab}
	case 0x7f, 0x08:
		return uiKey{kind: keyBackspace}
	case 0x1b:
		return readEscapeSequence(bytesCh)
	}

	if b < 0x20 {
		return uiKey{kind: keyUnknown}
	}
	if b < utf8.RuneSelf {
		return uiKey{kind: keyRune, r: rune(b)}
	}
	return readUTF8Key(b, bytesCh)
}

func readEscapeSequence(bytesCh <-chan byte) uiKey {
	buf := make([]byte, 0, 8)
	timer := time.NewTimer(30 * time.Millisecond)
	defer timer.Stop()

collect:
	for len(buf) < 8 {
		select {
		case nb, ok := <-bytesCh:
			if !ok {
				break collect
			}
			buf = append(buf, nb)
			if len(buf) == 1 && nb != '[' && nb != 'O' {
				break collect
			}
			if len(buf) >= 2 && (buf[0] == '[' || buf[0] == 'O') {
				last := buf[len(buf)-1]
				if last >= 0x40 && last <= 0x7e {
					break collect
				}
			}
		case <-timer.C:
			break collect
		}
	}

	if len(buf) == 0 {
		return uiKey{kind: keyEsc}
	}
	if buf[0] == '[' || buf[0] == 'O' {
		switch string(buf[1:]) {
		case "A":
			return uiKey{kind: keyUp}
		case "B":
			return uiKey{kind: keyDown}
		case "C":
			return uiKey{kind: keyRight}
		case "D":
			return uiKey{kind: keyLeft}
		case "H", "1~", "7~":
			return uiKey{kind: keyHome}
		case "F", "4~", "8~":
			return uiKey{kind: keyEnd}
		case "5~":
			return uiKey{kind: keyPgUp}
		case "6~":
			return uiKey{kind: keyPgDn}
		}
	}
	return uiKey{kind: keyEsc}
}

func readUTF8Key(first byte, bytesCh <-chan byte) uiKey {
	var need int
	switch {
	case first&0xE0 == 0xC0:
		need = 2
	case first&0xF0 == 0xE0:
		need = 3
	case first&0xF8 == 0xF0:
		need = 4
	default:
		return uiKey{kind: keyUnknown}
	}

	b := []byte{first}
	timer := time.NewTimer(30 * time.Millisecond)
	defer timer.Stop()
	for len(b) < need {
		select {
		case nb, ok := <-bytesCh:
			if !ok {
				return uiKey{kind: keyUnknown}
			}
			b = append(b, nb)
		case <-timer.C:
			return uiKey{kind: keyUnknown}
		}
	}

	r, _ := utf8.DecodeRune(b)
	if r == utf8.RuneError {
		return uiKey{kind: keyUnknown}
	}
	return uiKey{kind: keyRune, r: r}
}

func runeDisplayWidth(r rune) int {
	if r == 0 {
		return 0
	}
	if r < 32 || (r >= 0x7f && r < 0xa0) {
		return 0
	}
	if unicode.Is(unicode.Mn, r) || unicode.Is(unicode.Me, r) || unicode.Is(unicode.Cf, r) {
		return 0
	}
	switch {
	case r >= 0x1100 && r <= 0x115f,
		r >= 0x2e80 && r <= 0xa4cf,
		r >= 0xac00 && r <= 0xd7a3,
		r >= 0xf900 && r <= 0xfaff,
		r >= 0xfe10 && r <= 0xfe19,
		r >= 0xfe30 && r <= 0xfe6f,
		r >= 0xff00 && r <= 0xff60,
		r >= 0xffe0 && r <= 0xffe6,
		r >= 0x1f300 && r <= 0x1faff,
		r >= 0x20000 && r <= 0x3fffd:
		return 2
	}
	return 1
}

func displayWidth(s string) int {
	w := 0
	for _, r := range s {
		w += runeDisplayWidth(r)
	}
	return w
}

func truncateDisplay(s string, width int) string {
	if width <= 0 {
		return ""
	}
	if displayWidth(s) <= width {
		return s
	}
	var sb strings.Builder
	cur := 0
	for _, r := range s {
		rw := runeDisplayWidth(r)
		if cur+rw > width-1 {
			break
		}
		sb.WriteRune(r)
		cur += rw
	}
	sb.WriteString("…")
	return sb.String()
}

// truncateLeftDisplay keeps the tail of s, useful for long input paths while
// editing so the cursor remains visible.
func truncateLeftDisplay(s string, width int) string {
	if width <= 0 {
		return ""
	}
	if displayWidth(s) <= width {
		return s
	}
	runes := []rune(s)
	cur := 0
	start := len(runes)
	for i := len(runes) - 1; i >= 0; i-- {
		rw := runeDisplayWidth(runes[i])
		if cur+rw > width-1 {
			break
		}
		cur += rw
		start = i
	}
	return "…" + string(runes[start:])
}

func padDisplay(s string, width int) string {
	if width <= 0 {
		return ""
	}
	s = truncateDisplay(s, width)
	if diff := width - displayWidth(s); diff > 0 {
		s += strings.Repeat(" ", diff)
	}
	return s
}

func singleLine(s string) string {
	s = strings.ReplaceAll(s, "\r", " ")
	s = strings.ReplaceAll(s, "\n", " ")
	s = strings.ReplaceAll(s, "\t", " ")
	return s
}
