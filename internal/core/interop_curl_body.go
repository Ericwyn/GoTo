package core

import (
	"encoding/json"
	"errors"
	"strings"
)

var errCURLMixedBody = errors.New("cannot import mixed curl data, files or multipart bodies as one request")

func validCURLHeader(name, value string) bool {
	if name == "" || strings.ContainsAny(value, "\r\n\x00") {
		return false
	}
	for i := range len(name) {
		if !isHTTPTokenByte(name[i]) {
			return false
		}
	}
	return true
}

// Both --data-urlencode and --url-query expect an already encoded name.
// Format the argument before joining it with raw --data, in command order.
func curlEncodeData(v string) (string, error) {
	name, value, pair := strings.Cut(v, "=")
	if !pair {
		if strings.Contains(v, "@") {
			return "", errors.New("curl cannot import URL-encoded file contents; provide the value inline")
		}
		value, name = v, ""
	}
	if name == "" {
		return queryEscapePreservingTemplates(value), nil
	}
	return name + "=" + queryEscapePreservingTemplates(value), nil
}

func buildCURLBody(data, contentType string) (*Body, error) {
	ct := strings.ToLower(contentType)
	if strings.Contains(ct, "json") || (ct == "" && looksLikeJSONObjectOrArray(data)) {
		// curl doesn't validate --json. Invalid JSON must stay verbatim, not
		// become a quoted string or a YAML object when sent.
		if json.Valid([]byte(data)) {
			if body, err := ParseBodyText(BodyJSON, data); err == nil {
				return body, nil
			}
		}
		return ParseBodyText(BodyText, data)
	}
	if strings.Contains(ct, "xml") {
		return ParseBodyText(BodyXML, data)
	}
	if strings.Contains(ct, "urlencoded") || ct == "" {
		var fields []FormField
		for pair := range strings.SplitSeq(data, "&") {
			k, v, ok := strings.Cut(pair, "=")
			if !ok || strings.TrimSpace(k) == "" {
				return ParseBodyText(BodyText, data)
			}
			name, errK := queryUnescapePreservingTemplates(k)
			value, errV := queryUnescapePreservingTemplates(v)
			f := FormField{Name: name, Value: value}
			// Keep non-canonical bytes (%20 instead of +, lowercase escapes,
			// etc.) if the structured editor can represent them losslessly.
			if errK != nil || errV != nil || strings.TrimSpace(name) == "" || queryEscapePreservingTemplates(name) != k || queryEscapePreservingTemplates(value) != v {
				if validatePercentEncodedWithTemplates(k) != nil || validatePercentEncodedWithTemplates(v) != nil {
					return ParseBodyText(BodyText, data)
				}
				f = FormField{Name: k, Value: v, Encoded: true}
			}
			fields = append(fields, f)
		}
		return (&TypedBody{Kind: BodyURLEncoded, FormFields: fields}).ToBody()
	}
	return ParseBodyText(BodyText, data)
}

// curl has a second level of quoting inside -F, independent of shell quotes.
// Only a leading unquoted @ or < indicates a file; quoted filenames and
// values may contain semicolons, backslashes and double quotes.
func cutCURLFormValue(s string) (value, rest string, err error) {
	if !strings.HasPrefix(s, `"`) {
		value, rest, _ = strings.Cut(s, ";")
		return value, rest, nil
	}
	var b strings.Builder
	for i := 1; i < len(s); i++ {
		switch s[i] {
		case '"':
			tail := strings.TrimSpace(s[i+1:])
			return b.String(), strings.TrimPrefix(tail, ";"), nil
		case '\\':
			if i+1 < len(s) && (s[i+1] == '\\' || s[i+1] == '"') {
				i++
			}
		}
		b.WriteByte(s[i])
	}
	return "", "", errors.New("unterminated quoted curl form value")
}

func parseCURLFormPart(expr string, forceString bool, addLocalSlot func(string, string) string) (MultipartPart, error) {
	name, rest, ok := strings.Cut(expr, "=")
	part := MultipartPart{Name: strings.TrimSpace(name), Kind: "text"}
	if !ok || part.Name == "" {
		return part, errors.New("invalid curl form field; expected name=value")
	}
	if forceString {
		part.Value = rest
		return part, nil
	}
	file := strings.HasPrefix(rest, "@") || strings.HasPrefix(rest, "<")
	if file {
		rest = rest[1:]
	}
	value, rest, err := cutCURLFormValue(rest)
	if err != nil {
		return part, err
	}
	if file {
		part.Kind = "file"
		part.LocalFile = addLocalSlot(value, "-F "+part.Name)
	} else {
		part.Value = value
	}
	for rest != "" {
		key, tail, ok := strings.Cut(strings.TrimSpace(rest), "=")
		if !ok {
			break
		}
		value, rest, err = cutCURLFormValue(tail)
		if err != nil {
			return part, err
		}
		switch strings.ToLower(key) {
		case "type":
			part.ContentType = value
		case "filename":
			part.FileName = value
		default:
			if part.ContentType != "" && !strings.EqualFold(key, "headers") && !strings.EqualFold(key, "encoder") {
				part.ContentType += ";" + key + "=" + value
			}
		}
	}
	return part, nil
}
