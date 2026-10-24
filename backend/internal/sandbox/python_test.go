package sandbox

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func pythonRequest(t *testing.T, code string) Request {
	r := sampleRequest(t)
	r.Profile = PythonProfile
	r.Program = &PythonProgram{Code: code, SHA256: Sum([]byte(code))}
	r.Outputs = []PythonOutputSpec{{Slot: "result-json", MediaType: "application/json"}}
	return r
}
func TestPythonRequestIdentityAndLegacyWire(t *testing.T) {
	r := sampleRequest(t)
	b, _ := json.Marshal(r)
	if bytes.Contains(b, []byte("profile")) || bytes.Contains(b, []byte("program")) || bytes.Contains(b, []byte("outputs")) {
		t.Fatal("legacy wire changed")
	}
	first, e := Validate(r)
	if e != nil {
		t.Fatal(e)
	}
	var decoded Request
	if json.Unmarshal(b, &decoded) != nil {
		t.Fatal("legacy decode")
	}
	second, _ := Validate(decoded)
	if first != second {
		t.Fatal("legacy digest changed")
	}
	r = pythonRequest(t, "print('ok')")
	initial, e := Validate(r)
	if e != nil {
		t.Fatal(e)
	}
	r.Program.Code += "\n"
	if _, e = Validate(r); e == nil {
		t.Fatal("stale code hash accepted")
	}
	r.Program.SHA256 = Sum([]byte(r.Program.Code))
	changed, _ := Validate(r)
	if initial == changed {
		t.Fatal("code omitted from identity")
	}
	r.Profile = Profile
	if _, e = Validate(r); e == nil {
		t.Fatal("legacy profile accepted executable code")
	}
	r = pythonRequest(t, strings.Repeat("x", MaxPythonCodeBytes+1))
	if _, e = Validate(r); e == nil {
		t.Fatal("oversize program")
	}
	r = pythonRequest(t, "pass")
	r.Outputs = append(r.Outputs, r.Outputs[0])
	if _, e = Validate(r); e == nil {
		t.Fatal("duplicate slots")
	}
	r = pythonRequest(t, "pass")
	r.Outputs[0].MediaType = "text/html"
	if _, e = Validate(r); e == nil {
		t.Fatal("active output type")
	}
}

func TestPythonProfileDoesNotChangeLegacyDigest(t *testing.T) {
	root := t.TempDir()
	rootfs := filepath.Join(root, "rootfs")
	runtimeDir := filepath.Join(root, "runtime")
	if e := os.Mkdir(rootfs, 0755); e != nil {
		t.Fatal(e)
	}
	if e := os.Mkdir(runtimeDir, 0755); e != nil {
		t.Fatal(e)
	}
	runsc := filepath.Join(runtimeDir, "runsc")
	if e := os.WriteFile(runsc, []byte("synthetic-runtime-for-digest-only"), 0755); e != nil {
		t.Fatal(e)
	}
	legacy, e := MakeProfile(rootfs, runsc, filepath.Join(root, "state"))
	if e != nil {
		t.Fatal(e)
	}
	b, _ := json.Marshal([]string{Profile, legacy.RootFSDigest, legacy.RuntimeDigest, "systrap", "network-none", "gofer-network-new", "nonroot-65532", "one-exec", "limits-v1"})
	if legacy.Profile != "" || legacy.ProfileDigest != Sum(b) {
		t.Fatal("legacy profile digest algorithm changed")
	}
	python, e := MakePythonProfile(rootfs, runsc, filepath.Join(root, "python-state"))
	if e != nil || python.Profile != PythonProfile || python.ProfileDigest == legacy.ProfileDigest {
		t.Fatal("Python profile is not separated", e)
	}
	if python.RootFSDigest != legacy.RootFSDigest || python.RuntimeDigest != legacy.RuntimeDigest {
		t.Fatal("measurement mismatch")
	}
}
func validPythonReceipt(t *testing.T) (Request, []byte, []PythonOutput) {
	r := pythonRequest(t, "pass")
	f := r.Manifest.Files[0]
	data := []byte(`{"ok":true}`)
	outputs := []PythonOutput{{Slot: "result-json", MediaType: "application/json", Data: data, SHA256: Sum(data)}}
	v := PythonReport{SchemaVersion: 1, Profile: PythonProfile, CodeSHA256: r.Program.SHA256, Inputs: []PythonInputReport{{AssetID: f.AssetID, SHA256: f.SHA256, MediaType: f.MediaType, Bytes: len(f.Data)}}, Outputs: []PythonOutputReport{{Slot: "result-json", MediaType: "application/json", Bytes: len(data), SHA256: Sum(data)}}}
	b, _ := json.Marshal(v)
	return r, b, outputs
}
func TestPythonIndependentVerifierRejectsForgedAndActiveOutput(t *testing.T) {
	r, b, outputs := validPythonReceipt(t)
	if _, e := ValidatePythonOutputs(r, b, outputs); e != nil {
		t.Fatal(e)
	}
	var v PythonReport
	_ = json.Unmarshal(b, &v)
	v.CodeSHA256 = Sum([]byte("foreign"))
	forged, _ := json.Marshal(v)
	if _, e := ValidatePythonOutputs(r, forged, outputs); e == nil {
		t.Fatal("foreign program")
	}
	outputs[0].Data = []byte(`{"ok":false}`)
	if _, e := ValidatePythonOutputs(r, b, outputs); e == nil {
		t.Fatal("tampered actual bytes")
	}
	if validatePythonData(PythonOutputSpec{MediaType: "image/png"}, []byte("<svg onload=alert(1)>")) == nil {
		t.Fatal("active content")
	}
	if validatePythonData(PythonOutputSpec{MediaType: "text/plain"}, []byte{0xff}) == nil {
		t.Fatal("invalid UTF8")
	}
	if validatePythonData(PythonOutputSpec{MediaType: "application/json"}, []byte("{}{}")) == nil {
		t.Fatal("trailing JSON")
	}
}
func TestPythonFrozenImportRejectsExtraFileAndLink(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("trusted importer requires Linux O_NOFOLLOW")
	}
	r, b, outputs := validPythonReceipt(t)
	dir := t.TempDir()
	if e := os.WriteFile(filepath.Join(dir, "report.json"), b, 0600); e != nil {
		t.Fatal(e)
	}
	if e := os.WriteFile(filepath.Join(dir, "result.json"), outputs[0].Data, 0600); e != nil {
		t.Fatal(e)
	}
	if _, _, e := ImportPythonFrozen(dir, r); e != nil {
		t.Fatal(e)
	}
	if e := os.WriteFile(filepath.Join(dir, "unexpected"), []byte("x"), 0600); e != nil {
		t.Fatal(e)
	}
	if _, _, e := ImportPythonFrozen(dir, r); e == nil {
		t.Fatal("extra output accepted")
	}
	_ = os.Remove(filepath.Join(dir, "unexpected"))
	_ = os.Remove(filepath.Join(dir, "result.json"))
	if e := os.Symlink("report.json", filepath.Join(dir, "result.json")); e != nil {
		t.Skip("symlink unavailable")
	}
	if _, _, e := ImportPythonFrozen(dir, r); e == nil {
		t.Fatal("symlink accepted")
	}
}
