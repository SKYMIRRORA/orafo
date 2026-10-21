package drama

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"math/big"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"unicode/utf16"
	"unicode/utf8"
)

const maxJSONBytes = 4 << 20

// StrictDecode rejects duplicate keys before typed decoding. encoding/json
// alone accepts duplicates and replaces invalid Unicode; neither is safe for
// immutable input identities.
func StrictDecode(raw []byte, dst any) error {
	if _, err := parseJSON(raw); err != nil {
		return err
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.UseNumber()
	d.DisallowUnknownFields()
	if err := d.Decode(dst); err != nil {
		return invalid("DRAMA_JSON_INVALID", "invalid typed JSON: %s", err)
	}
	return nil
}
func parseJSON(raw []byte) (any, error) {
	if len(raw) == 0 || len(raw) > maxJSONBytes || !utf8.Valid(raw) {
		return nil, invalid("DRAMA_JSON_INVALID", "JSON must be valid UTF-8 and at most %d bytes", maxJSONBytes)
	}
	if err := validUnicodeEscapes(raw); err != nil {
		return nil, err
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.UseNumber()
	v, err := readValue(d, 0)
	if err != nil {
		return nil, invalid("DRAMA_JSON_INVALID", "%s", err)
	}
	if _, err = d.Token(); err != io.EOF {
		return nil, invalid("DRAMA_JSON_INVALID", "trailing JSON data")
	}
	return v, nil
}
func readValue(d *json.Decoder, depth int) (any, error) {
	if depth > 128 {
		return nil, fmt.Errorf("JSON nesting exceeds 128")
	}
	t, err := d.Token()
	if err != nil {
		return nil, err
	}
	if delim, ok := t.(json.Delim); ok {
		switch delim {
		case '{':
			m := map[string]any{}
			for d.More() {
				keyToken, err := d.Token()
				if err != nil {
					return nil, err
				}
				key, ok := keyToken.(string)
				if !ok {
					return nil, fmt.Errorf("object key is not a string")
				}
				if _, ok = m[key]; ok {
					return nil, fmt.Errorf("duplicate key %q", key)
				}
				value, err := readValue(d, depth+1)
				if err != nil {
					return nil, err
				}
				m[key] = value
			}
			if _, err := d.Token(); err != nil {
				return nil, err
			}
			return m, nil
		case '[':
			a := []any{}
			for d.More() {
				v, err := readValue(d, depth+1)
				if err != nil {
					return nil, err
				}
				a = append(a, v)
			}
			if _, err := d.Token(); err != nil {
				return nil, err
			}
			return a, nil
		default:
			return nil, fmt.Errorf("unexpected delimiter")
		}
	}
	return t, nil
}
func validUnicodeEscapes(raw []byte) error {
	in := false
	for i := 0; i < len(raw); i++ {
		if raw[i] == '"' {
			in = !in
			continue
		}
		if !in || raw[i] != '\\' {
			continue
		}
		i++
		if i >= len(raw) {
			break
		}
		if raw[i] != 'u' {
			continue
		}
		if i+4 >= len(raw) {
			return invalid("DRAMA_JSON_INVALID", "short Unicode escape")
		}
		v, err := strconv.ParseUint(string(raw[i+1:i+5]), 16, 16)
		if err != nil {
			return invalid("DRAMA_JSON_INVALID", "invalid Unicode escape")
		}
		i += 4
		if v >= 0xd800 && v <= 0xdbff {
			if i+6 >= len(raw) || raw[i+1] != '\\' || raw[i+2] != 'u' {
				return invalid("DRAMA_JSON_INVALID", "unpaired high surrogate")
			}
			low, err := strconv.ParseUint(string(raw[i+3:i+7]), 16, 16)
			if err != nil || low < 0xdc00 || low > 0xdfff {
				return invalid("DRAMA_JSON_INVALID", "invalid low surrogate")
			}
			i += 6
		} else if v >= 0xdc00 && v <= 0xdfff {
			return invalid("DRAMA_JSON_INVALID", "unpaired low surrogate")
		}
	}
	return nil
}

// Digest implements JCS for the deliberately bounded fixed-input subset:
// valid Unicode, booleans/null/strings, arrays/objects, and safe integers only.
// It rejects floats rather than hashing a rounded revision or counter.
func Digest(value any) (string, error) {
	raw, err := json.Marshal(value)
	if err != nil {
		return "", invalid("DRAMA_DIGEST_INVALID", "cannot encode digest input")
	}
	if err := nativeUnicode(reflect.ValueOf(value), 0); err != nil {
		return "", err
	}
	parsed, err := parseJSON(raw)
	if err != nil {
		return "", err
	}
	var b strings.Builder
	if err = canonical(&b, parsed); err != nil {
		return "", err
	}
	sum := sha256.Sum256([]byte(b.String()))
	return hex.EncodeToString(sum[:]), nil
}

func nativeUnicode(v reflect.Value, depth int) error {
	if !v.IsValid() {
		return nil
	}
	if depth > 128 {
		return invalid("DRAMA_DIGEST_INVALID", "digest nesting exceeds 128")
	}
	switch v.Kind() {
	case reflect.String:
		if !utf8.ValidString(v.String()) {
			return invalid("DRAMA_DIGEST_INVALID", "invalid Unicode in digest input")
		}
	case reflect.Pointer, reflect.Interface:
		if !v.IsNil() {
			return nativeUnicode(v.Elem(), depth+1)
		}
	case reflect.Map:
		iter := v.MapRange()
		for iter.Next() {
			if err := nativeUnicode(iter.Key(), depth+1); err != nil {
				return err
			}
			if err := nativeUnicode(iter.Value(), depth+1); err != nil {
				return err
			}
		}
	case reflect.Slice, reflect.Array:
		for i := 0; i < v.Len(); i++ {
			if err := nativeUnicode(v.Index(i), depth+1); err != nil {
				return err
			}
		}
	case reflect.Struct:
		for i := 0; i < v.NumField(); i++ {
			if v.Type().Field(i).PkgPath == "" {
				if err := nativeUnicode(v.Field(i), depth+1); err != nil {
					return err
				}
			}
		}
	}
	return nil
}
func canonical(b *strings.Builder, v any) error {
	switch x := v.(type) {
	case nil:
		b.WriteString("null")
	case bool:
		if x {
			b.WriteString("true")
		} else {
			b.WriteString("false")
		}
	case string:
		canonicalString(b, x)
	case json.Number:
		n := new(big.Int)
		if strings.ContainsAny(string(x), ".eE") {
			return invalid("DRAMA_DIGEST_NUMBER_INVALID", "fixed input digest accepts only safe integers")
		}
		if _, ok := n.SetString(string(x), 10); !ok || !n.IsInt64() || n.Int64() < -9007199254740991 || n.Int64() > 9007199254740991 {
			return invalid("DRAMA_DIGEST_NUMBER_INVALID", "unsafe integer in fixed input digest")
		}
		b.WriteString(n.String())
	case []any:
		b.WriteByte('[')
		for i, v := range x {
			if i > 0 {
				b.WriteByte(',')
			}
			if err := canonical(b, v); err != nil {
				return err
			}
		}
		b.WriteByte(']')
	case map[string]any:
		keys := make([]string, 0, len(x))
		for k := range x {
			keys = append(keys, k)
		}
		sort.Slice(keys, func(i, j int) bool { return lessUTF16(keys[i], keys[j]) })
		b.WriteByte('{')
		for i, k := range keys {
			if i > 0 {
				b.WriteByte(',')
			}
			canonicalString(b, k)
			b.WriteByte(':')
			if err := canonical(b, x[k]); err != nil {
				return err
			}
		}
		b.WriteByte('}')
	default:
		return invalid("DRAMA_DIGEST_INVALID", "unsupported digest value")
	}
	return nil
}
func lessUTF16(a, b string) bool {
	aa, bb := utf16.Encode([]rune(a)), utf16.Encode([]rune(b))
	for i := 0; i < len(aa) && i < len(bb); i++ {
		if aa[i] != bb[i] {
			return aa[i] < bb[i]
		}
	}
	return len(aa) < len(bb)
}
func canonicalString(b *strings.Builder, s string) {
	b.WriteByte('"')
	for _, r := range s {
		switch r {
		case '"':
			b.WriteString(`\"`)
		case '\\':
			b.WriteString(`\\`)
		case '\b':
			b.WriteString(`\b`)
		case '\f':
			b.WriteString(`\f`)
		case '\n':
			b.WriteString(`\n`)
		case '\r':
			b.WriteString(`\r`)
		case '\t':
			b.WriteString(`\t`)
		default:
			if r < 0x20 {
				fmt.Fprintf(b, `\u%04x`, r)
			} else {
				b.WriteRune(r)
			}
		}
	}
	b.WriteByte('"')
}
