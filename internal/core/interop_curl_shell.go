package core

import (
	"errors"
	"path"
	"strconv"
	"strings"
	"unicode/utf16"
	"unicode/utf8"
)

// CURLShell describes the quoting convention, not a program to execute.
// POSIX is the default for existing callers and for ambiguous input.
type CURLShell int

const (
	CURLPOSIX CURLShell = iota
	CURLCMD
	CURLPowerShell
)

func looksLikeCURLInput(raw string) bool {
	cmd, _, _ := curlCommandStart(raw)
	return cmd != ""
}

// Detection and parsing must accept exactly the same command prefixes. Do
// not search arbitrary scripts for a curl invocation or interpret aliases.
func curlCommandStart(raw string) (cmd, args string, callOperator bool) {
	s := strings.TrimLeft(raw, "\ufeff \t\r\n")
	for strings.HasPrefix(s, "#") {
		_, s, _ = strings.Cut(s, "\n")
		s = strings.TrimLeft(s, " \t\r\n")
	}
	callOperator = strings.HasPrefix(s, "& ")
	if strings.HasPrefix(s, "$ ") || callOperator {
		s = strings.TrimLeft(s[2:], " \t") // prompt or PowerShell call operator
	}
	if s == "" {
		return "", "", false
	}
	if s[0] == '"' || s[0] == '\'' {
		var ok bool
		cmd, args, ok = strings.Cut(s[1:], s[:1])
		if !ok || (args != "" && !strings.ContainsAny(args[:1], " \t\r\n")) {
			return "", s, false
		}
	} else {
		end := strings.IndexAny(s, " \t\r\n")
		if end < 0 {
			end = len(s)
		} else if end > 0 && s[end-1] == '\\' && (s[end] == '\r' || s[end] == '\n') {
			end--
		}
		cmd, args = s[:end], s[end:]
	}
	if strings.ContainsAny(cmd, "`$;|<>&\r\n") {
		return "", s, false
	}
	cmd = strings.ToLower(path.Base(strings.ReplaceAll(cmd, `\`, "/")))
	if cmd != "curl" && cmd != "curl.exe" {
		return "", s, false
	}
	return cmd, args, callOperator
}

func curlNewlineLen(s string) int {
	if strings.HasPrefix(s, "\r\n") {
		return 2
	}
	if strings.HasPrefix(s, "\n") {
		return 1
	}
	return 0
}

// Look for shell-specific syntax, not the host OS. In particular, a literal
// caret or backtick in a quoted Bash payload must not change the dialect.
func detectCURLShell(cmd, s string) CURLShell {
	var quote byte
	var singleQuoted bool
	for i := 0; i+1 < len(s); i++ {
		ch, next := s[i], s[i+1]
		if quote == '\'' {
			if ch == quote {
				quote = 0
			}
			continue
		}
		if ch == '\\' {
			if curlNewlineLen(s[i+1:]) > 0 {
				return CURLPOSIX
			}
			i++
			continue
		}
		// curl.exe alone is not evidence of CMD. Both Bash (e.g. Git Bash)
		// and PowerShell evaluate $(...) in double quotes. Only treat it as
		// CMD text after seeing unambiguous caret syntax.
		if ch == '$' && next == '(' {
			return CURLPOSIX
		}
		if ch == '`' {
			if curlNewlineLen(s[i+1:]) > 0 || quote == '"' && (next == '"' || next == '$') {
				return CURLPowerShell
			}
			// Don't mistake a closing Bash substitution (`command`") for
			// a PowerShell escape. Require positive evidence before accepting it.
			return CURLPOSIX
		}
		if quote == '"' {
			if ch == quote {
				quote = 0
			}
			continue
		}
		switch ch {
		case '\'', '"':
			singleQuoted = singleQuoted || ch == '\''
			quote = ch
		case '^':
			if curlNewlineLen(s[i+1:]) > 0 || strings.ContainsAny(s[i+1:i+2], `"&|<>()^%`) {
				return CURLCMD
			}
		case '@':
			if (next == '\'' || next == '"') && curlNewlineLen(s[i+2:]) > 0 {
				return CURLPowerShell
			}
		case '$':
			if next == '\'' {
				return CURLPOSIX
			}
		}
	}
	if cmd == "curl.exe" {
		if singleQuoted {
			return CURLPowerShell
		}
		return CURLCMD
	}
	return CURLPOSIX
}

var errCurlQuote = errors.New("unterminated quote in curl command")

func tokenizeCURL(raw string) (tokens []string, losses []LossItem, blocked bool, err error) {
	cmd, src, callOperator := curlCommandStart(raw)
	if cmd == "" {
		if src == "" {
			return nil, nil, false, errors.New("empty curl command")
		}
		return nil, nil, false, errors.New("expected curl command")
	}
	shell := CURLPowerShell
	if !callOperator {
		shell = detectCURLShell(cmd, src)
	}
	tokens = []string{cmd}
	var word strings.Builder
	started := false // empty quoted strings are real arguments
	flush := func() {
		if started {
			tokens = append(tokens, word.String())
			word.Reset()
			started = false
		}
	}
	for len(src) > 0 {
		ch := src[0]
		src = src[1:]
		if ch == ' ' || ch == '\t' || ch == '\r' || ch == '\n' {
			flush()
			if ch == '\n' || ch == '\r' {
				// Tolerate wrapped options and comment lines, never a second command.
				src = strings.TrimLeft(src, " \t\r\n")
				if src != "" && src[0] != '#' && src[0] != '-' && !looksLikeURLToken(strings.TrimLeft(src, `"'`)) {
					blocked = true
					break
				}
			}
			continue
		}
		if ch == '#' && !started && shell != CURLCMD {
			if i := strings.IndexByte(src, '\n'); i >= 0 {
				src = src[i:]
				continue
			}
			break
		}
		if ch == '^' && shell == CURLCMD && strings.HasPrefix(src, `"`) {
			var text string
			text, src, err = readCURLCaretString(src[1:])
			if err != nil {
				return nil, nil, true, err
			}
			started = true
			word.WriteString(text)
			continue
		}
		if ch == '\\' && shell == CURLPOSIX || ch == '^' && shell == CURLCMD || ch == '`' && shell == CURLPowerShell {
			if n := curlNewlineLen(src); n > 0 {
				src = src[n:]
				continue
			}
			if src == "" {
				return nil, nil, true, errors.New("incomplete curl escape")
			}
			word.WriteByte(src[0])
			src = src[1:]
			started = true
			continue
		}
		if ch == '$' && strings.HasPrefix(src, "(") || ch == '`' || strings.IndexByte(";|<>", ch) >= 0 ||
			ch == '&' && (!started || src == "" || strings.ContainsAny(src[:1], "& \r\n\t") || !strings.Contains(word.String(), "?")) {
			blocked = true
			break
		}
		started = true
		ansi := shell == CURLPOSIX && ch == '$' && strings.HasPrefix(src, "'")
		here := shell == CURLPowerShell && ch == '@' && len(src) > 1 && (src[0] == '\'' || src[0] == '"') && curlNewlineLen(src[1:]) > 0
		if ansi || here {
			ch, src = src[0], src[1:]
		}
		if ch == '\'' || ch == '"' {
			var text string
			text, src, blocked, err = readCURLQuoted(src, ch, shell, ansi, here)
			if err != nil {
				return nil, nil, true, err
			}
			word.WriteString(text)
			if blocked {
				break
			}
			continue
		}
		word.WriteByte(ch)
	}
	flush()
	if blocked {
		losses = append(losses, LossItem{Code: "curl-shell-construct-blocked", Severity: LossBlocked,
			Message: "shell operators, substitutions and multiple commands are blocked; import only one literal curl command"})
	}
	return tokens, losses, blocked, nil
}

// A browser's Copy as cURL (cmd) wraps each argument in ^". Chromium
// versions use either ^"^" or ^\^" for a literal quote. A doubled newline
// inside this encoding is a payload newline, not two more command lines.
func readCURLCaretString(s string) (string, string, error) {
	var b strings.Builder
	for len(s) > 0 {
		switch {
		case strings.HasPrefix(s, `^"^"`), strings.HasPrefix(s, `^\^"`):
			b.WriteByte('"')
			s = s[4:]
		case strings.HasPrefix(s, `^\^\`):
			b.WriteByte('\\')
			s = s[4:]
		case strings.HasPrefix(s, `^"`):
			return b.String(), s[2:], nil
		case s[0] == '^' && len(s) > 1:
			s = s[1:]
			if n := curlNewlineLen(s); n > 0 {
				s = s[n:]
				if n = curlNewlineLen(s); n > 0 {
					b.WriteByte('\n')
					s = s[n:]
				}
			} else {
				b.WriteByte(s[0])
				s = s[1:]
			}
		default:
			b.WriteByte(s[0])
			s = s[1:]
		}
	}
	return "", "", errCurlQuote
}

func readCURLQuoted(s string, quote byte, shell CURLShell, ansi, here bool) (text, rest string, blocked bool, err error) {
	var b strings.Builder
	if here {
		s = s[curlNewlineLen(s):]
	}
	lineStart := true
	for len(s) > 0 {
		ch := s[0]
		s = s[1:]
		if ch == quote {
			switch {
			case here:
				if lineStart && strings.HasPrefix(s, "@") {
					text = strings.TrimSuffix(b.String(), "\n")
					return strings.TrimSuffix(text, "\r"), s[1:], false, nil
				}
			case (shell == CURLPowerShell || shell == CURLCMD && quote == '"') && len(s) > 0 && s[0] == quote:
				s = s[1:]
			default:
				text = b.String()
				if ansi && !utf8.ValidString(text) {
					// Firefox emits Latin-1 code points such as é as a single
					// hex byte. Keep valid UTF-8 byte runs as they are.
					text = curlANSIText(text)
				}
				return text, s, false, nil
			}
		}
		lineStart = ch == '\n'
		switch {
		case ansi && ch == '\\':
			s = readCURLANSI(&b, s)
		case quote == '\'':
			b.WriteByte(ch)
		case shell == CURLCMD && ch == '\\':
			// MS C runtime: only runs of backslashes preceding a double
			// quote are special. Paths elsewhere retain every backslash.
			n := 1 + len(s) - len(strings.TrimLeft(s, `\`))
			s = s[n-1:]
			if strings.HasPrefix(s, `"`) {
				b.WriteString(strings.Repeat(`\`, n/2))
				if n%2 == 1 {
					b.WriteByte('"')
					s = s[1:]
				}
				continue
			}
			b.WriteString(strings.Repeat(`\`, n))
		case shell == CURLPowerShell && ch == '`' && len(s) > 0:
			if n := curlNewlineLen(s); n > 0 {
				s = s[n:]
				continue
			}
			if i := strings.IndexByte("abefnrtv", s[0]); i >= 0 {
				b.WriteByte("\a\b\x1b\f\n\r\t\v"[i])
			} else {
				b.WriteByte(s[0])
			}
			s = s[1:]
		case shell == CURLPOSIX && ch == '\\' && len(s) > 0:
			if n := curlNewlineLen(s); n > 0 {
				s = s[n:]
			} else if strings.ContainsAny(s[:1], "\"\\$`") {
				b.WriteByte(s[0])
				s = s[1:]
			} else {
				b.WriteByte(ch)
			}
		// Neither backticks nor $(...) expand inside a CMD argument.
		case shell != CURLCMD && (ch == '$' && strings.HasPrefix(s, "(") || ch == '`'):
			return b.String(), s, true, nil
		default:
			b.WriteByte(ch)
		}
	}
	return "", "", false, errCurlQuote
}

func curlANSIText(s string) string {
	var b strings.Builder
	for len(s) != 0 {
		r, n := utf8.DecodeRuneInString(s)
		if r == utf8.RuneError && n == 1 {
			r = rune(s[0])
		}
		b.WriteRune(r)
		s = s[n:]
	}
	return b.String()
}

// Firefox emits octal punctuation, hex bytes, and UTF-16 surrogate pairs
// in Bash ANSI-C strings. Consume only the escape, never the next argument.
func readCURLANSI(b *strings.Builder, s string) string {
	if s == "" {
		return s
	}
	if s[0] == '"' || s[0] == '\'' || s[0] == '\\' {
		b.WriteByte(s[0])
		return s[1:]
	}
	if s[0] >= '0' && s[0] <= '7' {
		n := 1
		for n < 3 && n < len(s) && s[n] >= '0' && s[n] <= '7' {
			n++
		}
		v, _ := strconv.ParseUint(s[:n], 8, 16)
		b.WriteByte(byte(v))
		return s[n:]
	}
	if len(s) >= 11 && s[0] == 'u' && s[5:7] == `\u` {
		hi, e1 := strconv.ParseUint(s[1:5], 16, 16)
		lo, e2 := strconv.ParseUint(s[7:11], 16, 16)
		if r := utf16.DecodeRune(rune(hi), rune(lo)); e1 == nil && e2 == nil && r != utf8.RuneError {
			b.WriteRune(r)
			return s[11:]
		}
	}
	if v, multi, tail, e := strconv.UnquoteChar(`\`+s[:min(9, len(s))], '\''); e == nil {
		if multi {
			b.WriteRune(v)
		} else {
			b.WriteByte(byte(v))
		}
		return s[min(9, len(s))-len(tail):]
	}
	b.WriteByte('\\')
	return s
}
