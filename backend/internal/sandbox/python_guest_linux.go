//go:build linux

package sandbox

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
)

type pythonGuestPlan struct {
	CodeSHA256 string             `json:"codeSHA256"`
	Outputs    []PythonOutputSpec `json:"outputs"`
}

// RunGuestPython is the trusted guest init, never the user's code. Only this
// init runs as guest root with SETUID/SETGID; Python runs as 65532 without caps.
// A root-owned reserved report in a sticky directory cannot be forged by code.
func RunGuestPython() error {
	if os.Geteuid() != 0 {
		return failure("profile_unsupported")
	}
	b, e := os.ReadFile("/input/manifest.json")
	if e != nil {
		return e
	}
	var m wireManifest
	if json.Unmarshal(b, &m) != nil || m.SchemaVersion != 1 || len(m.Files) < 1 || len(m.Files) > 16 {
		return failure("input_invalid")
	}
	b, e = os.ReadFile("/input/python.json")
	if e != nil {
		return e
	}
	var plan pythonGuestPlan
	if json.Unmarshal(b, &plan) != nil {
		return failure("input_invalid")
	}
	code, e := os.ReadFile("/input/program.py")
	if e != nil || len(code) > MaxPythonCodeBytes || Sum(code) != plan.CodeSHA256 {
		return failure("input_invalid")
	}
	report := PythonReport{SchemaVersion: 1, Profile: PythonProfile, CodeSHA256: plan.CodeSHA256, Inputs: []PythonInputReport{}, Outputs: []PythonOutputReport{}}
	for i, f := range m.Files {
		if f.Path != filepath.Join("/input", "asset-"+twoDigits(i)) || !ValidateID(f.AssetID) {
			return failure("input_invalid")
		}
		data, e := os.ReadFile(f.Path)
		if e != nil || len(data) != f.Bytes || Sum(data) != f.SHA256 {
			return failure("input_invalid")
		}
		report.Inputs = append(report.Inputs, PythonInputReport{AssetID: f.AssetID, SHA256: f.SHA256, MediaType: f.MediaType, Bytes: f.Bytes})
	}
	if len(m.ContextFiles) > 3 {
		return failure("input_invalid")
	}
	seen := map[string]bool{}
	for _, f := range m.ContextFiles {
		name, ok := PythonOutputFilename(PythonOutputSpec{Slot: f.Slot, MediaType: f.MediaType})
		if !ok || seen[f.Slot] || f.Path != "/input/workspace/"+name {
			return failure("input_invalid")
		}
		seen[f.Slot] = true
		data, err := readRegular(f.Path, MaxPythonFileBytes)
		if err != nil || len(data) != f.Bytes || Sum(data) != f.SHA256 || ValidatePythonFile(PythonOutputSpec{Slot: f.Slot, MediaType: f.MediaType}, data) != nil {
			return failure("input_invalid")
		}
		report.ContextInputs = append(report.ContextInputs, PythonContextReport{Slot: f.Slot, MediaType: f.MediaType, Bytes: f.Bytes, SHA256: f.SHA256})
	}
	reserved, e := os.OpenFile("/output/report.json", os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if e != nil {
		return e
	}
	defer reserved.Close()
	stdout, stderr := &boundedLog{max: MaxPythonStdioBytes}, &boundedLog{max: MaxPythonStdioBytes}
	cmd := exec.Command("/usr/local/bin/python3", "-I", "-S", "-B", "/input/program.py")
	cmd.Env = []string{"PATH=/usr/local/bin:/usr/bin:/bin", "LANG=C.UTF-8", "LC_ALL=C.UTF-8", "HOME=/work", "TMPDIR=/tmp"}
	cmd.Dir = "/work"
	cmd.SysProcAttr = &syscall.SysProcAttr{Credential: &syscall.Credential{Uid: 65532, Gid: 65532, NoSetGroups: false}, Setpgid: true, Pdeathsig: syscall.SIGKILL}
	cmd.Stdout = stdout
	cmd.Stderr = stderr
	runErr := cmd.Run()
	report.Stdout = string(stdout.Bytes())
	report.Stderr = string(stderr.Bytes())
	report.StdoutDroppedBytes = stdout.dropped
	report.StderrDroppedBytes = stderr.dropped
	if runErr != nil {
		return failure("python_failed")
	}
	for _, spec := range plan.Outputs {
		name, ok := PythonOutputFilename(spec)
		if !ok {
			return failure("input_invalid")
		}
		data, e := readRegular(filepath.Join("/output", name), MaxPythonFileBytes)
		if e != nil || validatePythonData(spec, data) != nil {
			return failure("output_invalid")
		}
		report.Outputs = append(report.Outputs, PythonOutputReport{Slot: spec.Slot, MediaType: spec.MediaType, Bytes: len(data), SHA256: Sum(data)})
	}
	b, e = json.Marshal(report)
	if e != nil || len(b) > 128<<10 {
		return failure("output_invalid")
	}
	if _, e = reserved.Write(b); e != nil {
		return e
	}
	return reserved.Sync()
}

func twoDigits(i int) string { return string([]byte{'0' + byte(i/10), '0' + byte(i%10)}) }
