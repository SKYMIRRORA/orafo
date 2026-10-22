package harness

import (
	"bytes"
	"encoding/json"
	"image/png"
	"io"
	"orafo/internal/domain"
	"orafo/internal/sandbox"
	"unicode/utf8"
)

// This verifier runs in the trusted control plane over the sealed operation.
// It deliberately does not call the data-plane importer/validator: request
// identity, report schema and actual output bytes are checked independently.
func verifySandboxPythonResult(run Run, req sandbox.Request, op sandbox.Operation, requestHash, profile string) error {
	bad := func() error {
		return sandboxError("SANDBOX_OUTPUT_INVALID", "Python原操作、报告或输出未通过独立核验")
	}
	if !validSandboxPythonBinding(run.SandboxInspection) || req.Profile != sandbox.PythonProfile || req.Program == nil || sandbox.Sum([]byte(req.Program.Code)) != req.Program.SHA256 || req.Program.SHA256 != run.SandboxInspection.Python.CodeSHA256 || profile != run.SandboxInspection.Python.ProfileDigest || req.OperationID != run.SandboxInspection.OperationID || op.OperationID != run.SandboxInspection.OperationID || op.RequestHash != requestHash || op.ProfileDigest != profile || op.State != "succeeded" || !op.Sealed || !op.TerminationProven || len(op.Report) == 0 || len(op.Report) > 128<<10 || sandbox.Sum(op.Report) != op.ReportSHA256 || len(op.ContactSheet) != 0 || op.ContactSheetSHA256 != "" {
		return bad()
	}
	var report sandbox.PythonReport
	if !utf8.Valid(op.Report) || domain.StrictFilmJSON(op.Report, &report, []string{"schemaVersion", "profile", "codeSHA256", "inputs", "exitCode", "stdout", "stderr", "stdoutDroppedBytes", "stderrDroppedBytes", "outputs"}) != nil || report.SchemaVersion != 1 || report.Profile != sandbox.PythonProfile || report.CodeSHA256 != req.Program.SHA256 || report.ExitCode != 0 || len(report.Inputs) != len(run.SandboxInspection.Sources) || len(report.Outputs) != len(run.SandboxInspection.Python.Outputs) || len(op.Outputs) != len(report.Outputs) || len(report.Stdout) > 3*sandbox.MaxPythonStdioBytes || len(report.Stderr) > 3*sandbox.MaxPythonStdioBytes || report.StdoutDroppedBytes < 0 || report.StderrDroppedBytes < 0 || !utf8.ValidString(report.Stdout) || !utf8.ValidString(report.Stderr) {
		return bad()
	}
	for i, input := range report.Inputs {
		source := run.SandboxInspection.Sources[i]
		if input.AssetID != source.AssetID || input.SHA256 != source.SHA256 || input.MediaType != source.MediaType || int64(input.Bytes) != source.Size {
			return bad()
		}
	}
	if len(report.ContextInputs) != len(req.ContextFiles) || len(req.ContextFiles) > 3 || (workspaceBinding(run) == nil && len(req.ContextFiles) != 0) {
		return bad()
	}
	seenContext := map[string]bool{}
	for i, file := range req.ContextFiles {
		declared := report.ContextInputs[i]
		if seenContext[file.Slot] || len(file.Data) < 1 || len(file.Data) > sandbox.MaxPythonFileBytes || file.SHA256 != sandbox.Sum(file.Data) || declared.Slot != file.Slot || declared.MediaType != file.MediaType || declared.Bytes != len(file.Data) || declared.SHA256 != file.SHA256 {
			return bad()
		}
		seenContext[file.Slot] = true
		switch file.Slot {
		case "result-json":
			if file.MediaType != "application/json" || !validSandboxPythonJSON(file.Data) {
				return bad()
			}
		case "result-text":
			if file.MediaType != "text/plain" || !utf8.Valid(file.Data) || bytes.IndexByte(file.Data, 0) >= 0 {
				return bad()
			}
		case "result-image":
			cfg, err := png.DecodeConfig(bytes.NewReader(file.Data))
			if file.MediaType != "image/png" || err != nil || cfg.Width < 1 || cfg.Height < 1 || int64(cfg.Width)*int64(cfg.Height) > 4<<20 {
				return bad()
			}
			im, err := png.Decode(bytes.NewReader(file.Data))
			if err != nil || im.Bounds().Dx() != cfg.Width || im.Bounds().Dy() != cfg.Height {
				return bad()
			}
		default:
			return bad()
		}
	}
	total := len(op.Report)
	for i, expected := range run.SandboxInspection.Python.Outputs {
		output, declared := op.Outputs[i], report.Outputs[i]
		if output.Slot != expected.Slot || output.MediaType != expected.MediaType || len(output.Data) == 0 || len(output.Data) > sandbox.MaxPythonFileBytes || sandbox.Sum(output.Data) != output.SHA256 || declared.Slot != output.Slot || declared.MediaType != output.MediaType || declared.Bytes != len(output.Data) || declared.SHA256 != output.SHA256 {
			return bad()
		}
		total += len(output.Data)
		switch output.MediaType {
		case "application/json":
			if !validSandboxPythonJSON(output.Data) {
				return bad()
			}
		case "text/plain":
			if !utf8.Valid(output.Data) || bytes.IndexByte(output.Data, 0) >= 0 {
				return bad()
			}
		case "image/png":
			cfg, e := png.DecodeConfig(bytes.NewReader(output.Data))
			if e != nil || cfg.Width < 1 || cfg.Height < 1 || int64(cfg.Width)*int64(cfg.Height) > 4<<20 {
				return bad()
			}
			im, e := png.Decode(bytes.NewReader(output.Data))
			if e != nil || im.Bounds().Dx() != cfg.Width || im.Bounds().Dy() != cfg.Height {
				return bad()
			}
		default:
			return bad()
		}
	}
	if total > sandbox.MaxPythonOutputBytes {
		return bad()
	}
	return nil
}

// Bounded JSON accepts any one JSON value, but refuses duplicate keys and
// pathological depth. This avoids permissive map decoding hiding conflicts.
func validSandboxPythonJSON(raw []byte) bool {
	if !utf8.Valid(raw) || !json.Valid(raw) {
		return false
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.UseNumber()
	var walk func(int) bool
	walk = func(depth int) bool {
		if depth > 64 {
			return false
		}
		token, e := d.Token()
		if e != nil {
			return false
		}
		delim, ok := token.(json.Delim)
		if !ok {
			return true
		}
		switch delim {
		case '{':
			seen := map[string]bool{}
			for d.More() {
				key, e := d.Token()
				k, ok := key.(string)
				if e != nil || !ok || seen[k] {
					return false
				}
				seen[k] = true
				if !walk(depth + 1) {
					return false
				}
			}
		case '[':
			for d.More() {
				if !walk(depth + 1) {
					return false
				}
			}
		default:
			return false
		}
		_, e = d.Token()
		return e == nil
	}
	if !walk(0) {
		return false
	}
	_, e := d.Token()
	return e == io.EOF
}

func sandboxResourceFilename(slot string) string {
	switch slot {
	case "result-json":
		return "result.json"
	case "result-text":
		return "result.txt"
	case "result-image":
		return "result.png"
	}
	return ""
}
