package data

import (
	"context"
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"orafo/internal/domain"
)

// These fixtures are PostgreSQL metadata only. They never dispatch ASR/model work
// or claim to test original-file decoding (covered by the search service tests).
func assetSearchImport(t *testing.T, s *Store, p Principal, pr domain.Project, entity, name, mime string) (string, string, string) {
	t.Helper()
	if entity == "" {
		entity = createEntity(t, s, p, pr)
	}
	asset, take := domain.ID(), domain.ID()
	body := domain.Row{"asset": domain.Row{"id": asset, "name": name, "mime_type": mime, "size": 17, "sha256": Hash(name), "storage_key": "search-data-fixture/" + asset, "duration_ms": 12000}, "take": domain.Row{"id": take, "entity_id": entity, "asset_id": asset, "label": name}}
	if _, err := s.Execute(context.Background(), p, envelope(p, pr, "asset.import", body, []string{entity}, nil)); err != nil {
		t.Fatal(err)
	}
	return asset, take, entity
}

func assetSearchTranscript(t *testing.T, s *Store, p Principal, pr domain.Project, source domain.TranscriptSource, text string, revision int64) (string, string) {
	t.Helper()
	id, segmentID := domain.ID(), domain.ID()
	doc := domain.TranscriptDocument{SchemaVersion: 1, Language: "zh", Granularity: "sentence", Segments: []domain.TranscriptSegment{{ID: segmentID, StartTick: 1500, EndTick: 2500, Text: text, SpeakerID: "speaker-1", Alignment: "text_changed"}}, Speakers: []domain.TranscriptSpeaker{{ID: "speaker-1", Label: "未确认身份"}}}
	original := doc
	original.Segments = append([]domain.TranscriptSegment{}, doc.Segments...)
	original.Segments[0].Text = "original-only historical text"
	original.Segments[0].Alignment = "provider"
	if _, err := s.Pool.Exec(context.Background(), `INSERT INTO transcripts(id,workspace_id,project_id,branch_id,source,document,original_document,revision) VALUES($1,$2,$3,$4,$5,$6,$7,$8)`, id, p.WorkspaceID, pr.ID, pr.BranchID, sqlValue(asRow(source)), sqlValue(asRow(doc)), sqlValue(asRow(original)), revision); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Pool.Exec(context.Background(), `INSERT INTO transcript_revisions(id,transcript_id,workspace_id,project_id,branch_id,transcript_revision,document,actor_id,reason) VALUES($1,$2,$3,$4,$5,1,$6,$7,'search history fixture')`, domain.ID(), id, p.WorkspaceID, pr.ID, pr.BranchID, sqlValue(asRow(original)), p.UserID); err != nil {
		t.Fatal(err)
	}
	return id, segmentID
}

func assetSearchSource(asset, take, entity, name string) domain.TranscriptSource {
	return domain.TranscriptSource{AssetID: asset, TakeID: take, EntityID: entity, SHA256: Hash(name), Name: name, MIME: "video/mp4", EntityRevision: 1, TakeRevision: 1, DurationTick: 12000, StartTick: 1000, EndTick: 5000, Timebase: 1000}
}

func assetSearchReadState(t *testing.T, s *Store, p Principal, pr domain.Project) []byte {
	t.Helper()
	snapshot, err := s.SnapshotBranch(context.Background(), p, pr.ID, pr.BranchID)
	if err != nil {
		t.Fatal(err)
	}
	var counts [7]int64
	err = s.Pool.QueryRow(context.Background(), `SELECT (SELECT count(*) FROM commands),(SELECT count(*) FROM domain_events),(SELECT count(*) FROM outbox),(SELECT count(*) FROM runtime_runs),(SELECT count(*) FROM runtime_attempts),(SELECT count(*) FROM runtime_outbox),(SELECT count(*) FROM transcription_jobs)`).Scan(&counts[0], &counts[1], &counts[2], &counts[3], &counts[4], &counts[5], &counts[6])
	if err != nil {
		t.Fatal(err)
	}
	b, err := json.Marshal(struct {
		Snapshot domain.Snapshot
		Counts   [7]int64
	}{snapshot, counts})
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func assetSearchRead(t *testing.T, s *Store, p Principal, pr domain.Project, media, source string, target ...string) AssetSearchInventory {
	t.Helper()
	v, err := s.AssetSearchInventory(context.Background(), p, pr.ID, pr.BranchID, media, source, target...)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func TestAssetSearchInventoryScopeMediaMetadataAndReadOnly(t *testing.T) {
	s, p, pr := fixture(t)
	ctx := context.Background()
	types := []struct{ media, mime string }{{"image", "image/png"}, {"video", "video/mp4"}, {"audio", "audio/wav"}, {"text", "text/plain; charset=utf-8"}, {"other", "application/json"}}
	ids := map[string]string{}
	for _, kind := range types {
		asset, _, _ := assetSearchImport(t, s, p, pr, "", kind.media+"-original", kind.mime)
		ids[kind.media] = asset
	}
	if _, err := s.Pool.Exec(ctx, `INSERT INTO asset_metadata(workspace_id,project_id,asset_id,display_name,tags,purpose,revision) VALUES($1,$2,$3,'人工显示名称','["红色","包装"]','真实用途字段',7) ON CONFLICT(asset_id) DO UPDATE SET display_name=EXCLUDED.display_name,tags=EXCLUDED.tags,purpose=EXCLUDED.purpose,revision=EXCLUDED.revision`, p.WorkspaceID, pr.ID, ids["video"]); err != nil {
		t.Fatal(err)
	}
	other, err := s.CreateProject(ctx, p, "另外项目的私有正文", "blank", "")
	if err != nil {
		t.Fatal(err)
	}
	foreignAsset, _, _ := assetSearchImport(t, s, p, other, "", "foreign-only-do-not-return", "text/plain")
	before := assetSearchReadState(t, s, p, pr)
	all := assetSearchRead(t, s, p, pr, "all", "all")
	if len(all.Assets) != 5 || all.TotalAssets != 5 || all.TotalText != 1 || all.TotalDocuments != 0 || all.TotalSegments != 0 || all.ProjectRevision == 0 || all.BranchRevision == 0 {
		t.Fatalf("wrong scoped inventory: %+v", all)
	}
	for _, kind := range types {
		t.Run("media_"+kind.media, func(t *testing.T) {
			v := assetSearchRead(t, s, p, pr, kind.media, "metadata")
			if len(v.Assets) != 1 || v.TotalAssets != 1 || v.Assets[0].Asset.ID != ids[kind.media] || len(v.Segments) != 0 {
				t.Fatalf("media filter broadened: %+v", v)
			}
			wantText := 0
			if kind.media == "text" {
				wantText = 1
			}
			if v.TotalText != wantText {
				t.Fatalf("text eligibility ignores media: %+v", v)
			}
		})
	}
	video := assetSearchRead(t, s, p, pr, "video", "metadata").Assets[0]
	if video.Asset.Name != "video-original" || video.Asset.SHA256 != Hash("video-original") || video.Asset.DisplayName != "人工显示名称" || video.MetadataID == "" || video.MetadataRevision != 7 || video.Metadata.Purpose != "真实用途字段" || !reflect.DeepEqual(video.Metadata.Tags, []string{"红色", "包装"}) {
		t.Fatalf("metadata was synthesized instead of reading saved values: %+v", video)
	}
	if v := assetSearchRead(t, s, p, pr, "all", "all", foreignAsset, ""); len(v.Assets) != 0 || len(v.Segments) != 0 || v.TotalAssets != 0 {
		t.Fatalf("target escaped project: %+v", v)
	}
	if !reflect.DeepEqual(before, assetSearchReadState(t, s, p, pr)) {
		t.Fatal("inventory mutated snapshot or generated command/event/runtime/ASR work")
	}
	for _, item := range []struct {
		name, project, branch string
		actor                 Principal
	}{
		{"foreign_branch", pr.ID, other.BranchID, p},
		{"nonexistent_project", domain.ID(), pr.BranchID, p},
		{"wrong_workspace", pr.ID, pr.BranchID, Principal{UserID: p.UserID, WorkspaceID: domain.ID(), Role: "owner"}},
		{"nonmember", pr.ID, pr.BranchID, Principal{UserID: domain.ID(), WorkspaceID: p.WorkspaceID, Role: "owner"}},
	} {
		t.Run(item.name, func(t *testing.T) {
			if _, err := s.AssetSearchInventory(ctx, item.actor, item.project, item.branch, "all", "all"); errorCode(err) != "not_found" {
				t.Fatalf("scope accepted or exposed detailed identity: %v", err)
			}
		})
	}
	for _, target := range [][]string{{ids["video"]}, {"bad-id", ""}, {ids["video"], "bad-id"}, {ids["video"], "", "extra"}} {
		if _, err := s.AssetSearchInventory(ctx, p, pr.ID, pr.BranchID, "all", "all", target...); errorCode(err) != "invalid_argument" {
			t.Fatalf("invalid target shape accepted: %v", err)
		}
	}
	viewer := collabMember(t, s, p, "viewer")
	if got := assetSearchRead(t, s, viewer, pr, "all", "metadata"); len(got.Assets) != 5 {
		t.Fatal("legitimate viewer cannot read")
	}
	snap, err := s.Snapshot(ctx, p, pr.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.Execute(ctx, p, envelope(p, pr, "project.archive", domain.Row{"archived": true}, nil, map[string]int64{pr.ID: snap.Project.Revision})); err != nil {
		t.Fatal(err)
	}
	before = assetSearchReadState(t, s, p, pr)
	if got := assetSearchRead(t, s, viewer, pr, "all", "metadata"); len(got.Assets) != 5 {
		t.Fatal("archived project should remain readable")
	}
	if !reflect.DeepEqual(before, assetSearchReadState(t, s, p, pr)) {
		t.Fatal("archived read altered state")
	}
	if _, err = s.Pool.Exec(ctx, `UPDATE memberships SET disabled_at=now() WHERE workspace_id=$1 AND user_id=$2`, p.WorkspaceID, viewer.UserID); err != nil {
		t.Fatal(err)
	}
	if _, err = s.AssetSearchInventory(ctx, viewer, pr.ID, pr.BranchID, "all", "all"); errorCode(err) != "not_found" {
		t.Fatalf("revoked member retained access: %v", err)
	}
}

func TestAssetSearchInventoryCurrentTranscriptAndChangedTakeRevision(t *testing.T) {
	s, p, pr := fixture(t)
	ctx := context.Background()
	asset, take, entity := assetSearchImport(t, s, p, pr, "", "fixed-source.mp4", "video/mp4")
	source := assetSearchSource(asset, take, entity, "fixed-source.mp4")
	id, segmentID := assetSearchTranscript(t, s, p, pr, source, "当前校正版 😀 原件区间", 3)
	before := assetSearchReadState(t, s, p, pr)
	v := assetSearchRead(t, s, p, pr, "video", "transcript")
	if len(v.Segments) != 1 || v.TotalSegments != 1 || v.TotalDocuments != 1 {
		t.Fatalf("wrong current transcript inventory: %+v", v)
	}
	got := v.Segments[0]
	if got.ID != id || got.Revision != 3 || got.Segment.ID != segmentID || got.Segment.Text != "当前校正版 😀 原件区间" || got.Segment.Alignment != "text_changed" || !got.BindingValid || !got.AssetExists || got.Source != source || got.Segment.StartTick != 1500 || got.Segment.EndTick != 2500 {
		t.Fatalf("source/revision/current text not preserved: %+v", got)
	}
	for _, filter := range []struct{ media, source string }{{"audio", "transcript"}, {"all", "metadata"}, {"all", "text"}} {
		if other := assetSearchRead(t, s, p, pr, filter.media, filter.source); len(other.Segments) != 0 || other.TotalDocuments != 0 {
			t.Fatalf("transcripts leaked into other media/source: %+v", other)
		}
	}
	if !reflect.DeepEqual(before, assetSearchReadState(t, s, p, pr)) {
		t.Fatal("transcript read mutated saved/current/original state")
	}
	patch := domain.Row{"id": id, "patches": []domain.TranscriptSegmentPatch{{ID: segmentID, Text: ptr("再次校正的当前正文")}}, "reason": "search current revision test"}
	if _, err := s.Execute(ctx, p, envelope(p, pr, "transcript.correct", patch, []string{entity}, map[string]int64{id: 3})); err != nil {
		t.Fatal(err)
	}
	selectTake := func(selected string) {
		t.Helper()
		var takeRevision, entityRevision int64
		if err := s.Pool.QueryRow(ctx, `SELECT k.revision,n.revision FROM takes k JOIN creative_entities n ON n.id=k.entity_id WHERE k.id=$1`, selected).Scan(&takeRevision, &entityRevision); err != nil {
			t.Fatal(err)
		}
		if _, err := s.Execute(ctx, p, envelope(p, pr, "take.select", domain.Row{"id": selected}, []string{entity}, map[string]int64{selected: takeRevision, entity: entityRevision})); err != nil {
			t.Fatal(err)
		}
	}
	selectTake(take)
	_, newTake, _ := assetSearchImport(t, s, p, pr, entity, "new-selected-source.mp4", "video/mp4")
	selectTake(newTake)
	var revision int64
	var selected bool
	if err := s.Pool.QueryRow(ctx, `SELECT revision,selected FROM takes WHERE id=$1`, take).Scan(&revision, &selected); err != nil || revision <= source.TakeRevision || selected {
		t.Fatalf("fixture did not really change original Take revision/adoption: %d %v %v", revision, selected, err)
	}
	before = assetSearchReadState(t, s, p, pr)
	v = assetSearchRead(t, s, p, pr, "all", "transcript", asset, id)
	if len(v.Segments) != 1 || !v.Segments[0].BindingValid || v.Segments[0].Revision != 4 || v.Segments[0].Segment.Text != "再次校正的当前正文" || v.Segments[0].Source != source || len(v.Assets) != 1 || v.Assets[0].Asset.ID != asset {
		t.Fatalf("old fixed source lost after new adoption, or history substituted: %+v", v)
	}
	if !reflect.DeepEqual(before, assetSearchReadState(t, s, p, pr)) {
		t.Fatal("lookup after adoption mutated original data")
	}
}

func TestAssetSearchInventoryBranchAndInvalidSourceBindings(t *testing.T) {
	s, p, pr := fixture(t)
	ctx := context.Background()
	asset, take, entity := assetSearchImport(t, s, p, pr, "", "branch-source.mp4", "video/mp4")
	source := assetSearchSource(asset, take, entity, "branch-source.mp4")
	id, _ := assetSearchTranscript(t, s, p, pr, source, "主方案当前文本", 2)
	fork, _ := forkFixture(t, s, p, pr)
	if len(fork.Transcripts) != 1 {
		t.Fatal("fixture branch lacks transcript")
	}
	forkID := domain.String(fork.Transcripts[0], "id")
	_, forkSource, err := decodeTranscript(fromAPI(fork.Transcripts[0]))
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.Pool.Exec(ctx, `UPDATE transcripts SET document=jsonb_set(document,'{segments,0,text}',to_jsonb($2::text)),revision=revision+1 WHERE id=$1`, forkID, "其他方案独有文本"); err != nil {
		t.Fatal(err)
	}
	other, err := s.CreateProject(ctx, p, "另一个来源项目", "blank", "")
	if err != nil {
		t.Fatal(err)
	}
	foreignAsset, foreignTake, foreignEntity := assetSearchImport(t, s, p, other, "", "foreign-source.mp4", "video/mp4")
	foreignSource := assetSearchSource(foreignAsset, foreignTake, foreignEntity, "foreign-source.mp4")
	foreignID, _ := assetSearchTranscript(t, s, p, other, foreignSource, "外项目正文不可泄漏", 1)
	otherAsset, _, wrongEntity := assetSearchImport(t, s, p, pr, "", "wrong-binding.mp4", "video/mp4")
	tests := []struct {
		name        string
		change      func(*domain.TranscriptSource)
		assetExists bool
	}{
		{"missing_take", func(v *domain.TranscriptSource) { v.TakeID = domain.ID() }, true},
		{"another_branch_take", func(v *domain.TranscriptSource) { v.TakeID = forkSource.TakeID; v.EntityID = forkSource.EntityID }, true},
		{"wrong_entity", func(v *domain.TranscriptSource) { v.EntityID = wrongEntity }, true},
		{"wrong_asset", func(v *domain.TranscriptSource) { v.AssetID = otherAsset }, true},
		{"foreign_take", func(v *domain.TranscriptSource) { v.TakeID = foreignTake; v.EntityID = foreignEntity }, true},
		{"foreign_asset", func(v *domain.TranscriptSource) { *v = foreignSource }, false},
	}
	invalidIDs := map[string]bool{}
	for _, tc := range tests {
		bad := source
		tc.change(&bad)
		badID, _ := assetSearchTranscript(t, s, p, pr, bad, "invalid binding "+tc.name, 1)
		invalidIDs[badID] = tc.assetExists
	}
	before := assetSearchReadState(t, s, p, pr)
	v := assetSearchRead(t, s, p, pr, "all", "transcript")
	if len(v.Segments) != 1+len(tests) || v.TotalDocuments != 1+len(tests) {
		t.Fatalf("invalid local sources must remain countable for coverage: %+v", v)
	}
	for _, segment := range v.Segments {
		if segment.ID == id {
			if !segment.BindingValid || !segment.AssetExists || segment.Segment.Text != "主方案当前文本" {
				t.Fatalf("valid source lost: %+v", segment)
			}
			continue
		}
		wantExists, expected := invalidIDs[segment.ID]
		if !expected || segment.BindingValid || segment.AssetExists != wantExists || segment.ID == forkID || segment.ID == foreignID || strings.Contains(segment.Segment.Text, "独有文本") || strings.Contains(segment.Segment.Text, "不可泄漏") {
			t.Fatalf("wrong/foreign binding reported valid or leaked a foreign row: %+v", segment)
		}
	}
	for _, a := range v.Assets {
		if a.Asset.ID == foreignAsset || a.Asset.Name == "foreign-source.mp4" {
			t.Fatal("external source asset metadata leaked")
		}
	}
	branchOnly := assetSearchRead(t, s, p, fork.Project, "video", "transcript", asset, forkID)
	if len(branchOnly.Segments) != 1 || !branchOnly.Segments[0].BindingValid || branchOnly.Segments[0].Segment.Text != "其他方案独有文本" || branchOnly.Segments[0].Source.TakeID == take {
		t.Fatalf("selected branch did not keep remapped fixed Take: %+v", branchOnly)
	}
	for _, target := range [][]string{{asset, forkID}, {foreignAsset, foreignID}} {
		if wrong := assetSearchRead(t, s, p, pr, "all", "transcript", target...); len(wrong.Segments) != 0 {
			t.Fatalf("target bypassed branch/project: %+v", wrong)
		}
	}
	if !reflect.DeepEqual(before, assetSearchReadState(t, s, p, pr)) {
		t.Fatal("binding inventory changed data or scheduled work")
	}
}
