package data

import (
	"context"
	"reflect"
	"strings"
	"sync"
	"testing"

	"orafo/internal/domain"
)

func reuseFixture(t *testing.T) (*Store, Principal, domain.Project, domain.Project, AssetReuseSourcePin, AssetReuseInput) {
	t.Helper()
	s, p, source, ids, _ := assetOrgFixture(t)
	target, e := s.CreateProject(context.Background(), p, "明确复用目标", "blank", "")
	if e != nil {
		t.Fatal(e)
	}
	pin, e := s.AssetReuseSource(context.Background(), p, ids[0])
	if e != nil {
		t.Fatal(e)
	}
	return s, p, source, target, pin, AssetReuseInput{RequestID: domain.ID(), TargetProjectID: target.ID, TargetBranchID: target.BranchID}
}
func TestAssetReuseCandidateReceiptAndSourcePreserved(t *testing.T) {
	s, p, source, target, pin, in := reuseFixture(t)
	ctx := context.Background()
	before, _ := s.Snapshot(ctx, p, source.ID)
	out, e := s.ReuseAsset(ctx, p, pin, in)
	if e != nil {
		t.Fatal(e)
	}
	if out.State != "applied" || out.RegisteredBytes != pin.Size || out.SourceAssetID != pin.ID || out.TargetProjectID != target.ID {
		t.Fatal(out)
	}
	snap, e := s.Snapshot(ctx, p, target.ID)
	if e != nil || len(snap.Assets) != 1 || len(snap.Takes) != 1 || len(snap.Entities) != 1 || len(snap.BoardItems) != 1 {
		t.Fatal("target objects", snap, e)
	}
	if snap.Takes[0]["selected"] == true || snap.Takes[0]["status"] != "candidate" || snap.Entities[0]["type"] != "reference" {
		t.Fatal("reuse adopted or wrong entity", snap.Takes, snap.Entities)
	}
	raw, e := s.Asset(ctx, p, out.AssetID)
	if e != nil || raw["storage_key"] != pin.StorageKey || raw["sha256"] != pin.SHA256 {
		t.Fatal("source bytes changed", raw, e)
	}
	provenance := domain.DecodeRow(snap.Takes[0]["provenance"])
	if provenance["sourceAssetId"] != pin.ID || provenance["sourceProjectId"] != source.ID {
		t.Fatal("missing source", provenance)
	}
	after, _ := s.Snapshot(ctx, p, source.ID)
	if !reflect.DeepEqual(before, after) {
		t.Fatal("reuse rewrote original project")
	}
	usage, e := s.CapacityUsage(ctx, p.WorkspaceID)
	if e != nil || usage.StorageUsedBytes != 4 {
		t.Fatal("registered bytes not counted", usage, e)
	}
	replay, e := s.ReuseAsset(ctx, p, pin, in)
	if e != nil || replay.AssetID != out.AssetID || !replay.CreatedAt.Equal(out.CreatedAt) {
		t.Fatal("idempotent replay", replay, e)
	}
	in.TargetBranchID = domain.ID()
	if _, e = s.ReuseAsset(ctx, p, pin, in); errorCode(e) != "idempotency_conflict" {
		t.Fatal("changed input", e)
	}
	if _, e = s.AssetReuseReceipt(ctx, Principal{WorkspaceID: p.WorkspaceID, UserID: domain.ID(), Role: "owner"}, in.RequestID); errorCode(e) != "not_found" {
		t.Fatal("receipt not private", e)
	}
}
func TestAssetReuseScopePermissionsAndTrash(t *testing.T) {
	s, p, _, target, pin, in := reuseFixture(t)
	ctx := context.Background()
	readonly := p
	readonly.Role = "viewer"
	if _, e := s.ReuseAsset(ctx, readonly, pin, in); errorCode(e) != "forbidden" {
		t.Fatal(e)
	}
	readonly = p
	readonly.TokenScope = "read"
	if _, e := s.ReuseAsset(ctx, readonly, pin, in); errorCode(e) != "forbidden" {
		t.Fatal(e)
	}
	if _, e := s.Pool.Exec(ctx, `UPDATE projects SET status='archived' WHERE id=$1`, target.ID); e != nil {
		t.Fatal(e)
	}
	if _, e := s.ReuseAsset(ctx, p, pin, in); errorCode(e) != "project_archived" {
		t.Fatal("archived target", e)
	}
	if _, e := s.Pool.Exec(ctx, `UPDATE projects SET status='active' WHERE id=$1`, target.ID); e != nil {
		t.Fatal(e)
	}
	if _, e := s.Pool.Exec(ctx, `INSERT INTO asset_trash(asset_id,workspace_id,trashed,revision,updated_by)VALUES($1,$2,true,1,$3)`, pin.ID, p.WorkspaceID, p.UserID); e != nil {
		t.Fatal(e)
	}
	if _, e := s.ReuseAsset(ctx, p, pin, in); errorCode(e) != "asset_trashed" {
		t.Fatal("trashed source", e)
	}
	if _, e := s.Pool.Exec(ctx, `UPDATE asset_trash SET trashed=false WHERE asset_id=$1`, pin.ID); e != nil {
		t.Fatal(e)
	}
	changed := pin
	changed.SHA256 = strings.Repeat("f", 64)
	if _, e := s.ReuseAsset(ctx, p, changed, in); errorCode(e) != "asset_reuse_unverifiable" {
		t.Fatal("changed pin", e)
	}
	other := p
	other.WorkspaceID = domain.ID()
	if _, e := s.ReuseAsset(ctx, other, pin, in); errorCode(e) != "not_found" {
		t.Fatal("cross workspace", e)
	}
	if _, e := s.Pool.Exec(ctx, `UPDATE memberships SET role='viewer' WHERE workspace_id=$1 AND user_id=$2`, p.WorkspaceID, p.UserID); e != nil {
		t.Fatal(e)
	}
	if _, e := s.ReuseAsset(ctx, p, pin, in); errorCode(e) != "forbidden" {
		t.Fatal("stale role", e)
	}
}
func TestAssetReuseQuotaCountsReservedAndRegistersNoPartialObjects(t *testing.T) {
	t.Setenv("ORAFO_UPLOAD_WORKSPACE_BYTES", "4")
	s, p, _, target, pin, in := reuseFixture(t)
	ctx := context.Background()
	if _, e := s.Pool.Exec(ctx, `INSERT INTO upload_sessions(id,workspace_id,user_id,project_id,branch_id,name,kind,mime_type,size,sha256,chunk_size,state,expires_at) VALUES($1,$2,$3,$4,$5,'预留.png','image','image/png',1,$6,8,'uploading',now()+interval '1 hour')`, domain.ID(), p.WorkspaceID, p.UserID, target.ID, target.BranchID, strings.Repeat("b", 64)); e != nil {
		t.Fatal(e)
	}
	if _, e := s.ReuseAsset(ctx, p, pin, in); errorCode(e) != "storage_quota_exceeded" {
		t.Fatal("reserved ignored", e)
	}
	snap, e := s.Snapshot(ctx, p, target.ID)
	if e != nil || len(snap.Assets) != 0 || len(snap.Entities) != 0 || len(snap.Takes) != 0 {
		t.Fatal("partial reuse", snap, e)
	}
	if _, e = s.AssetReuseReceipt(ctx, p, in.RequestID); errorCode(e) != "not_found" {
		t.Fatal("failed request recorded applied", e)
	}
}
func TestAssetReuseConcurrentSameRequestOnlyOneCandidate(t *testing.T) {
	s, p, _, target, pin, in := reuseFixture(t)
	ctx := context.Background()
	errs := make(chan error, 2)
	var wg sync.WaitGroup
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); _, e := s.ReuseAsset(ctx, p, pin, in); errs <- e }()
	}
	wg.Wait()
	close(errs)
	for e := range errs {
		if e != nil {
			t.Fatal(e)
		}
	}
	snap, e := s.Snapshot(ctx, p, target.ID)
	if e != nil || len(snap.Assets) != 1 || len(snap.Takes) != 1 {
		t.Fatal("duplicate concurrent reuse", snap, e)
	}
}

func TestAssetReusePreservesUseRestrictionsAndRequiresTargetConfirmation(t *testing.T) {
	s, p, source, target, pin, in := reuseFixture(t)
	ctx := context.Background()
	original := useRead(t, s, p, source, pin.ID)
	values := domain.UnknownAssetUseValues()
	values.SourceName = "用户明确提供来源"
	values.CommercialUse = "forbidden"
	values.OriginalDistribution = "forbidden"
	values.RestrictionsText = "仅内部参考，不得商用或分发原件"
	useSave(t, s, p, source, original, values)
	recorded := useRead(t, s, p, source, pin.ID)
	out, e := s.ReuseAsset(ctx, p, pin, in)
	if e != nil {
		t.Fatal(e)
	}
	copied := useRead(t, s, p, target, out.AssetID)
	if !copied.ImportedPending || !reflect.DeepEqual(copied.Values, recorded.Values) || copied.ValuesDigest != recorded.ValuesDigest {
		t.Fatal("source restrictions erased or approved", copied)
	}
	after := useRead(t, s, p, source, pin.ID)
	if !reflect.DeepEqual(after, recorded) {
		t.Fatal("source declaration mutated")
	}
	var id, digest string
	var revision int64
	var raw []byte
	if e = s.Pool.QueryRow(ctx, `SELECT source_use_record_id,source_use_revision,source_use_digest,source_use_record FROM asset_reuse_receipts WHERE workspace_id=$1 AND actor_id=$2 AND request_id=$3`, p.WorkspaceID, p.UserID, in.RequestID).Scan(&id, &revision, &digest, &raw); e != nil || id != recorded.ID || revision != recorded.Revision || digest != recorded.ValuesDigest || len(raw) == 0 {
		t.Fatal("fixed source declaration not retained", e)
	}
}
