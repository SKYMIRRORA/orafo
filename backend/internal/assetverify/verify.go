// Package assetverify checks only bytes explicitly named by a provided index.
// It neither copies data nor establishes backup completeness or restorability.
package assetverify

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"
)

const MaxIndexBytes = 4 << 20
const MaxRecords = 10000
const MaxObjectBytes int64 = 1 << 40

type Error struct{ Code string }

func (e *Error) Error() string  { return e.Code }
func invalid(code string) error { return &Error{code} }

func validEscapedUnicode(raw []byte) bool {
	quoted := false
	for i := 0; i < len(raw); i++ {
		if raw[i] == '"' {
			quoted = !quoted
			continue
		}
		if !quoted || raw[i] != '\\' {
			continue
		}
		i++
		if i >= len(raw) {
			return false
		}
		if raw[i] != 'u' {
			continue
		}
		if i+4 >= len(raw) {
			return false
		}
		code, err := strconv.ParseUint(string(raw[i+1:i+5]), 16, 16)
		if err != nil {
			return false
		}
		i += 4
		if code >= 0xD800 && code <= 0xDBFF {
			if i+6 >= len(raw) || raw[i+1] != '\\' || raw[i+2] != 'u' {
				return false
			}
			low, err := strconv.ParseUint(string(raw[i+3:i+7]), 16, 16)
			if err != nil || low < 0xDC00 || low > 0xDFFF {
				return false
			}
			i += 6
		} else if code >= 0xDC00 && code <= 0xDFFF {
			return false
		}
	}
	return true
}

type Entry struct {
	ID          string `json:"id"`
	WorkspaceID string `json:"workspace_id"`
	Key         string `json:"storage_key"`
	SHA256      string `json:"sha256"`
	Size        int64  `json:"size"`
}
type Index struct {
	Entries     []Entry
	Digest      string
	ObjectCount int
	TotalBytes  int64
}

func ValidID(id string) bool {
	u, err := uuid.Parse(id)
	return err == nil && u != uuid.Nil && u.String() == id
}

// The decoder reads only primitive, exact-case fields and rejects duplicates,
// nulls, unknown keys, floats, invalid UTF-8 and trailing JSON before any I/O.
func Parse(raw []byte, workspace string) (Index, error) {
	out := Index{}
	if !ValidID(workspace) || len(raw) == 0 || len(raw) > MaxIndexBytes || !utf8.Valid(raw) || !validEscapedUnicode(raw) {
		return out, invalid("INDEX_INVALID")
	}
	sum := sha256.Sum256(raw)
	out.Digest = hex.EncodeToString(sum[:])
	d := json.NewDecoder(bytes.NewReader(raw))
	d.UseNumber()
	tok, err := d.Token()
	if err != nil || tok != json.Delim('[') {
		return Index{}, invalid("INDEX_INVALID")
	}
	ids, objects := map[string]bool{}, map[string]int64{}
	for d.More() {
		if len(out.Entries) >= MaxRecords {
			return Index{}, invalid("INDEX_LIMIT")
		}
		tok, err = d.Token()
		if err != nil || tok != json.Delim('{') {
			return Index{}, invalid("INDEX_INVALID")
		}
		fields, seen := map[string]string{}, map[string]bool{}
		var size int64
		for d.More() {
			key, e := d.Token()
			if e != nil {
				return Index{}, invalid("INDEX_INVALID")
			}
			name, ok := key.(string)
			if !ok || seen[name] {
				return Index{}, invalid("INDEX_INVALID")
			}
			seen[name] = true
			value, e := d.Token()
			if e != nil {
				return Index{}, invalid("INDEX_INVALID")
			}
			if name == "size" {
				n, ok := value.(json.Number)
				if !ok || strings.ContainsAny(n.String(), ".eE+-") {
					return Index{}, invalid("INDEX_INVALID")
				}
				size, e = strconv.ParseInt(n.String(), 10, 64)
				if e != nil || size < 1 || size > MaxObjectBytes {
					return Index{}, invalid("INDEX_LIMIT")
				}
			} else {
				switch name {
				case "id", "workspace_id", "storage_key", "sha256", "mime_type", "name":
				default:
					return Index{}, invalid("INDEX_INVALID")
				}
				s, ok := value.(string)
				if !ok || len(s) > 4096 || strings.ContainsRune(s, 0) {
					return Index{}, invalid("INDEX_INVALID")
				}
				fields[name] = s
			}
		}
		tok, err = d.Token()
		if err != nil || tok != json.Delim('}') {
			return Index{}, invalid("INDEX_INVALID")
		}
		e := Entry{fields["id"], fields["workspace_id"], fields["storage_key"], fields["sha256"], size}
		hash, err := hex.DecodeString(e.SHA256)
		if !seen["size"] || !ValidID(e.ID) || e.WorkspaceID != workspace || len(hash) != 32 || err != nil || strings.ToLower(e.SHA256) != e.SHA256 || strings.ReplaceAll(e.Key, `\`, "/") != e.SHA256[:2]+"/"+e.SHA256 || ids[e.ID] {
			return Index{}, invalid("INDEX_INVALID")
		}
		ids[e.ID] = true
		key := e.WorkspaceID + "/" + e.SHA256
		if prior, ok := objects[key]; ok {
			if prior != size {
				return Index{}, invalid("INDEX_CONFLICT")
			}
		} else {
			if out.TotalBytes > MaxObjectBytes-size {
				return Index{}, invalid("INDEX_LIMIT")
			}
			objects[key] = size
			out.TotalBytes += size
			out.ObjectCount++
		}
		out.Entries = append(out.Entries, e)
	}
	tok, err = d.Token()
	if err != nil || tok != json.Delim(']') || len(out.Entries) == 0 {
		return Index{}, invalid("INDEX_INVALID")
	}
	if _, err = d.Token(); err != io.EOF {
		return Index{}, invalid("INDEX_INVALID")
	}
	return out, nil
}

// RootIdentity binds explicit resume to the same lexical directory without
// storing or publishing its path. No filesystem proof is inferred from it.
func RootIdentity(root string) (string, string, error) {
	if root == "" {
		return "", "", invalid("ROOT_INVALID")
	}
	abs, err := filepath.Abs(root)
	if err != nil {
		return "", "", invalid("ROOT_INVALID")
	}
	sum := sha256.Sum256([]byte(abs))
	return abs, hex.EncodeToString(sum[:]), nil
}

// Anchor each component relative to its already-open parent. A separate
// absolute Lstat walk followed by OpenRoot would leave a root-swap race.
func openVerificationRoot(ctx context.Context, root string) (*os.Root, error) {
	abs, err := filepath.Abs(root)
	if err != nil {
		return nil, invalid("ROOT_UNAVAILABLE")
	}
	base := filepath.VolumeName(abs) + string(filepath.Separator)
	rel, err := filepath.Rel(base, abs)
	if err != nil {
		return nil, invalid("ROOT_UNAVAILABLE")
	}
	current, err := os.OpenRoot(base)
	if err != nil {
		return nil, invalid("ROOT_UNAVAILABLE")
	}
	if rel == "." {
		return current, nil
	}
	for _, part := range strings.Split(rel, string(filepath.Separator)) {
		if err = ctx.Err(); err != nil {
			current.Close()
			return nil, err
		}
		before, e := current.Lstat(part)
		if e != nil || !before.IsDir() || before.Mode()&os.ModeSymlink != 0 {
			current.Close()
			return nil, invalid("ROOT_UNAVAILABLE")
		}
		next, e := current.OpenRoot(part)
		if e != nil {
			current.Close()
			return nil, invalid("ROOT_UNAVAILABLE")
		}
		after, e := next.Stat(".")
		if e != nil || !os.SameFile(before, after) {
			next.Close()
			current.Close()
			return nil, invalid("ROOT_UNAVAILABLE")
		}
		current.Close()
		current = next
	}
	return current, nil
}

func Verify(ctx context.Context, root string, index Index) error {
	r, err := openVerificationRoot(ctx, root)
	if err != nil {
		return err
	}
	defer r.Close()
	seen := map[string]bool{}
	for _, e := range index.Entries {
		if err := ctx.Err(); err != nil {
			return err
		}
		rel := filepath.FromSlash(e.WorkspaceID + "/" + strings.ReplaceAll(e.Key, `\`, "/"))
		if seen[rel] {
			continue
		}
		seen[rel] = true
		parts := strings.Split(filepath.ToSlash(rel), "/")
		for i := range parts {
			info, err := r.Lstat(filepath.FromSlash(strings.Join(parts[:i+1], "/")))
			if err != nil || info.Mode()&os.ModeSymlink != 0 || (i < len(parts)-1 && !info.IsDir()) || (i == len(parts)-1 && !info.Mode().IsRegular()) {
				return invalid("OBJECT_UNAVAILABLE")
			}
		}
		f, err := r.Open(rel)
		if err != nil {
			return invalid("OBJECT_UNAVAILABLE")
		}
		err = verifyFile(ctx, f, e)
		_ = f.Close()
		if err != nil {
			return err
		}
	}
	return nil
}

func verifyFile(ctx context.Context, f *os.File, e Entry) error {
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() != e.Size {
		return invalid("SIZE_MISMATCH")
	}
	h := sha256.New()
	var total int64
	buf := make([]byte, 128<<10)
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		n, err := f.Read(buf)
		if n > 0 {
			total += int64(n)
			if total > e.Size {
				return invalid("SIZE_MISMATCH")
			}
			_, _ = h.Write(buf[:n])
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			return invalid("OBJECT_UNAVAILABLE")
		}
	}
	if total != e.Size {
		return invalid("SIZE_MISMATCH")
	}
	if hex.EncodeToString(h.Sum(nil)) != e.SHA256 {
		return invalid("HASH_MISMATCH")
	}
	return nil
}
