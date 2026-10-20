package domain

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"math/big"
	"strings"
)

// RenderSnapshotDigestVersion is a hash-domain separator, not a new plan DTO.
// The initial, unpublished v2 snapshot hash depended on Go struct/map ordering.
// Existing plans are never rebound to this algorithm; their original digest
// must match at admission/execution or they are rejected. Legacy v1 is untouched.
const RenderSnapshotDigestVersion = "orafo-render-snapshot-json-v1"

// DecodeRenderSnapshot preserves numbers inside Row and nested JSON values.
// json.Unmarshal into interface{} would round integers greater than 2^53 before
// the worker can verify the persisted snapshot's exact numerical identity.
func DecodeRenderSnapshot(raw []byte) (Snapshot, error) {
	var out Snapshot
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || trimmed[0] != '{' {
		return out, fmt.Errorf("render snapshot must be a JSON object")
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.UseNumber()
	if e := d.Decode(&out); e != nil {
		return out, e
	}
	var extra any
	if e := d.Decode(&extra); e != io.EOF {
		return out, fmt.Errorf("render snapshot must contain one JSON value")
	}
	return out, nil
}

// RenderSnapshotDigest hashes the persisted JSON meaning, not incidental Go
// value types. Map keys are sorted by encoding/json; array order and the
// null/empty distinction remain significant. Numbers are exact decimal values.
// Errors are returned, never represented by an empty or unchecked digest.
func RenderSnapshotDigest(snapshot Snapshot) (string, error) {
	raw, e := json.Marshal(snapshot)
	if e != nil {
		return "", fmt.Errorf("encode render snapshot: %w", e)
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.UseNumber()
	var tree any
	if e = d.Decode(&tree); e != nil {
		return "", fmt.Errorf("decode render snapshot: %w", e)
	}
	tree, e = canonicalRenderNumberTree(tree)
	if e != nil {
		return "", e
	}
	raw, e = json.Marshal(tree)
	if e != nil {
		return "", fmt.Errorf("canonical render snapshot: %w", e)
	}
	h := sha256.New()
	h.Write([]byte(RenderSnapshotDigestVersion + "\n"))
	h.Write(raw)
	return hex.EncodeToString(h.Sum(nil)), nil
}

func canonicalRenderNumberTree(v any) (any, error) {
	switch x := v.(type) {
	case map[string]any:
		for k, child := range x {
			n, e := canonicalRenderNumberTree(child)
			if e != nil {
				return nil, e
			}
			x[k] = n
		}
	case []any:
		for i, child := range x {
			n, e := canonicalRenderNumberTree(child)
			if e != nil {
				return nil, e
			}
			x[i] = n
		}
	case json.Number:
		// The decoder has already validated JSON number syntax. Canonicalize as
		// a signed integer coefficient times 10^exponent without expanding it,
		// converting to floating point, or losing PostgreSQL numeric precision.
		s := string(x)
		sign := ""
		if strings.HasPrefix(s, "-") {
			sign, s = "-", s[1:]
		}
		exponent := new(big.Int)
		if i := strings.IndexAny(s, "eE"); i >= 0 {
			if _, ok := exponent.SetString(s[i+1:], 10); !ok {
				return nil, fmt.Errorf("invalid render snapshot number exponent")
			}
			s = s[:i]
		}
		if i := strings.IndexByte(s, '.'); i >= 0 {
			exponent.Sub(exponent, big.NewInt(int64(len(s)-i-1)))
			s = s[:i] + s[i+1:]
		}
		s = strings.TrimLeft(s, "0")
		if s == "" {
			return json.Number("0"), nil
		}
		coefficient := strings.TrimRight(s, "0")
		exponent.Add(exponent, big.NewInt(int64(len(s)-len(coefficient))))
		if exponent.Sign() == 0 {
			return json.Number(sign + coefficient), nil
		}
		return json.Number(sign + coefficient + "e" + exponent.String()), nil
	}
	return v, nil
}
