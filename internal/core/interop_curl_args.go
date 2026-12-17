package core

import (
	"errors"
	"fmt"
	"strings"
)

// Separate the grammar from the options GoTo implements. Even a transport,
// output or TLS option can consume a URL (or a value such as "*" or "-").
// Keep this list in sync with the argument-taking options in curl --help all.
func curlOptionTakesValue(name string) bool {
	if opt, ok := strings.CutPrefix(name, "--expand-"); ok {
		name = "--" + opt
	}
	switch name {
	case "-A", "-b", "-c", "-C", "-d", "-D", "-e", "-E", "-F", "-H", "-K", "-m", "-o",
		"-P", "-Q", "-r", "-t", "-T", "-u", "-U", "-w", "-x", "-X", "-y", "-Y", "-z",
		"--abstract-unix-socket", "--alt-svc", "--aws-sigv4", "--cacert", "--capath", "--cert", "--cert-type",
		"--ciphers", "--config", "--connect-timeout", "--connect-to", "--continue-at", "--cookie", "--cookie-jar",
		"--create-file-mode", "--crlfile", "--curves", "--data", "--data-ascii", "--data-binary", "--data-raw",
		"--data-urlencode", "--delegation", "--dns-interface", "--dns-ipv4-addr", "--dns-ipv6-addr", "--dns-servers",
		"--doh-url", "--dump-header", "--ech", "--egd-file", "--engine", "--etag-compare", "--etag-save",
		"--expect100-timeout", "--form", "--form-string", "--ftp-account", "--ftp-alternative-to-user", "--ftp-method",
		"--ftp-port", "--ftp-ssl-ccc-mode", "--happy-eyeballs-timeout-ms", "--haproxy-clientip", "--header",
		"--hostpubmd5", "--hostpubsha256", "--hsts", "--interface", "--ip-tos", "--ipfs-gateway", "--json",
		"--keepalive-cnt", "--keepalive-time", "--key", "--key-type", "--knownhosts", "--krb", "--libcurl",
		"--limit-rate", "--local-port", "--login-options", "--mail-auth", "--mail-from", "--mail-rcpt",
		"--max-filesize", "--max-redirs", "--max-time", "--netrc-file", "--noproxy", "--oauth2-bearer",
		"--output", "--output-dir", "--parallel-max", "--parallel-max-host", "--pass", "--pinnedpubkey",
		"--preproxy", "--proto", "--proto-default", "--proto-redir", "--proxy", "--proxy-cacert", "--proxy-capath",
		"--proxy-cert", "--proxy-cert-type", "--proxy-ciphers", "--proxy-crlfile", "--proxy-header", "--proxy-key",
		"--proxy-key-type", "--proxy-pass", "--proxy-pinnedpubkey", "--proxy-service-name", "--proxy-tls13-ciphers",
		"--proxy-tlsauthtype", "--proxy-tlspassword", "--proxy-tlsuser", "--proxy-user", "--proxy1.0", "--pubkey",
		"--quote", "--random-file", "--range", "--rate", "--referer", "--request", "--request-target", "--resolve",
		"--retry", "--retry-delay", "--retry-max-time", "--sasl-authzid", "--service-name", "--sigalgs",
		"--socks4", "--socks4a", "--socks5", "--socks5-gssapi-service", "--socks5-hostname", "--speed-limit",
		"--speed-time", "--ssl-sessions", "--stderr", "--telnet-option", "--tftp-blksize", "--time-cond",
		"--tls-max", "--tls13-ciphers", "--tlsauthtype", "--tlspassword", "--tlsuser", "--trace", "--trace-ascii",
		"--trace-config", "--unix-socket", "--upload-file", "--upload-flags", "--url", "--url-query", "--user",
		"--user-agent", "--variable", "--vlan-priority", "--write-out":
		return true
	}
	return false
}

type curlArg struct {
	name, value string // empty name means positional URL
}

// Read options and their values in one pass. Expanding all short options
// up-front corrupts literal arguments such as --data-raw '-dfoo'.
func parseCURLArgs(tokens []string) ([]curlArg, error) {
	var args []curlArg
	for i := 0; i < len(tokens); i++ {
		token := tokens[i]
		if token == "--" {
			for _, value := range tokens[i+1:] {
				args = append(args, curlArg{name: "--url", value: value})
			}
			break
		}
		if !strings.HasPrefix(token, "-") || token == "-" {
			args = append(args, curlArg{value: token})
			continue
		}

		var name, value string
		var inline bool
		if strings.HasPrefix(token, "--") {
			name, value, inline = strings.Cut(token, "=")
		} else {
			// A cluster ends at its first value-taking option: -fsSLXPOST.
			for j := 1; j < len(token); j++ {
				name = "-" + token[j:j+1]
				if curlOptionTakesValue(name) || j+1 == len(token) {
					value, inline = token[j+1:], j+1 < len(token)
					break
				}
				args = append(args, curlArg{name: name})
			}
		}
		if curlOptionTakesValue(name) && !inline {
			i++
			if i == len(tokens) {
				return nil, fmt.Errorf("missing argument for curl option %s", name)
			}
			value = tokens[i]
		}
		args = append(args, curlArg{name: name, value: value})
	}
	return args, nil
}

// An unknown long option in a newer curl may take a value. Prefer an
// unambiguous URL over a bare word immediately after such an option.
func (a curlArg) mayTakeUnknownValue() bool {
	if !strings.HasPrefix(a.name, "--") || a.value != "" || curlOptionTakesValue(a.name) {
		return false
	}
	switch a.name {
	case "--get", "--head", "--compressed", "--silent", "--show-error", "--include", "--show-headers", "--globoff",
		"--verbose", "--fail", "--insecure", "--location", "--location-trusted", "--http1.1", "--http2", "--http3":
		return false
	}
	return true
}

func curlTarget(args []curlArg) (string, bool, error) {
	var target string
	var ambiguous, extra, globoff bool
	for i, arg := range args {
		switch arg.name {
		case "-g", "--globoff", "--no-globoff":
			globoff = arg.name != "--no-globoff"
		case "--next", "-:":
			return "", false, errors.New("import one curl transfer at a time (remove --next)")
		case "", "--url":
			if target == "" || ambiguous {
				target = arg.value
				ambiguous = arg.name == "" && i > 0 && args[i-1].mayTakeUnknownValue() && !looksLikeURLToken(target)
			} else {
				extra = true
			}
		}
	}
	if strings.TrimSpace(target) == "" || target == "*" || target == "-" {
		return "", false, errors.New("curl command does not contain a target URL")
	}
	if !globoff && strings.Contains(target, `\`) {
		// DevTools escapes curl's URL glob syntax even inside shell quotes.
		target = strings.NewReplacer(`\[`, `[`, `\]`, `]`, `\{`, `{`, `\}`, `}`).Replace(target)
	}
	return target, extra, nil
}
