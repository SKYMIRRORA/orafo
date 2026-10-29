package harness

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"sort"
	"strconv"
	"unicode/utf16"
	"unicode/utf8"

	"orafo/internal/pricelist"
)

// ImageBatchCreateRequest admits only ordinary, identical, same-card image
// calls. Every child keeps its original Run and provider operation identity.
type ImageBatchCreateRequest struct {
	SchemaVersion   int                `json:"schemaVersion"`
	BatchID         string             `json:"batchId"`
	ProjectID       string             `json:"projectId"`
	BranchID        string             `json:"branchId"`
	TargetObjectID  string             `json:"targetObjectId"`
	Items           []CreateRunRequest `json:"items"`
	ExpectedQuote   QuotePreviewResult `json:"expectedQuote"`
	ExecutionPolicy string             `json:"executionPolicy,omitempty"`
}

type ImageBatchChildReceipt struct {
	Ordinal     int    `json:"ordinal"`
	RunID       string `json:"runId"`
	OperationID string `json:"operationId"`
}

type ImageBatchReceipt struct {
	SchemaVersion int                      `json:"schemaVersion"`
	BatchID       string                   `json:"batchId"`
	RequestDigest string                   `json:"requestDigest"`
	State         string                   `json:"state"`
	Code          string                   `json:"code,omitempty"`
	Message       string                   `json:"message,omitempty"`
	Request       json.RawMessage          `json:"request"`
	Quote         QuotePreviewResult       `json:"quote"`
	Children      []ImageBatchChildReceipt `json:"children"`
}

// Private binding is persisted with the Run, never accepted from an HTTP body.
// The journal is the immutable membership authority; this is a pinned lookup.
type ImageBatchBinding struct {
	BatchID              string          `json:"batchId"`
	RequestDigest        string          `json:"requestDigest"`
	Ordinal              int             `json:"ordinal"`
	OperationID          string          `json:"operationId"`
	Quote                pricelist.Quote `json:"quote"`
	RouteModel           string          `json:"routeModel"`
	RouteConfigurationID string          `json:"routeConfigurationId"`
	ExecutionPolicy      string          `json:"executionPolicy,omitempty"`
	PreviousRunIDs       []string        `json:"previousRunIds,omitempty"`
}

func imageBatchError(code, message string) error { return &RuntimeError{code, message} }
func imageBatchUnavailable() error {
	return imageBatchError("IMAGE_BATCH_UNAVAILABLE", "原批次暂不可核验，请保留原批次与子任务身份，只查询原回执")
}

// ImageBatchRequestDigest hashes canonical JSON, preserving presence/null and
// array order. Objects sort UTF-16 keys; strings match JSON.stringify (including
// literal HTML and U+2028/U+2029); numbers must be safe integers. Duplicate keys,
// trailing values and oversized/deep input are rejected, never normalized away.
func ImageBatchRequestDigest(raw json.RawMessage) (string, error) {
	canonical, err := canonicalImageBatchJSON(raw)
	if err != nil {
		return "", err
	}
	return imageHash(canonical), nil
}
func canonicalImageBatchJSON(raw []byte) ([]byte, error) {
	if len(raw) > 256<<10 || !utf8.Valid(raw) {
		return nil, fmt.Errorf("image batch request too large")
	}
	for i := 0; i < len(raw); i++ {
		if raw[i] != '\\' || i+1 >= len(raw) {
			continue
		}
		i++
		if raw[i] != 'u' || i+4 >= len(raw) {
			continue
		}
		n, err := strconv.ParseUint(string(raw[i+1:i+5]), 16, 16)
		if err != nil {
			continue
		}
		i += 4
		if n >= 0xdc00 && n <= 0xdfff {
			return nil, fmt.Errorf("unpaired JSON surrogate")
		}
		if n >= 0xd800 && n <= 0xdbff {
			if i+6 >= len(raw) || raw[i+1] != '\\' || raw[i+2] != 'u' {
				return nil, fmt.Errorf("unpaired JSON surrogate")
			}
			low, e := strconv.ParseUint(string(raw[i+3:i+7]), 16, 16)
			if e != nil || low < 0xdc00 || low > 0xdfff {
				return nil, fmt.Errorf("unpaired JSON surrogate")
			}
			i += 6
		}
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.UseNumber()
	var parse func(int) (any, error)
	parse = func(depth int) (any, error) {
		if depth > 32 {
			return nil, fmt.Errorf("image batch JSON too deep")
		}
		t, err := d.Token()
		if err != nil {
			return nil, err
		}
		switch x := t.(type) {
		case json.Delim:
			switch x {
			case '{':
				m := map[string]any{}
				for d.More() {
					k, e := d.Token()
					if e != nil {
						return nil, e
					}
					key, ok := k.(string)
					if !ok {
						return nil, fmt.Errorf("invalid object key")
					}
					if _, exists := m[key]; exists {
						return nil, fmt.Errorf("duplicate object key")
					}
					v, e := parse(depth + 1)
					if e != nil {
						return nil, e
					}
					m[key] = v
				}
				_, err = d.Token()
				return m, err
			case '[':
				a := []any{}
				for d.More() {
					v, e := parse(depth + 1)
					if e != nil {
						return nil, e
					}
					a = append(a, v)
				}
				_, err = d.Token()
				return a, err
			}
			return nil, fmt.Errorf("invalid delimiter")
		case json.Number:
			n, e := strconv.ParseInt(string(x), 10, 64)
			if e != nil || n > 9007199254740991 || n < -9007199254740991 {
				return nil, fmt.Errorf("image batch numbers must be safe integers")
			}
			return json.Number(strconv.FormatInt(n, 10)), nil
		default:
			return t, nil
		}
	}
	v, err := parse(0)
	if err != nil {
		return nil, err
	}
	if _, err = d.Token(); err != io.EOF {
		return nil, fmt.Errorf("trailing image batch JSON")
	}
	var out bytes.Buffer
	var write func(any)
	write = func(v any) {
		switch x := v.(type) {
		case map[string]any:
			keys := make([]string, 0, len(x))
			for k := range x {
				keys = append(keys, k)
			}
			sort.Slice(keys, func(i, j int) bool {
				a, b := utf16.Encode([]rune(keys[i])), utf16.Encode([]rune(keys[j]))
				for k := 0; k < len(a) && k < len(b); k++ {
					if a[k] != b[k] {
						return a[k] < b[k]
					}
				}
				return len(a) < len(b)
			})
			out.WriteByte('{')
			for i, k := range keys {
				if i > 0 {
					out.WriteByte(',')
				}
				write(k)
				out.WriteByte(':')
				write(x[k])
			}
			out.WriteByte('}')
		case []any:
			out.WriteByte('[')
			for i, v := range x {
				if i > 0 {
					out.WriteByte(',')
				}
				write(v)
			}
			out.WriteByte(']')
		case string:
			out.WriteByte('"')
			for _, r := range x {
				switch r {
				case '"':
					out.WriteString(`\"`)
				case '\\':
					out.WriteString(`\\`)
				case '\b':
					out.WriteString(`\b`)
				case '\f':
					out.WriteString(`\f`)
				case '\n':
					out.WriteString(`\n`)
				case '\r':
					out.WriteString(`\r`)
				case '\t':
					out.WriteString(`\t`)
				default:
					if r < 0x20 {
						fmt.Fprintf(&out, `\u%04x`, r)
					} else {
						out.WriteRune(r)
					}
				}
			}
			out.WriteByte('"')
		default:
			b, _ := json.Marshal(x)
			out.Write(b)
		}
	}
	write(v)
	return out.Bytes(), nil
}
