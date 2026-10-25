package harness

import (
	"orafo/internal/domain"
	"orafo/internal/sandbox"
	"os"
	"strings"
	"unicode/utf8"
)

const SandboxPythonPurpose = "python-offline"

// Only the explicitly submitted code is executable. No natural-language tool
// or generic Run body can grant this profile or synthesize code authority.
type SandboxPythonRequest struct {
	ID        string                     `json:"id"`
	SessionID string                     `json:"sessionId"`
	ProjectID string                     `json:"projectId"`
	BranchID  string                     `json:"branchId"`
	AssetIDs  []string                   `json:"assetIds"`
	Code      string                     `json:"code"`
	Outputs   []sandbox.PythonOutputSpec `json:"outputs"`
	Workspace *SandboxWorkspaceBinding   `json:"workspace,omitempty"`
}

// Public metadata deliberately omits source code. The exact program remains
// in the authenticated admission record, never copied into public Run data.
type SandboxPythonBinding struct {
	Profile       string                     `json:"profile"`
	ProfileDigest string                     `json:"profileDigest"`
	CodeSHA256    string                     `json:"codeSHA256"`
	Outputs       []sandbox.PythonOutputSpec `json:"outputs"`
	Workspace     *SandboxWorkspaceBinding   `json:"workspace,omitempty"`
}

func validSandboxPythonRequest(in SandboxPythonRequest) error {
	selection := SandboxInspectionRequest{ID: in.ID, SessionID: in.SessionID, ProjectID: in.ProjectID, BranchID: in.BranchID, AssetIDs: in.AssetIDs, Purpose: "technical-inspect"}
	if e := validSandboxRequest(selection); e != nil {
		return e
	}
	if !utf8.ValidString(in.Code) || strings.TrimSpace(in.Code) == "" || len(in.Code) > sandbox.MaxPythonCodeBytes || strings.IndexByte(in.Code, 0) >= 0 || len(in.Outputs) < 1 || len(in.Outputs) > 3 {
		return sandboxError("SANDBOX_PYTHON_INPUT_INVALID", "请显式提交不超过32 KiB的Python代码和1到3个固定输出槽")
	}
	seen := map[string]bool{}
	if !validWorkspaceBinding(in.Workspace, in.ID) {
		return sandboxError("WORKSPACE_INPUT_INVALID", "工作区必须固定原Run拥有者、租约及版本")
	}
	for _, output := range in.Outputs {
		if _, ok := sandbox.PythonOutputFilename(output); !ok || seen[output.Slot] {
			return sandboxError("SANDBOX_PYTHON_INPUT_INVALID", "输出槽、类型无效或重复")
		}
		seen[output.Slot] = true
	}
	return nil
}

func validSandboxPythonBinding(b *SandboxBinding) bool {
	if b == nil || b.Purpose != SandboxPythonPurpose || b.SchemaVersion != 1 || b.Python == nil || b.Python.Profile != sandbox.PythonProfile || !domain.ValidSHA256(b.Python.ProfileDigest) || !domain.ValidSHA256(b.Python.CodeSHA256) || len(b.Python.Outputs) < 1 || len(b.Python.Outputs) > 3 {
		return false
	}
	if b.Python.Workspace != nil && (!validWorkspaceBinding(b.Python.Workspace, b.Python.Workspace.OwnerID) || !domain.ValidSHA256(b.Python.Workspace.ProfileDigest) || b.Python.Workspace.ProfileDigest != b.Python.ProfileDigest || (b.Python.Workspace.CheckpointID != "" && !domain.ValidSHA256(b.Python.Workspace.CheckpointSHA256))) {
		return false
	}
	seen := map[string]bool{}
	for _, out := range b.Python.Outputs {
		if _, ok := sandbox.PythonOutputFilename(out); !ok || seen[out.Slot] {
			return false
		}
		seen[out.Slot] = true
	}
	return true
}

func sandboxResourceAllowed(run Run, slot string) bool {
	b := run.SandboxInspection
	if b == nil {
		return false
	}
	if b.Purpose == SandboxPythonPurpose {
		if !validSandboxPythonBinding(b) {
			return false
		}
		if slot == "report" {
			return true
		}
		for _, output := range b.Python.Outputs {
			if output.Slot == slot {
				return true
			}
		}
		return false
	}
	return b.Purpose == "technical-inspect" && b.Python == nil && (slot == "report" || slot == "contact-sheet")
}

func sandboxResourceMediaType(run Run, slot string) string {
	if !sandboxResourceAllowed(run, slot) {
		return ""
	}
	if slot == "report" {
		return "application/json"
	}
	if run.SandboxInspection.Purpose == SandboxPythonPurpose {
		for _, out := range run.SandboxInspection.Python.Outputs {
			if out.Slot == slot {
				return out.MediaType
			}
		}
	}
	if slot == "contact-sheet" {
		return "image/png"
	}
	return ""
}

func PythonSandboxClientFromEnv() sandbox.Client {
	if os.Getenv("ORAFO_PYTHON_SANDBOX_URL") == "" || os.Getenv("ORAFO_PYTHON_SANDBOX_TOKEN") == "" {
		return nil
	}
	return sandbox.NewPythonHTTPClient(os.Getenv("ORAFO_PYTHON_SANDBOX_URL"), os.Getenv("ORAFO_PYTHON_SANDBOX_TOKEN"))
}

func (a *Activities) sandboxRuntime(run Run) (sandbox.Client, string) {
	if run.SandboxInspection == nil {
		return nil, ""
	}
	if run.SandboxInspection.Purpose == SandboxPythonPurpose {
		return a.PythonSandboxClient, a.PythonSandboxProfileDigest
	}
	if run.SandboxInspection.Purpose == "technical-inspect" && run.SandboxInspection.Python == nil {
		return a.SandboxClient, a.SandboxProfileDigest
	}
	return nil, ""
}
