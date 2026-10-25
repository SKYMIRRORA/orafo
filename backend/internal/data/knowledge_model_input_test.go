package data

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"orafo/internal/domain"
)

func grantKnowledgeFixture(t *testing.T, s *Store, p Principal) (KnowledgeMeme, KnowledgeModelInputReceipt, KnowledgeModelInputCommand) {
	t.Helper()
	ctx := context.Background()
	in := knowledgeFixtureInput()
	m, e := s.ImportKnowledgeMeme(ctx, p, in)
	if e != nil {
		t.Fatal(e)
	}
	if m.ModelInputPermission != nil {
		t.Fatal("import silently permitted model input")
	}
	m, e = s.PatchKnowledgeMeme(ctx, p, in.ID, m.Revision, "verified", nil)
	if e != nil {
		t.Fatal(e)
	}
	until := time.Now().UTC().Add(time.Hour)
	cmd := KnowledgeModelInputCommand{CommandID: domain.ID(), Action: "grant", ExpectedRevision: m.Revision, Basis: "原创测试内容，作者明确允许模型输入", ValidUntil: &until}
	r, e := s.KnowledgeModelInputCommand(ctx, p, m.ID, cmd)
	if e != nil {
		t.Fatal(e)
	}
	m, e = s.KnowledgeMeme(ctx, p, m.ID)
	if e != nil {
		t.Fatal(e)
	}
	return m, r, cmd
}

func TestKnowledgeModelInputCommandValidation(t *testing.T) {
	id := domain.ID()
	until := time.Now().Add(time.Hour)
	base := KnowledgeModelInputCommand{CommandID: domain.ID(), Action: "grant", ExpectedRevision: 2, Basis: "原作者许可", ValidUntil: &until}
	if e := validateKnowledgePermissionCommand(id, base); e != nil {
		t.Fatal(e)
	}
	for _, mutate := range []func(*KnowledgeModelInputCommand){func(v *KnowledgeModelInputCommand) { v.CommandID = "bad" }, func(v *KnowledgeModelInputCommand) { v.ExpectedPermissionRevision = -1 }, func(v *KnowledgeModelInputCommand) { v.Basis = "" }, func(v *KnowledgeModelInputCommand) { v.ValidUntil = nil }, func(v *KnowledgeModelInputCommand) { v.Action = "withdraw" }, func(v *KnowledgeModelInputCommand) { v.Basis = strings.Repeat("界", 1001) }} {
		bad := base
		mutate(&bad)
		if validateKnowledgePermissionCommand(id, bad) == nil {
			t.Fatal("invalid command accepted", bad)
		}
	}
}

func TestKnowledgeModelInputPGPermissionCASOriginalIDAndCurrentAuthority(t *testing.T) {
	s, p, _ := fixture(t)
	ctx := context.Background()
	m, receipt, cmd := grantKnowledgeFixture(t, s, p)
	if receipt.SourceRevision != 3 || receipt.PermissionRevision != 1 || m.ModelInputPermission.Status != "allowed" || m.ModelInputPermission.SourceDigest != KnowledgeMemeSourceDigest(m) {
		t.Fatal(m, receipt)
	}
	if _, e := KnowledgeReferenceForMeme(m, time.Now()); e != nil {
		t.Fatal(e)
	}
	for i := 0; i < 2; i++ {
		r, e := s.KnowledgeModelInputCommand(ctx, p, m.ID, cmd)
		if e != nil || r != receipt {
			t.Fatal("original ID replay", r, e)
		}
	}
	changed := cmd
	changed.Basis = "different intent"
	if _, e := s.KnowledgeModelInputCommand(ctx, p, m.ID, changed); errorCode(e) != "revision_conflict" {
		t.Fatal("same ID changed intent", e)
	}
	changed.CommandID = domain.ID()
	if _, e := s.KnowledgeModelInputCommand(ctx, p, m.ID, changed); errorCode(e) != "revision_conflict" {
		t.Fatal("stale source CAS accepted", e)
	}
	var stored string
	if e := s.Pool.QueryRow(ctx, `SELECT row_to_json(c)::text FROM knowledge_model_input_commands c WHERE command_id=$1`, cmd.CommandID).Scan(&stored); e != nil || strings.Contains(stored, cmd.Basis) || strings.Contains(stored, m.Summary) {
		t.Fatal("command duplicates body or basis", stored, e)
	}
	got, e := s.KnowledgeModelInputCommandReceipt(ctx, p, m.ID, cmd.CommandID)
	if e != nil || got != receipt {
		t.Fatal(got, e)
	}
	withdraw := KnowledgeModelInputCommand{CommandID: domain.ID(), Action: "withdraw", ExpectedRevision: 3, ExpectedPermissionRevision: 1}
	w, e := s.KnowledgeModelInputCommand(ctx, p, m.ID, withdraw)
	if e != nil || w.SourceRevision != 4 || w.PermissionRevision != 2 || w.Status != "revoked" {
		t.Fatal(w, e)
	}
	m, e = s.KnowledgeMeme(ctx, p, m.ID)
	if e != nil || m.Summary == "" || m.Status != "verified" || m.ModelInputPermission.Basis != "" {
		t.Fatal("withdraw deleted source or retained revoked basis", m, e)
	}
	if _, e := KnowledgeReferenceForMeme(m, time.Now()); e == nil {
		t.Fatal("verified mistaken for permission")
	}
	if _, e = s.Pool.Exec(ctx, `UPDATE memberships SET role='viewer' WHERE workspace_id=$1 AND user_id=$2`, p.WorkspaceID, p.UserID); e != nil {
		t.Fatal(e)
	}
	if _, e = s.KnowledgeModelInputCommandReceipt(ctx, p, m.ID, cmd.CommandID); errorCode(e) != "forbidden" {
		t.Fatal("cached owner recovered privileged receipt", e)
	}
}

func TestKnowledgeModelInputPGSourceMutationClearsPermissionAndLeaseDoesNotGrant(t *testing.T) {
	s, p, _ := fixture(t)
	ctx := context.Background()
	m, _, _ := grantKnowledgeFixture(t, s, p)
	changed := m.KnowledgeMemeInput
	changed.Sources = append([]MemeSource(nil), changed.Sources...)
	for i := range changed.Sources {
		changed.Sources[i].CheckedAt = ""
	}
	changed.Summary = "明确改版后的原卡片"
	out, e := s.PatchKnowledgeMeme(ctx, p, m.ID, m.Revision, "verified", &changed)
	if e != nil || out.Revision != m.Revision+1 || out.ModelInputPermission.Status != "unknown" || out.ModelInputPermission.Revision != 2 || out.ModelInputPermission.Basis != "" {
		t.Fatal(out, e)
	}
	if _, e = KnowledgeReferenceForMeme(out, time.Now()); e == nil {
		t.Fatal("review copied old permission")
	}
	until := time.Now().Add(48 * time.Hour)
	if _, e = s.KnowledgeModelInputCommand(ctx, p, m.ID, KnowledgeModelInputCommand{CommandID: domain.ID(), Action: "grant", ExpectedRevision: out.Revision, ExpectedPermissionRevision: 2, Basis: "原创", ValidUntil: &until}); errorCode(e) != "invalid_argument" {
		t.Fatal("permission outlives source", e)
	}
	var raw json.RawMessage
	if e = s.Pool.QueryRow(ctx, `SELECT document FROM knowledge_memes WHERE workspace_id=$1 AND id=$2`, p.WorkspaceID, m.ID).Scan(&raw); e != nil || !strings.Contains(string(raw), changed.Summary) {
		t.Fatal("original body lost", string(raw), e)
	}
}
