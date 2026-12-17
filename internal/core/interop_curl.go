package core

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

// CURLParsed holds the structured result of parsing a curl command in pure Go
// without invoking any shell or external process.
type CURLParsed struct {
	Request        *Request
	Variables      []VariableSourceNote
	SecretBindings []string
	LocalFileSlots []string
	Losses         []LossItem
	Blocked        bool
}

// CURLExportResult holds a curl command ready for preview or clipboard copy,
// along with redaction and compatibility notes.
type CURLExportResult struct {
	Command        string     `json:"command" yaml:"command"`
	RedactedCount  int        `json:"redactedCount" yaml:"redactedCount"`
	SecretRefs     []string   `json:"secretRefs,omitempty" yaml:"secretRefs,omitempty"`
	LocalFileSlots []string   `json:"localFileSlots,omitempty" yaml:"localFileSlots,omitempty"`
	Notes          []LossItem `json:"notes,omitempty" yaml:"notes,omitempty"`
}

func looksLikeCURLInput(raw string) bool {
	for line := range strings.SplitSeq(strings.TrimPrefix(raw, "\ufeff"), "\n") {
		t := strings.TrimSpace(line)
		if t == "" || strings.HasPrefix(t, "#") {
			continue
		}
		return startsCURLCommand(t)
	}
	return false
}

func startsCURLCommand(line string) bool {
	if idx := strings.IndexAny(line, " \t\r\n\\"); idx >= 0 {
		line = line[:idx]
	}
	cmd := filepath.Base(strings.Trim(line, `"'`))
	return strings.EqualFold(cmd, "curl") || strings.EqualFold(cmd, "curl.exe")
}

// StageCURLImport parses a curl command string in pure Go and stages the
// resulting request creation/update into a ChangeSet preview.
func StageCURLImport(p *Project, raw string, opts ImportOptions) (*ImportPlan, error) {
	if p == nil || p.Store == nil {
		return nil, errors.New("target project is required")
	}
	// Repeated cURL imports are a normal workflow: keep each import as an
	// independent copy instead of blocking on the first one. Callers can still
	// select fail/skip/overwrite explicitly.
	if opts.ConflictPolicy == "" {
		opts.ConflictPolicy = ConflictRenameNewID
	}
	opts = opts.normalized()
	targetDir, err := normalizeTargetCollectionFolder(opts.TargetFolderRel)
	if err != nil {
		return nil, fmt.Errorf("invalid target folder: %w", err)
	}

	parsed, err := ParseCURLCommand(raw, opts)
	if err != nil {
		return nil, err
	}

	req := parsed.Request
	if opts.DefaultRequestName != "" {
		req.Name = strings.TrimSpace(opts.DefaultRequestName)
	}
	slug := sanitizeSlug(req.Name, "curl-request")
	desiredID := "req-" + slug

	// Seed the in-batch ID set from disk as well as memory so a request file
	// that exists on disk but was not reloaded into p.Requests cannot be reused.
	diskIDs := diskRequestIDs(p)
	usedIDs := make(map[string]bool, len(diskIDs))
	for id := range diskIDs {
		usedIDs[id] = true
	}
	usedPaths := make(map[string]bool)
	finalID, finalRel, action, baseline, conflictMsg := resolveEntityCollision(
		p,
		opts.ConflictPolicy,
		"request",
		desiredID,
		targetDir,
		".request.yaml",
		usedIDs,
		usedPaths,
	)
	req.ID = finalID
	req.SchemaVersion = SupportedSchemaVersion

	cs := p.Store.NewChangeSet()
	var conflicts []string
	if conflictMsg != "" {
		conflicts = append(conflicts, conflictMsg)
	}

	if !parsed.Blocked && action != "conflict" && action != "skip" {
		var existingBytes []byte
		if action == "update" && p.Store.Exists(finalRel) {
			existingBytes, _, _ = p.Store.Read(finalRel)
		}
		yamlBytes, err := MergeRequestYAML(existingBytes, req)
		if err != nil {
			return nil, fmt.Errorf("encode imported curl request: %w", err)
		}
		switch action {
		case "update":
			cs.Update(finalRel, yamlBytes, baseline)
		default:
			cs.Create(finalRel, yamlBytes)
		}
	}

	// If secrets were discovered and TargetEnvID is specified (or default env exists),
	// declare secret slots in that environment without writing secret values.
	if !parsed.Blocked && len(parsed.SecretBindings) > 0 {
		envID := strings.TrimSpace(opts.TargetEnvID)
		if envID == "" {
			envID = defaultProjectEnvID(p)
		}
		if envID != "" {
			if err := stageSecretSlotsOnEnv(p, cs, envID, parsed.SecretBindings, usedPaths); err != nil {
				parsed.Losses = append(parsed.Losses, LossItem{
					Code:     "curl-env-secret-slot-note",
					Severity: LossWarning,
					Message:  fmt.Sprintf("could not stage secret slot names into environment %q: %v", envID, err),
				})
			}
		}
	}

	changePreviews, err := cs.Preview()
	if err != nil {
		return nil, err
	}

	reqMethod := "GET"
	reqURL := ""
	if req.HTTP != nil {
		reqMethod = req.HTTP.Method
		reqURL = req.HTTP.URL
	}

	canApply := !parsed.Blocked && len(conflicts) == 0 && len(changePreviews) > 0
	summary := fmt.Sprintf("cURL import: %s %s -> %s", reqMethod, opts.Redactor.RedactString(reqURL), filepath.ToSlash(finalRel))
	if parsed.Blocked {
		summary = "cURL import blocked by unsafe shell construct or invalid invocation"
	} else if len(conflicts) > 0 {
		summary = fmt.Sprintf("cURL import blocked by %d conflict(s)", len(conflicts))
	}

	for i := range parsed.Losses {
		parsed.Losses[i].Message = opts.Redactor.RedactString(parsed.Losses[i].Message)
	}

	preview := ImportPreview{
		Format:         FormatCURL,
		FormatVersion:  "cli",
		Summary:        summary,
		ConflictPolicy: opts.ConflictPolicy,
		Changes:        changePreviews,
		IDMappings: []IDMapping{
			{
				EntityKind: "request",
				SourceID:   desiredID,
				TargetID:   finalID,
				SourcePath: "curl",
				TargetPath: filepath.ToSlash(finalRel),
				Action:     action,
				Renamed:    finalID != desiredID,
			},
		},
		Variables:      parsed.Variables,
		SecretBindings: parsed.SecretBindings,
		LocalFileSlots: parsed.LocalFileSlots,
		Losses:         parsed.Losses,
		Conflicts:      conflicts,
		CanApply:       canApply,
	}

	return &ImportPlan{
		project:      p,
		changeSet:    cs,
		preview:      preview,
		redactor:     opts.Redactor,
		importedReqs: []string{finalID},
	}, nil
}

// ParseCURLCommand tokenizes and interprets a curl command in pure Go without
// ever invoking a shell or external binary.
func ParseCURLCommand(raw string, opts ImportOptions) (*CURLParsed, error) {
	opts = opts.normalized()
	tokens, lexLosses, blocked, err := tokenizeCURL(raw)
	if err != nil {
		return nil, err
	}
	if len(tokens) == 0 {
		return nil, errors.New("empty curl command")
	}

	cmd := strings.ToLower(filepath.Base(tokens[0]))
	if cmd != "curl" && cmd != "curl.exe" {
		return nil, fmt.Errorf("expected curl command, got %q", tokens[0])
	}

	out := &CURLParsed{
		Losses:  lexLosses,
		Blocked: blocked,
	}

	var (
		explicitMethod, timeout     string
		forceGet, forceHead         bool
		headers, defaults, urlQuery []KV
		disabled, cookies           []string
		suppressAccept              bool
		hasData, hasJSON, upload    bool
		data                        strings.Builder
		formParts                   []MultipartPart
		fileSlot                    string
	)

	secretSet := make(map[string]string)
	slotSet := make(map[string]string)
	addSecretSlot := func(slot, rawVal, scope, src string) string {
		slot = sanitizeSecretSlotName(slot, "imported_secret")
		base := slot
		for i := 2; secretSet[slot] != "" && secretSet[slot] != rawVal; i++ {
			slot = fmt.Sprintf("%s_%d", base, i)
		}
		if rawVal != "" {
			opts.Redactor.RegisterSecret(rawVal)
			if opts.CaptureSecret != nil {
				opts.CaptureSecret(slot, rawVal)
			}
		}
		if _, exists := secretSet[slot]; !exists {
			secretSet[slot] = rawVal
			out.SecretBindings = append(out.SecretBindings, slot)
		}
		ref := "{{secret." + slot + "}}"
		out.Variables = append(out.Variables, VariableSourceNote{
			Name:          slot,
			Scope:         scope,
			Source:        src,
			IsSecret:      true,
			MappedRef:     ref,
			MaskedPreview: redactedMask,
		})
		return ref
	}
	addLocalSlot := func(rawPath, field string) string {
		base := filepath.Base(strings.ReplaceAll(rawPath, "\\", "/"))
		slot := sanitizeSecretSlotName(strings.TrimSuffix(base, filepath.Ext(base)), "attachment")
		if s, ok := strings.CutPrefix(rawPath, "<local:"); ok && strings.HasSuffix(s, ">") && ValidateLocalSlot(s[:len(s)-1]) == nil {
			slot = s[:len(s)-1]
		}
		stem := slot
		for i := 2; slotSet[slot] != "" && slotSet[slot] != rawPath; i++ {
			slot = fmt.Sprintf("%s_%d", stem, i)
		}
		if _, exists := slotSet[slot]; !exists {
			slotSet[slot] = rawPath
			out.LocalFileSlots = append(out.LocalFileSlots, slot)
		}
		out.Losses = append(out.Losses, LossItem{
			Code:     "curl-host-file-to-local-slot",
			Severity: LossSecurityScrubbed,
			Field:    field,
			Message:  fmt.Sprintf("host file reference converted to logical slot %s (bind local file before sending)", FormatLocalFileRef(slot)),
		})
		return slot
	}

	cookieValue := func(value string) string {
		if value == "" || !opts.ScrubSecretsToRefs || templatePattern.MatchString(value) {
			return value
		}
		out.Losses = append(out.Losses, LossItem{Code: "curl-cookie-scrubbed", Severity: LossSecurityScrubbed, Field: "Cookie",
			Message: "inline Cookie scrubbed to secret reference; raw cookies are not persisted in shared requests"})
		return addSecretSlot("cookie_header", value, "header", "curl-header")
	}

	args, err := parseCURLArgs(tokens[1:])
	if err != nil {
		return nil, err
	}
	targetURL, extraURL, err := curlTarget(args)
	if err != nil {
		return nil, err
	}
	if extraURL {
		out.Losses = append(out.Losses, LossItem{Code: "curl-extra-url-ignored", Severity: LossWarning,
			Message: "additional URL ignored; single-request import uses the first URL"})
	}
	targetURL, fragment, hasFragment := strings.Cut(targetURL, "#")
	baseURL, queryParams, urlLoss := splitCURLTargetURL(targetURL)
	if hasFragment {
		baseURL += "#" + fragment
	}
	if urlLoss != nil {
		// Don't echo userinfo, tokens or the raw query into draft diagnostics.
		urlLoss.Message = "URL had no scheme; defaulted to http://"
		out.Losses = append(out.Losses, *urlLoss)
	}
	// A pasted command without credentials must not silently inherit the
	// current project's default credentials for an unrelated destination.
	authRef := &AuthRef{Mode: "none"}
	setBasic := func(user, pass string) {
		opts.Redactor.RegisterBasicPair(user, pass)
		if pass != "" && opts.ScrubSecretsToRefs && !templatePattern.MatchString(pass) {
			pass = addSecretSlot("basic_password", pass, "request-auth", "curl-auth")
		}
		authRef = &AuthRef{Mode: "inline", Inline: &AuthScheme{Type: "basic", Username: user, Password: pass}}
	}
	if u, err := url.Parse(baseURL); err == nil && u.User != nil {
		pass, _ := u.User.Password()
		setBasic(u.User.Username(), pass)
		u.User = nil
		baseURL = u.String()
	} else if err != nil && strings.Contains(baseURL, "@") {
		return nil, errors.New("invalid curl URL credentials")
	}

	for _, arg := range args {
		flagName, v := arg.name, arg.value
		switch flagName {
		case "", "--url": // already collected above
		case "-X", "--request":
			explicitMethod = strings.ToUpper(strings.TrimSpace(v))
			if err := ValidateHTTPMethod(explicitMethod); err != nil {
				return nil, errors.New("invalid curl request method")
			}
		case "-G", "--get", "--no-get":
			forceGet = flagName != "--no-get"
		case "-I", "--head", "--no-head":
			forceHead = flagName != "--no-head"
		case "-m", "--max-time":
			d, err := time.ParseDuration(v + "s")
			if err != nil || d < 0 || strings.Trim(v, "0123456789.") != "" {
				return nil, errors.New("invalid curl --max-time; expected seconds")
			}
			timeout = ""
			if d > 0 {
				timeout = d.String()
			} else {
				out.Losses = append(out.Losses, LossItem{Code: "curl-no-timeout", Severity: LossWarning, Field: flagName,
					Message: "--max-time 0 cannot disable GoTo's default timeout"})
			}
		case "-H", "--header":
			if strings.HasPrefix(strings.TrimSpace(v), "@") {
				out.Losses = append(out.Losses, LossItem{Code: "curl-header-file-unsupported", Severity: LossUnsupported, Field: flagName,
					Message: "reading headers from a file is blocked for host safety"})
				continue
			}
			k, val, ok := parseHeaderLine(v)
			if !ok || !validCURLHeader(k, val) {
				out.Losses = append(out.Losses, LossItem{Code: "curl-header-malformed", Severity: LossWarning, Field: flagName,
					Message: "ignored malformed header"})
				continue
			}
			// In curl "Name:" suppresses a default; "Name;" sends an empty field.
			if val == "" && strings.HasSuffix(strings.TrimSpace(v), ":") {
				if ValidateDisabledAutoHeaders([]string{k}) == nil && !AutoHeaderDisabled(disabled, k) {
					disabled = append(disabled, k)
				}
				if strings.EqualFold(k, "Accept") {
					suppressAccept = true
				}
				continue
			}
			if strings.EqualFold(k, "Authorization") {
				if auth := parseAuthorizationHeaderToAuth(val, opts.ScrubSecretsToRefs, addSecretSlot, opts.Redactor); auth != nil {
					authRef = auth
					continue
				}
			}
			if strings.EqualFold(k, "Cookie") {
				val = cookieValue(val)
			} else if isSensitiveKeyName(k) && opts.ScrubSecretsToRefs && !templatePattern.MatchString(val) && val != "" {
				opts.Redactor.RegisterSensitiveKey("header", k)
				val = addSecretSlot(k, val, "header", "curl-header")
			}
			headers = append(headers, KV{Name: k, Value: val})
		case "-b", "--cookie":
			if !strings.Contains(v, "=") && !templatePattern.MatchString(v) {
				out.Losses = append(out.Losses, LossItem{Code: "curl-cookie-file-unsupported", Severity: LossUnsupported, Field: flagName,
					Message: "cookie files are not read during import"})
				continue
			}
			cookies = append(cookies, v)
		case "-u", "--user":
			user, pass, _ := strings.Cut(v, ":")
			setBasic(user, pass)
		case "--oauth2-bearer":
			if strings.TrimSpace(v) == "" {
				return nil, errors.New("empty curl bearer token")
			}
			authRef = parseAuthorizationHeaderToAuth("Bearer "+v, opts.ScrubSecretsToRefs, addSecretSlot, opts.Redactor)
		case "-A", "--user-agent":
			if v == "" {
				disabled = append(disabled, "User-Agent")
			} else {
				defaults = upsertHeaderKV(defaults, "User-Agent", v)
			}
		case "-e", "--referer":
			defaults = upsertHeaderKV(defaults, "Referer", v)
		case "-r", "--range":
			defaults = upsertHeaderKV(defaults, "Range", "bytes="+v)
		case "--url-query":
			part, raw := strings.CutPrefix(v, "+")
			if !raw {
				part, err = curlEncodeData(v)
				if err != nil {
					return nil, err
				}
			}
			urlQuery = append(urlQuery, parseFormURLEncodedKVs(part)...)
		case "-T", "--upload-file":
			if fileSlot != "" {
				return nil, errCURLMixedBody
			}
			upload = true
			fileSlot = addLocalSlot(v, flagName)
		case "-d", "--data", "--data-ascii", "--data-binary", "--data-raw", "--data-urlencode", "--json":
			hasJSON = hasJSON || flagName == "--json"
			if flagName == "--data-urlencode" {
				v, err = curlEncodeData(v)
				if err != nil {
					return nil, err
				}
			} else if flagName != "--data-raw" && strings.HasPrefix(v, "@") {
				if fileSlot != "" {
					return nil, errCURLMixedBody
				}
				fileSlot = addLocalSlot(v[1:], flagName)
				continue
			}
			if data.Len() > 0 && flagName != "--json" {
				data.WriteByte('&')
			}
			data.WriteString(v)
			hasData = true // an explicitly empty body still implies POST
		case "-F", "--form", "--form-string":
			part, err := parseCURLFormPart(v, flagName == "--form-string", addLocalSlot)
			if err != nil {
				return nil, err
			}
			formParts = append(formParts, part)
		case "--compressed":
			out.Losses = append(out.Losses, LossItem{Code: "curl-compressed-note", Severity: LossInfo, Field: flagName,
				Message: "--compressed acknowledged; GoTo transport negotiates compression automatically"})
		case "--noproxy":
			out.Losses = append(out.Losses, LossItem{Code: "curl-flag-unsupported", Severity: LossUnsupported, Field: flagName,
				Message: "curl option --noproxy is not imported; requests still use GoTo's proxy settings"})
		case "-s", "--silent", "-S", "--show-error", "-v", "--verbose", "-i", "--include", "--show-headers", "-g", "--globoff":
		default:
			out.Losses = append(out.Losses, LossItem{Code: "curl-flag-unsupported", Severity: LossUnsupported, Field: flagName,
				Message: fmt.Sprintf("curl option %s is not imported; check runtime settings", flagName)})
		}
	}
	if len(cookies) > 0 && findHeaderValue(headers, "Cookie") == "" {
		headers = append(headers, KV{Name: "Cookie", Value: cookieValue(strings.Join(cookies, "; "))})
	}
	for _, h := range defaults {
		if !AutoHeaderDisabled(disabled, h.Name) {
			headers = ensureHeaderKV(headers, h.Name, h.Value)
		}
	}
	if hasJSON {
		if !AutoHeaderDisabled(disabled, "Content-Type") {
			headers = ensureHeaderKV(headers, "Content-Type", "application/json")
		}
		if !suppressAccept {
			headers = ensureHeaderKV(headers, "Accept", "application/json")
		}
	}
	if (fileSlot != "" && (hasData || forceGet)) || (len(formParts) > 0 && (hasData || fileSlot != "" || forceGet)) {
		return nil, errCURLMixedBody
	}
	if forceGet && hasData {
		// curl uses the -G data instead of --url-query when both are set.
		queryParams = append(queryParams, parseFormURLEncodedKVs(data.String())...)
		hasData = false
	} else {
		queryParams = append(queryParams, urlQuery...)
	}
	for i, q := range queryParams {
		if isSensitiveKeyName(q.Name) && q.Value != "" && opts.ScrubSecretsToRefs && !templatePattern.MatchString(q.Value) {
			queryParams[i].Value = addSecretSlot("query_"+q.Name, q.Value, "query", "curl-query")
		}
	}
	method := explicitMethod
	if method == "" {
		switch {
		case forceHead:
			method = "HEAD"
		case upload:
			method = "PUT"
		case hasData || len(formParts) > 0 || fileSlot != "":
			method = "POST"
		default:
			method = "GET"
		}
	}
	var bodyCfg *Body
	switch {
	case len(formParts) > 0:
		bodyCfg, err = (&TypedBody{Kind: BodyFormData, MultipartParts: formParts}).ToBody()
	case fileSlot != "":
		bodyCfg, err = (&TypedBody{Kind: BodyBinary, LocalFile: fileSlot}).ToBody()
	case hasData:
		ct := findHeaderValue(headers, "Content-Type")
		if hasJSON && ct == "" {
			ct = "application/json"
		}
		bodyCfg, err = buildCURLBody(data.String(), ct)
	}
	if err != nil {
		return nil, err
	}
	// --data defaults to this media type even for plain strings or files.
	if !AutoHeaderDisabled(disabled, "Content-Type") {
		switch {
		case upload:
			if findHeaderValue(headers, "Content-Type") == "" {
				disabled = append(disabled, "Content-Type")
			}
		case hasData || fileSlot != "":
			if bodyCfg.Type != BodyURLEncoded {
				headers = ensureHeaderKV(headers, "Content-Type", "application/x-www-form-urlencoded")
			}
		}
	}

	reqName := deriveRequestNameFromURL(method, baseURL)
	req := &Request{
		SchemaVersion: SupportedSchemaVersion,
		ID:            "req-" + sanitizeSlug(reqName, "curl-request"),
		Name:          reqName,
		Protocol:      "http",
		Timeout:       timeout,
		HTTP: &HTTPDef{
			Method:              method,
			URL:                 baseURL,
			Query:               queryParams,
			Headers:             headers,
			Body:                bodyCfg,
			DisabledAutoHeaders: disabled,
		},
		Auth: authRef,
	}

	out.Request = req
	return out, nil
}

func tokenizeCURL(raw string) (tokens []string, losses []LossItem, blocked bool, err error) {
	src := strings.TrimPrefix(raw, "\ufeff")

	var cur strings.Builder
	inToken := false
	inSingle := false
	inDouble := false
	inAnsiSingle := false

	for i := 0; i < len(src); i++ {
		ch := src[i]

		if inSingle {
			if ch == '\'' {
				inSingle = false
			} else {
				cur.WriteByte(ch)
			}
			continue
		}

		if inAnsiSingle {
			if ch == '\'' {
				inAnsiSingle = false
				continue
			}
			if ch == '\\' && i+1 < len(src) {
				i++
				switch src[i] {
				case 'n':
					cur.WriteByte('\n')
				case 'r':
					cur.WriteByte('\r')
				case 't':
					cur.WriteByte('\t')
				case 'a', 'b', 'f', 'v', 'x', 'u', 'U':
					// ANSI-C escapes in browser-generated bash copies. Preserve
					// unknown or incomplete escapes instead of dropping bytes.
					if v, multi, tail, e := strconv.UnquoteChar(src[i-1:], '\''); e == nil {
						if multi {
							cur.WriteRune(v)
						} else {
							cur.WriteByte(byte(v))
						}
						i = len(src) - len(tail) - 1
					} else {
						cur.WriteString(src[i-1 : i+1])
					}
				case '\\', '\'', '"':
					cur.WriteByte(src[i])
				default:
					cur.WriteByte('\\')
					cur.WriteByte(src[i])
				}
				continue
			}
			cur.WriteByte(ch)
			continue
		}

		// Recognize both line endings without changing literal CRLF bytes in
		// quoted payloads. curl.exe copies can also use cmd's caret continuation.
		if ch == '\\' || (ch == '^' && !inDouble && len(tokens) > 0 && strings.EqualFold(tokens[0], "curl.exe")) {
			if strings.HasPrefix(src[i+1:], "\r\n") {
				i += 2
				continue
			}
			if strings.HasPrefix(src[i+1:], "\n") {
				i++
				continue
			}
		}

		if inDouble {
			if ch == '"' {
				inDouble = false
				continue
			}
			if ch == '\\' && i+1 < len(src) {
				next := src[i+1]
				if next == '"' || next == '\\' || next == '$' || next == '`' {
					cur.WriteByte(next)
					i++
					continue
				}
			}
			if ch == '`' || (ch == '$' && i+1 < len(src) && src[i+1] == '(') {
				blocked = true
				losses = append(losses, LossItem{
					Code:     "curl-shell-construct-blocked",
					Severity: LossBlocked,
					Message:  "shell command substitution ($(...) or backticks) inside double quotes is blocked; GoTo never executes shell subcommands",
				})
			}
			cur.WriteByte(ch)
			continue
		}

		if ch == '\\' {
			if i+1 < len(src) {
				i++
				inToken = true
				cur.WriteByte(src[i])
				continue
			}
			continue
		}

		if ch == '#' && !inToken {
			for i < len(src) && src[i] != '\n' {
				i++
			}
			continue
		}

		if ch == '$' && i+1 < len(src) && src[i+1] == '\'' {
			inToken = true
			inAnsiSingle = true
			i++
			continue
		}

		if ch == '`' || (ch == '$' && i+1 < len(src) && src[i+1] == '(') {
			blocked = true
			losses = append(losses, LossItem{
				Code:     "curl-shell-construct-blocked",
				Severity: LossBlocked,
				Message:  "shell command substitution ($(...) or backticks) is blocked; GoTo never invokes a shell",
			})
			inToken = true
			cur.WriteByte(ch)
			continue
		}

		chain := ch == '&' && (!inToken || i+1 == len(src) || strings.ContainsRune("& \r\n\t", rune(src[i+1])))
		if ch == '\n' && len(tokens) > 0 && startsCURLCommand(strings.TrimLeft(src[i+1:], " \t")) {
			chain = true
		}
		if ch == ';' || ch == '|' || ch == '>' || ch == '<' || chain {
			blocked = true
			losses = append(losses, LossItem{
				Code:     "curl-shell-construct-blocked",
				Severity: LossBlocked,
				Message:  fmt.Sprintf("unquoted shell operator %q is blocked; import only accepts a single curl invocation without pipes, redirections, or chained commands", string(ch)),
			})
			break
		}

		if ch == '\'' {
			inToken = true
			inSingle = true
			continue
		}
		if ch == '"' {
			inToken = true
			inDouble = true
			continue
		}

		if ch == ' ' || ch == '\t' || ch == '\n' || ch == '\r' {
			if inToken {
				tokens = append(tokens, cur.String())
				cur.Reset()
				inToken = false
			}
			continue
		}

		inToken = true
		cur.WriteByte(ch)
	}

	if inSingle || inDouble || inAnsiSingle {
		return nil, losses, true, errors.New("unterminated quote in curl command")
	}
	if inToken {
		tokens = append(tokens, cur.String())
	}
	return tokens, losses, blocked, nil
}

func looksLikeURLToken(tok string) bool {
	lower := strings.ToLower(tok)
	return strings.HasPrefix(lower, "http://") ||
		strings.HasPrefix(lower, "https://") ||
		strings.HasPrefix(lower, "{{") ||
		strings.HasPrefix(lower, "localhost")
}

func parseHeaderLine(line string) (string, string, bool) {
	idx := strings.IndexByte(line, ':')
	if idx <= 0 {
		if semi := strings.IndexByte(line, ';'); semi > 0 && semi == len(strings.TrimSpace(line))-1 {
			return strings.TrimSpace(line[:semi]), "", true
		}
		return "", "", false
	}
	k := strings.TrimSpace(line[:idx])
	v := strings.TrimSpace(line[idx+1:])
	if k == "" {
		return "", "", false
	}
	return k, v, true
}

func parseAuthorizationHeaderToAuth(
	val string,
	scrubToRef bool,
	addSecretSlot func(slot, rawVal, scope, src string) string,
	red *Redactor,
) *AuthRef {
	trimmed := strings.TrimSpace(val)
	parts := strings.SplitN(trimmed, " ", 2)
	if len(parts) != 2 {
		return nil
	}
	scheme := strings.ToLower(strings.TrimSpace(parts[0]))
	cred := strings.TrimSpace(parts[1])
	switch scheme {
	case "bearer":
		red.RegisterSecret(cred)
		tokenVal := cred
		if scrubToRef && cred != "" && !strings.Contains(cred, "{{") {
			tokenVal = addSecretSlot("bearer_token", cred, "request-auth", "curl-header")
		}
		return &AuthRef{
			Mode: "inline",
			Inline: &AuthScheme{
				Type:  "bearer",
				Token: tokenVal,
			},
		}
	case "basic":
		decoded, err := base64.StdEncoding.DecodeString(cred)
		if err == nil {
			user, pass, _ := strings.Cut(string(decoded), ":")
			red.RegisterBasicPair(user, pass)
			passVal := pass
			if scrubToRef && pass != "" && !strings.Contains(pass, "{{") {
				passVal = addSecretSlot("basic_password", pass, "request-auth", "curl-header")
			}
			return &AuthRef{
				Mode: "inline",
				Inline: &AuthScheme{
					Type:     "basic",
					Username: user,
					Password: passVal,
				},
			}
		}
	}
	return nil
}

func upsertHeaderKV(headers []KV, key, val string) []KV {
	for i := range headers {
		if strings.EqualFold(headers[i].Name, key) {
			headers[i].Value = val
			headers[i].Enabled = nil
			return headers
		}
	}
	return append(headers, KV{Name: key, Value: val})
}

func ensureHeaderKV(headers []KV, key, val string) []KV {
	for i := range headers {
		if strings.EqualFold(headers[i].Name, key) {
			return headers
		}
	}
	return append(headers, KV{Name: key, Value: val})
}

func splitCURLTargetURL(rawURL string) (string, []KV, *LossItem) {
	trimmed := strings.TrimSpace(rawURL)
	var loss *LossItem
	beforeQuery, _, _ := strings.Cut(trimmed, "?")
	if !strings.Contains(beforeQuery, "://") && !strings.HasPrefix(trimmed, "{{") {
		trimmed = "http://" + trimmed
		loss = &LossItem{
			Code:     "curl-url-default-scheme",
			Severity: LossInfo,
			Field:    "url",
			Message:  fmt.Sprintf("URL %q had no scheme; defaulted to http://", rawURL),
		}
	}
	qIdx := strings.IndexByte(trimmed, '?')
	if qIdx < 0 {
		return trimmed, nil, loss
	}
	base := trimmed[:qIdx]
	queryRaw := trimmed[qIdx+1:]
	if fragIdx := strings.IndexByte(queryRaw, '#'); fragIdx >= 0 {
		queryRaw = queryRaw[:fragIdx]
	}
	kvs := parseFormURLEncodedKVs(queryRaw)
	return base, kvs, loss
}

func parseFormURLEncodedKVs(raw string) []KV {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	var out []KV
	for _, pair := range strings.Split(raw, "&") {
		if pair == "" {
			continue
		}
		kRaw, vRaw, hasEq := strings.Cut(pair, "=")
		k, err1 := url.QueryUnescape(kRaw)
		if err1 != nil {
			k = kRaw
		}
		v := ""
		if hasEq {
			if uv, err2 := url.QueryUnescape(vRaw); err2 == nil {
				v = uv
			} else {
				v = vRaw
			}
		}
		out = append(out, KV{Name: k, Value: v})
	}
	return out
}

func parseJSONOrScalarYAMLNode(raw string) (*yaml.Node, error) {
	var doc yaml.Node
	dec := yaml.NewDecoder(bytes.NewReader([]byte(raw)))
	if err := dec.Decode(&doc); err != nil {
		return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: raw}, nil
	}
	if doc.Kind == yaml.DocumentNode && len(doc.Content) > 0 {
		return doc.Content[0], nil
	}
	return &doc, nil
}

func findHeaderValue(headers []KV, key string) string {
	for _, h := range headers {
		if h.IsEnabled() && strings.EqualFold(h.Name, key) {
			return h.Value
		}
	}
	return ""
}

func looksLikeJSONObjectOrArray(s string) bool {
	t := strings.TrimSpace(s)
	if (strings.HasPrefix(t, "{") && strings.HasSuffix(t, "}")) ||
		(strings.HasPrefix(t, "[") && strings.HasSuffix(t, "]")) {
		var js any
		return json.Unmarshal([]byte(t), &js) == nil
	}
	return false
}

func deriveRequestNameFromURL(method, rawURL string) string {
	u, err := url.Parse(rawURL)
	if err == nil && u.Path != "" && u.Path != "/" {
		clean := strings.Trim(u.Path, "/")
		return method + " " + clean
	}
	if err == nil && u.Host != "" {
		return method + " " + u.Host
	}
	return method + " request"
}

func isSensitiveKeyName(k string) bool {
	lower := strings.ToLower(strings.TrimSpace(k))
	for _, needle := range []string{
		"authorization",
		"proxy-authorization",
		"x-api-key",
		"api-key",
		"apikey",
		"api_key",
		"secret",
		"token",
		"password",
		"passwd",
		"private-key",
		"private_key",
		"client-secret",
		"client_secret",
		"access-key",
		"access_key",
	} {
		if strings.Contains(lower, needle) {
			return true
		}
	}
	return false
}

func stageSecretSlotsOnEnv(p *Project, cs *ChangeSet, envID string, secretSlots []string, usedPaths map[string]bool) error {
	if p == nil || cs == nil || len(secretSlots) == 0 {
		return nil
	}
	rel := environmentRelPath(envID)
	if p.EnvEntries != nil {
		if existing, ok := p.EnvEntries[envID]; ok && existing != nil && existing.RelPath != "" {
			rel = existing.RelPath
		}
	}
	if usedPaths[rel] {
		return nil
	}
	var env *Environment
	var rawExisting []byte
	var baseline string
	if p.Store != nil && p.Store.Exists(rel) {
		if b, d, err := p.Store.Read(rel); err == nil {
			rawExisting = b
			baseline = d
			var parsed Environment
			if err := decodeStrict(b, &parsed); err == nil {
				env = &parsed
			}
		}
	}
	if env == nil {
		if existing, ok := p.Environments[envID]; ok && existing != nil {
			cp := *existing
			cp.Secrets = slices.Clone(existing.Secrets)
			env = &cp
		} else {
			env = &Environment{
				SchemaVersion: SupportedSchemaVersion,
				ID:            envID,
				Variables:     map[string]string{},
			}
		}
	}
	changed := false
	for _, s := range secretSlots {
		if !slices.Contains(env.Secrets, s) {
			env.Secrets = append(env.Secrets, s)
			changed = true
		}
	}
	if !changed {
		return nil
	}
	encoded, err := MergeEnvironmentYAML(rawExisting, env)
	if err != nil {
		return err
	}
	usedPaths[rel] = true
	if baseline != "" {
		cs.Update(rel, encoded, baseline)
	} else {
		cs.Create(rel, encoded)
	}
	return nil
}
