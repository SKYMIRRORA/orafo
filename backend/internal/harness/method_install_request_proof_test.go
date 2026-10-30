package harness

import (
	"context"
	"encoding/json"
	"github.com/google/uuid"
	"strings"
	"testing"
)

func TestMethodInstallPGTypedOriginalProofAndHonestLegacyBoundary(t *testing.T) {
	f := newPromptFixture(t)
	ctx := context.Background()
	skill := methodFixtureSkill(t, f)
	c := methodPreviewCommand(t, f, "install.add", uuid.NewString(), methodRef(skill))
	out := methodApply(t, f, c)
	if out.RequestProof == nil || out.RequestProof.WorkspaceID != f.scope.WorkspaceID || out.RequestProof.ActorID != f.scope.ActorID || out.RequestProof.Request != c || out.RequestProof.RequestHash != imageHash(marshal(c)) {
		t.Fatal("new POST lost full scope/request proof", out)
	}
	read, e := f.a.Repo.MethodInstallReceipt(ctx, f.scope, c.ID)
	if e != nil || read.RequestProof == nil || read.RequestProof.Request != c {
		t.Fatal(read, e)
	}
	wrong := f.scope
	wrong.ActorID = uuid.NewString()
	if _, e = f.a.Repo.MethodInstallReceipt(ctx, wrong, c.ID); e == nil {
		t.Fatal("foreign actor read original proof")
	}
	raw, _ := json.Marshal(c)
	if _, e = f.s.Pool.Exec(ctx, `UPDATE runtime_method_commands SET request=jsonb_set(request,'{expectedRevision}','9') WHERE id=$1`, c.ID); e != nil {
		t.Fatal(e)
	}
	if _, e = f.a.Repo.MethodInstallReceipt(ctx, f.scope, c.ID); e == nil {
		t.Fatal("tampered full original request was trusted")
	}
	if _, e = f.s.Pool.Exec(ctx, `UPDATE runtime_method_commands SET request=$2 WHERE id=$1`, c.ID, raw); e != nil {
		t.Fatal(e)
	}
	if _, e = f.s.Pool.Exec(ctx, `UPDATE runtime_method_commands SET payload_hash=$2 WHERE id=$1`, c.ID, strings.Repeat("f", 64)); e != nil {
		t.Fatal(e)
	}
	if _, e = f.a.Repo.MethodInstallReceipt(ctx, f.scope, c.ID); e == nil {
		t.Fatal("tampered hash was trusted")
	}
	if _, e = f.s.Pool.Exec(ctx, `UPDATE runtime_method_commands SET payload_hash=$2,request=NULL WHERE id=$1`, c.ID, imageHash(raw)); e != nil {
		t.Fatal(e)
	}
	legacy, e := f.a.Repo.MethodInstallReceipt(ctx, f.scope, c.ID)
	if e != nil || legacy.RequestProof != nil || legacy.ID != c.ID {
		t.Fatal("legacy summary must remain readable without invented request", legacy, e)
	}
	replay, e := f.a.Repo.ExecuteMethodInstall(ctx, f.scope, c, f.a.Gateway)
	if e != nil || replay.RequestProof != nil || replay.Revision != 1 {
		t.Fatal("legacy metadata replay mutated install or fabricated proof", replay, e)
	}
	if _, e = f.s.Pool.Exec(ctx, `UPDATE memberships SET disabled_at=now() WHERE workspace_id=$1 AND user_id=$2`, f.p.WorkspaceID, f.p.UserID); e != nil {
		t.Fatal(e)
	}
	if _, e = f.a.Repo.MethodInstallReceipt(ctx, f.scope, c.ID); e == nil {
		t.Fatal("revoked author read historical full receipt")
	}
	if _, e = f.a.Repo.ExecuteMethodInstall(ctx, f.scope, c, f.a.Gateway); e == nil {
		t.Fatal("revoked author replayed metadata outside current permission")
	}
	if f.calls.Load() != 0 {
		t.Fatal("install management called model", f.calls.Load())
	}
}
