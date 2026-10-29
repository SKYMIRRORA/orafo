package httpapi

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"
	"orafo/internal/data"
	"orafo/internal/domain"
)

func personalDecode(w http.ResponseWriter, r *http.Request, in any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 16*1024)
	raw, e := io.ReadAll(r.Body)
	if e != nil || !utf8.Valid(raw) || len(bytes.TrimSpace(raw)) == 0 || bytes.TrimSpace(raw)[0] != '{' {
		fail(w, r, domain.E("invalid_argument", "请求必须为不超过16 KiB的有效JSON对象"))
		return false
	}
	// encoding/json replaces invalid escaped surrogates. Reject them before the
	// typed decoder instead of silently changing a user's saved preference.
	var untyped any
	if e = json.Unmarshal(raw, &untyped); e != nil || !personalValidEscapes(raw) {
		fail(w, r, domain.E("invalid_argument", "请求JSON包含无效字符"))
		return false
	}
	fields := map[string]json.RawMessage{}
	if e = json.Unmarshal(raw, &fields); e != nil {
		fail(w, r, domain.E("invalid_argument", "请求字段无效"))
		return false
	}
	// Every semantic request is a flat object. Disallow duplicate fields and
	// explicit null rather than interpreting either as a default or omission.
	check := json.NewDecoder(bytes.NewReader(raw))
	check.UseNumber()
	_, _ = check.Token()
	seen := map[string]bool{}
	for check.More() {
		key, e := check.Token()
		if e != nil {
			fail(w, r, domain.E("invalid_argument", "请求字段无效"))
			return false
		}
		name, ok := key.(string)
		if !ok || seen[name] {
			fail(w, r, domain.E("invalid_argument", "请求不能重复字段"))
			return false
		}
		seen[name] = true
		var value json.RawMessage
		if e = check.Decode(&value); e != nil || bytes.Equal(bytes.TrimSpace(value), []byte("null")) {
			fail(w, r, domain.E("invalid_argument", "请求字段不能为null"))
			return false
		}
	}
	required := []string{"messageId", "expectedRevision"}
	switch in.(type) {
	case *data.CreatePersonalMemory:
		required = []string{"id", "messageId", "text"}
	case *data.PatchPersonalProfile:
		required = append(required, "name", "instructions")
	}
	for _, key := range required {
		if _, ok := fields[key]; !ok {
			fail(w, r, domain.E("invalid_argument", "请求缺少必要字段"))
			return false
		}
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if e = d.Decode(in); e != nil {
		fail(w, r, domain.E("invalid_argument", "请求字段无效"))
		return false
	}
	if e = d.Decode(&struct{}{}); e != io.EOF {
		fail(w, r, domain.E("invalid_argument", "请求只能包含一个JSON对象"))
		return false
	}
	return true
}

func personalValidEscapes(raw []byte) bool {
	var token string
	inString, escaped := false, false
	for i := 0; i < len(raw); i++ {
		c := raw[i]
		if !inString {
			if c == '"' {
				inString = true
				token = ""
			}
			continue
		}
		if escaped {
			escaped = false
			token += string(c)
			continue
		}
		if c == '\\' {
			escaped = true
			token += string(c)
			continue
		}
		if c != '"' {
			token += string(c)
			continue
		}
		// A round trip through rune-aware UTF-8 must preserve the escaped string.
		// Explicit U+FFFD is allowed; unpaired UTF-16 surrogate escapes are not.
		for j := 0; j < len(token); j++ {
			if token[j] != '\\' {
				continue
			}
			j++
			if j >= len(token) {
				return false
			}
			if token[j] != 'u' {
				continue
			}
			if j+4 >= len(token) {
				return false
			}
			n := 0
			for k := 1; k <= 4; k++ {
				v := token[j+k]
				n *= 16
				switch {
				case v >= '0' && v <= '9':
					n += int(v - '0')
				case v >= 'a' && v <= 'f':
					n += int(v - 'a' + 10)
				case v >= 'A' && v <= 'F':
					n += int(v - 'A' + 10)
				default:
					return false
				}
			}
			j += 4
			if n >= 0xdc00 && n <= 0xdfff {
				return false
			}
			if n >= 0xd800 && n <= 0xdbff {
				if j+6 >= len(token) || token[j+1] != '\\' || token[j+2] != 'u' {
					return false
				}
				low := 0
				for k := 3; k <= 6; k++ {
					v := token[j+k]
					low *= 16
					switch {
					case v >= '0' && v <= '9':
						low += int(v - '0')
					case v >= 'a' && v <= 'f':
						low += int(v - 'a' + 10)
					case v >= 'A' && v <= 'F':
						low += int(v - 'A' + 10)
					default:
						return false
					}
				}
				if low < 0xdc00 || low > 0xdfff {
					return false
				}
				j += 6
			}
		}
		inString = false
	}
	return true
}

func personalResponse(w http.ResponseWriter, r *http.Request, status int, out any, e error) {
	if e != nil {
		fail(w, r, e)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	respond(w, status, out)
}
func (s *Server) personalProfile(w http.ResponseWriter, r *http.Request) {
	ss, ok := requireSession(w, r)
	if !ok {
		return
	}
	out, e := s.Store.PersonalProfile(r.Context(), ss.Principal)
	personalResponse(w, r, 200, out, e)
}
func (s *Server) patchPersonalProfile(w http.ResponseWriter, r *http.Request) {
	var in data.PatchPersonalProfile
	if !personalDecode(w, r, &in) {
		return
	}
	ss, ok := requireSession(w, r)
	if !ok {
		return
	}
	out, e := s.Store.SavePersonalProfile(r.Context(), ss.Principal, in)
	personalResponse(w, r, 200, out, e)
}
func (s *Server) personalMemories(w http.ResponseWriter, r *http.Request) {
	for key, values := range r.URL.Query() {
		if (key != "projectId" && key != "active") || len(values) != 1 {
			fail(w, r, domain.E("invalid_argument", "记忆筛选参数无效"))
			return
		}
	}
	q := r.URL.Query()
	if q.Has("active") && q.Get("active") != "true" && q.Get("active") != "false" {
		fail(w, r, domain.E("invalid_argument", "active筛选必须为true或false"))
		return
	}
	if q.Has("projectId") && q.Get("projectId") == "" {
		fail(w, r, domain.E("invalid_argument", "项目编号不能为空"))
		return
	}
	ss, ok := requireSession(w, r)
	if !ok {
		return
	}
	out, e := s.Store.PersonalMemories(r.Context(), ss.Principal, q.Get("projectId"), q.Has("projectId"), q.Get("active") == "true")
	personalResponse(w, r, 200, domain.Row{"memories": out}, e)
}
func (s *Server) createPersonalMemory(w http.ResponseWriter, r *http.Request) {
	var in data.CreatePersonalMemory
	if !personalDecode(w, r, &in) {
		return
	}
	ss, ok := requireSession(w, r)
	if !ok {
		return
	}
	out, e := s.Store.CreatePersonalMemory(r.Context(), ss.Principal, in)
	personalResponse(w, r, 201, out, e)
}
func (s *Server) patchPersonalMemory(w http.ResponseWriter, r *http.Request) {
	var in data.PatchPersonalMemory
	if !personalDecode(w, r, &in) {
		return
	}
	ss, ok := requireSession(w, r)
	if !ok {
		return
	}
	out, e := s.Store.UpdatePersonalMemory(r.Context(), ss.Principal, chi.URLParam(r, "id"), in)
	personalResponse(w, r, 200, out, e)
}
func (s *Server) deletePersonalMemory(w http.ResponseWriter, r *http.Request) {
	var in data.DeletePersonalMemory
	if !personalDecode(w, r, &in) {
		return
	}
	ss, ok := requireSession(w, r)
	if !ok {
		return
	}
	out, e := s.Store.DeletePersonalMemory(r.Context(), ss.Principal, chi.URLParam(r, "id"), in)
	personalResponse(w, r, 200, out, e)
}
