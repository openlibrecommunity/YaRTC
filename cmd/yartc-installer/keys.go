package main

import (
	"bufio"
	"unicode/utf8"
)

// key is one keypress: a named key such as "up" or "enter", or a single
// printable character.
type key struct {
	name string // empty for a character
	r    rune
}

func (k key) is(name string) bool { return k.name == name }

// readKey decodes one keypress from a terminal in raw mode. Escape sequences
// of one key arrive in one chunk, so a lone Esc has nothing buffered after it.
func readKey(in *bufio.Reader) (key, error) {
	b, err := in.ReadByte()
	if err != nil {
		return key{}, err
	}
	switch b {
	case '\r', '\n':
		return key{name: "enter"}, nil
	case 3:
		return key{name: "interrupt"}, nil
	case 0x7f, 0x08:
		return key{name: "backspace"}, nil
	case 0x15: // Ctrl+U
		return key{name: "clear"}, nil
	case '\t':
		return key{name: "tab"}, nil
	case 0x1b:
		return readEscape(in)
	}
	if b < 0x20 {
		return key{name: "ignore"}, nil
	}
	if b < utf8.RuneSelf {
		return key{r: rune(b)}, nil
	}
	if err := in.UnreadByte(); err != nil {
		return key{}, err
	}
	r, _, err := in.ReadRune()
	if err != nil {
		return key{}, err
	}
	return key{r: r}, nil
}

func readEscape(in *bufio.Reader) (key, error) {
	if in.Buffered() == 0 {
		return key{name: "escape"}, nil
	}
	intro, _ := in.ReadByte()
	if intro != '[' && intro != 'O' {
		return key{name: "escape"}, nil
	}
	// CSI parameters end with a byte in 0x40..0x7e.
	var params []byte
	for in.Buffered() > 0 {
		b, _ := in.ReadByte()
		if b >= 0x40 && b <= 0x7e {
			return key{name: csiName(string(params), b)}, nil
		}
		params = append(params, b)
	}
	return key{name: "escape"}, nil
}

func csiName(params string, final byte) string {
	switch final {
	case 'A':
		return "up"
	case 'B':
		return "down"
	case 'C':
		return "right"
	case 'D':
		return "left"
	case 'H':
		return "home"
	case 'F':
		return "end"
	case '~':
		switch params {
		case "1", "7":
			return "home"
		case "4", "8":
			return "end"
		case "3":
			return "delete"
		case "5":
			return "pageup"
		case "6":
			return "pagedown"
		case "200":
			return "paste-start"
		case "201":
			return "paste-end"
		}
	}
	return "ignore"
}
