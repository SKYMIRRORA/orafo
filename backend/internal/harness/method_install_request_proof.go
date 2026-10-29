package harness

import (
	"strings"

	"orafo/internal/domain"
)

// NULL is an honest legacy boundary. A result summary and its old hash cannot
// reconstruct an unknown preview digest or authorize a replacement dispatch.
func attachMethodInstallRequestProof(scope Scope, raw []byte, hash string, out *MethodInstallReceipt) error {
	out.RequestProof = nil
	out.PayloadHash = hash
	if len(raw) == 0 {
		return nil
	}
	invalid := func() error {
		return &RuntimeError{"METHOD_RECEIPT_PROOF_INVALID", "原方法命令的作者、完整请求、版本或摘要无法核对；原编号保留"}
	}
	var c MethodInstallCommand
	if domain.StrictFilmJSON(raw, &c, []string{"commandId", "projectId", "installId", "kind", "expectedRevision"}) != nil || !domain.ValidProjectRecipeID(c.ID) || !domain.ValidProjectRecipeID(c.InstallID) || !methodAction(c.Kind) || c.ProjectID != scope.ProjectID || c.ExpectedRevision < 0 || c.ExpectedRevision >= 9007199254740991 || !domain.ValidSHA256(c.PreviewDigest) || imageHash(marshal(c)) != hash {
		return invalid()
	}
	if out.ID != c.ID || out.ActorID != scope.ActorID || out.ProjectID != scope.ProjectID || out.Kind != c.Kind || out.InstallID != c.InstallID || out.Revision != c.ExpectedRevision+1 || out.RunID != "" || out.RunRevision != 0 {
		return invalid()
	}
	if c.TargetRef != "" {
		parts := strings.Split(c.TargetRef, "@")
		if len(parts) != 2 || parts[0] == "" || parts[1] != out.SelectedVersion {
			return invalid()
		}
	}
	expected := map[string]string{"install.add": "disabled", "install.enable": "enabled", "install.disable": "disabled", "install.remove": "removed"}
	if status, ok := expected[c.Kind]; ok && out.Status != status {
		return invalid()
	}
	if c.Kind == "install.select_version" && out.Status != "enabled" && out.Status != "disabled" {
		return invalid()
	}
	out.RequestProof = &MethodInstallRequestProof{SchemaVersion: 1, WorkspaceID: scope.WorkspaceID, ProjectID: scope.ProjectID, ActorID: scope.ActorID, RequestHash: hash, Request: c}
	return nil
}
