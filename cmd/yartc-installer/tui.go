package main

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"os"
	"strings"
	"sync"
	"time"

	"golang.org/x/term"
)

// screen is the full-screen interface of the installer. It owns the terminal
// while the installer runs: a header with the step progress, the log of what
// happened, and at the bottom the one thing that waits for the user (a menu,
// an input field or a spinner). Nothing else may write to the terminal.
type screen struct {
	ctx    context.Context
	cancel context.CancelFunc
	out    io.Writer
	keys   chan key
	color  bool
	fancy  bool // the font has braille and arrows; see setupConsole
	fd     int
	state  *term.State

	mu        sync.Mutex
	step      int
	steps     int
	stepTitle string
	log       [][]span
	scroll    int // rows scrolled back from the end of the log
	widget    widget
	spinStart time.Time
	lastSize  [2]int

	wake chan struct{}
	quit chan struct{}
	done chan struct{}
	once sync.Once
}

// widget is what the bottom of the screen shows.
type widget interface {
	rows(s *screen, width int) [][]span
	hint() string
}

// openScreen switches the terminal to raw mode and the alternate screen.
func openScreen(ctx context.Context, cancel context.CancelFunc, in io.Reader, out io.Writer, fd int, color, fancy bool) (*screen, error) {
	state, err := term.MakeRaw(fd)
	if err != nil {
		return nil, err
	}
	s := &screen{
		ctx: ctx, cancel: cancel, out: out, color: color, fancy: fancy, fd: fd, state: state,
		keys: make(chan key, 64), wake: make(chan struct{}, 1), quit: make(chan struct{}), done: make(chan struct{}),
	}
	// Alternate screen, hidden cursor, bracketed paste.
	fmt.Fprint(out, "\x1b[?1049h\x1b[?25l\x1b[?2004h")
	go s.readKeys(bufio.NewReader(in))
	go s.renderLoop()
	return s, nil
}

// close gives the terminal back and prints the log on the normal screen, so
// that passwords and commands shown during the installation stay readable.
func (s *screen) close() {
	s.once.Do(func() {
		close(s.quit)
		<-s.done
		fmt.Fprint(s.out, "\x1b[?2004l\x1b[?25h\x1b[?1049l")
		term.Restore(s.fd, s.state)
		s.mu.Lock()
		defer s.mu.Unlock()
		for _, line := range s.log {
			fmt.Fprint(s.out, encode(line, s.color)+"\r\n")
		}
	})
}

// readKeys runs until the process exits: a blocked terminal read cannot be
// interrupted. Ctrl+C cancels the installation; the second one exits at once.
func (s *screen) readKeys(in *bufio.Reader) {
	interrupts := 0
	for {
		k, err := readKey(in)
		if err != nil {
			s.cancel()
			return
		}
		switch k.name {
		case "interrupt":
			interrupts++
			if interrupts > 1 {
				s.close()
				os.Exit(130)
			}
			s.logLine(paint(true, yellow, "  Прерываю установку... Ctrl+C ещё раз — выйти сразу."))
			s.cancel()
			continue
		case "pageup", "pagedown":
			s.mu.Lock()
			page := max(s.logRows()-1, 1)
			if k.name == "pageup" {
				s.scroll += page
			} else {
				s.scroll = max(s.scroll-page, 0)
			}
			s.mu.Unlock()
			s.redraw()
			continue
		case "ignore":
			continue
		}
		select {
		case s.keys <- k:
		default: // nobody is asking; drop typing-ahead beyond the buffer
		}
	}
}

func (s *screen) redraw() {
	select {
	case s.wake <- struct{}{}:
	default:
	}
}

// renderLoop draws on demand, and also on a timer: the spinner moves, and on
// Windows there is no signal when the window is resized.
func (s *screen) renderLoop() {
	defer close(s.done)
	ticker := time.NewTicker(100 * time.Millisecond)
	defer ticker.Stop()
	s.render()
	for {
		select {
		case <-s.quit:
			return
		case <-s.wake:
			s.render()
		case <-ticker.C:
			s.mu.Lock()
			_, spinning := s.widget.(*spinWidget)
			s.mu.Unlock()
			if spinning || s.size() != s.lastSize {
				s.render()
			}
		}
	}
}

func (s *screen) size() [2]int {
	w, h, err := term.GetSize(int(os.Stdout.Fd()))
	if err != nil || w <= 0 || h <= 0 {
		return [2]int{80, 24}
	}
	return [2]int{w, h}
}

// ---------------------------------------------------------------------------
// Frame

const (
	headerRows = 3 // title, progress bar, step title
	footerGap  = 1 // separator above the widget
	hintRows   = 1
)

// logRows is the height of the log area; s.mu must be held.
func (s *screen) logRows() int {
	w, h := s.lastSize[0], s.lastSize[1]
	widgetRows := 1
	if s.widget != nil {
		widgetRows = len(s.widget.rows(s, w-1))
	}
	return max(h-headerRows-footerGap-widgetRows-hintRows-1, 0)
}

func (s *screen) render() {
	size := s.size()
	s.mu.Lock()
	s.lastSize = size
	w, h := size[0]-1, size[1] // the last column would wrap on some terminals
	var frame [][]span

	// Header.
	badge := span{"1;30;46", " YaRTC "}
	if !s.color {
		badge.style = "7"
	}
	title := []span{badge, {"1", " установка на Яндекс Станцию"}}
	if s.steps > 0 {
		counter := fmt.Sprintf("шаг %d из %d", s.step, s.steps)
		title = pad(truncate(title, max(w-len([]rune(counter))-1, 1)), w-len([]rune(counter)))
		title = append(title, span{"2", counter})
	}
	frame = append(frame, truncate(title, w))
	done := 0
	if s.steps > 0 {
		done = w * s.step / s.steps
	}
	frame = append(frame, []span{{green, strings.Repeat("━", done)}, {"2", strings.Repeat("─", max(w-done, 0))}})
	frame = append(frame, truncate([]span{{"1;36", " " + s.stepTitle}}, w))

	// Log, wrapped to the width and cut to the area.
	var widgetRows [][]span
	hint := "PgUp/PgDn — журнал · Ctrl+C — выход"
	if s.widget != nil {
		widgetRows = s.widget.rows(s, w)
		hint = s.widget.hint() + " · " + hint
	}
	if len(widgetRows) == 0 {
		widgetRows = [][]span{nil}
	}
	area := max(h-len(frame)-footerGap-len(widgetRows)-hintRows-1, 0)
	var rows [][]span
	for _, line := range s.log {
		for _, row := range wrap(line, max(w-1, 1)) {
			rows = append(rows, append([]span{{"", " "}}, row...))
		}
	}
	s.scroll = min(s.scroll, max(len(rows)-area, 0))
	end := len(rows) - s.scroll
	start := max(end-area, 0)
	frame = append(frame, nil)
	frame = append(frame, rows[start:end]...)
	for i := end - start; i < area; i++ {
		frame = append(frame, nil)
	}

	// Separator, widget and hint.
	separator := []span{{"2", strings.Repeat("─", w)}}
	if s.scroll > 0 {
		note := fmt.Sprintf("── ↓ ещё %d строк (PgDn) ", s.scroll)
		if !s.fancy {
			note = fmt.Sprintf("-- ещё %d строк ниже (PgDn) ", s.scroll)
		}
		separator = truncate([]span{{yellow, note}, {"2", strings.Repeat("─", w)}}, w)
	}
	frame = append(frame, separator)
	for _, row := range widgetRows {
		frame = append(frame, truncate(row, w))
	}
	frame = append(frame, truncate([]span{{"2", " " + hint}}, w))
	s.mu.Unlock()

	// The prompt at the bottom matters most: a short window loses the top.
	if len(frame) > h {
		frame = frame[len(frame)-h:]
	}
	var b strings.Builder
	b.WriteString("\x1b[?2026h\x1b[H")
	for i, row := range frame {
		b.WriteString(encode(row, s.color))
		b.WriteString("\x1b[K")
		if i < len(frame)-1 {
			b.WriteString("\r\n")
		}
	}
	b.WriteString("\x1b[J\x1b[?2026l")
	io.WriteString(s.out, b.String())
}

// ---------------------------------------------------------------------------
// Log and steps

func (s *screen) logLine(text string) {
	s.mu.Lock()
	for _, line := range strings.Split(text, "\n") {
		s.log = append(s.log, parseANSI(line))
	}
	s.scroll = 0
	s.mu.Unlock()
	s.redraw()
}

func (s *screen) setStep(n, total int, title string) {
	s.mu.Lock()
	s.step, s.steps, s.stepTitle = n, total, title
	s.mu.Unlock()
	s.redraw()
}

func (s *screen) setWidget(w widget) {
	s.mu.Lock()
	s.widget = w
	if _, ok := w.(*spinWidget); ok {
		s.spinStart = time.Now()
	}
	s.mu.Unlock()
	s.redraw()
}

// update changes the current widget under the lock and redraws.
func (s *screen) update(change func()) {
	s.mu.Lock()
	change()
	s.mu.Unlock()
	s.redraw()
}

// nextKey waits for a keypress or the cancellation of the installation.
func (s *screen) nextKey() (key, error) {
	select {
	case <-s.ctx.Done():
		return key{}, errInterrupted
	case k := <-s.keys:
		return k, nil
	}
}

// drain forgets keys pressed before a question appeared: a stray Enter typed
// during a long step must not answer the next question.
func (s *screen) drain() {
	for {
		select {
		case <-s.keys:
		default:
			return
		}
	}
}

// ---------------------------------------------------------------------------
// Spinner

type spinWidget struct{ text string }

func (w *spinWidget) rows(s *screen, width int) [][]span {
	frames := []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"}
	if !s.fancy {
		frames = []string{"|", "/", "-", `\`}
	}
	elapsed := time.Since(s.spinStart)
	frame := frames[int(elapsed/(100*time.Millisecond))%len(frames)]
	return [][]span{{{cyan, " " + frame + " "}, {"", w.text}, {"2", fmt.Sprintf("  %dс", int(elapsed.Seconds()))}}}
}

func (w *spinWidget) hint() string { return "подождите" }

// ---------------------------------------------------------------------------
// Menu

type menuWidget struct {
	title    string
	options  []string
	selected int
}

func (w *menuWidget) rows(s *screen, width int) [][]span {
	rows := [][]span{{{green, " ? "}, {"1", w.title}}}
	for i, option := range w.options {
		label := fmt.Sprintf("%d. %s", i+1, option)
		if i == w.selected {
			marker := " › "
			if !s.fancy {
				marker = " > "
			}
			rows = append(rows, []span{{cyan, marker}, {"1;36", label}})
		} else {
			rows = append(rows, []span{{"", "   " + label}})
		}
	}
	return rows
}

func (w *menuWidget) hint() string {
	return "↑↓ или цифра — выбор · Enter — подтвердить"
}

// step applies a key and reports whether the choice is made.
func (w *menuWidget) step(k key) bool {
	n := len(w.options)
	switch {
	case k.is("up"):
		w.selected = (w.selected + n - 1) % n
	case k.is("down"), k.is("tab"):
		w.selected = (w.selected + 1) % n
	case k.is("home"):
		w.selected = 0
	case k.is("end"):
		w.selected = n - 1
	case k.is("enter"):
		return true
	case k.name == "" && k.r >= '1' && int(k.r-'1') < n:
		w.selected = int(k.r - '1')
	}
	return false
}

func (s *screen) choose(title string, options []string) (int, error) {
	s.drain()
	w := &menuWidget{title: title, options: options}
	s.setWidget(w)
	defer s.setWidget(nil)
	for {
		k, err := s.nextKey()
		if err != nil {
			return 0, err
		}
		var chosen bool
		s.update(func() { chosen = w.step(k) })
		if chosen {
			return w.selected, nil
		}
	}
}

// ---------------------------------------------------------------------------
// Input field

type inputWidget struct {
	question string
	fallback string
	text     []rune
	cursor   int
	masked   bool
	pasting  bool
}

func (w *inputWidget) rows(s *screen, width int) [][]span {
	head := []span{{green, " ? "}, {"1", w.question}}
	if w.fallback != "" {
		head = append(head, span{"2", " [" + w.fallback + "]"})
	}
	text := w.text
	if w.masked {
		text = []rune(strings.Repeat("•", len(w.text)))
		if !s.fancy {
			text = []rune(strings.Repeat("*", len(w.text)))
		}
	}
	// Scroll horizontally so that the cursor stays visible.
	prefix := " › "
	if !s.fancy {
		prefix = " > "
	}
	room := max(width-len([]rune(prefix))-1, 1)
	start := max(w.cursor-room+1, 0)
	end := min(start+room, len(text))
	visible := text[start:end]
	at := w.cursor - start
	line := []span{{cyan, prefix}, {"", string(visible[:at])}}
	under := " "
	if at < len(visible) {
		under = string(visible[at])
	}
	line = append(line, span{"7", under})
	if at < len(visible) {
		line = append(line, span{"", string(visible[at+1:])})
	}
	return [][]span{head, line}
}

func (w *inputWidget) hint() string {
	return "Enter — подтвердить · Ctrl+U — очистить"
}

// step applies a key and reports whether the answer is complete.
func (w *inputWidget) step(k key) bool {
	switch {
	case k.is("paste-start"):
		w.pasting = true
	case k.is("paste-end"):
		w.pasting = false
	case k.is("enter"):
		// A pasted line break is not a confirmation.
		return !w.pasting
	case k.is("backspace"):
		if w.cursor > 0 {
			w.text = append(w.text[:w.cursor-1], w.text[w.cursor:]...)
			w.cursor--
		}
	case k.is("delete"):
		if w.cursor < len(w.text) {
			w.text = append(w.text[:w.cursor], w.text[w.cursor+1:]...)
		}
	case k.is("left"):
		w.cursor = max(w.cursor-1, 0)
	case k.is("right"):
		w.cursor = min(w.cursor+1, len(w.text))
	case k.is("home"):
		w.cursor = 0
	case k.is("end"):
		w.cursor = len(w.text)
	case k.is("clear"):
		w.text, w.cursor = nil, 0
	case k.name == "":
		w.text = append(w.text[:w.cursor], append([]rune{k.r}, w.text[w.cursor:]...)...)
		w.cursor++
	}
	return false
}

func (s *screen) input(question, fallback string, masked bool) (string, error) {
	s.drain()
	w := &inputWidget{question: question, fallback: fallback, masked: masked}
	s.setWidget(w)
	defer s.setWidget(nil)
	for {
		k, err := s.nextKey()
		if err != nil {
			return "", err
		}
		var complete bool
		s.update(func() { complete = w.step(k) })
		if complete {
			return string(w.text), nil
		}
	}
}
