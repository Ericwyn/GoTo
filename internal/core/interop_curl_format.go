package core

import (
	"errors"
	"strings"
	"unicode/utf16"
)

// Only option names from the exporter are emitted verbatim. Every value,
// including an empty one, is exactly one argument. Never translate an already
// quoted POSIX command by replacing characters in the assembled string.
func formatCURLCommand(shell CURLShell, method string, headOnly bool, target string, args []curlArg) (string, error) {
	exe, continuation, quote := "curl", " \\\n  ", posixQuote
	switch shell {
	case CURLPOSIX:
	case CURLCMD:
		exe, continuation, quote = "curl.exe", " ^\n  ", cmdQuote
	case CURLPowerShell:
		exe, continuation, quote = "curl.exe", " `\n  ", powerShellQuote
	default:
		return "", errors.New("unknown curl shell")
	}
	first := exe + " -X " + quote(method)
	if headOnly {
		first = exe + " --head"
	}
	if strings.ContainsAny(target, "[]{}") {
		first += " --globoff"
	}
	if shell == CURLPOSIX {
		first += " " + quote(target)
	} else {
		// Even a GET has a dialect-specific continuation, so an imported
		// PowerShell command cannot be mistaken for native cmd.exe syntax.
		first += continuation + "--url " + quote(target)
	}
	var b strings.Builder
	b.WriteString(first)
	for _, arg := range args {
		b.WriteString(continuation)
		b.WriteString(arg.name)
		b.WriteByte(' ')
		if arg.name == "--max-time" {
			b.WriteString(arg.value) // formatted numeric seconds
		} else {
			b.WriteString(quote(arg.value))
		}
	}
	command := b.String()
	if strings.ContainsRune(command, 0) {
		return "", errors.New("curl arguments cannot contain NUL bytes")
	}
	if shell == CURLCMD {
		// cmd.exe expands %NAME% inside double quotes, and pasting literal
		// newlines can start a new command. Do not offer an unsafe approximation.
		if !cmdLiteralSafe(target) || !cmdLiteralSafe(method) {
			return "", errCURLCMDLiteral
		}
		for _, arg := range args {
			if !cmdLiteralSafe(arg.value) {
				return "", errCURLCMDLiteral
			}
		}
		// At most three UTF-8 bytes per UTF-16 code unit. Do not allocate a
		// second copy of a large body just to report that it cannot fit.
		const limit = 8191
		if len(command) > 3*limit || len(command) > limit && len(utf16.Encode([]rune(command))) > limit {
			return "", errors.New("curl command exceeds the CMD length limit; use PowerShell or Bash")
		}
	}
	return command, nil
}

func posixQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// Double quotes with backtick escapes preserve CR/LF even if the clipboard
// changes the line endings of the command itself. PowerShell treats smart
// double quotes as delimiters as well. Target native argv mode (7.3+).
var powerShellEscapes = strings.NewReplacer(
	"`", "``", "$", "`$", `"`, "`\"", "“", "`“", "”", "`”", "„", "`„",
	"\r", "`r", "\n", "`n", "\t", "`t",
)

func powerShellQuote(s string) string {
	return `"` + powerShellEscapes.Replace(s) + `"`
}

var errCURLCMDLiteral = errors.New("CMD cannot safely represent multiline arguments or environment expansion; use PowerShell or Bash")

func cmdLiteralSafe(s string) bool {
	if strings.ContainsAny(s, "\r\n") || strings.Count(s, "!") > 1 {
		return false
	}
	if strings.Count(s, "%") < 2 {
		return true
	}
	// Require a complete octet at *every* percent, including the last one.
	// Otherwise a name starting in two hex letters (e.g. %DATE%) slips
	// through. CD and DATE are also dynamic cmd variables even if followed
	// by another pair of hex digits, as in %CD%20.
	for i := 0; i < len(s); i++ {
		if s[i] == '%' {
			if i+2 >= len(s) || !isHexByte(s[i+1]) || !isHexByte(s[i+2]) {
				return false
			}
			name, _, paired := strings.Cut(s[i+1:], "%")
			name, _, _ = strings.Cut(name, ":") // %CD:~0,1% and other modifiers
			if paired && (strings.EqualFold(name, "CD") || strings.EqualFold(name, "DATE")) {
				return false
			}
			i += 2
		}
	}
	return true
}

// Target interactive cmd.exe, not a .bat file. Paired inner quotes keep
// metacharacters inside quotes for cmd while the native C runtime decodes
// them as a single literal quote. Double backslashes only before a quote.
func cmdQuote(s string) string {
	var b strings.Builder
	b.WriteByte('"')
	backslashes := 0
	for i := 0; i < len(s); i++ {
		if s[i] == '"' {
			b.WriteString(strings.Repeat(`\`, backslashes))
			b.WriteByte('"')
		}
		b.WriteByte(s[i])
		if s[i] == '\\' {
			backslashes++
		} else {
			backslashes = 0
		}
	}
	b.WriteString(strings.Repeat(`\`, backslashes))
	b.WriteByte('"')
	return b.String()
}
