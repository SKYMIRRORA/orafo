package sandbox

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestPythonCheckpointContextValidationAndReport(t *testing.T) {
	r := pythonRequest(t, "open('/output/result.json','w').write('{}')")
	original, _ := json.Marshal(r)
	hash, _ := Validate(r)
	r.ContextFiles = []PythonContextFile{{Slot: "result-json", MediaType: "application/json", Data: []byte(`{"count":1}`)}}
	r.ContextFiles[0].SHA256 = Sum(r.ContextFiles[0].Data)
	if next, e := Validate(r); e != nil || next == hash {
		t.Fatal("context bytes not bound to request", e)
	}
	for _, tc := range []struct {
		name   string
		change func(*Request)
	}{
		{"hash", func(v *Request) { v.ContextFiles[0].SHA256 = strings.Repeat("0", 64) }},
		{"slot", func(v *Request) { v.ContextFiles[0].Slot = "../../program.py" }},
		{"mime", func(v *Request) { v.ContextFiles[0].MediaType = "text/html" }},
		{"duplicate", func(v *Request) { v.ContextFiles = append(v.ContextFiles, v.ContextFiles[0]) }},
		{"media-profile", func(v *Request) { v.Profile = ""; v.Program = nil; v.Outputs = nil }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			copy := r
			copy.ContextFiles = append([]PythonContextFile{}, r.ContextFiles...)
			tc.change(&copy)
			if _, e := Validate(copy); e == nil {
				t.Fatal("unsafe context admitted")
			}
		})
	}
	r.ContextFiles = nil
	after, _ := json.Marshal(r)
	again, _ := Validate(r)
	if string(original) != string(after) || again != hash {
		t.Fatal("absent context changed legacy wire/hash")
	}
}
