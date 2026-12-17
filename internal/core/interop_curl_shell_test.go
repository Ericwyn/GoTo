package core

import (
	"os"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestCURLShellImport(t *testing.T) {
	for _, tc := range []struct {
		name, command, data string
	}{
		{"chrome-cmd", `curl --url ^"https://example.com/api?q=a^%^2Bb^&tag=1^" ^
  -H ^"Content-Type: application/json^" ^
  --data-raw ^"^{^"^"text^"^":^"^"a^&b^"^"^}^"`, `{"text":"a&b"}`},
		{"firefox-cmd", `curl.exe ^"https://example.com/api?q=a^%^2Bb^&tag=1^" ^
  --data-raw ^"^{^\^"text^\^":^\^"a^&b^\^"^}^"`, `{"text":"a&b"}`},
		{"cmd-path", `"C:\Program Files\curl.exe" "https://example.com/api?q=a%2Bb&tag=1" ^
  --data-raw "{\"path\":\"C:\\tmp\"}"`, `{"path":"C:\\tmp"}`},
		{"PS-call", "& 'C:\\Program Files\\curl.exe' 'https://example.com/api?q=a%2Bb&tag=1' --data-raw \"[1,`t2]\"", "[1,\t2]"},
		{"CMD-wrapped", "curl ^\"https://example.com/api?q=a^%^2Bb^&tag=1^\" --data-raw ^\"[1,^\r\n\r\n2]^\"", "[1,\n2]"},
		{"PS-quoting", "curl.exe 'https://example.com/api?q=a%2Bb&tag=1' `\r\n  --data-raw '{\"text\":\"it''s $5\"}'", `{"text":"it's $5"}`},
		{"PS-double", "curl.exe \"https://example.com/api?q=a%2Bb&tag=1\" `\n --data-raw \"{`\"text`\":`\"`$5`\"}\"", `{"text":"$5"}`},
		{"PS-here-string", "curl.exe 'https://example.com/api?q=a%2Bb&tag=1' --data-raw @'\n{\"text\":\"a'b\"}\n'@", `{"text":"a'b"}`},
		{"firefox-bash", `curl 'https://example.com/api?q=a%2Bb&tag=1' --data-raw $'{"text":"\u4e2d\u6587\041\ud83d\ude00"}'`, `{"text":"中文!😀"}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			args, _, blocked, err := tokenizeCURL(tc.command)
			if err != nil || blocked || len(args) < 2 || args[len(args)-1] != tc.data {
				t.Fatalf("command split incorrectly: %q, blocked=%t, err=%v", args, blocked, err)
			}
			format, _, err := DetectInteropFormat([]byte(tc.command), "")
			if err != nil || format != FormatCURL {
				t.Fatalf("auto-detect: %s %v", format, err)
			}
			r, _ := parseTestCURL(t, tc.command)
			if r.HTTP.URL != "https://example.com/api" || !slices.Equal(r.HTTP.Query, []KV{{Name: "q", Value: "a+b"}, {Name: "tag", Value: "1"}}) || r.HTTP.Method != "POST" || r.HTTP.Body.Type != BodyJSON {
				t.Fatalf("wrong request: %+v", r.HTTP)
			}
		})
	}
}

func TestCURLShellRejectsChainedCommands(t *testing.T) {
	for _, command := range []string{
		"curl https://example.com `whoami`", "curl.exe https://example.com `\n -H \"X: $(whoami)\"",
		`curl.exe https://example.com -H "X: $(whoami)"`, "curl\ncurl https://example.com",
		"curl https://example.com\nwhoami", "curl https://example.com\n# comment\n curl https://other.example.com",
		`curl ^"https://example.com^" ^& echo hello & curl https://other.example.com`,
		"curl.exe 'https://example.com' --data-raw @'\nabc\n'@; echo hello",
		"curl.exe https://example.com `\n --data-raw \"ok\" | other", "curl.exe -d 'test' https://example.com; other",
	} {
		if got, err := ParseCURLCommand(command, ImportOptions{}); err == nil && !got.Blocked {
			t.Errorf("accepted %q", command)
		}
	}
	for _, data := range []string{"a^&b", "quotes ^\"x^\"", "inline ^\n keep", "inline `\n keep", "`whoami`", "$(literal)", "don't fold \\ into ", ""} {
		args, _, blocked, err := tokenizeCURL("curl https://example.com --data-raw " + posixQuote(data))
		if err != nil || blocked || !slices.Equal(args, []string{"curl", "https://example.com", "--data-raw", data}) {
			t.Errorf("literal %q changed to %q: %v", data, args, err)
		}
	}
}

func TestCURLBrowserGlobEscaping(t *testing.T) {
	for _, tc := range []struct{ flag, want string }{{"", "filter[id]"}, {"--globoff", `filter\[id\]`}} {
		r, _ := parseTestCURL(t, `curl `+tc.flag+` --url 'https://example.com/search?filter\[id\]=1'`)
		if len(r.HTTP.Query) != 1 || !strings.EqualFold(r.HTTP.Query[0].Name, tc.want) {
			t.Fatalf("%q: %+v", tc.flag, r.HTTP.Query)
		}
	}
}

func TestCURLShellExportQuotes(t *testing.T) {
	const target = "https://example.com/api?value=%E4%B8%AD&tag=1#section"
	for _, shell := range []CURLShell{CURLPOSIX, CURLCMD, CURLPowerShell} {
		for _, value := range []string{"", "plain", "a's \"abc\"", "中文 😀 “quotes”", `a \"b\" \\server\folder\`, `a&b | more; >tmp <file ^a ^"b`, `{"dir":"C:\\Users\\Demo","name":"Say \"hello\""}`, "${HOME} ${abc} $5", "`literal` $(literal)", "100%", "q=a%2Bb%3Dc"} {
			cmd, err := formatCURLCommand(shell, "PATCH", false, target, []curlArg{{"--data-raw", value}})
			if err != nil {
				t.Fatalf("shell=%d value=%q: %v", shell, value, err)
			}
			args, _, blocked, err := tokenizeCURL(cmd)
			if err != nil || blocked || len(args) < 2 || args[len(args)-1] != value || !slices.Contains(args, target) {
				t.Errorf("shell=%d value=%q => %q => %q blocked=%v: %v", shell, value, cmd, args, blocked, err)
			}
		}
	}
	for _, value := range []string{"line\r\nnext\t`whoami` $(literal)", "test %USERPROFILE%", "%CD%", "%DATE%", "%ABCD%", "%CD:~0,1%20", "!PATH!", strings.Repeat("x", 8192)} {
		for _, shell := range []CURLShell{CURLPOSIX, CURLPowerShell} {
			cmd, err := formatCURLCommand(shell, "POST", false, target, []curlArg{{"--data-raw", value}})
			if err != nil {
				t.Fatal(err)
			}
			args, _, blocked, err := tokenizeCURL(cmd)
			if err != nil || blocked || args[len(args)-1] != value {
				t.Errorf("shell %d lost literal payload: %v", shell, err)
			}
		}
		if cmd, err := formatCURLCommand(CURLCMD, "POST", false, target, []curlArg{{"--data-raw", value}}); err == nil || cmd != "" {
			t.Fatalf("unsafe CMD output for %.40q", value)
		}
	}
	for _, shell := range []CURLShell{CURLPOSIX, CURLCMD, CURLPowerShell} {
		if cmd, err := formatCURLCommand(shell, "POST", false, target, []curlArg{{"--data-raw", "a\x00b"}}); err == nil || cmd != "" {
			t.Fatalf("shell %d allowed a NUL byte", shell)
		}
	}
}

// Synthetic, reviewable examples of producer-specific clipboard formats. Only
// compare HTTP semantics: no shell execution, client config or file reads.
func TestCURLClipboardMatrix(t *testing.T) {
	type expected struct {
		method, path, body string
		headers, query     [][2]string
	}
	chrome := expected{"POST", "items", `{"note":"it's ready!"}`,
		[][2]string{{"Cookie", "sid=sample-cookie; lang=zh"}, {"sec-ch-ua", `"Not-A.Brand";v="99", "Chromium";v="123"`}},
		[][2]string{{"filter[type]", "a+b"}, {"tag", "one"}, {"tag", "two"}}}
	firefox := expected{"PATCH", "items", `{"note":"café 中文!😀"}`, [][2]string{{"Cookie", "sid=demo-session"}}, nil}
	cases := map[string]expected{
		"chrome-bash": chrome, "chrome-cmd": chrome, "firefox-bash": firefox, "firefox-cmd": firefox, "powershell": firefox,
		"firefox-multipart": {"POST", "upload", "--demo\r\nContent-Disposition: form-data; name=\"note\"\r\n\r\nhello\r\n--demo--\r\n",
			[][2]string{{"Content-Type", "multipart/form-data; boundary=demo"}}, nil},
		"postman-form": {"POST", "search", "q=A%26B+%3D+C%2B&tag=one&tag=two",
			[][2]string{{"X-Trace", "first"}, {"X-Trace", "second"}, {"X-Empty", ""}}, [][2]string{{"tags[]", "new"}, {"tags[]", "sale"}}},
		"apifox-json": {"PUT", "items", `{"id":9007199254740993,"name":"示例商品"}`,
			[][2]string{{"Authorization", "Bearer sample-bearer"}, {"User-Agent", "Apifox/1.0.0 (https://apifox.com)"}}, [][2]string{{"locale", "zh-CN"}}},
	}
	for name, want := range cases {
		t.Run(name, func(t *testing.T) {
			cmd := curlFixture(t, name)
			r, secrets := parseTestCURL(t, cmd)
			p := testCURLPlan(t, r, secrets)
			if p.Method != want.method || p.URL != "https://example.com/"+want.path || !slices.Equal(p.Query, want.query) || string(p.Body) != want.body {
				t.Fatalf("unexpected request: %+v body=%q", p, p.Body)
			}
			for _, h := range want.headers {
				if !slices.Contains(p.Headers, h) {
					t.Fatalf("header %v missing from %v", h, p.Headers)
				}
			}
			for _, shell := range []CURLShell{CURLPOSIX, CURLCMD, CURLPowerShell} {
				opts := CURLExportOptions{Shell: shell}
				out, err := ExportCURLWithOptions(nil, &RequestEntry{Request: r}, "", secrets, opts)
				if shell == CURLCMD && strings.Contains(want.body, "\r\n") {
					if err != errCURLCMDLiteral || out != nil {
						t.Fatalf("CMD must not change CRLF: %+v %v", out, err)
					}
					continue
				}
				if err != nil {
					t.Fatal(err)
				}
				r2, secrets2 := parseTestCURL(t, out.Command)
				got := testCURLPlan(t, r2, secrets2)
				if got.URL != p.URL || got.Method != p.Method || got.Timeout != p.Timeout || !slices.Equal(got.Query, p.Query) || !slices.Equal(got.Headers, p.Headers) || !slices.Equal(got.Body, p.Body) {
					t.Fatalf("shell=%d changed request: %+v vs %+v", shell, p, got)
				}
				opts.Redact = true
				safe, err := ExportCURLWithOptions(nil, &RequestEntry{Request: r}, "", secrets, opts)
				if err != nil {
					t.Fatal(err)
				}
				for _, secret := range secrets {
					if strings.Contains(safe.Command, secret) {
						t.Fatal("redacted command contains a credential")
					}
				}
			}
		})
	}
}

func curlFixture(t *testing.T, name string) string {
	t.Helper()
	data, err := os.ReadFile("testdata/curl/" + name + ".curl")
	if err != nil {
		t.Fatal(err)
	}
	// Include Windows clipboard line endings regardless of git autocrlf.
	if strings.HasSuffix(name, "-cmd") || name == "powershell" {
		return strings.ReplaceAll(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n", "\r\n")
	}
	return string(data)
}

func TestCURLPostmanFiles(t *testing.T) {
	r, _ := parseTestCURL(t, curlFixture(t, "postman-files"))
	for _, shell := range []CURLShell{CURLPOSIX, CURLCMD, CURLPowerShell} {
		out, err := ExportCURLWithOptions(nil, &RequestEntry{Request: r}, "", nil, CURLExportOptions{Shell: shell})
		if err != nil || !slices.Equal(out.LocalFileSlots, []string{"front", "back"}) || strings.Contains(out.Command, "mock folder") {
			t.Fatalf("file slots: %+v / %v", out, err)
		}
		got, _ := parseTestCURL(t, out.Command)
		body, err := InspectBody(got.HTTP.Body)
		if err != nil || len(body.MultipartParts) != 3 || body.MultipartParts[0].Value != "Hero; O'Reilly" || body.MultipartParts[1].LocalFile != "front" || body.MultipartParts[2].LocalFile != "back" {
			t.Fatalf("file round trip: %+v / %v", body, err)
		}
	}
}

// Check arguments, not just HTTP plans: normalization must not hide a lost
// backslash, quote, empty argument, or a token split by a shell operator.
func FuzzCURLShellRoundTrip(f *testing.F) {
	for _, seed := range []string{"", `"'\`, "` $() &|><", "@data\t^", "\r\n", "中文 🎉", "%CD%"} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, value string) {
		// Leave room for doubled quotes and the fixed portion of the CMD line.
		if len(value) > 4000 || !utf8.ValidString(value) || strings.IndexByte(value, 0) >= 0 {
			t.Skip()
		}
		const url = "https://example.com/"
		for _, shell := range []CURLShell{CURLPOSIX, CURLCMD, CURLPowerShell} {
			cmd, err := formatCURLCommand(shell, "POST", false, url, []curlArg{{"--data-raw", value}})
			if shell == CURLCMD && err == errCURLCMDLiteral {
				continue
			}
			if err != nil {
				t.Fatal(err)
			}
			args, _, blocked, err := tokenizeCURL(cmd)
			want := []string{"curl.exe", "-X", "POST", "--url", url, "--data-raw", value}
			if shell == CURLPOSIX {
				want = []string{"curl", "-X", "POST", url, "--data-raw", value}
			}
			if err != nil || blocked || !slices.Equal(args, want) {
				t.Fatalf("shell %d: %q -> %q, blocked=%v, err=%v", shell, cmd, args, blocked, err)
			}
		}
	})
}
