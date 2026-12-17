package core

import (
	"encoding/json"
	"fmt"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"
)

func parseTestCURL(t *testing.T, cmd string) (*Request, MapSecrets) {
	t.Helper()
	bindings := MapSecrets{}
	parsed, err := ParseCURLCommand(cmd, ImportOptions{CaptureSecret: func(name, value string) {
		bindings[name] = value
	}})
	if err != nil || parsed.Blocked || parsed.Request == nil {
		t.Fatalf("parse %q: %v / %+v", cmd, err, parsed)
	}
	return parsed.Request, bindings
}

func testCURLPlan(t *testing.T, req *Request, secrets MapSecrets) *Plan {
	t.Helper()
	var auth *AuthScheme
	if req.Auth != nil {
		auth = req.Auth.Inline
	}
	plan, err := BuildPlan(req, req.Variables, secrets, auth)
	if err != nil {
		t.Fatal(err)
	}
	return plan
}

func TestCURLNoProxyBeforeURL(t *testing.T) {
	parsed, err := ParseCURLCommand(`curl -sS --max-time 10 --noproxy '*' \
  'http://192.0.2.1:8899/items' \
  -H 'Content-Type: application/json' \
  --data '{"pid":123,"limit":5}'`, ImportOptions{})
	if err != nil {
		t.Fatal(err)
	}
	p := testCURLPlan(t, parsed.Request, nil)
	if p.URL != "http://192.0.2.1:8899/items" || p.Method != "POST" || !p.TimeoutExplicit || p.Timeout != 10*time.Second ||
		string(p.Body) != `{"limit":5,"pid":123}` || !slices.Contains(p.Headers, [2]string{"Content-Type", "application/json"}) {
		t.Fatalf("got %+v, notes: %+v", p, parsed.Losses)
	}
	if len(parsed.Losses) != 1 || parsed.Losses[0].Code != "curl-flag-unsupported" || parsed.Losses[0].Field != "--noproxy" {
		t.Fatalf("only the runtime proxy setting should be skipped: %+v", parsed.Losses)
	}
}

func TestCURLArgumentBoundaries(t *testing.T) {
	for _, opt := range []string{
		`-fsSL --noproxy '*' --connect-timeout 2`, `--noproxy='*' --proxy='' --retry=3`,
		`-sSxhttp://proxy.invalid -Uuser:pass -o - -w '%{http_code}'`,
		`--resolve 'test.invalid:443:192.0.2.42' --connect-to '::other.invalid:' --interface lo`,
		`--cacert ca.pem --cert client.pem --key key.pem --proxy-header 'X-Demo: data'`,
		`--doh-url https://dns.invalid/ --unix-socket /tmp/socket --max-redirs 4 --limit-rate 2m`,
		`--future-option opaque --http2`, `--future-flag`, `--unknown=value`, `--compressed --`,
	} {
		t.Run(opt, func(t *testing.T) {
			r, _ := parseTestCURL(t, `curl `+opt+` https://example.com/ok`)
			if r.HTTP.URL != "https://example.com/ok" || r.HTTP.Method != "GET" {
				t.Fatalf("option leaked into target: %+v", r.HTTP)
			}
		})
	}
	r, _ := parseTestCURL(t, `curl -sSLXpatch -H'X-Flag: yes' -m.75 --data-raw '-dfoo' --url='localhost:8888/api'`)
	p := testCURLPlan(t, r, nil)
	if p.URL != "http://localhost:8888/api" || p.Method != "PATCH" || p.Timeout != 750*time.Millisecond ||
		string(p.Body) != "-dfoo" || !slices.Contains(p.Headers, [2]string{"X-Flag", "yes"}) {
		t.Fatalf("short cluster or attached value lost: %+v", p)
	}
	for _, cmd := range []string{
		`curl --noproxy '*'`, `curl https://example.com --noproxy`, `curl https://example.com -sSH`,
		`curl --max-time oops https://example.com`, `curl --url=`, `curl -X '' https://example.com`,
		`curl https://example.com -d a=1 -F b=2`, `curl https://example.com --data-binary @one -d @two`,
		`curl https://example.com --next https://other.example.com`, `curl https://example.com -: https://other.example.com`,
		`curl https://example.com & curl https://other.example.com`, "curl https://example.com\ncurl https://other.example.com",
	} {
		if parsed, err := ParseCURLCommand(cmd, ImportOptions{}); err == nil && !parsed.Blocked {
			t.Errorf("accepted invalid or ambiguous command: %q", cmd)
		}
	}
}

func TestCURLDataOrderAndRoundTrip(t *testing.T) {
	for _, tc := range []struct{ name, flags, kind, body, ct string }{
		{"mixed form", `-d tag=one --data-urlencode 'tag=a &+b' -d tag=three --data-urlencode 'name%5B0%5D=中文'`,
			BodyURLEncoded, `tag=one&tag=a+%26%2Bb&tag=three&name%5B0%5D=%E4%B8%AD%E6%96%87`, "application/x-www-form-urlencoded"},
		{"pre-encoded", `-d 'a=%2f%20&b=1+2&a='`, BodyURLEncoded, `a=%2f%20&b=1+2&a=`, "application/x-www-form-urlencoded"},
		{"nameless", `--data-urlencode '=a +b'`, BodyText, `a+%2Bb`, "application/x-www-form-urlencoded"},
		{"literal at", `--data-raw '@literal'`, BodyText, `@literal`, "application/x-www-form-urlencoded"},
		{"JSON pieces", `--json '{"a":' --json '1}' -H 'Content-Type: application/problem+json'`, BodyJSON, `{"a":1}`, "application/problem+json"},
		{"invalid JSON", `--json 'not: valid JSON'`, BodyText, `not: valid JSON`, "application/json"},
		{"empty data", `--data ''`, BodyText, "", "application/x-www-form-urlencoded"},
		{"browser escapes", `--data-raw $'\u4e2d\u6587\x21'`, BodyText, "中文!", "application/x-www-form-urlencoded"},
		{"XML", `-H 'Content-Type: application/xml' --data-raw '<tag>text</tag>'`, BodyXML, `<tag>text</tag>`, "application/xml"},
		{"ANSI quoting", `-H 'Content-Type: text/plain' --data-raw $'one\'s\r\ntwo\t\\'`, BodyText, "one's\r\ntwo\t\\", "text/plain"},
		{"shell-looking literals", "-H 'Content-Type: text/plain' --data-raw '$(literal); `text` | <a> & $HOME'", BodyText, "$(literal); `text` | <a> & $HOME", "text/plain"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cmd := "curl https://example.com/path " + tc.flags
			for i := range 2 {
				r, bindings := parseTestCURL(t, cmd)
				p := testCURLPlan(t, r, bindings)
				if p.Method != "POST" || !p.HasBody || string(p.Body) != tc.body || r.HTTP.Body.Type != tc.kind || !slices.Contains(p.Headers, [2]string{"Content-Type", tc.ct}) {
					t.Fatalf("pass %d: %q got %+v; body=%q", i, cmd, p, p.Body)
				}
				out, err := ExportCURL(nil, &RequestEntry{Request: r}, "", bindings)
				if err != nil {
					t.Fatal(err)
				}
				cmd = out.Command
			}
		})
	}
}

func TestCURLQueryMethodAndHeaders(t *testing.T) {
	r, _ := parseTestCURL(t, `curl -sSIG 'https://example.com/items?tag=x#section' -d tag=one --data-urlencode 'tag=two + &' -d tag=three`)
	wantQuery := []KV{{Name: "tag", Value: "x"}, {Name: "tag", Value: "one"}, {Name: "tag", Value: "two + &"}, {Name: "tag", Value: "three"}}
	if r.HTTP.Method != "HEAD" || r.HTTP.Body != nil || !slices.Equal(r.HTTP.Query, wantQuery) {
		t.Fatalf("HEAD with GET data: %+v", r.HTTP)
	}
	out, err := ExportCURL(nil, &RequestEntry{Request: r}, "", nil)
	if err != nil || !strings.Contains(out.Command, "--head") || !strings.Contains(out.Command, "?tag=x&tag=one&tag=two+%2B+%26&tag=three#section") {
		t.Fatalf("HEAD export: %+v %v", out, err)
	}
	r, _ = parseTestCURL(t, `curl -XPUT --url-query 'q=a+b&c' --url-query '+tag=a%2Fb&tag=' \
		--url 'https://example.com/' --json '{}' -H 'Accept: custom' -H 'X-Empty;' -H 'Content-Type:' -H 'User-Agent:'`)
	p := testCURLPlan(t, r, nil)
	if p.Method != "PUT" || !slices.Equal(p.Query, [][2]string{{"q", "a+b&c"}, {"tag", "a/b"}, {"tag", ""}}) ||
		!slices.Equal(p.Headers, [][2]string{{"Accept", "custom"}, {"X-Empty", ""}}) || !p.HasBody {
		t.Fatalf("query and custom headers: %+v", p)
	}
	out, err = ExportCURL(nil, &RequestEntry{Request: r}, "", nil)
	if err != nil || !strings.Contains(out.Command, "'X-Empty;'") || !strings.Contains(out.Command, "'Content-Type:'") || !strings.Contains(out.Command, "'User-Agent:'") {
		t.Fatalf("empty vs suppressed headers: %+v / %v", out, err)
	}
}

func TestCURLDetectAndParseCopies(t *testing.T) {
	for _, cmd := range []string{
		"\ufeff# Copy\r\n/usr/bin/curl -sS \\\r\n 'https://example.com' --data-raw 'a\r\nb'",
		"curl.exe\t--noproxy \"*\" ^\r\n  \"https://example.com\" --data-raw \"a\r\nb\"",
	} {
		format, _, err := DetectInteropFormat([]byte(cmd), "")
		if err != nil || format != FormatCURL {
			t.Fatalf("detect: %s %v", format, err)
		}
		r, _ := parseTestCURL(t, cmd)
		if r.HTTP.URL != "https://example.com" || BodyEditText(r.HTTP.Body) != "a\r\nb" {
			t.Fatalf("copy changed: %+v", r.HTTP)
		}
	}
}

func TestCURLAPITokenLocationsAndRedaction(t *testing.T) {
	for _, loc := range []string{"header", "cookie", "query"} {
		t.Run(loc, func(t *testing.T) {
			r := &Request{
				HTTP: &HTTPDef{
					Method:  "GET",
					URL:     "https://user:urlpass@example.com/path?token=inlinevalue#frag",
					Headers: []KV{{Name: "Cookie", Value: "sid=privatecookie"}},
					Query:   []KV{{Name: "q", Value: "one two"}},
				},
				Variables: map[string]string{"keyName": "client-id"},
				Auth: &AuthRef{Mode: "inline", Inline: &AuthScheme{
					Type: "apikey", Name: "{{keyName}}", Value: "{{secret.key}}", In: loc,
				}},
			}
			entry := &RequestEntry{Request: r}
			values := MapSecrets{"key": "private+key"}
			out, err := ExportCURL(nil, entry, "", values)
			if err != nil {
				t.Fatal(err)
			}
			want := map[string]string{
				"header": "client-id: private+key",
				"cookie": "Cookie: sid=privatecookie; client-id=private+key",
				"query":  "q=one+two&client-id=private%2Bkey#frag",
			}[loc]
			if !strings.Contains(out.Command, want) || strings.Contains(fmt.Sprint(out.Notes), "private+key") {
				t.Fatalf("bad placement: %+v", out)
			}
			safe, err := ExportRedactedCURL(nil, entry, "", values)
			if err != nil {
				t.Fatal(err)
			}
			for _, private := range []string{"urlpass", "inlinevalue", "privatecookie", "private+key", url.QueryEscape("private+key")} {
				if strings.Contains(fmt.Sprint(safe), private) {
					t.Fatalf("redacted export leaked %q", private)
				}
			}
		})
	}
}

func TestCURLImportProtectsSensitiveQueryAndDiagnostics(t *testing.T) {
	bindings := MapSecrets{}
	parsed, err := ParseCURLCommand(`curl --proxy-user 'ignored:proxyvalue' \
		'demo:urlpass@example.com/path?token=first-demo-value&token=second-demo-value' \
		-H 'X-Api-Key: key-one' -H 'X-Api-Key: key-two' -b 'a=1' -b 'b=2' \
		'https://ignored.example.com/?token=unused'`, ImportOptions{CaptureSecret: func(k, v string) { bindings[k] = v }})
	if err != nil {
		t.Fatal(err)
	}
	b, err := MergeRequestYAML(nil, parsed.Request)
	if err != nil {
		t.Fatal(err)
	}
	for _, raw := range []string{"urlpass", "first-demo-value", "second-demo-value", "unused", "key-one", "key-two", "proxyvalue", "a=1", "b=2"} {
		if strings.Contains(string(b)+fmt.Sprint(parsed.Losses), raw) {
			t.Fatalf("leaked %s into shared file or notes", raw)
		}
	}
	p := testCURLPlan(t, parsed.Request, bindings)
	if p.URL != "http://example.com/path" ||
		!slices.Equal(p.Query, [][2]string{{"token", "first-demo-value"}, {"token", "second-demo-value"}}) ||
		!slices.Contains(p.Headers, [2]string{"X-Api-Key", "key-one"}) || !slices.Contains(p.Headers, [2]string{"X-Api-Key", "key-two"}) ||
		!slices.Contains(p.Headers, [2]string{"Cookie", "a=1; b=2"}) {
		t.Fatalf("wrong request credentials: %+v", p)
	}
}

func TestCURLJSONUsesSendEncoding(t *testing.T) {
	b, err := ParseBodyText(BodyJSON, `{"text":"{{nested}}","items":[{"password":"privatepass"}],"id":9007199254740993}`)
	if err != nil {
		t.Fatal(err)
	}
	r := &Request{
		HTTP:      &HTTPDef{Method: "POST", URL: "https://example.com/[items]", Body: b},
		Variables: map[string]string{"nested": "{{msg}}", "msg": "it's \"quoted\"\n中文\\"},
		Timeout:   "1250ms",
	}
	out, err := ExportCURL(nil, &RequestEntry{Request: r}, "", nil)
	if err != nil || !strings.Contains(out.Command, "--globoff") || !strings.Contains(out.Command, "--max-time 1.25") ||
		!strings.Contains(out.Command, "Content-Type: application/json") {
		t.Fatalf("export: %+v %v", out, err)
	}
	reimported, _ := parseTestCURL(t, out.Command)
	got, want := testCURLPlan(t, reimported, nil), testCURLPlan(t, r, nil)
	if !json.Valid(got.Body) || string(got.Body) != string(want.Body) || !strings.Contains(string(got.Body), "9007199254740993") {
		t.Fatalf("JSON mismatch %s vs %s", got.Body, want.Body)
	}
	safe, err := ExportRedactedCURL(nil, &RequestEntry{Request: r}, "", nil)
	if err != nil || strings.Contains(safe.Command, "privatepass") || !strings.Contains(safe.Command, "9007199254740993") {
		t.Fatalf("sensitive JSON: %+v / %v", safe, err)
	}
}

func TestCURLMultipartTextFilesAndBoundary(t *testing.T) {
	r, _ := parseTestCURL(t, `curl 'https://example.com/upload' -H 'Content-Type: multipart/form-data; boundary=stale' \
		--form-string 'message=@literal;type=none' --form-string 'second=<literal' \
		-F 'typed="@data;more";type=text/plain;charset=utf-8' \
		-F 'attachment=@"/tmp/test;doc.txt";filename="name;\"q\".txt";type=text/plain'`)
	for pass := range 2 {
		tb, err := InspectBody(r.HTTP.Body)
		if err != nil || tb.Kind != BodyFormData || len(tb.MultipartParts) != 4 {
			t.Fatalf("pass %d: multipart: %+v / %v", pass, tb, err)
		}
		parts := tb.MultipartParts
		if parts[0].Value != "@literal;type=none" || parts[1].Value != "<literal" || parts[2].Value != "@data;more" ||
			parts[2].ContentType != "text/plain;charset=utf-8" || parts[3].FileName != `name;"q".txt` || parts[3].LocalFile != "test_doc" {
			t.Fatalf("pass %d: multipart fields changed: %+v", pass, parts)
		}
		out, err := ExportCURL(nil, &RequestEntry{Request: r}, "", nil)
		if err != nil || strings.Contains(out.Command, "boundary=stale") || strings.Count(out.Command, "--form-string") != 2 ||
			!strings.Contains(out.Command, "<local:test_doc>") || len(out.Notes) != 1 {
			t.Fatalf("multipart export: %+v / %v", out, err)
		}
		r, _ = parseTestCURL(t, out.Command)
	}
}

func TestCURLFilesNeverReadOrMistakenForData(t *testing.T) {
	for _, tc := range []struct{ flags, method string }{
		{`--json '@/not-a-real-dir/input.json'`, "POST"},
		{`-T '/not-a-real-dir/input.txt'`, "PUT"},
		{`--data-binary '@/not-a-real-dir/input.bin'`, "POST"},
	} {
		r, _ := parseTestCURL(t, "curl https://example.com/upload "+tc.flags)
		if r.HTTP.Method != tc.method || r.HTTP.Body.File != "local:input" {
			t.Fatalf("%q: %+v", tc.flags, r.HTTP)
		}
		out, err := ExportCURL(nil, &RequestEntry{Request: r}, "", nil)
		if err != nil || !strings.Contains(out.Command, "--data-binary '@<local:input>'") || strings.Contains(out.Command, "not-a-real-dir") ||
			!slices.Equal(out.LocalFileSlots, []string{"input"}) {
			t.Fatalf("file handling %+v / %v", out, err)
		}
	}
}

func TestCURLImportDoesNotInheritProjectCredentials(t *testing.T) {
	p, err := NewProject(t.TempDir(), "project auth")
	if err != nil {
		t.Fatal(err)
	}
	p.File.Defaults = &Defaults{Auth: "project-auth"}
	p.AuthSchemes["project-auth"] = &AuthScheme{Type: "bearer", Token: "project-credential"}
	r, _ := parseTestCURL(t, `curl https://example.com/items`)
	out, err := ExportCURL(p, &RequestEntry{Request: r}, "", nil)
	if err != nil || strings.Contains(out.Command, "project-credential") {
		t.Fatalf("project credentials added: %+v / %v", out, err)
	}
}
