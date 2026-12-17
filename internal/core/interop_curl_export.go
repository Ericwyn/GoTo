package core

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"mime"
	"net/url"
	"slices"
	"strconv"
	"strings"
)

// ExportCURL builds a runnable POSIX-quoted curl command with variables and
// secrets resolved. It is intentionally unredacted and should only be shown to
// the local user who owns those credentials.
func ExportCURL(p *Project, entry *RequestEntry, envID string, secrets SecretProvider) (*CURLExportResult, error) {
	return ExportCURLWithOptions(p, entry, envID, secrets, CURLExportOptions{})
}

// ExportRedactedCURL builds a POSIX-quoted curl command for entry with all
// secrets and sensitive fields scrubbed via Redactor (`***` or `{{secret.name}}`).
func ExportRedactedCURL(p *Project, entry *RequestEntry, envID string, secrets SecretProvider) (*CURLExportResult, error) {
	return ExportCURLWithOptions(p, entry, envID, secrets, CURLExportOptions{Redact: true})
}

// CURLExportOptions selects a target shell independently of credential masking.
type CURLExportOptions struct {
	Shell  CURLShell
	Redact bool
}

// curlExportSecrets preserves secret references in the redacted preview and
// makes missing bindings visible instead of substituting an empty value.
type curlExportSecrets struct {
	provider SecretProvider
	redact   bool
	result   *CURLExportResult
}

func (s curlExportSecrets) Get(name string) (string, bool) {
	first := !slices.Contains(s.result.SecretRefs, name)
	if first {
		s.result.SecretRefs = append(s.result.SecretRefs, name)
	}
	if s.redact {
		if first {
			s.result.RedactedCount++
		}
	} else {
		if s.provider != nil {
			if value, ok := s.provider.Get(name); ok {
				return value, true
			}
		}
		if first {
			s.result.Notes = append(s.result.Notes, LossItem{Code: "curl-export-unresolved-value", Severity: LossWarning,
				Message: "missing secret; bind the placeholder before running curl"})
		}
	}
	return "{{secret." + name + "}}", true
}

// ExportCURLWithOptions builds one HTTP request, then renders its arguments
// for the chosen shell without ever passing them through a command interpreter.
func ExportCURLWithOptions(p *Project, entry *RequestEntry, envID string, secrets SecretProvider, opts CURLExportOptions) (*CURLExportResult, error) {
	redact := opts.Redact
	if entry == nil || entry.Request == nil || entry.Request.HTTP == nil || strings.EqualFold(entry.Request.Protocol, ProtocolWebSocket) {
		return nil, errors.New("HTTP request entry is required")
	}
	if p == nil || envID == "" {
		envID = defaultProjectEnvID(p)
	}
	vars, env, err := p.ResolveVarsWith(entry, envID, nil)
	if err != nil {
		return nil, err
	}
	effective, err := p.ResolveEffectiveAuth(entry, entry.Request)
	if err != nil {
		return nil, err
	}
	res := &CURLExportResult{}
	provider := curlExportSecrets{provider: secrets, redact: redact, result: res}
	r := NewResolver(vars, provider)
	auth := CloneAuthScheme(effective.Scheme)
	var basic string
	if auth != nil {
		switch strings.ToLower(strings.TrimSpace(auth.Type)) {
		case "basic":
			// Keep -u human-readable, including in a placeholder-only preview.
			user, err := r.Resolve(auth.Username)
			if err != nil {
				return nil, err
			}
			pass, err := r.Resolve(auth.Password)
			if err != nil {
				return nil, err
			}
			if redact {
				pass = res.maskCURLValue(pass)
			}
			basic, auth = user+":"+pass, nil
		case "api-key":
			auth.Type = "apikey"
		case "oauth2", "oidc":
			res.Notes = append(res.Notes, LossItem{Code: "curl-export-runtime-auth", Severity: LossWarning,
				Message: "runtime OAuth tokens are not fetched during export; supply Authorization before running curl"})
		}
	}

	// Use the same resolver, auth placement, JSON escaping, form encoding and
	// automatic media types as Send. Never open an attachment for a preview:
	// curl needs a path, and must generate its own multipart boundary.
	req := *entry.Request
	h := *req.HTTP
	req.HTTP = &h
	tb, err := InspectBody(h.Body)
	if err != nil {
		return nil, err
	}
	fileBody := tb.LocalFile != "" || tb.File != ""
	multipart := tb.Kind == BodyFormData
	if fileBody || multipart {
		h.Body = nil
	}
	plan, _, err := BuildTrackedPlan(&req, vars, provider, auth, nil)
	if err != nil {
		return nil, err
	}
	if fileBody {
		ct := map[string]string{
			BodyJSON: "application/json", BodyXML: "application/xml", BodyText: "text/plain; charset=utf-8",
			BodyURLEncoded: "application/x-www-form-urlencoded", BodyBinary: "application/octet-stream",
		}[tb.Kind]
		if tb.ContentType != "" {
			ct, err = r.Resolve(tb.ContentType)
			if err != nil {
				return nil, err
			}
		}
		plan.Headers = plannedBodyContentType(plan.Headers, &EncodedBody{HasBody: true, ContentType: ct}, h.DisabledAutoHeaders)
	}
	var red *Redactor
	if redact {
		red = NewRedactor()
		if env != nil && secrets != nil {
			for _, name := range env.Secrets {
				if value, ok := secrets.Get(name); ok {
					red.RegisterSecret(value)
				}
			}
		}
		if auth != nil && strings.EqualFold(strings.TrimSpace(auth.Type), "apikey") {
			key, err := r.Resolve(auth.Name)
			if err != nil {
				return nil, err
			}
			red.RegisterSensitiveKey(auth.In, key)
		}
		res.redactCURLPlan(plan, red, tb.Kind)
		basic = red.RedactString(basic)
	}
	var args []curlArg
	if plan.TimeoutExplicit {
		args = append(args, curlArg{"--max-time", strconv.FormatFloat(plan.Timeout.Seconds(), 'f', -1, 64)})
	}
	if basic != "" {
		args = append(args, curlArg{"-u", basic})
	}
	for _, h := range plan.Headers {
		if multipart && strings.EqualFold(h[0], "Content-Type") {
			continue
		}
		if !validCURLHeader(h[0], h[1]) {
			return nil, errors.New("invalid HTTP header for curl export")
		}
		line := h[0] + ": " + h[1]
		if h[1] == "" {
			line = h[0] + ";"
		}
		args = append(args, curlArg{"-H", line})
	}
	for _, name := range plan.DisabledAutoHeaders {
		if !hasHeaderKey(plan.Headers, name) || multipart && strings.EqualFold(name, "Content-Type") {
			args = append(args, curlArg{"-H", strings.TrimSpace(name) + ":"})
		}
	}
	switch {
	case multipart:
		for _, part := range tb.MultipartParts {
			if !part.IsEnabled() {
				continue
			}
			arg, err := res.curlFormArg(part, r, red)
			if err != nil {
				return nil, err
			}
			args = append(args, arg)
		}
	case fileBody:
		args = append(args, curlArg{"--data-binary", "@" + res.curlFile(tb.File, tb.LocalFile)})
	case plan.HasBody:
		args = append(args, curlArg{"--data-raw", string(plan.Body)})
	}
	headOnly := plan.Method == "HEAD" && !plan.HasBody && !fileBody && !multipart
	res.Command, err = formatCURLCommand(opts.Shell, plan.Method, headOnly, curlPlanURL(plan), args)
	if err != nil {
		return nil, err
	}
	return res, nil
}

func curlPlanURL(plan *Plan) string {
	if len(plan.Query) == 0 {
		return plan.URL
	}
	base, fragment, hasFragment := strings.Cut(plan.URL, "#")
	sep := "?"
	if strings.Contains(base, "?") {
		sep = "&"
		if strings.HasSuffix(base, "?") || strings.HasSuffix(base, "&") {
			sep = ""
		}
	}
	var b strings.Builder
	b.WriteString(base)
	for _, q := range plan.Query {
		b.WriteString(sep)
		b.WriteString(url.QueryEscape(q[0]))
		b.WriteByte('=')
		b.WriteString(url.QueryEscape(q[1]))
		sep = "&"
	}
	if hasFragment {
		b.WriteByte('#')
		b.WriteString(fragment)
	}
	return b.String()
}

func (res *CURLExportResult) maskCURLValue(value string) string {
	if value == "" || strings.HasPrefix(value, "{{secret.") && templatePattern.FindString(value) == value {
		return value
	}
	res.RedactedCount++
	return redactedMask
}

func (res *CURLExportResult) redactCURLPlan(plan *Plan, red *Redactor, kind string) {
	if u, err := url.Parse(plan.URL); err == nil {
		for key := range u.Query() {
			if isSensitiveKeyName(key) {
				red.RegisterSensitiveKey("query", key)
			}
		}
	}
	plan.URL = red.sanitizeURL(plan.URL)
	for i, q := range plan.Query {
		_, apiKey := red.sensitiveQuery[q[0]]
		if isSensitiveKeyName(q[0]) || apiKey {
			plan.Query[i][1] = res.maskCURLValue(q[1])
		} else {
			plan.Query[i][1] = red.RedactString(q[1])
		}
	}
	for i, h := range plan.Headers {
		key := strings.ToLower(h[0])
		_, apiKey := red.sensitiveHdrs[key]
		switch {
		case key == "authorization" && strings.HasPrefix(h[1], "Bearer "):
			plan.Headers[i][1] = "Bearer " + res.maskCURLValue(h[1][7:])
		case isSensitiveKeyName(key) || apiKey:
			plan.Headers[i][1] = res.maskCURLValue(h[1])
		default:
			plan.Headers[i][1] = red.RedactString(h[1])
		}
	}
	if plan.HasBody {
		switch kind {
		case BodyJSON:
			dec := json.NewDecoder(bytes.NewReader(plan.Body))
			dec.UseNumber()
			var obj any
			if dec.Decode(&obj) == nil {
				res.maskCURLJSON(obj)
				plan.Body, _ = json.Marshal(obj)
			}
		case BodyURLEncoded:
			pairs := strings.Split(string(plan.Body), "&")
			for i, pair := range pairs {
				k, _, _ := strings.Cut(pair, "=")
				if key, _ := url.QueryUnescape(k); isSensitiveKeyName(key) {
					pairs[i] = k + "=" + redactedMask
					res.RedactedCount++
				}
			}
			plan.Body = []byte(strings.Join(pairs, "&"))
		}
		plan.Body = []byte(red.RedactString(string(plan.Body)))
	}
}

func (res *CURLExportResult) maskCURLJSON(v any) {
	switch v := v.(type) {
	case map[string]any:
		for k, child := range v {
			if isSensitiveKeyName(k) {
				v[k] = redactedMask
				res.RedactedCount++
			} else {
				res.maskCURLJSON(child)
			}
		}
	case []any:
		for _, child := range v {
			res.maskCURLJSON(child)
		}
	}
}

func (res *CURLExportResult) curlFile(file, slot string) string {
	if slot == "" {
		return file
	}
	if !slices.Contains(res.LocalFileSlots, slot) {
		res.LocalFileSlots = append(res.LocalFileSlots, slot)
		res.Notes = append(res.Notes, LossItem{Code: "curl-export-local-slot", Severity: LossWarning, Field: slot,
			Message: fmt.Sprintf("replace <local:%s> with the local file path before running curl", slot)})
	}
	return "<local:" + slot + ">"
}

func (res *CURLExportResult) curlFormArg(p MultipartPart, r *Resolver, red *Redactor) (curlArg, error) {
	name, err := r.Resolve(p.Name)
	if err != nil {
		return curlArg{}, err
	}
	if name == "" || strings.ContainsAny(name, "=\r\n") {
		return curlArg{}, errors.New("invalid curl form field name")
	}
	ct, err := r.Resolve(p.ContentType)
	if err != nil {
		return curlArg{}, err
	}
	var value string
	if p.EffectiveKind() == "file" {
		ref, err := p.ResolveFileRef()
		if err != nil {
			return curlArg{}, err
		}
		value = "@" + quoteCURLFormValue(res.curlFile(ref.Path, ref.Slot))
		if p.FileName != "" {
			filename, err := r.Resolve(p.FileName)
			if err != nil {
				return curlArg{}, err
			}
			if strings.ContainsAny(filename, "\r\n") {
				return curlArg{}, errors.New("invalid curl multipart filename")
			}
			value += ";filename=" + quoteCURLFormValue(filename)
		}
	} else {
		value, err = r.Resolve(p.Value)
		if err != nil {
			return curlArg{}, err
		}
		if red != nil && isSensitiveKeyName(name) {
			value = res.maskCURLValue(value)
		} else {
			value = red.RedactString(value)
		}
		if ct == "" {
			// Shell quotes alone do not prevent -F from reading @file or <file.
			return curlArg{"--form-string", name + "=" + value}, nil
		}
		value = quoteCURLFormValue(value)
	}
	if ct != "" {
		// A curl -F type can contain MIME parameters, but must not introduce
		// another file or a curl-specific directive such as headers=@file.
		_, params, err := mime.ParseMediaType(ct)
		if err != nil || strings.ContainsAny(ct, ",\r\n") || params["headers"] != "" || params["filename"] != "" || params["encoder"] != "" || params["type"] != "" {
			return curlArg{}, errors.New("invalid or unsupported curl form part content type")
		}
		value += ";type=" + ct
	}
	return curlArg{"-F", name + "=" + value}, nil
}

func quoteCURLFormValue(s string) string {
	return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(s) + `"`
}
