package admin

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"reflect"
	"strconv"
	"strings"
	"unicode/utf8"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/Wei-Shaw/sub2api/internal/service"
)

const maxPricingConfigBytes = 2 << 20
const pricingSizeMessage = "Pricing config exceeds the 2 MiB limit"

type pricingLocation struct{ key, start, end int }
type pricingSource struct {
	raw       []byte
	locations map[string]pricingLocation
}

func pricingField(parent, key string) string {
	simple := key != ""
	for _, r := range key {
		simple = r == '_' || r == '-' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9'
		if !simple {
			break
		}
	}
	if !simple {
		return parent + "[" + strconv.Quote(key) + "]"
	}
	if parent == "$" {
		return key
	}
	return parent + "." + key
}
func pricingIndex(p string, i int) string { return p + "[" + strconv.Itoa(i) + "]" }

func pricingErrorAt(raw []byte, off int, path string, status int, reason, msg string) error {
	prefix := raw[:min(max(off, 0), len(raw))]
	line := 1 + bytes.Count(prefix, []byte{'\n'}) + bytes.Count(prefix, []byte{'\r'}) - bytes.Count(prefix, []byte("\r\n"))
	return infraerrors.New(status, reason, fmt.Sprintf("%s (line %d): %s", path, line, msg)).WithMetadata(map[string]string{"path": path, "line": strconv.Itoa(line)})
}
func (s *pricingSource) offset(p string) int {
	// Absent fields point to their enclosing object, not line 1 of a re-encoded document.
	for {
		if pos, ok := s.locations[p]; ok {
			return pos.start
		}
		j := strings.LastIndexAny(p, ".[")
		if j < 0 {
			return s.locations["$"].start
		}
		p = p[:j]
	}
}
func (s *pricingSource) invalid(path, msg string) error {
	return pricingErrorAt(s.raw, s.offset(path), path, http.StatusBadRequest, "INVALID_PRICING_CONFIG", msg)
}
func (s *pricingSource) invalidKey(path, msg string) error {
	if pos, ok := s.locations[path]; ok {
		return pricingErrorAt(s.raw, pos.key, path, http.StatusBadRequest, "INVALID_PRICING_CONFIG", msg)
	}
	return s.invalid(path, msg)
}
func (s *pricingSource) require(path string, names ...string) error {
	for _, k := range names {
		p := pricingField(path, k)
		if _, ok := s.locations[p]; !ok {
			return s.invalid(p, "required field is missing")
		}
	}
	return nil
}

// Derive the closed object schemas from the wire DTOs so a second hand-written
// field list cannot drift. Exact key matching matters: encoding/json by itself
// accepts case variants, duplicate keys and null in a bool/int/string slot.
var pricingJSONFields = func() map[reflect.Type]map[string]reflect.Type {
	m := map[reflect.Type]map[string]reflect.Type{}
	for _, obj := range []any{channelPricingConfig{}, channelModelPricingRequest{}, pricingIntervalRequest{}, service.TokenPriceWindow{}, service.MediaLimits{}, accountStatsPricingRuleRequest{}} {
		t := reflect.TypeOf(obj)
		fields := map[string]reflect.Type{}
		for i := 0; i < t.NumField(); i++ {
			field := t.Field(i)
			k, _, _ := strings.Cut(field.Tag.Get("json"), ",")
			if k != "" && k != "-" {
				fields[k] = field.Type
			}
		}
		m[t] = fields
	}
	return m
}()

type pricingScanner struct {
	*pricingSource
	dec              *json.Decoder
	syntaxOnly       bool
	path             string // current location even if the decoder cannot consume the next token
	nodes, pathBytes int
}

func decodePricingConfig(body []byte) (*channelPricingConfig, *pricingSource, error) {
	src := &pricingSource{raw: body, locations: make(map[string]pricingLocation)}
	if len(body) > maxPricingConfigBytes {
		return nil, nil, pricingErrorAt(body, maxPricingConfigBytes, "$", http.StatusRequestEntityTooLarge, "PRICING_CONFIG_TOO_LARGE", pricingSizeMessage)
	}
	// Validate the entire document before reporting any unknown field or domain error.
	valid := json.Valid(body)
	scan := pricingScanner{pricingSource: src, dec: json.NewDecoder(bytes.NewReader(body)), syntaxOnly: !valid, path: "$"}
	scan.dec.UseNumber()
	err := scan.value("$", reflect.TypeFor[channelPricingConfig](), 0, 0)
	if !valid {
		var raw json.RawMessage
		var se *json.SyntaxError
		offset := len(body)
		msg := "invalid JSON"
		if errors.As(json.Unmarshal(body, &raw), &se) {
			msg = se.Error()
			if !strings.Contains(msg, "unexpected end") {
				offset = int(se.Offset) - 1
			}
		}
		return nil, nil, pricingErrorAt(body, offset, scan.path, http.StatusBadRequest, "INVALID_PRICING_JSON", msg)
	}
	if err != nil {
		return nil, nil, err
	}
	var f channelPricingConfig
	d := json.NewDecoder(bytes.NewReader(body))
	d.UseNumber()
	if err := d.Decode(&f); err != nil {
		return nil, nil, src.invalid("$", "could not decode pricing config")
	}
	return &f, src, nil
}

func (s *pricingScanner) tokenStart() int {
	i := int(s.dec.InputOffset())
	for i < len(s.raw) {
		switch s.raw[i] {
		case ' ', '\r', '\n', '\t', ',', ':':
			i++
		default:
			return i
		}
	}
	return i
}

func (s *pricingScanner) value(path string, t reflect.Type, depth, keyOffset int) error {
	s.path = path
	start := s.tokenStart()
	s.nodes++
	s.pathBytes += len(path)
	if depth > 16 || s.nodes > 65536 || s.pathBytes > 8<<20 {
		return pricingErrorAt(s.raw, start, path, http.StatusBadRequest, "INVALID_PRICING_CONFIG", "JSON structure exceeds import limits")
	}
	tok, err := s.dec.Token()
	if err != nil {
		return err
	}
	if !s.syntaxOnly {
		s.locations[path] = pricingLocation{key: keyOffset, start: start, end: int(s.dec.InputOffset())}
		if msg := pricingTokenIssue(t, tok); msg != "" {
			return s.invalid(path, msg)
		}
		if _, ok := tok.(string); ok && !validPricingString(s.raw[start:s.dec.InputOffset()]) {
			return s.invalid(path, "invalid Unicode string")
		}
	}
	if t != nil && t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	delim, ok := tok.(json.Delim)
	if !ok {
		return nil
	}
	for i := 0; s.dec.More(); i++ {
		s.path = path
		var child reflect.Type
		var p string
		off := s.tokenStart()
		switch delim {
		case '{':
			k, err := s.dec.Token()
			if err != nil {
				return err
			}
			key, ok := k.(string)
			if !ok {
				return errors.New("expected a JSON member name")
			}
			if len(key) > 1024 {
				return pricingErrorAt(s.raw, off, path, http.StatusBadRequest, "INVALID_PRICING_CONFIG", "object key is too long")
			}
			p = pricingField(path, key)
			if !s.syntaxOnly {
				if !validPricingString(s.raw[off:s.dec.InputOffset()]) {
					return pricingErrorAt(s.raw, off, path, http.StatusBadRequest, "INVALID_PRICING_CONFIG", "invalid Unicode member name")
				}
				if _, exists := s.locations[p]; exists {
					return pricingErrorAt(s.raw, off, p, http.StatusBadRequest, "INVALID_PRICING_CONFIG", "duplicate field")
				}
				if t != nil {
					switch t.Kind() {
					case reflect.Struct:
						child = pricingJSONFields[t][key]
						if child == nil {
							return pricingErrorAt(s.raw, off, p, http.StatusBadRequest, "INVALID_PRICING_CONFIG", "unknown field")
						}
					case reflect.Map:
						child = t.Elem()
					}
				}
			}
		case '[':
			p = pricingIndex(path, i)
			if t != nil && t.Kind() == reflect.Slice {
				child = t.Elem()
			}
		default:
			return errors.New("unexpected JSON delimiter")
		}
		if err := s.value(p, child, depth+1, off); err != nil {
			return err
		}
	}
	s.path = path
	_, err = s.dec.Token()
	return err
}

func pricingTokenIssue(t reflect.Type, tok json.Token) string {
	if t == nil || t.Kind() == reflect.Interface {
		return ""
	} // features_config is checked against its closed union separately
	if t.Kind() == reflect.Pointer {
		if tok == nil {
			return ""
		}
		t = t.Elem()
	}
	switch t.Kind() {
	case reflect.Struct, reflect.Map:
		if tok != json.Delim('{') {
			return "expected an object"
		}
	case reflect.Slice:
		if tok != json.Delim('[') {
			return "expected an array"
		}
	case reflect.String:
		if _, ok := tok.(string); !ok {
			return "expected a string"
		}
	case reflect.Bool:
		if _, ok := tok.(bool); !ok {
			return "expected a boolean"
		}
	case reflect.Int, reflect.Int64:
		n, ok := tok.(json.Number)
		if !ok {
			return "expected an integer"
		}
		if _, err := strconv.ParseInt(n.String(), 10, t.Bits()); err != nil {
			return "expected an in-range integer"
		}
	case reflect.Float64:
		n, ok := tok.(json.Number)
		if !ok {
			return "expected a number or null"
		}
		if _, err := n.Float64(); err != nil {
			return "expected a finite in-range number"
		}
	}
	return ""
}

// encoding/json replaces invalid UTF-8 and lone UTF-16 surrogates. A transfer
// must not silently change a model name, mapping key or label. Input is already
// known to be syntactically valid, including the length of every escape.
func validPricingString(b []byte) bool {
	if !utf8.Valid(b) {
		return false
	}
	for i := 1; i < len(b)-1; i++ {
		if b[i] != '\\' {
			continue
		}
		i++
		if b[i] != 'u' {
			continue
		}
		code, _ := strconv.ParseUint(string(b[i+1:i+5]), 16, 16)
		i += 4
		if code == 0 || code >= 0xdc00 && code <= 0xdfff {
			return false
		} // PostgreSQL text/JSONB cannot contain U+0000 either
		if code >= 0xd800 && code <= 0xdbff {
			if i+6 >= len(b) || b[i+1] != '\\' || b[i+2] != 'u' {
				return false
			}
			low, _ := strconv.ParseUint(string(b[i+3:i+7]), 16, 16)
			if low < 0xdc00 || low > 0xdfff {
				return false
			}
			i += 6
		}
	}
	return true
}
