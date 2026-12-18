package main

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"regexp"
	"strconv"
	"strings"
	"sync"

	"github.com/mdp/qrterminal/v3"
	"golang.org/x/term"
)

const (
	bold   = "1"
	dim    = "2"
	red    = "31"
	green  = "32"
	yellow = "33"
	cyan   = "36"
)

var errInterrupted = errors.New("прервано пользователем")

func paint(color bool, code, text string) string {
	if !color {
		return text
	}
	return "\x1b[" + code + "m" + text + "\x1b[0m"
}

// prompter talks to the user. On a terminal it runs the full-screen interface
// (screen); with redirected input or output it falls back to plain numbered
// questions, which scripts and tests use.
type prompter struct {
	ctx    context.Context
	in     *bufio.Reader
	out    io.Writer
	scr    *screen // nil in plain mode
	tty    bool    // the full-screen interface is running
	color  bool
	closer func()
}

func newPrompter(in io.Reader, out io.Writer) *prompter {
	return &prompter{ctx: context.Background(), in: bufio.NewReader(in), out: out, closer: func() {}}
}

// newTerminal opens the full-screen interface when both ends are a terminal
// that understands escape sequences. cancel is called on Ctrl+C.
func newTerminal(ctx context.Context, cancel context.CancelFunc) *prompter {
	p := newPrompter(os.Stdin, os.Stdout)
	p.ctx = ctx
	if !term.IsTerminal(int(os.Stdin.Fd())) || !term.IsTerminal(int(os.Stdout.Fd())) || os.Getenv("TERM") == "dumb" {
		return p
	}
	restoreConsole, fancy, ok := setupConsole()
	if !ok {
		restoreConsole()
		return p
	}
	color := os.Getenv("NO_COLOR") == ""
	scr, err := openScreen(ctx, cancel, os.Stdin, os.Stdout, int(os.Stdin.Fd()), color, fancy)
	if err != nil {
		restoreConsole()
		return p
	}
	p.scr, p.tty, p.color = scr, true, color
	p.closer = func() {
		scr.close()
		restoreConsole()
	}
	return p
}

// close leaves the full-screen interface; the log stays on the screen.
func (p *prompter) close() { p.closer() }

func (p *prompter) paint(code, text string) string { return paint(p.color, code, text) }

func (p *prompter) println(text string) {
	if p.scr != nil {
		p.scr.logLine(text)
		return
	}
	fmt.Fprintln(p.out, text)
}

func (p *prompter) info(format string, args ...any) {
	p.println("  " + p.paint(cyan, "->") + " " + fmt.Sprintf(format, args...))
}

func (p *prompter) warn(format string, args ...any) {
	p.println("  " + p.paint(yellow, "! "+fmt.Sprintf(format, args...)))
}

func (p *prompter) detail(text string) {
	p.println(p.paint(dim, "     "+strings.ReplaceAll(text, "\n", "\n     ")))
}

func (p *prompter) step(n, total int, title string) {
	if p.scr != nil {
		p.scr.setStep(n, total, title)
		p.println("")
		p.println(p.paint(bold, fmt.Sprintf("[%d/%d] %s", n, total, title)))
		return
	}
	bar := p.paint(green, strings.Repeat("━━", n)) + p.paint(dim, strings.Repeat("━━", total-n))
	fmt.Fprintf(p.out, "\n%s %s\n", bar, p.paint(bold, fmt.Sprintf("[%d/%d] %s", n, total, title)))
}

// qr draws a QR code of link into the log. Plain mode has only the link.
func (p *prompter) qr(link string) {
	if !p.tty {
		return
	}
	var b bytes.Buffer
	qrterminal.GenerateWithConfig(link, qrterminal.Config{
		Level: qrterminal.L, Writer: &b, HalfBlocks: true, QuietZone: 2,
	})
	p.println(strings.TrimRight(b.String(), "\n"))
}

var linkLine = regexp.MustCompile(`^https?://\S+$`)

// output returns a writer for the output of a helper program: its lines go to
// the log, and a lone link (the Yandex login) also gets a QR code.
func (p *prompter) output() io.Writer {
	return &lineWriter{line: func(line string) {
		p.println("     " + line)
		if link := strings.TrimSpace(line); linkLine.MatchString(link) {
			p.qr(link)
		}
	}}
}

type lineWriter struct {
	mu   sync.Mutex
	buf  []byte
	line func(string)
}

func (w *lineWriter) Write(data []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.buf = append(w.buf, data...)
	for {
		i := bytes.IndexByte(w.buf, '\n')
		if i < 0 {
			return len(data), nil
		}
		w.line(strings.TrimRight(string(w.buf[:i]), "\r"))
		w.buf = w.buf[i+1:]
	}
}

// ---------------------------------------------------------------------------
// Spinner

type spinner struct {
	p    *prompter
	mu   sync.Mutex
	text string
}

func (p *prompter) spin(text string) *spinner {
	s := &spinner{p: p, text: text}
	if p.scr != nil {
		p.scr.setWidget(&spinWidget{text: text})
	} else {
		p.info("%s", text)
	}
	return s
}

// set changes the message without restarting the timer.
func (s *spinner) set(text string) {
	s.mu.Lock()
	changed := s.text != text
	s.text = text
	s.mu.Unlock()
	if !changed {
		return
	}
	if scr := s.p.scr; scr != nil {
		scr.update(func() {
			if w, ok := scr.widget.(*spinWidget); ok {
				w.text = text
			}
		})
	} else {
		s.p.info("%s", text)
	}
}

// clear removes the spinner from the screen.
func (s *spinner) clear() {
	if s.p.scr != nil {
		s.p.scr.setWidget(nil)
	}
}

// finish replaces the spinner with the result of the operation.
func (s *spinner) finish(err error) {
	s.clear()
	if !s.p.tty {
		return
	}
	mark := s.p.paint(green, "  ✓ ")
	if !s.p.scr.fancy {
		mark = s.p.paint(green, "  + ")
	}
	if err != nil {
		mark = s.p.paint(red, "  × ")
	}
	s.mu.Lock()
	text := s.text
	s.mu.Unlock()
	s.p.println(mark + text)
}

// task shows a spinner while run works.
func (p *prompter) task(title string, run func() error) error {
	s := p.spin(title)
	err := run()
	s.finish(err)
	return err
}

// ---------------------------------------------------------------------------
// Questions

// line reads one line and gives up as soon as the context is cancelled: a
// blocked terminal read cannot be interrupted, so it is left behind.
func (p *prompter) line() (string, error) {
	type result struct {
		text string
		err  error
	}
	read := make(chan result, 1)
	go func() {
		text, err := p.in.ReadString('\n')
		read <- result{text, err}
	}()
	select {
	case <-p.ctx.Done():
		return "", errInterrupted
	case r := <-read:
		if r.err != nil && (r.text == "" || !errors.Is(r.err, io.EOF)) {
			return "", fmt.Errorf("ввод прерван: %w", r.err)
		}
		return strings.TrimSpace(r.text), nil
	}
}

func (p *prompter) ask(question, fallback string) (string, error) {
	var answer string
	var err error
	if p.scr != nil {
		answer, err = p.scr.input(question, fallback, false)
		answer = strings.TrimSpace(answer)
		if err == nil {
			shown := answer
			if shown == "" {
				shown = fallback
			}
			p.println(p.paint(green, "? ") + question + ": " + p.paint(cyan, shown))
		}
	} else {
		prompt := p.paint(green, "?") + " " + p.paint(bold, question)
		if fallback != "" {
			prompt += " " + p.paint(dim, "["+fallback+"]")
		}
		fmt.Fprint(p.out, prompt+": ")
		answer, err = p.line()
	}
	if err != nil {
		return "", err
	}
	// Windows "Copy as path" wraps paths in quotes.
	if answer = strings.Trim(answer, `"`); answer == "" {
		return fallback, nil
	}
	return answer, nil
}

func (p *prompter) askRequired(question, fallback string) (string, error) {
	for {
		answer, err := p.ask(question, fallback)
		if err != nil || answer != "" {
			return answer, err
		}
	}
}

// password asks for a secret without showing it.
func (p *prompter) password(question string) (string, error) {
	if p.scr != nil {
		return p.scr.input(question, "", true)
	}
	fmt.Fprint(p.out, question+": ")
	if term.IsTerminal(int(os.Stdin.Fd())) {
		secret, err := term.ReadPassword(int(os.Stdin.Fd()))
		fmt.Fprintln(p.out)
		return string(secret), err
	}
	return p.line()
}

// confirm wants a typed answer: it guards irreversible actions, which a stray
// Enter must not start.
func (p *prompter) confirm(question string) (bool, error) {
	for {
		answer, err := p.ask(question+" (да/нет)", "")
		if err != nil {
			return false, err
		}
		switch strings.ToLower(answer) {
		case "да", "д", "yes", "y":
			return true, nil
		case "нет", "н", "no", "n":
			return false, nil
		}
	}
}

func (p *prompter) choose(title string, options ...string) (int, error) {
	if p.scr != nil {
		choice, err := p.scr.choose(title, options)
		if err == nil {
			p.println(p.paint(green, "? ") + title + " " + p.paint(cyan, options[choice]))
		}
		return choice, err
	}
	p.println(title)
	for i, option := range options {
		fmt.Fprintf(p.out, "  %d) %s\n", i+1, option)
	}
	for {
		answer, err := p.ask("Номер", "1")
		if err != nil {
			return 0, err
		}
		if n, err := strconv.Atoi(answer); err == nil && n >= 1 && n <= len(options) {
			return n - 1, nil
		}
	}
}
