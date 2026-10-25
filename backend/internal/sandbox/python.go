package sandbox

import (
	"bytes"
	"encoding/json"
	"image"
	_ "image/png"
	"io"
	"os"
	"path/filepath"
	"unicode/utf8"
)

const PythonProfile = "python-offline-v1"
const MaxPythonCodeBytes = 32 << 10
const MaxPythonFileBytes = 1 << 20
const MaxPythonOutputBytes = 4 << 20
const MaxPythonStdioBytes = 16 << 10

type PythonProgram struct {
	Code   string `json:"code"`
	SHA256 string `json:"sha256"`
}
type PythonOutputSpec struct {
	Slot      string `json:"slot"`
	MediaType string `json:"mediaType"`
}
type PythonOutput struct {
	Slot      string `json:"slot"`
	MediaType string `json:"mediaType"`
	Data      []byte `json:"data"`
	SHA256    string `json:"sha256"`
}

// Checkpoint files are immutable data inputs, never programs or credentials.
// They are independently validated and mounted under the read-only input tree.
type PythonContextFile struct {
	Slot      string `json:"slot"`
	MediaType string `json:"mediaType"`
	Data      []byte `json:"data"`
	SHA256    string `json:"sha256"`
}
type PythonContextReport struct {
	Slot      string `json:"slot"`
	MediaType string `json:"mediaType"`
	Bytes     int    `json:"bytes"`
	SHA256    string `json:"sha256"`
}
type PythonInputReport struct {
	AssetID   string `json:"assetId"`
	SHA256    string `json:"sha256"`
	MediaType string `json:"mediaType"`
	Bytes     int    `json:"bytes"`
}
type PythonOutputReport struct {
	Slot      string `json:"slot"`
	MediaType string `json:"mediaType"`
	Bytes     int    `json:"bytes"`
	SHA256    string `json:"sha256"`
}
type PythonReport struct {
	SchemaVersion      int                   `json:"schemaVersion"`
	Profile            string                `json:"profile"`
	CodeSHA256         string                `json:"codeSHA256"`
	Inputs             []PythonInputReport   `json:"inputs"`
	ExitCode           int                   `json:"exitCode"`
	Stdout             string                `json:"stdout"`
	Stderr             string                `json:"stderr"`
	StdoutDroppedBytes int64                 `json:"stdoutDroppedBytes"`
	StderrDroppedBytes int64                 `json:"stderrDroppedBytes"`
	Outputs            []PythonOutputReport  `json:"outputs"`
	ContextInputs      []PythonContextReport `json:"contextInputs,omitempty"`
}

func RequestProfile(r Request) string {
	if r.Profile == "" {
		return Profile
	}
	return r.Profile
}
func PythonOutputFilename(s PythonOutputSpec) (string, bool) {
	switch s.Slot {
	case "result-json":
		return "result.json", s.MediaType == "application/json"
	case "result-text":
		return "result.txt", s.MediaType == "text/plain"
	case "result-image":
		return "result.png", s.MediaType == "image/png"
	}
	return "", false
}
func validateProfileRequest(r Request) error {
	if RequestProfile(r) == Profile {
		if r.Program != nil || len(r.Outputs) != 0 || len(r.ContextFiles) != 0 {
			return failure("input_invalid")
		}
		return nil
	}
	if r.Profile != PythonProfile {
		return failure("profile_unsupported")
	}
	if r.Program == nil || len(r.Program.Code) == 0 || len(r.Program.Code) > MaxPythonCodeBytes || !utf8.ValidString(r.Program.Code) || r.Program.SHA256 != Sum([]byte(r.Program.Code)) || len(r.Outputs) < 1 || len(r.Outputs) > 3 {
		return failure("input_invalid")
	}
	seen := map[string]bool{}
	for _, s := range r.Outputs {
		if _, ok := PythonOutputFilename(s); !ok || seen[s.Slot] {
			return failure("input_invalid")
		}
		seen[s.Slot] = true
	}
	if len(r.ContextFiles) > 3 {
		return failure("input_invalid")
	}
	seen = map[string]bool{}
	for _, f := range r.ContextFiles {
		if seen[f.Slot] || f.SHA256 != Sum(f.Data) || ValidatePythonFile(PythonOutputSpec{Slot: f.Slot, MediaType: f.MediaType}, f.Data) != nil {
			return failure("input_invalid")
		}
		seen[f.Slot] = true
	}
	return nil
}
func ValidatePythonFile(spec PythonOutputSpec, data []byte) error {
	if _, ok := PythonOutputFilename(spec); !ok {
		return failure("output_invalid")
	}
	return validatePythonData(spec, data)
}
func validatePythonData(spec PythonOutputSpec, data []byte) error {
	if len(data) == 0 || len(data) > MaxPythonFileBytes {
		return failure("output_invalid")
	}
	switch spec.MediaType {
	case "application/json":
		if !utf8.Valid(data) {
			return failure("output_invalid")
		}
		d := json.NewDecoder(bytes.NewReader(data))
		var v any
		if d.Decode(&v) != nil || d.Decode(new(any)) != io.EOF {
			return failure("output_invalid")
		}
	case "text/plain":
		if !utf8.Valid(data) || bytes.IndexByte(data, 0) >= 0 {
			return failure("output_invalid")
		}
	case "image/png":
		c, format, e := image.DecodeConfig(bytes.NewReader(data))
		if e != nil || format != "png" || c.Width < 1 || c.Height < 1 || int64(c.Width)*int64(c.Height) > 4<<20 {
			return failure("output_invalid")
		}
		im, format, e := image.Decode(bytes.NewReader(data))
		if e != nil || format != "png" || im.Bounds().Dx() != c.Width || im.Bounds().Dy() != c.Height {
			return failure("output_invalid")
		}
	default:
		return failure("output_invalid")
	}
	return nil
}

// ValidatePythonOutputs is also used by the independent control-plane verifier.
// It validates actual bytes, input identity, report shape and every output hash.
func ValidatePythonOutputs(r Request, raw []byte, outputs []PythonOutput) (PythonReport, error) {
	var value PythonReport
	if r.Profile != PythonProfile || validateProfileRequest(r) != nil || len(raw) == 0 || len(raw) > 128<<10 {
		return value, failure("output_invalid")
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if d.Decode(&value) != nil || d.Decode(new(any)) != io.EOF || value.SchemaVersion != 1 || value.Profile != PythonProfile || value.CodeSHA256 != r.Program.SHA256 || value.ExitCode != 0 || len(value.Inputs) != len(r.Manifest.Files) || len(value.Outputs) != len(r.Outputs) || len(outputs) != len(r.Outputs) || len(value.Stdout) > MaxPythonStdioBytes*3 || len(value.Stderr) > MaxPythonStdioBytes*3 || value.StdoutDroppedBytes < 0 || value.StderrDroppedBytes < 0 {
		return value, failure("output_invalid")
	}
	for i, f := range r.Manifest.Files {
		v := value.Inputs[i]
		if v.AssetID != f.AssetID || v.SHA256 != f.SHA256 || v.MediaType != f.MediaType || v.Bytes != len(f.Data) {
			return value, failure("output_invalid")
		}
	}
	if len(value.ContextInputs) != len(r.ContextFiles) {
		return value, failure("output_invalid")
	}
	for i, f := range r.ContextFiles {
		v := value.ContextInputs[i]
		if v.Slot != f.Slot || v.MediaType != f.MediaType || v.Bytes != len(f.Data) || v.SHA256 != f.SHA256 {
			return value, failure("output_invalid")
		}
	}
	total := len(raw)
	for i, spec := range r.Outputs {
		o, v := outputs[i], value.Outputs[i]
		if o.Slot != spec.Slot || o.MediaType != spec.MediaType || o.SHA256 != Sum(o.Data) || v.Slot != o.Slot || v.MediaType != o.MediaType || v.SHA256 != o.SHA256 || v.Bytes != len(o.Data) || validatePythonData(spec, o.Data) != nil {
			return value, failure("output_invalid")
		}
		total += len(o.Data)
	}
	if total > MaxPythonOutputBytes {
		return value, failure("output_invalid")
	}
	return value, nil
}
func ImportPythonFrozen(dir string, r Request) ([]byte, []PythonOutput, error) {
	entries, e := os.ReadDir(dir)
	if e != nil || len(entries) != 1+len(r.Outputs) {
		return nil, nil, failure("output_invalid")
	}
	want := map[string]bool{"report.json": true}
	for _, spec := range r.Outputs {
		name, ok := PythonOutputFilename(spec)
		if !ok {
			return nil, nil, failure("output_invalid")
		}
		want[name] = true
	}
	for _, entry := range entries {
		if !want[entry.Name()] {
			return nil, nil, failure("output_invalid")
		}
	}
	raw, e := readRegular(filepath.Join(dir, "report.json"), 128<<10)
	if e != nil {
		return nil, nil, e
	}
	outputs := []PythonOutput{}
	for _, spec := range r.Outputs {
		name, _ := PythonOutputFilename(spec)
		b, e := readRegular(filepath.Join(dir, name), MaxPythonFileBytes)
		if e != nil {
			return nil, nil, e
		}
		outputs = append(outputs, PythonOutput{Slot: spec.Slot, MediaType: spec.MediaType, Data: b, SHA256: Sum(b)})
	}
	if _, e = ValidatePythonOutputs(r, raw, outputs); e != nil {
		return nil, nil, e
	}
	return raw, outputs, nil
}
